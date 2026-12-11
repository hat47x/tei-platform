package semantic_test

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// These tests ground one decision of the attribute operation contract (#8011):
// the contract reports "derivation" and per-attribute "related updates" as
// not-declared. That is not a guess about a feature that might exist; it is a
// statement about the accepted vocabulary. The tests below make that statement
// mechanical: they inventory the declared fields of the model structs and the
// spellings the parser accepts, so adding a derivation or update-policy
// declaration later fails here first. When one is deliberately added, that is
// exactly the moment to revisit the contract's "not-declared" answer.

// structFieldNames lists a struct's JSON field names via the Go field names. The
// names are the schema an authoring reader sees after tei codec decoding, so a
// field added without revisiting this list is a vocabulary change.
func structFieldNames(value any) []string {
	typ := reflect.TypeOf(value)
	names := make([]string, 0, typ.NumField())
	for i := 0; i < typ.NumField(); i++ {
		names = append(names, typ.Field(i).Name)
	}
	return names
}

// TestTheAttributeModelHasNoDerivationDeclaration fixes the closed attribute
// model: an attribute can declare an identity, description, type, requirement,
// immutability, role, initial value and width. There is no field that says "this
// value is computed", so the attribute contract's derivation facet cannot be
// declared from the model.
func TestTheAttributeModelHasNoDerivationDeclaration(t *testing.T) {
	want := []string{
		"ID", "Symbol", "Description", "Display", "TypeRef",
		"Required", "Immutable", "Role", "Value", "MaxLength",
	}
	got := structFieldNames(semantic.Attribute{})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("semantic.Attribute fields=%v, want %v; a field was added or removed, so the attribute contract's facets must be re-read", got, want)
	}
	for _, name := range got {
		lower := strings.ToLower(name)
		for _, banned := range []string{"deriv", "comput", "virtual", "formula", "expression"} {
			if strings.Contains(lower, banned) {
				t.Fatalf("semantic.Attribute gained the field %q: a derivation declaration now exists, so attribute-contract derivation is no longer not-declared", name)
			}
		}
	}
}

// TestTheRelationModelHasNoUpdatePolicy fixes that a relation declares only what
// happens to the referencing rows when the target is DELETED (onDelete). There is
// no field for what happens to them when the target is UPDATED, so the attribute
// contract must not read an update policy out of on-delete.
func TestTheRelationModelHasNoUpdatePolicy(t *testing.T) {
	want := []string{"ID", "Symbol", "Target", "Cardinality", "Keys", "OnDelete", "JoinTable"}
	got := structFieldNames(semantic.Relation{})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("semantic.Relation fields=%v, want %v; an update-time related-row policy would change what the attribute contract may state", got, want)
	}
	for _, name := range got {
		lower := strings.ToLower(name)
		for _, banned := range []string{"update", "policy"} {
			if strings.Contains(lower, banned) {
				t.Fatalf("semantic.Relation gained the field %q: a related-update policy now exists, so attribute-contract relatedUpdates is no longer only on-delete", name)
			}
		}
	}
	// The only related-row policy is the deletion policy, and it is named as such.
	if !strings.Contains(strings.ToLower(want[5]), "delete") {
		t.Fatalf("the relation policy field is %q; the attribute contract reads it as a deletion policy only", want[5])
	}
}

// TestTheEffectRuleModelNamesNoAttributeTrigger fixes why the operation-level
// relatedUpdateEffects facet exists but the per-attribute one stays
// not-declared: an EffectRule names the capability it runs around, the stage, the
// data it changes and the capability it runs through, but not the attribute whose
// change triggers it.
func TestTheEffectRuleModelNamesNoAttributeTrigger(t *testing.T) {
	want := []string{"ID", "OnCapability", "Stage", "EffectKind", "EffectData", "ViaCapability", "OnFailure"}
	got := structFieldNames(semantic.EffectRule{})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("semantic.EffectRule fields=%v, want %v; a trigger or attribute binding would make per-attribute relatedUpdates declarable", got, want)
	}
	for _, name := range got {
		lower := strings.ToLower(name)
		for _, banned := range []string{"attribute", "trigger", "field", "column"} {
			if strings.Contains(lower, banned) {
				t.Fatalf("semantic.EffectRule gained the field %q: an attribute trigger now exists, so attribute-contract relatedUpdates could be declared", name)
			}
		}
	}
}

// TestTheParserRejectsCandidateDerivationAndUpdatePolicyKeywords is the syntax
// half of the same decision. An author who writes one of the plausible spellings
// gets a parse error, not a silently ignored option: the accepted vocabulary has
// no word for "compute this attribute" or "do this to related rows on update".
// The accepted spellings are parsed in the same test as a control, so a rejection
// cannot pass because the whole source was malformed.
func TestTheParserRejectsCandidateDerivationAndUpdatePolicyKeywords(t *testing.T) {
	dataSource := func(clause string) string {
		return "namespace school\n\ndata Student {\n    attribute code type std.text " + clause + "\n}\n"
	}
	for _, clause := range []string{
		`derived`,
		`computed`,
		`virtual`,
		`formula "a + b"`,
		`expression "a + b"`,
	} {
		t.Run("attribute/"+clause, func(t *testing.T) {
			if _, err := syntax.NewParser(dataSource(clause)).ParseSemanticFile(); err == nil {
				t.Fatalf("the attribute clause %q was accepted; the attribute contract must then read a derivation declaration", clause)
			}
		})
	}
	// Control: every accepted attribute option still parses together.
	control := dataSource(`description "code" display "Code" value "NEW" required max-length 12 immutable role accounting_amount`)
	if _, err := syntax.NewParser(control).ParseSemanticFile(); err != nil {
		t.Fatalf("the accepted attribute options do not parse: %v", err)
	}

	relationSource := func(clause string) string {
		return "namespace school\n\ndata Enrollment {\n    attribute code type std.text\n    relation student to school.student one " + clause + "\n}\n"
	}
	for _, clause := range []string{
		`on-update cascade`,
		`update-policy cascade`,
		`on-update preserve`,
	} {
		t.Run("relation/"+clause, func(t *testing.T) {
			if _, err := syntax.NewParser(relationSource(clause)).ParseSemanticFile(); err == nil {
				t.Fatalf("the relation clause %q was accepted; the attribute contract must then read an update-time related-row policy", clause)
			}
		})
	}
	// Control: the deletion policy is the accepted related-row policy.
	if _, err := syntax.NewParser(relationSource(`on-delete preserve`)).ParseSemanticFile(); err != nil {
		t.Fatalf("the accepted relation policy does not parse: %v", err)
	}
}
