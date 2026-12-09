package operations

import (
	"encoding/json"
	"testing"
	"time"

	"tei/internal/environment"
	"tei/internal/realization"
)

func measurementBuildTarget() realization.ContractQueryTarget {
	return realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}
}

func TestNearestRankPercentileUsesOneRule(t *testing.T) {
	samples := []time.Duration{
		100 * time.Microsecond, 200 * time.Microsecond, 300 * time.Microsecond,
		400 * time.Microsecond, 500 * time.Microsecond, 600 * time.Microsecond,
	}
	median, err := NearestRankPercentile(samples, 50)
	if err != nil {
		t.Fatalf("median failed: %v", err)
	}
	if median != 300*time.Microsecond {
		t.Fatalf("nearest-rank p50 of 6 samples changed: %v", median)
	}
	p95, err := NearestRankPercentile(samples, 95)
	if err != nil {
		t.Fatalf("p95 failed: %v", err)
	}
	if p95 != 600*time.Microsecond {
		t.Fatalf("nearest-rank p95 of 6 samples changed: %v", p95)
	}
	// The input is not reordered.
	if samples[0] != 100*time.Microsecond || samples[5] != 600*time.Microsecond {
		t.Fatalf("the samples were reordered: %#v", samples)
	}
}

func TestNearestRankPercentileEdgeCases(t *testing.T) {
	one := []time.Duration{42 * time.Microsecond}
	for _, p := range []int{1, 50, 95, 100} {
		got, err := NearestRankPercentile(one, p)
		if err != nil || got != 42*time.Microsecond {
			t.Fatalf("single sample p%d = %v, %v", p, got, err)
		}
	}
	if _, err := NearestRankPercentile(nil, 50); err == nil {
		t.Fatalf("an empty sample set was accepted")
	}
	if _, err := NearestRankPercentile(one, 0); err == nil {
		t.Fatalf("percentile 0 was accepted")
	}
	if _, err := NearestRankPercentile(one, 101); err == nil {
		t.Fatalf("percentile 101 was accepted")
	}
}

func TestBuildDBRealizationMeasurementNamesEveryIdentityAndDigest(t *testing.T) {
	samples := make([]time.Duration, 30)
	for i := range samples {
		samples[i] = time.Duration(100+i) * time.Microsecond
	}
	measuredAt := time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	measurement, err := BuildDBRealizationMeasurement(
		measurementBuildTarget(),
		environment.ProviderPostgres,
		realization.DBExecutionFormNativeSQL,
		realization.ContractQueryCallable{},
		"sha256:dataset-one", "sha256:workload-one", "sha256:expected-one",
		samples, measuredAt, "ci-postgres-16", "postgres 16.4", "dual-form observation",
	)
	if err != nil {
		t.Fatalf("a complete measurement was refused: %v", err)
	}
	if measurement.SchemaVersion != DBRealizationMeasurementSchemaVersion ||
		measurement.Effect != DBRealizationMeasurementEffect {
		t.Fatalf("measurement envelope changed: %#v", measurement)
	}
	if measurement.SampleCount != 30 || measurement.Callable != "" {
		t.Fatalf("sample count or native-callable identity changed: %#v", measurement)
	}
	if measurement.P50Microseconds <= 0 || measurement.P95Microseconds <= 0 ||
		measurement.P50Microseconds > measurement.P95Microseconds {
		t.Fatalf("percentiles are not ordered in the record: %#v", measurement)
	}
	if measurement.MeasuredAt != "2026-12-09T03:00:00Z" || measurement.Host != "ci-postgres-16" {
		t.Fatalf("measurement provenance changed: %#v", measurement)
	}
}

func TestBuildDBRealizationMeasurementRequiresCallableObjectForCallableForms(t *testing.T) {
	samples := []time.Duration{time.Microsecond, 2 * time.Microsecond}
	_, err := BuildDBRealizationMeasurement(
		measurementBuildTarget(),
		environment.ProviderPostgres,
		realization.DBExecutionFormDatabaseFunction,
		realization.ContractQueryCallable{},
		"sha256:d", "sha256:w", "sha256:e",
		samples, time.Now(), "host", "", "",
	)
	if err == nil {
		t.Fatalf("a callable measurement without an object identity was accepted")
	}

	measurement, err := BuildDBRealizationMeasurement(
		measurementBuildTarget(),
		environment.ProviderPostgres,
		realization.DBExecutionFormDatabaseFunction,
		realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
		"sha256:d", "sha256:w", "sha256:e",
		samples, time.Now(), "host", "", "",
	)
	if err != nil {
		t.Fatalf("a callable measurement with its object identity was refused: %v", err)
	}
	if measurement.Callable != "customer_api.find_customer" {
		t.Fatalf("the callable object identity changed: %#v", measurement)
	}
}

func TestBuildDBRealizationMeasurementRefusesMissingDigests(t *testing.T) {
	samples := []time.Duration{time.Microsecond}
	for name, mutate := range map[string]func(*string, *string, *string){
		"dataset":  func(d, w, e *string) { *d = "" },
		"workload": func(d, w, e *string) { *w = "" },
		"expected": func(d, w, e *string) { *e = "" },
	} {
		dataset, workload, expected := "sha256:d", "sha256:w", "sha256:e"
		mutate(&dataset, &workload, &expected)
		if _, err := BuildDBRealizationMeasurement(
			measurementBuildTarget(),
			environment.ProviderPostgres,
			realization.DBExecutionFormNativeSQL,
			realization.ContractQueryCallable{},
			dataset, workload, expected,
			samples, time.Now(), "host", "", "",
		); err == nil {
			t.Fatalf("a measurement without %s digest was accepted", name)
		}
	}
}

// A built record must round-trip through the file reader the plan uses, so a
// producer and the intake cannot disagree about the accepted shape.
func TestBuiltMeasurementRoundTripsThroughTheReader(t *testing.T) {
	samples := []time.Duration{time.Microsecond, 2 * time.Microsecond, 3 * time.Microsecond}
	measurement, err := BuildDBRealizationMeasurement(
		measurementBuildTarget(),
		environment.ProviderPostgres,
		realization.DBExecutionFormNativeSQL,
		realization.ContractQueryCallable{},
		"sha256:d", "sha256:w", "sha256:e",
		samples, time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC), "host", "", "",
	)
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}
	encoded, err := json.Marshal(measurement)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	measurements, err := ReadDBRealizationMeasurementsFromBytes([][]byte{encoded})
	if err != nil {
		t.Fatalf("a built measurement did not round-trip: %v", err)
	}
	if len(measurements) != 1 || measurements[0].SampleCount != len(samples) {
		t.Fatalf("round-tripped measurement changed: %#v", measurements)
	}
}
