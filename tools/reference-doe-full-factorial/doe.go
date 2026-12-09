// Package doefullfactorial is the read-only reference for the DOE family's
// operation (TA-04) of #4660, the cross-domain toolkit plan. It generates a
// full factorial design from declared factors and replicates, and records the
// randomization seed and the run order.
//
// The package deliberately distinguishes "enumerating all combinations" from
// "designing an experiment": the design structure is a declared facet, not an
// inference from the enumeration. The run order is deterministic given the
// same seed, so a comparison of two designs means a change in the declaration.
package doefullfactorial

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"
)

const (
	InputSchema    = "tei.reference.doe-full-factorial-input/v0"
	ExpectedSchema = "tei.reference.doe-full-factorial-expected/v0"
	ReportSchema   = "tei.reference.doe-full-factorial-report/v0"
)

// Factor is one experimental factor with its declared levels.
type Factor struct {
	ID     string   `json:"id"`
	Levels []string `json:"levels"`
}

// Input is the declaration under judgment.
type Input struct {
	SchemaVersion string   `json:"schemaVersion"`
	Factors       []Factor `json:"factors"`
	Replicates    int      `json:"replicates"`
	Seed          int64    `json:"seed"`
}

// Run is one experimental run: one condition at one replicate, with the
// randomized execution order. The condition is the cross-product of the
// factors' levels; the run order is determined by the seed.
type Run struct {
	RunNumber int               `json:"runNumber"`
	Condition map[string]string `json:"condition"`
	Replicate int               `json:"replicate"`
	RunOrder  int               `json:"runOrder"`
}

// Report is what the design generator says. The conditions are the full
// cross-product in canonical level order; the runs are the conditions ×
// replicates in randomized order. The design structure is the declared facet,
// not an inference from the enumeration.
type Report struct {
	SchemaVersion string   `json:"schemaVersion"`
	Conditions    int      `json:"conditions"`
	TotalRuns     int      `json:"totalRuns"`
	Runs          []Run    `json:"runs"`
	Seed          int64    `json:"seed"`
	Factors       []string `json:"factors"`
}

// Generate builds the full factorial design and randomizes the run order.
func Generate(in Input) Report {
	// Sort factors by ID for deterministic condition ordering.
	factors := make([]Factor, len(in.Factors))
	copy(factors, in.Factors)
	sort.Slice(factors, func(i, j int) bool { return factors[i].ID < factors[j].ID })

	var factorIDs []string
	for _, f := range factors {
		factorIDs = append(factorIDs, f.ID)
	}

	// Build the full cross-product of conditions.
	var conditions []map[string]string
	buildConditions(factors, 0, map[string]string{}, &conditions)

	// Build the runs: conditions × replicates.
	var runs []Run
	runNumber := 0
	for rep := 0; rep < in.Replicates; rep++ {
		for _, cond := range conditions {
			runNumber++
			runs = append(runs, Run{
				RunNumber: runNumber,
				Condition: cond,
				Replicate: rep,
				RunOrder:  0, // filled by randomization
			})
		}
	}

	// Randomize the run order with the declared seed.
	randomize(runs, in.Seed)

	return Report{
		SchemaVersion: ReportSchema,
		Conditions:    len(conditions),
		TotalRuns:     len(runs),
		Runs:          runs,
		Seed:          in.Seed,
		Factors:       factorIDs,
	}
}

func buildConditions(factors []Factor, index int, current map[string]string, out *[]map[string]string) {
	if index == len(factors) {
		cond := make(map[string]string, len(current))
		for k, v := range current {
			cond[k] = v
		}
		*out = append(*out, cond)
		return
	}
	for _, level := range factors[index].Levels {
		current[factors[index].ID] = level
		buildConditions(factors, index+1, current, out)
	}
	delete(current, factors[index].ID)
}

// randomize assigns a randomized execution order to the runs using the
// declared seed. The same seed produces the same order.
func randomize(runs []Run, seed int64) {
	rng := rand.New(rand.NewSource(seed))
	perm := rng.Perm(len(runs))
	for i, p := range perm {
		runs[i].RunOrder = p + 1
	}
}

// ParseInput reads the JSON envelope.
func ParseInput(raw []byte) (Input, error) {
	var in Input
	if err := json.Unmarshal(raw, &in); err != nil {
		return Input{}, fmt.Errorf("doefullfactorial: parse input: %w", err)
	}
	if in.SchemaVersion != InputSchema {
		return Input{}, fmt.Errorf("doefullfactorial: unsupported input schema %q; want %q", in.SchemaVersion, InputSchema)
	}
	return in, nil
}
