package workspace

import (
	"strings"
	"testing"
)

// A row-example cell is written the way section 8.3 fixes for its input's
// declared type. The table is read before the signature is known, so the cell is
// carried as written and checked where the declaration is in hand.
//
// Before this, a `number of each row` column accepted `2026-04-01`, `"A-100"`
// and `true`: `Load` and `tei validate` said `ok`, and the evaluator refused the
// same statement only when it selected an implementation. The author learned
// about the wrong cell from the read, not from the cell.
func TestTEIMDRefusesAWrongTypeRowExampleCellAtTheCell(t *testing.T) {
	for _, tc := range []struct {
		name string
		cell string
		want string
	}{
		{"a date written in a number column", "2026-04-01", "decimal"},
		{"a quoted text written in a number column", `"A-100"`, "decimal"},
		{"a truth written in a number column", "true", "decimal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := copyTEIMDRuleWorkspace(t)
			rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
			writeTEIMDTestFile(t, root, "semantic/sales/zz-row-cell.tei.md",
				"# 行集合の例\n\n"+
					"```tei\nnamespace sales\n\n"+
					"operator sales.every_at_most:\n"+
					"  takes value: number of each row\n"+
					"  takes limit: number\n```\n\n"+
					"<!-- tei: cases of sales.every_at_most expecting satisfied -->\n"+
					"| value | limit |\n| --- | --- |\n| "+tc.cell+" | 5 |\n")
			_, err := Load(root)
			if err == nil {
				t.Fatalf("%q was read as a number row cell", tc.cell)
			}
			// The message quotes the cell with %q, so the search text is the
			// cell without its surrounding quotes for a quoted text cell.
			cellText := strings.Trim(tc.cell, `"`)
			for _, want := range []string{"value", "number", cellText, tc.want} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("the refusal does not say %q: %v", want, err)
				}
			}
		})
	}
}

// The three states a row cell may hold for every type stay accepted: a correct
// value, an empty cell (the row holds no value), and the word for not read.
func TestTEIMDAcceptsTheThreeRowCellStatesForATypedColumn(t *testing.T) {
	for _, tc := range []struct {
		name string
		cell string
	}{
		{"a correct number", "2"},
		{"an empty cell", ""},
		{"the not-read word", "not-fetched"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := copyTEIMDRuleWorkspace(t)
			rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
			writeTEIMDTestFile(t, root, "semantic/sales/zz-row-cell-ok.tei.md",
				"# 行集合の例\n\n"+
					"```tei\nnamespace sales\n\n"+
					"operator sales.every_at_most:\n"+
					"  takes value: number of each row\n"+
					"  takes limit: number\n```\n\n"+
					"<!-- tei: cases of sales.every_at_most expecting satisfied -->\n"+
					"| value | limit |\n| --- | --- |\n| "+tc.cell+" | 5 |\n")
			if _, err := Load(root); err != nil {
				t.Fatalf("a legal row cell was refused: %v", err)
			}
		})
	}
}

// A presence column's cell states one of its two words, so a decimal is refused
// where the declaration is in hand (section 8.6).
func TestTEIMDRefusesADecimalInAPresenceRowColumn(t *testing.T) {
	root := copyTEIMDRuleWorkspace(t)
	rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
	writeTEIMDTestFile(t, root, "semantic/sales/zz-row-presence.tei.md",
		"# 行集合の presence\n\n"+
			"```tei\nnamespace sales\n\n"+
			"operator sales.every_present:\n"+
			"  takes value: presence of each row\n```\n\n"+
			"<!-- tei: cases of sales.every_present expecting satisfied -->\n"+
			"| value |\n| --- |\n| 1 |\n")
	_, err := Load(root)
	if err == nil {
		t.Fatal("a decimal was read as a presence row cell")
	}
	for _, want := range []string{"presence", "present", "absent", "1"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal does not say %q: %v", want, err)
		}
	}
}
