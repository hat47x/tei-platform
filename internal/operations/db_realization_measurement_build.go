package operations

import (
	"fmt"
	"sort"
	"time"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/realization"
)

// NearestRankPercentile returns the nearest-rank percentile of the given
// samples: p must be 1..100, and the result is the sample at index
// ceil(p/100 * n) - 1. An empty sample set is an error, not a zero.
//
// It is exported so a measurement producer and a test agree on one percentile
// rule instead of each rounding differently.
func NearestRankPercentile(samples []time.Duration, p int) (time.Duration, error) {
	if len(samples) == 0 {
		return 0, fmt.Errorf("cannot take the %dth percentile of no samples", p)
	}
	if p < 1 || p > 100 {
		return 0, fmt.Errorf("percentile must be 1..100, not %d", p)
	}
	sorted := make([]time.Duration, len(samples))
	copy(sorted, samples)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	rank := (p*len(sorted) + 99) / 100
	if rank < 1 {
		rank = 1
	}
	return sorted[rank-1], nil
}

// BuildDBRealizationMeasurement turns observed samples into a measurement
// record for one realization identity.
//
// The caller supplies every identity and comparison digest explicitly, so the
// record cannot drift onto another form or dataset by default. The record is
// validated before it is returned: a producer that cannot name its dataset,
// workload and independent Expected has not produced a comparable measurement.
func BuildDBRealizationMeasurement(
	target realization.ContractQueryTarget,
	provider environment.DatabaseProvider,
	form realization.DBExecutionForm,
	callable realization.ContractQueryCallable,
	datasetDigest, workloadDigest, expectedDigest string,
	samples []time.Duration,
	measuredAt time.Time,
	host, providerVersion, notes string,
) (DBRealizationMeasurement, error) {
	p50, err := NearestRankPercentile(samples, 50)
	if err != nil {
		return DBRealizationMeasurement{}, err
	}
	p95, err := NearestRankPercentile(samples, 95)
	if err != nil {
		return DBRealizationMeasurement{}, err
	}
	measurement := DBRealizationMeasurement{
		SchemaVersion:   DBRealizationMeasurementSchemaVersion,
		Effect:          DBRealizationMeasurementEffect,
		Database:        target.Database,
		Contract:        target.Contract,
		Query:           target.Query,
		Provider:        provider,
		Form:            form,
		DatasetDigest:   datasetDigest,
		WorkloadDigest:  workloadDigest,
		ExpectedDigest:  expectedDigest,
		SampleCount:     len(samples),
		P50Microseconds: p50.Microseconds(),
		P95Microseconds: p95.Microseconds(),
		MeasuredAt:      measuredAt.UTC().Format(time.RFC3339),
		Host:            host,
		ProviderVersion: providerVersion,
		Notes:           notes,
	}
	if form.Callable() {
		measurement.Callable = callable.Identity()
	}
	if err := ValidateDBRealizationMeasurement(measurement); err != nil {
		return DBRealizationMeasurement{}, fmt.Errorf("built measurement is not acceptable: %w", err)
	}
	return measurement, nil
}

// DBRealizationMeasurementIdentity is the identity a plan matches against, in
// the form a producer can round-trip through JSON.
type DBRealizationMeasurementJSON struct {
	Database core.CanonicalID             `json:"database"`
	Contract core.CanonicalID             `json:"contract"`
	Query    core.LocalName               `json:"query"`
	Provider environment.DatabaseProvider `json:"provider"`
	Form     realization.DBExecutionForm  `json:"form"`
	Callable string                       `json:"callable,omitempty"`
}
