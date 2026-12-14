// Package planningcpm is the read-only reference for the planning structure
// demonstration (TA-02) of #4660, the cross-domain toolkit plan. It computes a
// small critical-path schedule from declared tasks, dependencies, WBS parents
// and one exclusive-resource scenario, and compares the result against
// hand-written independent expectations.
//
// The package deliberately keeps three structures apart that a planning tool
// usually confuses:
//
//   - WBS parent links are decomposition. They never act as precedence, so a
//     schedule cannot be invented from a hierarchy.
//   - Dependencies are precedence. Only they move a start.
//   - An exclusive resource serializes its tasks into one stated, deterministic
//     scenario. The answer is a different question with the constraint added,
//     not a correction of the unconstrained schedule.
//
// It writes no Source, adopts no Core type, and claims no optimality: the
// serialization order is one stated rule, and the calendar (working days,
// holidays), probabilistic estimates and real data are not implemented here.
package planningcpm

import (
	"encoding/json"
	"fmt"
	"os"
)

const (
	InputSchema    = "tei.reference.planning-cpm-input/v0"
	ExpectedSchema = "tei.reference.planning-cpm-expected/v0"
	ReportSchema   = "tei.reference.planning-cpm-report/v0"
)

// Verdicts. `computed` means every declared structure was carried and a
// schedule exists; `rejected` means the declaration itself is malformed or the
// dependencies do not form a directed acyclic graph, so no schedule exists.
const (
	VerdictComputed = "computed"
	VerdictRejected = "rejected"
)

// Diagnostic codes explain a rejection. They never repair the input. The set is
// closed so a reader can count rejections instead of parsing prose.
const (
	DiagTimeUnitMissing        = "TIME_UNIT_MISSING"
	DiagTaskIDEmpty            = "TASK_ID_EMPTY"
	DiagDuplicateTask          = "DUPLICATE_TASK"
	DiagDurationMissing        = "DURATION_MISSING"
	DiagDurationNegative       = "DURATION_NEGATIVE"
	DiagDurationOverflow       = "DURATION_OVERFLOW"
	DiagDependencyEmpty        = "DEPENDENCY_EMPTY"
	DiagDependencyUnknown      = "DEPENDENCY_ENDPOINT_UNKNOWN"
	DiagSelfDependency         = "SELF_DEPENDENCY"
	DiagDuplicateDependency    = "DUPLICATE_DEPENDENCY"
	DiagCycleInDependencies    = "CYCLE_IN_DEPENDENCIES"
	DiagWBSTaskUnknown         = "WBS_TASK_UNKNOWN"
	DiagWBSParentUnknown       = "WBS_PARENT_UNKNOWN"
	DiagWBSParentIsSelf        = "WBS_PARENT_IS_SELF"
	DiagResourceTaskUnknown    = "RESOURCE_TASK_UNKNOWN"
	DiagResourceNameEmpty      = "RESOURCE_NAME_EMPTY"
	DiagResourceNameDuplicated = "RESOURCE_NAME_DUPLICATED"
	DiagResourceTaskDuplicate  = "RESOURCE_TASK_DUPLICATED"
	DiagResourceTaskEmpty      = "RESOURCE_TASK_EMPTY"
)

// Task is one unit of work with a duration in the declared time unit. The
// duration must be declared: a missing duration is rejected rather than read as
// a milestone, because "the author did not say" is not "the author said zero".
// An explicit zero is a milestone and is accepted. The duration is an integer
// count of whole units; a fraction of a unit is not a duration this reference
// can hold, and a negative one is rejected.
type Task struct {
	ID       string `json:"id"`
	Title    string `json:"title,omitempty"`
	Duration *int   `json:"duration"`
}

// Dependency is one precedence edge: `from` must finish before `to` starts.
type Dependency struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// WBSParent is one decomposition link. It is carried so the input can state the
// hierarchy, and the schedule computation never reads it as precedence: the
// design document records "WBS親子≠先行関係" as the boundary this reference
// demonstrates.
type WBSParent struct {
	Task   string `json:"task"`
	Parent string `json:"parent"`
}

// ExclusiveResource names a resource its tasks cannot share at the same time.
type ExclusiveResource struct {
	Name  string   `json:"name"`
	Tasks []string `json:"tasks"`
}

// Input is the declaration under judgment.
type Input struct {
	SchemaVersion      string              `json:"schemaVersion"`
	TimeUnit           string              `json:"timeUnit"`
	Tasks              []Task              `json:"tasks"`
	Dependencies       []Dependency        `json:"dependencies,omitempty"`
	WBSParents         []WBSParent         `json:"wbsParents,omitempty"`
	ExclusiveResources []ExclusiveResource `json:"exclusiveResources,omitempty"`
}

// TaskSchedule is one task's computed placement. Slack is LatestStart minus
// EarliestStart; a task with zero slack is critical.
type TaskSchedule struct {
	ID             string `json:"id"`
	EarliestStart  int    `json:"earliestStart"`
	EarliestFinish int    `json:"earliestFinish"`
	LatestStart    int    `json:"latestStart"`
	LatestFinish   int    `json:"latestFinish"`
	Slack          int    `json:"slack"`
	Critical       bool   `json:"critical"`
}

// ResourceSchedule is one stated serialization scenario. Order is a
// precedence-feasible order of the resource's own tasks, chosen by the
// deterministic priority (earliest start of the unconstrained schedule, then
// task ID); the rule is a stated choice, not an optimality claim. Completion is
// the project completion of this scenario after the constraint was added; the
// unconstrained Completion of the report is unchanged, because the two answers
// are different questions. A scenario whose order could not be computed carries
// no completion and states why in Diagnostics: an absent answer is not a zero,
// and a missing reason would hide the boundary.
type ResourceSchedule struct {
	Name        string       `json:"name"`
	Order       []string     `json:"order"`
	Completion  *int         `json:"completion,omitempty"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

// Diagnostic is one named reason the input was rejected. A cycle rejection
// names its members in the structured field, so a consumer counts the members
// instead of parsing the prose in Detail.
type Diagnostic struct {
	Code         string   `json:"code"`
	Detail       string   `json:"detail"`
	CycleMembers []string `json:"cycleMembers,omitempty"`
}

// Report is what the computation says. A rejected report carries no schedule
// and no completion: an absent answer is not a zero.
type Report struct {
	SchemaVersion string             `json:"schemaVersion"`
	TimeUnit      string             `json:"timeUnit"`
	Verdict       string             `json:"verdict"`
	Completion    *int               `json:"completion,omitempty"`
	Tasks         []TaskSchedule     `json:"tasks"`
	CriticalTasks []string           `json:"criticalTasks,omitempty"`
	Resources     []ResourceSchedule `json:"resources,omitempty"`
	Diagnostics   []Diagnostic       `json:"diagnostics,omitempty"`
	// Comparison is present when a hand-written expectation was supplied. The
	// expectation is the buyer: a mismatch fails the run.
	Comparison *Comparison `json:"comparison,omitempty"`
}

// ContractDescription is the contract self-description a consumer reads to
// learn what this reference claims and what it refuses to claim.
func ContractDescription() map[string]any {
	return map[string]any{
		"schemaVersion":          ReportSchema,
		"inputSchema":            InputSchema,
		"expectedSchema":         ExpectedSchema,
		"verdicts":               []string{VerdictComputed, VerdictRejected},
		"timeUnit":               "declared by the input; the computation never invents one",
		"duration":               "required on every task; a missing duration is rejected, an explicit 0 is a milestone; a sum of durations past the representable range is rejected, not wrapped",
		"wbsParents":             "carried as decomposition; never read as precedence",
		"resourceScenario":       "one deterministic precedence-feasible order of the resource's tasks (precedence is reachability over the full dependency graph), preferring (earliest start, then task id); no optimality claim",
		"cycleRejection":         "the cycle members are named as structured identifiers, and upstream tasks outside the loop are not named",
		"calendar":               "not implemented; working days and holidays would change every answer",
		"probabilisticEstimates": "not implemented",
		"realData":               "not connected; this reference runs on the fixture inputs only",
		"adoption":               "reference only; no Core type, no product syntax, no CLI surface of the tei binary",
	}
}

// LoadInput reads and validates the envelope of an input file. Structural
// judgment (cycles, unknown endpoints) belongs to Compute, not to the reader.
func LoadInput(path string) (Input, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Input{}, err
	}
	return ParseInput(raw)
}

func ParseInput(raw []byte) (Input, error) {
	var in Input
	if err := json.Unmarshal(raw, &in); err != nil {
		return Input{}, fmt.Errorf("planningcpm: parse input: %w", err)
	}
	if in.SchemaVersion != InputSchema {
		return Input{}, fmt.Errorf("planningcpm: unsupported input schema %q; want %q", in.SchemaVersion, InputSchema)
	}
	return in, nil
}
