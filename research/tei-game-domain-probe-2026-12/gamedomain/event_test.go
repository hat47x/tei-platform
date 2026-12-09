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

// EventRun is one recorded run of events, as the test fixture states it.
// amountNotExported marks an event whose amount the export did not state at
// all, which is a different state from an amount the export stated as absent.
type EventRun struct {
	RunID       string       `json:"runId"`
	Description string       `json:"description"`
	Events      []EventEntry `json:"events"`
}

// EventEntry is one event of the fixture. Amount is a pointer so a stated null
// and an unstated field stay apart.
type EventEntry struct {
	EventID           string   `json:"eventId"`
	Kind              string   `json:"kind"`
	Amount            *float64 `json:"amount"`
	AmountNotExported bool     `json:"amountNotExported"`
}

func readRuns(t *testing.T) []EventRun {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "runs.json"))
	if err != nil {
		t.Fatalf("run fixture: %v", err)
	}
	var runs []EventRun
	if err := json.Unmarshal(raw, &runs); err != nil {
		t.Fatalf("run fixture is not JSON: %v", err)
	}
	return runs
}

// runRecord turns one fixture run into a record of game.run whose events
// relation holds one record per event. An event whose amount the export did
// not state leaves the attribute out of the map; an event whose amount is
// stated as null puts a nil in the map. The two answer differently.
func runRecord(run EventRun) gamedomain.Record {
	rows := make([]gamedomain.Record, 0, len(run.Events))
	for _, event := range run.Events {
		row := gamedomain.Record{Data: "game.world_event", Values: map[string]*big.Rat{}}
		if !event.AmountNotExported {
			if event.Amount == nil {
				row.Values["game.world_event.amount"] = nil
			} else {
				row.Values["game.world_event.amount"] = new(big.Rat).SetFloat64(*event.Amount)
			}
		}
		rows = append(rows, row)
	}
	return gamedomain.Record{
		Data:      "game.run",
		Relations: map[string][]gamedomain.Record{"game.run.events": rows},
	}
}

// The fixture is read as written before any rule sees it. The amounts and the
// two kinds of absence are asserted here, so a fixture edit that quietly
// changed a run is caught even if the rule happens to answer the same way.
func TestTheRunFixtureSaysWhatTheTestAssumes(t *testing.T) {
	runs := readRuns(t)
	byID := map[string]EventRun{}
	for _, run := range runs {
		if _, seen := byID[run.RunID]; seen {
			t.Fatalf("run %s is stated twice", run.RunID)
		}
		byID[run.RunID] = run
	}
	for _, id := range []string{"run-001", "run-002", "run-003"} {
		if _, ok := byID[id]; !ok {
			t.Fatalf("the fixture does not state %s", id)
		}
	}
	// run-001: every event states an amount, and the amounts are 6, 25, 1.
	want001 := []string{"6", "25", "1"}
	if len(byID["run-001"].Events) != len(want001) {
		t.Fatalf("run-001 holds %d events, the expectation names %d", len(byID["run-001"].Events), len(want001))
	}
	for i, event := range byID["run-001"].Events {
		if event.Amount == nil || event.AmountNotExported {
			t.Fatalf("run-001 event %d states no amount", i)
		}
		if ratText(*event.Amount) != want001[i] {
			t.Fatalf("run-001 event %d amount=%s, want %s", i, ratText(*event.Amount), want001[i])
		}
	}
	// run-002: exactly one event states the amount as null, and it is the
	// second one.
	if len(byID["run-002"].Events) != 3 {
		t.Fatalf("run-002 holds %d events, want 3", len(byID["run-002"].Events))
	}
	nulls := 0
	for i, event := range byID["run-002"].Events {
		if event.Amount == nil && !event.AmountNotExported {
			nulls++
			if i != 1 {
				t.Fatalf("run-002's stated-but-absent amount is at event %d, want 1", i)
			}
		}
	}
	if nulls != 1 {
		t.Fatalf("run-002 states %d absent amounts, want 1", nulls)
	}
	// run-003: no event states an amount at all. This is the not-fetched case,
	// and it must stay distinct from the stated-null case above.
	for i, event := range byID["run-003"].Events {
		if !event.AmountNotExported {
			t.Fatalf("run-003 event %d states an amount; the run is the not-exported case", i)
		}
	}
}

// ratText writes a fixture amount the way the rule reads it.
func ratText(value float64) string {
	return new(big.Rat).SetFloat64(value).RatString()
}

// The fixture states three runs. run-001 gives every event an amount, so the
// rule holds. run-002 states an amount as null for one event, which is a
// counterexample the operator reports, so the rule does not hold. run-003 does
// not state amounts at all, so no row was read and the rule is undecided
// rather than satisfied: an unread value is not a value that is there.
func TestTheDeclaredRuleDecidesWhetherEveryEventCarriesAnAmount(t *testing.T) {
	loaded := loadWorkspace(t)
	runs := readRuns(t)
	if len(runs) != 3 {
		t.Fatalf("the fixture states three runs, read %d", len(runs))
	}
	want := map[string]validationeval.Result{
		"run-001": validationeval.ResultSatisfied,
		"run-002": validationeval.ResultNotSatisfied,
		"":        "",
	}
	for _, run := range runs {
		decision, err := loaded.Decide("game.run.events.all_have_amount", runRecord(run), "tei.presence.every-present")
		if err != nil {
			t.Fatalf("%s: %v", run.RunID, err)
		}
		if run.RunID == "run-003" {
			if decision.Decided() {
				t.Fatalf("run-003 decided %s; the export stated no amounts, so nothing was read", decision.Result)
			}
			if decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNotFetched {
				t.Fatalf("run-003 undecided=%+v, want value-not-fetched", decision.Undecided)
			}
			continue
		}
		if decision.Result != want[run.RunID] {
			t.Fatalf("%s answered %s, want %s (%s)", run.RunID, decision.Result, want[run.RunID], run.Description)
		}
	}
}

// A run whose events relation the record does not hold is refused rather than
// read as a run with no events: an empty relation would answer satisfied and
// say the rule holds of nothing.
func TestAnUnreadEventsRelationIsRefusedNotReadAsEmpty(t *testing.T) {
	loaded := loadWorkspace(t)
	record := gamedomain.Record{Data: "game.run"}
	if _, err := loaded.Decide("game.run.events.all_have_amount", record, "tei.presence.every-present"); err == nil {
		t.Fatal("a run with no events relation was decided; it should have been refused")
	}
}

// A relation key that is present but holds a nil slice is the same state as a
// key that is absent: the record did not say the relation has no rows. Reading
// it as empty would answer "every row holds a value" of nothing.
func TestANilRelationSliceIsNotAnEmptyRelation(t *testing.T) {
	loaded := loadWorkspace(t)
	record := gamedomain.Record{
		Data:      "game.run",
		Relations: map[string][]gamedomain.Record{"game.run.events": nil},
	}
	if _, err := loaded.Decide("game.run.events.all_have_amount", record, "tei.presence.every-present"); err == nil {
		t.Fatal("a nil relation slice was read as an empty relation and decided")
	}
}

// A relation that was read and genuinely has no rows is a different state from
// one nobody read. The probe lets the evaluator answer that case rather than
// refusing it.
func TestAnEmptyButReadEventsRelationIsDecided(t *testing.T) {
	loaded := loadWorkspace(t)
	record := gamedomain.Record{
		Data:      "game.run",
		Relations: map[string][]gamedomain.Record{"game.run.events": {}},
	}
	decision, err := loaded.Decide("game.run.events.all_have_amount", record, "tei.presence.every-present")
	if err != nil {
		t.Fatalf("an empty but read relation was refused: %v", err)
	}
	if !decision.Decided() {
		t.Fatalf("an empty relation was left undecided: %+v", decision.Undecided)
	}
	// "every row holds a value" over no rows holds, and the probe states that
	// answer so a reader can disagree with it explicitly rather than by
	// accident.
	if decision.Result != validationeval.ResultSatisfied {
		t.Fatalf("an empty relation answered %s", decision.Result)
	}
}
