package dslsurface

import (
	"encoding/json"
	"strings"
	"testing"
)

// The bracket-optional surface has two spellings for a Data declaration: the
// indentation spelling and the parenthesized spelling. Inside a Markdown `tei`
// region both must lower to the same Namespace, so a source moved into the
// product's Markdown authoring form keeps its meaning.
func TestFencedParenSpellingMatchesIndentedSpelling(t *testing.T) {
	indented := "namespace demo\n\ndata OrderLine\n  attribute quantity std.decimal\n  attribute unitPrice std.money\n"
	parenthesized := "namespace demo\n\n(data OrderLine (attribute quantity std.decimal) (attribute unitPrice std.money))\n"

	lower := func(source string) *Workspace {
		t.Helper()
		w, err := LowerMarkdown("probe.tei.md", "```tei\n"+source+"```\n")
		if err != nil {
			t.Fatalf("lower fenced source: %v\nsource:\n%s", err, source)
		}
		return w
	}

	fromIndent := lower(indented)
	fromParen := lower(parenthesized)
	if len(fromIndent.Namespace.Data) != 1 || len(fromParen.Namespace.Data) != 1 {
		t.Fatalf("data counts differ: indented=%d paren=%d", len(fromIndent.Namespace.Data), len(fromParen.Namespace.Data))
	}

	a, err := json.Marshal(fromIndent.Namespace)
	if err != nil {
		t.Fatalf("marshal indented: %v", err)
	}
	b, err := json.Marshal(fromParen.Namespace)
	if err != nil {
		t.Fatalf("marshal paren: %v", err)
	}
	if string(a) != string(b) {
		t.Fatalf("the two spellings lower to different namespaces:\nindented=%s\nparen=%s", a, b)
	}
}

// A bracket group that spans physical lines is one Data, not one per line: the
// reader joins the group before lowering. (The multiline spelling uses [ ]; the
// parenthesized spelling is single-line.)
func TestFencedMultilineBracketGroupIsOneData(t *testing.T) {
	multiline := "namespace demo\n\ndata OrderLine [\n  attribute quantity std.decimal\n  attribute unitPrice std.money\n]\n"
	w, err := LowerMarkdown("probe.tei.md", "```tei\n"+multiline+"```\n")
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(w.Namespace.Data) != 1 {
		t.Fatalf("data = %d, want 1", len(w.Namespace.Data))
	}
	if len(w.Namespace.Data[0].Attributes) != 2 {
		t.Fatalf("attributes = %d, want 2", len(w.Namespace.Data[0].Attributes))
	}
	if !strings.HasPrefix(string(w.Namespace.Data[0].ID), "demo.") {
		t.Fatalf("data id = %q", w.Namespace.Data[0].ID)
	}
}
