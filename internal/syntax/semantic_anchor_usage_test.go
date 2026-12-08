package syntax

import (
	"os"
	"testing"
)

// The validation body names the attribute and relation it reads. Those tokens
// are usage sites, not declarations, and they have to be anchored or nothing can
// say where an identifier is referenced.
//
// The expectation is written by hand from the fixture's text: what each anchor
// must be, whether it is a declaration or a usage, and the exact bytes it spans.
// Checking only Kind/ID would pass even if every anchor came back Usage=false or
// pointed at the wrong offset, which is the failure this test exists to catch.
func TestSemanticAnchorsIncludeValidationUsageSites(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/validation-usage.tei")
	if err != nil {
		t.Fatalf("fixture is required for this test: %v", err)
	}
	src := string(content)
	anchored, err := ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	type want struct {
		kind  string
		id    string
		usage bool
		text  string
	}
	// The two rules declare themselves; each body reads its subject(s).
	wants := []want{
		{"semantic-validation", "sales.order_line.quantity_positive", false, "sales.order_line.quantity_positive"},
		{"semantic-attribute", "sales.order_line.quantity", true, "sales.order_line.quantity"},
		{"semantic-validation", "sales.order.lines.line_no_unique", false, "sales.order.lines.line_no_unique"},
		{"semantic-relation", "sales.order.lines", true, "sales.order.lines"},
		{"semantic-attribute", "sales.order_line.line_number", true, "sales.order_line.line_number"},
	}

	index := map[string]SubjectAnchor{}
	for _, anchor := range anchored.Anchors {
		key := anchor.Kind + "|" + anchor.ID
		if _, seen := index[key]; !seen {
			index[key] = anchor
		}
	}
	for _, w := range wants {
		got, ok := index[w.kind+"|"+w.id]
		if !ok {
			t.Errorf("anchor %s %s missing", w.kind, w.id)
			continue
		}
		if got.Usage != w.usage {
			t.Errorf("%s %s: Usage=%v, want %v", w.kind, w.id, got.Usage, w.usage)
		}
		// The anchor must cover exactly the identifier text, not a wider span
		// and not an empty point.
		start, end := got.Anchor.Start.Offset, got.Anchor.End.Offset
		if start < 0 || end > len(src) || start >= end {
			t.Errorf("%s %s: range [%d,%d) is not a name inside the source", w.kind, w.id, start, end)
			continue
		}
		if src[start:end] != w.text {
			t.Errorf("%s %s: range [%d,%d) holds %q, want %q",
				w.kind, w.id, start, end, src[start:end], w.text)
		}
	}
}

// A declaration anchor answers "where is this defined"; a usage anchor answers
// "where is it read". The same subject has both when a rule reads it, and the
// two must not be the same anchor.
func TestSemanticAnchorSeparatesDeclarationFromUsage(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/validation-usage.tei")
	if err != nil {
		t.Fatalf("fixture is required for this test: %v", err)
	}
	anchored, err := ParseSemanticFileAnchored(string(content))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var usageCount int
	for _, anchor := range anchored.Anchors {
		if anchor.Usage {
			usageCount++
			if anchor.Kind != "semantic-attribute" && anchor.Kind != "semantic-relation" {
				t.Errorf("a usage anchor carries kind %q; only the two body members can be usages", anchor.Kind)
			}
		}
	}
	// The fixture's two rules read three subjects in total.
	if usageCount != 3 {
		t.Fatalf("usage anchors=%d, want 3", usageCount)
	}
	// No validation rule is ever a usage: a rule is declared where it is
	// written, and no other declaration reads a rule through this surface.
	for _, anchor := range anchored.Anchors {
		if anchor.Usage && anchor.Kind == "semantic-validation" {
			t.Errorf("a rule was reported as a usage: %+v", anchor)
		}
	}
}
