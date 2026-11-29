package workspace

import (
	"strings"
	"testing"
)

// A one-record example cell is written the way section 8.3 fixes for the input's
// declared type. The table is read before the signature is known, so the cell is
// carried as written and checked against the declaration where the operator is in
// hand. A wrong-type cell is refused **at the cell**, which is where the author
// fixes it: before this the refusal came from the validator whose Subject is the
// operator, so the finding pointed at the declaration.
//
// The expectations are read from section 8.3's table, not from the code.
func TestTEIMDRefusesAWrongTypeExampleCellAtTheCell(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		cell  string
		want  string
	}{
		{"a date written as digits", "date", "20260401", "YYYY-MM-DD"},
		{"an unquoted text", "text", "100", "quotes"},
		{"a truth written as a number", "truth", "1", "true or false"},
		{"a number written as a truth", "number", "true", "decimal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := copyTEIMDRuleWorkspace(t)
			rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
			writeTEIMDTestFile(t, root, "semantic/sales/zz-wrong-cell.tei.md",
				"# 型の例\n\n"+
					"```tei\nnamespace sales\n\n"+
					"operator sales.same_"+tc.input+":\n"+
					"  takes value: "+tc.input+"\n```\n\n"+
					"<!-- tei: cases of sales.same_"+tc.input+" -->\n"+
					"| value | expect |\n| --- | --- |\n| "+tc.cell+" | satisfied |\n")
			loadErr := func() error {
				_, err := Load(root)
				return err
			}()
			if loadErr == nil {
				t.Fatalf("%q was read as a %s cell", tc.cell, tc.input)
			}
			for _, want := range []string{tc.input, tc.cell, tc.want} {
				if !strings.Contains(loadErr.Error(), want) {
					t.Fatalf("the refusal does not say %q: %v", want, loadErr)
				}
			}
		})
	}
}

// A correct cell keeps loading, so the refusal is about the writing and not
// about typed examples.
func TestTEIMDAcceptsACorrectTypedExampleCell(t *testing.T) {
	for _, tc := range []struct {
		input string
		cell  string
	}{
		{"date", "2026-04-01"}, {"text", `"A-100"`}, {"truth", "true"}, {"number", "100"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			root := copyTEIMDRuleWorkspace(t)
			rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
			writeTEIMDTestFile(t, root, "semantic/sales/zz-good-cell.tei.md",
				"# 型の例\n\n"+
					"```tei\nnamespace sales\n\n"+
					"operator sales.same_"+tc.input+":\n"+
					"  takes value: "+tc.input+"\n```\n\n"+
					"<!-- tei: cases of sales.same_"+tc.input+" -->\n"+
					"| value | expect |\n| --- | --- |\n| "+tc.cell+" | satisfied |\n")
			if _, err := Load(root); err != nil {
				t.Fatalf("a correct %s cell was refused: %v", tc.input, err)
			}
		})
	}
}

// The word for "not read" is a cell of every type (section 8.3), so it stays
// accepted for a typed column as well.
func TestTEIMDAcceptsTheNotReadWordInATypedExampleCell(t *testing.T) {
	root := copyTEIMDRuleWorkspace(t)
	rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
	writeTEIMDTestFile(t, root, "semantic/sales/zz-notread.tei.md",
		"# 型の例\n\n"+
			"```tei\nnamespace sales\n\n"+
			"operator sales.same_date:\n"+
			"  takes value: date\n```\n\n"+
			"<!-- tei: cases of sales.same_date -->\n"+
			"| value | expect |\n| --- | --- |\n| not-fetched | satisfied |\n")
	if _, err := Load(root); err != nil {
		t.Fatalf("the not-read word was refused for a date column: %v", err)
	}
}
