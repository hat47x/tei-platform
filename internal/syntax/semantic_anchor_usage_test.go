package syntax

import (
	"os"
	"testing"
)

// The validation body names the attribute it reads. That token is a usage site,
// not a declaration, and it has to be anchored or a rename cannot list where an
// identifier is referenced.
func TestSemanticAnchorsIncludeValidationUsageSites(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/validation-usage.tei")
	if err != nil {
		t.Skipf("fixture not present: %v", err)
	}
	anchored, err := ParseSemanticFileAnchored(string(content))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	type site struct {
		kind   string
		id     string
		offset int
	}
	var got []site
	for _, anchor := range anchored.Anchors {
		got = append(got, site{anchor.Kind, anchor.ID, anchor.Anchor.Start.Offset})
	}
	// The rule declares itself, and reads one attribute and one relation.
	want := map[string]bool{
		"semantic-validation|sales.order_line.quantity_positive": false,
		"semantic-attribute|sales.order_line.quantity":           false,
		"semantic-validation|sales.order.lines.line_no_unique":   false,
		"semantic-relation|sales.order.lines":                    false,
		"semantic-attribute|sales.order_line.line_number":        false,
	}
	for _, s := range got {
		key := s.kind + "|" + s.id
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for key, found := range want {
		if !found {
			t.Errorf("anchor %s missing; got %+v", key, got)
		}
	}
}
