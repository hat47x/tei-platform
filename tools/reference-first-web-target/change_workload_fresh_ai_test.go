//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// The objective asks whether a session without this repository's history can
// finish the walkthrough, and what that costs. One fresh AI session was run
// with only the public guide; this check keeps the record of that run honest:
//
//   - it says what the session was given and what it was not,
//   - the wall time is the interval the record claims,
//   - the failure list is complete enough to be auditable,
//   - the ambiguities the session met are stated with the guide's own words,
//   - the human first-time gap stays separate from the AI session.
//
// The expectations come from the record itself.
func TestTheFreshAISessionRecordStatesWhatItMeasured(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/destination-order-change/workload.json")
	if err != nil {
		t.Fatalf("read the workload record: %v", err)
	}
	var record struct {
		Session struct {
			Date     string   `json:"date"`
			Revision string   `json:"revision"`
			Scenario string   `json:"scenario"`
			Given    []string `json:"given"`
			NotGiven string   `json:"notGiven"`
			Run      struct {
				CompletedSteps         string `json:"completedSteps"`
				SessionStart           string `json:"sessionStart"`
				SessionEnd             string `json:"sessionEnd"`
				WallSeconds            int    `json:"wallSeconds"`
				LoggedCommands         int    `json:"loggedCommands"`
				FailedLogEntries       int    `json:"failedLogEntries"`
				DistinctFailedCommands int    `json:"distinctFailedCommands"`
				FailuresListed         int    `json:"failuresListed"`
				FailuresNote           string `json:"failuresNote"`
				Failures               []struct {
					Failure    string `json:"failure"`
					Code       string `json:"code"`
					Resolution string `json:"resolution"`
				} `json:"failures"`
				Ambiguities []struct {
					Step     int    `json:"step"`
					Quote    string `json:"quote"`
					Question string `json:"question"`
				} `json:"ambiguities"`
				Evidence []string `json:"evidence"`
			} `json:"run"`
			ParentVerification []string `json:"parentVerification"`
			DoesNotMeasure     []string `json:"doesNotMeasure"`
			Notes              []string `json:"notes"`
		} `json:"measuredFreshAISession"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatalf("decode the workload record: %v", err)
	}
	session := record.Session
	if session.Date == "" || session.Revision == "" || session.Scenario == "" {
		t.Fatal("the session record does not state its date, revision and scenario")
	}
	// A session that was told about past mistakes is not a fresh session.
	if len(session.Given) == 0 || session.NotGiven == "" {
		t.Fatal("the session record does not separate what was given from what was not")
	}
	run := session.Run
	if run.CompletedSteps == "" {
		t.Fatal("the session record does not state which steps were completed")
	}
	start, err := time.Parse(time.RFC3339, run.SessionStart)
	if err != nil {
		t.Fatalf("the session start is not a timestamp: %v", err)
	}
	end, err := time.Parse(time.RFC3339, run.SessionEnd)
	if err != nil {
		t.Fatalf("the session end is not a timestamp: %v", err)
	}
	if wall := int(end.Sub(start).Seconds()); wall != run.WallSeconds {
		t.Fatalf("the session says %ds but the timestamps span %ds", run.WallSeconds, wall)
	}
	if run.WallSeconds <= 0 || run.LoggedCommands <= 0 {
		t.Fatal("the session measured no wall time or no commands")
	}
	if run.FailedLogEntries < run.DistinctFailedCommands {
		t.Fatalf("fewer log entries (%d) than distinct failures (%d)", run.FailedLogEntries, run.DistinctFailedCommands)
	}
	// Every listed failure must name the code shown and what the session did.
	// A failure without a resolution is the state the objective rules out.
	if run.FailuresListed != len(run.Failures) {
		t.Fatalf("the record lists %d failure(s) but says it lists %d", len(run.Failures), run.FailuresListed)
	}
	if len(run.Failures) == 0 {
		t.Fatal("the session recorded no failure; the objective is about the failures a newcomer meets")
	}
	for _, failure := range run.Failures {
		if failure.Failure == "" || failure.Code == "" || failure.Resolution == "" {
			t.Fatalf("a listed failure has no name, code or resolution: %+v", failure)
		}
	}
	if len(run.Failures) < run.DistinctFailedCommands && run.FailuresNote == "" {
		t.Fatal("the record lists fewer failures than it counted but does not say why")
	}
	// The ambiguities are the product's own wording, so they must be quoted.
	if len(run.Ambiguities) < 3 {
		t.Fatalf("the session states %d ambiguity(ies); the run reported more than that", len(run.Ambiguities))
	}
	for _, ambiguity := range run.Ambiguities {
		if ambiguity.Step < 0 || ambiguity.Quote == "" || ambiguity.Question == "" {
			t.Fatalf("an ambiguity has no step, quote or question: %+v", ambiguity)
		}
	}
	if len(run.Evidence) == 0 {
		t.Fatal("the session record states no evidence")
	}
	if len(session.ParentVerification) == 0 {
		t.Fatal("the parent's own verification is not stated")
	}
	// The fresh AI session is not the human first-time completion the objective
	// also asks for; the record must keep them apart.
	statesHumanGap := false
	for _, gap := range session.DoesNotMeasure {
		if strings.Contains(gap, "人間") {
			statesHumanGap = true
		}
	}
	if !statesHumanGap {
		t.Fatalf("the session record does not keep the human gap separate: %v", session.DoesNotMeasure)
	}
	if len(session.Notes) == 0 {
		t.Fatal("the session record holds no note")
	}
}
