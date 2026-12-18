package dslsurface

import (
	"path/filepath"
	"strings"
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

// A structural macro can generate more than one declaration kind: data,
// operator and rule in one call. The result must be the same candidate as
// writing all three out, and every generated form carries the call site.
func TestMacroGeneratesMultipleDeclarationKinds(t *testing.T) {
	explicit := lowerFiles(t, filepath.Join("fixtures", "surfaces", "explicit_range.dsl"))
	macro := lowerFiles(t, filepath.Join("fixtures", "surfaces", "macro_range.dsl"))
	if canonical(t, explicit) != canonical(t, macro) {
		t.Fatalf("explicit and macro-generated candidates differ:\n%s\n%s", canonical(t, explicit), canonical(t, macro))
	}
	if len(macro.Rules) != 1 || len(macro.Namespace.Operators) != 1 || len(macro.Namespace.Data) != 1 {
		t.Fatalf("macro result rules=%d operators=%d data=%d", len(macro.Rules), len(macro.Namespace.Operators), len(macro.Namespace.Data))
	}
	// The generated rule and operator inherit the macro call position.
	call := readFixture(t, filepath.Join("fixtures", "surfaces", "macro_range.dsl"))
	callLine := 0
	for _, line := range splitLines([]byte(call)) {
		if strings.HasPrefix(strings.TrimSpace(string(line.text)), "defrange") {
			callLine = line.line
		}
	}
	if callLine == 0 {
		t.Fatalf("macro call not found in the fixture")
	}
	rd := macro.Rules[0]
	if rd.Source.Line != callLine {
		t.Fatalf("rule source line = %d, call at %d", rd.Source.Line, callLine)
	}
	for _, role := range macro.Roles {
		if role.Role == RoleRule && role.Source.Line != callLine {
			t.Fatalf("rule role line = %d, call at %d", role.Source.Line, callLine)
		}
	}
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
