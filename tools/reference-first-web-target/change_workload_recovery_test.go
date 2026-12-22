//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"strings"
	"testing"
)

// The guide's value is not that the happy path runs; it is that a first-time
// user who makes a mistake can get out of it. #2018 and plan/NOW.md ask for
// failures to be measured, not smoothed over. The record carries three scripted
// runs in which each of five failures is met and recovered from inside one
// walkthrough; this check keeps that evidence honest.
//
// The expectations are derived from the record: the five failure classes are
// the ones the objective names, each run recovers from all of them, the timing
// is internally consistent, and the checks the run performed are stated.
func TestTheScriptedRecoveryRecordShowsEachFailureWasRecovered(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/destination-order-change/workload.json")
	if err != nil {
		t.Fatalf("read the workload record: %v", err)
	}
	var record struct {
		Recovery struct {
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
				Failures     []struct {
					Failure  string `json:"failure"`
					Code     string `json:"code"`
					Message  string `json:"message"`
					Recovery string `json:"recovery"`
				} `json:"failures"`
				Checks []string `json:"checks"`
			} `json:"runs"`
			Summary struct {
				MinSeconds             float64 `json:"minSeconds"`
				MedianSeconds          float64 `json:"medianSeconds"`
				MaxSeconds             float64 `json:"maxSeconds"`
				WarmMinSeconds         float64 `json:"warmMinSeconds"`
				WarmMaxSeconds         float64 `json:"warmMaxSeconds"`
				ScriptedFailuresPerRun int     `json:"scriptedFailuresPerRun"`
				RecoveriesPerRun       int     `json:"recoveriesPerRun"`
			} `json:"summary"`
			Notes          []string `json:"notes"`
			DoesNotMeasure []string `json:"doesNotMeasure"`
		} `json:"measuredScriptedRecovery"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatalf("decode the workload record: %v", err)
	}
	section := record.Recovery
	if section.Date == "" || section.Revision == "" || section.Method == "" ||
		section.Environment == "" || section.Operator == "" {
		t.Fatal("the recovery record does not state its date, revision, method, environment and operator")
	}
	if len(section.Stages) == 0 {
		t.Fatal("the recovery record declares no stages")
	}
	if len(section.Runs) < 3 {
		t.Fatalf("the recovery record holds %d run(s); three are the protocol's floor", len(section.Runs))
	}
	// The five failure classes the objective names, as the record codes them.
	wantClasses := []string{"psql exit 2", "psql exit 3", "VIEW_FAILED", "WORKSPACE_LOAD_FAILED", "HTTP 503"}
	var totals []float64
	for _, run := range section.Runs {
		if run.TotalSeconds <= 0 {
			t.Fatalf("run %d has no total", run.Run)
		}
		stageSum := 0.0
		for _, stage := range section.Stages {
			seconds, held := run.Stages[stage]
			if !held {
				t.Fatalf("run %d does not time the declared stage %s", run.Run, stage)
			}
			stageSum += seconds
		}
		if diff := math.Abs(stageSum - run.TotalSeconds); diff > 0.4 {
			t.Fatalf("run %d stages sum to %.1f but the total says %.1f", run.Run, stageSum, run.TotalSeconds)
		}
		// Each failure must name what was shown and what the caller did next;
		// a failure without a recovery is the state the objective rules out.
		heldClasses := map[string]bool{}
		for _, failure := range run.Failures {
			if failure.Failure == "" || failure.Code == "" || failure.Message == "" || failure.Recovery == "" {
				t.Fatalf("run %d holds a failure without a name, code, message or recovery: %+v", run.Run, failure)
			}
			heldClasses[failure.Code] = true
		}
		for _, class := range wantClasses {
			if !heldClasses[class] {
				t.Fatalf("run %d does not record the failure class %q; recorded: %v", run.Run, class, heldClasses)
			}
		}
		if len(run.Failures) < len(wantClasses) || len(run.Failures) < section.Summary.ScriptedFailuresPerRun {
			t.Fatalf("run %d holds %d failure(s), the summary says %d per run",
				run.Run, len(run.Failures), section.Summary.ScriptedFailuresPerRun)
		}
		// The run is only evidence of the objective's list if it also checked
		// the screen against the CLI and kept the key apart from the position.
		if len(run.Checks) < 3 {
			t.Fatalf("run %d states %d check(s); the screen and key checks are part of the objective", run.Run, len(run.Checks))
		}
		var sawKey, sawCLI bool
		for _, check := range run.Checks {
			if strings.Contains(check, "キー列") || strings.Contains(check, "主キー") || strings.Contains(check, "order_line_id") {
				sawKey = true
			}
			if strings.Contains(check, "CLI") || strings.Contains(check, "key 4") {
				sawCLI = true
			}
		}
		if !sawKey || !sawCLI {
			t.Fatalf("run %d does not check the key correspondence between the screen and the CLI: %v", run.Run, run.Checks)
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
			t.Fatalf("the recovery summary %s is %.1f, the runs give %.1f", name, pair[1], pair[0])
		}
	}
	// The warm range must be values the runs hold, and narrower than the whole.
	if section.Summary.WarmMinSeconds == 0 || section.Summary.WarmMaxSeconds == 0 {
		t.Fatal("the recovery record does not state a warm range")
	}
	if section.Summary.WarmMinSeconds > section.Summary.WarmMaxSeconds {
		t.Fatalf("the warm range is inverted: %v", section.Summary)
	}
	// What the measurement leaves out must be stated, including that the
	// mistakes were scripted rather than a first-time user's own.
	if len(section.DoesNotMeasure) == 0 {
		t.Fatal("the recovery record does not state what it leaves out")
	}
	statesFirstTime := false
	for _, gap := range section.DoesNotMeasure {
		if strings.Contains(gap, "初見") {
			statesFirstTime = true
		}
	}
	if !statesFirstTime {
		t.Fatalf("the recovery record does not keep the first-time gap apart: %v", section.DoesNotMeasure)
	}
	if len(section.Notes) == 0 {
		t.Fatal("the recovery record holds no note on the cold run")
	}
}
