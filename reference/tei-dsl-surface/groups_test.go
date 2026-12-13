package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `for each <attribute>` partitions the rows; the row-scoped operator is
// asked once per group and the answers are combined. The expected answers are
// in fixtures/expected.groups.json.
func TestGroupedAggregatesMatchIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "groups.demo.dsl"))
	b, err := os.ReadFile(filepath.Join("fixtures", "expected.groups.json"))
	if err != nil {
		t.Fatalf("expected: %v", err)
	}
	var expected map[string]map[string]expectedDecision
	if err := json.Unmarshal(b, &expected); err != nil {
		t.Fatalf("expected json: %v", err)
	}
	for rowsFile, rules := range expected {
		rows, err := LoadRowsFile(filepath.Join("fixtures", rowsFile))
		if err != nil {
			t.Fatalf("load %s: %v", rowsFile, err)
		}
		for ruleID, want := range rules {
			got, err := w.Decide(ruleID, rows)
			if err != nil {
				t.Fatalf("decide %s over %s: %v", ruleID, rowsFile, err)
			}
			if got.State != want.State || got.Reason != want.Reason || got.Coverage != want.Coverage {
				t.Fatalf("%s over %s = %+v, want %+v", ruleID, rowsFile, got, want)
			}
		}
	}
}

func TestGroupByIsRecordedOnTheRule(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "groups.demo.dsl"))
	rd, ok := w.RuleByID("sales.order_line.total_at_most")
	if !ok {
		t.Fatalf("rule missing")
	}
	if rd.GroupBy != "sales.order_line.order_id" {
		t.Fatalf("group by = %q, inputs = %+v", rd.GroupBy, rd.Inputs)
	}
}

// The structured key is the same declaration as the product `for each` suffix.
func TestStructuredGroupByLowersTheSame(t *testing.T) {
	structured := `namespace sales
data OrderLine
  attribute amount std.integer
  attribute limit std.integer
  attribute orderId std.identifier
operator tei.number.sum_at_most
  takes amount: number of each row absent as zero
  takes limit: number
  refutes on some rows
rule sales.order_line.total_at_most
  attribute sales.order_line.amount
  is tei.number.sum_at_most
  input limit sales.order_line.limit
  group-by sales.order_line.order_id
`
	suffixed := `namespace sales
data OrderLine
  attribute amount std.integer
  attribute limit std.integer
  attribute orderId std.identifier
operator tei.number.sum_at_most
  takes amount: number of each row absent as zero
  takes limit: number
  refutes on some rows
rule sales.order_line.total_at_most
  sales.order_line.amount is tei.number.sum_at_most limit: sales.order_line.limit for each sales.order_line.order_id
`
	wa, err := lowerSource(t, structured)
	if err != nil {
		t.Fatalf("structured: %v", err)
	}
	wb, err := lowerSource(t, suffixed)
	if err != nil {
		t.Fatalf("suffixed: %v", err)
	}
	if canonical(t, wa) != canonical(t, wb) {
		t.Fatalf("canonical candidates differ:\n%s\n%s", canonical(t, wa), canonical(t, wb))
	}
	ra, _ := wa.RuleByID("sales.order_line.total_at_most")
	rb, _ := wb.RuleByID("sales.order_line.total_at_most")
	if ra.GroupBy != rb.GroupBy {
		t.Fatalf("group by differs: %q vs %q", ra.GroupBy, rb.GroupBy)
	}
}

// A row whose group key is absent belongs to no group, so the decision cannot
// be complete.
func TestGroupedMissingKeyIsUndecided(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "groups.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.order_id": {Kind: ValueText, Text: "o1"}, "sales.order_line.amount": {Kind: ValueNumber, Number: 3}, "sales.order_line.limit": {Kind: ValueNumber, Number: 8}},
		{"sales.order_line.order_id": {Kind: ValueAbsent}, "sales.order_line.amount": {Kind: ValueNumber, Number: 4}, "sales.order_line.limit": {Kind: ValueNumber, Number: 8}},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("sales.order_line.total_at_most", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || !strings.Contains(got.Reason, "group-key-absent-at-row-2") {
		t.Fatalf("got = %+v", got)
	}
}
