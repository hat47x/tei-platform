package beargame_test

import (
	"math/big"
	"path/filepath"
	"testing"

	"tei/internal/semantic/validationeval"
	gamedomain "tei/research/tei-game-domain-probe-2026-12/gamedomain"
	beargame "tei/research/tei-game-domain-probe-2026-12/godot/gamedomain"
)

// GAME-06 closes a gap an independent review found: the third case declared two
// rules but never evaluated them. The checks in godot.go are Go functions; a
// declaration that decides nothing is not evidence that TEI can decide.
//
// These tests read the real data through the probe's own reader, turn each
// record into a record of the declared Data, and ask the declared rule through
// the product evaluator. The expectations are written from the data files.

func loadBearWorkspace(t *testing.T) gamedomain.Workspace {
	t.Helper()
	loaded, err := gamedomain.LoadWorkspace(filepath.Join("..", "workspace"))
	if err != nil {
		t.Fatalf("the Godot probe Workspace did not load: %v", err)
	}
	return loaded
}

// Every observation in the real stream states a step number of 0 or more, so
// the declared rule answers satisfied for each. The runner's own data never
// holds a negative step, which is why a fixture with one is built below rather
// than taken from the real stream.
func TestTheDeclaredStepRuleDecidesTheRealObservations(t *testing.T) {
	loaded := loadBearWorkspace(t)
	if _, ok := loaded.Rule("bear.step_observation.step_non_negative"); !ok {
		t.Fatal("the workspace does not declare bear.step_observation.step_non_negative")
	}
	observations, err := beargame.DecodeObservations(readFixture(t, "bot_conformance_observations.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(observations) != 2 {
		t.Fatalf("the stream holds %d observations, want 2", len(observations))
	}
	for _, observation := range observations {
		record := gamedomain.Record{
			Data:   "bear.step_observation",
			Values: map[string]*big.Rat{"bear.step_observation.step": big.NewRat(observation.Step, 1)},
		}
		decision, err := loaded.Decide("bear.step_observation.step_non_negative", record, "tei.number.non-negative")
		if err != nil {
			t.Fatalf("step %d: %v", observation.Step, err)
		}
		if decision.Result != validationeval.ResultSatisfied {
			t.Fatalf("step %d answered %s; the data states 0 and 1", observation.Step, decision.Result)
		}
	}
}

// A negative step is refuted by the rule. The value is written here, not read
// from the game, and the test says so: it shows the rule can reject, which the
// real data (all non-negative) cannot show.
func TestTheDeclaredStepRuleRefutesANegativeStepWrittenByTheTest(t *testing.T) {
	loaded := loadBearWorkspace(t)
	record := gamedomain.Record{
		Data:   "bear.step_observation",
		Values: map[string]*big.Rat{"bear.step_observation.step": big.NewRat(-1, 1)},
	}
	decision, err := loaded.Decide("bear.step_observation.step_non_negative", record, "tei.number.non-negative")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Result != validationeval.ResultNotSatisfied {
		t.Fatalf("step -1 answered %s, want not-satisfied", decision.Result)
	}
}

// The real observations both stop with "outcome", which is the value the
// declared rule names, so the rule holds for both.
func TestTheDeclaredStopReasonRuleDecidesTheRealObservations(t *testing.T) {
	loaded := loadBearWorkspace(t)
	observations, err := beargame.DecodeObservations(readFixture(t, "bot_conformance_observations.jsonl"))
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
		if decision.Result != validationeval.ResultSatisfied {
			t.Fatalf("step %d answered %s; the data states \"outcome\"", observation.Step, decision.Result)
		}
	}
}

// A recorded reason that is not "outcome" is refuted by this rule. That is what
// the rule says, and it is not the same as "the reason is invalid": the other
// three values the scheduler accepts are legitimate. This test states the
// difference so a reader does not read the rule as a validity check.
func TestTheStopReasonRuleRefutesTheOtherRecordedReasons(t *testing.T) {
	loaded := loadBearWorkspace(t)
	for _, reason := range []string{"requested", "error", "event"} {
		text := reason
		record := gamedomain.Record{
			Data:    "bear.step_observation",
			TextVal: map[string]*string{"bear.step_observation.stop_reason": &text},
		}
		decision, err := loaded.Decide("bear.step_observation.stop_reason_is_outcome", record, "tei.text.same-as")
		if err != nil {
			t.Fatalf("%s: %v", reason, err)
		}
		if decision.Result != validationeval.ResultNotSatisfied {
			t.Fatalf("%q answered %s; the rule names only \"outcome\"", reason, decision.Result)
		}
	}
}

// A record whose stop reason nobody read is undecided, not refuted.
func TestAnUnreadStopReasonIsUndecided(t *testing.T) {
	loaded := loadBearWorkspace(t)
	record := gamedomain.Record{Data: "bear.step_observation"}
	decision, err := loaded.Decide("bear.step_observation.stop_reason_is_outcome", record, "tei.text.same-as")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Decided() {
		t.Fatalf("an unread value was decided %s", decision.Result)
	}
	if decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNotFetched {
		t.Fatalf("undecided=%+v, want value-not-fetched", decision.Undecided)
	}
}
