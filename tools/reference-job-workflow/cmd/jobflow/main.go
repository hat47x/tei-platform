// Command jobflow is the CLI of the reference batch/ETL/job/workflow
// implementation. It has the verbs an operator needs: design, run, verify,
// resume, status and tick (scheduling). It is a reference tool, not the
// product CLI: the product command words remain what cmd/tei dispatches.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"tei/tools/reference-job-workflow"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintf(stderr, "usage: jobflow <command> [options]\ncommands: design run|execute verify resume status operate tick eki-diagnose eki-observe\n")
		return 2
	}
	command := args[0]
	switch command {
	case "design":
		return runDesign(args[1:], stdout, stderr)
	case "run", "execute":
		return runRun(args[1:], stdout, stderr, false)
	case "resume":
		return runRun(args[1:], stdout, stderr, true)
	case "verify":
		return runVerify(args[1:], stdout, stderr)
	case "status":
		return runStatus(args[1:], stdout, stderr)
	case "operate":
		return runOperate(args[1:], stdout, stderr)
	case "tick":
		return runTick(args[1:], stdout, stderr)
	case "eki-diagnose":
		return runEKIDiagnose(args[1:], stdout, stderr)
	case "eki-observe":
		return runEKIObserve(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		fmt.Fprintf(stdout, "usage: jobflow <command> [options]\ncommands: design run|execute verify resume status operate tick eki-diagnose eki-observe\n")
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", command)
		return 2
	}
}

func baseFlags(fs *flag.FlagSet) {
	fs.SetOutput(io.Discard)
}

func parseFlags(fs *flag.FlagSet, args []string, stderr io.Writer) (int, bool) {
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, "argument error: %v\n", err)
		return 2, false
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "%s does not take positional arguments: %v\n", fs.Name(), fs.Args())
		return 2, false
	}
	return 0, true
}

func encodeJSON(stdout io.Writer, value any) int {
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return 1
	}
	return 0
}

func runDesign(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("design", flag.ContinueOnError)
	baseFlags(fs)
	specPath := fs.String("spec", "", "job definition (JSON)")
	baseDir := fs.String("base-dir", "", "directory paths resolve against (default: the definition's directory)")
	asJSON := fs.Bool("json", false, "write one JSON design report")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	report, err := jobflow.Design(jobflow.Options{SpecPath: *specPath, BaseDir: *baseDir})
	if err != nil {
		if *asJSON {
			encodeJSON(stdout, report)
		} else {
			fmt.Fprintf(stderr, "design refused: %v\n", err)
		}
		return 2
	}
	if *asJSON {
		encodeJSON(stdout, report)
		return 0
	}
	fmt.Fprintf(stdout, "job %s revision %s\n", report.JobID, report.Revision)
	fmt.Fprintf(stdout, "digest %s\n", report.SpecDigest)
	fmt.Fprintf(stdout, "run key: source=%s value=%s requiresBusinessDate=%t\n",
		report.RunKey.Source, report.RunKey.Value, report.RunKey.RequiresBusinessDate)
	if report.Schedule != nil {
		fmt.Fprintf(stdout, "schedule: kind=%s every=%s at=%s zone=%s catchUp=%t overlap=%s\n",
			report.Schedule.Kind, report.Schedule.Every, report.Schedule.At,
			report.Schedule.TimeZone, report.Schedule.CatchUp, report.Schedule.Overlap)
	}

	if report.Execution.Mode == "bounded-parallel" {
		fmt.Fprintf(stdout, "execution: mode=%s maxParallel=%d\n", report.Execution.Mode, report.Execution.MaxParallel)
	} else {
		fmt.Fprintf(stdout, "execution: mode=serial\n")
	}
	fmt.Fprintf(stdout, "order: %s\n", strings.Join(report.Order, " -> "))
	for _, step := range report.Steps {
		fmt.Fprintf(stdout, "  [%s] %s", step.Kind, step.ID)
		if len(step.DependsOn) > 0 {
			fmt.Fprintf(stdout, " after %s", strings.Join(step.DependsOn, ","))
		}
		if len(step.Resolved) > 0 {
			keys := make([]string, 0, len(step.Resolved))
			for name := range step.Resolved {
				keys = append(keys, name)
			}
			sort.Strings(keys)
			for _, name := range keys {
				fmt.Fprintf(stdout, " %s=%s", name, step.Resolved[name])
			}
		}
		fmt.Fprintln(stdout)
	}
	for _, warning := range report.Warnings {
		fmt.Fprintf(stdout, "warning: %s\n", warning)
	}
	for _, unchecked := range report.Unchecked {
		fmt.Fprintf(stdout, "unchecked: %s\n", unchecked)
	}
	return 0
}

func runRun(args []string, stdout, stderr io.Writer, forceResume bool) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	baseFlags(fs)
	specPath := fs.String("spec", "", "job definition (JSON)")
	baseDir := fs.String("base-dir", "", "directory paths resolve against")
	journalPath := fs.String("journal", "", "append-only run journal (JSON lines)")
	runDirRoot := fs.String("run-dir-root", "", "directory attempts are written under")
	runKey := fs.String("run-key", "", "override the run key")
	businessDate := fs.String("business-date", "", "business date (YYYY-MM-DD) for a business-date run key")
	teiBinary := fs.String("tei-binary", "", "tei executable used by tei steps (default: tei on PATH)")
	ekiURL := fs.String("eki-url", "", "EKI Control Plane base URL (default: EKI_CONTROL_URL)")
	ekiTokenEnv := fs.String("eki-token-env", "", "environment variable holding the EKI bearer token (default: EKI_CONTROL_TOKEN)")
	resume := fs.Bool("resume", forceResume, "resume the recorded attempt instead of refusing an existing run key")
	dryRun := fs.Bool("dry-run", false, "compute the resume decision without running or writing a record")
	asJSON := fs.Bool("json", false, "write one JSON run report")
	resolve := multiFlag{}
	fs.Var(&resolve, "resolve", "resolve an unknown step's effect: step=applied|not-applied (repeatable)")
	timeout := fs.Duration("timeout", 0, "bound the whole run")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	if *specPath == "" || *journalPath == "" {
		fmt.Fprintf(stderr, "-spec and -journal are required\n")
		return 2
	}
	resolutions := map[string]string{}
	for _, value := range resolve {
		parts := strings.SplitN(value, "=", 2)
		if len(parts) != 2 || (parts[1] != "applied" && parts[1] != "not-applied") {
			fmt.Fprintf(stderr, "-resolve wants step=applied|not-applied, got %q\n", value)
			return 2
		}
		resolutions[parts[0]] = parts[1]
	}
	if *dryRun {
		if !forceResume {
			fmt.Fprintf(stderr, "-dry-run is only for resume: it previews the decision instead of running\n")
			return 2
		}
		return runResumePreview(jobflow.Options{
			SpecPath: *specPath, BaseDir: *baseDir, JournalPath: *journalPath,
			RunDirRoot: *runDirRoot, RunKey: *runKey, BusinessDate: *businessDate,
			Resume: true, Resolutions: resolutions,
		}, *asJSON, stdout, stderr)
	}
	ctx := context.Background()
	if *timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *timeout)
		defer cancel()
	}
	report, err := jobflow.Run(ctx, jobflow.Options{
		SpecPath: *specPath, BaseDir: *baseDir, JournalPath: *journalPath,
		RunDirRoot: *runDirRoot, RunKey: *runKey, BusinessDate: *businessDate,
		TeiBinary: *teiBinary, Resume: *resume, Resolutions: resolutions,
		EKIURL: *ekiURL, EKITokenEnv: *ekiTokenEnv,
	})
	code := reportExitCode(report, err)
	if *asJSON {
		encodeJSON(stdout, report)
		return code
	}
	if err != nil {
		fmt.Fprintf(stderr, "run refused: %v\n", err)
		return code
	}
	fmt.Fprintf(stdout, "run %s attempt %d: %s\n", report.RunKey, report.Attempt, report.Verdict)
	for _, step := range report.Steps {
		fmt.Fprintf(stdout, "  %-4s %s", step.Status, step.ID)
		if step.Detail != "" {
			fmt.Fprintf(stdout, " 驕ｯ・ｶ郢晢ｽｻ%s", step.Detail)
		}
		fmt.Fprintln(stdout)
	}
	if report.RunDir != "" {
		fmt.Fprintf(stdout, "run directory %s\n", report.RunDir)
	}
	if report.Error != "" {
		fmt.Fprintf(stdout, "error: %s\n", report.Error)
	}
	return code
}

func runResumePreview(options jobflow.Options, asJSON bool, stdout, stderr io.Writer) int {
	report, err := jobflow.PreviewResume(options)
	if asJSON {
		encodeJSON(stdout, report)
	} else {
		fmt.Fprintf(stdout, "resume preview %s: %s next attempt %d\n", report.RunKey, report.Verdict, report.NextAttempt)
		if len(report.Carried) > 0 {
			fmt.Fprintf(stdout, "  %-8s %s\n", "carried", strings.Join(report.Carried, ","))
		}
		if len(report.Restart) > 0 {
			fmt.Fprintf(stdout, "  %-8s %s\n", "restart", strings.Join(report.Restart, ","))
		}
		if len(report.Pending) > 0 {
			fmt.Fprintf(stdout, "  %-8s %s\n", "pending", strings.Join(report.Pending, ","))
		}
		for _, detail := range report.PendingDetail {
			hints := make([]string, 0, 4)
			hints = append(hints, "status="+detail.Status)
			if detail.ExitCode != nil {
				hints = append(hints, fmt.Sprintf("exit=%d", *detail.ExitCode))
			}
			if detail.EKITaskID != "" {
				hints = append(hints, "task="+detail.EKITaskID)
			}
			if len(detail.Outputs) > 0 {
				hints = append(hints, fmt.Sprintf("outputs=%d", len(detail.Outputs)))
			}
			if detail.FanoutItems != nil {
				hints = append(hints, fmt.Sprintf("items=%d/%d unknown=%d not-run=%d",
					detail.FanoutItems.Succeeded, detail.FanoutItems.Total,
					detail.FanoutItems.Unknown, detail.FanoutItems.NotRun))
			}
			fmt.Fprintf(stdout, "  lookup   %s %s\n", detail.StepID, strings.Join(hints, " "))
		}
		if report.Error != nil {
			fmt.Fprintf(stdout, "  error: %s %s\n", report.Error.Code, report.Error.Message)
		}
	}
	if err != nil {
		if report.Verdict == jobflow.VerdictRefused {
			return 3
		}
		fmt.Fprintf(stderr, "resume preview failed: %v\n", err)
		return 1
	}
	return 0
}
func reportExitCode(report jobflow.RunReport, err error) int {
	if err != nil {
		if report.Verdict == jobflow.VerdictRefused {
			return 3
		}
		return 1
	}
	if report.Verdict == jobflow.VerdictComplete {
		return 0
	}
	return 3
}

func runVerify(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	baseFlags(fs)
	specPath := fs.String("spec", "", "job definition to compare the recorded digest with")
	journalPath := fs.String("journal", "", "run journal")
	runKey := fs.String("run-key", "", "run key to verify")
	runDir := fs.String("run-dir", "", "attempt directory (not used by the journal-backed check)")
	baseDir := fs.String("base-dir", "", "directory paths resolve against")
	asJSON := fs.Bool("json", false, "write one JSON verify report")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	report, err := jobflow.Verify(jobflow.VerifyOptions{
		SpecPath: *specPath, JournalPath: *journalPath, RunKey: *runKey, RunDir: *runDir, BaseDir: *baseDir,
	})
	if *asJSON {
		encodeJSON(stdout, report)
	} else {
		fmt.Fprintf(stdout, "verify %s attempt %d: ok=%t\n", report.RunKey, report.Attempt, report.OK)
		for _, check := range report.Checks {
			fmt.Fprintf(stdout, "  %-32s %t", check.Name, check.OK)
			if check.Detail != "" {
				fmt.Fprintf(stdout, " 驕ｯ・ｶ郢晢ｽｻ%s", check.Detail)
			}
			fmt.Fprintln(stdout)
		}
		for _, problem := range report.Problems {
			fmt.Fprintf(stdout, "problem: %s\n", problem)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "verify failed: %v\n", err)
		return 1
	}
	if !report.OK {
		return 3
	}
	return 0
}

func runStatus(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	baseFlags(fs)
	journalPath := fs.String("journal", "", "run journal")
	asJSON := fs.Bool("json", false, "write one JSON status report")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	if *journalPath == "" {
		fmt.Fprintf(stderr, "-journal is required\n")
		return 2
	}
	rows, err := jobflow.OpenJournal(*journalPath).Summaries()
	if err != nil {
		fmt.Fprintf(stderr, "read the journal: %v\n", err)
		return 1
	}
	if *asJSON {
		encodeJSON(stdout, map[string]any{
			"schemaVersion": "tei.reference.job-workflow.status/v0",
			"runs":          rows,
		})
		return 0
	}
	if len(rows) == 0 {
		fmt.Fprintln(stdout, "no runs recorded")
		return 0
	}
	for _, row := range rows {
		fmt.Fprintf(stdout, "%s attempt %d %-8s %s/%s steps=%d ok=%d failed=%d unknown=%d",
			row.RunKey, row.Attempt, row.Verdict, row.SpecID, row.SpecRevision,
			row.Steps, row.Succeeded, row.Failed, row.Unknown)
		if len(row.PendingSteps) > 0 {
			fmt.Fprintf(stdout, " resolve=%s", strings.Join(row.PendingSteps, ","))
		}
		fmt.Fprintln(stdout)
	}
	return 0
}

func runOperate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("operate", flag.ContinueOnError)
	baseFlags(fs)
	specPath := fs.String("spec", "", "job definition (JSON); omit to report the run history only")
	baseDir := fs.String("base-dir", "", "directory paths resolve against")
	journalPath := fs.String("journal", "", "run journal")
	stateDir := fs.String("state-dir", "", "directory the schedule state and lock live in")
	nowText := fs.String("now", "", "evaluate the schedule at this RFC3339 instant (default: now)")
	staleAfter := fs.Duration("stale-after", 2*time.Hour, "age after which a lock is reported stale")
	asJSON := fs.Bool("json", false, "write one JSON operations report")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	options := jobflow.OperateOptions{
		SpecPath: *specPath, BaseDir: *baseDir, JournalPath: *journalPath,
		StateDir: *stateDir, StaleAfter: *staleAfter,
	}
	if *nowText != "" {
		parsed, err := time.Parse(time.RFC3339, *nowText)
		if err != nil {
			fmt.Fprintf(stderr, "-now is not RFC3339: %v\n", err)
			return 2
		}
		options.Now = func() time.Time { return parsed }
	}
	report, err := jobflow.Operate(options)
	if *asJSON {
		encodeJSON(stdout, report)
	} else {
		fmt.Fprintf(stdout, "operate %s at %s: runs=%d lock=%t\n", report.JobID,
			report.Now.Format(time.RFC3339), len(report.Runs), report.Lock.Present)
		for _, row := range report.Runs {
			fmt.Fprintf(stdout, "  %s attempt %d %-8s steps=%d ok=%d failed=%d unknown=%d",
				row.RunKey, row.Attempt, row.Verdict, row.Steps, row.Succeeded, row.Failed, row.Unknown)
			if len(row.PendingSteps) > 0 {
				fmt.Fprintf(stdout, " resolve=%s", strings.Join(row.PendingSteps, ","))
			}
			fmt.Fprintln(stdout)
		}
		if report.Lock.Present {
			fmt.Fprintf(stdout, "  lock held by pid %d on %s since %s (stale=%t)\n",
				report.Lock.PID, report.Lock.Host, report.Lock.CreatedAt.Format(time.RFC3339), report.Lock.Stale)
		}
		if len(report.Due) > 0 {
			fmt.Fprintf(stdout, "  due now: %d occurrence(s)\n", len(report.Due))
		}
		if report.NextDue != nil {
			fmt.Fprintf(stdout, "  next due %s\n", report.NextDue.Format(time.RFC3339))
		}
		for _, problem := range report.Problems {
			fmt.Fprintf(stdout, "problem: %s\n", problem)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "operate failed: %v\n", err)
		return 1
	}
	return 0
}

func runTick(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tick", flag.ContinueOnError)
	baseFlags(fs)
	specPath := fs.String("spec", "", "job definition (JSON)")
	baseDir := fs.String("base-dir", "", "directory paths resolve against")
	journalPath := fs.String("journal", "", "run journal")
	runDirRoot := fs.String("run-dir-root", "", "directory attempts are written under")
	stateDir := fs.String("state-dir", "", "directory the schedule state and lock live in")
	teiBinary := fs.String("tei-binary", "", "tei executable used by tei steps")
	nowText := fs.String("now", "", "evaluate the schedule at this RFC3339 instant (default: now)")
	dryRun := fs.Bool("dry-run", false, "list the due occurrences without running them")
	staleAfter := fs.Duration("stale-after", 2*time.Hour, "age after which an existing schedule lock is stale")
	maxCatchUp := fs.Int("max-catchup", 100, "maximum missed occurrences one tick runs")
	asJSON := fs.Bool("json", false, "write one JSON tick report")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	if *specPath == "" || *journalPath == "" {
		fmt.Fprintf(stderr, "-spec and -journal are required\n")
		return 2
	}
	options := jobflow.TickOptions{
		SpecPath: *specPath, BaseDir: *baseDir, JournalPath: *journalPath,
		RunDirRoot: *runDirRoot, StateDir: *stateDir, TeiBinary: *teiBinary,
		DryRun: *dryRun, StaleAfter: *staleAfter, MaxCatchUp: *maxCatchUp,
	}
	if *nowText != "" {
		parsed, err := time.Parse(time.RFC3339, *nowText)
		if err != nil {
			fmt.Fprintf(stderr, "-now is not RFC3339: %v\n", err)
			return 2
		}
		options.Now = func() time.Time { return parsed }
	}
	report, err := jobflow.Tick(context.Background(), options)
	if *asJSON {
		encodeJSON(stdout, report)
	} else {
		fmt.Fprintf(stdout, "tick %s at %s: due=%d ok=%t\n", report.JobID,
			report.Now.Format(time.RFC3339), len(report.Due), report.OK)
		for _, run := range report.Runs {
			fmt.Fprintf(stdout, "  %-12s %s %s", run.Outcome, run.RunKey, run.BusinessDate)
			if run.Verdict != "" {
				fmt.Fprintf(stdout, " verdict=%s", run.Verdict)
			}
			if run.Note != "" {
				fmt.Fprintf(stdout, " 驕ｯ・ｶ郢晢ｽｻ%s", run.Note)
			}
			fmt.Fprintln(stdout)
		}
		if report.NextDue != nil {
			fmt.Fprintf(stdout, "next due %s\n", report.NextDue.Format(time.RFC3339))
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "tick failed: %v\n", err)
		return 1
	}
	if !report.OK {
		return 3
	}
	return 0
}

func runEKIObserve(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("eki-observe", flag.ContinueOnError)
	baseFlags(fs)
	submissionPath := fs.String("submission", "", "EKI admission record (eki-submission.json)")
	controlURL := fs.String("url", "", "EKI Control Plane base URL (default: EKI_CONTROL_URL)")
	tokenEnv := fs.String("token-env", "EKI_CONTROL_TOKEN", "environment variable holding the EKI bearer token")
	timeout := fs.Duration("timeout", 30*time.Second, "overall status polling bound")
	interval := fs.Duration("interval", time.Second, "status polling interval")
	asJSON := fs.Bool("json", false, "write one JSON observation")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	if *submissionPath == "" {
		fmt.Fprintf(stderr, "-submission is required\n")
		return 2
	}
	raw, err := os.ReadFile(*submissionPath)
	if err != nil {
		fmt.Fprintf(stderr, "read the admission record: %v\n", err)
		return 1
	}
	var submission jobflow.EKISubmission
	if err := json.Unmarshal(raw, &submission); err != nil {
		fmt.Fprintf(stderr, "decode the admission record: %v\n", err)
		return 1
	}
	if submission.TaskID == "" {
		fmt.Fprintf(stderr, "the admission record carries no task id\n")
		return 1
	}
	url := *controlURL
	if url == "" {
		url = os.Getenv("EKI_CONTROL_URL")
	}
	token := os.Getenv(*tokenEnv)
	observation, err := jobflow.ObserveEKITask(context.Background(), url, token, submission.TaskID, *timeout, *interval)
	if *asJSON {
		encodeJSON(stdout, observation)
	} else {
		fmt.Fprintf(stdout, "task %s state=%s terminal=%s result=%s effect=%s policy=%s promoted=%t\n",
			observation.TaskID, observation.Status.State, observation.Status.TerminalCode,
			describeResult(observation.Result), observation.ExternalEffect, observation.RetryPolicy,
			observation.AcceptancePromotedToExecution)
	}
	if err != nil {
		fmt.Fprintf(stderr, "observation failed: %v\n", err)
		return 1
	}
	return 0
}

func describeResult(result jobflow.EKITaskResultObservation) string {
	if result.Available {
		return "available"
	}
	if result.ProblemCode != "" {
		return result.ProblemCode
	}
	return fmt.Sprintf("http-%d", result.HTTPStatus)
}

func runEKIDiagnose(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("eki-diagnose", flag.ContinueOnError)
	baseFlags(fs)
	specPath := fs.String("spec", "", "job definition (JSON)")
	contractPath := fs.String("contract", "", "EKI external OpenAPI document")
	asJSON := fs.Bool("json", false, "write one JSON diagnosis")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	report, err := jobflow.DiagnoseEKI(*specPath, *contractPath)
	if *asJSON {
		encodeJSON(stdout, report)
	} else {
		fmt.Fprintf(stdout, "EKI delegation diagnosis: ok=%t\n", report.OK)
		for _, finding := range report.Findings {
			fmt.Fprintf(stdout, "  %-28s %-8s %s\n", finding.Code, finding.Level, finding.Detail)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "diagnose failed: %v\n", err)
		return 1
	}
	if !report.OK {
		return 3
	}
	return 0
}

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(value string) error {
	*m = append(*m, value)
	return nil
}
