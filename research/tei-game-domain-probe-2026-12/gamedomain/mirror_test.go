package gamedomain_test

import (
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic/validationeval"
	"tei/research/tei-game-domain-probe-2026-12/gamedomain"
)

// This file is the part the README calls the mirror: one engine export is read
// by the probe, each actor's stamina is turned into a record of the declared
// Data, and the declared rule decides it. Nothing here writes an engine
// project, generates engine code, or claims the engine agrees.

// actorRecords turns one export into records of game.actor_state. An actor
// whose stamina the export does not hold keeps a nil value, so the rule reads
// it as null rather than as zero.
func actorRecords(export gamedomain.Export) []struct {
	Subject string
	Record  gamedomain.Record
} {
	var records []struct {
		Subject string
		Record  gamedomain.Record
	}
	for _, snapshot := range export.Snapshots {
		for _, actor := range snapshot.Actors {
			values := map[string]*big.Rat{"game.actor_state.stamina": nil}
			if actor.Stamina != nil {
				text := actor.StaminaRaw
				if text == "" {
					text = trimFloat(*actor.Stamina)
				}
				if value, ok := new(big.Rat).SetString(text); ok {
					values["game.actor_state.stamina"] = value
				}
			}
			records = append(records, struct {
				Subject string
				Record  gamedomain.Record
			}{
				Subject: snapshot.SnapshotID + "/" + actor.ActorID,
				Record:  gamedomain.Record{Data: "game.actor_state", Values: values},
			})
		}
	}
	return records
}

func trimFloat(value float64) string {
	text := big.NewFloat(value).Text('f', -1)
	return text
}

// The Unity export holds five actor readings. Three are inside [0, 100] — the
// player at 50 and 100, and the dog at 0. One is outside: the player at
// snap-041 with 101. One cannot be decided: the dog at snap-040, whose stamina
// the export does not hold. The counts and the subjects are stated by hand from
// the fixture, so a change in either the reading or the rule shows here.
func TestTheDeclaredRuleDecidesTheUnityExport(t *testing.T) {
	loaded := loadWorkspace(t)
	export, err := gamedomain.DecodeExport(readTestdata(t, "unity-export.json"), gamedomain.UnityProfile)
	if err != nil {
		t.Fatal(err)
	}
	records := actorRecords(export)
	if len(records) != 5 {
		t.Fatalf("records=%d, the fixture holds five actor readings", len(records))
	}
	var satisfied, notSatisfied, undecided []string
	for _, item := range records {
		decision, err := loaded.Decide("game.actor_state.stamina_in_range", item.Record, "tei.number.within")
		if err != nil {
			t.Fatalf("%s: %v", item.Subject, err)
		}
		switch {
		case decision.Result == validationeval.ResultSatisfied:
			satisfied = append(satisfied, item.Subject)
		case decision.Result == validationeval.ResultNotSatisfied:
			notSatisfied = append(notSatisfied, item.Subject)
		default:
			undecided = append(undecided, item.Subject+": "+decision.Undecided.String())
		}
	}
	if len(satisfied) != 3 {
		t.Fatalf("satisfied=%v, the fixture states three readings inside [0, 100]", satisfied)
	}
	// Each satisfied subject is named, not only counted: a rule that dropped one
	// of the three and admitted another would keep the count and change the game.
	// The order is the export's own order: snapshots in document order, then the
	// actors of each snapshot in document order.
	wantSatisfied := []string{"snap-000/player", "snap-000/dog", "snap-040/player"}
	for i, subject := range wantSatisfied {
		if satisfied[i] != subject {
			t.Fatalf("satisfied=%v, want %v", satisfied, wantSatisfied)
		}
	}
	if len(notSatisfied) != 1 || notSatisfied[0] != "snap-041/player" {
		t.Fatalf("not-satisfied=%v, the fixture states snap-041/player at 101", notSatisfied)
	}
	if len(undecided) != 1 || !strings.HasPrefix(undecided[0], "snap-040/dog") {
		t.Fatalf("undecided=%v, the fixture holds no stamina for the dog at snap-040", undecided)
	}
}

// The same game exported from the other engine gives the same five answers.
// The engine is a different one and the positions are a different unit; the
// rule is the same declaration and the stamina values are the same numbers.
func TestTheSameGameGivesTheSameAnswersFromBothEngines(t *testing.T) {
	loaded := loadWorkspace(t)
	answersByExport := map[string][]string{}
	for _, item := range []struct {
		file    string
		profile gamedomain.EngineProfile
	}{
		{"unity-export.json", gamedomain.UnityProfile},
		{"unreal-export.json", gamedomain.UnrealProfile},
	} {
		export, err := gamedomain.DecodeExport(readTestdata(t, item.file), item.profile)
		if err != nil {
			t.Fatal(err)
		}
		var answers []string
		for _, record := range actorRecords(export) {
			decision, err := loaded.Decide("game.actor_state.stamina_in_range", record.Record, "tei.number.within")
			if err != nil {
				t.Fatalf("%s %s: %v", item.file, record.Subject, err)
			}
			answers = append(answers, record.Subject+"="+string(decision.Result))
		}
		answersByExport[item.file] = answers
	}
	unity := answersByExport["unity-export.json"]
	unreal := answersByExport["unreal-export.json"]
	if len(unity) != len(unreal) {
		t.Fatalf("the two exports gave %d and %d answers", len(unity), len(unreal))
	}
	for i := range unity {
		if unity[i] != unreal[i] {
			t.Fatalf("answer[%d]: Unity %q, Unreal %q; the same game must give the same rule answer",
				i, unity[i], unreal[i])
		}
	}
}

// The rule's bounds are the declaration's, not the probe's. Changing the high
// bound in the rule to 50 makes 100 not-satisfied, and the harness reads that
// from the product loader rather than from a constant. This is the mutation
// test that proves the decision depends on the Workspace.
func TestChangingTheDeclaredBoundChangesTheAnswer(t *testing.T) {
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "world", "workspace"), root)
	rewrite(t, filepath.Join(root, "semantic", "game", "game-rules.tei.md"),
		"low: 0 high: 100", "low: 0 high: 50")
	loaded, err := gamedomain.LoadWorkspace(root)
	if err != nil {
		t.Fatalf("the mutated Workspace did not load: %v", err)
	}
	record := gamedomain.Record{
		Data:   "game.actor_state",
		Values: map[string]*big.Rat{"game.actor_state.stamina": big.NewRat(100, 1)},
	}
	decision, err := loaded.Decide("game.actor_state.stamina_in_range", record, "tei.number.within")
	if err != nil {
		t.Fatal(err)
	}
	if decision.Result != validationeval.ResultNotSatisfied {
		t.Fatalf("after the bound was changed to 50, stamina 100 answered %s; the answer does not come from the declaration",
			decision.Result)
	}

	// The unmutated Workspace answers the other way for the same record, so the
	// difference is the declaration and not the record.
	original := loadWorkspace(t)
	unchanged, err := original.Decide("game.actor_state.stamina_in_range", record, "tei.number.within")
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Result != validationeval.ResultSatisfied {
		t.Fatalf("the shipped Workspace answered %s for stamina 100", unchanged.Result)
	}
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return raw
}
