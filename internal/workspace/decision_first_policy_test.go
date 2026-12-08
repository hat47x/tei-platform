package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// A decision states how many rows may apply to one record. `unique` claims
// exactly one; `first` takes the earliest row in table order. This file fixes
// what `first` means, written from the tables.
//
// The expected answers are here, not read back from the analysis.

const firstManifest = "workspace: decision_first_policy_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const firstNative = `namespace sales

data Order {
    attribute purchase_amount type std.decimal
}
`

const firstOperators = "```tei\nnamespace sales\n\n" +
	"operator sales.rate:\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

// Two rows overlap for 5000 ..< 10000: under first the earlier row answers.
const firstTable = `<!-- tei: decision of sales.rate first -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |
| 5000 .. | 2 |
`

func firstWorkspace(t *testing.T, table string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"tei.workspace.yaml":              firstManifest,
		"semantic/sales/order.tei":        firstNative,
		"semantic/sales/operators.tei.md": firstOperators,
		"semantic/sales/decisions.tei.md": table,
	} {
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

// A record in the overlap answers from the earlier row under `first`: 5000
// applies to both rows, and the first row's answer 1 wins.
func TestFirstPolicyTakesTheEarlierRow(t *testing.T) {
	loaded, err := Load(firstWorkspace(t, firstTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables) != 1 {
		t.Fatalf("decision tables = %d, want 1", len(loaded.DecisionTables))
	}
	record := DecisionRecord{"purchase_amount": firstNumber(t, "5000")}
	inference, err := ApplyDecisionTable(loaded.DecisionTables[0], record)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	// The expectation follows from the table: 5000 is below 10000, so row 1
	// applies; it is also at or above 5000, so row 2 applies; first takes row 1.
	if got, want := inference.Outcome, DecisionMatched; got != want {
		t.Fatalf("outcome = %q, want %q", got, want)
	}
	if inference.Row != 1 || inference.Answer != "1" {
		t.Fatalf("answered row %d as %q, want row 1 as \"1\"", inference.Row, inference.Answer)
	}
	// Both applying rows are reported, so a reader sees the answer depended on
	// the order.
	if len(inference.Rows) != 2 || inference.Rows[0] != 1 || inference.Rows[1] != 2 {
		t.Fatalf("rows = %v, want [1 2]", inference.Rows)
	}
}

// Below the overlap only one row applies, so `first` and `unique` answer the
// same: the policy changes nothing when the table is unambiguous.
func TestFirstPolicyOutsideTheOverlapAnswersTheOneRow(t *testing.T) {
	loaded, err := Load(firstWorkspace(t, firstTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{"purchase_amount": firstNumber(t, "1000")}
	inference, err := ApplyDecisionTable(loaded.DecisionTables[0], record)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Row != 1 || inference.Answer != "1" || len(inference.Rows) != 1 {
		t.Fatalf("answered row %d (%v) as %q, want row 1 alone as \"1\"", inference.Row, inference.Rows, inference.Answer)
	}
}

// Above the overlap only the second row applies.
func TestFirstPolicyAboveTheOverlapAnswersTheSecondRow(t *testing.T) {
	loaded, err := Load(firstWorkspace(t, firstTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{"purchase_amount": firstNumber(t, "20000")}
	inference, err := ApplyDecisionTable(loaded.DecisionTables[0], record)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Row != 2 || inference.Answer != "2" {
		t.Fatalf("answered row %d as %q, want row 2 as \"2\"", inference.Row, inference.Answer)
	}
}

// `unique` still calls two applying rows a conflict: the policy, not the
// inference, is what changed.
func TestUniquePolicyStillReportsAConflict(t *testing.T) {
	table := strings.Replace(firstTable, "decision of sales.rate first", "decision of sales.rate unique", 1)
	loaded, err := Load(firstWorkspace(t, table))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{"purchase_amount": firstNumber(t, "5000")}
	inference, err := ApplyDecisionTable(loaded.DecisionTables[0], record)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := inference.Outcome, DecisionConflict; got != want {
		t.Fatalf("outcome = %q, want %q under unique", got, want)
	}
}

// The analysis still reports the overlap under `first`: two applying rows mean
// the answer depends on the order, so a reader is told which pair competes.
func TestFirstPolicyStillReportsTheOverlap(t *testing.T) {
	loaded, err := Load(firstWorkspace(t, firstTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	findings := AnalyzeDecisionTable(loaded.DecisionTables[0])
	var overlap bool
	for _, finding := range findings {
		if finding.Kind != DecisionFindingOverlap {
			continue
		}
		overlap = true
		if !strings.Contains(finding.Message, "row 1") || !strings.Contains(finding.Message, "row 2") {
			t.Fatalf("message = %q, want it to name both rows", finding.Message)
		}
	}
	if !overlap {
		t.Fatalf("findings = %+v, want an overlap under first", findings)
	}
}

// The syntax reads `first`, and refuses a policy it does not know by naming
// both it reads.
func TestDecisionMarkReadsFirstAndRefusesAnotherPolicy(t *testing.T) {
	loaded, err := Load(firstWorkspace(t, firstTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got, want := string(loaded.DecisionTables[0].HitPolicy), string(syntax.DecisionHitPolicyFirst); got != want {
		t.Fatalf("hit policy = %q, want %q", got, want)
	}
	// A policy the syntax does not read is refused at its word.
	_, err = Load(firstWorkspace(t, strings.Replace(firstTable, "first", "any", 1)))
	if err == nil {
		t.Fatalf("hit policy \"any\" was accepted")
	}
	if !strings.Contains(err.Error(), "unique or first") {
		t.Fatalf("message = %q, want it to name the policies the syntax reads", err.Error())
	}
}

func firstNumber(t *testing.T, text string) DecisionInputValue {
	t.Helper()
	number, err := semantic.ParseOperatorCaseValue(text)
	if err != nil {
		t.Fatalf("number %q: %v", text, err)
	}
	return DecisionInputValue{State: DecisionValuePresent, Number: number}
}
