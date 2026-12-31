package operations

import (
	"testing"

	"tei/internal/environment"
	"tei/internal/realization"
)

// TestPlanReportsComparableFormsWhenBothFormsAreMeasured checks that the plan
// surfaces the same comparison group the measurement producer would build: the
// native SQL and database-function candidates that matched measurements with
// one dataset/workload/Expected form a comparable group, listed without ranking.
func TestPlanReportsComparableFormsWhenBothFormsAreMeasured(t *testing.T) {
	native := measurementFixture(func(m *DBRealizationMeasurement) {
		m.Form = realization.DBExecutionFormNativeSQL
		m.ContractSignature, m.InputFingerprint = "sha256:contract", "sha256:inputs"
	})
	function := measurementFixture(func(m *DBRealizationMeasurement) {
		m.Form = realization.DBExecutionFormDatabaseFunction
		m.Callable = "customer_api.find_customer"
		m.ContractSignature, m.InputFingerprint = "sha256:contract", "sha256:inputs"
	})

	// The round-9 fixture declares a native SQL and a database-function realization
	// for the same target and provider.
	surface := DeriveDBRealizationPlansWithMeasurements(
		dbRealizationPlanFixture(), "", "", "",
		[]DBRealizationMeasurement{native, function},
	)
	if len(surface.UnmatchedMeasurements) != 0 {
		t.Fatalf("matched measurements were reported unmatched: %#v", surface.UnmatchedMeasurements)
	}
	if len(surface.Comparisons) != 1 {
		t.Fatalf("comparisons = %d, want 1: %#v", len(surface.Comparisons), surface.Comparisons)
	}
	comparison := surface.Comparisons[0]
	if comparison.Status != DBRealizationComparisonComparable || len(comparison.Entries) != 2 {
		t.Fatalf("the plan comparison changed: %#v", comparison)
	}
	if comparison.DatasetDigest != "sha256:dataset-one" || comparison.ExpectedDigest != "sha256:expected-one" {
		t.Fatalf("comparison conditions changed: %#v", comparison)
	}
	// Both candidates still carry their own measured run.
	for _, candidate := range surface.Plans[0].Candidates {
		if candidate.Performance == nil || !candidate.Performance.Measured {
			t.Fatalf("candidate %s lost its measured state: %#v", candidate.Identity, candidate.Performance)
		}
	}
}

// TestPlanDoesNotCompareUnmatchedMeasurements keeps a mismatched record out of
// the comparison group and reports it as unmatched instead.
func TestPlanDoesNotCompareUnmatchedMeasurements(t *testing.T) {
	matched := measurementFixture(func(m *DBRealizationMeasurement) {
		m.Form = realization.DBExecutionFormNativeSQL
	})
	unmatched := measurementFixture(func(m *DBRealizationMeasurement) {
		m.Provider = environment.ProviderSQLite
		m.Form = realization.DBExecutionFormNativeSQL
	})

	surface := DeriveDBRealizationPlansWithMeasurements(
		dbRealizationPlanFixture(), "", "", "",
		[]DBRealizationMeasurement{matched, unmatched},
	)
	if len(surface.UnmatchedMeasurements) != 1 {
		t.Fatalf("unmatched = %d, want 1: %#v", len(surface.UnmatchedMeasurements), surface.UnmatchedMeasurements)
	}
	if len(surface.Comparisons) != 1 || surface.Comparisons[0].Status != DBRealizationComparisonSingleForm || len(surface.Comparisons[0].Entries) != 1 {
		t.Fatalf("the unmatched record leaked into a comparison: %#v", surface.Comparisons)
	}
}

// TestPlanWithoutMeasurementsHasNoComparisons keeps "no measurement" distinct
// from "measured and comparable".
func TestPlanWithoutMeasurementsHasNoComparisons(t *testing.T) {
	surface := DeriveDBRealizationPlans(dbRealizationPlanFixture(), "", "", "")
	if len(surface.Comparisons) != 0 {
		t.Fatalf("a plan without measurements carried comparisons: %#v", surface.Comparisons)
	}
}
