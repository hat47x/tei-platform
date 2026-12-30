package command

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"tei/internal/applicationview"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// Check-input names are the existing input map's spelling for the two
// preconditions the operation contract already separates from write fields:
// the business version and the values the caller read. They are not new
// grammar or new CommandInputBinding declarations; a normal capability input
// is declared as before.
const (
	// ExpectedVersionInput names the business version the caller read. The
	// CLI and the capability input map spell names in snake case; the JSON
	// operation contract spells the same field expectedVersion.
	ExpectedVersionInput = "expected_version"
	// ExpectedVersionAlias is the operation contract's JSON spelling, accepted
	// as an alias in an input map as well.
	ExpectedVersionAlias = "expectedVersion"
	// ExpectedStateInputPrefix prefixes one attribute whose read value is a
	// precondition, for example "expected:sales.order_line.unit_price".
	ExpectedStateInputPrefix = "expected:"
	// ExpectedNullInputPrefix states that the attribute had no value when the
	// caller read it, for example "expected_null:sales.order_line.unit_price".
	// An input map holds text only, so NULL needs its own name; its value is empty.
	ExpectedNullInputPrefix = "expected_null:"
)

// IsCheckInputName reports whether an input name belongs to the precondition
// namespace rather than to the capability's write parameters.
func IsCheckInputName(name string) bool {
	return name == ExpectedVersionInput || name == ExpectedVersionAlias ||
		(strings.HasPrefix(name, ExpectedStateInputPrefix) && len(name) > len(ExpectedStateInputPrefix)) ||
		(strings.HasPrefix(name, ExpectedNullInputPrefix) && len(name) > len(ExpectedNullInputPrefix))
}

// EffectReadsCheckInput reports whether a save of this effect compares the
// precondition a check input states: the version of a Data that declares a
// version column, or a value of an attribute that Data stores. A run plan has
// one value map for every step, so this is what keeps the value read for one
// step's Data away from a step that would refuse it.
func EffectReadsCheckInput(world ir.World, effect *semantic.DataEffect, name string) bool {
	if effect == nil || !IsCheckInputName(name) ||
		(effect.Kind != semantic.DataEffectUpdate && effect.Kind != semantic.DataEffectDelete) {
		return false
	}
	mapping, ok := persistenceMappingFor(world, effect.Data)
	if !ok {
		return false
	}
	if name == ExpectedVersionInput || name == ExpectedVersionAlias {
		return mapping.VersionAttribute != ""
	}
	attributeName, null := strings.CutPrefix(name, ExpectedNullInputPrefix)
	if !null {
		attributeName = strings.TrimPrefix(name, ExpectedStateInputPrefix)
	}
	attribute, ok := expectedAttribute(dataAttributes(world, effect.Data), attributeName)
	if !ok {
		return false
	}
	_, stored := mappedColumnForAttribute(mapping, attribute)
	return stored
}

// CheckInputConflict refuses the preconditions that a save of this capability
// would refuse from the declarations and the input alone: one attribute stated
// both as a value and as NULL (under one name or two), two different versions, a
// NULL that carries a value, a prefix that names no attribute, or a reserved
// name that the capability declares as its own input. A run plan asks
// it for every step before the first one saves. A missing precondition is not
// judged here: a step that an earlier attempt finished needs none.
func CheckInputConflict(world ir.World, capability *semantic.Capability, values map[string]string) error {
	if capability == nil {
		return nil
	}
	stated := map[string]string{}
	for name, value := range values {
		if name == ExpectedStateInputPrefix || name == ExpectedNullInputPrefix || EffectReadsCheckInput(world, capability.Effect, name) {
			stated[name] = value
		}
	}
	var plan applicationview.CommandPlan
	for _, input := range capability.Inputs {
		name := string(input.Name)
		plan.Inputs = append(plan.Inputs, applicationview.CommandPlanInput{Name: name})
		if value, given := values[name]; given && IsCheckInputName(name) {
			stated[name] = value // a declared input under a reserved name is always refused
		}
	}
	if len(stated) == 0 {
		return nil
	}
	_, state, version, err := extractCheckInputs(plan, stated)
	if err == nil {
		mapping, _ := persistenceMappingFor(world, capability.Effect.Data)
		_, _, _, err = resolveExpectations(world, capability.Effect, mapping, Request{ExpectedState: state, ExpectedVersion: version}, nil)
	}
	if err != nil {
		return fmt.Errorf("%s: %w (its read values: %s)", capability.ID, err, strings.Join(slices.Sorted(maps.Keys(stated)), ", "))
	}
	return nil
}

// extractCheckInputs removes the reserved precondition names from the write
// input map and places their values, unchanged, in the operation contract's
// typed fields. A name declared as a capability input as well is refused
// instead of letting one meaning overwrite the other.
func extractCheckInputs(plan applicationview.CommandPlan, inputs map[string]string) (map[string]string, map[string]*string, *string, error) {
	declared := map[string]bool{}
	for _, input := range plan.Inputs {
		declared[input.Name] = true
	}
	writeInputs := make(map[string]string, len(inputs))
	var state map[string]*string
	var version *string
	for name, value := range inputs {
		switch {
		case name == ExpectedVersionInput || name == ExpectedVersionAlias:
			if declared[name] {
				return nil, nil, nil, fmt.Errorf("input %s is both a capability input and the business version; the name collision is refused", name)
			}
			if version != nil {
				return nil, nil, nil, fmt.Errorf("the business version is stated more than once")
			}
			versionValue := value
			version = &versionValue
		case strings.HasPrefix(name, ExpectedStateInputPrefix), strings.HasPrefix(name, ExpectedNullInputPrefix):
			if declared[name] {
				return nil, nil, nil, fmt.Errorf("input %s is both a capability input and an expected-state value; the name collision is refused", name)
			}
			attribute, null := strings.CutPrefix(name, ExpectedNullInputPrefix)
			if !null {
				attribute = strings.TrimPrefix(name, ExpectedStateInputPrefix)
			}
			if attribute == "" {
				return nil, nil, nil, fmt.Errorf("check input %s names no attribute", name)
			}
			if state == nil {
				state = map[string]*string{}
			}
			if _, stated := state[attribute]; stated {
				return nil, nil, nil, fmt.Errorf("the value read for %s is stated both as a value and as NULL", attribute)
			}
			if null {
				if value != "" {
					return nil, nil, nil, fmt.Errorf("check input %s carries a value; NULL has none", name)
				}
				state[attribute] = nil
				continue
			}
			stateValue := value
			state[attribute] = &stateValue
		default:
			writeInputs[name] = value
		}
	}
	return writeInputs, state, version, nil
}

// expectedInputError marks a deterministic refusal of the caller's
// precondition input (an unknown attribute, a missing or conflicting version,
// or a value the declared counter cannot carry). Invoker.execute maps this
// error to INVALID_COMMAND_INPUT when it can show that the Executor wrote
// nothing. From an Executor that may have written first, such as one that wraps
// the save, it becomes COMMAND_EXECUTION_FAILED with an unknown effect. A Postgres executor sees the
// same error after building the typed change, before any write reaches the
// Store.
type expectedInputError struct {
	message string
}

func (e *expectedInputError) Error() string { return e.message }

func invalidExpectedInput(format string, args ...any) error {
	return &expectedInputError{message: fmt.Sprintf(format, args...)}
}
