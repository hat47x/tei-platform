package beargame_test

import (
	"math/big"
	"testing"

	gamedomain "tei/research/tei-game-domain-probe-2026-12/gamedomain"
	beargame "tei/research/tei-game-domain-probe-2026-12/godot/gamedomain"
)

// This is the first run in the probe whose step did not stop with "outcome".
// The game's own event-stop case (tests/bot_cli_host_runner.gd:161) drops the
// actor until a stop_when condition holds, and the scheduler then reports
// stop_reason "event" with fewer ticks than the step's budget.
//
// The scenario is stated in the observation runner rather than read from a
// fixture file, because the game does not ship it as one; its values are copied
// from that test.
var eventStopRun = struct {
	file   string
	digest string
	ticks  int64
}{
	"godot-run-event-stop.jsonl",
	"7b0d22c6a8306765b870312834bf16630007a420c5a9de48c08e94f48b3a7177",
	19,
}

func TestTheEventStopRunMatchesItsDigest(t *testing.T) {
	if got := digest(readFixture(t, eventStopRun.file)); got != eventStopRun.digest {
		t.Fatalf("digest=%s, the record states %s; the file changed", got, eventStopRun.digest)
	}
}

// The run states one step that stopped with "event" after 19 ticks, before its
// 60-tick budget. Both facts are the game's own assertions, not the probe's
// choice: a run that used the whole budget would not have been stopped by an
// event.
func TestTheEventStopRunStatesWhatTheGameAsserts(t *testing.T) {
	observations, err := beargame.DecodeObservations(readFixture(t, eventStopRun.file))
	if err != nil {
		t.Fatal(err)
	}
	if len(observations) != 1 {
		t.Fatalf("the run holds %d observations, the game states one", len(observations))
	}
	observation := observations[0]
	if observation.Step != 0 {
		t.Fatalf("step=%d, want 0", observation.Step)
	}
	if observation.StopReason != "event" {
		t.Fatalf("stop_reason=%q, want event", observation.StopReason)
	}
	if observation.Ticks != eventStopRun.ticks {
		t.Fatalf("ticks=%d, want %d", observation.Ticks, eventStopRun.ticks)
	}
	if observation.Ticks >= 60 {
		t.Fatalf("ticks=%d; a run stopped by an event stops before its budget", observation.Ticks)
	}
	if len(observation.Position) != 3 {
		t.Fatalf("position=%v, the runner states a triple", observation.Position)
	}
}

// The declared rule names only "outcome", so it answers not-satisfied for this
// run. That is the correct answer to the question the rule asks, and it is NOT
// a statement that the run is wrong: "event" is one of the four reasons the
// scheduler accepts. This test states the difference, because a reader could
// otherwise read the rule as a validity check.
func TestTheOutcomeRuleRefutesTheEventOnlyRun(t *testing.T) {
	loaded := loadBearWorkspace(t)
	observations, err := beargame.DecodeObservations(readFixture(t, eventStopRun.file))
	if err != nil {
		t.Fatal(err)
	}
	reason := observations[0].StopReason
	record := gamedomain.Record{
		Data:    "bear.step_observation",
		TextVal: map[string]*string{"bear.step_observation.stop_reason": &reason},
	}
	decision, err := loaded.Decide("bear.step_observation.stop_reason_is_outcome", record, "tei.text.same-as")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Result != "not-satisfied" {
		t.Fatalf("the rule answered %s for %q; it names only \"outcome\"", decision.Result, reason)
	}

	// The step number is still non-negative, so the other rule holds.
	stepRecord := gamedomain.Record{
		Data:   "bear.step_observation",
		Values: map[string]*big.Rat{"bear.step_observation.step": big.NewRat(observations[0].Step, 1)},
	}
	stepDecision, err := loaded.Decide("bear.step_observation.step_non_negative", stepRecord, "tei.number.non-negative")
	if err != nil {
		t.Fatal(err)
	}
	if stepDecision.Result != "satisfied" {
		t.Fatalf("step_non_negative answered %s for step %d", stepDecision.Result, observations[0].Step)
	}
}

// Every stop reason the game produces in the probe's runs is one the scheduler
// accepts, so the recorded-set check reports nothing. The set now has data for
// two of its four values: "outcome" and "event".
func TestTheEngineRunsCoverTwoRecordedStopReasons(t *testing.T) {
	reasons := map[string]bool{}
	for name := range engineRuns {
		observations, err := beargame.DecodeObservations(readFixture(t, engineRuns[name].file))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if findings := beargame.CheckStopReasons(observations); len(findings) != 0 {
			t.Fatalf("%s: findings=%+v, want none", name, findings)
		}
		for _, observation := range observations {
			reasons[observation.StopReason] = true
		}
	}
	eventObservations, err := beargame.DecodeObservations(readFixture(t, eventStopRun.file))
	if err != nil {
		t.Fatal(err)
	}
	if findings := beargame.CheckStopReasons(eventObservations); len(findings) != 0 {
		t.Fatalf("event stop: findings=%+v, want none", findings)
	}
	reasons[eventObservations[0].StopReason] = true

	if !reasons["outcome"] || !reasons["event"] {
		t.Fatalf("reasons=%v, the runs cover outcome and event", reasons)
	}
	if len(reasons) != 2 {
		t.Fatalf("reasons=%v, two values are covered", reasons)
	}
}
