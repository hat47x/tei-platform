package beargame_test

import (
	"math/big"
	"testing"

	gamedomain "tei/research/tei-game-domain-probe-2026-12/gamedomain"
	beargame "tei/research/tei-game-domain-probe-2026-12/godot/gamedomain"
)

// godot-run-observations.jsonl is the first data in this probe that a real
// engine produced. It was written by running
//
//	godot --headless --path <vs-bear-simulator> \
//	  --script res://tests/tei_step_observation_runner.gd \
//	  -- --scenario=res://tests/fixtures/bot_scenario_conformance.json --out=<file>
//
// with Godot 4.7.2.stable.official.ed1daf0bf. The runner is a read-only
// observation tool added to that repository for this probe; it changes no
// product behaviour.
//
// This is different from the four transcribed fixtures. Those are files the game
// already had; this one is a run. The distinction is kept in the tests: a
// transcribed file can go stale against upstream, a run is a single observation
// that was true once.
var godotRunDigest = "90537b11df0eb59aa62dc77a5885d7c4b7359942c6ec2ad7b52ebff054020ad0"

// The run states two steps, 0 and 1, of 30 ticks each, both stopping with
// "outcome". The positions are the real physics result of the conformance
// scenario, not values this test chose.
func TestTheEngineRunStatesWhatTheTestExpects(t *testing.T) {
	if got := digest(readFixture(t, "godot-run-observations.jsonl")); got != godotRunDigest {
		t.Fatalf("the engine run digest=%s, the record states %s; the file changed", got, godotRunDigest)
	}
	observations, err := beargame.DecodeObservations(readFixture(t, "godot-run-observations.jsonl"))
	if err != nil {
		t.Fatalf("the engine run is not readable as observations: %v", err)
	}
	if len(observations) != 2 {
		t.Fatalf("the run holds %d observations, want 2", len(observations))
	}
	want := []struct {
		step, startTick, ticks int64
		stopReason             string
	}{
		{0, 0, 30, "outcome"},
		{1, 30, 30, "outcome"},
	}
	for i, w := range want {
		got := observations[i]
		if got.Step != w.step || got.StartTick != w.startTick || got.Ticks != w.ticks || got.StopReason != w.stopReason {
			t.Fatalf("observation %d = %+v, want step=%d start=%d ticks=%d reason=%s",
				i, got, w.step, w.startTick, w.ticks, w.stopReason)
		}
		if len(got.Position) != 3 {
			t.Fatalf("observation %d position=%v, the runner states a triple", i, got.Position)
		}
	}
}

// The real run's stop reasons are ones the scheduler accepts, so the declared
// rule answers satisfied for both steps. This is the first time a rule decides
// data a real engine produced.
func TestTheDeclaredRuleDecidesTheEngineRun(t *testing.T) {
	loaded := loadBearWorkspace(t)
	observations, err := beargame.DecodeObservations(readFixture(t, "godot-run-observations.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, observation := range observations {
		reason := observation.StopReason
		record := gamedomain.Record{
			Data:    "bear.step_observation",
			TextVal: map[string]*string{"bear.step_observation.stop_reason": &reason},
		}
		decision, err := loaded.Decide("bear.step_observation.stop_reason_is_outcome", record, "tei.text.same-as")
		if err != nil {
			t.Fatalf("step %d: %v", observation.Step, err)
		}
		if decision.Result != "satisfied" {
			t.Fatalf("step %d answered %s for reason %q", observation.Step, decision.Result, reason)
		}
		stepRecord := gamedomain.Record{
			Data:   "bear.step_observation",
			Values: map[string]*big.Rat{"bear.step_observation.step": big.NewRat(observation.Step, 1)},
		}
		stepDecision, err := loaded.Decide("bear.step_observation.step_non_negative", stepRecord, "tei.number.non-negative")
		if err != nil {
			t.Fatalf("step %d: %v", observation.Step, err)
		}
		if stepDecision.Result != "satisfied" {
			t.Fatalf("step %d answered %s for the step number", observation.Step, stepDecision.Result)
		}
	}
}
