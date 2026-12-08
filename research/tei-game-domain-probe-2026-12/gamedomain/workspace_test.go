package gamedomain_test

import (
	"math/big"
	"path/filepath"
	"testing"

	"tei/internal/semantic/validationeval"
	"tei/research/tei-game-domain-probe-2026-12/gamedomain"
)

// The Workspace is the one the probe ships. The test loads it with the product
// loader, so a declaration the product stops accepting stops this test too.
func loadWorkspace(t *testing.T) gamedomain.Workspace {
	t.Helper()
	loaded, err := gamedomain.LoadWorkspace(filepath.Join("..", "world", "workspace"))
	if err != nil {
		t.Fatalf("the probe Workspace did not load: %v", err)
	}
	return loaded
}

func rat(text string) *big.Rat {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic("not a decimal: " + text)
	}
	return value
}

// The workspace declares exactly the six rules the README names, in the order
// their files declare them. A rule that appears or disappears is visible here
// rather than only in the findings.
func TestWorkspaceDeclaresTheSixRules(t *testing.T) {
	loaded := loadWorkspace(t)
	want := []string{
		"game.actor_state.stamina_in_range",
		"game.actor_state.stamina_present",
		"game.actor_transition.mode_actually_changed",
		"game.run.events.all_have_amount",
		"game.world_event.damage_within_health",
		"game.world_event.kind_is_gust",
	}
	got := loaded.RuleIDs()
	if len(got) != len(want) {
		t.Fatalf("rules=%v, want %d", got, len(want))
	}
	for i, id := range want {
		if string(got[i]) != id {
			t.Fatalf("rule[%d]=%s, want %s", i, got[i], id)
		}
	}
	if !loaded.DataExists("game.actor_state") || !loaded.DataExists("game.world_event") {
		t.Fatal("the workspace does not declare the Data the fixture rows claim to be records of")
	}
	if loaded.DataExists("game.no_such_data") {
		t.Fatal("a Data the workspace does not declare was reported as present")
	}
}

// The declared rule reads the same interval the rule markdown writes: 0 and 100
// are inside, 101 is not, and a value below 0 is not. The four answers are the
// product evaluator's, so this is the product's interval and not the probe's.
func TestTheDeclaredRuleDecidesTheInterval(t *testing.T) {
	loaded := loadWorkspace(t)
	for _, tc := range []struct {
		stamina string
		want    validationeval.Result
	}{
		{"0", validationeval.ResultSatisfied},
		{"50", validationeval.ResultSatisfied},
		{"100", validationeval.ResultSatisfied},
		{"101", validationeval.ResultNotSatisfied},
		{"-1", validationeval.ResultNotSatisfied},
	} {
		decision, err := loaded.Decide("game.actor_state.stamina_in_range",
			gamedomain.Record{
				Data:   "game.actor_state",
				Values: map[string]*big.Rat{"game.actor_state.stamina": rat(tc.stamina)},
			}, "tei.number.within")
		if err != nil {
			t.Fatalf("stamina %s: %v", tc.stamina, err)
		}
		if decision.Result != tc.want {
			t.Fatalf("stamina %s: result=%s, want %s", tc.stamina, decision.Result, tc.want)
		}
	}
}

// A record that holds no stamina value is not a stamina of zero. The interval
// rule cannot read the value it needs, so it is undecided with the reason that
// says so; the presence rule answers the question the interval rule cannot.
func TestAbsenceIsUndecidedForTheValueRuleAndDecidedForThePresenceRule(t *testing.T) {
	loaded := loadWorkspace(t)
	absent := gamedomain.Record{
		Data:   "game.actor_state",
		Values: map[string]*big.Rat{"game.actor_state.stamina": nil},
	}
	valueRule, err := loaded.Decide("game.actor_state.stamina_in_range", absent, "tei.number.within")
	if err != nil {
		t.Fatalf("the value rule did not answer about an absent value: %v", err)
	}
	if valueRule.Decided() {
		t.Fatalf("the value rule decided %s about a value the record does not hold", valueRule.Result)
	}
	if valueRule.Undecided == nil || valueRule.Undecided.Reason != validationeval.UndecidedValueNull {
		t.Fatalf("undecided=%+v, want the reason value-null", valueRule.Undecided)
	}
	presenceRule, err := loaded.Decide("game.actor_state.stamina_present", absent, "tei.presence.is-present")
	if err != nil {
		t.Fatalf("the presence rule did not answer: %v", err)
	}
	if presenceRule.Result != validationeval.ResultNotSatisfied {
		t.Fatalf("presence rule=%s, want not-satisfied for a record that holds no value", presenceRule.Result)
	}
}

// A rule names one operator and one implementation decides it. Naming the other
// shipped implementation is an error, not another answer, so a Workspace cannot
// silently change meaning by selecting a different implementation.
func TestNamingTheWrongImplementationIsAnError(t *testing.T) {
	loaded := loadWorkspace(t)
	record := gamedomain.Record{
		Data:   "game.actor_state",
		Values: map[string]*big.Rat{"game.actor_state.stamina": rat("50")},
	}
	for _, implementation := range []string{"tei.number.non-negative", "tei.number.at-most", "tei.not.shipped"} {
		if _, err := loaded.Decide("game.actor_state.stamina_in_range", record, implementation); err == nil {
			t.Fatalf("implementation %s was accepted for game.actor_state.stamina_in_range", implementation)
		}
	}
	if _, err := loaded.Decide("game.actor_state.stamina_in_range", record, ""); err == nil {
		t.Fatal("a rule whose operator has no named implementation was decided anyway")
	}
}

// A rule the workspace does not declare is refused by name.
func TestUnknownRuleIsRefused(t *testing.T) {
	loaded := loadWorkspace(t)
	if _, err := loaded.Decide("game.actor_state.not_a_rule", gamedomain.Record{}, "tei.number.within"); err == nil {
		t.Fatal("an undeclared rule was decided")
	}
}

// A record that claims to be one the workspace does not declare is refused
// before any rule reads it.
func TestRecordOfAnUndeclaredDataIsRefused(t *testing.T) {
	loaded := loadWorkspace(t)
	record := gamedomain.Record{
		Data:   "game.no_such_data",
		Values: map[string]*big.Rat{"game.actor_state.stamina": rat("50")},
	}
	if _, err := loaded.Decide("game.actor_state.stamina_in_range", record, "tei.number.within"); err == nil {
		t.Fatal("a record of an undeclared Data was accepted")
	}
}

// A value nobody read is not a record without a value: the difference is the
// one the product's reading states exist to keep, and the probe keeps it.
func TestNotFetchedIsNotTheSameAsNull(t *testing.T) {
	loaded := loadWorkspace(t)
	notRead := gamedomain.Record{Data: "game.actor_state", Values: map[string]*big.Rat{}}
	decision, err := loaded.Decide("game.actor_state.stamina_in_range", notRead, "tei.number.within")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Decided() {
		t.Fatalf("a rule decided %s from a value nobody read", decision.Result)
	}
	if decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNotFetched {
		t.Fatalf("undecided=%+v, want the reason value-not-fetched", decision.Undecided)
	}
}
