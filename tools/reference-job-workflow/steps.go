package jobflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"tei/internal/artifact"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// stepOutcome is what one step reports. A status is one of the closed step
// vocabulary; a detail is prose for a human; an effect state says whether the
// external effect is known to have landed.
type stepOutcome struct {
	status         string
	detail         string
	effectState    string
	exitCode       *int
	outputs        []OutputRecord
	diagnostics    []string
	publicationDir string
}

func (o stepOutcome) failed(detail string) stepOutcome {
	o.status = StepFailed
	o.detail = detail
	return o
}

// executeStep dispatches to the existing execution environment the step names.
// The flow does not implement the work itself.
func (e *runExecution) executeStep(ctx context.Context, step Step) stepOutcome {
	switch step.Kind {
	case KindETL:
		return e.executeETLStep(ctx, step)
	case KindCommand, KindTEI:
		return e.executeCommandStep(ctx, step)
	case KindEKI:
		return e.executeEKIStep(ctx, step)
	case KindFanout:
		return e.executeFanoutStep(ctx, step)
	default:
		return stepOutcome{status: StepFailed, detail: fmt.Sprintf("unknown step kind %q", step.Kind), effectState: "not-applied"}
	}
}

// executeETLStep runs the deterministic slice in this process. The slice's own
// verdict is carried, not reinterpreted: only VComplete is succeeded, and a
// partial or unavailable read is failed with the slice's reason.
func (e *runExecution) executeETLStep(ctx context.Context, step Step) stepOutcome {
	if err := ctx.Err(); err != nil {
		return stepOutcome{status: StepFailed, detail: "context cancelled before the ETL step", effectState: "not-applied"}
	}
	outcome := stepOutcome{effectState: "pure-conversion"}
	expanded := func(value string) string {
		return e.spec.Expand(value, e.runKey, e.runDir, e.baseDir, step.ID, e.attempt, e.specDigest, e.businessDate)
	}
	workspacePath, err := e.spec.ResolvePath(expanded(step.Workspace), e.baseDir)
	if err != nil {
		return outcome.failed(err.Error())
	}
	inputPath, err := e.spec.ResolvePath(expanded(step.Input), e.baseDir)
	if err != nil {
		return outcome.failed(err.Error())
	}
	ratesPath, err := e.spec.ResolvePath(expanded(step.Rates), e.baseDir)
	if err != nil {
		return outcome.failed(err.Error())
	}
	expectedPath := ""
	if step.Expected != "" {
		expectedPath, err = e.spec.ResolvePath(expanded(step.Expected), e.baseDir)
		if err != nil {
			return outcome.failed(err.Error())
		}
	}
	outDir, err := e.spec.ResolvePath(expanded(step.OutDir), e.baseDir)
	if err != nil {
		return outcome.failed(err.Error())
	}
	input, err := os.ReadFile(inputPath)
	if err != nil {
		return outcome.failed(fmt.Sprintf("read input: %v", err))
	}
	rates, err := os.ReadFile(ratesPath)
	if err != nil {
		return outcome.failed(fmt.Sprintf("read rates: %v", err))
	}
	response, err := etlbatchslice.RunFromWorkspace(etlbatchslice.Request{
		Workspace: workspacePath,
		Input:     input,
		InputPath: inputPath,
		Rates:     rates,
		RateOptions: etlbatchslice.RateOptions{
			BaseCurrency:  step.RateBaseCurrency,
			FiscalYear:    step.RateFiscalYear,
			MonthSequence: step.RateMonth,
		},
		OutDir: outDir,
	}, buildIdentity())
	if err != nil {
		return outcome.failed(fmt.Sprintf("run the ETL slice: %v", err))
	}
	outcome.diagnostics = append(outcome.diagnostics,
		"etl-verdict:"+string(response.Record.Verdict),
		"etl-input-revision:"+response.Record.InputRevision)
	if response.Record.Reason != "" {
		outcome.diagnostics = append(outcome.diagnostics, "etl-reason:"+response.Record.Reason)
	}
	outcome.diagnostics = append(outcome.diagnostics, response.Record.Unchecked...)
	if response.Record.Verdict != etlbatchslice.VComplete {
		return outcome.failed(fmt.Sprintf("the ETL slice returned verdict %s: %s", response.Record.Verdict, response.Record.Reason))
	}
	// The slice was told to publish; its own publication is re-read here. The
	// verifier does not take the slice's word for the member bytes.
	verification, err := etlbatchslice.VerifyPublished(outDir)
	if err != nil {
		return outcome.failed(fmt.Sprintf("read back the ETL publication: %v", err))
	}
	if len(verification.Problems) > 0 {
		sort.Strings(verification.Problems)
		outcome.diagnostics = append(outcome.diagnostics, verification.Problems...)
		return outcome.failed("the ETL publication does not verify: " + strings.Join(verification.Problems, "; "))
	}
	if expectedPath != "" {
		expected, readErr := os.ReadFile(expectedPath)
		if readErr != nil {
			return outcome.failed(fmt.Sprintf("read the independent expected summary: %v", readErr))
		}
		expectedDigest := digestOfBytes(expected)
		if response.Record.Summary == nil {
			return outcome.failed("the run published no summary, so the independent expected summary cannot be compared")
		}
		if expectedDigest != response.Record.Summary.Digest {
			outcome.diagnostics = append(outcome.diagnostics, "expected-digest:"+expectedDigest)
			return outcome.failed(fmt.Sprintf("the summary digest %s does not match the independent expected digest %s", response.Record.Summary.Digest, expectedDigest))
		}
		outcome.diagnostics = append(outcome.diagnostics, "matches-independent-expected:true")
	}
	if len(step.Outputs) > 0 {
		outcome.outputs = e.observeDeclaredOutputs(step, &outcome)
		for _, record := range outcome.outputs {
			if record.Error != "" {
				return outcome.failed(fmt.Sprintf("the ETL slice completed but its declared output %q was not observed: %s", record.Name, record.Error))
			}
		}
	} else {
		// No declared output: the publication's own manifest names what was
		// written, so the run still reports observed bytes instead of nothing.
		for _, member := range response.Manifest.Members {
			record, observeErr := observeOutput(member.Name, filepath.Join(outDir, member.Name))
			if observeErr != nil {
				outcome.diagnostics = append(outcome.diagnostics, "output-unobserved:"+member.Name)
				continue
			}
			outcome.outputs = append(outcome.outputs, record)
		}
		outcome.diagnostics = append(outcome.diagnostics, "manifest-digest:"+response.Manifest.Digest)
	}
	outcome.status = StepSucceeded
	outcome.publicationDir = outDir
	return outcome
}

func (e *runExecution) observeDeclaredOutputs(step Step, outcome *stepOutcome) []OutputRecord {
	var records []OutputRecord
	for _, output := range step.Outputs {
		path := e.spec.Expand(output.Path, e.runKey, e.runDir, e.baseDir, step.ID, e.attempt, e.specDigest, e.businessDate)
		path, err := e.spec.ResolvePath(path, e.baseDir)
		if err != nil {
			records = append(records, OutputRecord{Name: output.Name, Path: output.Path, Error: err.Error()})
			continue
		}
		record, observeErr := observeOutput(output.Name, path)
		if observeErr != nil {
			outcome.diagnostics = append(outcome.diagnostics, "output-unobserved:"+output.Name)
		}
		records = append(records, record)
	}
	return records
}

// executeCommandStep runs one operating-system command (or the tei CLI) and
// captures its stdout and stderr as files. A non-zero exit is not rounded to a
// business failure: it is a failed step whose effect is unknown, because the
// process may have applied part of its work before exiting.
func (e *runExecution) executeCommandStep(ctx context.Context, step Step) stepOutcome {
	expanded := func(value string) string {
		return e.spec.Expand(value, e.runKey, e.runDir, e.baseDir, step.ID, e.attempt, e.specDigest, e.businessDate)
	}
	outcome := stepOutcome{status: StepFailed}
	program := expanded(step.Program)
	if step.Kind == KindTEI {
		program = e.options.TeiBinary
		if program == "" {
			program = "tei"
		}
	}
	if program == "" {
		return outcome.failed("no program is named")
	}
	args := make([]string, 0, len(step.Args))
	for _, arg := range step.Args {
		args = append(args, expanded(arg))
	}
	if step.Shell {
		if len(args) != 1 {
			return outcome.failed("a shell step needs exactly one argument string")
		}
		if runtime.GOOS == "windows" {
			program, args = "cmd", []string{"/C", args[0]}
		} else {
			program, args = "sh", []string{"-c", args[0]}
		}
	}
	dir := e.baseDir
	if step.Dir != "" {
		resolved, err := e.spec.ResolvePath(expanded(step.Dir), e.baseDir)
		if err != nil {
			return outcome.failed(err.Error())
		}
		dir = resolved
	}
	stepDir := filepath.Join(e.runDir, "steps", step.ID)
	if err := os.MkdirAll(stepDir, 0o755); err != nil {
		return outcome.failed(fmt.Sprintf("create the step directory: %v", err))
	}
	stdoutPath := filepath.Join(stepDir, "stdout.bin")
	stderrPath := filepath.Join(stepDir, "stderr.bin")
	stdout, err := os.Create(stdoutPath)
	if err != nil {
		return outcome.failed(fmt.Sprintf("create stdout: %v", err))
	}
	defer stdout.Close()
	stderr, err := os.Create(stderrPath)
	if err != nil {
		return outcome.failed(fmt.Sprintf("create stderr: %v", err))
	}
	defer stderr.Close()

	timeout := 0 * time.Second
	if step.Timeout != "" {
		if parsed, parseErr := time.ParseDuration(step.Timeout); parseErr == nil {
			timeout = parsed
		} else {
			return outcome.failed(parseErr.Error())
		}
	}
	runCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	command := exec.CommandContext(runCtx, program, args...)
	command.Cancel = func() error {
		if command.Process == nil {
			return nil
		}
		return killProcessTree(command.Process)
	}
	command.WaitDelay = 5 * time.Second
	command.Dir = dir
	command.Stdout = stdout
	command.Stderr = stderr
	command.Env = e.commandEnvironment(step, expanded)
	prepareProcess(command)
	outcome.diagnostics = append(outcome.diagnostics,
		"program:"+program,
		"argv:"+strings.Join(args, " "))
	if err := command.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitCode()
			outcome.exitCode = &code
			outcome.diagnostics = append(outcome.diagnostics, fmt.Sprintf("exit-code:%d", code))
			outcome.effectState = "unknown"
			if runCtx.Err() == context.DeadlineExceeded {
				outcome.detail = "the command did not finish within its timeout; whether its effect landed is unknown"
			} else {
				outcome.detail = fmt.Sprintf("the command exited with code %d; whether its effect landed is unknown", code)
			}
			// Outputs may exist after a failed command. Observe them so the
			// next attempt can decide whether to carry work, but keep the
			// failure.
			if len(step.Outputs) > 0 {
				outcome.outputs = e.observeDeclaredOutputs(step, &outcome)
			}
			return outcome
		}
		outcome.effectState = "not-applied"
		return outcome.failed(fmt.Sprintf("start the command: %v", err))
	}
	code := 0
	outcome.exitCode = &code
	outcome.effectState = "exit-observed"
	outcome.diagnostics = append(outcome.diagnostics, "exit-code:0")
	if stdoutRecord, err := observeOutput("stdout", stdoutPath); err == nil {
		outcome.outputs = append(outcome.outputs, stdoutRecord)
	}
	if stderrRecord, err := observeOutput("stderr", stderrPath); err == nil {
		outcome.outputs = append(outcome.outputs, stderrRecord)
	}
	if len(step.Outputs) > 0 {
		declared := e.observeDeclaredOutputs(step, &outcome)
		for _, record := range declared {
			if record.Error != "" {
				outcome.effectState = "unknown"
				return outcome.failed(fmt.Sprintf("the command exited 0 but its declared output %q was not observed: %s; whether its effect landed is unknown", record.Name, record.Error))
			}
		}
		outcome.outputs = append(outcome.outputs, declared...)
	}
	outcome.status = StepSucceeded
	return outcome
}

func (e *runExecution) commandEnvironment(step Step, expanded func(string) string) []string {
	environment := os.Environ()
	environment = append(environment,
		"JOBFLOW_RUN_KEY="+e.runKey,
		"JOBFLOW_JOB_ID="+e.spec.ID,
		"JOBFLOW_SPEC_REVISION="+e.spec.Revision,
		"JOBFLOW_SPEC_DIGEST="+e.specDigest,
		"JOBFLOW_ATTEMPT="+fmt.Sprint(e.attempt),
		"JOBFLOW_RUN_DIR="+e.runDir,
	)
	if e.businessDate != "" {
		environment = append(environment, "JOBFLOW_BUSINESS_DATE="+e.businessDate)
	}
	names := make([]string, 0, len(step.Env))
	for name := range step.Env {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		environment = append(environment, name+"="+expanded(step.Env[name]))
	}
	environment = append(environment, e.options.TeiStepEnv...)
	return environment
}

func digestOfBytes(bytes []byte) string {
	sum := sha256.Sum256(bytes)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// buildIdentity describes this executable for the ETL slice's run record.
func buildIdentity() artifact.CLIBuildIdentity {
	return artifact.CLIBuildIdentity{
		SchemaVersion: "tei.artifact.cli-build-identity/v0",
		GoVersion:     runtime.Version(),
		GOOS:          runtime.GOOS,
		GOARCH:        runtime.GOARCH,
		Source:        "jobflow-reference",
	}
}
