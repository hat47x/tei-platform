package dslsurface

import (
	"path/filepath"
	"strings"
	"testing"
)

// A bracket group may span physical lines; it unfolds to the indentation the
// reader already understands, so the two writings lower to one candidate.
func TestMultiLineBracketGroupLowersLikeIndentation(t *testing.T) {
	bracketed := `namespace sales
data OrderLine [
  attribute quantity std.integer
  attribute note std.text
]
`
	indented := `namespace sales
data OrderLine
  attribute quantity std.integer
  attribute note std.text
`
	a, err := lowerSource(t, bracketed)
	if err != nil {
		t.Fatalf("bracketed: %v", err)
	}
	b, err := lowerSource(t, indented)
	if err != nil {
		t.Fatalf("indented: %v", err)
	}
	if canonical(t, a) != canonical(t, b) {
		t.Fatalf("bracket group changed the candidate:\n%s\n%s", canonical(t, a), canonical(t, b))
	}
}

func TestMultiLineBracketGroupForARule(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine [
  attribute quantity std.integer
]
rule sales.order_line.quantity_positive [
  sales.order_line.quantity is positive
]
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(w.Rules) != 1 || w.Rules[0].Subject != "sales.order_line" {
		t.Fatalf("rules = %+v", w.Rules)
	}
	if len(w.Namespace.Data) != 1 || len(w.Namespace.Data[0].Attributes) != 1 {
		t.Fatalf("data = %+v", w.Namespace.Data)
	}
}

func TestMultiLineBracketNestedGroupExpands(t *testing.T) {
	forms, err := Read([]byte(`namespace sales
data OrderLine [
  data Inner [
    attribute quantity std.integer
  ]
]
`))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(forms) != 2 {
		t.Fatalf("forms = %d (namespace and outer data expected)", len(forms))
	}
	outer := forms[1]
	for _, child := range outer.Children {
		if !hasChildSymbol(child, "Inner") {
			continue
		}
		if hasChildSymbol(child, "attribute") {
			return
		}
		t.Fatalf("nested data has no attribute child: %+v", child.Children)
	}
	t.Fatalf("nested data was not unfolded as a child: %+v", outer.Children)
}

func hasChildSymbol(form Form, symbol string) bool {
	for _, child := range form.Children {
		if child.Kind == FormSymbol && child.Text == symbol {
			return true
		}
		if hasChildSymbol(child, symbol) {
			return true
		}
	}
	return false
}

func TestMultiLineBracketUnclosedIsRefused(t *testing.T) {
	_, err := Read([]byte(`namespace sales
data OrderLine [
  attribute quantity std.integer
`))
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_UNCLOSED" {
		t.Fatalf("err = %v", err)
	}
}

func TestMultiLineBracketTrailingTokenIsRefused(t *testing.T) {
	_, err := Read([]byte(`namespace sales
data OrderLine [
  attribute quantity std.integer
] data Other
`))
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_MULTILINE_CLOSE" {
		t.Fatalf("err = %v", err)
	}
}

// A bracket inside a string or a comment does not open a group.
func TestMultiLineBracketIgnoresStringsAndComments(t *testing.T) {
	forms, err := Read([]byte(`namespace sales
data OrderLine
  attribute note std.text description "[not a group"
  attribute other std.text ; [
`))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(forms) != 2 {
		t.Fatalf("forms = %d (namespace and data expected)", len(forms))
	}
}

// The existing fixture must keep reading the same way with the unfold step.
func TestMultiLineBracketLeavesFixturesAlone(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.order.dsl"), filepath.Join("fixtures", "sales.validation.dsl"))
	if len(w.Namespace.Data) != 2 || len(w.Rules) != 3 {
		t.Fatalf("data=%d rules=%d", len(w.Namespace.Data), len(w.Rules))
	}
	if strings.Count(canonical(t, w), "\"") == 0 {
		t.Fatalf("unexpected canonical output")
	}
}
