package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
)

// A decision may be applied after another (ﾂｧ61). This file fixes what the order
// means for the inference: the earlier decision is decided first, and its answer
// can feed one input of the later decision (ﾂｧ67.4 蛟呵｣廣).
//
// The expected answers are written here from the tables, not read back from the
// analysis. Every expectation names the record and the two tables that produce
// it.

const orderManifest = "workspace: decision_order_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const orderNative = `namespace sales

data Order {
    attribute purchase_amount type std.decimal
}
`

// Two decisions: the first answers a band from the amount, the second reads
// that band as an input of its own.
const orderOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator final_rate:\n" +
	"  takes purchase_amount: number\n" +
	"  takes band: number\n" +
	"```\n"

const orderTables = `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |
| 10000 .. | 2 |

<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 ..< 10000 | 1 | 10 |
| 0 ..< 10000 | 2 | 20 |
| 10000 .. | 1 | 30 |
| 10000 .. | 2 | 40 |
`

// orderWorkspace writes a Workspace with the two decisions above.
func orderWorkspace(t *testing.T, tables string) string {
	t.Helper()
	return orderWorkspaceWithOperators(t, orderOperators, tables)
}

// orderWorkspaceWithOperators writes a Workspace with the given operator
// declarations and tables, so a test can state the inputs its tables read.
func orderWorkspaceWithOperators(t *testing.T, operators, tables string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"tei.workspace.yaml":              orderManifest,
		"semantic/sales/order.tei":        orderNative,
		"semantic/sales/operators.tei.md": operators,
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

// The earlier decision is decided first, and its answer feeds the later
// decision's input. A record of 5000 therefore answers band 1, and the later
// decision answers 10 from row 1.
func TestOrderedDecisionFeedsTheEarlierAnswer(t *testing.T) {
	loaded, err := Load(orderWorkspace(t, orderTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{
		"purchase_amount": numberValue(t, "5000"),
	}
	got, err := ApplyOrderedDecision(loaded, "sales.final_rate", record, []DecisionAnswerBinding{
		{From: "sales.rate", To: "band"},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(got.Predecessors) != 1 {
		t.Fatalf("predecessors = %d, want the one the table states", len(got.Predecessors))
	}
	predecessor := got.Predecessors[0]
	if got, want := string(predecessor.Operator), "sales.rate"; got != want {
		t.Fatalf("predecessor = %q, want %q", got, want)
	}
	// The earlier decision reads the amount 5000, which is below 10000, so it
	// answers 1 from its first row.
	if got, want := predecessor.Inference.Outcome, DecisionMatched; got != want {
		t.Fatalf("predecessor outcome = %q, want %q", got, want)
	}
	if predecessor.Inference.Row != 1 || predecessor.Inference.Answer != "1" {
		t.Fatalf("predecessor answered row %d as %q, want row 1 as \"1\"", predecessor.Inference.Row, predecessor.Inference.Answer)
	}
	if !predecessor.Offered || predecessor.Input != "band" {
		t.Fatalf("the predecessor's answer was not offered to band: %+v", predecessor)
	}
	// The later decision reads amount 5000 and band 1, so its first row applies.
	if got, want := got.Inference.Outcome, DecisionMatched; got != want {
		t.Fatalf("outcome = %q, want %q", got, want)
	}
	if got.Inference.Row != 1 || got.Inference.Answer != "10" {
		t.Fatalf("answered row %d as %q, want row 1 as \"10\"", got.Inference.Row, got.Inference.Answer)
	}
}

// A record in the upper band changes both decisions: the predecessor answers 2,
// and the later decision reads band 2 with the large amount, answering 40 from
// its fourth row.
func TestOrderedDecisionFollowsTheEarlierAnswerAcrossBands(t *testing.T) {
	loaded, err := Load(orderWorkspace(t, orderTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{
		"purchase_amount": numberValue(t, "12000"),
	}
	got, err := ApplyOrderedDecision(loaded, "sales.final_rate", record, []DecisionAnswerBinding{
		{From: "sales.rate", To: "band"},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got.Predecessors[0].Inference.Answer != "2" {
		t.Fatalf("predecessor answered %q, want \"2\"", got.Predecessors[0].Inference.Answer)
	}
	if got.Inference.Row != 4 || got.Inference.Answer != "40" {
		t.Fatalf("answered row %d as %q, want row 4 as \"40\"", got.Inference.Row, got.Inference.Answer)
	}
}

// Without the binding, the later decision reads band as not fetched, so it is
// undecided and names the input it lacked. The order alone does not supply a
// value: the binding is the caller's statement.
func TestOrderedDecisionWithoutABindingLeavesTheInputUnread(t *testing.T) {
	loaded, err := Load(orderWorkspace(t, orderTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{
		"purchase_amount": numberValue(t, "5000"),
	}
	got, err := ApplyOrderedDecision(loaded, "sales.final_rate", record, nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := got.Inference.Outcome, DecisionUndecided; got != want {
		t.Fatalf("outcome = %q, want %q", got, want)
	}
	if len(got.Inference.Unread) != 1 || got.Inference.Unread[0] != "band" {
		t.Fatalf("unread = %v, want [band]", got.Inference.Unread)
	}
	// The predecessor is still decided and reported: it was decided first, even
	// though no input consumed its answer.
	if len(got.Predecessors) != 1 || got.Predecessors[0].Offered {
		t.Fatalf("predecessors = %+v, want one decided predecessor offering nothing", got.Predecessors)
	}
}

// A binding naming an input the decision does not read is refused, not ignored:
// the caller asked a question the table cannot answer.
func TestOrderedDecisionRefusesABindingToAnUnreadInput(t *testing.T) {
	loaded, err := Load(orderWorkspace(t, orderTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{
		"purchase_amount": numberValue(t, "5000"),
	}
	_, err = ApplyOrderedDecision(loaded, "sales.final_rate", record, []DecisionAnswerBinding{
		{From: "sales.rate", To: "no_such_input"},
	})
	if err == nil {
		t.Fatalf("the binding to an unread input was accepted")
	}
	if !strings.Contains(err.Error(), "no_such_input") {
		t.Fatalf("message = %q, want it to name the input", err.Error())
	}
}

// A binding naming a decision the table is not applied after is refused: the
// order states which decisions are read, and a caller cannot invent one.
func TestOrderedDecisionRefusesABindingToAnUnstatedPredecessor(t *testing.T) {
	loaded, err := Load(orderWorkspace(t, orderTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{
		"purchase_amount": numberValue(t, "5000"),
	}
	_, err = ApplyOrderedDecision(loaded, "sales.final_rate", record, []DecisionAnswerBinding{
		{From: "sales.audit", To: "band"},
	})
	if err == nil {
		t.Fatalf("the binding to an unstated predecessor was accepted")
	}
	if !strings.Contains(err.Error(), "sales.audit") {
		t.Fatalf("message = %q, want it to name the decision", err.Error())
	}
}

func TestOrderedDecisionDoesNotReuseCallerValueForAnUnansweredBinding(t *testing.T) {
	tables := strings.Replace(orderTables, "| 0 ..< 10000 | 1 |", "| 0 ..< 1000 | 1 |", 1)
	loaded, err := Load(orderWorkspace(t, tables))
	if err != nil {
		t.Fatal(err)
	}
	record := DecisionRecord{"purchase_amount": numberValue(t, "5000"), "band": numberValue(t, "1")}
	got, err := ApplyOrderedDecision(loaded, "sales.final_rate", record, []DecisionAnswerBinding{
		{From: "sales.rate", To: "band"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Inference.Outcome != DecisionUndecided || len(got.Inference.Unread) != 1 || got.Inference.Unread[0] != "band" {
		t.Fatalf("inference = %+v, want undecided with band unread", got.Inference)
	}
}

// A chain that comes back to its start supplies no answer, so the decisions in
// it read the bound input as not fetched and the inference says undecided. The
// order does not invent a value for a decision that cannot be decided.
//
// Both decisions read a `band` input fed by the other, so the feed is circular.
// Deciding rate asks final_rate, which asks rate again: that second visit is the
// cycle and supplies nothing, so final_rate reads band as not fetched, and rate
// then reads final_rate's non-answer as not fetched too.
func TestOrderedDecisionInsideACycleFeedsNothing(t *testing.T) {
	operators := "```tei\nnamespace sales\n\n" +
		"operator rate:\n" +
		"  takes purchase_amount: number\n" +
		"  takes band: number\n\n" +
		"operator final_rate:\n" +
		"  takes purchase_amount: number\n" +
		"  takes band: number\n" +
		"```\n"
	tables := `<!-- tei: decision of sales.rate unique after sales.final_rate -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 .. | 1 | 1 |
| 0 .. | 2 | 2 |

<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 .. | 1 | 10 |
| 0 .. | 2 | 20 |
`
	loaded, err := Load(orderWorkspaceWithOperators(t, operators, tables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{
		"purchase_amount": numberValue(t, "5000"),
	}
	got, err := ApplyOrderedDecision(loaded, "sales.rate", record, []DecisionAnswerBinding{
		{From: "sales.final_rate", To: "band"},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(got.Predecessors) != 1 {
		t.Fatalf("predecessors = %d, want the one the table states", len(got.Predecessors))
	}
	predecessor := got.Predecessors[0]
	// final_rate cannot decide: the input it reads is fed by rate, which is
	// already being decided.
	if got, want := predecessor.Inference.Outcome, DecisionUndecided; got != want {
		t.Fatalf("predecessor outcome = %q, want %q inside a cycle", got, want)
	}
	if len(predecessor.Inference.Unread) != 1 || predecessor.Inference.Unread[0] != "band" {
		t.Fatalf("predecessor unread = %v, want [band]", predecessor.Inference.Unread)
	}
	if predecessor.Offered {
		t.Fatalf("a predecessor inside a cycle offered an answer")
	}
	// rate reads final_rate's non-answer, so it is undecided too: the cycle
	// answers neither decision.
	if got, want := got.Inference.Outcome, DecisionUndecided; got != want {
		t.Fatalf("outcome = %q, want %q", got, want)
	}
	if len(got.Inference.Unread) != 1 || got.Inference.Unread[0] != "band" {
		t.Fatalf("unread = %v, want [band]", got.Inference.Unread)
	}
}

// A decision with no predecessor still answers from its own record: the order
// adds predecessors, and a table that states none is decided as before.
func TestOrderedDecisionWithNoPredecessorIsUnchanged(t *testing.T) {
	loaded, err := Load(orderWorkspace(t, orderTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	record := DecisionRecord{
		"purchase_amount": numberValue(t, "5000"),
	}
	got, err := ApplyOrderedDecision(loaded, "sales.rate", record, nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(got.Predecessors) != 0 {
		t.Fatalf("predecessors = %d, want none", len(got.Predecessors))
	}
	if got.Inference.Row != 1 || got.Inference.Answer != "1" {
		t.Fatalf("answered row %d as %q, want row 1 as \"1\"", got.Inference.Row, got.Inference.Answer)
	}
}

// numberValue builds a present value of a number input, so the test states the
// record without depending on the CLI's reader.
func numberValue(t *testing.T, text string) DecisionInputValue {
	t.Helper()
	// The semantic package's reader is the one the CLI uses; a test that parsed a
	// number differently would be testing its own parser.
	number, err := semantic.ParseOperatorCaseValue(text)
	if err != nil {
		t.Fatalf("number %q: %v", text, err)
	}
	return DecisionInputValue{State: DecisionValuePresent, Number: number}
}
