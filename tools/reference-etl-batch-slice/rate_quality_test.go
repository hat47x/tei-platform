package etlbatchslice_test

import (
	"strings"
	"testing"

	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// The conversion table's declared quality rule. The Workspace declares
// `etl.rate_row.rate_positive positive` over etl.rate_row.rate, and the rate
// path evaluates it over the same one Read that builds the table. Every
// expectation below is hand-computed from the fixed rates file:
//
//	currency fiscal_year month_sequence rate         base
//	JPY      2026        4              1.000000     JPY
//	USD      2026        4              150.000000   JPY
//	EUR      2026        4              160.000000   JPY
//	USD      2026        5              148.000000   JPY
//
// Four rows, four positive rates — the gate answers 4/0/0 for the table's rows.
// (The USD 2026/5 row is a different business period than the run's 2026/4; the
// table read does not filter by period, so the gate sees all four rows.)

// The fixed rates file passes the declared rule, and the run record carries the
// table's answer beside the input's answer — two answers about two Data.
func TestTheRateTablePassesItsDeclaredQualityRule(t *testing.T) {
	response := run(t, etlbatchslice.ReadOptions{}, fixedInput(t), t.TempDir())
	if !response.Complete() {
		t.Fatalf("verdict=%s reason=%q, want complete", response.Record.Verdict, response.Record.Reason)
	}
	if response.Record.RateQuality == nil {
		t.Fatal("the run record carries no rate-table quality answer")
	}
	rateQuality := *response.Record.RateQuality
	if len(rateQuality.Rules) != 1 {
		t.Fatalf("rate rules=%d, want 1", len(rateQuality.Rules))
	}
	rule := rateQuality.Rules[0]
	if rule.ID != "etl.rate_row.rate_positive" || rule.Attribute != "etl.rate_row.rate" {
		t.Fatalf("rule=%+v, want etl.rate_row.rate_positive over etl.rate_row.rate", rule)
	}
	if rule.Satisfied != 4 || rule.NotSatisfied != 0 || rule.Undecided != 0 {
		t.Fatalf("satisfied=%d notSatisfied=%d undecided=%d, want 4/0/0",
			rule.Satisfied, rule.NotSatisfied, rule.Undecided)
	}
	if len(rateQuality.Rows) != 4 {
		t.Fatalf("rate quality rows=%d, want 4", len(rateQuality.Rows))
	}
	// The input's own answer is a different one: one rule over order rows.
	if response.Record.Quality.Rules[0].ID != "etl.order_row.quantity_positive" {
		t.Fatalf("input rule=%q, the two Data's answers must not merge",
			response.Record.Quality.Rules[0].ID)
	}
}

// A zero rate in the table refuses the declared rule: the run is refused with
// the rule's own name beside it, so the refusal names the declaration and not
// only the code's private check.
func TestAZeroRateRefusesTheDeclaredRule(t *testing.T) {
	rates := "currency\tfiscal_year\tmonth_sequence\trate\tbase_currency\n" +
		"JPY\t2026\t4\t1.000000\tJPY\n" +
		"USD\t2026\t4\t0.000000\tJPY\n"
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	_, err = etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:   workspaceRoot,
		Input:       fixedInput(t),
		Rates:       []byte(rates),
		RateOptions: etlbatchslice.DefaultRateOptions(),
	}, sampleIdentity())
	if err == nil {
		t.Fatal("a zero rate passed the rate table's declared rule")
	}
	if !strings.Contains(err.Error(), "not a positive rate") {
		t.Fatalf("err=%v, want the positive-rate refusal", err)
	}
}

// A rate table whose Data declares no positive rule is refused: a missing
// declaration can never let a zero rate through ("宣言漏れでゼロが通る構成には
// しない").
func TestARateTableWithoutADeclaredRuleIsRefused(t *testing.T) {
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	rateData, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.RateDataID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = etlbatchslice.ReadRateTableWithQuality(
		etlbatchslice.NamespacesSource(nil), // no namespaces: no rules declared
		rateData,
		etlbatchslice.TypesOf(loaded.World.Semantics),
		fixedRates(t),
		etlbatchslice.DefaultRateOptions(),
	)
	if err == nil {
		t.Fatal("a rate Data with no declared rule was accepted")
	}
	if !strings.Contains(err.Error(), "declares no positive quality rule") {
		t.Fatalf("err=%v, want the missing-declaration refusal", err)
	}
}
