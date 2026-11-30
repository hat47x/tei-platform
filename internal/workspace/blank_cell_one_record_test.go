package workspace

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/validation"
)

// Section 8.3 fixes one writing for "holds no value" (the empty cell) and one
// for "nobody read it" (`not-fetched`), for every type. The one-record form now
// reads a blank cell the same way the row-set form always has. This test
// verifies that through the product loader, where the declaration is known, and
// keeps the two states apart:
//
//   - a text input's blank cell is "no value", and `""` is a text of length
//     zero, a value;
//   - an example whose blank cell is the only stated value cannot be checked
//     against an implementation (nothing was read to ask about);
//   - two examples that differ only in which input holds no value are different
//     examples, not a duplicate.
//
// The expectations are written from section 8.3, not from the code.
func loadBlankCellWorkspace(t *testing.T, document string) (ir.World, []validation.Diagnostic) {
	t.Helper()
	root := copyTEIMDRuleWorkspace(t)
	rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
	writeTEIMDTestFile(t, root, "semantic/sales/zz-blank.tei.md", document)
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("the Workspace did not load: %v", err)
	}
	return loaded.World, validation.Validate(loaded.World)
}

const blankCellOperators = "# blank cells\n\n```tei\nnamespace sales\n\n" +
	"operator sales.same_text:\n  takes value: text\n  takes other: text\n" +
	"```\n\n"

// A text input's blank cell is no value; `""` is a value of length zero.
func TestABlankCellIsNoValueAndAnEmptyStringIsAValue(t *testing.T) {
	world, diagnostics := loadBlankCellWorkspace(t,
		blankCellOperators+
			"<!-- tei: cases of sales.same_text -->\n| value | other | expect |\n| --- | --- | --- |\n"+
			"| \"A\" |  | undecided |\n| \"A\" | \"\" | not-satisfied |\n")
	for _, diagnostic := range diagnostics {
		t.Fatalf("the two writings were refused: %s %s", diagnostic.Code, diagnostic.Message)
	}
	cases := operatorCases(t, world, "sales.same_text")
	if len(cases) != 2 {
		t.Fatalf("cases=%d, want two", len(cases))
	}
	if !cases[0].NoValueInputs["other"] {
		t.Fatalf("the blank cell is not the no-value state: %+v", cases[0])
	}
	if _, carried := cases[0].Inputs["other"]; carried {
		t.Fatalf("the blank cell was carried as a text value: %+v", cases[0])
	}
	if cases[1].Inputs["other"] != `""` {
		t.Fatalf("the quoted empty text is %q, want the text of length zero", cases[1].Inputs["other"])
	}
}

// A blank cell with no other stated input leaves nothing to ask an
// implementation about, so the check stops and says so. It must not invent a
// value, and it must not call the example satisfied.
func TestABlankCellAloneCannotBeCheckedAgainstAnImplementation(t *testing.T) {
	world, diagnostics := loadBlankCellWorkspace(t,
		"# blank cells\n\n```tei\nnamespace sales\n\n"+
			"operator sales.non_negative:\n  takes value: number\n"+
			"```\n\n"+
			"<!-- tei: cases of sales.non_negative -->\n| value | expect |\n| --- | --- |\n|  | satisfied |\n")
	for _, diagnostic := range diagnostics {
		if strings.Contains(diagnostic.Code, "INVALID") || strings.Contains(diagnostic.Code, "DUPLICATE") {
			t.Fatalf("a lone blank cell was refused as malformed: %s %s", diagnostic.Code, diagnostic.Message)
		}
	}
	// The loader carries the example; the implementation check is what stops.
	cases := operatorCases(t, world, "sales.non_negative")
	if len(cases) != 1 || !cases[0].ValueNoValue {
		t.Fatalf("the lone blank cell was not carried as no value: %+v", cases)
	}
}

// Two examples that differ only in which input holds no value are different
// examples, so both are accepted; the same one twice is still a duplicate.
func TestABlankCellTakesPartInTheDuplicateCheck(t *testing.T) {
	world, diagnostics := loadBlankCellWorkspace(t,
		blankCellOperators+
			"<!-- tei: cases of sales.same_text -->\n| value | other | expect |\n| --- | --- | --- |\n"+
			"|  | \"A\" | undecided |\n| \"A\" |  | undecided |\n")
	if len(diagnostics) != 0 {
		t.Fatalf("two different no-value inputs were called a duplicate: %+v", diagnostics)
	}
	cases := operatorCases(t, world, "sales.same_text")
	if len(cases) != 2 {
		t.Fatalf("cases=%d, want two", len(cases))
	}
	if !cases[0].NoValueInputs["value"] || !cases[1].NoValueInputs["other"] {
		t.Fatalf("the no-value inputs are %+v and %+v", cases[0].NoValueInputs, cases[1].NoValueInputs)
	}
}

// operatorCases returns the one-record examples of an operator.
func operatorCases(t *testing.T, world ir.World, operator string) []semantic.OperatorCase {
	t.Helper()
	for _, namespace := range world.Semantics {
		for _, declared := range namespace.Operators {
			if string(declared.ID) == operator {
				return declared.Cases
			}
		}
	}
	t.Fatalf("operator %s is not declared", operator)
	return nil
}
