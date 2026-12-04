package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

const maxLengthSource = `namespace school

data Student {
    attribute studentCode type std.text max-length 20
    attribute name type std.text
}
`

// A declared width is captured on the attribute; an attribute without one keeps
// a nil pointer. The two cases are asserted together so a change that makes "no
// declaration" look like "declared zero" fails here.
func TestSemanticAttributeMaxLengthIsOptional(t *testing.T) {
	ns, err := syntax.NewParser(maxLengthSource).ParseSemanticFile()
	if err != nil {
		t.Fatalf("max-length did not parse: %v", err)
	}
	if len(ns.Data) != 1 || len(ns.Data[0].Attributes) != 2 {
		t.Fatalf("unexpected parsed data: %+v", ns.Data)
	}
	attributes := map[string]*int{}
	for _, attribute := range ns.Data[0].Attributes {
		attributes[attribute.Symbol] = attribute.MaxLength
	}
	if got := attributes["studentCode"]; got == nil || *got != 20 {
		t.Fatalf("studentCode maxLength=%v, want 20", got)
	}
	// The second attribute declares none: a reader must not invent one.
	if got := attributes["name"]; got != nil {
		t.Fatalf("an undeclared maxLength became %v", *got)
	}
}

// A width that is not a positive whole number is refused. Accepting zero would
// make "declared zero" and "declared nothing" the same, and a non-number is not
// a width at all.
func TestSemanticAttributeMaxLengthRejectsANonWidth(t *testing.T) {
	for _, tc := range []struct {
		name   string
		clause string
	}{
		{"zero", "max-length 0"},
		{"negative", "max-length -3"},
		{"word", "max-length wide"},
		{"fraction", "max-length 2.5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "namespace school\n\ndata Student {\n    attribute code type std.text " + tc.clause + "\n}\n"
			_, err := syntax.NewParser(src).ParseSemanticFile()
			if err == nil {
				t.Fatalf("%q was accepted", tc.clause)
			}
			if !strings.Contains(err.Error(), "positive whole number") {
				t.Fatalf("%q error=%v, want it to say the width must be positive", tc.clause, err)
			}
		})
	}
}

// Declaring the width twice is a Source error, not a last-one-wins merge. Two
// widths in one item means the author wrote something they did not mean.
func TestSemanticAttributeMaxLengthRejectsADuplicate(t *testing.T) {
	src := "namespace school\n\ndata Student {\n    attribute code type std.text max-length 10 max-length 20\n}\n"
	_, err := syntax.NewParser(src).ParseSemanticFile()
	if err == nil {
		t.Fatal("a duplicate max-length was accepted")
	}
	if !strings.Contains(err.Error(), "duplicate max-length") {
		t.Fatalf("error=%v, want it to name the duplicate", err)
	}
}
