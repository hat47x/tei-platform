package etlbatchslice_test

import (
	"strings"
	"testing"

	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// The declared quality gate reuses the Workspace's own `validation ... positive`
// rules. Every expectation below is hand-computed from the fixed input and the
// rules the example Workspace declares; none is generated from the
// implementation's output.
//
// The example Workspace declares, over etl.order_row:
//
//	validation etl.order_row.quantity_positive positive {
//	    attribute etl.order_row.quantity
//	}
//
// so a row whose quantity is positive satisfies the gate, a row whose quantity
// is zero or negative does not, and a row whose quantity cell is empty is
// undecided — the difference between "the rule did not hold" and "the run
// could not tell" (N-01), in validationeval's own words.

// The fixed input's accepted rows all carry positive quantities, so the whole
// run passes the gate and the record carries the per-rule answer.
func TestTheDeclaredPositiveRulesPassTheFixedInput(t *testing.T) {
	dir := t.TempDir()
	response := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), dir)
	if !response.Complete() {
		t.Fatalf("verdict=%s reason=%q, want complete", response.Record.Verdict, response.Record.Reason)
	}
	if len(response.Quality.Rules) != 1 {
		t.Fatalf("rules=%d, want 1 declared positive rule", len(response.Quality.Rules))
	}
	rule := response.Quality.Rules[0]
	if rule.ID != "etl.order_row.quantity_positive" {
		t.Fatalf("rule=%q, want etl.order_row.quantity_positive", rule.ID)
	}
	// The fixed input has seven well-formed rows; the two the Filter excludes
	// (draft, cancelled) are business selections, not data-quality exemptions,
	// and the declared rule speaks about every row of the Data. All seven carry
	// a positive quantity.
	if rule.Satisfied != 7 || rule.NotSatisfied != 0 || rule.Undecided != 0 {
		t.Fatalf("satisfied=%d notSatisfied=%d undecided=%d, want 7/0/0",
			rule.Satisfied, rule.NotSatisfied, rule.Undecided)
	}
	if len(response.Quality.Rows) != 7 {
		t.Fatalf("quality rows=%d, want 7", len(response.Quality.Rows))
	}
	for _, answer := range response.Quality.Rows {
		if !answer.Satisfied {
			t.Fatalf("row %d did not satisfy the gate: %+v", answer.Row, answer)
		}
	}
	if recordRuleCount := len(response.Record.Quality.Rules); recordRuleCount != 1 {
		t.Fatalf("record quality rules=%d, want 1", recordRuleCount)
	}
}

// A zero quantity is a business answer the gate refuses: the run goes partial
// and the row is named. The zero is never silently read as satisfying or as
// absent.
func TestAZeroQuantityRefusesTheDeclaredRule(t *testing.T) {
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-6001\tACME\taccepted\t0\t100.000\tJPY\n"
	response := run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Complete() {
		t.Fatalf("a zero quantity passed the gate: verdict=%s", response.Record.Verdict)
	}
	if response.Record.Verdict != etlbatchslice.VPartial {
		t.Fatalf("verdict=%s, want partial", response.Record.Verdict)
	}
	if !strings.Contains(response.Record.Reason, "did not satisfy the declared quality rules") {
		t.Fatalf("reason=%q, want the quality refusal", response.Record.Reason)
	}
	var refused bool
	for _, answer := range response.Quality.Rows {
		if answer.Satisfied {
			continue
		}
		refused = true
		if !containsCode(answer.Codes, "quality:etl.order_row.quantity_positive:not-satisfied") {
			t.Fatalf("row %d codes=%v, want the rule's not-satisfied code", answer.Row, answer.Codes)
		}
	}
	if !refused {
		t.Fatalf("no row carries the refusal: %+v", response.Quality.Rows)
	}
}

// An empty quantity cell is refused by the read as an undecided row
// (cell-absent), so the run goes partial with the read's own reason and the
// row is never evaluated a second time by the gate. One problem is reported
// once, by the owner that saw it.
func TestAnAbsentQuantityCellIsUndecided(t *testing.T) {
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-6002\tACME\taccepted\t\t100.000\tJPY\n"
	response := run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Complete() {
		t.Fatalf("an undecided row passed the gate: verdict=%s", response.Record.Verdict)
	}
	if !strings.Contains(response.Record.Reason, "could not be decided") {
		t.Fatalf("reason=%q, want the undecided reason", response.Record.Reason)
	}
	// The gate evaluated no row: the read already named the row's problem.
	if len(response.Quality.Rows) != 0 {
		t.Fatalf("quality rows=%d, want 0 (the read owns the undecided row)", len(response.Quality.Rows))
	}
}

// A negative quantity refuses the rule like a zero does, but with its own row
// answer: the gate reports rows, not one merged verdict.
func TestANegativeQuantityRefusesTheDeclaredRule(t *testing.T) {
	input := "order_id\tcustomer\tstatus\tquantity\tunit_price\tcurrency\n" +
		"O-6003\tACME\taccepted\t-2\t100.000\tJPY\n"
	response := run(t, etlbatchslice.ReadOptions{}, []byte(input), t.TempDir())
	if response.Complete() {
		t.Fatalf("a negative quantity passed the gate: verdict=%s", response.Record.Verdict)
	}
	found := false
	for _, answer := range response.Quality.Rows {
		if containsCode(answer.Codes, "quality:etl.order_row.quantity_positive:not-satisfied") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no row carries the refusal: %+v", response.Quality.Rows)
	}
}

// A partial read is not evaluated against the gate a second time: the read's
// own partial verdict wins, and the gate's answer stays beside it without
// changing the reason (N-04's discipline, not double-counted).
func TestAPartialReadKeepsTheReadReason(t *testing.T) {
	response := run(t, etlbatchslice.ReadOptions{TruncateAtRow: 2}, fixedInput(t), t.TempDir())
	if response.Complete() {
		t.Fatalf("a partial read completed: verdict=%s", response.Record.Verdict)
	}
	if !strings.Contains(response.Record.Reason, "could not be read to its end") {
		t.Fatalf("reason=%q, want the read reason", response.Record.Reason)
	}
	// The gate still evaluated the rows that were read.
	if len(response.Quality.Rows) != 2 {
		t.Fatalf("quality rows=%d, want 2", len(response.Quality.Rows))
	}
}

// A rule the caller names that the Workspace does not declare is refused before
// any row is evaluated: evaluating fewer rules than declared would quietly
// lower the gate.
func TestAnUnknownQualityRuleIsRefused(t *testing.T) {
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	_, err = etlbatchslice.Quality(
		etlbatchslice.NamespaceSourceOf(loaded.World),
		nil, // a Data that carries no attribute: the rule cannot apply
		[]string{"etl.order_row.quantity_positive"},
		etlbatchslice.Reading{},
	)
	if err == nil {
		t.Fatalf("a rule with no matching attribute was accepted")
	}
	_, err = etlbatchslice.Quality(
		etlbatchslice.NamespaceSourceOf(loaded.World),
		nil,
		[]string{"no.such.rule"},
		etlbatchslice.Reading{},
	)
	if err == nil {
		t.Fatalf("an unknown rule was accepted")
	}
}

func containsCode(codes []string, want string) bool {
	for _, code := range codes {
		if code == want {
			return true
		}
	}
	return false
}
