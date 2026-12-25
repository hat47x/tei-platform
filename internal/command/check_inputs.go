package command

import (
	"fmt"
	"strings"

	"tei/internal/applicationview"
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
)

// IsCheckInputName reports whether an input name belongs to the precondition
// namespace rather than to the capability's write parameters.
func IsCheckInputName(name string) bool {
	return name == ExpectedVersionInput || name == ExpectedVersionAlias ||
		(strings.HasPrefix(name, ExpectedStateInputPrefix) && len(name) > len(ExpectedStateInputPrefix))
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
		case strings.HasPrefix(name, ExpectedStateInputPrefix):
			if declared[name] {
				return nil, nil, nil, fmt.Errorf("input %s is both a capability input and an expected-state value; the name collision is refused", name)
			}
			attribute := strings.TrimPrefix(name, ExpectedStateInputPrefix)
			if attribute == "" {
				return nil, nil, nil, fmt.Errorf("check input %s names no attribute", name)
			}
			if state == nil {
				state = map[string]*string{}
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
// error to INVALID_COMMAND_INPUT, not to the retryable
// COMMAND_EXECUTION_FAILED technical failure. A Postgres executor sees the
// same error after building the typed change, before any write reaches the
// Store.
type expectedInputError struct {
	message string
}

func (e *expectedInputError) Error() string { return e.message }

func invalidExpectedInput(format string, args ...any) error {
	return &expectedInputError{message: fmt.Sprintf(format, args...)}
}
