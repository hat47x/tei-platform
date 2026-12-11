package operations

import (
	"sort"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/realization"
)

// Comparison statuses. A comparison never declares which form is faster; it
// states whether two or more form measurements share the comparison conditions
// and where they do not.
const (
	DBRealizationComparisonComparable        = "comparable"
	DBRealizationComparisonSingleForm        = "single-form"
	DBRealizationComparisonAmbiguousIdentity = "ambiguous-identity"
)

// DBRealizationComparisonEntry is one measured form inside a comparison.
type DBRealizationComparisonEntry struct {
	Form            realization.DBExecutionForm `json:"form"`
	Callable        string                      `json:"callable,omitempty"`
	SampleCount     int                         `json:"sampleCount"`
	P50Microseconds int64                       `json:"p50Microseconds"`
	P95Microseconds int64                       `json:"p95Microseconds"`
	MeasuredAt      string                      `json:"measuredAt"`
	Host            string                      `json:"host"`
}

// DBRealizationComparison groups measurements that share the comparison
// conditions: same target, provider, dataset, workload and independent Expected.
//
// Different datasets, workloads or Expecteds are different questions and never
// appear in one comparison. The entries are listed, not ranked; deciding which
// answer is acceptable stays with the Owner.
type DBRealizationComparison struct {
	// Identity names the comparison basis: target and the three digests.
	Identity       string                         `json:"identity"`
	Database       core.CanonicalID               `json:"database"`
	Contract       core.CanonicalID               `json:"contract"`
	Query          core.LocalName                 `json:"query"`
	Provider       environment.DatabaseProvider   `json:"provider"`
	DatasetDigest  string                         `json:"datasetDigest"`
	WorkloadDigest string                         `json:"workloadDigest"`
	ExpectedDigest string                         `json:"expectedDigest"`
	Status         string                         `json:"status"`
	Entries        []DBRealizationComparisonEntry `json:"entries"`
	Reasons        []string                       `json:"reasons,omitempty"`
}

type dbRealizationComparisonKey struct {
	Database       core.CanonicalID
	Contract       core.CanonicalID
	Query          core.LocalName
	Provider       environment.DatabaseProvider
	DatasetDigest  string
	WorkloadDigest string
	ExpectedDigest string
}

func (k dbRealizationComparisonKey) identity() string {
	return string(k.Database) + "/" + string(k.Contract) + "/" + string(k.Query) +
		"/" + string(k.Provider) + "/" + k.DatasetDigest + "/" + k.WorkloadDigest + "/" + k.ExpectedDigest
}

// CompareDBRealizationMeasurements groups measurements into comparison bases.
//
// A group with one form is reported as single-form rather than omitted, so a
// reader sees that no alternative was measured. Two records for the same form
// and callable under the same conditions are an ambiguous identity, not two
// samples of two forms.
func CompareDBRealizationMeasurements(measurements []DBRealizationMeasurement) []DBRealizationComparison {
	groups := map[dbRealizationComparisonKey][]DBRealizationComparisonEntry{}
	order := make([]dbRealizationComparisonKey, 0)
	duplicates := map[dbRealizationComparisonKey][]string{}
	for _, measurement := range measurements {
		key := dbRealizationComparisonKey{
			Database:       measurement.Database,
			Contract:       measurement.Contract,
			Query:          measurement.Query,
			Provider:       measurement.Provider,
			DatasetDigest:  measurement.DatasetDigest,
			WorkloadDigest: measurement.WorkloadDigest,
			ExpectedDigest: measurement.ExpectedDigest,
		}
		if _, exists := groups[key]; !exists {
			order = append(order, key)
		}
		entryKey := string(measurement.Form) + "/" + measurement.Callable
		for _, existing := range groups[key] {
			if string(existing.Form)+"/"+existing.Callable == entryKey {
				duplicates[key] = append(duplicates[key], entryKey)
			}
		}
		groups[key] = append(groups[key], DBRealizationComparisonEntry{
			Form:            measurement.Form,
			Callable:        measurement.Callable,
			SampleCount:     measurement.SampleCount,
			P50Microseconds: measurement.P50Microseconds,
			P95Microseconds: measurement.P95Microseconds,
			MeasuredAt:      measurement.MeasuredAt,
			Host:            measurement.Host,
		})
	}
	sort.Slice(order, func(i, j int) bool { return order[i].identity() < order[j].identity() })

	out := make([]DBRealizationComparison, 0, len(order))
	for _, key := range order {
		entries := groups[key]
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].Form != entries[j].Form {
				return entries[i].Form < entries[j].Form
			}
			return entries[i].Callable < entries[j].Callable
		})
		comparison := DBRealizationComparison{
			Identity:       key.identity(),
			Database:       key.Database,
			Contract:       key.Contract,
			Query:          key.Query,
			Provider:       key.Provider,
			DatasetDigest:  key.DatasetDigest,
			WorkloadDigest: key.WorkloadDigest,
			ExpectedDigest: key.ExpectedDigest,
			Entries:        entries,
			Status:         DBRealizationComparisonComparable,
		}
		if len(duplicates[key]) > 0 {
			comparison.Status = DBRealizationComparisonAmbiguousIdentity
			comparison.Reasons = []string{"the same form and callable object were measured more than once under the same conditions; these records are not two alternatives"}
			out = append(out, comparison)
			continue
		}
		if len(entries) == 1 {
			comparison.Status = DBRealizationComparisonSingleForm
			comparison.Reasons = []string{"only one form was measured under these conditions; no alternative is compared"}
		}
		out = append(out, comparison)
	}
	return out
}
