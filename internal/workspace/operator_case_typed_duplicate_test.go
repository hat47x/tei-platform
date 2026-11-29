package workspace

import (
	"strings"
	"testing"
)

// A table states one example once (section 8.1). The one-record form reads a
// cell of any type by section 8.3's writing, so a repeated example of a date, a
// quoted text or a truth is refused exactly as a repeated decimal is. Before
// this, the comparison read only a decimal and every typed cell was "not a
// decimal", so two equal typed examples were read as two different ones and the
// Load accepted the table.
//
// The expectations are read from section 8.1, not from the code.
func TestTEIMDRefusesARepeatedTypedExampleCell(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		cell  string
	}{
		{"two dates", "date", "2026-04-01"},
		{"two quoted texts", "text", `"A-100"`},
		{"two truths", "truth", "true"},
		{"two decimals", "number", "5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := copyTEIMDRuleWorkspace(t)
			rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
			writeTEIMDTestFile(t, root, "semantic/sales/zz-repeat.tei.md",
				"# 重複した例\n\n"+
					"```tei\nnamespace sales\n\n"+
					"operator sales.same_"+tc.input+":\n"+
					"  takes value: "+tc.input+"\n```\n\n"+
					"<!-- tei: cases of sales.same_"+tc.input+" -->\n"+
					"| value | expect |\n| --- | --- |\n"+
					"| "+tc.cell+" | satisfied |\n| "+tc.cell+" | satisfied |\n")
			_, err := Load(root)
			if err == nil {
				t.Fatalf("a table stating %s twice was accepted", tc.name)
			}
			if !strings.Contains(err.Error(), "written more than once") {
				t.Fatalf("the refusal does not name the repetition: %v", err)
			}
		})
	}
}

// Two examples that state different values of a type are not a repetition: the
// writing decides, and two different dates are two examples.
func TestTEIMDAcceptsTwoDifferentTypedExamples(t *testing.T) {
	root := copyTEIMDRuleWorkspace(t)
	rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
	writeTEIMDTestFile(t, root, "semantic/sales/zz-two-dates.tei.md",
		"# 二つの日付\n\n"+
			"```tei\nnamespace sales\n\n"+
			"operator sales.same_date:\n"+
			"  takes value: date\n```\n\n"+
			"<!-- tei: cases of sales.same_date -->\n"+
			"| value | expect |\n| --- | --- |\n"+
			"| 2026-04-01 | satisfied |\n| 2026-04-02 | not-satisfied |\n")
	if _, err := Load(root); err != nil {
		t.Fatalf("two different dates were refused as one example: %v", err)
	}
}
