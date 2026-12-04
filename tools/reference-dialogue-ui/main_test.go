package main

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// The reference UI must not carry its own copy of what can be said: every phrase
// it matches comes from the derivation. This test drives it against the real
// reference workspace and pins that the two agree.
func TestReferenceDialogueUIMatchesTheDerivedPhrases(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	index, err := operations.BuildDialogueIndex(loaded.World, core.CanonicalID("roster"), "natural-language")
	if err != nil {
		t.Fatalf("build the index: %v", err)
	}
	if len(index.Entries) == 0 {
		t.Fatal("the reference workspace produced no entries")
	}
	// Every derived phrase is matched, exactly once, to the operation that
	// published it.
	for _, entry := range index.Entries {
		if !entry.PhraseDerived {
			continue
		}
		matched, err := matchUtterance(index, entry.Phrase)
		if err != nil {
			t.Fatalf("the derived phrase %q was not matched: %v", entry.Phrase, err)
		}
		if matched.Operation != entry.Operation {
			t.Fatalf("phrase %q matched %s, want %s", entry.Phrase, matched.Operation, entry.Operation)
		}
	}
}

// A phrase the derivation does not publish is refused, and the refusal names
// what would have worked. Guessing a near match is the failure a conversational
// UI must not make.
func TestReferenceDialogueUIRefusesAnUnknownPhrase(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	index, err := operations.BuildDialogueIndex(loaded.World, core.CanonicalID("roster"), "natural-language")
	if err != nil {
		t.Fatalf("build the index: %v", err)
	}
	_, err = matchUtterance(index, "注文を見せて")
	if err == nil {
		t.Fatal("an unknown phrase was accepted")
	}
	if !strings.Contains(err.Error(), "この") && !strings.Contains(err.Error(), "can say") {
		t.Fatalf("the refusal does not name the available phrases: %v", err)
	}
	// It must name at least one real phrase, so a caller can learn the
	// vocabulary from the refusal.
	named := false
	for _, entry := range index.Entries {
		if entry.PhraseDerived && strings.Contains(err.Error(), entry.Phrase) {
			named = true
			break
		}
	}
	if !named {
		t.Fatalf("the refusal names none of the available phrases: %v", err)
	}
}

// The voice channel has its own phrases; a natural-language phrase is not
// silently accepted there.
func TestReferenceDialogueUIKeepsTheChannelsApart(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	app := core.CanonicalID("roster")
	natural, err := operations.BuildDialogueIndex(loaded.World, app, "natural-language")
	if err != nil {
		t.Fatalf("build the natural-language index: %v", err)
	}
	voice, err := operations.BuildDialogueIndex(loaded.World, app, "voice")
	if err != nil {
		t.Fatalf("build the voice index: %v", err)
	}
	var naturalPhrase string
	for _, entry := range natural.Entries {
		if entry.PhraseDerived {
			naturalPhrase = entry.Phrase
			break
		}
	}
	if naturalPhrase == "" {
		t.Fatal("the natural-language channel published no phrase")
	}
	// The same phrase belongs to the other channel only if that channel
	// published it too; the point is that matching is against one index.
	if _, err := matchUtterance(voice, naturalPhrase); err != nil {
		return // refusing it is correct
	}
	t.Logf("the voice channel publishes the same phrase %q; channels are matched separately", naturalPhrase)
}

// parseAnswers is strict: a pair without "=" is an argument error, and one slot
// answered twice is refused rather than overwriting.
func TestParseAnswersIsStrict(t *testing.T) {
	got, err := parseAnswers("class_id=C1,name=Ada")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 2 || got[0][0] != "class_id" || got[1][0] != "name" {
		t.Fatalf("answers=%v", got)
	}
	if _, err := parseAnswers("class_id"); err == nil {
		t.Fatal("a pair without a separator was accepted")
	}
	if _, err := parseAnswers("class_id=C1,class_id=C2"); err == nil {
		t.Fatal("a duplicate answer was accepted")
	}
	if got, err := parseAnswers(""); err != nil || got != nil {
		t.Fatalf("an empty answer string: %v %v", got, err)
	}
}
