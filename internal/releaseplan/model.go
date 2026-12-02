package releaseplan

import (
	"sort"

	"tei/internal/core"
)

type Phase string

const (
	PhaseExpand     Phase = "expand"
	PhasePopulate   Phase = "populate"
	PhaseTransition Phase = "transition"
	PhaseRollout    Phase = "rollout"
	PhaseContract   Phase = "contract"
	PhaseVerify     Phase = "verify"
	PhaseOther      Phase = "other"
)

// Phases lists every accepted phase in report order.
var Phases = []Phase{
	PhaseExpand, PhasePopulate, PhaseTransition, PhaseRollout, PhaseContract, PhaseVerify, PhaseOther,
}

func (p Phase) Valid() bool {
	for _, valid := range Phases {
		if p == valid {
			return true
		}
	}
	return false
}

// ChangeClassification names, for one database change, which release phase
// must carry it so that a Database already in use keeps serving readers and
// writers that were built before the change (#5877, #4125).
//
// It is a phase name, not a second ladder: every value is also a Phase, so a
// classified change can be scheduled by the existing Solution Plan. The four
// values are the whole answer set: a change is either additive, needs existing
// rows written, takes away something still in use, or is not yet judged.
type ChangeClassification string

const (
	// ChangeClassExpand adds structure without changing what an existing
	// reader or writer sees. It can be applied while both keep running.
	ChangeClassExpand ChangeClassification = "expand"
	// ChangeClassPopulate needs existing rows written (backfilled or
	// converted) before the target structure is complete for its readers. The
	// structure itself is additive; the data is not.
	ChangeClassPopulate ChangeClassification = "populate"
	// ChangeClassContract removes or replaces something an existing reader or
	// writer uses: a column, a relation, a key, or a default on a required
	// column. It is only safe after every old consumer is gone.
	ChangeClassContract ChangeClassification = "contract"
	// ChangeClassUndetermined means the change could not be judged with the
	// facts at hand (see ChangeAssessment.Reason). It is never read as expand
	// or as contract.
	ChangeClassUndetermined ChangeClassification = "undetermined"
)

// ChangeClassifications lists every classification in report order, from the
// least to the most demanding, with "undetermined" last.
var ChangeClassifications = []ChangeClassification{
	ChangeClassExpand, ChangeClassPopulate, ChangeClassContract, ChangeClassUndetermined,
}

func (c ChangeClassification) Valid() bool {
	for _, valid := range ChangeClassifications {
		if c == valid {
			return true
		}
	}
	return false
}

// Phase returns the release phase that carries this classification. An
// undetermined change has no phase: PhaseOther keeps the value out of the
// expand/populate/contract sequence rather than guessing one of them.
func (c ChangeClassification) Phase() Phase {
	switch c {
	case ChangeClassExpand:
		return PhaseExpand
	case ChangeClassPopulate:
		return PhasePopulate
	case ChangeClassContract:
		return PhaseContract
	default:
		return PhaseOther
	}
}

type RolloutStrategy string

const (
	RolloutDirect    RolloutStrategy = "direct"
	RolloutCanary    RolloutStrategy = "canary"
	RolloutBlueGreen RolloutStrategy = "blue-green"
	RolloutGradual   RolloutStrategy = "gradual"
)

// RolloutStrategies lists every accepted rollout strategy in report order. The
// empty strategy is also accepted (it means "not declared"), but it is not a
// value an author should be told to write, so it stays out of the list.
var RolloutStrategies = []RolloutStrategy{RolloutDirect, RolloutCanary, RolloutBlueGreen, RolloutGradual}

func (r RolloutStrategy) Valid() bool {
	if r == "" {
		return true
	}
	for _, valid := range RolloutStrategies {
		if r == valid {
			return true
		}
	}
	return false
}

type StepKind string

const (
	StepDatabaseRelease    StepKind = "database-release"
	StepApplicationRelease StepKind = "application-release"
	StepApplicationRetire  StepKind = "application-retire"
	StepDatabaseGate       StepKind = "database-gate"
)

// StepKinds lists every accepted solution release step kind in report order.
var StepKinds = []StepKind{
	StepDatabaseRelease, StepApplicationRelease, StepApplicationRetire, StepDatabaseGate,
}

func (k StepKind) Valid() bool {
	for _, valid := range StepKinds {
		if k == valid {
			return true
		}
	}
	return false
}

type Step struct {
	ID              core.LocalName   `json:"id"`
	Kind            StepKind         `json:"kind"`
	Phase           Phase            `json:"phase"`
	Database        core.CanonicalID `json:"database,omitempty"`
	Application     core.CanonicalID `json:"application,omitempty"`
	Version         string           `json:"version,omitempty"`
	Contract        core.CanonicalID `json:"contract,omitempty"`
	CompatibleMajor int              `json:"compatibleMajor,omitempty"`
	RolloutStrategy RolloutStrategy  `json:"rolloutStrategy,omitempty"`
	TrafficSteps    []int            `json:"trafficSteps,omitempty"`
}

func (s Step) EffectiveTrafficSteps() []int {
	if s.Kind != StepApplicationRelease {
		return nil
	}
	if len(s.TrafficSteps) > 0 {
		return append([]int(nil), s.TrafficSteps...)
	}
	switch s.RolloutStrategy {
	case RolloutCanary:
		return []int{1000, 5000, 10000}
	case RolloutGradual:
		return []int{2500, 5000, 7500, 10000}
	case RolloutBlueGreen, RolloutDirect, "":
		return []int{10000}
	default:
		return nil
	}
}

type Dependency struct {
	Step  core.LocalName `json:"step"`
	After core.LocalName `json:"after"`
}

// Definition is an orchestration/delivery plan only. Referenced Application
// and Database releases remain independently versioned immutable units.
type Definition struct {
	ID      core.CanonicalID `json:"id"`
	Version string           `json:"version"`
	Steps   []Step           `json:"steps"`
	After   []Dependency     `json:"after,omitempty"`
}

func (d Definition) Normalize() Definition {
	out := d
	out.Steps = append([]Step(nil), d.Steps...)
	out.After = append([]Dependency(nil), d.After...)
	sort.Slice(out.Steps, func(i, j int) bool { return out.Steps[i].ID < out.Steps[j].ID })
	sort.Slice(out.After, func(i, j int) bool {
		if out.After[i].Step == out.After[j].Step {
			return out.After[i].After < out.After[j].After
		}
		return out.After[i].Step < out.After[j].Step
	})
	return out
}
