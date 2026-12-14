// Package statisticsref is the read-only reference for the statistics
// family's operation (TA-04 area of #4660). It computes basic descriptive
// statistics from a declared sample, and distinguishes missing values from
// null values the way the facet catalog's statistics family (DSF-12) demands:
// missing values are excluded from the computation, null values are errors
// that the caller must resolve before computing.
//
// The expected values are hand-computed from the fixture, not from this
// package's output.
package statisticsref

import (
	"fmt"
	"sort"
)

// Observation is one declared reading. The Value is the measured number; the
// Missing flag says whether the reading was not taken (excluded from
// computation, not zero). A NullValue observation means the caller recorded
// null explicitly, which this reference refuses to compute over: the caller
// must resolve the null before asking for statistics.
type Observation struct {
	ID        string  `json:"id"`
	Value     float64 `json:"value,omitempty"`
	Missing   bool    `json:"missing,omitempty"`
	NullValue bool    `json:"nullValue,omitempty"`
}

// Sample is the declared set of observations.
type Sample struct {
	ID           string        `json:"id"`
	Observations []Observation `json:"observations"`
}

// Result is the computed statistics. N is the count of non-missing,
// non-null observations; the mean and the standard deviation are computed
// over those. MissingCount and NullCount are reported separately so a reader
// can see how many observations were excluded and why.
type Result struct {
	N            int     `json:"n"`
	Mean         float64 `json:"mean"`
	StdDev       float64 `json:"stdDev"`
	Min          float64 `json:"min"`
	Max          float64 `json:"max"`
	TotalCount   int     `json:"totalCount"`
	MissingCount int     `json:"missingCount"`
	NullCount    int     `json:"nullCount"`
}

// Compute computes the descriptive statistics over the declared sample,
// excluding missing values and refusing null values.
func Compute(sample Sample) (Result, error) {
	var values []float64
	missingCount, nullCount := 0, 0
	for _, obs := range sample.Observations {
		if obs.Missing {
			missingCount++
			continue
		}
		if obs.NullValue {
			nullCount++
			continue
		}
		values = append(values, obs.Value)
	}
	if nullCount > 0 {
		return Result{}, fmt.Errorf("statisticsref: the sample carries %d null values; resolve them before computing (null is not zero and not missing)", nullCount)
	}
	if len(values) == 0 {
		return Result{}, fmt.Errorf("statisticsref: the sample has no computable observations (all missing or empty)")
	}
	sort.Float64s(values)
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	mean := sum / float64(len(values))
	variance := 0.0
	for _, v := range values {
		variance += (v - mean) * (v - mean)
	}
	variance /= float64(len(values))
	stdDev := sqrt(variance)
	return Result{
		N:            len(values),
		Mean:         mean,
		StdDev:       stdDev,
		Min:          values[0],
		Max:          values[len(values)-1],
		TotalCount:   len(sample.Observations),
		MissingCount: missingCount,
		NullCount:    nullCount,
	}, nil
}

func sqrt(x float64) float64 {
	if x <= 0 {
		return 0
	}
	// Newton's method for square root, deterministic.
	guess := x
	for i := 0; i < 40; i++ {
		next := (guess + x/guess) / 2
		if next == guess {
			break
		}
		guess = next
	}
	return guess
}
