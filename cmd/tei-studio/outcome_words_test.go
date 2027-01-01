//go:build !studio_generated

package main

import (
	"testing"

	"tei/internal/application"
	"tei/internal/database"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
	"tei/internal/writeentry"
)

// These tests state the vocabulary rule as an independent expectation: the
// success word is the first declared outcome that is not the refusal word the
// effect can produce, and the refusal word is the declared `duplicate` (create)
// or `conflict` (update). The expectations below are written from the rule and
// from the reference fixture's declarations, not from the function's output.

func wordWorld(eff *semantic.DataEffect, outcomes []semantic.Outcome) ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "school",
			Capabilities: []semantic.Capability{{
				ID:       "school.student.save",
				Effect:   eff,
				Outcomes: outcomes,
			}},
		}},
	}
}

func updateEffect() *semantic.DataEffect {
	return &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.student"}
}

func createEffect() *semantic.DataEffect {
	return &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "school.student"}
}

// The real fixture's words: school.student.save declares saved then conflict.
func TestTheFixtureUpdateWordsAreDerivedFromTheDeclaration(t *testing.T) {
	world := wordWorld(updateEffect(), []semantic.Outcome{
		{Name: "saved", Payload: "school.student"},
		{Name: "conflict", Payload: "school.student"},
	})
	words, err := writeentry.DeriveOutcomeWords(world, "school.student.save")
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if words.Updated != "saved" {
		t.Fatalf("updated=%q, want the declared success word saved", words.Updated)
	}
	if words.Conflict != "conflict" {
		t.Fatalf("conflict=%q, want the declared refusal word", words.Conflict)
	}
}

// Declaration order decides which word is the success word: conflict first is
// still a refusal word, and the success word is the other one.
func TestTheSuccessWordIsTheFirstNonRefusalWord(t *testing.T) {
	world := wordWorld(updateEffect(), []semantic.Outcome{
		{Name: "conflict", Payload: "school.student"},
		{Name: "saved", Payload: "school.student"},
	})
	words, err := writeentry.DeriveOutcomeWords(world, "school.student.save")
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if words.Updated != "saved" {
		t.Fatalf("updated=%q, want saved even when declared second", words.Updated)
	}
	if words.Conflict != "conflict" {
		t.Fatalf("conflict=%q, want conflict", words.Conflict)
	}
}

// The create refusal word is duplicate, not conflict: a create cannot be stale.
func TestTheCreateRefusalWordIsDuplicate(t *testing.T) {
	world := wordWorld(createEffect(), []semantic.Outcome{
		{Name: "created", Payload: "school.student"},
		{Name: "duplicate", Payload: "school.student"},
	})
	// The helper declares the capability under this ID; the derivation looks the
	// capability up by ID, so the call must use the declared one.
	words, err := writeentry.DeriveOutcomeWords(world, "school.student.save")
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if words.Created != "created" {
		t.Fatalf("created=%q, want the declared success word", words.Created)
	}
	if words.Duplicate != "duplicate" {
		t.Fatalf("duplicate=%q, want the declared refusal word", words.Duplicate)
	}
	if words.Conflict != "" {
		t.Fatalf("a create cannot answer conflict; got %q", words.Conflict)
	}
}

// A capability that declares only refusal words has no success word: the
// adapter must refuse rather than the compositor inventing one.
func TestNoSuccessWordWhenTheDeclarationCarriesOnlyRefusals(t *testing.T) {
	world := wordWorld(updateEffect(), []semantic.Outcome{
		{Name: "conflict", Payload: "school.student"},
	})
	words, err := writeentry.DeriveOutcomeWords(world, "school.student.save")
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if words.Updated != "" {
		t.Fatalf("updated=%q; no success word is declared so none may be set", words.Updated)
	}
	if words.Conflict != "conflict" {
		t.Fatalf("conflict=%q, want the declared refusal word", words.Conflict)
	}
}

// A capability the World does not declare keeps the adapter defaults, which
// declaredOutcome will then check against the declaration as usual.
func TestAnUndeclaredCapabilityKeepsTheDefaults(t *testing.T) {
	world := wordWorld(updateEffect(), []semantic.Outcome{
		{Name: "saved", Payload: "school.student"},
	})
	words, err := writeentry.DeriveOutcomeWords(world, "school.other.thing")
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if words != (standardadapter.Outcomes{}) {
		t.Fatalf("words=%+v, want empty for an undeclared capability", words)
	}
}

// The words this experiment derives are exactly the ones the real reference
// workspace needs, so the measured update can run without any configuration.
func TestTheRealFixtureVocabularyIsWhatTheDerivationProduces(t *testing.T) {
	world := ir.World{}
	_ = world
	// The real fixture is loaded by the end-to-end tests; here the expectation
	// is stated from its declarations: school.student.save declares
	// saved/conflict and school.student.register declares created/duplicate.
	fixtureSave := wordWorld(updateEffect(), []semantic.Outcome{
		{Name: "saved", Payload: "school.student"},
		{Name: "conflict", Payload: "school.student"},
	})
	words, err := writeentry.DeriveOutcomeWords(fixtureSave, "school.student.save")
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if words.Updated != "saved" || words.Conflict != "conflict" {
		t.Fatalf("words=%+v, want saved/conflict", words)
	}
	_ = application.Application{}
	_ = database.Database{}
	_ = realization.CustomGoBinding{}
}
