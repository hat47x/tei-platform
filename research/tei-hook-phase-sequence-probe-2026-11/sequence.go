// Package hooksequenceprobe is a reference model of a declared hook sequence in which
// each phase carries two properties beside its name: where it sits in the order, and
// whether it is a cleanup phase that runs even after an earlier phase refused.
//
// The model exists because a reference low-code product stated those two properties
// only in the flow diagram of its manual: the number reservation sat after the input
// checks and before the write, and one group of "after the confirm" steps ran even
// when a step in the middle had failed, while another group did not. A reader of the
// configuration could not tell, from the declaration, either where a step sat relative
// to the others or which steps would still run after a refusal.
//
// The TEI hook boundary already separates a business refusal from an execution
// failure (hook.NotSatisfied versus failure.Failure) and already keeps a declared
// order (hook.PhaseOrder). What the boundary does not hold is the second property:
// "run this phase even when an earlier phase stopped the sequence". Extending the
// on-failure vocabulary with a third value would put the property in the wrong place,
// because on-failure says what to do with *this* phase's failure, not whether the
// phase runs after *another* phase's failure.
//
// This package therefore models the property as a part of the phase declaration and
// keeps the existing distinction untouched. It is a research probe: the package is not
// wired into internal/hook, does not change application.Hook, and does not claim that
// the product should adopt it.
package hooksequenceprobe

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Phase is one declared step of a sequence.
//
// Position orders the phases. Two phases may not share a position, so a sequence
// cannot contain an order the declaration did not write.
type Phase struct {
	// Name is the phase's identity, for example "before-create".
	Name string
	// Position is the phase's place in the order. It is 1-based and contiguous is
	// not required: a caller may leave gaps, and the order is still the numeric
	// order of the declared positions.
	Position int
	// Cleanup marks a phase that runs even after an earlier phase refused. It is
	// the property the reference product kept in prose.
	Cleanup bool
	// OnFailure is what to do when *this* phase fails: "" (stop) or "warn".
	//
	// A cleanup phase that fails is still a failure; the difference Cleanup makes is
	// whether the phase runs at all, not whether its own failure is ignored.
	OnFailure string
}

// Sequence is a set of declared phases.
type Sequence struct {
	Phases []Phase
}

// Refusal is a business refusal or an execution failure reported by one phase. The
// probe keeps the two apart the same way the hook boundary does, so a caller cannot
// read "the rule said no" as "the step could not run".
type Refusal struct {
	Phase string
	// Business is true when the phase refused on business grounds.
	Business bool
	Reason   string
}

func (r *Refusal) Error() string {
	kind := "failure"
	if r.Business {
		kind = "refusal"
	}
	return fmt.Sprintf("%s at %s: %s", kind, r.Phase, r.Reason)
}

// Result is what a run did and did not reach.
type Result struct {
	// Executed lists the phases that ran and did not fail.
	Executed []string
	// Warned lists the phases whose own failure was declared as a warning and did
	// not stop the sequence.
	Warned []string
	// Cleanup lists the phases that ran after the sequence had already stopped.
	Cleanup []string
	// Refused names the phase that stopped the ordinary sequence, empty when none
	// did.
	Refused string
	// CleanupRefused names a cleanup phase that itself refused, empty when none did.
	CleanupRefused string
}

// ErrNoPhases is reported when a sequence declares nothing.
var ErrNoPhases = errors.New("the sequence declares no phase")

// ErrDuplicatePosition is reported when two phases claim the same place in the order.
var ErrDuplicatePosition = errors.New("two phases claim the same position")

// ErrUnknownOnFailure is reported for an on-failure value the vocabulary does not
// name, so a misspelt answer is a design error rather than a silent stop.
var ErrUnknownOnFailure = errors.New("unusable on-failure value")

// Validate checks the declaration before anything runs.
//
// The order is checked here, not at the first step: a sequence whose order is
// ambiguous would otherwise run in whatever order the map or slice happened to have,
// which is exactly the "declared but not applied" failure the hook boundary exists to
// avoid.
func (s Sequence) Validate() error {
	if len(s.Phases) == 0 {
		return ErrNoPhases
	}
	positions := map[int]string{}
	for _, phase := range s.Phases {
		if phase.Name == "" {
			return fmt.Errorf("a phase has no name")
		}
		if phase.Position <= 0 {
			return fmt.Errorf("phase %q has position %d; positions start at 1", phase.Name, phase.Position)
		}
		if previous, taken := positions[phase.Position]; taken {
			return fmt.Errorf("%w: %s and %s", ErrDuplicatePosition, previous, phase.Name)
		}
		positions[phase.Position] = phase.Name
		switch phase.OnFailure {
		case "", "warn":
		default:
			return fmt.Errorf("%w: phase %q says %q", ErrUnknownOnFailure, phase.Name, phase.OnFailure)
		}
	}
	return nil
}

// Ordered returns the phases in declared position order.
func (s Sequence) Ordered() ([]Phase, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	ordered := append([]Phase(nil), s.Phases...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Position < ordered[j].Position })
	return ordered, nil
}

// Run executes the sequence with one body per phase name.
//
// The body map is the implementation side: a phase with no body stops the sequence
// with an error instead of succeeding silently, because a declaration that is present
// and inert is the defect this boundary exists to prevent.
//
// Run stops at the first phase that refuses or fails, then runs the cleanup phases in
// declared order. A cleanup phase runs even when it sits before the stopping phase in
// the order: the property is "run after a stop", not "run last".
func (s Sequence) Run(body map[string]func() error) (Result, error) {
	ordered, err := s.Ordered()
	if err != nil {
		return Result{}, err
	}
	var result Result
	var stop *Refusal
	var stopErr error
	for _, phase := range ordered {
		if phase.Cleanup {
			continue
		}
		if stop != nil {
			continue
		}
		run, declared := body[phase.Name]
		if !declared {
			stop = &Refusal{Phase: phase.Name, Reason: "no body is declared for this phase"}
			stopErr = fmt.Errorf("phase %q: no body is declared", phase.Name)
			continue
		}
		if err := run(); err != nil {
			refusal := asRefusal(phase.Name, err)
			// on-failure governs the phase's own failure. It does not turn a business
			// refusal into a warning: "the rule said no" is a decision about the work,
			// and continuing past it would run later steps against a state the rule
			// already refused. The TEI hook boundary draws the same line between
			// NotSatisfied and a failure, and the probe keeps it.
			if phase.OnFailure == "warn" && !refusal.Business {
				result.Warned = append(result.Warned, phase.Name)
				continue
			}
			stop = refusal
			stopErr = err
			continue
		}
		result.Executed = append(result.Executed, phase.Name)
	}
	if stop != nil {
		result.Refused = stop.Phase
	}
	// Cleanup phases run after the ordinary sequence, whether it stopped or not. A
	// cleanup phase's own failure does not replace the stop that already happened:
	// the caller needs to know both which step stopped the work and which cleanup
	// step failed.
	for _, phase := range ordered {
		if !phase.Cleanup {
			continue
		}
		run, declared := body[phase.Name]
		if !declared {
			if result.CleanupRefused == "" {
				result.CleanupRefused = phase.Name
			}
			continue
		}
		if err := run(); err != nil {
			if result.CleanupRefused == "" {
				result.CleanupRefused = phase.Name
			}
			continue
		}
		result.Cleanup = append(result.Cleanup, phase.Name)
	}
	return result, stopErr
}

// asRefusal keeps a business refusal distinguishable from an execution failure.
//
// The probe has no dependency on internal/failure on purpose: it is a model of the
// distinction, not a second implementation of the classifier. A body reports a
// business refusal by wrapping a *Refusal with Business set; anything else is an
// execution failure.
func asRefusal(phase string, err error) *Refusal {
	var refusal *Refusal
	if errors.As(err, &refusal) {
		if refusal.Phase == "" {
			refusal.Phase = phase
		}
		return refusal
	}
	return &Refusal{Phase: phase, Reason: err.Error()}
}

// Describe renders the sequence the way a design review reads it, so a reader can
// check the order and the cleanup property without running anything.
func (s Sequence) Describe() (string, error) {
	ordered, err := s.Ordered()
	if err != nil {
		return "", err
	}
	var builder strings.Builder
	for index, phase := range ordered {
		if index > 0 {
			builder.WriteString(" -> ")
		}
		builder.WriteString(phase.Name)
		if phase.Cleanup {
			builder.WriteString(" [cleanup]")
		}
		if phase.OnFailure == "warn" {
			builder.WriteString(" [warn]")
		}
	}
	return builder.String(), nil
}
