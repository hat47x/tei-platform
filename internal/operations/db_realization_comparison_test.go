package operations

import (
	"slices"
	"testing"

	"tei/internal/environment"
	"tei/internal/realization"
)

func comparisonMeasurement(form realization.DBExecutionForm, callable string, p50 int64, overrides func(*DBRealizationMeasurement)) DBRealizationMeasurement {
	measurement := DBRealizationMeasurement{
		SchemaVersion:   DBRealizationMeasurementSchemaVersion,
		Effect:          DBRealizationMeasurementEffect,
		Database:        "master_data",
		Contract:        "master_data.customer",
		Query:           "find_by_id",
		Provider:        environment.ProviderPostgres,
		Form:            form,
		Callable:        callable,
		DatasetDigest:   "sha256:dataset",
		WorkloadDigest:  "sha256:workload",
		ExpectedDigest:  "sha256:expected",
		SampleCount:     30,
		P50Microseconds: p50,
		P95Microseconds: p50 + 100,
		MeasuredAt:      "2026-12-09T03:00:00Z",
		Host:            "ci-postgres-16",

		ContractSignature: "sha256:contract",
		InputFingerprint:  "sha256:inputs",
	}
	if overrides != nil {
		overrides(&measurement)
	}
	return measurement
}

func TestThreeSidedComparisonGroupsOnlySharedConditions(t *testing.T) {
	native := comparisonMeasurement(realization.DBExecutionFormNativeSQL, "", 850, nil)
	function := comparisonMeasurement(realization.DBExecutionFormDatabaseFunction, "customer_api.find_customer", 900, nil)

	comparisons := CompareDBRealizationMeasurements([]DBRealizationMeasurement{native, function})
	if len(comparisons) != 1 {
		t.Fatalf("comparisons = %d, want 1: %#v", len(comparisons), comparisons)
	}
	comparison := comparisons[0]
	if comparison.Status != DBRealizationComparisonComparable {
		t.Fatalf("status = %s, want comparable", comparison.Status)
	}
	if len(comparison.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(comparison.Entries))
	}
	// Entries are listed, not ranked: both records keep their own numbers. They
	// are ordered by form, so the assertion looks the entries up by form.
	byForm := map[realization.DBExecutionForm]DBRealizationComparisonEntry{}
	for _, entry := range comparison.Entries {
		byForm[entry.Form] = entry
	}
	if byForm[realization.DBExecutionFormNativeSQL].P50Microseconds != 850 ||
		byForm[realization.DBExecutionFormDatabaseFunction].P50Microseconds != 900 {
		t.Fatalf("entry numbers were changed or merged: %#v", comparison.Entries)
	}
	if comparison.DatasetDigest != "sha256:dataset" || comparison.ExpectedDigest != "sha256:expected" {
		t.Fatalf("comparison conditions changed: %#v", comparison)
	}
}

func TestComparisonReportsRecordedEnvironmentDifferencesWithoutRanking(t *testing.T) {
	native := comparisonMeasurement(realization.DBExecutionFormNativeSQL, "", 850, func(m *DBRealizationMeasurement) {
		m.Host = "host-a"
		m.ProviderVersion = "16.14"
	})
	function := comparisonMeasurement(realization.DBExecutionFormDatabaseFunction, "customer_api.find_customer", 900, func(m *DBRealizationMeasurement) {
		m.Host = "host-b"
		m.ProviderVersion = "17.8"
	})
	cases := []struct {
		name    string
		host    string
		version string
		want    []string
	}{
		{"different", "host-b", "17.8", []string{"recorded-hosts-differ", "recorded-provider-versions-differ"}},
		{"same recorded facts", "host-a", "16.14", nil},
		{"unknown facts", "unknown-host", "", []string{"recorded-host-is-unknown", "recorded-provider-version-is-unknown"}},
		{"missing version only", "host-a", "", []string{"recorded-provider-version-is-unknown"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			other := function
			other.Host, other.ProviderVersion = tc.host, tc.version
			got := CompareDBRealizationMeasurements([]DBRealizationMeasurement{native, other})
			if len(got) != 1 || got[0].Status != DBRealizationComparisonComparable || len(got[0].Entries) != 2 {
				t.Fatalf("same comparison basis was lost: %#v", got)
			}
			want := append(append([]string(nil), tc.want...), "recorded-host-and-provider-version-do-not-establish-equivalent-execution-environments")
			if !slices.Equal(got[0].Reasons, want) {
				t.Fatalf("environment reasons = %v, want %v", got[0].Reasons, want)
			}
			for _, entry := range got[0].Entries {
				if entry.Form == realization.DBExecutionFormDatabaseFunction && (entry.Host != tc.host || entry.ProviderVersion != tc.version || entry.P50Microseconds != 900) {
					t.Fatalf("observed facts changed: %#v", entry)
				}
			}
			reversed := CompareDBRealizationMeasurements([]DBRealizationMeasurement{other, native})
			if !slices.Equal(reversed[0].Reasons, want) {
				t.Fatalf("environment reasons depend on input order: %#v", reversed)
			}
		})
	}
}

func TestDifferentComparisonConditionsStayApart(t *testing.T) {
	first := comparisonMeasurement(realization.DBExecutionFormNativeSQL, "", 850, nil)
	otherDataset := comparisonMeasurement(realization.DBExecutionFormDatabaseFunction, "customer_api.find_customer", 900, func(m *DBRealizationMeasurement) {
		m.DatasetDigest = "sha256:other-dataset"
	})
	otherExpected := comparisonMeasurement(realization.DBExecutionFormDatabaseFunction, "customer_api.find_customer", 950, func(m *DBRealizationMeasurement) {
		m.ExpectedDigest = "sha256:other-expected"
	})

	comparisons := CompareDBRealizationMeasurements([]DBRealizationMeasurement{first, otherDataset, otherExpected})
	if len(comparisons) != 3 {
		t.Fatalf("comparisons = %d, want 3 (different datasets/Expecteds are different questions): %#v", len(comparisons), comparisons)
	}
	for _, comparison := range comparisons {
		if len(comparison.Entries) != 1 || comparison.Status != DBRealizationComparisonSingleForm {
			t.Fatalf("a mixed comparison was formed: %#v", comparison)
		}
	}
}

func TestSingleFormIsNamedNotHidden(t *testing.T) {
	comparisons := CompareDBRealizationMeasurements([]DBRealizationMeasurement{
		comparisonMeasurement(realization.DBExecutionFormNativeSQL, "", 850, nil),
	})
	if len(comparisons) != 1 {
		t.Fatalf("a single-form measurement was dropped")
	}
	if comparisons[0].Status != DBRealizationComparisonSingleForm || len(comparisons[0].Reasons) == 0 {
		t.Fatalf("a single-form comparison was not named: %#v", comparisons[0])
	}
}

func TestSameFormAndCallableTwiceIsAmbiguousIdentity(t *testing.T) {
	first := comparisonMeasurement(realization.DBExecutionFormDatabaseFunction, "customer_api.find_customer", 900, nil)
	second := comparisonMeasurement(realization.DBExecutionFormDatabaseFunction, "customer_api.find_customer", 950, nil)
	comparisons := CompareDBRealizationMeasurements([]DBRealizationMeasurement{first, second})
	if len(comparisons) != 1 {
		t.Fatalf("comparisons = %d, want 1", len(comparisons))
	}
	if comparisons[0].Status != DBRealizationComparisonAmbiguousIdentity || len(comparisons[0].Reasons) == 0 {
		t.Fatalf("a duplicated identity was not named: %#v", comparisons[0])
	}
}

func TestComparisonOrderIsDeterministic(t *testing.T) {
	a := comparisonMeasurement(realization.DBExecutionFormNativeSQL, "", 850, nil)
	b := comparisonMeasurement(realization.DBExecutionFormNativeSQL, "", 850, func(m *DBRealizationMeasurement) {
		m.WorkloadDigest = "sha256:workload-b"
	})
	first := CompareDBRealizationMeasurements([]DBRealizationMeasurement{a, b})
	second := CompareDBRealizationMeasurements([]DBRealizationMeasurement{b, a})
	if len(first) != len(second) {
		t.Fatalf("comparison count changed with input order")
	}
	for i := range first {
		if first[i].Identity != second[i].Identity {
			t.Fatalf("comparison order depends on declaration order: %#v vs %#v", first, second)
		}
	}
}

// Records that did not identify their typed inputs, or measured different ones,
// are not shown to answer one question.
func TestComparisonNeedsTheSameIdentifiedInputs(t *testing.T) {
	native := comparisonMeasurement(realization.DBExecutionFormNativeSQL, "", 850, nil)
	other := func(print string) DBRealizationMeasurement {
		return comparisonMeasurement(realization.DBExecutionFormDatabaseFunction, "customer_api.find_customer", 900,
			func(m *DBRealizationMeasurement) { m.InputFingerprint = print })
	}
	if got := CompareDBRealizationMeasurements([]DBRealizationMeasurement{native, other("sha256:other")}); len(got) != 2 {
		t.Fatalf("different inputs were grouped: %#v", got)
	}
	legacy := native
	legacy.InputFingerprint = ""
	got := CompareDBRealizationMeasurements([]DBRealizationMeasurement{legacy, other("")})
	if len(got) != 1 || got[0].Status != DBRealizationComparisonUnverifiedInput {
		t.Fatalf("unidentified inputs were shown as comparable: %#v", got)
	}
}
