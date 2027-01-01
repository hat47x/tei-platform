// Package jobflow is a test-only reference implementation of a batch, ETL,
// job, workflow, scheduling and data-pipeline runner.
//
// It adds no second type system, second workflow semantics or second scheduler
// to the product: a job definition only names existing steps (the deterministic
// ETL slice, an operating-system command, or the tei CLI), their dependencies,
// and when the run is due. The runner executes dependency-ready steps serially
// by default; an explicit bounded parallelism limit is an opt-in reference
// feature. The run records what it actually observed and never promotes an exit
// code to a business result.
package jobflow

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// SchemaVersion is the only accepted job definition version. A caller that
// writes another version is refused instead of being read with guessed
// semantics.
const SchemaVersion = "tei.reference.job-workflow/v0"

// Step kinds. Each names an existing execution environment; the job flow does
// not implement the work itself.
const (
	// KindETL runs the deterministic batch/ETL reference slice
	// (tools/reference-etl-batch-slice) in this process.
	KindETL = "etl"
	// KindCommand runs one operating-system command. It is the integration
	// with the existing execution environment: no shell is involved unless the
	// definition explicitly asks for one.
	KindCommand = "command"
	// KindTEI runs the tei CLI with the given arguments. The command is an
	// existing entry point (for example run-plan or validate); this package
	// does not reproduce its semantics.
	KindTEI = "tei"
	// KindEKI submits one Task to an EKI Control Plane. The step reports the
	// admission it observed; it never reports the work as executed, because
	// this version of the EKI contract does not deliver parameters to a
	// Worker and has no accepted-result path on the Control Plane's startup
	// route.
	KindEKI = "eki"
	// KindFanout runs one command once per declared item. The item set is data,
	// not a second DSL: each item object supplies extra argv and reaches the
	// program as JOBFLOW_ITEM_JSON. One step's per-item results are aggregated;
	// they are not promoted to a business result.
	KindFanout = "fanout"
)

// Schedule kinds.
const (
	ScheduleManual   = "manual"
	ScheduleInterval = "interval"
	ScheduleDaily    = "daily"
	ScheduleCron     = "cron"
)

// Run key sources. A run key is what makes two attempts the same run.
const (
	RunKeyFixed        = "fixed"
	RunKeyBusinessDate = "business-date"
)

// Template placeholders a definition may use in paths, arguments and
// environment values. The list is closed so a definition cannot ask the runner
// to interpolate a secret or an arbitrary process value.
const (
	PlaceholderRunKey       = "{{runKey}}"
	PlaceholderRunDir       = "{{runDir}}"
	PlaceholderArtifactDir  = "{{artifactDir}}"
	PlaceholderBaseDir      = "{{baseDir}}"
	PlaceholderStepID       = "{{stepID}}"
	PlaceholderAttempt      = "{{attempt}}"
	PlaceholderSpecRev      = "{{specRevision}}"
	PlaceholderBusinessDate = "{{businessDate}}"
)

var placeholders = []string{
	PlaceholderRunKey,
	PlaceholderRunDir,
	PlaceholderArtifactDir,
	PlaceholderBaseDir,
	PlaceholderStepID,
	PlaceholderAttempt,
	PlaceholderSpecRev,
	PlaceholderBusinessDate,
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9._-]*$`)

// Spec is one job/workflow definition. The field set is closed: an unknown
// field is an error, because a silently ignored "resume: false" or
// "retry: 3" would make the runner's behaviour differ from what the file
// says.
type Spec struct {
	SchemaVersion string     `json:"schemaVersion"`
	ID            string     `json:"id"`
	Revision      string     `json:"revision"`
	Description   string     `json:"description,omitempty"`
	RunKey        RunKeySpec `json:"runKey"`
	Schedule      *Schedule  `json:"schedule,omitempty"`
	Steps         []Step     `json:"steps"`
	// Limits bound one run. Zero values mean "no bound declared", which is
	// reported as unchecked rather than read as unlimited.
	Limits Limits `json:"limits,omitempty"`
}

// RunKeySpec says how the run key is chosen.
type RunKeySpec struct {
	// Source is RunKeyFixed or RunKeyBusinessDate. An empty source means
	// RunKeyFixed, and Value must then be present.
	Source string `json:"source,omitempty"`
	// Value is the fixed key, or the business date (YYYY-MM-DD) when the
	// caller wants the key bound to one date.
	Value string `json:"value,omitempty"`
}

// Schedule declares when a run is due. The runner computes the due runs from
// the clock and the last recorded runs; it does not run a resident daemon
// unless the operator asks for `tick` in a loop.
type Schedule struct {
	Kind string `json:"kind"`
	// Every is the interval for ScheduleInterval, as a Go duration.
	Every string `json:"every,omitempty"`
	// At is the local clock time (HH:MM) for ScheduleDaily.
	At string `json:"at,omitempty"`
	// Cron is a five-field cron expression (minute hour day-of-month month
	// day-of-week) for ScheduleCron. It is evaluated in TimeZone.
	Cron string `json:"cron,omitempty"`
	// TimeZone is an IANA name. A daily schedule without one is refused,
	// because the local zone decides which date a run belongs to.
	TimeZone string `json:"timeZone,omitempty"`
	// CatchUp asks for every missed occurrence since the last run. Without
	// it, tick runs only the latest missed occurrence.
	CatchUp bool `json:"catchUp,omitempty"`
	// Overlap is "forbid" (the default) or "allow". Forbid takes the run lock
	// and reports the overlapping occurrence as skipped instead of running it.
	Overlap string `json:"overlap,omitempty"`
}

// Step is one node of the workflow. Only the fields of its kind are meaningful;
// the others are refused when present, so the definition does not carry
// options the runner would ignore.
type Step struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	DependsOn []string `json:"dependsOn,omitempty"`

	// ETL fields.
	Workspace        string `json:"workspace,omitempty"`
	Input            string `json:"input,omitempty"`
	Rates            string `json:"rates,omitempty"`
	Expected         string `json:"expected,omitempty"`
	RateBaseCurrency string `json:"rateBaseCurrency,omitempty"`
	RateFiscalYear   int    `json:"rateFiscalYear,omitempty"`
	RateMonth        int    `json:"rateMonth,omitempty"`
	OutDir           string `json:"outDir,omitempty"`

	// Command and tei fields.
	Program string            `json:"program,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Dir     string            `json:"dir,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	// Shell asks for /bin/sh -c or cmd /C around Args. It is explicit because
	// a shell changes quoting and makes the command harder to audit.
	Shell bool `json:"shell,omitempty"`
	// Timeout bounds the command. A timeout ends the process tree and is
	// recorded as an unknown effect, not as a clean failure.
	Timeout string `json:"timeout,omitempty"`

	// EKI is the delegated Task this step submits. It is present only on
	// kind "eki".
	EKI *EKIStep `json:"eki,omitempty"`

	// Fan-out fields. ItemsFile is a JSON array of objects; each object's
	// "args" array is appended to the step's argv and the whole object is
	// passed to the program as JOBFLOW_ITEM_JSON. ItemsParallel bounds the
	// number of items run at once inside this step (0 means the run's
	// maxParallel, or 1 when that is serial).
	ItemsFile     string `json:"itemsFile,omitempty"`
	ItemsParallel int    `json:"itemsParallel,omitempty"`

	// Outputs are the files this step is expected to produce. A declared
	// output that is missing, or whose digest changes between the step and the
	// verification, is a problem the verifier names.
	Outputs []Output `json:"outputs,omitempty"`
}

// Output is one file a step declares it produced.
type Output struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// EKIStep is one Task intent submitted to an EKI Control Plane.
type EKIStep struct {
	Executor                  string `json:"executor"`
	ExecutorVersionConstraint string `json:"executorVersionConstraint,omitempty"`
	// Parameters are structurally admissible in the EKI contract but are not
	// delivered to a Worker in the pinned version. A non-empty map is refused
	// before submission, so the definition does not silently lose the input.
	Parameters  map[string]string `json:"parameters,omitempty"`
	Priority    string            `json:"priority,omitempty"`
	Deadline    string            `json:"deadline,omitempty"`
	Retryable   *bool             `json:"retryable,omitempty"`
	Preemptible *bool             `json:"preemptible,omitempty"`
	MaxAttempts int               `json:"maxAttempts,omitempty"`
	WallSeconds int               `json:"wallSeconds,omitempty"`
	CPUMS       int               `json:"cpuMillis,omitempty"`
	MemoryBytes int64             `json:"memoryBytes,omitempty"`
	OutputMax   int64             `json:"outputBytesMax,omitempty"`
	NetworkMax  int64             `json:"networkBytesMax,omitempty"`
	// Observe asks the runner to poll the admitted Task's public status and
	// its result route after submission. Observation is not acceptance: the
	// step stays "delegated" even when a terminal status is seen.
	Observe *EKIObserveSpec `json:"observe,omitempty"`
}

// EKIObserveSpec bounds the status polling that follows an admission.
type EKIObserveSpec struct {
	Timeout  string `json:"timeout,omitempty"`
	Interval string `json:"interval,omitempty"`
}

// Limits are enforced run bounds and design reports which ones are declared.
type Limits struct {
	MaxSteps    int    `json:"maxSteps,omitempty"`
	MaxDuration string `json:"maxDuration,omitempty"`
	// MaxParallel bounds the number of independent steps in one dependency
	// level. Zero preserves serial execution; values above 1 opt into parallel
	// execution in this reference runner only.
	MaxParallel int `json:"maxParallel,omitempty"`
}

// LoadSpec reads one definition. It refuses trailing content, unknown fields
// and an empty file, so a truncated or doubled definition is not accepted.
func LoadSpec(path string) (Spec, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Spec{}, nil, fmt.Errorf("read job definition: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var spec Spec
	if err := decoder.Decode(&spec); err != nil {
		return Spec{}, raw, fmt.Errorf("decode job definition: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return Spec{}, raw, fmt.Errorf("decode job definition: trailing content after the definition")
		}
		return Spec{}, raw, fmt.Errorf("decode job definition: trailing content: %w", err)
	}
	if err := spec.Validate(); err != nil {
		return Spec{}, raw, err
	}
	return spec, raw, nil
}

// Validate checks the closed grammar. It is the same check `design`, `run` and
// `tick` use, so a definition that one accepts cannot be refused by another.
func (s Spec) Validate() error {
	if s.SchemaVersion != SchemaVersion {
		return fmt.Errorf("schemaVersion is %q, want %q", s.SchemaVersion, SchemaVersion)
	}
	if !idPattern.MatchString(s.ID) {
		return fmt.Errorf("id %q is not a lower-case identifier ([a-z][a-z0-9._-]*)", s.ID)
	}
	if strings.TrimSpace(s.Revision) == "" {
		return fmt.Errorf("revision is required: a run record must name the definition version it used")
	}
	if err := s.RunKey.validate(); err != nil {
		return err
	}
	if s.Schedule != nil {
		if err := s.Schedule.validate(); err != nil {
			return err
		}
	}
	if len(s.Steps) == 0 {
		return fmt.Errorf("steps is empty: a job with no step is refused rather than reported complete")
	}
	if len(s.Steps) > 100 {
		return fmt.Errorf("steps has %d entries, the limit is 100", len(s.Steps))
	}
	if s.Limits.MaxSteps < 0 {
		return fmt.Errorf("limits.maxSteps is negative")
	}
	if s.Limits.MaxParallel < 0 || s.Limits.MaxParallel > 32 {
		return fmt.Errorf("limits.maxParallel must be between 0 (serial) and 32")
	}
	if s.Limits.MaxDuration != "" {
		if _, err := time.ParseDuration(s.Limits.MaxDuration); err != nil {
			return fmt.Errorf("limits.maxDuration: %w", err)
		}
	}
	ids := make(map[string]Step, len(s.Steps))
	for _, step := range s.Steps {
		if err := step.validate(); err != nil {
			return err
		}
		if _, exists := ids[step.ID]; exists {
			return fmt.Errorf("step id %q is declared twice", step.ID)
		}
		ids[step.ID] = step
	}
	// Dependencies must exist and the graph must be acyclic. A cycle would
	// make "the next step" undefined, so it is refused at design time.
	for _, step := range s.Steps {
		for _, dep := range step.DependsOn {
			if _, exists := ids[dep]; !exists {
				return fmt.Errorf("step %q depends on %q, which is not declared", step.ID, dep)
			}
		}
	}
	if _, _, err := s.Order(); err != nil {
		return err
	}
	return nil
}

func (r RunKeySpec) validate() error {
	switch r.Source {
	case "", RunKeyFixed:
		if strings.TrimSpace(r.Value) == "" {
			return fmt.Errorf("runKey.value is required when runKey.source is fixed (the default)")
		}
		if strings.ContainsAny(r.Value, `/\:*?"<>|`) || strings.Contains(r.Value, "..") {
			return fmt.Errorf("runKey.value %q contains a path separator or traversal", r.Value)
		}
	case RunKeyBusinessDate:
		if r.Value != "" {
			if _, err := time.Parse("2006-01-02", r.Value); err != nil {
				return fmt.Errorf("runKey.value %q is not a YYYY-MM-DD business date: %w", r.Value, err)
			}
		}
	default:
		return fmt.Errorf("runKey.source is %q, want %q or %q", r.Source, RunKeyFixed, RunKeyBusinessDate)
	}
	return nil
}

func (s *Schedule) validate() error {
	switch s.Kind {
	case ScheduleManual:
		// A manual schedule is not due by itself; tick refuses it instead of
		// inventing a time.
		return nil
	case ScheduleInterval:
		d, err := time.ParseDuration(s.Every)
		if err != nil || d <= 0 {
			return fmt.Errorf("schedule.every %q is not a positive duration", s.Every)
		}
		if s.TimeZone == "" {
			return fmt.Errorf("schedule.timeZone is required for an interval schedule: the zone decides which business date an occurrence belongs to")
		}
		if _, err := time.LoadLocation(s.TimeZone); err != nil {
			return fmt.Errorf("schedule.timeZone %q is not an IANA zone: %w", s.TimeZone, err)
		}
	case ScheduleDaily:
		if _, err := time.Parse("15:04", s.At); err != nil {
			return fmt.Errorf("schedule.at %q is not HH:MM", s.At)
		}
		if s.TimeZone == "" {
			return fmt.Errorf("schedule.timeZone is required for a daily schedule: the zone decides which date a run belongs to")
		}
		if _, err := time.LoadLocation(s.TimeZone); err != nil {
			return fmt.Errorf("schedule.timeZone %q is not an IANA zone: %w", s.TimeZone, err)
		}
	case ScheduleCron:
		if s.TimeZone == "" {
			return fmt.Errorf("schedule.timeZone is required for a cron schedule: the expression is evaluated in a zone")
		}
		if _, err := time.LoadLocation(s.TimeZone); err != nil {
			return fmt.Errorf("schedule.timeZone %q is not an IANA zone: %w", s.TimeZone, err)
		}
		if _, err := parseCron(s.Cron); err != nil {
			return fmt.Errorf("schedule.cron: %w", err)
		}
	default:
		return fmt.Errorf("schedule.kind is %q, want %q, %q, %q or %q", s.Kind, ScheduleManual, ScheduleInterval, ScheduleDaily, ScheduleCron)
	}
	if s.Overlap != "" && s.Overlap != "forbid" && s.Overlap != "allow" {
		return fmt.Errorf("schedule.overlap is %q, want forbid or allow", s.Overlap)
	}
	return nil
}

func (s *Step) validate() error {
	if !idPattern.MatchString(s.ID) {
		return fmt.Errorf("step id %q is not a lower-case identifier ([a-z][a-z0-9._-]*)", s.ID)
	}
	switch s.Kind {
	case KindETL:
		if s.Workspace == "" || s.Input == "" || s.Rates == "" || s.OutDir == "" {
			return fmt.Errorf("step %q (etl) requires workspace, input, rates and outDir", s.ID)
		}
		if s.Program != "" || len(s.Args) != 0 || s.Dir != "" || s.Shell || s.Timeout != "" || s.EKI != nil || len(s.Env) != 0 {
			return fmt.Errorf("step %q (etl) carries fields another kind uses (program/args/dir/shell/timeout/eki/env); they would be silently ignored", s.ID)
		}
		if s.Expected == "" {
			// Not an error: a run without an independent expectation can still
			// be verified for internal consistency, but it cannot answer
			// "matches an independent expected value". The design report says
			// so as a warning.
		}
	case KindCommand, KindTEI:
		if s.Kind == KindTEI && s.Program != "" {
			return fmt.Errorf("step %q (tei) does not take program; the tei binary is chosen by the runner", s.ID)
		}
		if s.Kind == KindCommand && s.Program == "" {
			return fmt.Errorf("step %q (command) requires program", s.ID)
		}
		if s.Workspace != "" || s.Input != "" || s.Rates != "" || s.OutDir != "" || s.Expected != "" ||
			s.RateBaseCurrency != "" || s.RateFiscalYear != 0 || s.RateMonth != 0 {
			return fmt.Errorf("step %q (%s) carries etl fields the kind does not use", s.ID, s.Kind)
		}
		if s.EKI != nil {
			return fmt.Errorf("step %q (%s) carries an eki block the kind does not use", s.ID, s.Kind)
		}
		if s.Shell {
			if s.Program != "" {
				return fmt.Errorf("step %q (shell) does not take program: the shell is chosen by the runner", s.ID)
			}
			if len(s.Args) != 1 {
				return fmt.Errorf("step %q (shell) needs exactly one argument string, got %d", s.ID, len(s.Args))
			}
		}
		if s.Timeout != "" {
			if _, err := time.ParseDuration(s.Timeout); err != nil {
				return fmt.Errorf("step %q timeout: %w", s.ID, err)
			}
		}
	case KindFanout:
		if s.Program == "" {
			return fmt.Errorf("step %q (fanout) requires program", s.ID)
		}
		if s.ItemsFile == "" {
			return fmt.Errorf("step %q (fanout) requires itemsFile: the item set is data the step declares", s.ID)
		}
		if s.Shell {
			return fmt.Errorf("step %q (fanout) does not take shell: each item runs as one argument vector", s.ID)
		}
		if len(s.Outputs) != 0 {
			return fmt.Errorf("step %q (fanout) does not take outputs: one declared path cannot identify which item wrote it; the runner records an aggregate items.json instead", s.ID)
		}
		if s.ItemsParallel < 0 || s.ItemsParallel > 32 {
			return fmt.Errorf("step %q itemsParallel must be between 0 and 32", s.ID)
		}
		if s.Workspace != "" || s.Input != "" || s.Rates != "" || s.OutDir != "" || s.Expected != "" ||
			s.RateBaseCurrency != "" || s.RateFiscalYear != 0 || s.RateMonth != 0 {
			return fmt.Errorf("step %q (fanout) carries etl fields the kind does not use", s.ID)
		}
		if s.EKI != nil {
			return fmt.Errorf("step %q (fanout) carries an eki block the kind does not use", s.ID)
		}
		if s.Timeout != "" {
			if _, err := time.ParseDuration(s.Timeout); err != nil {
				return fmt.Errorf("step %q timeout: %w", s.ID, err)
			}
		}
	case KindEKI:
		if s.EKI == nil {
			return fmt.Errorf("step %q (eki) requires an eki block", s.ID)
		}
		if !idPattern.MatchString(s.EKI.Executor) {
			return fmt.Errorf("step %q eki.executor %q is not a lower-case executor id", s.ID, s.EKI.Executor)
		}
		if s.Program != "" || len(s.Args) != 0 || s.Dir != "" || s.Shell || s.Timeout != "" {
			return fmt.Errorf("step %q (eki) carries command fields the kind does not use", s.ID)
		}
		if s.Workspace != "" || s.Input != "" || s.Rates != "" || s.OutDir != "" || s.Expected != "" ||
			s.RateBaseCurrency != "" || s.RateFiscalYear != 0 || s.RateMonth != 0 ||
			len(s.Env) != 0 || len(s.Outputs) != 0 {
			return fmt.Errorf("step %q (eki) carries etl/env/outputs fields the kind does not use; declared eki outputs would never be observed", s.ID)
		}
		if len(s.EKI.Parameters) > 0 {
			return fmt.Errorf("step %q eki.parameters is not empty: the pinned EKI contract accepts the object but does not deliver it to a Worker, so a submitted Task would run without these inputs", s.ID)
		}
		var missing []string
		if s.EKI.CPUMS <= 0 {
			missing = append(missing, "cpuMillis")
		}
		if s.EKI.MemoryBytes <= 0 {
			missing = append(missing, "memoryBytes")
		}
		if s.EKI.WallSeconds <= 0 {
			missing = append(missing, "wallSeconds")
		}
		if s.EKI.OutputMax <= 0 {
			missing = append(missing, "outputBytesMax")
		}
		if s.EKI.NetworkMax <= 0 {
			missing = append(missing, "networkBytesMax")
		}
		if len(missing) > 0 {
			return fmt.Errorf("step %q eki.resources must declare every limit the contract requires; missing: %s (this runner does not invent a resource budget)", s.ID, strings.Join(missing, ", "))
		}
		if s.EKI.Observe != nil {
			if s.EKI.Observe.Timeout != "" {
				if parsed, err := time.ParseDuration(s.EKI.Observe.Timeout); err != nil || parsed <= 0 {
					return fmt.Errorf("step %q eki.observe.timeout %q is not a positive duration", s.ID, s.EKI.Observe.Timeout)
				}
			}
			if s.EKI.Observe.Interval != "" {
				if parsed, err := time.ParseDuration(s.EKI.Observe.Interval); err != nil || parsed <= 0 {
					return fmt.Errorf("step %q eki.observe.interval %q is not a positive duration", s.ID, s.EKI.Observe.Interval)
				}
			}
		}
	default:
		return fmt.Errorf("step %q has kind %q, want %q, %q, %q or %q", s.ID, s.Kind, KindETL, KindCommand, KindTEI, KindEKI)
	}
	for name := range s.Env {
		switch strings.ToUpper(name) {
		case "JOBFLOW_RUN_KEY", "JOBFLOW_JOB_ID", "JOBFLOW_SPEC_REVISION", "JOBFLOW_SPEC_DIGEST",
			"JOBFLOW_ATTEMPT", "JOBFLOW_RUN_DIR", "JOBFLOW_BUSINESS_DATE",
			"JOBFLOW_ITEM_INDEX", "JOBFLOW_ITEM_JSON":
			return fmt.Errorf("step %q env %q would override a value the runner owns", s.ID, name)
		}
	}
	for _, field := range s.templatedFields() {
		for name := range field.values {
			if err := checkTemplate(field.what, field.values[name]); err != nil {
				return fmt.Errorf("step %q: %w", s.ID, err)
			}
		}
	}
	for i, output := range s.Outputs {
		if strings.TrimSpace(output.Name) == "" {
			return fmt.Errorf("step %q output %d has no name", s.ID, i)
		}
		if strings.TrimSpace(output.Path) == "" {
			return fmt.Errorf("step %q output %q has no path", s.ID, output.Name)
		}
	}
	return nil
}

type templatedField struct {
	what   string
	values map[string]string
}

func (s *Step) templatedFields() []templatedField {
	values := map[string]string{}
	for i, arg := range s.Args {
		values[fmt.Sprintf("args[%d]", i)] = arg
	}
	for name, value := range s.Env {
		values["env."+name] = value
	}
	for i, output := range s.Outputs {
		values[fmt.Sprintf("outputs[%d].path", i)] = output.Path
	}
	return []templatedField{
		{what: "workspace", values: map[string]string{"workspace": s.Workspace}},
		{what: "input", values: map[string]string{"input": s.Input}},
		{what: "rates", values: map[string]string{"rates": s.Rates}},
		{what: "expected", values: map[string]string{"expected": s.Expected}},
		{what: "outDir", values: map[string]string{"outDir": s.OutDir}},
		{what: "program", values: map[string]string{"program": s.Program}},
		{what: "dir", values: map[string]string{"dir": s.Dir}},
		{what: "arguments and environment", values: values},
		{what: "itemsFile", values: map[string]string{"itemsFile": s.ItemsFile}},
	}
}

// checkTemplate refuses a placeholder the runner does not know. Treating an
// unknown "{{secret}}" as literal text would silently pass it through.
func checkTemplate(what, value string) error {
	if value == "" {
		return nil
	}
	for {
		start := strings.Index(value, "{{")
		if start < 0 {
			return nil
		}
		rest := value[start:]
		end := strings.Index(rest, "}}")
		if end < 0 {
			return fmt.Errorf("%s contains an unterminated placeholder %q", what, rest)
		}
		placeholder := rest[:end+2]
		known := false
		for _, allowed := range placeholders {
			if placeholder == allowed {
				known = true
				break
			}
		}
		if !known {
			return fmt.Errorf("%s uses unknown placeholder %q (known: %s)", what, placeholder, strings.Join(placeholders, ", "))
		}
		value = rest[end+2:]
	}
}

// Order returns a stable topological order and dependency levels. A level is
// the longest-path depth of a step, so every consumer is scheduled after all of
// its prerequisites. Declaration order breaks ties within each level.
func (s Spec) Order() ([]string, [][]string, error) {
	remaining := make(map[string]int, len(s.Steps))
	children := make(map[string][]string, len(s.Steps))
	for _, step := range s.Steps {
		remaining[step.ID] = len(step.DependsOn)
		for _, dep := range step.DependsOn {
			children[dep] = append(children[dep], step.ID)
		}
	}
	depth := make(map[string]int, len(s.Steps))
	processed := make(map[string]bool, len(s.Steps))
	var ready []string
	for _, step := range s.Steps {
		if remaining[step.ID] == 0 {
			ready = append(ready, step.ID)
		}
	}
	for len(ready) > 0 {
		level := append([]string(nil), ready...)
		for _, id := range level {
			processed[id] = true
		}
		for _, id := range level {
			for _, child := range children[id] {
				remaining[child]--
				if depth[child] < depth[id]+1 {
					depth[child] = depth[id] + 1
				}
			}
		}
		var next []string
		for _, step := range s.Steps {
			if !processed[step.ID] && remaining[step.ID] == 0 {
				next = append(next, step.ID)
			}
		}
		ready = next
	}
	if len(processed) != len(s.Steps) {
		return nil, nil, fmt.Errorf("the dependency graph has a cycle among the remaining steps")
	}
	levels := make([][]string, 0)
	order := make([]string, 0, len(s.Steps))
	for _, step := range s.Steps {
		for len(levels) <= depth[step.ID] {
			levels = append(levels, nil)
		}
		levels[depth[step.ID]] = append(levels[depth[step.ID]], step.ID)
	}
	for _, level := range levels {
		order = append(order, level...)
	}
	return order, levels, nil
}

// Digest is the definition's semantic revision: a canonical encoding of the
// validated definition (not the raw bytes), so a whitespace-only edit does not
// look like a new definition while an added step does.
func (s Spec) Digest() (string, error) {
	// Description is prose for a human. A comment edit after a failed attempt
	// must not make the definition look semantically different and block the
	// resume; only the parts that change what runs are hashed.
	semantic := s
	semantic.Description = ""
	canonical, err := json.Marshal(semantic)
	if err != nil {
		return "", fmt.Errorf("encode the definition canonically: %w", err)
	}
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// RawDigest is the digest of the bytes as written. It is reported beside the
// semantic digest so "same meaning, different file" is visible.
func RawDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// artifactDirOf derives the run-scoped artifact directory from one attempt
// directory. The directory is shared by every attempt of the same run key, so a
// resumed attempt can address the outputs a carried step produced earlier.
func artifactDirOf(runDir string) string {
	clean := filepath.Clean(runDir)
	if clean == "" || clean == "." {
		return ""
	}
	return filepath.Join(filepath.Dir(clean), "artifacts")
}

// Expand resolves the closed placeholder set for one step. A placeholder the
// definition does not use is simply absent from the output; an unknown one was
// already refused by Validate.
func (s Spec) Expand(value, runKey, runDir, baseDir, stepID string, attempt int, specRevision, businessDate string) string {
	replacer := strings.NewReplacer(
		PlaceholderRunKey, runKey,
		PlaceholderRunDir, filepath.Clean(runDir),
		PlaceholderArtifactDir, artifactDirOf(runDir),
		PlaceholderBaseDir, filepath.Clean(baseDir),
		PlaceholderStepID, stepID,
		PlaceholderAttempt, fmt.Sprint(attempt),
		PlaceholderSpecRev, specRevision,
		PlaceholderBusinessDate, businessDate,
	)
	return replacer.Replace(value)
}

// ResolvePath resolves a path against the definition's directory. It refuses a
// path that leaves the base directory unless it is absolute, so a job
// definition cannot silently write outside the directory the operator named.
func (s Spec) ResolvePath(value, baseDir string) (string, error) {
	if value == "" {
		return "", nil
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value), nil
	}
	joined := filepath.Clean(filepath.Join(baseDir, value))
	rel, err := filepath.Rel(baseDir, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q leaves the job directory %q", value, baseDir)
	}
	return joined, nil
}

// StepByID returns the declared step.
func (s Spec) StepByID(id string) (Step, bool) {
	for _, step := range s.Steps {
		if step.ID == id {
			return step, true
		}
	}
	return Step{}, false
}

// SortSteps returns the declared steps in dependency order.
func (s Spec) SortSteps() ([]Step, error) {
	order, _, err := s.Order()
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Step, len(s.Steps))
	for _, step := range s.Steps {
		byID[step.ID] = step
	}
	steps := make([]Step, 0, len(order))
	for _, id := range order {
		steps = append(steps, byID[id])
	}
	return steps, nil
}

// Warnings are the design-time observations that are not errors: things a run
// can do but whose meaning is weaker than it may look.
func (s Spec) Warnings() []string {
	var warnings []string
	for _, step := range s.Steps {
		if step.Kind == KindETL && step.Expected == "" {
			warnings = append(warnings,
				fmt.Sprintf("step %q has no independent expected file: its output can be checked for internal consistency but not against a handwritten expectation", step.ID))
		}
		if (step.Kind == KindCommand || step.Kind == KindTEI) && len(step.Outputs) == 0 {
			warnings = append(warnings,
				fmt.Sprintf("step %q declares no output: the run can report an exit code, but not what the step produced", step.ID))
		}
		if step.Kind == KindCommand && step.Shell {
			warnings = append(warnings,
				fmt.Sprintf("step %q runs through a shell: quoting is the shell's, and the arguments are not auditable as a vector", step.ID))
		}
		if step.Kind == KindFanout {
			warnings = append(warnings,
				fmt.Sprintf("step %q runs one program per item from a data file: only the aggregate items.json is recorded as the step's observation, and per-item outputs outside the item directories are not verified", step.ID))
			warnings = append(warnings,
				fmt.Sprintf("step %q itemsFile is read at run time: design does not check its contents, the item count or the 1..100 bound; an unreadable or out-of-range item set fails the step at run time", step.ID))
		}
	}
	if s.Schedule != nil && s.Schedule.Kind != ScheduleManual && s.RunKey.Source != RunKeyBusinessDate {
		warnings = append(warnings,
			"a periodic schedule with a fixed run key produces the same run key on every occurrence: resume decides by the key, so the second occurrence is refused as completed")
	}
	if s.Schedule == nil {
		warnings = append(warnings,
			"no schedule is declared: the job runs only when invoked by hand")
	}
	sort.Strings(warnings)
	return warnings
}
