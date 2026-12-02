package operations

import "testing"

// LinkRole is the label on every link a located Subject carries. A reader groups
// links by this value, so the set is part of the response contract (#4032).
//
// The expectation below is written by hand from the declaration fields the
// World carries — not from LinkRoleValues() — so the test fails when a role is
// added, renamed or dropped. A family that is walked but not advertised, or
// advertised but not walked, is a contract defect either way.
func TestLinkRolesAreCovered(t *testing.T) {
	want := []string{
		// The six families the projection started with.
		"relation-target",
		"attribute-type",
		"pattern-data",
		"pattern-relation",
		"pattern-query",
		"pattern-capability",
		// The rule side: a rule names the attribute/relation it constrains,
		// the second attribute it compares against, and the attribute it
		// groups by. Without these an attribute could not answer "which rules
		// constrain me" (2026-12-02).
		"validation-attribute",
		"validation-relation",
		"validation-compared",
		"validation-group-by",
		// The capability side: declared input/output/outcome payloads.
		"capability-input",
		"capability-output",
		"capability-outcome",
		// A derived type names its base type.
		"type-underlying",
		// An application names the namespaces and rules it uses.
		"application-semantic",
		"application-validation",
		// One relation key mapping names two attributes.
		"relation-key-source",
		"relation-key-target",
	}
	got := LinkRoleValues()
	if len(got) != len(want) {
		t.Fatalf("a link role was added or dropped: got %d values %v, want %d", len(got), got, len(want))
	}
	seen := map[string]bool{}
	for i, role := range got {
		if role != want[i] {
			t.Fatalf("roles[%d]=%q want %q", i, role, want[i])
		}
		if seen[role] {
			t.Fatalf("role %q is declared twice", role)
		}
		seen[role] = true
	}
}

// LinkRoleValues returns a copy: a consumer that sorts or truncates the slice it
// gets must not change the package's declaration order for the next caller.
func TestLinkRoleValuesReturnsACopy(t *testing.T) {
	first := LinkRoleValues()
	if len(first) == 0 {
		t.Fatal("no link roles declared")
	}
	first[0] = "mutated-by-the-caller"
	if got := LinkRoleValues()[0]; got == "mutated-by-the-caller" {
		t.Fatalf("LinkRoleValues shares its slice with the caller: %q", got)
	}
}
