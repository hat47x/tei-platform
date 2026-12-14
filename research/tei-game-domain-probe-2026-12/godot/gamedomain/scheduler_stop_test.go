package beargame_test

import (
	"testing"

	beargame "tei/research/tei-game-domain-probe-2026-12/godot/gamedomain"
)

// The scenario path reaches two of the scheduler's four stop reasons: "outcome"
// and "event". The other two are not reachable through a scenario, because no
// scenario asks the scheduler to cancel or to advance with nothing pending.
//
// These two runs come from driving BotStepScheduler directly, in the way the
// game's own scheduler runner does (tests/bot_step_scheduler_runner.gd):
//
//	-- --scheduler-case=requested   # enqueue, then cancel()
//	-- --scheduler-case=error       # advance() with no pending step
//
// They complete the set: the probe now has data for all four values.
var schedulerRuns = map[string]struct {
	file       string
	digest     string
	stopReason string
}{
	"requested": {
		"godot-run-scheduler-requested.jsonl",
		"e25e74bb69a851626e72c82bbdac49e06070bcc1f4e16b3a4b26094038ab1eae",
		"requested",
	},
	"error": {
		"godot-run-scheduler-error.jsonl",
		"32ee5d1bd169ed810c117952a51a40276ff0c49bc02f85e5eb34528456870823",
		"error",
	},
}

func TestEachSchedulerRunMatchesItsDigest(t *testing.T) {
	for name, run := range schedulerRuns {
		if got := digest(readFixture(t, run.file)); got != run.digest {
			t.Fatalf("%s digest=%s, the record states %s; the file changed", name, got, run.digest)
		}
	}
}

// A cancel before any advance runs no ticks and reports "requested". An advance
// with nothing pending runs no ticks and reports "error". Both are the
// scheduler's own answers, not values the probe chose.
func TestTheSchedulerRunsStateWhatTheSchedulerAnswers(t *testing.T) {
	for name, run := range schedulerRuns {
		observations, err := beargame.DecodeObservations(readFixture(t, run.file))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(observations) != 1 {
			t.Fatalf("%s holds %d observations, want 1", name, len(observations))
		}
		observation := observations[0]
		if observation.StopReason != run.stopReason {
			t.Fatalf("%s stop_reason=%q, want %q", name, observation.StopReason, run.stopReason)
		}
		if observation.Ticks != 0 {
			t.Fatalf("%s ticks=%d; neither case advances the world", name, observation.Ticks)
		}
	}
}

// All four stop reasons the scheduler accepts now appear in data the probe holds.
// The record and the data meet: the probe reports no unrecorded reason.
func TestTheProbeNowCoversAllFourStopReasons(t *testing.T) {
	covered := map[string]bool{}
	for _, run := range schedulerRuns {
		covered[run.stopReason] = true
	}
	// outcome: the four file-based scenario runs.
	for name := range engineRuns {
		observations, err := beargame.DecodeObservations(readFixture(t, engineRuns[name].file))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, observation := range observations {
			covered[observation.StopReason] = true
		}
	}
	// event: the event-stop run.
	eventObservations, err := beargame.DecodeObservations(readFixture(t, eventStopRun.file))
	if err != nil {
		t.Fatal(err)
	}
	for _, observation := range eventObservations {
		covered[observation.StopReason] = true
	}

	if len(covered) != len(beargame.StopReasons) {
		t.Fatalf("the probe covers %d stop reasons %v; the scheduler accepts %d %v",
			len(covered), covered, len(beargame.StopReasons), beargame.StopReasons)
	}
	for _, reason := range beargame.StopReasons {
		if !covered[reason] {
			t.Fatalf("the probe has no data for stop reason %q; covered=%v", reason, covered)
		}
	}
}

// The declared rule names only "outcome". For the three other reasons it answers
// not-satisfied, which is correct for the question it asks and is not a judgement
// that those runs are wrong. This test fixes that reading for every reason.
func TestTheOutcomeRuleRefutesEveryNonOutcomeReason(t *testing.T) {
	loaded := loadBearWorkspace(t)
	for _, reason := range []string{"requested", "event", "error"} {
		text := reason
		record := recordWithStopReason(text)
		decision, err := loaded.Decide("bear.step_observation.stop_reason_is_outcome", record, "tei.text.same-as")
		if err != nil {
			t.Fatalf("%s: %v", reason, err)
		}
		if decision.Result != "not-satisfied" {
			t.Fatalf("%q answered %s; the rule names only \"outcome\"", reason, decision.Result)
		}
	}
	// And it holds for the reason it names.
	record := recordWithStopReason("outcome")
	decision, err := loaded.Decide("bear.step_observation.stop_reason_is_outcome", record, "tei.text.same-as")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Result != "satisfied" {
		t.Fatalf("outcome answered %s", decision.Result)
	}
}

// The scheduler runs state a source field the scenario runs do not. That field is
// this tool's own marker, and it is recorded so a reader can tell which path
// produced a record rather than having to infer it from the shape.
func TestTheSchedulerRunsMarkTheirSource(t *testing.T) {
	for name, run := range schedulerRuns {
		raw := readFixture(t, run.file)
		var record map[string]any
		if err := jsonUnmarshal(raw, &record); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		source, ok := record["source"].(string)
		if !ok || source != "tei_step_observation_runner/scheduler" {
			t.Fatalf("%s source=%v, want the scheduler marker", name, record["source"])
		}
	}
}
