package gamedomain_test

import (
	"math/big"
	"testing"

	"tei/research/tei-game-domain-probe-2026-12/gamedomain"
)

// The three engines export the same game: one farm run with a player and a
// dog, the same scenes, the same events and the same stamina readings. What
// differs is the engine's own spelling — Unity names its attributes
// PlayerStats.stamina, Unreal names them GAS.Attribute.Stamina and measures
// positions in centimetres, Godot names them BearTypedDecision.stamina and
// measures in metres.
//
// If the boundary is what it claims to be, the three exports must yield the
// same answers to the same questions. If they do not, the difference is in the
// boundary, not in the game.
//
// This is the engine-independence claim stated as a test rather than as a
// sentence. It does not claim that real Unity and Unreal exports exist: these
// three files are the probe's own, written in each engine's shape. The real
// engine data is the Godot case in godot/gamedomain.

type engineCase struct {
	name    string
	file    string
	profile gamedomain.EngineProfile
}

var threeEngines = []engineCase{
	{"Unity", "unity-export.json", gamedomain.UnityProfile},
	{"UnrealEngine", "unreal-export.json", gamedomain.UnrealProfile},
	{"Godot", "godot-export.json", gamedomain.GodotProfile},
}

// Each export is read with its own engine's profile, and none is read with
// another engine's profile: the profiles are not interchangeable, and an export
// that names its engine must be refused by the others.
func TestEachExportIsReadOnlyByItsOwnEngine(t *testing.T) {
	for _, tc := range threeEngines {
		raw := readTestdata(t, tc.file)
		if _, err := gamedomain.DecodeExport(raw, tc.profile); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		for _, other := range threeEngines {
			if other.name == tc.name {
				continue
			}
			if _, err := gamedomain.DecodeExport(raw, other.profile); err == nil {
				t.Fatalf("%s export was accepted as a %s export", tc.name, other.name)
			}
		}
	}
}

// The three exports state the same game. Every scene, every snapshot, every
// actor and every event must match, or the equivalence below would be
// comparing two different games.
func TestTheThreeExportsStateTheSameGame(t *testing.T) {
	loaded := make([]gamedomain.Export, 0, len(threeEngines))
	for _, tc := range threeEngines {
		export, err := gamedomain.DecodeExport(readTestdata(t, tc.file), tc.profile)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		loaded = append(loaded, export)
	}
	first := loaded[0]
	for i, export := range loaded[1:] {
		other := threeEngines[i+1].name
		if len(export.Scenes) != len(first.Scenes) {
			t.Fatalf("%s states %d scenes, Unity states %d", other, len(export.Scenes), len(first.Scenes))
		}
		for s := range first.Scenes {
			a, b := first.Scenes[s], export.Scenes[s]
			if a.SceneID != b.SceneID || a.FirstTick != b.FirstTick || !sameLastTick(a.LastTick, b.LastTick) {
				t.Fatalf("%s scene %d = %+v, Unity = %+v", other, s, b, a)
			}
		}
		if len(export.Snapshots) != len(first.Snapshots) {
			t.Fatalf("%s states %d snapshots, Unity states %d", other, len(export.Snapshots), len(first.Snapshots))
		}
		for s := range first.Snapshots {
			a, b := first.Snapshots[s], export.Snapshots[s]
			if a.SnapshotID != b.SnapshotID || a.Tick != b.Tick || len(a.Actors) != len(b.Actors) {
				t.Fatalf("%s snapshot %d = %+v, Unity = %+v", other, s, b, a)
			}
			for actor := range a.Actors {
				aa, ba := a.Actors[actor], b.Actors[actor]
				if aa.ActorID != ba.ActorID || aa.Mode != ba.Mode || !sameNumber(aa.Health, ba.Health) {
					t.Fatalf("%s snapshot %d actor %d = %+v, Unity = %+v", other, s, actor, ba, aa)
				}
			}
		}
		if len(export.Events) != len(first.Events) {
			t.Fatalf("%s states %d events, Unity states %d", other, len(export.Events), len(first.Events))
		}
		for e := range first.Events {
			a, b := first.Events[e], export.Events[e]
			if a.EventID != b.EventID || a.Tick != b.Tick || a.Kind != b.Kind {
				t.Fatalf("%s event %d = %+v, Unity = %+v", other, e, b, a)
			}
		}
	}
}

// The distance the player travels is 4 metres in all three engines, once each
// engine's own unit is read. Unity and Godot state metres; Unreal states
// centimetres, and the profile converts them. If the conversion were wrong, the
// three would disagree here and nowhere else.
func TestTheSameDistanceIsReadInAllThreeEngines(t *testing.T) {
	for _, tc := range threeEngines {
		export, err := gamedomain.DecodeExport(readTestdata(t, tc.file), tc.profile)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		positions, findings := export.PositionsInMetres(tc.profile)
		if len(findings) != 0 {
			t.Fatalf("%s: findings=%+v, want none", tc.name, findings)
		}
		got := gamedomain.DistanceBetweenMetres(positions["snap-000/player"], positions["snap-040/player"])
		if got.Cmp(big.NewRat(4, 1)) != 0 {
			t.Fatalf("%s: the distance is %s metres, the game says 4", tc.name, got.RatString())
		}
	}
}

// The declared stamina rule answers the same for every engine's export. This is
// the claim the whole probe rests on: the engine is a spelling, and the
// declaration decides.
func TestTheDeclaredRuleAnswersTheSameInAllThreeEngines(t *testing.T) {
	loaded := loadWorkspace(t)
	for _, tc := range threeEngines {
		export, err := gamedomain.DecodeExport(readTestdata(t, tc.file), tc.profile)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var answers []string
		for _, snapshot := range export.Snapshots {
			for _, actor := range snapshot.Actors {
				record := gamedomain.Record{
					Data:   "game.actor_state",
					Values: map[string]*big.Rat{"game.actor_state.stamina": staminaOf(actor)},
				}
				decision, err := loaded.Decide("game.actor_state.stamina_in_range", record, "tei.number.within")
				if err != nil {
					t.Fatalf("%s %s: %v", tc.name, actor.ActorID, err)
				}
				answers = append(answers, actor.ActorID+"="+string(decision.Result))
			}
		}
		want := []string{
			"player=satisfied", "dog=satisfied", "player=satisfied",
			"dog=", "player=not-satisfied",
		}
		if len(answers) != len(want) {
			t.Fatalf("%s: %d answers, the expectation names %d", tc.name, len(answers), len(want))
		}
		for i := range want {
			if answers[i] != want[i] {
				t.Fatalf("%s: answer %d is %q, want %q (all answers: %v)", tc.name, i, answers[i], want[i], answers)
			}
		}
	}
}

// The findings are the same in all three engines too: the same event falls in
// no scene and the same event kind is outside the recorded set. A boundary that
// reported different things per engine would be a boundary that reads the
// engine rather than the game.
func TestTheFindingsAreTheSameInAllThreeEngines(t *testing.T) {
	var reference []gamedomain.Finding
	for _, tc := range threeEngines {
		export, err := gamedomain.DecodeExport(readTestdata(t, tc.file), tc.profile)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		findings := gamedomain.SortFindings(append(
			export.EventsOutsideScene(),
			export.EventKindsOutsideEnumeration()...,
		))
		if reference == nil {
			reference = findings
			if len(findings) != 2 {
				t.Fatalf("%s: findings=%+v, want two (one outside every scene, one kind outside the set)", tc.name, findings)
			}
			continue
		}
		if len(findings) != len(reference) {
			t.Fatalf("%s: %d findings, Unity has %d", tc.name, len(findings), len(reference))
		}
		for i := range findings {
			if findings[i].Code != reference[i].Code || findings[i].Subject != reference[i].Subject {
				t.Fatalf("%s: finding %d is %+v, Unity has %+v", tc.name, i, findings[i], reference[i])
			}
		}
	}
}

// staminaOf reads one actor's stamina as an exact decimal, keeping "no value"
// apart from "zero".
func staminaOf(actor gamedomain.Actor) *big.Rat {
	if actor.StaminaRaw == "" {
		if actor.Stamina == nil {
			return nil
		}
		return new(big.Rat).SetFloat64(*actor.Stamina)
	}
	value, ok := new(big.Rat).SetString(actor.StaminaRaw)
	if !ok {
		return nil
	}
	return value
}

// sameLastTick compares two optional last ticks. The value is a pointer, so
// comparing the pointers would compare addresses rather than the ticks.
func sameLastTick(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// sameNumber compares two optional numbers. A value the export did not state
// is nil, and nil is not a number.
func sameNumber(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
