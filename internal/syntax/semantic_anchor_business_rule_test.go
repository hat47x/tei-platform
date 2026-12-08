package syntax

import (
	"os"
	"testing"
)

// A candidate-key's `field` and a functional-dependency's `determinant` /
// `dependent` name attributes that are declared elsewhere. The value parser
// reads them into semantic.CandidateKey.Attributes and
// semantic.FunctionalDependency.Determinants/Dependents; the anchor pass used
// to read past them with skipSemanticBusinessRuleBody, which discarded the
// tokens. The Source Index therefore knew where an attribute is declared, where
// a rule reads it, and where a relation joins on it, but not where a business
// rule constrains it.
//
// The expectation is written from the fixture's text: each named attribute, that
// it is a usage rather than a declaration, and the exact bytes it spans.
func TestSemanticAnchorsIncludeBusinessRuleUsageSites(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/business-rule-usage.tei")
	if err != nil {
		t.Fatalf("fixture is required for this test: %v", err)
	}
	src := string(content)
	anchored, err := ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := []string{
		"sales.order.order_id",
		"sales.order.customer_id",
		"sales.order.total",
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
			t.Errorf("the business rule's attribute %s is not anchored as a usage; got %+v", id, usages)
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

// The business rules themselves are declared where they are written; only the
// attributes they name are usages.
func TestSemanticAnchorBusinessRuleIsAUsageNotADeclaration(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/business-rule-usage.tei")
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
	// The two rules are declared once each. Their IDs are normalized to
	// snake_case segments, so the expectation names the normalized form the
	// anchor carries rather than the symbol as written.
	if declarations["semantic-candidate-key|sales.order.order_id_key"] != 1 {
		t.Fatalf("the candidate key is not declared exactly once: %+v", declarations)
	}
	if declarations["semantic-functional-dependency|sales.order.customer_determines_total"] != 1 {
		t.Fatalf("the functional dependency is not declared exactly once: %+v", declarations)
	}
}
