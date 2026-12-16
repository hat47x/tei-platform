//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"testing"
)

// #2018 asks for measurements, not only counts. The record now carries three
// timed T0 runs; this check keeps that record honest:
//
//   - a triple run, not a single one,
//   - every run's total is the sum of its own stages (so a stage was not left
//     out or copied from another run),
//   - the summary the record publishes is the summary of those runs,
//   - what the measurement does not cover is stated.
//
// The expectations are derived from the runs the record contains; the check
// does not compare against numbers written here.
func TestTheMachineTimeRecordIsThreeConsistentRuns(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/destination-order-change/workload.json")
	if err != nil {
		t.Fatalf("read the workload record: %v", err)
	}
	var record struct {
		MeasuredMachineTime struct {
			Date        string `json:"date"`
			Revision    string `json:"revision"`
			Arm         string `json:"arm"`
			Method      string `json:"method"`
			Environment string `json:"environment"`
			Operator    string `json:"operator"`
			Runs        []struct {
				Run          int                `json:"run"`
				TotalSeconds float64            `json:"totalSeconds"`
				Stages       map[string]float64 `json:"stages"`
			} `json:"runs"`
			Summary struct {
				MinSeconds         float64 `json:"minSeconds"`
				MedianSeconds      float64 `json:"medianSeconds"`
				MaxSeconds         float64 `json:"maxSeconds"`
				InputInterventions int     `json:"inputInterventions"`
			} `json:"summary"`
			DoesNotMeasure []string `json:"doesNotMeasure"`
		} `json:"measuredMachineTime"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatalf("decode the workload record: %v", err)
	}
	section := record.MeasuredMachineTime
	if section.Arm != "T0" {
		t.Fatalf("measuredMachineTime arms %q, want T0", section.Arm)
	}
	if section.Revision == "" || section.Date == "" {
		t.Fatalf("the measurement does not name its revision and date")
	}
	if section.Method == "" || section.Environment == "" || section.Operator == "" {
		t.Fatalf("the measurement does not state its method, environment and operator")
	}
	// The protocol asks for at least three runs per arm, so one run is not a
	// measurement and two are not a range.
	if len(section.Runs) < 3 {
		t.Fatalf("the record holds %d run(s), want at least the three the protocol asks for", len(section.Runs))
	}
	var totals []float64
	for _, run := range section.Runs {
		if run.Run < 1 {
			t.Fatalf("a run has no number: %+v", run)
		}
		if run.TotalSeconds <= 0 {
			t.Fatalf("run %d has no total: %v", run.Run, run.TotalSeconds)
		}
		stageSum := 0.0
		for _, seconds := range run.Stages {
			stageSum += seconds
		}
		if diff := math.Abs(stageSum - run.TotalSeconds); diff > 0.4 {
			t.Fatalf("run %d stages sum to %.1f but the total says %.1f", run.Run, stageSum, run.TotalSeconds)
		}
		// The guide's stages are what was timed; a run that skips one is not
		// the walkthrough the record claims to measure.
		for _, stage := range []string{
			"0-ddl-and-seed", "1-copy-workspace", "2-view", "3-add-rule",
			"4-validate-and-reread", "5-generate-build-serve",
		} {
			if _, held := run.Stages[stage]; !held {
				t.Fatalf("run %d does not time the stage %s", run.Run, stage)
			}
		}
		totals = append(totals, run.TotalSeconds)
	}
	sorted := append([]float64(nil), totals...)
	sort.Float64s(sorted)
	median := sorted[len(sorted)/2]
	for name, pair := range map[string][2]float64{
		"min":    {sorted[0], section.Summary.MinSeconds},
		"median": {median, section.Summary.MedianSeconds},
		"max":    {sorted[len(sorted)-1], section.Summary.MaxSeconds},
	} {
		if diff := math.Abs(pair[0] - pair[1]); diff > 0.11 {
			t.Fatalf("the summary %s is %.1f, the runs give %.1f", name, pair[1], pair[0])
		}
	}
	// What the measurement leaves out must be stated: a record that only
	// publishes numbers reads as covering the human work too.
	if len(section.DoesNotMeasure) == 0 {
		t.Fatal("the measurement does not state what it leaves out")
	}
	statesFirstTimeGap := false
	for _, gap := range section.DoesNotMeasure {
		if len(gap) != 0 {
			statesFirstTimeGap = true
		}
	}
	if !statesFirstTimeGap {
		t.Fatal("the measurement states no gap")
	}
}
