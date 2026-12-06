package adoption_test

import (
	"testing"

	"tei/internal/adoption"
	"tei/internal/releaseplan"
)

// These tests pin the before/after comparison. The expectations are written from
// the fixture description below, not from what BuildProgress returns.
//
// The fixture pair describes one existing database observed twice:
//
//	customers      modelled   -> modelled    (unchanged: nothing left to do)
//	orders         candidate   -> modelled    (advanced: it was adopted)
//	order_lines    modelled    -> drift       (regressed: the catalog moved)
//	audit_log      candidate   -> (absent)    (disappeared: no longer observed)
//	(absent)       -> shipments               (appeared: newly observed)
//	customer_archive verify    -> verify       (unchanged: still undecidable)

func progressReports() (adoption.StageReport, adoption.StageReport) {
	before := adoption.StageReport{
		SchemaVersion:       adoption.StageSchemaVersion,
		Effect:              "read-only",
		Database:            "sales_core",
		ObservedFingerprint: "read-1",
		Entries: []adoption.StageEntry{
			{Aspect: "tables", Object: "public.customers", Coverage: "modelled", Stage: releaseplan.PhaseContract},
			{Aspect: "tables", Object: "public.orders", Coverage: "candidate-only", Stage: releaseplan.PhaseExpand},
			{Aspect: "tables", Object: "public.order_lines", Coverage: "modelled", Stage: releaseplan.PhaseContract},
			{Aspect: "tables", Object: "public.audit_log", Coverage: "candidate-only", Stage: releaseplan.PhaseExpand},
			{Aspect: "tables", Object: "public.customer_archive", Coverage: "unexplained", Stage: releaseplan.PhaseVerify},
		},
	}
	after := adoption.StageReport{
		SchemaVersion:       adoption.StageSchemaVersion,
		Effect:              "read-only",
		Database:            "sales_core",
		ObservedFingerprint: "read-2",
		Entries: []adoption.StageEntry{
			{Aspect: "tables", Object: "public.customers", Coverage: "modelled", Stage: releaseplan.PhaseContract},
			{Aspect: "tables", Object: "public.orders", Coverage: "modelled", Stage: releaseplan.PhaseContract},
			{Aspect: "tables", Object: "public.order_lines", Coverage: "mapped-with-drift", Stage: releaseplan.PhaseTransition},
			{Aspect: "tables", Object: "public.shipments", Coverage: "candidate-only", Stage: releaseplan.PhaseExpand},
			{Aspect: "tables", Object: "public.customer_archive", Coverage: "unexplained", Stage: releaseplan.PhaseVerify},
		},
	}
	return before, after
}

func progressByObject(report adoption.ProgressReport) map[string]adoption.ProgressEntry {
	rows := map[string]adoption.ProgressEntry{}
	for _, entry := range report.Entries {
		rows[entry.Aspect+"|"+entry.Object] = entry
	}
	return rows
}

// TestProgressSchemaVersionIsTheWireValue pins the literal, not the constant.
func TestProgressSchemaVersionIsTheWireValue(t *testing.T) {
	if adoption.ProgressSchemaVersion != "tei.adoption.progress/v0" {
		t.Fatalf("ProgressSchemaVersion=%q, want the published wire value", adoption.ProgressSchemaVersion)
	}
}

// TestProgressSeparatesEveryMovement pins one row per movement, hand-decided
// from the fixture description.
func TestProgressSeparatesEveryMovement(t *testing.T) {
	before, after := progressReports()
	report := adoption.BuildProgress(before, after)
	rows := progressByObject(report)

	// Nothing left to do, before and after.
	customers := rows["tables|public.customers"]
	if customers.Movement != adoption.ProgressUnchanged {
		t.Fatalf("customers movement=%q, want unchanged (reasons=%v)", customers.Movement, customers.Reasons)
	}

	// Adopted between the two reads.
	orders := rows["tables|public.orders"]
	if orders.Movement != adoption.ProgressAdvanced {
		t.Fatalf("orders movement=%q, want advanced (reasons=%v)", orders.Movement, orders.Reasons)
	}
	if orders.BeforeStage != releaseplan.PhaseExpand || orders.AfterStage != releaseplan.PhaseContract {
		t.Fatalf("orders stages=%q->%q, want expand->contract", orders.BeforeStage, orders.AfterStage)
	}

	// The catalog moved under a declaration that was fine: this is a regression,
	// not progress, even though nothing was "un-adopted" by the Owner.
	orderLines := rows["tables|public.order_lines"]
	if orderLines.Movement != adoption.ProgressRegressed {
		t.Fatalf("order_lines movement=%q, want regressed (reasons=%v)", orderLines.Movement, orderLines.Reasons)
	}
	if orderLines.AfterStage != releaseplan.PhaseTransition {
		t.Fatalf("order_lines afterStage=%q, want transition", orderLines.AfterStage)
	}

	// No longer observed. Reported, never counted as progress.
	audit := rows["tables|public.audit_log"]
	if audit.Movement != adoption.ProgressDisappeared {
		t.Fatalf("audit_log movement=%q, want disappeared (reasons=%v)", audit.Movement, audit.Reasons)
	}

	// Newly observed.
	shipments := rows["tables|public.shipments"]
	if shipments.Movement != adoption.ProgressAppeared {
		t.Fatalf("shipments movement=%q, want appeared (reasons=%v)", shipments.Movement, shipments.Reasons)
	}

	// Undecidable in both reads. It must not be reported as unchanged progress:
	// "could not place it" is not "nothing changed".
	archive := rows["tables|public.customer_archive"]
	if archive.Movement != adoption.ProgressUnchanged {
		t.Fatalf("customer_archive movement=%q, want unchanged (reasons=%v)", archive.Movement, archive.Reasons)
	}
	for _, reason := range archive.Reasons {
		if reason == "the-object-could-not-be-placed-in-either-observation" {
			return
		}
	}
	t.Fatalf("customer_archive reasons=%v, want the undecidable reason stated", archive.Reasons)
}

// TestProgressTotalsSumToEntries keeps the counts honest.
func TestProgressTotalsSumToEntries(t *testing.T) {
	before, after := progressReports()
	report := adoption.BuildProgress(before, after)
	totals := report.Totals
	sum := totals.Advanced + totals.Regressed + totals.Unchanged +
		totals.Appeared + totals.Disappeared + totals.Incomparable
	if totals.Entries != len(report.Entries) {
		t.Fatalf("totals.entries=%d but %d rows", totals.Entries, len(report.Entries))
	}
	if sum != totals.Entries {
		t.Fatalf("movement counts sum to %d, want %d (%+v)", sum, totals.Entries, totals)
	}
	// Hand-counted from the fixture: 1 advanced, 1 regressed, 2 unchanged,
	// 1 appeared, 1 disappeared.
	if totals.Advanced != 1 || totals.Regressed != 1 || totals.Unchanged != 2 ||
		totals.Appeared != 1 || totals.Disappeared != 1 {
		t.Fatalf("totals=%+v, want advanced=1 regressed=1 unchanged=2 appeared=1 disappeared=1", totals)
	}
}

// TestProgressAcrossDifferentDatabasesIsIncomparable separates "nothing changed"
// from "these two reports are not about the same thing". Comparing them and
// reporting zeros would look like a system that did not move.
func TestProgressAcrossDifferentDatabasesIsIncomparable(t *testing.T) {
	before, after := progressReports()
	after.Database = "other_core"
	report := adoption.BuildProgress(before, after)
	if len(report.Entries) == 0 {
		t.Fatal("no entries reported for two different databases")
	}
	for _, entry := range report.Entries {
		if entry.Movement != adoption.ProgressIncomparable {
			t.Fatalf("%s movement=%q, want incomparable across databases", entry.Object, entry.Movement)
		}
	}
	if report.Totals.Incomparable != len(report.Entries) {
		t.Fatalf("incomparable=%d but %d entries", report.Totals.Incomparable, len(report.Entries))
	}
}

// TestProgressCarriesBothFingerprints pins that the comparison says which two
// reads it answers for. Without them a reader cannot tell whether the "after"
// plan was computed from a later catalog read or the same one.
func TestProgressCarriesBothFingerprints(t *testing.T) {
	before, after := progressReports()
	report := adoption.BuildProgress(before, after)
	if report.BeforeFingerprint != "read-1" || report.AfterFingerprint != "read-2" {
		t.Fatalf("fingerprints=%q->%q, want read-1->read-2",
			report.BeforeFingerprint, report.AfterFingerprint)
	}
}

// TestProgressOnIdenticalReportsChangesNothing is the zero case: comparing a
// report with itself must say unchanged, not advanced.
func TestProgressOnIdenticalReportsChangesNothing(t *testing.T) {
	before, _ := progressReports()
	report := adoption.BuildProgress(before, before)
	if report.Totals.Advanced != 0 {
		t.Fatalf("a report compared with itself reported %d advances", report.Totals.Advanced)
	}
	if report.Totals.Regressed != 0 {
		t.Fatalf("a report compared with itself reported %d regressions", report.Totals.Regressed)
	}
	if report.Totals.Unchanged != len(before.Entries) {
		t.Fatalf("unchanged=%d, want %d", report.Totals.Unchanged, len(before.Entries))
	}
}

// TestProgressNeverClaimsAStepRan is the overclaim guard.
func TestProgressNeverClaimsAStepRan(t *testing.T) {
	before, after := progressReports()
	report := adoption.BuildProgress(before, after)
	want := map[string]bool{
		"a-movement-is-a-change-in-what-tei-holds-not-proof-a-step-ran": true,
		"an-advanced-object-is-not-an-accepted-migration":               true,
		"a-disappeared-object-is-not-evidence-that-it-was-dropped":      true,
	}
	got := map[string]bool{}
	for _, limit := range report.AuthorityLimits {
		got[limit] = true
	}
	for key := range want {
		if !got[key] {
			t.Fatalf("authorityLimits is missing %q: %v", key, report.AuthorityLimits)
		}
	}
}
