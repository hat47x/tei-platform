package beargame_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// stage_catalog.gd is a real file from the game: it is the catalog the game
// itself uses to name the places an encounter can happen in. It is copied whole
// rather than transcribed value by value, because the values a probe needs
// (the ID list) sit beside literals it does not (the forest scatter), and copying
// only the part that is wanted would be a transcription with no source to check.
//
// This is the probe's first scene data from a real engine project. It is scene
// data in the game's sense — a named stage the encounter runs in — not a Godot
// .tscn resource, which in this game is a thin wrapper around one script.
const stageCatalogDigest = "39db5030c4288231a39fbb9ab26982c9cdf9dcee97a1657977233f3c28247c71"

// The copy is the copy that was taken.
func TestTheStageCatalogMatchesItsDigest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "godot", "stage_catalog.gd"))
	if err != nil {
		t.Fatalf("stage catalog: %v", err)
	}
	if got := digest(raw); got != stageCatalogDigest {
		t.Fatalf("the catalog digest=%s, the record states %s; the file changed", got, stageCatalogDigest)
	}
}

// stageIDsIn reads the catalog's `const IDS: Array[StringName] = [&"..."]`
// declaration. Reading the constant, rather than searching the file for quoted
// strings, is what keeps a literal from elsewhere in the file from counting as a
// stage.
func stageIDsIn(body []byte) []string {
	const marker = "const IDS"
	text := string(body)
	at := indexOf(text, marker)
	if at < 0 {
		return nil
	}
	// The declaration has a type annotation that also holds a bracket:
	// `const IDS: Array[StringName] = [&"ring", ...]`. Anchor on the assignment
	// so the annotation's bracket is not mistaken for the list.
	rest := text[at:]
	assign := indexOf(rest, "= [")
	if assign < 0 {
		return nil
	}
	open := assign + len("= ")
	close := indexOf(rest[open:], "]")
	if close < 0 {
		return nil
	}
	close += open
	quoted := regexp.MustCompile(`&"([^"]*)"`).FindAllStringSubmatch(rest[open:close], -1)
	ids := make([]string, 0, len(quoted))
	for _, match := range quoted {
		ids = append(ids, match[1])
	}
	return ids
}

// The catalog states twenty stage tokens, and the probe's declaration must list
// the same twenty in the same order. A token the game added would be a stage the
// probe cannot name; a token the probe invented would be a stage the game does
// not have.
func TestTheStageDeclarationListsTheGamesOwnTokens(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "godot", "stage_catalog.gd"))
	if err != nil {
		t.Fatal(err)
	}
	gameIDs := stageIDsIn(raw)
	if len(gameIDs) != 20 {
		t.Fatalf("the catalog states %d stage tokens, the expectation is 20: %v", len(gameIDs), gameIDs)
	}
	declared := declaredEnumeration(t, "bear.stage_id")
	if len(declared) != len(gameIDs) {
		t.Fatalf("bear.stage_id declares %d values %v; the game states %d %v",
			len(declared), declared, len(gameIDs), gameIDs)
	}
	for i := range gameIDs {
		if declared[i] != gameIDs[i] {
			t.Fatalf("bear.stage_id declares %v; the game states %v", declared, gameIDs)
		}
	}
}

// The first token is the one the game opens with. It is written down separately
// from the list because a reordered list would still "contain" it, and the
// opening stage is a fact about the game rather than a position in a list.
func TestTheOpeningStageIsStillRing(t *testing.T) {
	found := false
	for _, id := range declaredEnumeration(t, "bear.stage_id") {
		if id == "ring" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("bear.stage_id does not list \"ring\"")
	}
	// core/scenario/stage_catalog.gd lists "ring" first, and
	// presentation/main/main.gd initialises _active_stage_id to "ring".
	raw, err := os.ReadFile(filepath.Join("testdata", "godot", "stage_catalog.gd"))
	if err != nil {
		t.Fatal(err)
	}
	ids := stageIDsIn(raw)
	if len(ids) == 0 || ids[0] != "ring" {
		t.Fatalf("the catalog lists %v first; the probe states \"ring\"", ids)
	}
}
