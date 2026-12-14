package semantic

import (
	"fmt"
	"strings"

	"tei/internal/core"
)

// HasConditionalInput reports an explicit input-level if present, separately
// from the legacy ValidationNotAfter field.
func (v Validation) HasConditionalInput() bool {
	for _, input := range v.Inputs {
		if input.IfPresent {
			return true
		}
	}
	return false
}

// CheckConditionalInput is the currently supported subset of the rule normal
// form's conditional binding. Broader signatures and row scopes must not
// silently discard the condition. No absent-value mapping stands in for it.
func CheckConditionalInput(rule Validation, contract Operator) error {
	if !rule.HasConditionalInput() {
		return nil
	}
	if rule.Kind != ValidationOperator || rule.Relation != "" || len(contract.Inputs) != 2 ||
		contract.Inputs[0].Type != OperatorInputDate || contract.Inputs[1].Type != OperatorInputDate ||
		contract.Inputs[0].OfEachRow || contract.Inputs[1].OfEachRow || len(rule.Inputs) != 1 {
		return fmt.Errorf("rule %s: if present currently requires two calendar-day inputs of one record", rule.ID)
	}
	input := rule.Inputs[0]
	name := contract.Inputs[1].Name
	if name == "" {
		name = "value"
	}
	_, err := core.ParseCanonicalID(input.Value)
	if input.Name != name || !strings.Contains(input.Value, ".") || err != nil || input.AbsentAs != "" {
		return fmt.Errorf("rule %s input %q: if present requires a named attribute without an or mapping", rule.ID, input.Name)
	}
	return nil
}
