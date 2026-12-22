package operations

import "testing"

// LinkRole is the label on every link a located Subject carries. A reader groups
// links by this value, so the set is part of the response contract (#4032).
//
// Each row pairs the exported constant with the literal a response carries. The
// pair is what the contract is: naming only the constant would pass even if two
// constants shared a value, and naming only the literal would pass even if the
// constant were renamed. Both sides are written by hand from the declaration
// fields the World carries — not from LinkRoleValues() — so the test fails when
// a role is added, renamed, dropped or aliased.
func TestLinkRolesAreCovered(t *testing.T) {
	want := []struct {
		role  string
		value string
	}{
		// The six families the projection started with.
		{LinkRoleRelationTarget, "relation-target"},
		{LinkRoleAttributeType, "attribute-type"},
		{LinkRolePatternData, "pattern-data"},
		{LinkRolePatternRelation, "pattern-relation"},
		{LinkRolePatternQuery, "pattern-query"},
		{LinkRolePatternCapability, "pattern-capability"},
		// The rule side: a rule names the attribute/relation it constrains,
		// the second attribute it compares against, and the attribute it
		// groups by. Without these an attribute could not answer "which rules
		// constrain me" (2026-12-02).
		{LinkRoleValidationAttribute, "validation-attribute"},
		{LinkRoleValidationRelation, "validation-relation"},
		{LinkRoleValidationCompared, "validation-compared"},
		{LinkRoleValidationGroupBy, "validation-group-by"},
		{LinkRoleValidationInputAttribute, "validation-input-attribute"},
		// The capability side: declared input/output/outcome payloads.
		{LinkRoleCapabilityInput, "capability-input"},
		{LinkRoleCapabilityOutput, "capability-output"},
		{LinkRoleCapabilityOutcome, "capability-outcome"},
		// A derived type names its base type.
		{LinkRoleTypeUnderlying, "type-underlying"},
		// An application names the namespaces and rules it uses.
		{LinkRoleApplicationSemantic, "application-semantic"},
		{LinkRoleApplicationValidation, "application-validation"},
		// One relation key mapping names two attributes.
		{LinkRoleRelationKeySource, "relation-key-source"},
		{LinkRoleRelationKeyTarget, "relation-key-target"},
	}
	got := LinkRoleValues()
	if len(got) != len(want) {
		t.Fatalf("a link role was added or dropped: got %d values %v, want %d", len(got), got, len(want))
	}
	seen := map[string]bool{}
	for i, row := range want {
		// The decorated slice is the declaration order, so a role that is
		// declared but never emitted (or emitted out of order) shows up here.
		if got[i] != row.role {
			t.Fatalf("LinkRoleValues()[%d]=%q want %q", i, got[i], row.role)
		}
		// A constant whose value drifted from the wire form would still pass
		// the comparison above if LinkRoleValues() read the constant, so the
		// literal is asserted separately.
		if row.role != row.value {
			t.Fatalf("constant %q carries %q, but the response must say %q", row.role, row.role, row.value)
		}
		if seen[row.role] {
			t.Fatalf("role %q is declared twice", row.role)
		}
		seen[row.role] = true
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
