package beargame_test

import (
	"math/big"
	"testing"

	gamedomain "tei/research/tei-game-domain-probe-2026-12/gamedomain"
	beargame "tei/research/tei-game-domain-probe-2026-12/godot/gamedomain"
)

// These four files are the first data in this probe that a real engine produced.
// Each was written by running
//
//	godot --headless --path <vs-bear-simulator> \
//	  --script res://tests/tei_step_observation_runner.gd \
//	  -- --scenario=res://tests/fixtures/<scenario> --out=<file>
//
// with Godot 4.7.2.stable.official.ed1daf0bf. The runner is a read-only
// observation tool added to that repository for this probe.
//
// A run is not a corpus. These four are single observations that were true when
// they were taken. The digests fix their bytes so a change is visible; they do
// not make the runs representative.
var engineRuns = map[string]struct {
	file   string
	digest string
	// ticks are the per-step tick counts the scenario states.
	ticks []int64
}{
	"smoke":       {"godot-run-smoke.jsonl", "1fa95d68b40db69514c67a1931bb329924fdd6e3b1b1583d031cd9fb9e03126d", []int64{20, 15}},
	"timeline":    {"godot-run-timeline.jsonl", "668845996d762a502a336c13b04132e1f898813dd1f20df97768a18f2bf2291b", []int64{30, 30}},
	"conformance": {"godot-run-conformance.jsonl", "90537b11df0eb59aa62dc77a5885d7c4b7359942c6ec2ad7b52ebff054020ad0", []int64{30, 30}},
	"external":    {"godot-run-external.jsonl", "668845996d762a502a336c13b04132e1f898813dd1f20df97768a18f2bf2291b", []int64{30, 30}},
}

// Each run is the run that was recorded.
func TestEachEngineRunMatchesItsDigest(t *testing.T) {
	if len(engineRuns) != 4 {
		t.Fatalf("the record names %d runs, the probe stores 4", len(engineRuns))
	}
	for name, run := range engineRuns {
		if got := digest(readFixture(t, run.file)); got != run.digest {
			t.Fatalf("%s digest=%s, the record states %s; the file changed", name, got, run.digest)
		}
	}
}

// Every run states two steps, both stopping with "outcome", and the tick counts
// are the ones the scenarios ask for. The conformance and external scenarios
// both run 30+30; the smoke scenario runs 20+15 because its host steps say so,
// and the timeline scenario 30+30.
func TestEveryEngineRunStatesWhatTheTestExpects(t *testing.T) {
	for name, run := range engineRuns {
		observations, err := beargame.DecodeObservations(readFixture(t, run.file))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(observations) != len(run.ticks) {
			t.Fatalf("%s holds %d observations, the scenario states %d steps", name, len(observations), len(run.ticks))
		}
		for i, observation := range observations {
			if observation.Step != int64(i) {
				t.Fatalf("%s observation %d states step %d", name, i, observation.Step)
			}
			if observation.Ticks != run.ticks[i] {
				t.Fatalf("%s step %d ticks=%d, the scenario states %d", name, i, observation.Ticks, run.ticks[i])
			}
			if observation.StopReason != "outcome" {
				t.Fatalf("%s step %d stop_reason=%q, want outcome", name, i, observation.StopReason)
			}
			if len(observation.Position) != 3 {
				t.Fatalf("%s step %d position=%v, the runner states a triple", name, i, observation.Position)
			}
		}
	}
}

// The timeline and external runs hash the same because they run the same
// schedules for the same number of ticks. This is evidence that a run is
// reproducible, not that the two scenarios are the same: they differ in how the
// host is driven, and the probe states that difference rather than hiding it.
func TestTwoRunsOfTheSameSchedulesProduceTheSameBytes(t *testing.T) {
	timeline := digest(readFixture(t, engineRuns["timeline"].file))
	external := digest(readFixture(t, engineRuns["external"].file))
	if timeline != external {
		t.Fatalf("the timeline and external runs differ (%s vs %s); the probe's note that they run the same schedules is now wrong",
			timeline, external)
	}
}

// The declared rules decide every run: each step number is non-negative and each
// stop reason is "outcome". This is the probe's first rule decision over data a
// real engine produced.
func TestTheDeclaredRulesDecideEveryEngineRun(t *testing.T) {
	loaded := loadBearWorkspace(t)
	for name, run := range engineRuns {
		observations, err := beargame.DecodeObservations(readFixture(t, run.file))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, observation := range observations {
			reason := observation.StopReason
			stopRecord := gamedomain.Record{
				Data:    "bear.step_observation",
				TextVal: map[string]*string{"bear.step_observation.stop_reason": &reason},
			}
			decision, err := loaded.Decide("bear.step_observation.stop_reason_is_outcome", stopRecord, "tei.text.same-as")
			if err != nil {
				t.Fatalf("%s step %d: %v", name, observation.Step, err)
			}
			if decision.Result != "satisfied" {
				t.Fatalf("%s step %d answered %s for reason %q", name, observation.Step, decision.Result, reason)
			}
			stepRecord := gamedomain.Record{
				Data:   "bear.step_observation",
				Values: map[string]*big.Rat{"bear.step_observation.step": big.NewRat(observation.Step, 1)},
			}
			stepDecision, err := loaded.Decide("bear.step_observation.step_non_negative", stepRecord, "tei.number.non-negative")
			if err != nil {
				t.Fatalf("%s step %d: %v", name, observation.Step, err)
			}
			if stepDecision.Result != "satisfied" {
				t.Fatalf("%s step %d answered %s for the step number", name, observation.Step, stepDecision.Result)
			}
		}
	}
}
