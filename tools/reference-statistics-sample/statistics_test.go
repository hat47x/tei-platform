package statisticsref

import (
	"math"
	"testing"
)

// TA-04a statistics: a sample of 7 observations, 2 of which are missing.
// The hand-computed statistics over the 5 non-missing values:
// values: 2, 4, 4, 4, 6 → mean = 20/5 = 4.0
// variance = ((2-4)² + (4-4)² + (4-4)² + (4-4)² + (6-4)²) / 5 = 8/5 = 1.6
// stdDev = √1.6 ≈ 1.2649
// min = 2, max = 6
func sampleWithMissing() Sample {
	return Sample{
		ID: "sample-a",
		Observations: []Observation{
			{ID: "o1", Value: 2},
			{ID: "o2", Value: 4},
			{ID: "o3", Value: 4},
			{ID: "o4", Value: 4},
			{ID: "o5", Value: 6},
			{ID: "o6", Missing: true},
			{ID: "o7", Missing: true},
		},
	}
}

func TestMeanAndStdDevMatchTheHandComputation(t *testing.T) {
	result, err := Compute(sampleWithMissing())
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	if result.N != 5 {
		t.Fatalf("n = %d, want 5 (2 missing excluded)", result.N)
	}
	if result.MissingCount != 2 {
		t.Fatalf("missingCount = %d, want 2", result.MissingCount)
	}
	if result.NullCount != 0 {
		t.Fatalf("nullCount = %d, want 0", result.NullCount)
	}
	if result.TotalCount != 7 {
		t.Fatalf("totalCount = %d, want 7", result.TotalCount)
	}
	if math.Abs(result.Mean-4.0) > 1e-9 {
		t.Fatalf("mean = %g, want 4.0", result.Mean)
	}
	if math.Abs(result.StdDev-1.2649110640673518) > 1e-6 {
		t.Fatalf("stdDev = %g, want √1.6 ≈ 1.2649", result.StdDev)
	}
	if result.Min != 2 || result.Max != 6 {
		t.Fatalf("min = %g max = %g, want 2 and 6", result.Min, result.Max)
	}
}

// A null observation is not zero and not missing: the caller must resolve it
// before computing. This reference refuses to compute over nulls.
func TestNullValuesAreRefusedNotFoldedIntoZero(t *testing.T) {
	sample := Sample{
		ID: "sample-with-null",
		Observations: []Observation{
			{ID: "o1", Value: 2},
			{ID: "o2", NullValue: true},
			{ID: "o3", Value: 6},
		},
	}
	_, err := Compute(sample)
	if err == nil {
		t.Fatal("a sample with null values must be refused, not computed over")
	}
	if !contains(err.Error(), "null") {
		t.Fatalf("error = %v, want it to mention null", err)
	}
}

// Missing values are excluded from the computation: they do not count as zero
// and they do not affect the mean or the standard deviation.
func TestMissingValuesDoNotAffectTheComputation(t *testing.T) {
	// Same 5 values but with 10 missing observations added: the statistics
	// over the 5 non-missing values are unchanged.
	sample := Sample{
		ID: "sample-more-missing",
		Observations: []Observation{
			{ID: "o1", Value: 2},
			{ID: "o2", Value: 4},
			{ID: "o3", Value: 4},
			{ID: "o4", Value: 4},
			{ID: "o5", Value: 6},
			{ID: "m1", Missing: true},
			{ID: "m2", Missing: true},
			{ID: "m3", Missing: true},
			{ID: "m4", Missing: true},
			{ID: "m5", Missing: true},
			{ID: "m6", Missing: true},
			{ID: "m7", Missing: true},
			{ID: "m8", Missing: true},
			{ID: "m9", Missing: true},
			{ID: "m10", Missing: true},
		},
	}
	result, err := Compute(sample)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	if result.N != 5 {
		t.Fatalf("n = %d, want 5 regardless of missing count", result.N)
	}
	if math.Abs(result.Mean-4.0) > 1e-9 {
		t.Fatalf("mean = %g, want 4.0 (missing values must not affect the mean)", result.Mean)
	}
}

// An empty sample (or all-missing sample) has no computable observations.
func TestEmptySampleIsRefusedNotZero(t *testing.T) {
	sample := Sample{
		ID: "empty",
		Observations: []Observation{
			{ID: "m1", Missing: true},
			{ID: "m2", Missing: true},
		},
	}
	_, err := Compute(sample)
	if err == nil {
		t.Fatal("an all-missing sample must be refused, not computed as zero")
	}
	if !contains(err.Error(), "no computable") {
		t.Fatalf("error = %v, want it to mention no computable observations", err)
	}
}

// The statistics are deterministic: the same sample produces the same result.
func TestComputeIsDeterministic(t *testing.T) {
	result1, err1 := Compute(sampleWithMissing())
	result2, err2 := Compute(sampleWithMissing())
	if err1 != nil || err2 != nil {
		t.Fatal("compute failed")
	}
	if result1.Mean != result2.Mean || result1.StdDev != result2.StdDev || result1.Min != result2.Min || result1.Max != result2.Max {
		t.Fatal("the same sample produced different statistics")
	}
}

func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
