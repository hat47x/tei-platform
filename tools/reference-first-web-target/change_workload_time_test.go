//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"testing"
)

// #2018 asks for the first change and the second change to be measured, not
// only counted. The record carries two timed T0 arms; this check keeps them
// honest:
//
//   - two arms, each a triple run, not a single observation,
//   - every run's total is the sum of its own stages, and every stage the arm
//     declares is timed,
//   - the summary an arm publishes is the summary of its runs,
//   - what each arm does not cover is stated,
//   - the comparison repeats the runs it compares.
//
// The expectations are derived from the arms the record contains; no number is
// written here.
func TestTheMachineTimeRecordHoldsTwoConsistentArms(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/destination-order-change/workload.json")
	if err != nil {
		t.Fatalf("read the workload record: %v", err)
	}
	var record struct {
		MeasuredMachineTime struct {
			Note string `json:"note"`
			Arms []struct {
				Arm         string   `json:"arm"`
				Date        string   `json:"date"`
				Revision    string   `json:"revision"`
				Method      string   `json:"method"`
				Environment string   `json:"environment"`
				Operator    string   `json:"operator"`
				Stages      []string `json:"stages"`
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
			} `json:"arms"`
			Comparison struct {
				FirstChangeTotalSeconds      []float64 `json:"firstChangeTotalSeconds"`
				SecondChangeWarmTotalSeconds []float64 `json:"secondChangeWarmTotalSeconds"`
				Note                         string    `json:"note"`
			} `json:"comparison"`
		} `json:"measuredMachineTime"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatalf("decode the workload record: %v", err)
	}
	section := record.MeasuredMachineTime
	arms := section.Arms
	if len(arms) < 2 {
		t.Fatalf("the record holds %d timed arm(s); the first and the second change are both measured goals", len(arms))
	}
	if section.Note == "" {
		t.Fatal("the measurement does not state what it is")
	}
	totalsByArm := map[string][]float64{}
	for _, arm := range arms {
		if arm.Arm == "" || arm.Date == "" || arm.Revision == "" {
			t.Fatalf("an arm does not name itself, its date and its revision: %+v", arm)
		}
		if arm.Method == "" || arm.Environment == "" || arm.Operator == "" {
			t.Fatalf("arm %s does not state its method, environment and operator", arm.Arm)
		}
		if len(arm.Stages) == 0 {
			t.Fatalf("arm %s declares no stages", arm.Arm)
		}
		if len(arm.Runs) < 3 {
			t.Fatalf("arm %s holds %d run(s), want the three the protocol asks for", arm.Arm, len(arm.Runs))
		}
		var totals []float64
		for _, run := range arm.Runs {
			if run.Run < 1 {
				t.Fatalf("arm %s has a run without a number: %+v", arm.Arm, run)
			}
			if run.TotalSeconds <= 0 {
				t.Fatalf("arm %s run %d has no total", arm.Arm, run.Run)
			}
			stageSum := 0.0
			for _, stage := range arm.Stages {
				seconds, held := run.Stages[stage]
				if !held {
					t.Fatalf("arm %s run %d does not time the declared stage %s", arm.Arm, run.Run, stage)
				}
				stageSum += seconds
			}
			if diff := math.Abs(stageSum - run.TotalSeconds); diff > 0.4 {
				t.Fatalf("arm %s run %d stages sum to %.1f but the total says %.1f",
					arm.Arm, run.Run, stageSum, run.TotalSeconds)
			}
			totals = append(totals, run.TotalSeconds)
		}
		if len(totals) != len(arm.Runs) {
			t.Fatalf("arm %s lost a total", arm.Arm)
		}
		sorted := append([]float64(nil), totals...)
		sort.Float64s(sorted)
		median := sorted[len(sorted)/2]
		for name, pair := range map[string][2]float64{
			"min":    {sorted[0], arm.Summary.MinSeconds},
			"median": {median, arm.Summary.MedianSeconds},
			"max":    {sorted[len(sorted)-1], arm.Summary.MaxSeconds},
		} {
			if diff := math.Abs(pair[0] - pair[1]); diff > 0.11 {
				t.Fatalf("arm %s summary %s is %.1f, the runs give %.1f", arm.Arm, name, pair[1], pair[0])
			}
		}
		// A record that only publishes numbers reads as covering the human work.
		if len(arm.DoesNotMeasure) == 0 {
			t.Fatalf("arm %s does not state what it leaves out", arm.Arm)
		}
		totalsByArm[arm.Arm] = totals
	}
	// The comparison must repeat values that the runs actually hold, so a
	// later edit of one arm cannot leave the comparison claiming old numbers.
	appendRunValues := func(destination []float64, source []float64) error {
		for _, value := range destination {
			found := false
			for _, held := range source {
				if math.Abs(value-held) <= 0.11 {
					found = true
					break
				}
			}
			if !found {
				return errValueNotHeld
			}
		}
		return nil
	}
	if len(section.Comparison.FirstChangeTotalSeconds) == 0 ||
		len(section.Comparison.SecondChangeWarmTotalSeconds) == 0 ||
		section.Comparison.Note == "" {
		t.Fatalf("the comparison does not compare both arms: %+v", section.Comparison)
	}
	var firstArmRuns, secondArmRuns []float64
	for name, totals := range totalsByArm {
		switch {
		case len(name) >= 9 && name[:9] == "T0-first-":
			firstArmRuns = totals
		case len(name) >= 10 && name[:10] == "T0-second-":
			secondArmRuns = totals
		}
	}
	if err := appendRunValues(section.Comparison.FirstChangeTotalSeconds, firstArmRuns); err != nil {
		t.Fatalf("the comparison names a first-change total no run holds: %v", section.Comparison.FirstChangeTotalSeconds)
	}
	if err := appendRunValues(section.Comparison.SecondChangeWarmTotalSeconds, secondArmRuns); err != nil {
		t.Fatalf("the comparison names a second-change total no run holds: %v", section.Comparison.SecondChangeWarmTotalSeconds)
	}
}

// errValueNotHeld reports a comparison value that no run of its arm holds.
var errValueNotHeld = jsonError("comparison value not held by any run")

type jsonError string

func (e jsonError) Error() string { return string(e) }
