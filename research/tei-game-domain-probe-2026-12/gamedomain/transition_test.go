package gamedomain_test

import (
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/semantic/validationeval"
	"tei/research/tei-game-domain-probe-2026-12/gamedomain"
)

// Transition is one recorded move of one actor between two ticks, as the test
// fixture states it. It is a test-side shape: the probe's declared Data is the
// one the Workspace holds, and this is only how the fixture is written.
type Transition struct {
	TransitionID string `json:"transitionId"`
	ActorID      string `json:"actorId"`
	FromTick     int64  `json:"fromTick"`
	ToTick       int64  `json:"toTick"`
	FromMode     string `json:"fromMode"`
	ToMode       string `json:"toMode"`
}

func readTransitions(t *testing.T) []Transition {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "transitions.json"))
	if err != nil {
		t.Fatalf("transition fixture: %v", err)
	}
	var transitions []Transition
	if err := json.Unmarshal(raw, &transitions); err != nil {
		t.Fatalf("transition fixture is not JSON: %v", err)
	}
	return transitions
}

// The fixture states four transitions. Three claim a mode change and one does
// not: tr-003 stays in idle. The declared rule answers not-satisfied for
// exactly that one, because a record that claims a change and reports the same
// mode on both ends contradicts itself.
func TestTheDeclaredRuleDecidesWhetherAModeChangeHappened(t *testing.T) {
	loaded := loadWorkspace(t)
	transitions := readTransitions(t)
	if len(transitions) != 4 {
		t.Fatalf("the fixture states four transitions, read %d", len(transitions))
	}
	var notSatisfied []string
	var satisfied []string
	for _, transition := range transitions {
		from := transition.FromMode
		to := transition.ToMode
		record := gamedomain.Record{
			Data: "game.actor_transition",
			TextVal: map[string]*string{
				"game.actor_transition.from_mode": &from,
				"game.actor_transition.to_mode":   &to,
			},
		}
		decision, err := loaded.Decide("game.actor_transition.mode_actually_changed", record, "tei.any.different-from")
		if err != nil {
			t.Fatalf("%s: %v", transition.TransitionID, err)
		}
		switch decision.Result {
		case validationeval.ResultSatisfied:
			satisfied = append(satisfied, transition.TransitionID)
		case validationeval.ResultNotSatisfied:
			notSatisfied = append(notSatisfied, transition.TransitionID)
		default:
			t.Fatalf("%s: the rule did not decide: %+v", transition.TransitionID, decision.Undecided)
		}
	}
	if len(satisfied) != 3 || len(notSatisfied) != 1 || notSatisfied[0] != "tr-003" {
		t.Fatalf("satisfied=%v not-satisfied=%v; the fixture states tr-003 as the only unchanged mode pair",
			satisfied, notSatisfied)
	}
}

// Three pairs are compared: numbers with numbers, texts with texts, and a
// number against a text.
//
// The first two are satisfied, so the rule works on either kind of value. The
// third pairs a value read as a number with a value read as a text. The
// evaluator's `any` contract says a number and a text are different values, so
// the rule is satisfied there too; what would be wrong is reading them as the
// same value by comparing their spellings.
func TestAnAnyInputKeepsTheTypeItWasReadAs(t *testing.T) {
	loaded := loadWorkspace(t)
	one := "1"
	two := "2"
	numberRecord := gamedomain.Record{
		Data:   "game.actor_transition",
		Values: map[string]*big.Rat{"game.actor_transition.from_mode": big.NewRat(1, 1), "game.actor_transition.to_mode": big.NewRat(2, 1)},
	}
	decision, err := loaded.Decide("game.actor_transition.mode_actually_changed", numberRecord, "tei.any.different-from")
	if err != nil {
		t.Fatalf("the rule refused a numeric pair: %v", err)
	}
	if decision.Result != validationeval.ResultSatisfied {
		t.Fatalf("1 vs 2 answered %s, want satisfied", decision.Result)
	}
	textRecord := gamedomain.Record{
		Data:    "game.actor_transition",
		TextVal: map[string]*string{"game.actor_transition.from_mode": &one, "game.actor_transition.to_mode": &two},
	}
	decision, err = loaded.Decide("game.actor_transition.mode_actually_changed", textRecord, "tei.any.different-from")
	if err != nil {
		t.Fatalf("the rule refused a text pair: %v", err)
	}
	if decision.Result != validationeval.ResultSatisfied {
		t.Fatalf(`"1" vs "2" answered %s, want satisfied`, decision.Result)
	}
	// The third pair is 1 (read as a number) against "1" (read as a text). A
	// reader that compared spellings would call them the same value and answer
	// not-satisfied; the `any` contract says they are different values.
	oneText := "1"
	mixedRecord := gamedomain.Record{
		Data:    "game.actor_transition",
		Values:  map[string]*big.Rat{"game.actor_transition.from_mode": big.NewRat(1, 1)},
		TextVal: map[string]*string{"game.actor_transition.to_mode": &oneText},
	}
	decision, err = loaded.Decide("game.actor_transition.mode_actually_changed", mixedRecord, "tei.any.different-from")
	if err != nil {
		t.Fatalf("the rule refused a mixed pair: %v", err)
	}
	if decision.Result != validationeval.ResultSatisfied {
		t.Fatalf(`1 vs "1" answered %s; a number and a text are different values, not one value spelled twice`, decision.Result)
	}
}

// A transition record whose modes nobody read is undecided, not satisfied. A
// missing reading is the state the evaluator refuses to invent a value for.
func TestAnUnreadModePairIsUndecided(t *testing.T) {
	loaded := loadWorkspace(t)
	record := gamedomain.Record{Data: "game.actor_transition"}
	decision, err := loaded.Decide("game.actor_transition.mode_actually_changed", record, "tei.any.different-from")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Decided() {
		t.Fatalf("an unread mode pair was decided %s", decision.Result)
	}
	if decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNotFetched {
		t.Fatalf("undecided=%+v, want value-not-fetched", decision.Undecided)
	}
}

// The fixture also states a transition whose ticks run backwards (tr-004:
// 90 -> 60). TEI cannot express "the from tick is not after the to tick" for an
// integer tick: the product refuses `not-after` on anything but calendar dates.
// The probe reports the ordering itself and says it is not a rule decision.
func TestTickOrderingIsReportedByTheProbeBecauseTheDslCannotDecideIt(t *testing.T) {
	loaded := loadWorkspace(t)
	if _, ok := loaded.Rule("game.actor_transition.ticks_ordered"); ok {
		t.Fatal("a tick-ordering rule was declared; the DSL refuses not-after on integer ticks")
	}
	transitions := readTransitions(t)
	var backwards []string
	for _, transition := range transitions {
		if transition.FromTick > transition.ToTick {
			backwards = append(backwards, transition.TransitionID)
		}
	}
	if len(backwards) != 1 || backwards[0] != "tr-004" {
		t.Fatalf("backwards=%v; the fixture states tr-004 only", backwards)
	}
}
