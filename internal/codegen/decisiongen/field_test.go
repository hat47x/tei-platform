package decisiongen_test

import (
	"strings"
	"testing"

	"tei/internal/codegen/decisiongen"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// Two inputs that would be one Go field, or a name Go cannot export, are
// refused before a file is written, and the list says so too (#5836).
func TestInputNamesThatCannotBeFieldsAreRefused(t *testing.T) {
	for _, name := range []string{"member__class", "member_class_", "区分"} {
		table := discountTable()
		table.Inputs[1] = workspace.DecisionInput{Name: name, Input: semantic.OperatorInputDeclaration{Name: name, Type: semantic.OperatorInputNumber}}
		verdict := workspace.DecisionCodegenVerdictFor(table)
		if verdict.Lowerable || !strings.Contains(verdict.Reason, name) {
			t.Errorf("verdict for %q: %+v", name, verdict)
		}
		if _, err := decisiongen.Generate(table, "rules"); err == nil {
			t.Errorf("generated a file for input %q", name)
		}
	}
}
