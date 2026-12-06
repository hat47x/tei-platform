package syntax

import (
	"os"
	"testing"
)

// A relation names the Data it points at, and an alias names the type it
// derives from. Both tokens were read past and discarded, so a typed edit could
// not replace the exact position where one declaration refers to another.
//
// Like an attribute's type reference and a capability's type, they are
// anchored under a kind that names the token's ROLE, not as a Source Index
// subject: the canonical writer cannot tell a Data ID from a type ID by its
// text, and the Source Index already carries the relation's and the type's own
// declarations.
func TestSemanticAnchorsIncludeRelationTargetAndTypeUnderlying(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/reference-tokens.tei")
	if err != nil {
		t.Fatalf("fixture is required for this test: %v", err)
	}
	src := string(content)
	anchored, err := ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := map[string]struct {
		kind string
		id   string
	}{
		// The relation's target Data.
		"relation-target": {"semantic-relation-target", "customer.customer"},
		// The alias's underlying type.
		"type-underlying": {"semantic-type-underlying", "std.identifier"},
	}
	found := map[string]SubjectAnchor{}
	for _, anchor := range anchored.Anchors {
		for role, expected := range want {
			if anchor.Kind != expected.kind {
				continue
			}
			if anchor.ID != expected.id {
				continue
			}
			found[role] = anchor
		}
	}
	for role, expected := range want {
		anchor, ok := found[role]
		if !ok {
			t.Errorf("the %s token is not anchored; got %+v", role, anchored.Anchors)
			continue
		}
		start, end := anchor.Anchor.Start.Offset, anchor.Anchor.End.Offset
		if start < 0 || end > len(src) || start >= end {
			t.Errorf("%s: range [%d,%d) is not a name inside the source", role, start, end)
			continue
		}
		if src[start:end] != expected.id {
			t.Errorf("%s: range [%d,%d) holds %q, want %q",
				role, start, end, src[start:end], expected.id)
		}
	}
}

// The relation and the type are declared where they are written; only the
// identities they name are references.
func TestSemanticAnchorRelationAndTypeAreNotConfusedWithTheirReferences(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/reference-tokens.tei")
	if err != nil {
		t.Fatalf("fixture is required for this test: %v", err)
	}
	anchored, err := ParseSemanticFileAnchored(string(content))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	declarations := map[string]int{}
	for _, anchor := range anchored.Anchors {
		declarations[anchor.Kind+"|"+anchor.ID]++
	}
	if declarations["semantic-relation|sales.order.customer"] != 1 {
		t.Errorf("the relation is not declared exactly once: %+v", declarations)
	}
	if declarations["semantic-type|sales.order_id"] != 1 {
		t.Errorf("the type is not declared exactly once: %+v", declarations)
	}
	// The referenced Data is not declared by this file.
	if declarations["semantic-data|customer.customer"] != 0 {
		t.Errorf("the relation's target was reported as declared here: %+v", declarations)
	}
}
