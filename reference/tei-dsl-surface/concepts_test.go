package dslsurface

import (
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
)

// One source states several requirement families with the same few carriers
// (type / data / attribute / relation / operator / rule): a value-carrying
// alias, attribute modifiers, a per-record predicate, a multi-input operator
// with constant bindings, a row-scoped universal, an existential dual, and an
// aggregate. The expected answers are written by hand from fixtures/rows.concepts.json
// and the meaning each family states, not read back from the implementation.
func TestFewConceptsCoverBroadRequirements(t *testing.T) {
	checkExpectedFile(t,
		filepath.Join("fixtures", "concepts.demo.dsl"),
		"rows.concepts.json",
		filepath.Join("fixtures", "expected.concepts.json"))
}

// The same source also carries the declaration-level facts those rules read:
// the alias values, the attribute modifiers and the relation.
func TestFewConceptsDeclarations(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "concepts.demo.dsl"))
	if len(w.Namespace.Types) != 1 || strings.Join(w.Namespace.Types[0].Values, ",") != "A,B" {
		t.Fatalf("types = %+v", w.Namespace.Types)
	}
	var qty *semantic.Attribute
	for _, data := range w.Namespace.Data {
		for i := range data.Attributes {
			if string(data.Attributes[i].ID) == "demo.item.qty" {
				qty = &data.Attributes[i]
			}
		}
	}
	if qty == nil {
		t.Fatalf("attribute demo.item.qty missing")
	}
	if !qty.Required || qty.Description != "quantity" {
		t.Fatalf("modifiers = required:%v description:%q", qty.Required, qty.Description)
	}
	foundRelation := false
	for _, data := range w.Namespace.Data {
		for _, rel := range data.Relations {
			if string(rel.ID) == "demo.order.items" {
				foundRelation = true
			}
		}
	}
	if !foundRelation {
		t.Fatalf("relation demo.order.items missing")
	}
}
