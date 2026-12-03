package sourceindex

import "testing"

// A Subject now has two kinds of reference: the one place it is declared and
// every place that reads it. The roles are a closed set, and the two must stay
// distinct values: a consumer that counts declarations selects RoleDefinition,
// and one that lists references selects RoleUsage. Sharing one value would make
// "how many times is this declared" answer 2 for a field a rule reads.
func TestReferenceRolesSeparateDeclarationFromUsage(t *testing.T) {
	roles := []Role{
		RoleDefinition,
		RoleAuthoring,
		RoleImplementation,
		RoleDerived,
		RoleUsage,
	}
	want := []string{
		"definition",
		"authoring",
		"implementation",
		"derived",
		"usage",
	}
	if len(roles) != len(want) {
		t.Fatalf("a role was added or dropped: %d values", len(roles))
	}
	seen := map[Role]bool{}
	for i, role := range roles {
		if string(role) != want[i] {
			t.Fatalf("roles[%d]=%q want %q", i, role, want[i])
		}
		if seen[role] {
			t.Fatalf("role %q is declared twice", role)
		}
		seen[role] = true
	}
	if RoleUsage == RoleDefinition {
		t.Fatalf("usage and definition share the value %q; a declaration count would include usages", RoleUsage)
	}
}

// ReferencesFor returns every reference to a subject, in every role. A caller
// that wants only the declaration has to select it; the projection must not
// hide the usages, or "where is this used" has no answer.
func TestReferencesForReturnsDeclarationsAndUsages(t *testing.T) {
	subject := Subject{Kind: "semantic-attribute", ID: "sales.order_line.unit_price"}
	index := Index{References: []Reference{
		{Subject: subject, ArtifactPath: "semantic/sales/order.tei", Role: RoleDefinition},
		{Subject: subject, ArtifactPath: "semantic/sales/validation.tei", Role: RoleUsage},
		{Subject: Subject{Kind: "semantic-data", ID: "sales.order_line"}, ArtifactPath: "semantic/sales/order.tei", Role: RoleDefinition},
	}}
	refs := index.ReferencesFor(subject)
	if len(refs) != 2 {
		t.Fatalf("references=%d, want the declaration and the usage", len(refs))
	}
	var declarations, usages int
	for _, ref := range refs {
		switch ref.Role {
		case RoleDefinition:
			declarations++
		case RoleUsage:
			usages++
		}
	}
	if declarations != 1 || usages != 1 {
		t.Fatalf("declarations=%d usages=%d", declarations, usages)
	}
}
