package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
)

// A decision may write which input its predecessor's answer feeds, in the same
// word of the mark that states the order:
//
//	<!-- tei: decision of sales.final_rate unique after sales.rate takes band -->
//
// §67.2 called this 候補B: the table states the feed, so the answer a decision
// reads is written beside the order that produces it instead of on a caller's
// command line. This file fixes what the table's own feed means.
//
// The expected answers are written here from the two tables.

const bindingManifest = "workspace: decision_after_binding_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const bindingNative = `namespace sales

data Order {
    attribute purchase_amount type std.decimal
}
`

const bindingOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator final_rate:\n" +
	"  takes purchase_amount: number\n" +
	"  takes band: number\n" +
	"```\n"

// The mark states both the order and the feed.
const bindingTables = `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |
| 10000 .. | 2 |

<!-- tei: decision of sales.final_rate unique after sales.rate takes band -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 ..< 10000 | 1 | 10 |
| 0 ..< 10000 | 2 | 20 |
| 10000 .. | 1 | 30 |
| 10000 .. | 2 | 40 |
`

func bindingWorkspace(t *testing.T, tables string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"tei.workspace.yaml":              bindingManifest,
		"semantic/sales/order.tei":        bindingNative,
		"semantic/sales/operators.tei.md": bindingOperators,
		"semantic/sales/decisions.tei.md": tables,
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

// The syntax reads the feed the mark states, and the Workspace carries it.
func TestDecisionMarkReadsTheFeedItStates(t *testing.T) {
	loaded, err := Load(bindingWorkspace(t, bindingTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables) != 2 {
		t.Fatalf("decision tables = %d, want 2", len(loaded.DecisionTables))
	}
	finalRate := loaded.DecisionTables[1]
	if got, want := string(finalRate.Operator), "sales.final_rate"; got != want {
		t.Fatalf("operator = %q, want %q", got, want)
	}
	if len(finalRate.After) != 1 {
		t.Fatalf("after = %d, want the one the mark states", len(finalRate.After))
	}
	dependency := finalRate.After[0]
	if got, want := string(dependency.Operator), "sales.rate"; got != want {
		t.Fatalf("after operator = %q, want %q", got, want)
	}
	// This is the mark's feed, not a caller's.
	if got, want := dependency.Takes, "band"; got != want {
		t.Fatalf("takes = %q, want %q", got, want)
	}
}

// The table's own feed is used without the caller stating one: the earlier
// decision is decided first, its answer reaches `band`, and the later decision
// answers from the row that band selects.
//
// A record of 5000 answers band 1, and the later table's first row answers 10.
func TestTableFeedAnswersWithoutACallerBinding(t *testing.T) {
	loaded, err := Load(bindingWorkspace(t, bindingTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{"purchase_amount": bindingNumber(t, "5000")}
	// No caller bindings at all: the mark states the feed.
	got, err := ApplyOrderedDecision(loaded, "sales.final_rate", record, nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(got.Predecessors) != 1 {
		t.Fatalf("predecessors = %d, want the one the mark states", len(got.Predecessors))
	}
	predecessor := got.Predecessors[0]
	if !predecessor.Offered || predecessor.Input != "band" {
		t.Fatalf("the table's feed did not offer the answer to band: %+v", predecessor)
	}
	if got, want := got.Inference.Outcome, DecisionMatched; got != want {
		t.Fatalf("outcome = %q, want %q", got, want)
	}
	if got.Inference.Row != 1 || got.Inference.Answer != "10" {
		t.Fatalf("answered row %d as %q, want row 1 as \"10\"", got.Inference.Row, got.Inference.Answer)
	}
}

// Across the band boundary the table's feed carries the other answer: 12000
// answers band 2, and the later table's fourth row answers 40.
func TestTableFeedFollowsTheEarlierAnswerAcrossBands(t *testing.T) {
	loaded, err := Load(bindingWorkspace(t, bindingTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{"purchase_amount": bindingNumber(t, "12000")}
	got, err := ApplyOrderedDecision(loaded, "sales.final_rate", record, nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got.Inference.Row != 4 || got.Inference.Answer != "40" {
		t.Fatalf("answered row %d as %q, want row 4 as \"40\"", got.Inference.Row, got.Inference.Answer)
	}
}

// A caller repeating what the mark states is agreeing, not changing it: the
// answer is the same as with no caller binding.
func TestCallerRepeatingTheTableFeedIsAccepted(t *testing.T) {
	loaded, err := Load(bindingWorkspace(t, bindingTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{"purchase_amount": bindingNumber(t, "5000")}
	got, err := ApplyOrderedDecision(loaded, "sales.final_rate", record, []DecisionAnswerBinding{
		{From: "sales.rate", To: "band"},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got.Inference.Row != 1 || got.Inference.Answer != "10" {
		t.Fatalf("answered row %d as %q, want row 1 as \"10\"", got.Inference.Row, got.Inference.Answer)
	}
}

// A caller feeding an input the mark feeds from another decision is refused:
// the two statements cannot both hold, and one would be silently ignored.
func TestCallerCompetingWithTheTableFeedIsRefused(t *testing.T) {
	// A second predecessor, so the caller's feed can name a different decision.
	tables := `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 1 |

<!-- tei: decision of sales.audit unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 9 |

<!-- tei: decision of sales.final_rate unique after sales.rate takes band after sales.audit -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 .. | 1 | 10 |
| 0 .. | 2 | 20 |
`
	operators := bindingOperators + "\n" +
		"```tei\nnamespace sales\n\n" +
		"operator audit:\n" +
		"  takes purchase_amount: number\n" +
		"```\n"
	loaded, err := Load(bindingWorkspaceWithOperators(t, operators, tables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{"purchase_amount": bindingNumber(t, "5000")}
	_, err = ApplyOrderedDecision(loaded, "sales.final_rate", record, []DecisionAnswerBinding{
		{From: "sales.audit", To: "band"},
	})
	if err == nil {
		t.Fatalf("the caller's competing feed was accepted")
	}
	if !strings.Contains(err.Error(), "band") {
		t.Fatalf("message = %q, want it to name the input", err.Error())
	}
}

// A mark that says an answer feeds an input the decision does not read is
// refused at the words that say so: the answer would reach nothing.
func TestMarkRefusesAFeedIntoAnInputItDoesNotRead(t *testing.T) {
	tables := `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 1 |

<!-- tei: decision of sales.final_rate unique after sales.rate takes no_such_input -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 .. | 1 | 10 |
`
	_, err := Load(bindingWorkspace(t, tables))
	if err == nil {
		t.Fatalf("the feed into an unread input was accepted")
	}
	if !strings.Contains(err.Error(), "no_such_input") {
		t.Fatalf("message = %q, want it to name the input", err.Error())
	}
	if !strings.Contains(err.Error(), "reads no input named") {
		t.Fatalf("message = %q, want it to say the decision reads no such input", err.Error())
	}
}

// A mark with `takes` and no input name is refused at its words.
func TestMarkRefusesTakesWithoutAnInput(t *testing.T) {
	tables := `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 1 |

<!-- tei: decision of sales.final_rate unique after sales.rate takes -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 .. | 1 | 10 |
`
	_, err := Load(bindingWorkspace(t, tables))
	if err == nil {
		t.Fatalf("the mark with takes and no input was accepted")
	}
	if !strings.Contains(err.Error(), "takes") {
		t.Fatalf("message = %q, want it to name the word", err.Error())
	}
}

// An order alone still answers as before: no feed means the input is unread.
func TestOrderAloneWithoutTakesLeavesTheInputUnread(t *testing.T) {
	tables := strings.Replace(bindingTables, " after sales.rate takes band", " after sales.rate", 1)
	loaded, err := Load(bindingWorkspace(t, tables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables[1].After) != 1 || loaded.DecisionTables[1].After[0].Takes != "" {
		t.Fatalf("after = %+v, want an order with no feed", loaded.DecisionTables[1].After)
	}
	record := DecisionRecord{"purchase_amount": bindingNumber(t, "5000")}
	got, err := ApplyOrderedDecision(loaded, "sales.final_rate", record, nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := got.Inference.Outcome, DecisionUndecided; got != want {
		t.Fatalf("outcome = %q, want %q with no feed", got, want)
	}
	if len(got.Inference.Unread) != 1 || got.Inference.Unread[0] != "band" {
		t.Fatalf("unread = %v, want [band]", got.Inference.Unread)
	}
}

func bindingWorkspaceWithOperators(t *testing.T, operators, tables string) string {
	t.Helper()
	root := bindingWorkspace(t, tables)
	path := filepath.Join(root, "semantic", "sales", "operators.tei.md")
	if err := os.WriteFile(path, []byte(operators), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func bindingNumber(t *testing.T, text string) DecisionInputValue {
	t.Helper()
	number, err := semantic.ParseOperatorCaseValue(text)
	if err != nil {
		t.Fatalf("number %q: %v", text, err)
	}
	return DecisionInputValue{State: DecisionValuePresent, Number: number}
}
