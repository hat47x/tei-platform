package jobflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// RunSchemaVersion is the envelope version of a design or run report.
const RunSchemaVersion = "tei.reference.job-workflow.run/v0"

// Options is one invocation of the reference runner. The zero value is not a
// valid invocation: a caller names the definition and the journal it wants the
// attempt recorded in.
type Options struct {
	SpecPath     string
	BaseDir      string
	RunKey       string
	BusinessDate string
	JournalPath  string
	RunDirRoot   string
	TeiBinary    string
	EKIURL       string
	EKITokenEnv  string
	Resume       bool
	Resolutions  map[string]string
	Now          func() time.Time
	TeiStepEnv   []string
	MaxDuration  time.Duration
}

func (o Options) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

// DesignReport is the read-only answer to "what would this definition do?".
// It executes nothing and writes no journal.
type DesignReport struct {
	SchemaVersion   string           `json:"schemaVersion"`
	Mode            string           `json:"mode"`
	OK              bool             `json:"ok"`
	JobID           string           `json:"jobId"`
	Revision        string           `json:"revision"`
	SpecDigest      string           `json:"specDigest"`
	SpecRawDigest   string           `json:"specRawDigest"`
	RunKey          DesignRunKey     `json:"runKey"`
	Schedule        *ScheduleSummary `json:"schedule,omitempty"`
	Execution       ExecutionSummary `json:"execution"`
	Order           []string         `json:"order"`
	Levels          [][]string       `json:"levels"`
	Steps           []DesignStep     `json:"steps"`
	Warnings        []string         `json:"warnings,omitempty"`
	Unchecked       []string         `json:"unchecked,omitempty"`
	AuthorityLimits []string         `json:"authorityLimits"`
	Error           *Failure         `json:"error,omitempty"`
}

// DesignRunKey says how the run key is chosen and whether a caller must supply
// the business date.
type DesignRunKey struct {
	Source               string `json:"source"`
	Value                string `json:"value,omitempty"`
	RequiresBusinessDate bool   `json:"requiresBusinessDate"`
}

// ScheduleSummary is the design-time schedule reading.
type ScheduleSummary struct {
	Kind     string `json:"kind"`
	Every    string `json:"every,omitempty"`
	At       string `json:"at,omitempty"`
	Cron     string `json:"cron,omitempty"`
	TimeZone string `json:"timeZone,omitempty"`
	CatchUp  bool   `json:"catchUp,omitempty"`
	Overlap  string `json:"overlap,omitempty"`
}

// ExecutionSummary states whether ready steps will be dispatched serially or
// through a bounded worker set. It describes the selected local runner only; it
// is not a claim about external workers or a distributed lock.
type ExecutionSummary struct {
	Mode        string `json:"mode"`
	MaxParallel int    `json:"maxParallel"`
}

// DesignStep is one step with its resolved paths. The resolution is against the
// definition's directory; it is what the runner would use.
type DesignStep struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind"`
	DependsOn []string          `json:"dependsOn,omitempty"`
	Resolved  map[string]string `json:"resolved,omitempty"`
	Outputs   []Output          `json:"outputs,omitempty"`
	Timeout   string            `json:"timeout,omitempty"`
	Shell     bool              `json:"shell,omitempty"`
}

// Failure is the typed error envelope every report uses. A failure is not a
// verdict: a refused run has a verdict and may have no failure.
type Failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// RunReport is one attempt's answer.
type RunReport struct {
	SchemaVersion   string           `json:"schemaVersion"`
	Mode            string           `json:"mode"`
	OK              bool             `json:"ok"`
	Verdict         string           `json:"verdict"`
	RunKey          string           `json:"runKey"`
	Attempt         int              `json:"attempt"`
	ResumeOf        int              `json:"resumeOf,omitempty"`
	SpecID          string           `json:"specId"`
	SpecRevision    string           `json:"specRevision"`
	SpecDigest      string           `json:"specDigest"`
	BusinessDate    string           `json:"businessDate,omitempty"`
	RunDir          string           `json:"runDir"`
	Execution       ExecutionSummary `json:"execution"`
	JournalPath     string           `json:"journalPath,omitempty"`
	Steps           []StepRecord     `json:"steps"`
	Outputs         []OutputRecord   `json:"outputs,omitempty"`
	Error           string           `json:"error,omitempty"`
	Unchecked       []string         `json:"unchecked,omitempty"`
	AuthorityLimits []string         `json:"authorityLimits"`
}

// authorityLimits is repeated on every answer so a reader does not treat an
// exit code as a business result.
var authorityLimits = []string{
	"an-exit-code-is-not-a-business-result",
	"a-verified-publication-is-not-a-consumer-read",
	"design-is-not-an-admission-or-reservation",
	"the-tei-job-command-name-is-not-adopted",
	"no-real-database-was-read-or-written-by-this-reference",
}

func executionSummary(spec Spec) ExecutionSummary {
	limit := spec.Limits.MaxParallel
	if limit <= 1 {
		return ExecutionSummary{Mode: "serial", MaxParallel: 1}
	}
	return ExecutionSummary{Mode: "bounded-parallel", MaxParallel: limit}
}

func failureReport(code, format string, args ...any) RunReport {
	return RunReport{
		SchemaVersion: RunSchemaVersion, Mode: "run", OK: false, Verdict: VerdictRefused,
		Execution: ExecutionSummary{Mode: "serial", MaxParallel: 1},
		Error:     fmt.Sprintf(format, args...), AuthorityLimits: authorityLimits,
	}
}

// Design validates a definition and reports the plan without side effects.
func Design(options Options) (DesignReport, error) {
	spec, raw, specPath, err := loadFrom(options)
	if err != nil {
		return DesignReport{SchemaVersion: RunSchemaVersion, Mode: "design", Error: failureFrom(err), AuthorityLimits: authorityLimits}, err
	}
	digest, err := spec.Digest()
	if err != nil {
		return DesignReport{}, err
	}
	order, levels, err := spec.Order()
	if err != nil {
		return DesignReport{}, err
	}
	baseDir := baseDirOf(options, specPath)
	report := DesignReport{
		SchemaVersion:   RunSchemaVersion,
		Mode:            "design",
		OK:              true,
		JobID:           spec.ID,
		Revision:        spec.Revision,
		SpecDigest:      digest,
		SpecRawDigest:   RawDigest(raw),
		Execution:       executionSummary(spec),
		Order:           order,
		Levels:          levels,
		Warnings:        spec.Warnings(),
		AuthorityLimits: authorityLimits,
	}
	report.RunKey = DesignRunKey{
		Source:               normalizedRunKeySource(spec),
		Value:                spec.RunKey.Value,
		RequiresBusinessDate: spec.RunKey.Source == RunKeyBusinessDate && spec.RunKey.Value == "",
	}
	if spec.Schedule != nil {
		report.Schedule = &ScheduleSummary{
			Kind: spec.Schedule.Kind, Every: spec.Schedule.Every, At: spec.Schedule.At, Cron: spec.Schedule.Cron,
			TimeZone: spec.Schedule.TimeZone, CatchUp: spec.Schedule.CatchUp, Overlap: spec.Schedule.Overlap,
		}
	}
	for _, step := range spec.Steps {
		resolved := map[string]string{}
		for field, value := range stepResolvedFields(step) {
			if value == "" {
				continue
			}
			if strings.Contains(value, "{{") {
				// A runtime placeholder is not resolved by `design`: it names
				// a value that only exists when an attempt runs. Resolving it
				// against the definition directory would report a path that
				// the run will never use.
				resolved[field] = value
				continue
			}
			path, resolveErr := spec.ResolvePath(value, baseDir)
			if resolveErr != nil {
				return DesignReport{}, fmt.Errorf("step %q %s: %w", step.ID, field, resolveErr)
			}
			resolved[field] = path
		}
		report.Steps = append(report.Steps, DesignStep{
			ID: step.ID, Kind: step.Kind, DependsOn: step.DependsOn, Resolved: resolved,
			Outputs: step.Outputs, Timeout: step.Timeout, Shell: step.Shell,
		})
	}
	if spec.Schedule == nil {
		report.Unchecked = append(report.Unchecked, "no-schedule-declared")
	}
	if spec.Limits.MaxSteps == 0 {
		report.Unchecked = append(report.Unchecked, "step-count-not-declared")
	}
	if spec.Limits.MaxParallel == 0 {
		report.Unchecked = append(report.Unchecked, "parallel-limit-not-declared-defaults-to-serial")
	}
	if spec.Limits.MaxDuration == "" {
		report.Unchecked = append(report.Unchecked, "run-duration-is-not-bounded")
	}
	sort.Strings(report.Unchecked)
	return report, nil
}

func stepResolvedFields(step Step) map[string]string {
	return map[string]string{
		"workspace": step.Workspace,
		"input":     step.Input,
		"rates":     step.Rates,
		"expected":  step.Expected,
		"outDir":    step.OutDir,
		"dir":       step.Dir,
		"itemsFile": step.ItemsFile,
	}
}

func normalizedRunKeySource(spec Spec) string {
	if spec.RunKey.Source == "" {
		return RunKeyFixed
	}
	return spec.RunKey.Source
}

func loadFrom(options Options) (Spec, []byte, string, error) {
	if strings.TrimSpace(options.SpecPath) == "" {
		return Spec{}, nil, "", fmt.Errorf("a job definition path is required")
	}
	specPath, err := filepath.Abs(options.SpecPath)
	if err != nil {
		return Spec{}, nil, "", fmt.Errorf("resolve the job definition path: %w", err)
	}
	spec, raw, err := LoadSpec(specPath)
	if err != nil {
		return Spec{}, raw, specPath, err
	}
	return spec, raw, specPath, nil
}

func effectiveBaseDir(options Options) string {
	baseDir := options.BaseDir
	if baseDir == "" {
		if options.SpecPath == "" {
			return ""
		}
		if specPath, err := filepath.Abs(options.SpecPath); err == nil {
			return filepath.Dir(specPath)
		}
		return filepath.Dir(options.SpecPath)
	}
	if abs, err := filepath.Abs(baseDir); err == nil {
		return abs
	}
	return baseDir
}

func baseDirOf(options Options, specPath string) string {
	if options.BaseDir != "" {
		return effectiveBaseDir(options)
	}
	abs, err := filepath.Abs(specPath)
	if err != nil {
		return filepath.Dir(specPath)
	}
	return filepath.Dir(abs)
}

func failureFrom(err error) *Failure {
	code := "JOB_DEFINITION_INVALID"
	var typed *TypedError
	if asTyped(err, &typed) {
		code = typed.Code
	}
	return &Failure{Code: code, Message: err.Error()}
}

// TypedError carries a stable code alongside the message, so a refusal can be
// read by a machine without matching prose.
type TypedError struct {
	Code    string
	Message string
}

func (e *TypedError) Error() string { return e.Message }

func asTyped(err error, target **TypedError) bool {
	for err != nil {
		if typed, ok := err.(*TypedError); ok {
			*target = typed
			return true
		}
		type unwrapper interface{ Unwrap() error }
		unwrapped, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = unwrapped.Unwrap()
	}
	return false
}

func refused(code, format string, args ...any) error {
	return &TypedError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Run executes one attempt. A refusal is returned as an error with a stable
// code; a run that happened is reported even when its verdict is not complete,
// so a caller reads the steps instead of a collapsed error.
func Run(ctx context.Context, options Options) (RunReport, error) {
	spec, raw, specPath, err := loadFrom(options)
	if err != nil {
		return failureReport("JOB_DEFINITION_INVALID", "%v", err), err
	}
	digest, err := spec.Digest()
	if err != nil {
		return failureReport("JOB_DIGEST_FAILED", "%v", err), err
	}
	baseDir := baseDirOf(options, specPath)
	// Resume evidence paths must use the same effective base directory as the
	// original attempt, including when -spec was relative and -base-dir omitted.
	options.BaseDir = baseDir
	if bound := runDurationBound(spec, options.MaxDuration); bound > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, bound)
		defer cancel()
	}
	runKey, businessDate, err := resolveRunKey(spec, options)
	if err != nil {
		return failureReport("RUN_KEY_INVALID", "%v", err), err
	}
	if spec.Limits.MaxSteps > 0 && len(spec.Steps) > spec.Limits.MaxSteps {
		err := refused("STEP_LIMIT_EXCEEDED", "the definition declares %d steps, limits.maxSteps is %d", len(spec.Steps), spec.Limits.MaxSteps)
		return failureReport("STEP_LIMIT_EXCEEDED", "%v", err), err
	}

	journal := OpenJournal(options.JournalPath)
	if options.JournalPath == "" {
		err := refused("JOURNAL_REQUIRED", "a run must be recorded in a journal (-journal); without it a later attempt cannot tell what happened")
		return failureReport("JOURNAL_REQUIRED", "%v", err), err
	}
	// One attempt per journal at a time. Without this, two concurrent resumes
	// can both read the same prior record, choose the same attempt number and
	// execute the same effects into the same directory.
	var runLock RunLock
	if options.JournalPath != "" {
		lock, held, _, lockErr := AcquireLockFile(options.JournalPath+".run.lock", runKey, 24*time.Hour)
		if lockErr != nil {
			err := refused("RUN_LOCK_FAILED", "take the run lock: %v", lockErr)
			return failureReport("RUN_LOCK_FAILED", "%v", err), err
		}
		if held {
			err := refused("RUN_LOCKED", "another attempt is already running against the journal %q", options.JournalPath)
			return failureReport("RUN_LOCKED", "%v", err), err
		}
		runLock = lock
		defer runLock.Release()
	}
	prior, hasPrior, err := journal.LastForRunKey(runKey)
	if err != nil {
		return failureReport("JOURNAL_UNREADABLE", "%v", err), err
	}

	attempt := 1
	resumeOf := 0
	carried := map[string]StepRecord{}
	restart := map[string]bool{}
	if hasPrior {
		decision, decisionErr := decideResume(spec, digest, prior, options)
		if decisionErr != nil {
			report := failureReport("", "%v", decisionErr)
			if typed := (*TypedError)(nil); asTyped(decisionErr, &typed) {
				report.Verdict = VerdictRefused
				report.Error = typed.Message
			}
			report.RunKey = runKey
			report.SpecID = spec.ID
			report.SpecRevision = spec.Revision
			report.SpecDigest = digest
			report.JournalPath = options.JournalPath
			return report, decisionErr
		}
		if !options.Resume {
			err := refused("RUN_KEY_ALREADY_RECORDED", "run %q already has attempt %d (verdict %s); a new run with the same key is refused without -resume, so a completed or unfinished attempt is not silently repeated", runKey, prior.Attempt, prior.Verdict)
			report := failureReport("RUN_KEY_ALREADY_RECORDED", "%v", err)
			report.RunKey = runKey
			report.SpecID = spec.ID
			report.SpecRevision = spec.Revision
			report.SpecDigest = digest
			report.JournalPath = options.JournalPath
			report.ResumeOf = prior.Attempt
			return report, err
		}
		attempt = prior.Attempt + 1
		resumeOf = prior.Attempt
		carried = decision.carried
		restart = decision.restart
	}

	runDir := filepath.Join(runRootOf(options, baseDir), sanitizeRunKey(runKey), fmt.Sprintf("attempt-%d", attempt))
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return failureReport("RUN_DIR_FAILED", "create the run directory: %v", err), err
	}
	execution := &runExecution{
		options: options, spec: spec, specDigest: digest, baseDir: baseDir,
		runKey: runKey, businessDate: businessDate, runDir: runDir,
		attempt: attempt, resumeOf: resumeOf, now: options.now, journal: journal,
		carried: carried, restart: restart, startedAt: options.now(),
		stepTimes: make(map[string]stepTiming, len(spec.Steps)),
	}
	if spec.Limits.MaxParallel > 1 {
		_, levels, orderErr := spec.Order()
		if orderErr != nil {
			return failureReport("JOB_ORDER_FAILED", "%v", orderErr), orderErr
		}
		for _, level := range levels {
			var candidates []Step
			for _, id := range level {
				if _, ok := carried[id]; ok {
					continue
				}
				step, ok := spec.StepByID(id)
				if !ok {
					return failureReport("JOB_ORDER_FAILED", "dependency order refers to undeclared step %q", id), refused("JOB_ORDER_FAILED", "dependency order refers to undeclared step %q", id)
				}
				candidates = append(candidates, step)
			}
			if collision := outputCollisionForSpec(candidates, spec, runKey, runDir, baseDir, attempt, digest, businessDate); collision != "" {
				err := refused("STEP_OUTPUT_COLLISION", "%s", collision)
				return failureReport("STEP_OUTPUT_COLLISION", "%v", err), err
			}
		}
	}
	return execution.run(ctx, raw)
}

type resumeDecision struct {
	carried map[string]StepRecord
	restart map[string]bool
}

// verifyDeclaredOutputEvidence requires an applied resolution to carry only
// outputs that were observed for the sender's original attempt. An operator's
// answer about the external effect does not manufacture missing file evidence.
func verifyDeclaredOutputEvidence(spec Spec, recorded StepRecord, prior RunRecord, baseDir string) error {
	definition, ok := spec.StepByID(recorded.ID)
	if !ok {
		return fmt.Errorf("step is not in the current definition")
	}
	if len(definition.Outputs) == 0 {
		return nil
	}
	if recorded.Status != StepRunning && recorded.Status != StepUnknown && recorded.Status != StepDelegated {
		return nil
	}
	observed := make(map[string]OutputRecord, len(recorded.Outputs))
	for _, output := range recorded.Outputs {
		if _, duplicate := observed[output.Name]; duplicate {
			return fmt.Errorf("output %q has duplicate recorded evidence", output.Name)
		}
		observed[output.Name] = output
	}
	for _, declared := range definition.Outputs {
		output, found := observed[declared.Name]
		if !found {
			return fmt.Errorf("declared output %q has no observation in attempt %d", declared.Name, prior.Attempt)
		}
		if output.Error != "" {
			return fmt.Errorf("declared output %q was not observed in attempt %d: %s", declared.Name, prior.Attempt, output.Error)
		}
		path := spec.Expand(declared.Path, prior.RunKey, prior.RunDir, baseDir, recorded.ID, prior.Attempt, prior.SpecRevision, prior.BusinessDate)
		path, err := spec.ResolvePath(path, baseDir)
		if err != nil {
			return fmt.Errorf("declared output %q path cannot be resolved for attempt %d: %w", declared.Name, prior.Attempt, err)
		}
		if !samePath(path, output.Path) {
			return fmt.Errorf("declared output %q was recorded at %q, expected %q for attempt %d", declared.Name, output.Path, path, prior.Attempt)
		}
		current, err := observeOutput(declared.Name, path)
		if err != nil {
			return fmt.Errorf("declared output %q cannot be re-observed: %w", declared.Name, err)
		}
		if current.Digest != output.Digest || current.Bytes != output.Bytes {
			return fmt.Errorf("declared output %q changed since attempt %d", declared.Name, prior.Attempt)
		}
	}
	return nil
}

// pendingResolutionSteps names the steps whose earlier attempt ended without
// saying whether the effect was applied and for which the caller supplied no
// resolution. The ETL slice is excluded because a pure conversion can be rerun
// safely. The list is the operator's lookup target; it is not an answer.
func pendingResolutionSteps(spec Spec, prior RunRecord, options Options) []string {
	var unknown []string
	for _, step := range prior.Steps {
		switch step.Status {
		case StepUnknown, StepRunning, StepDelegated:
			resolution := strings.TrimSpace(options.Resolutions[step.ID])
			if resolution == "applied" || resolution == "not-applied" {
				continue
			}
			if step.Kind == KindETL {
				continue
			}
			unknown = append(unknown, step.ID)
		}
	}
	sort.Strings(unknown)
	return unknown
}
func decideResume(spec Spec, digest string, prior RunRecord, options Options) (resumeDecision, error) {
	if prior.Verdict == VerdictComplete {
		return resumeDecision{}, refused("RUN_COMPLETED", "run %q attempt %d is already complete; a completed run is not resumed", prior.RunKey, prior.Attempt)
	}
	if prior.SpecDigest != digest {
		return resumeDecision{}, refused("DEFINITION_CHANGED", "run %q was recorded under definition digest %s, the current definition is %s; the same run key is not resumed across a changed definition", prior.RunKey, prior.SpecDigest, digest)
	}
	decision := resumeDecision{carried: map[string]StepRecord{}, restart: map[string]bool{}}
	for _, step := range prior.Steps {
		switch step.Status {
		case StepSucceeded:
			decision.carried[step.ID] = step
		case StepUnknown, StepRunning, StepDelegated:
			// A step recorded as running, unknown or delegated may have
			// applied its effect before the journal got the next record. It is
			// treated exactly like an unknown step: a resolution is required
			// unless the step is a pure conversion that can safely run again.
			resolution := strings.TrimSpace(options.Resolutions[step.ID])
			switch resolution {
			case "applied":
				if step.Kind == KindEKI {
					// Resolving the submission cannot prove the delegated task ran.
					return resumeDecision{}, refused("EFFECT_UNKNOWN", "EKI step %q has no observed execution result; resolving submission as applied does not complete the task", step.ID)
				}
				if step.Kind == KindFanout {
					// Per-item evidence cannot be summarised into one "applied" answer.
					return resumeDecision{}, refused("EFFECT_UNKNOWN", "fanout step %q has per-item outcomes; %q does not prove every item landed. Fix the items outside the runner or resolve the step as not-applied to rerun it", step.ID, "applied")
				}
				baseDir := effectiveBaseDir(options)
				if err := verifyDeclaredOutputEvidence(spec, step, prior, baseDir); err != nil {
					return resumeDecision{}, refused("OUTPUT_CHANGED", "step %q cannot be carried as applied: %v", step.ID, err)
				}
				step.Status = StepSucceeded
				step.Detail = "resolved-applied"
				// The lookup answered the question the "unknown" state
				// existed for. Keeping EffectState unknown here would make
				// the carried-step check refuse the very resolution the
				// operator supplied.
				step.EffectState = "resolved-applied"
				decision.carried[step.ID] = step
			case "not-applied":
				decision.restart[step.ID] = true
			default:
				if step.Kind == KindETL {
					// The ETL slice is a pure conversion; rerunning it is safe
					// and its publication refuses to overwrite different bytes.
					decision.restart[step.ID] = true
					continue
				}
			}
		}
	}
	if unknown := pendingResolutionSteps(spec, prior, options); len(unknown) > 0 {
		return resumeDecision{}, refused("EFFECT_UNKNOWN", "run %q has steps whose earlier attempt ended without saying whether the effect was applied: %s; look each one up and pass -resolve <step>=applied|not-applied before resuming", prior.RunKey, strings.Join(unknown, ", "))
	}
	for id := range options.Resolutions {
		foundStep := false
		for _, step := range prior.Steps {
			if step.ID == id {
				foundStep = true
				break
			}
		}
		if !foundStep {
			return resumeDecision{}, refused("RESOLVE_UNKNOWN_STEP", "-resolve names step %q, which is not in run %q attempt %d", id, prior.RunKey, prior.Attempt)
		}
	}
	// A carried step is only carried if what it produced is still there and
	// still the same bytes. Carrying a step whose output changed would let the
	// resumed run report work it did not observe.
	for id, step := range decision.carried {
		if step.EffectState == "unknown" {
			return resumeDecision{}, refused("EFFECT_UNKNOWN", "step %q is carried but its effect state is unknown", id)
		}
		for _, output := range step.Outputs {
			if output.Error != "" {
				return resumeDecision{}, refused("OUTPUT_CHANGED", "step %q output %q was not observed in the earlier attempt (%s); it is not carried", id, output.Name, output.Error)
			}
			observed, observeErr := observeOutput(output.Name, output.Path)
			if observeErr != nil {
				return resumeDecision{}, refused("OUTPUT_CHANGED", "step %q output %q cannot be re-observed (%s); it is not carried", id, output.Name, observeErr)
			}
			if observed.Digest != output.Digest || observed.Bytes != output.Bytes {
				return resumeDecision{}, refused("OUTPUT_CHANGED", "step %q output %q changed since attempt %d; it is not carried", id, output.Name, prior.Attempt)
			}
			if output.Name == "items" && step.Kind == KindFanout {
				// A fan-out step's aggregate names the per-item stream digests.
				// Carrying only the aggregate digest would let a changed item
				// stream ride along into the resumed attempt.
				ok, detail, problems := verifyFanoutItems(id, output.Path)
				if !ok {
					return resumeDecision{}, refused("OUTPUT_CHANGED", "step %q fanout items are not carried: %s (%s)", id, detail, strings.Join(problems, "; "))
				}
			}
		}
	}
	return decision, nil
}

func resolveRunKey(spec Spec, options Options) (string, string, error) {
	if options.RunKey != "" {
		if strings.ContainsAny(options.RunKey, `/\:*?"<>|`) || strings.Contains(options.RunKey, "..") {
			return "", "", fmt.Errorf("run key %q contains a path separator or traversal", options.RunKey)
		}
		return options.RunKey, options.BusinessDate, nil
	}
	if normalizedRunKeySource(spec) == RunKeyFixed {
		return spec.RunKey.Value, "", nil
	}
	date := options.BusinessDate
	if date == "" {
		date = spec.RunKey.Value
	}
	if date == "" {
		return "", "", refused("BUSINESS_DATE_REQUIRED", "runKey.source is business-date and the definition names no date; pass -business-date YYYY-MM-DD")
	}
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		return "", "", fmt.Errorf("business date %q is not YYYY-MM-DD: %w", date, err)
	}
	return parsed.Format("2006-01-02"), date, nil
}

func runDurationBound(spec Spec, option time.Duration) time.Duration {
	bound := option
	if spec.Limits.MaxDuration != "" {
		if declared, err := time.ParseDuration(spec.Limits.MaxDuration); err == nil {
			if bound == 0 || declared < bound {
				bound = declared
			}
		}
	}
	return bound
}

func runRootOf(options Options, baseDir string) string {
	if options.RunDirRoot != "" {
		if abs, err := filepath.Abs(options.RunDirRoot); err == nil {
			return abs
		}
		return options.RunDirRoot
	}
	return filepath.Join(baseDir, "runs")
}

func sanitizeRunKey(runKey string) string {
	replacer := strings.NewReplacer("/", "_", `\`, "_", ":", "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_")
	cleaned := replacer.Replace(runKey)
	// Windows treats trailing dots/spaces as aliases, and its file system is
	// case-insensitive. A digest suffix keeps distinct run keys in distinct
	// directories, so "run" and "run." or "Run" cannot overwrite each other.
	cleaned = strings.TrimRight(cleaned, ". ")
	if cleaned == "" {
		cleaned = "run"
	}
	reserved := map[string]bool{"con": true, "prn": true, "aux": true, "nul": true,
		"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
		"com6": true, "com7": true, "com8": true, "com9": true,
		"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
		"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true}
	if reserved[strings.ToLower(cleaned)] {
		cleaned = "_" + cleaned
	}
	sum := sha256.Sum256([]byte(runKey))
	return cleaned + "-" + hex.EncodeToString(sum[:6])
}

type runExecution struct {
	options      Options
	spec         Spec
	specDigest   string
	baseDir      string
	runKey       string
	businessDate string
	runDir       string
	attempt      int
	resumeOf     int
	startedAt    time.Time
	now          func() time.Time
	journal      Journal
	carried      map[string]StepRecord
	restart      map[string]bool
	states       map[string]StepRecord
	order        []string
	stepTimes    map[string]stepTiming
	journalMu    sync.Mutex
}

type stepTiming struct {
	started  time.Time
	finished time.Time
}

func (e *runExecution) run(ctx context.Context, raw []byte) (RunReport, error) {
	steps, err := e.spec.SortSteps()
	if err != nil {
		return failureReport("JOB_ORDER_FAILED", "%v", err), err
	}
	e.states = make(map[string]StepRecord, len(steps))
	for _, step := range steps {
		if record, ok := e.carried[step.ID]; ok {
			record.Status = StepSucceeded
			e.states[step.ID] = record
			continue
		}
		e.states[step.ID] = StepRecord{ID: step.ID, Kind: step.Kind, Status: StepNotReached}
	}
	e.order = make([]string, 0, len(steps))

	record := e.baseRecord()
	record.Steps = e.stepRecords()
	if err := e.appendJournal(record); err != nil {
		return failureReport("JOURNAL_WRITE_FAILED", "record the attempt start: %v", err), err
	}

	var firstError string
	_, levels, err := e.spec.Order()
	if err != nil {
		return failureReport("JOB_ORDER_FAILED", "%v", err), err
	}
	for _, level := range levels {
		if ctx.Err() != nil {
			firstError = "context cancelled"
			break
		}
		var ready []Step
		for _, id := range level {
			step, ok := e.spec.StepByID(id)
			if !ok {
				firstError = fmt.Sprintf("dependency order refers to undeclared step %q", id)
				break
			}
			state := e.states[id]
			if state.Status == StepSucceeded {
				continue
			}
			if reason := e.dependencyBlocked(step); reason != "" {
				state.Status = StepBlocked
				state.Detail = reason
				e.states[id] = state
				e.order = append(e.order, id)
				if firstError == "" {
					firstError = reason
				}
				continue
			}
			ready = append(ready, step)
		}
		if firstError != "" {
			break
		}
		if len(ready) == 0 {
			continue
		}
		if e.spec.Limits.MaxParallel > 1 {
			if collision := e.parallelOutputCollision(ready); collision != "" {
				err := refused("STEP_OUTPUT_COLLISION", "%s", collision)
				return failureReport("STEP_OUTPUT_COLLISION", "%v", err), err
			}
		}
		limit := e.spec.Limits.MaxParallel
		if limit < 1 {
			limit = 1
		}
		for start := 0; start < len(ready); start += limit {
			if ctx.Err() != nil {
				firstError = "context cancelled"
				break
			}
			end := start + limit
			if end > len(ready) {
				end = len(ready)
			}
			chunk := ready[start:end]
			for _, step := range chunk {
				state := e.states[step.ID]
				state.Status = StepRunning
				state.StartedAt = time.Now()
				e.states[step.ID] = state
				e.stepTimes[step.ID] = stepTiming{started: state.StartedAt}
			}
			record.Steps = e.stepRecords()
			if err := e.appendJournal(record); err != nil {
				return failureReport("JOURNAL_WRITE_FAILED", "record ready dependency-level steps: %v", err), err
			}
			outcomes := e.executeWave(ctx, chunk)
			for _, step := range chunk {
				outcome := outcomes[step.ID]
				timing := e.stepTimes[step.ID]
				final := StepRecord{ID: step.ID, Kind: step.Kind, Status: outcome.status, StartedAt: timing.started, FinishedAt: timing.finished,
					DurationMS: timing.finished.Sub(timing.started).Milliseconds(), Detail: outcome.detail, ExitCode: outcome.exitCode,
					Outputs: outcome.outputs, Diagnostics: outcome.diagnostics, EffectState: outcome.effectState, PublicationDir: outcome.publicationDir}
				if final.Status == StepFailed && outcome.effectState == "unknown" {
					final.Status = StepUnknown
				}
				e.states[step.ID] = final
				e.order = append(e.order, step.ID)
				if final.Status != StepSucceeded && final.Status != StepDelegated && firstError == "" {
					if final.Detail != "" {
						firstError = fmt.Sprintf("step %q %s: %s", step.ID, final.Status, final.Detail)
					} else {
						firstError = fmt.Sprintf("step %q %s", step.ID, final.Status)
					}
				}
			}
			record.Steps = e.stepRecords()
			if err := e.appendJournal(record); err != nil {
				return failureReport("JOURNAL_WRITE_FAILED", "record finished dependency-level steps: %v", err), err
			}
			if hasFailedStep(e.states, chunk) {
				break
			}
		}
		if firstError != "" || hasFailedStep(e.states, ready) {
			break
		}
	}

	verdict := VerdictComplete
	delegated := false
	if firstError != "" {
		verdict = VerdictFailed
	}
	for _, state := range e.states {
		if state.Status == StepUnknown {
			verdict = VerdictFailed
		}
		if state.Status == StepDelegated {
			delegated = true
		}
	}
	if delegated && verdict == VerdictComplete {
		// A workflow whose step was only admitted by an external execution
		// environment is not complete: the work itself was not observed.
		verdict = VerdictPartial
	}
	record = e.baseRecord()
	record.Verdict = verdict
	record.FinishedAt = e.now()
	record.Steps = e.stepRecords()
	record.Outputs = e.allOutputs()
	if firstError != "" {
		record.Error = firstError
	}
	if err := e.appendJournal(record); err != nil {
		return failureReport("JOURNAL_WRITE_FAILED", "record the final verdict: %v", err), err
	}

	report := RunReport{
		SchemaVersion:   RunSchemaVersion,
		Mode:            "run",
		OK:              verdict == VerdictComplete,
		Verdict:         verdict,
		RunKey:          e.runKey,
		Attempt:         e.attempt,
		ResumeOf:        e.resumeOf,
		SpecID:          e.spec.ID,
		SpecRevision:    e.spec.Revision,
		SpecDigest:      e.specDigest,
		BusinessDate:    e.businessDate,
		RunDir:          e.runDir,
		Execution:       executionSummary(e.spec),
		JournalPath:     e.options.JournalPath,
		Steps:           e.stepRecords(),
		Outputs:         e.allOutputs(),
		Error:           firstError,
		Unchecked:       e.unchecked(),
		AuthorityLimits: authorityLimits,
	}
	return report, nil
}

func (e *runExecution) baseRecord() RunRecord {
	return RunRecord{
		SchemaVersion: JournalSchemaVersion,
		RunKey:        e.runKey,
		SpecID:        e.spec.ID,
		SpecRevision:  e.spec.Revision,
		SpecDigest:    e.specDigest,
		BusinessDate:  e.businessDate,
		RunDir:        e.runDir,
		Attempt:       e.attempt,
		StartedAt:     e.startedAt,
		Verdict:       VerdictRunning,
		ResumeOf:      e.resumeOf,
	}
}

func (e *runExecution) stepRecords() []StepRecord {
	records := make([]StepRecord, 0, len(e.spec.Steps))
	for _, id := range e.declaredOrder() {
		records = append(records, e.states[id])
	}
	return records
}

func (e *runExecution) declaredOrder() []string {
	// Dependency order, with not-yet-reached steps after executed ones so a
	// reader sees progress in the order it happened.
	var order []string
	seen := map[string]bool{}
	for _, id := range e.order {
		if !seen[id] {
			order = append(order, id)
			seen[id] = true
		}
	}
	for _, step := range e.spec.Steps {
		if !seen[step.ID] {
			order = append(order, step.ID)
			seen[step.ID] = true
		}
	}
	return order
}

func (e *runExecution) appendJournal(record RunRecord) error {
	e.journalMu.Lock()
	defer e.journalMu.Unlock()
	return e.journal.Append(record)
}

type stepExecutionResult struct {
	id       string
	outcome  stepOutcome
	started  time.Time
	finished time.Time
}

func (e *runExecution) executeWave(ctx context.Context, steps []Step) map[string]stepOutcome {
	limit := e.spec.Limits.MaxParallel
	if limit < 1 {
		limit = 1
	}
	outcomes := make(map[string]stepOutcome, len(steps))
	if limit > len(steps) {
		limit = len(steps)
	}
	results := make(chan stepExecutionResult, len(steps))
	var workers sync.WaitGroup
	for start := 0; start < len(steps); start += limit {
		end := start + limit
		if end > len(steps) {
			end = len(steps)
		}
		chunk := steps[start:end]
		for _, step := range chunk {
			step := step
			workers.Add(1)
			go func() {
				defer workers.Done()
				started := time.Now()
				outcome := e.executeStep(ctx, step)
				finished := time.Now()
				results <- stepExecutionResult{id: step.ID, outcome: outcome, started: started, finished: finished}
			}()
		}
		workers.Wait()
	}
	close(results)
	for result := range results {
		outcomes[result.id] = result.outcome
		e.stepTimes[result.id] = stepTiming{started: result.started, finished: result.finished}
	}
	return outcomes
}

func hasFailedStep(states map[string]StepRecord, steps []Step) bool {
	for _, step := range steps {
		status := states[step.ID].Status
		if status == StepFailed || status == StepUnknown {
			return true
		}
	}
	return false
}

type outputResource struct {
	stepID string
	path   string
	dir    bool
}

// resolveExistingPathPrefix resolves every existing prefix of a not-yet-created
// output path. This catches symlink aliases while retaining a lexical suffix for
// the file or directories the step intends to create.
func resolveExistingPathPrefix(path string) string {
	clean := filepath.Clean(path)
	current := clean
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for index := len(suffix) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, suffix[index])
			}
			return filepath.Clean(resolved)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return clean
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}

func outputCollisionForSpec(steps []Step, spec Spec, runKey, runDir, baseDir string, attempt int, specDigest, businessDate string) string {
	var resources []outputResource
	add := func(step Step, value string, isDir bool, label string) string {
		expanded := spec.Expand(value, runKey, runDir, baseDir, step.ID, attempt, specDigest, businessDate)
		path, err := spec.ResolvePath(expanded, baseDir)
		if err != nil {
			return fmt.Sprintf("step %q %s cannot be resolved before parallel execution: %v", step.ID, label, err)
		}
		canonical := resolveExistingPathPrefix(filepath.Clean(path))
		for _, prior := range resources {
			if prior.stepID == step.ID {
				continue
			}
			if pathsOverlap(prior.path, prior.dir, canonical, isDir) {
				return fmt.Sprintf("steps %q and %q declare overlapping output paths (%q and %q) in one parallel level", prior.stepID, step.ID, prior.path, canonical)
			}
		}
		resources = append(resources, outputResource{stepID: step.ID, path: canonical, dir: isDir})
		return ""
	}
	for _, step := range steps {
		if step.Kind == KindETL {
			if message := add(step, step.OutDir, true, "ETL output directory"); message != "" {
				return message
			}
		}
		for _, output := range step.Outputs {
			if message := add(step, output.Path, false, fmt.Sprintf("output %q", output.Name)); message != "" {
				return message
			}
		}
	}
	return ""
}

func pathsOverlap(left string, leftDir bool, right string, rightDir bool) bool {
	if samePath(left, right) {
		return true
	}
	if runtime.GOOS == "windows" {
		if leftDir == rightDir && strings.EqualFold(left, right) {
			leftInfo, leftErr := os.Stat(left)
			rightInfo, rightErr := os.Stat(right)
			if leftErr == nil && rightErr == nil {
				return os.SameFile(leftInfo, rightInfo)
			}
			// An output may not exist during preflight. If the filesystem cannot
			// yet prove case-only names are distinct, refuse the possible alias.
			return true
		}
		if leftDir != rightDir {
			// Directory declarations reserve their descendants. Compare that
			// namespace case-insensitively even on case-sensitive NTFS folders.
			left = strings.ToLower(left)
			right = strings.ToLower(right)
		}
	}
	contains := func(parent, child string) bool {
		rel, err := filepath.Rel(parent, child)
		if err != nil || rel == "." || rel == ".." {
			return false
		}
		return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return (leftDir && contains(left, right)) || (rightDir && contains(right, left))
}

func (e *runExecution) parallelOutputCollision(steps []Step) string {
	return outputCollisionForSpec(steps, e.spec, e.runKey, e.runDir, e.baseDir, e.attempt, e.specDigest, e.businessDate)
}

func (e *runExecution) dependencyBlocked(step Step) string {
	for _, dep := range step.DependsOn {
		state, ok := e.states[dep]
		if !ok {
			return fmt.Sprintf("dependency %q is not declared", dep)
		}
		if state.Status == StepSucceeded {
			continue
		}
		return fmt.Sprintf("dependency %q is %s", dep, state.Status)
	}
	return ""
}

func (e *runExecution) allOutputs() []OutputRecord {
	var outputs []OutputRecord
	for _, step := range e.spec.Steps {
		for _, output := range e.states[step.ID].Outputs {
			outputs = append(outputs, output)
		}
	}
	return outputs
}

func (e *runExecution) unchecked() []string {
	var unchecked []string
	if e.spec.Schedule == nil {
		unchecked = append(unchecked, "no-schedule-declared")
	}
	for _, step := range e.spec.Steps {
		if step.Kind == KindETL && step.Expected == "" {
			unchecked = append(unchecked, "expected-not-declared:"+step.ID)
		}
	}
	return unchecked
}

// observeOutput measures one file. The digest is over the bytes on disk now, so
// a verifier re-running this check has an independent observation.
func observeOutput(name, path string) (OutputRecord, error) {
	record := OutputRecord{Name: name, Path: path}
	info, err := os.Stat(path)
	if err != nil {
		record.Error = err.Error()
		return record, err
	}
	file, err := os.Open(path)
	if err != nil {
		record.Error = err.Error()
		return record, err
	}
	defer file.Close()
	sum := sha256.New()
	written, err := io.Copy(sum, file)
	if err != nil {
		record.Error = err.Error()
		return record, err
	}
	record.Bytes = written
	record.Digest = "sha256:" + hex.EncodeToString(sum.Sum(nil))
	if info.IsDir() {
		record.Error = "is a directory"
		return record, fmt.Errorf("%s is a directory", path)
	}
	return record, nil
}

// writeJSON writes one indented JSON document. It is used for the per-step
// output envelope (stdout, stderr, exit) and for the run report.
func writeJSON(path string, value any) error {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, '\n'), 0o644)
}
