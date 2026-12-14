package perfprobe_test

import (
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	gamedomain "tei/research/tei-game-domain-probe-2026-12/gamedomain"
	"tei/research/tei-game-domain-probe-2026-12/perf/perfprobe"
)

// The fixture is a real headless measurement taken on this host (2026-12-08,
// Godot 4.7.2, host class "reference", i7-8750H / integrated GPU). The digest
// fixes the bytes. **Measurements vary by nature between runs**; this records
// one observation, not a reproducible baseline.
const perfDigest = "41522813d0a891c2953cf9660f125046c4ee58fd0c3fb447ecc63f81dea1f5b2"

func readReport(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "perf_baseline_reference.json"))
	if err != nil {
		t.Fatalf("perf fixture: %v", err)
	}
	return raw
}

func TestThePerfReportMatchesItsDigest(t *testing.T) {
	sum := sha256.Sum256(readReport(t))
	if got := hex.EncodeToString(sum[:]); got != perfDigest {
		t.Fatalf("digest=%s, the record states %s; the file changed", got, perfDigest)
	}
}

func digestOf(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// The report states three providers, two budgets, a host class, and
// hard_failures for all three providers exceeding the physics tick p95 budget.
// The expectations are written from the report document.
func TestThePerfReportStatesWhatTheTestExpects(t *testing.T) {
	report, err := perfprobe.DecodeReport(readReport(t))
	if err != nil {
		t.Fatal(err)
	}
	if report.HostClassDeclared != "reference" {
		t.Fatalf("host_class=%q, want reference", report.HostClassDeclared)
	}
	if len(report.HardFailures) != 3 {
		t.Fatalf("hard_failures=%d, want 3 (one per provider)", len(report.HardFailures))
	}
	if len(report.ReviewFlags) != 4 {
		t.Fatalf("review_flags=%d, want 4 (3 terminal + 1 p95)", len(report.ReviewFlags))
	}
	if report.StaticMemoryMB <= 0 {
		t.Fatalf("static_memory_mb=%v, want a positive number", report.StaticMemoryMB)
	}
	if len(report.PhysicsTickMS) != 3 {
		t.Fatalf("physics providers=%d, want 3", len(report.PhysicsTickMS))
	}
	if report.EncounterFinishMS.Count != 30 {
		t.Fatalf("encounter count=%d, the report states 30 ticks", report.EncounterFinishMS.Count)
	}
}

// The declared budget agrees with what the runner states in its own report.
// A mismatch would mean the probe's budget copy is stale or wrong.
func TestTheDeclaredBudgetAgreesWithTheRunner(t *testing.T) {
	report, err := perfprobe.DecodeReport(readReport(t))
	if err != nil {
		t.Fatal(err)
	}
	if findings := perfprobe.BudgetsAgreeWithRunner(report); len(findings) != 0 {
		t.Fatalf("findings=%+v, want none", findings)
	}
}

// The real measurements exceed the physics tick p95 budget (4.0 ms) for all
// three providers. The declared rule answers not-satisfied for each, which is
// the correct answer to the question it asks — and it is not a judgement that
// the measurement is wrong: the baseline document sets a budget that this
// host's integrated GPU cannot meet.
func TestTheDeclaredRuleDecidesTheRealMeasurements(t *testing.T) {
	loaded, err := gamedomain.LoadWorkspace(filepath.Join("..", "workspace"))
	if err != nil {
		t.Fatalf("the perf Workspace did not load: %v", err)
	}
	report, err := perfprobe.DecodeReport(readReport(t))
	if err != nil {
		t.Fatal(err)
	}
	readings := perfprobe.P95Readings(report, "physics_tick_p95")
	if len(readings) != 3 {
		t.Fatalf("readings=%d, the report states 3 providers", len(readings))
	}
	for _, provider := range perfprobe.ProviderIDs {
		value := readings[provider]
		if value == nil {
			t.Fatalf("%s: no p95 reading", provider)
		}
		record := gamedomain.Record{
			Data:   "perf.measurement",
			Values: map[string]*big.Rat{"perf.measurement.p95_ms": new(big.Rat).Set(value)},
		}
		decision, err := loaded.Decide("perf.measurement.p95_within_tick_budget", record, "tei.number.at-most")
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		if decision.Result != "not-satisfied" {
			t.Fatalf("%s p95 %s answered %s; the report states all providers exceed the 4 ms budget",
				provider, value.RatString(), decision.Result)
		}
	}
}

// A measurement within the budget is satisfied by the declared rule. The value
// is written by the test (not from the fixture), showing the rule can accept,
// which the real data (all exceeding) cannot show.
func TestTheDeclaredRuleAcceptsAWithinBudgetValueWrittenByTheTest(t *testing.T) {
	loaded, err := gamedomain.LoadWorkspace(filepath.Join("..", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	record := gamedomain.Record{
		Data:   "perf.measurement",
		Values: map[string]*big.Rat{"perf.measurement.p95_ms": big.NewRat(4, 1)},
	}
	decision, err := loaded.Decide("perf.measurement.p95_within_tick_budget", record, "tei.number.at-most")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Result != "satisfied" {
		t.Fatalf("p95=4 answered %s, want satisfied (at-most includes the boundary)", decision.Result)
	}
}

// The probe's own budget-exceedance reading agrees with the declared rule: both
// report all three providers as exceeding the physics tick p95 budget. If the
// probe's Go check and the TEI rule disagree, one of them is wrong.
func TestTheProbeReadingAndTheDeclaredRuleAgree(t *testing.T) {
	loaded, err := gamedomain.LoadWorkspace(filepath.Join("..", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	report, err := perfprobe.DecodeReport(readReport(t))
	if err != nil {
		t.Fatal(err)
	}
	readings := perfprobe.P95Readings(report, "physics_tick_p95")
	budget := big.NewRat(4, 1)
	findings := perfprobe.P95ExceedsBudget(readings, budget)
	if len(findings) != 3 {
		t.Fatalf("probe findings=%d, want 3 (one per provider)", len(findings))
	}
	for _, finding := range findings {
		record := gamedomain.Record{
			Data:   "perf.measurement",
			Values: map[string]*big.Rat{"perf.measurement.p95_ms": readings[finding.Subject]},
		}
		decision, err := loaded.Decide("perf.measurement.p95_within_tick_budget", record, "tei.number.at-most")
		if err != nil {
			t.Fatalf("%s: %v", finding.Subject, err)
		}
		if decision.Result != "not-satisfied" {
			t.Fatalf("%s: probe says exceeded, rule says %s — they disagree", finding.Subject, decision.Result)
		}
	}
}
