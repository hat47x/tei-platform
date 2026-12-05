package syntax

import (
	"os"
	"testing"
)

// A relation's `key a -> b` names two attributes that are declared elsewhere.
// The value parser reads them into semantic.Relation.Keys; the anchor pass used
// to read past them with skipSemanticRelationKeys, which discarded both tokens.
// The Source Index therefore knew where an attribute is declared and where a
// rule reads it, but not where a relation joins on it — and a rename of either
// side of the join had no use site to update.
//
// The expectation is written from the fixture's text: each named attribute, that
// it is a usage rather than a declaration, and the exact bytes it spans.
func TestSemanticAnchorsIncludeRelationKeyUsageSites(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/relation-key-usage.tei")
	if err != nil {
		t.Fatalf("fixture is required for this test: %v", err)
	}
	src := string(content)
	anchored, err := ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// The fixture declares one relation with two key mappings, so four
	// attributes are named by the keys.
	want := []string{
		"sales.order.customer_id",
		"customer.customer.customer_id",
		"sales.order.line_no",
		"customer.customer.line_no",
	}
	usages := map[string]SubjectAnchor{}
	for _, anchor := range anchored.Anchors {
		if !anchor.Usage || anchor.Kind != "semantic-attribute" {
			continue
		}
		usages[anchor.ID] = anchor
	}
	for _, id := range want {
		anchor, ok := usages[id]
		if !ok {
			t.Errorf("the relation key's attribute %s is not anchored as a usage; got %+v", id, usages)
			continue
		}
		start, end := anchor.Anchor.Start.Offset, anchor.Anchor.End.Offset
		if start < 0 || end > len(src) || start >= end {
			t.Errorf("%s: range [%d,%d) is not a name inside the source", id, start, end)
			continue
		}
		if src[start:end] != id {
			t.Errorf("%s: range [%d,%d) holds %q", id, start, end, src[start:end])
		}
	}
	if len(usages) != len(want) {
		t.Errorf("usage anchors=%d, want %d; got %+v", len(usages), len(want), usages)
	}
}

// The attribute a relation key names is a reference to it, not a second
// declaration of it. A consumer that counts declarations must not see it.
func TestSemanticAnchorRelationKeyIsAUsageNotADeclaration(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/relation-key-usage.tei")
	if err != nil {
		t.Fatalf("fixture is required for this test: %v", err)
	}
	anchored, err := ParseSemanticFileAnchored(string(content))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	declarations := map[string]int{}
	for _, anchor := range anchored.Anchors {
		if anchor.Usage {
			continue
		}
		declarations[anchor.Kind+"|"+anchor.ID]++
	}
	// The key names customer.customer.customer_id, which the fixture does not
	// declare. It must not appear as a declaration.
	if declarations["semantic-attribute|customer.customer.customer_id"] != 0 {
		t.Fatalf("a key's target attribute was reported as declared: %+v", declarations)
	}
	// The relation itself is declared exactly once.
	if declarations["semantic-relation|sales.order.customer"] != 1 {
		t.Fatalf("the relation is not declared exactly once: %+v", declarations)
	}
}
