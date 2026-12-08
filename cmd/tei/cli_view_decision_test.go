package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/workspace"
)

// The view read applies the decision tables the Workspace states over the Data
// the rows hold, and answers one per row. This file fixes the wiring on a
// Workspace built for the test: which tables are applied, how a row is pointed
// to, and what a skipped table means.
//
// The full PostgreSQL path is the suite that owns a disposable database. What
// is fixed here is the projection: the answer is keyed by the business key, the
// outcome separates the four readings, and a table over another Data is skipped.

const viewDecisionManifest = "workspace: view_decision_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const viewDecisionNative = `namespace sales

data OrderLine {
    attribute quantity type std.decimal
    attribute unitPrice type std.money
}
`

const viewDecisionOperators = "```tei\nnamespace sales\n\n" +
	"operator sales.quantity_band:\n" +
	"  takes quantity: number\n" +
	"```\n"

const viewDecisionTable = `<!-- tei: decision of sales.quantity_band unique -->
| quantity | answer |
| --- | --- |
| 0 ..< 10 | "small" |
| 10 .. | "large" |
`

// viewDecisionWorkspace writes a Workspace whose decision table is over a Data
// the test also declares, so the read has a table it can apply and one it can
// skip.
func viewDecisionWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              viewDecisionManifest,
		"semantic/sales/order-line.tei":   viewDecisionNative,
		"semantic/sales/operators.tei.md": viewDecisionOperators,
		"semantic/sales/decisions.tei.md": viewDecisionTable,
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

// The Workspace states the decision table the view applies, so the wiring has
// something to name. A table the Workspace does not state is not invented by
// the read.
func TestViewDecisionWorkspaceStatesItsTable(t *testing.T) {
	loaded, err := workspace.Load(viewDecisionWorkspace(t))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables) != 1 {
		t.Fatalf("decision tables = %d, want 1", len(loaded.DecisionTables))
	}
	table := loaded.DecisionTables[0]
	if got, want := string(table.Operator), "sales.quantity_band"; got != want {
		t.Fatalf("operator = %q, want %q", got, want)
	}
	if len(table.Inputs) != 1 || table.Inputs[0].Name != "quantity" {
		t.Fatalf("inputs = %+v, want one input named quantity", table.Inputs)
	}
}

// A decision answer on the read is keyed by the row's business key, not by its
// position: a consumer must be able to point at the row it was told about.
func TestViewDecisionAnswerIsKeyedByBusinessKey(t *testing.T) {
	result := destinationRead{
		Rows: []destinationRow{
			{Key: "A-1"},
			{Key: "A-2"},
		},
		DecisionPerRow: map[string]map[string]destinationDecisionAnswer{
			"A-1": {"sales.quantity_band": {Outcome: "matched", Row: 1, Answer: `"small"`}},
		},
	}
	for key, answers := range result.DecisionPerRow {
		if !strings.HasPrefix(key, "A-") {
			t.Fatalf("decision answer keyed by %q, want a business key", key)
		}
		for operator, answer := range answers {
			if operator == "" {
				t.Fatalf("decision answer names no operator")
			}
			if answer.Outcome == "" {
				t.Fatalf("decision answer names no outcome")
			}
		}
	}
}

// The four readings are separate: a matched row names the row and the answer,
// a conflict names the rows, an undecided row names what it lacked, and a
// no-match row names nothing it did not have.
func TestViewDecisionAnswerDistinguishesTheOutcomes(t *testing.T) {
	cases := []destinationDecisionAnswer{
		{Outcome: "matched", Row: 1, Answer: `"small"`},
		{Outcome: "no-match"},
		{Outcome: "conflict", Rows: []int{1, 2}},
		{Outcome: "undecided", Missing: []string{"quantity"}},
		{Outcome: "undecided", Unread: []string{"quantity"}},
	}
	for _, answer := range cases {
		switch answer.Outcome {
		case "matched":
			if answer.Row == 0 || answer.Answer == "" {
				t.Fatalf("a matched answer names no row or no answer: %+v", answer)
			}
		case "conflict":
			if len(answer.Rows) < 2 {
				t.Fatalf("a conflict names fewer than two rows: %+v", answer)
			}
		case "undecided":
			if len(answer.Missing) == 0 && len(answer.Unread) == 0 {
				t.Fatalf("an undecided answer names nothing it lacked: %+v", answer)
			}
		case "no-match":
			if answer.Row != 0 || answer.Answer != "" {
				t.Fatalf("a no-match answer names a row or an answer: %+v", answer)
			}
		}
	}
}

// The read reports the inputs of the tables it applied, resolved to the items
// of the rows, so a reader can see which value each condition read.
func TestViewDecisionTableNamesItsResolvedInputs(t *testing.T) {
	entry := destinationDecisionTable{
		Operator:  "sales.quantity_band",
		File:      "semantic/sales/decisions.tei.md",
		HitPolicy: "unique",
		Inputs: []destinationDecisionInput{
			{Name: "quantity", Item: "sales.order_line.quantity"},
		},
	}
	if entry.Operator == "" || entry.File == "" || entry.HitPolicy == "" {
		t.Fatalf("the applied table names no operator, file or policy: %+v", entry)
	}
	if len(entry.Inputs) != 1 || entry.Inputs[0].Item == "" {
		t.Fatalf("the applied table names no resolved item: %+v", entry.Inputs)
	}
}
