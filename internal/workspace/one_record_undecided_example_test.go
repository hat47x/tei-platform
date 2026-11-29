package workspace

import (
	"strings"
	"testing"

	"tei/internal/semantic"
)

// Section 8 says an example may state that the rule holds, that it does not, or
// that it cannot be told. The row-set form already wrote `undecided`; the
// one-record form refused it ("expect is written satisfied or not-satisfied"),
// so the same contract was read two ways. The third answer is read here and
// carried as Expected, while satisfied/not-satisfied keep the two-value form.
func TestTEIMDReadsAnUndecidedOneRecordExample(t *testing.T) {
	root := copyTEIMDRuleWorkspace(t)
	rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
	writeTEIMDTestFile(t, root, "semantic/sales/zz-undecided.tei.md",
		"# 判定できない例\n\n"+
			"```tei\nnamespace sales\n\n"+
			"operator sales.non_negative:\n  takes value: number\n```\n\n"+
			"<!-- tei: cases of sales.non_negative -->\n"+
			"| value | expect |\n| --- | --- |\n"+
			"| not-fetched | undecided |\n"+
			"| 5 | satisfied |\n"+
			"| -1 | not-satisfied |\n")
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("an example stating undecided was refused: %v", err)
	}
	var cases []semantic.OperatorCase
	for _, ns := range loaded.World.Semantics {
		for _, operator := range ns.Operators {
			if string(operator.ID) == "sales.non_negative" {
				cases = operator.Cases
			}
		}
	}
	if len(cases) != 3 {
		t.Fatalf("cases=%d, want the three the table states: %+v", len(cases), cases)
	}
	undecided := cases[0]
	if undecided.Answer() != semantic.OperatorExpectUndecided {
		t.Fatalf("the first example answers %q, not undecided: %+v", undecided.Answer(), undecided)
	}
	if undecided.Value != "" {
		t.Fatalf("an undecided example states a value %q; its one cell is the word for not read", undecided.Value)
	}
	if got := undecided.Inputs["value"]; got != semantic.RowCellNotFetched {
		t.Fatalf("the undecided example's cell is %q, want %q", got, semantic.RowCellNotFetched)
	}
	// The two value examples keep the two-value form, so their JSON is unchanged.
	if cases[1].Answer() != semantic.OperatorExpectSatisfied || cases[1].Expected != "" {
		t.Fatalf("the satisfied example was carried as %+v", cases[1])
	}
	if cases[2].Answer() != semantic.OperatorExpectNotSatisfied || cases[2].Expected != "" {
		t.Fatalf("the not-satisfied example was carried as %+v", cases[2])
	}
}

// A word the design does not give is still refused, and the refusal names all
// three answers so the author knows what may be written.
func TestTEIMDRefusesAnUnknownOneRecordExpectation(t *testing.T) {
	root := copyTEIMDRuleWorkspace(t)
	rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
	writeTEIMDTestFile(t, root, "semantic/sales/zz-bad-expect.tei.md",
		"# 悪い期待\n\n"+
			"```tei\nnamespace sales\n\n"+
			"operator sales.non_negative:\n  takes value: number\n```\n\n"+
			"<!-- tei: cases of sales.non_negative -->\n"+
			"| value | expect |\n| --- | --- |\n"+
			"| 5 | maybe |\n")
	_, err := Load(root)
	if err == nil {
		t.Fatal("an unknown expectation word was accepted")
	}
	for _, want := range []string{"satisfied", "not-satisfied", "undecided", "maybe"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal does not name %q: %v", want, err)
		}
	}
}
