package dslsurface

import (
	"path/filepath"
	"testing"
)

// The demonstration the objective asks for: one carrier (head plus key/value
// lines) and one lowering, reached through indentation-only, parenthesised and
// macro surfaces, produces byte-identical canonical candidates.
func TestThreeSurfacesLowerToSameCandidate(t *testing.T) {
	indented := lowerFiles(t, filepath.Join("fixtures", "surfaces", "indented.dsl"))
	parenthesised := lowerFiles(t, filepath.Join("fixtures", "surfaces", "parenthesized.dsl"))
	macro := lowerFiles(t, filepath.Join("fixtures", "surfaces", "macro.dsl"))

	gi, gp, gm := canonical(t, indented), canonical(t, parenthesised), canonical(t, macro)
	if gi != gp {
		t.Fatalf("indented and parenthesised differ:\n%s\n%s", gi, gp)
	}
	if gi != gm {
		t.Fatalf("indented and macro differ:\n%s\n%s", gi, gm)
	}
	if !containsAttribute(gi, "sales.order_line.unit_price") {
		t.Fatalf("canonical output lost the unit price attribute: %s", gi)
	}
}

func containsAttribute(canonicalJSON, attr string) bool {
	return len(canonicalJSON) > 0 && indexOf(canonicalJSON, attr) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

// A macro definition is surface material: it appears in neither the canonical
// candidate nor the role projection.
func TestMacroDefinitionIsNotLowered(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "surfaces", "macro.dsl"))
	c := canonical(t, w)
	if containsAttribute(c, "macro") {
		t.Fatalf("macro leaked into the canonical candidate: %s", c)
	}
	for _, r := range w.Roles {
		if r.Role == "macro" {
			t.Fatalf("macro role binding leaked: %+v", r)
		}
	}
}
