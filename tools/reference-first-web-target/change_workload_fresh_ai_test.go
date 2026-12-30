//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

type freshRun struct {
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
		Step     json.RawMessage `json:"step"`
		Quote    string          `json:"quote"`
		Question string          `json:"question"`
	} `json:"ambiguities"`
	Evidence []string `json:"evidence"`
}

// The objective asks whether sessions without this repository's history can
// finish both walkthroughs, and what each costs. Two fresh AI sessions were run
// with only the public guides; this check keeps the record of those runs honest:
//
//   - each arm says what its session was given and what it was not,
//   - the wall time is the interval the record claims,
//   - every listed failure names the code shown and what the session did,
//   - the ambiguities are quoted from the guide's own words,
//   - the human first-time gap stays separate from the AI sessions.
//
// The expectations come from the record itself.
func TestTheFreshAISessionsRecordStatesWhatEachMeasured(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/destination-order-change/workload.json")
	if err != nil {
		t.Fatalf("read the workload record: %v", err)
	}
	var record struct {
		Session struct {
			Date               string   `json:"date"`
			Revision           string   `json:"revision"`
			Scenario           string   `json:"scenario"`
			Given              []string `json:"given"`
			NotGiven           string   `json:"notGiven"`
			Run                freshRun `json:"run"`
			ParentVerification []string `json:"parentVerification"`
			DoesNotMeasure     []string `json:"doesNotMeasure"`
			Notes              []string `json:"notes"`
			SecondChange       struct {
				Date               string   `json:"date"`
				Revision           string   `json:"revision"`
				Scenario           string   `json:"scenario"`
				Given              []string `json:"given"`
				NotGiven           string   `json:"notGiven"`
				Run                freshRun `json:"run"`
				ParentVerification []string `json:"parentVerification"`
				DoesNotMeasure     []string `json:"doesNotMeasure"`
				Notes              []string `json:"notes"`
				Rerun              struct {
					Revision           string   `json:"revision"`
					Scenario           string   `json:"scenario"`
					Given              []string `json:"given"`
					NotGiven           string   `json:"notGiven"`
					Run                freshRun `json:"run"`
					ParentVerification []string `json:"parentVerification"`
					DoesNotMeasure     []string `json:"doesNotMeasure"`
					Notes              []string `json:"notes"`
				} `json:"rerun"`
				Rerun2 struct {
					Revision           string   `json:"revision"`
					Scenario           string   `json:"scenario"`
					Given              []string `json:"given"`
					NotGiven           string   `json:"notGiven"`
					Run                freshRun `json:"run"`
					ParentVerification []string `json:"parentVerification"`
					DoesNotMeasure     []string `json:"doesNotMeasure"`
					Notes              []string `json:"notes"`
				} `json:"rerun2"`
				Rerun3 struct {
					Revision           string   `json:"revision"`
					Scenario           string   `json:"scenario"`
					Given              []string `json:"given"`
					NotGiven           string   `json:"notGiven"`
					Run                freshRun `json:"run"`
					ParentVerification []string `json:"parentVerification"`
					DoesNotMeasure     []string `json:"doesNotMeasure"`
					Notes              []string `json:"notes"`
				} `json:"rerun3"`
			} `json:"secondChange"`
			Rerun9 struct {
				Revision           string   `json:"revision"`
				Scenario           string   `json:"scenario"`
				Given              []string `json:"given"`
				NotGiven           string   `json:"notGiven"`
				Run                freshRun `json:"run"`
				ParentVerification []string `json:"parentVerification"`
				DoesNotMeasure     []string `json:"doesNotMeasure"`
				Notes              []string `json:"notes"`
			} `json:"rerun9"`
			Rerun8 struct {
				Revision           string   `json:"revision"`
				Scenario           string   `json:"scenario"`
				Given              []string `json:"given"`
				NotGiven           string   `json:"notGiven"`
				Run                freshRun `json:"run"`
				ParentVerification []string `json:"parentVerification"`
				DoesNotMeasure     []string `json:"doesNotMeasure"`
				Notes              []string `json:"notes"`
			} `json:"rerun8"`
			Rerun7 struct {
				Revision           string   `json:"revision"`
				Scenario           string   `json:"scenario"`
				Given              []string `json:"given"`
				NotGiven           string   `json:"notGiven"`
				Run                freshRun `json:"run"`
				ParentVerification []string `json:"parentVerification"`
				DoesNotMeasure     []string `json:"doesNotMeasure"`
				Notes              []string `json:"notes"`
			} `json:"rerun7"`
			Rerun6 struct {
				Revision           string   `json:"revision"`
				Scenario           string   `json:"scenario"`
				Given              []string `json:"given"`
				NotGiven           string   `json:"notGiven"`
				Run                freshRun `json:"run"`
				ParentVerification []string `json:"parentVerification"`
				DoesNotMeasure     []string `json:"doesNotMeasure"`
				Notes              []string `json:"notes"`
			} `json:"rerun6"`
			Rerun5 struct {
				Revision           string   `json:"revision"`
				Scenario           string   `json:"scenario"`
				Given              []string `json:"given"`
				NotGiven           string   `json:"notGiven"`
				Run                freshRun `json:"run"`
				ParentVerification []string `json:"parentVerification"`
				DoesNotMeasure     []string `json:"doesNotMeasure"`
				Notes              []string `json:"notes"`
			} `json:"rerun5"`
			Rerun4 struct {
				Revision           string   `json:"revision"`
				Scenario           string   `json:"scenario"`
				Given              []string `json:"given"`
				NotGiven           string   `json:"notGiven"`
				Run                freshRun `json:"run"`
				ParentVerification []string `json:"parentVerification"`
				DoesNotMeasure     []string `json:"doesNotMeasure"`
				Notes              []string `json:"notes"`
			} `json:"rerun4"`
			Rerun3 struct {
				Revision           string   `json:"revision"`
				Scenario           string   `json:"scenario"`
				Given              []string `json:"given"`
				NotGiven           string   `json:"notGiven"`
				Run                freshRun `json:"run"`
				ParentVerification []string `json:"parentVerification"`
				DoesNotMeasure     []string `json:"doesNotMeasure"`
				Notes              []string `json:"notes"`
			} `json:"rerun3"`
			Rerun2 struct {
				Date               string   `json:"date"`
				Revision           string   `json:"revision"`
				Scenario           string   `json:"scenario"`
				Given              []string `json:"given"`
				NotGiven           string   `json:"notGiven"`
				Run                freshRun `json:"run"`
				ParentVerification []string `json:"parentVerification"`
				DoesNotMeasure     []string `json:"doesNotMeasure"`
				Notes              []string `json:"notes"`
			} `json:"rerun2"`
			Rerun struct {
				Date               string   `json:"date"`
				Revision           string   `json:"revision"`
				Scenario           string   `json:"scenario"`
				Given              []string `json:"given"`
				NotGiven           string   `json:"notGiven"`
				Run                freshRun `json:"run"`
				ParentVerification []string `json:"parentVerification"`
				DoesNotMeasure     []string `json:"doesNotMeasure"`
				Notes              []string `json:"notes"`
			} `json:"rerun"`
		} `json:"measuredFreshAISession"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatalf("decode the workload record: %v", err)
	}
	session := record.Session
	if session.Date == "" || session.Revision == "" || session.Scenario == "" {
		t.Fatal("the first-change session does not state its date, revision and scenario")
	}
	if len(session.Given) == 0 || session.NotGiven == "" {
		t.Fatal("the first-change session does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "first-change", session.Run)

	second := session.SecondChange
	if second.Revision == "" || second.Scenario == "" {
		t.Fatal("no second-change session is recorded; the objective measures the first and the second change")
	}
	if len(second.Given) == 0 || second.NotGiven == "" {
		t.Fatal("the second-change session does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "second-change", second.Run)

	// The re-run is the check that the guide fixes landed: same kind of session,
	// fixed guide. Without it the record would claim improved documentation on
	// the strength of the edits alone.
	rerun := session.Rerun
	if rerun.Revision == "" || rerun.Scenario == "" {
		t.Fatal("no post-fix re-run is recorded; the guide fixes are claimed but not re-measured")
	}
	if len(rerun.Given) == 0 || rerun.NotGiven == "" {
		t.Fatal("the re-run does not separate what it was given from what it was not")
	}
	if rerun.Revision == session.Revision {
		t.Fatalf("the re-run names the same revision as the pre-fix run (%s); it does not measure the fixed guide", rerun.Revision)
	}
	checkFreshRun(t, "re-run", rerun.Run)
	if len(rerun.ParentVerification) == 0 || len(rerun.Notes) == 0 {
		t.Fatal("the re-run does not state the parent's verification and its notes")
	}
	// A re-run that cannot say what changed is not evidence; it must relate the
	// two runs rather than stand alone.
	relates := false
	for _, note := range rerun.Notes {
		if strings.Contains(note, "→") || strings.Contains(note, "減") || strings.Contains(note, "消え") {
			relates = true
		}
	}
	if !relates {
		t.Fatalf("the re-run does not relate its result to the pre-fix run: %v", rerun.Notes)
	}

	// The second re-run measures the guide after the remaining ambiguities were
	// closed. It must name a later revision and say what changed again.
	// The second change was re-run after its guide fixes; the record must show
	// that too, not only the first change.
	secondRerun := second.Rerun
	if secondRerun.Revision == "" || secondRerun.Scenario == "" {
		t.Fatal("no second-change re-run is recorded; the second-change fixes are claimed but not re-measured")
	}
	if secondRerun.Revision == second.Revision {
		t.Fatalf("the second-change re-run names the same revision as the pre-fix second-change run (%s)", secondRerun.Revision)
	}
	if len(secondRerun.Given) == 0 || secondRerun.NotGiven == "" {
		t.Fatal("the second-change re-run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "second-change-re-run", secondRerun.Run)

	// The third second-change run has no unexpected failure and fewer ambiguities.
	secondRerun2 := second.Rerun2
	if secondRerun2.Revision == "" || secondRerun2.Scenario == "" {
		t.Fatal("no second re-run of the second change is recorded")
	}
	if secondRerun2.Revision == secondRerun.Revision {
		t.Fatalf("the second second-change re-run names the same revision as the first (%s)", secondRerun2.Revision)
	}
	if len(secondRerun2.Given) == 0 || secondRerun2.NotGiven == "" {
		t.Fatal("the second second-change re-run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "second-change-re-run-2", secondRerun2.Run)

	// The fourth second-change run met the TEMP refusal; the correction followed it.
	secondRerun3 := second.Rerun3
	if secondRerun3.Revision == "" || secondRerun3.Scenario == "" {
		t.Fatal("no third second-change re-run is recorded")
	}
	if secondRerun3.Revision == secondRerun2.Revision {
		t.Fatalf("the third second-change re-run names the same revision as the second (%s)", secondRerun3.Revision)
	}
	if len(secondRerun3.Given) == 0 || secondRerun3.NotGiven == "" {
		t.Fatal("the third second-change re-run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "second-change-re-run-3", secondRerun3.Run)
	if len(secondRerun.ParentVerification) == 0 || len(secondRerun.Notes) == 0 {
		t.Fatal("the second-change re-run does not state the parent's verification and its notes")
	}

	rerun2 := session.Rerun2
	if rerun2.Revision == "" || rerun2.Scenario == "" {
		t.Fatal("no re-run after the ambiguity fixes is recorded; the later edits are claimed but not re-measured")
	}
	if rerun2.Revision == rerun.Revision {
		t.Fatalf("the second re-run names the same revision as the first re-run (%s)", rerun2.Revision)
	}
	if len(rerun2.Given) == 0 || rerun2.NotGiven == "" {
		t.Fatal("the second re-run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "re-run-2", rerun2.Run)
	if len(rerun2.ParentVerification) == 0 || len(rerun2.Notes) == 0 {
		t.Fatal("the second re-run does not state the parent's verification and its notes")
	}

	// The fourth run measured the guide after the round-3 fixes. It must name a
	// later revision and keep the run's own numbers consistent.
	rerun3 := session.Rerun3
	if rerun3.Revision == "" || rerun3.Scenario == "" {
		t.Fatal("no fourth run is recorded after the round-3 fixes")
	}
	if rerun3.Revision == rerun2.Revision {
		t.Fatalf("the fourth run names the same revision as the third (%s)", rerun3.Revision)
	}
	if len(rerun3.Given) == 0 || rerun3.NotGiven == "" {
		t.Fatal("the fourth run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "re-run-3", rerun3.Run)

	// The fifth run measured the guide after the round-4 fixes.
	rerun4 := session.Rerun4
	if rerun4.Revision == "" || rerun4.Scenario == "" {
		t.Fatal("no fifth run is recorded after the round-4 fixes")
	}
	if rerun4.Revision == rerun3.Revision {
		t.Fatalf("the fifth run names the same revision as the fourth (%s)", rerun4.Revision)
	}
	if len(rerun4.Given) == 0 || rerun4.NotGiven == "" {
		t.Fatal("the fifth run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "re-run-4", rerun4.Run)

	// The sixth run measured the guide after the round-5 fixes. It found a
	// statement about where -build puts its scratch directory that the
	// implementation does not share; the record keeps that finding.
	rerun5 := session.Rerun5
	if rerun5.Revision == "" || rerun5.Scenario == "" {
		t.Fatal("no sixth run is recorded after the round-5 fixes")
	}
	if rerun5.Revision == rerun4.Revision {
		t.Fatalf("the sixth run names the same revision as the fifth (%s)", rerun5.Revision)
	}
	if len(rerun5.Given) == 0 || rerun5.NotGiven == "" {
		t.Fatal("the sixth run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "re-run-5", rerun5.Run)

	// The seventh run measured the guide after the round-6 fixes and reported a
	// TEMP-based scratch directory that the guide did not describe.
	rerun6 := session.Rerun6
	if rerun6.Revision == "" || rerun6.Scenario == "" {
		t.Fatal("no seventh run is recorded after the round-6 fixes")
	}
	if rerun6.Revision == rerun5.Revision {
		t.Fatalf("the seventh run names the same revision as the sixth (%s)", rerun6.Revision)
	}
	if len(rerun6.Given) == 0 || rerun6.NotGiven == "" {
		t.Fatal("the seventh run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "re-run-6", rerun6.Run)

	// The eighth run measured the guide and the TEMP refusal after the round-7
	// fixes; it recovered from the refusal with the words the refusal printed.
	rerun7 := session.Rerun7
	if rerun7.Revision == "" || rerun7.Scenario == "" {
		t.Fatal("no eighth run is recorded after the round-7 fixes")
	}
	if rerun7.Revision == rerun6.Revision {
		t.Fatalf("the eighth run names the same revision as the seventh (%s)", rerun7.Revision)
	}
	if len(rerun7.Given) == 0 || rerun7.NotGiven == "" {
		t.Fatal("the eighth run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "re-run-7", rerun7.Run)

	// The ninth run measured the guide after the round-9 ambiguity fixes; every
	// run so far completed steps 0-5 and reported no TEI or database failure.
	rerun8 := session.Rerun8
	if rerun8.Revision == "" || rerun8.Scenario == "" {
		t.Fatal("no ninth run is recorded after the round-9 fixes")
	}
	if rerun8.Revision == rerun7.Revision {
		t.Fatalf("the ninth run names the same revision as the eighth (%s)", rerun8.Revision)
	}
	if len(rerun8.Given) == 0 || rerun8.NotGiven == "" {
		t.Fatal("the ninth run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "re-run-8", rerun8.Run)

	// The tenth run closed the measurement loop: ten runs completed steps 0-5, none
	// failed on TEI or the database, and the counts stopped moving.
	rerun9 := session.Rerun9
	if rerun9.Revision == "" || rerun9.Scenario == "" {
		t.Fatal("no tenth run is recorded")
	}
	if rerun9.Revision == rerun8.Revision {
		t.Fatalf("the tenth run names the same revision as the ninth (%s)", rerun9.Revision)
	}
	if len(rerun9.Given) == 0 || rerun9.NotGiven == "" {
		t.Fatal("the tenth run does not separate what it was given from what it was not")
	}
	checkFreshRun(t, "re-run-9", rerun9.Run)
	if len(rerun9.ParentVerification) == 0 || len(rerun9.Notes) == 0 {
		t.Fatal("the tenth run does not state the parent's verification and its notes")
	}
	if len(rerun8.ParentVerification) == 0 || len(rerun8.Notes) == 0 {
		t.Fatal("the ninth run does not state the parent's verification and its notes")
	}
	if len(rerun7.ParentVerification) == 0 || len(rerun7.Notes) == 0 {
		t.Fatal("the eighth run does not state the parent's verification and its notes")
	}
	if len(rerun6.ParentVerification) == 0 || len(rerun6.Notes) == 0 {
		t.Fatal("the seventh run does not state the parent's verification and its notes")
	}
	if len(rerun5.ParentVerification) == 0 || len(rerun5.Notes) == 0 {
		t.Fatal("the sixth run does not state the parent's verification and its notes")
	}
	if len(rerun4.ParentVerification) == 0 || len(rerun4.Notes) == 0 {
		t.Fatal("the fifth run does not state the parent's verification and its notes")
	}
	if len(rerun3.ParentVerification) == 0 || len(rerun3.Notes) == 0 {
		t.Fatal("the fourth run does not state the parent''s verification, its notes and what changed")
	}

	for label, gaps := range map[string][]string{
		"first-change":  session.DoesNotMeasure,
		"second-change": second.DoesNotMeasure,
	} {
		// The fresh AI session is not the human first-time completion the
		// objective also asks for; the record must keep them apart.
		statesHumanGap := false
		for _, gap := range gaps {
			if strings.Contains(gap, "人間") {
				statesHumanGap = true
			}
		}
		if !statesHumanGap {
			t.Fatalf("the %s session does not keep the human gap separate: %v", label, gaps)
		}
	}
	if len(session.ParentVerification) == 0 || len(second.ParentVerification) == 0 {
		t.Fatal("the parent's own verification is not stated for both runs")
	}
	if len(session.Notes) == 0 || len(second.Notes) == 0 {
		t.Fatal("a session record holds no note")
	}
}

func checkFreshRun(t *testing.T, label string, run freshRun) {
	t.Helper()
	if run.CompletedSteps == "" {
		t.Fatalf("%s: the session does not state which steps it completed", label)
	}
	start, err := time.Parse(time.RFC3339, run.SessionStart)
	if err != nil {
		t.Fatalf("%s: the session start is not a timestamp: %v", label, err)
	}
	end, err := time.Parse(time.RFC3339, run.SessionEnd)
	if err != nil {
		t.Fatalf("%s: the session end is not a timestamp: %v", label, err)
	}
	if wall := int(end.Sub(start).Seconds()); wall != run.WallSeconds {
		t.Fatalf("%s: the session says %ds but the timestamps span %ds", label, run.WallSeconds, wall)
	}
	if run.WallSeconds <= 0 || run.LoggedCommands <= 0 {
		t.Fatalf("%s: the session measured no wall time or no commands", label)
	}
	if run.FailedLogEntries < run.DistinctFailedCommands {
		t.Fatalf("%s: fewer log entries (%d) than distinct failures (%d)",
			label, run.FailedLogEntries, run.DistinctFailedCommands)
	}
	if run.FailuresListed != len(run.Failures) {
		t.Fatalf("%s: the record lists %d failure(s) but says it lists %d",
			label, len(run.Failures), run.FailuresListed)
	}
	if len(run.Failures) == 0 {
		t.Fatalf("%s: the session recorded no failure; the objective is about the failures a newcomer meets", label)
	}
	for _, failure := range run.Failures {
		if failure.Failure == "" || failure.Code == "" || failure.Resolution == "" {
			t.Fatalf("%s: a listed failure has no name, code or resolution: %+v", label, failure)
		}
	}
	if len(run.Failures) < run.DistinctFailedCommands && run.FailuresNote == "" {
		t.Fatalf("%s: the record lists fewer failures than it counted but does not say why", label)
	}
	// The ambiguities are the product's own wording, so they must be quoted.
	if len(run.Ambiguities) < 3 {
		t.Fatalf("%s: the session states %d ambiguity(ies); the runs reported more", label, len(run.Ambiguities))
	}
	for _, ambiguity := range run.Ambiguities {
		if len(ambiguity.Step) == 0 || string(ambiguity.Step) == "null" || ambiguity.Quote == "" || ambiguity.Question == "" {
			t.Fatalf("%s: an ambiguity has no step, quote or question: %+v", label, ambiguity)
		}
	}
	if len(run.Evidence) == 0 {
		t.Fatalf("%s: the session record states no evidence", label)
	}
}
