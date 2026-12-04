package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A decision may state the kind its answers are written as:
//
//	<!-- tei: decision of sales.rate unique answers number -->
//
// This file fixes what that statement checks. The expected outcomes are written
// here from the table, not read back from the resolver.

const answerKindManifest = "workspace: decision_answer_kind_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const answerKindNative = `namespace sales

data Order {
    attribute purchase_amount type std.decimal
}
`

const answerKindOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

func answerKindWorkspace(t *testing.T, markdown string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              answerKindManifest,
		"semantic/sales/order.tei":        answerKindNative,
		"semantic/sales/operators.tei.md": answerKindOperators,
		"semantic/sales/decisions.tei.md": markdown,
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// The declared kind is kept with the table, so a reader can see what every
// answer is meant to be without looking at each cell.
func TestDecisionReadsTheAnswerKindTheMarkStates(t *testing.T) {
	markdown := "# rate\n\n" + `<!-- tei: decision of sales.rate unique answers number -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
	loaded, err := Load(answerKindWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables) != 1 {
		t.Fatalf("decision tables = %d, want 1", len(loaded.DecisionTables))
	}
	// The kind is part of the resolved table, so a later reader sees it.
	table := loaded.DecisionTables[0]
	if got, want := string(table.AnswerKind), "number"; got != want {
		t.Fatalf("answer kind = %q, want %q", got, want)
	}
}

// A number answer that is not a number is refused at the cell, so an answer a
// reader would compare as one kind is not silently another.
func TestDecisionRefusesAnAnswerThatIsNotTheStatedKind(t *testing.T) {
	cases := []struct {
		name   string
		mark   string
		answer string
		want   string
	}{
		{
			"a number answer written as a text",
			"unique answers number",
			`"0"`,
			"is not a number",
		},
		{
			"a text answer written without quotes",
			"unique answers text",
			"0",
			"is not a text",
		},
		{
			"a truth answer written as a number",
			"unique answers truth",
			"1",
			"is not a truth",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			markdown := "# rate\n\n<!-- tei: decision of sales.rate " + tc.mark + " -->\n" +
				"| purchase_amount | answer |\n| --- | --- |\n| 0 .. | " + tc.answer + " |\n"
			_, err := Load(answerKindWorkspace(t, markdown))
			if err == nil {
				t.Fatalf("the table was accepted; the answer %q is not the stated kind", tc.answer)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("message = %q, want it to contain %q", err.Error(), tc.want)
			}
		})
	}
}

// A table that states no answer kind keeps its cells as written: the check is
// opt-in, because a table that says nothing about its answers does not promise
// one kind.
func TestDecisionWithoutAnAnswerKindKeepsTheCellAsWritten(t *testing.T) {
	markdown := "# rate\n\n" + `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
	loaded, err := Load(answerKindWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := loaded.DecisionTables[0].AnswerKind; got != "" {
		t.Fatalf("answer kind = %q, want none", got)
	}
	if got, want := loaded.DecisionTables[0].Rows[0].Answer, "0"; got != want {
		t.Fatalf("answer = %q, want %q", got, want)
	}
}

// The kind may be stated before or after the domain, because both are
// statements about the table and neither depends on the other's position.
func TestDecisionReadsTheAnswerKindInEitherOrder(t *testing.T) {
	for _, mark := range []string{
		`unique within purchase_amount 0 .. answers number`,
		`unique answers number within purchase_amount 0 ..`,
	} {
		markdown := "# rate\n\n<!-- tei: decision of sales.rate " + mark + " -->\n" +
			"| purchase_amount | answer |\n| --- | --- |\n| 0 .. | 0 |\n"
		loaded, err := Load(answerKindWorkspace(t, markdown))
		if err != nil {
			t.Fatalf("load %q: %v", mark, err)
		}
		table := loaded.DecisionTables[0]
		if got, want := string(table.AnswerKind), "number"; got != want {
			t.Fatalf("%q: answer kind = %q, want %q", mark, got, want)
		}
		if len(table.Domains) != 1 {
			t.Fatalf("%q: domains = %d, want 1", mark, len(table.Domains))
		}
	}
}

// An answer kind this tei does not read is refused at the mark rather than
// treated as no kind.
func TestDecisionRefusesAnAnswerKindItDoesNotRead(t *testing.T) {
	markdown := "# rate\n\n<!-- tei: decision of sales.rate unique answers date -->\n" +
		"| purchase_amount | answer |\n| --- | --- |\n| 0 .. | 0 |\n"
	_, err := Load(answerKindWorkspace(t, markdown))
	if err == nil {
		t.Fatalf("the answer kind date was accepted")
	}
	if !strings.Contains(err.Error(), "date") {
		t.Fatalf("message = %q, want it to name the kind", err.Error())
	}
}
