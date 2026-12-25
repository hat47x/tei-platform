package dslsurface

import (
	"strings"
	"testing"
)

func mustRead(t *testing.T, src string) []Form {
	t.Helper()
	forms, err := Read([]byte(src))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return forms
}

func TestReadIndentationNestsChildren(t *testing.T) {
	forms := mustRead(t, `rule sales.order_line.quantity_positive
  attribute sales.order_line.quantity
  is positive
`)
	if len(forms) != 1 {
		t.Fatalf("got %d top-level forms, want 1", len(forms))
	}
	f := forms[0]
	if head, _ := f.Head(); head != "rule" {
		t.Fatalf("head = %q", head)
	}
	args := f.LineArgs()
	if len(args) != 1 || args[0].Text != "sales.order_line.quantity_positive" {
		t.Fatalf("args = %v", args)
	}
	block := f.BlockLines()
	if len(block) != 2 {
		t.Fatalf("block lines = %d, want 2", len(block))
	}
	if h, _ := block[0].Head(); h != "attribute" {
		t.Fatalf("first key = %q", h)
	}
	if h, _ := block[1].Head(); h != "is" {
		t.Fatalf("second key = %q", h)
	}
}

func TestReadSpansLineAndColumn(t *testing.T) {
	src := "namespace sales\n\ndata Order\n  attribute id std.id\n"
	forms := mustRead(t, src)
	if len(forms) != 2 {
		t.Fatalf("forms = %d", len(forms))
	}
	if forms[0].Line != 1 || forms[0].Col != 1 {
		t.Fatalf("namespace at %d:%d", forms[0].Line, forms[0].Col)
	}
	data := forms[1]
	if data.Line != 3 || data.Col != 1 {
		t.Fatalf("data at %d:%d", data.Line, data.Col)
	}
	if got := src[data.Span.Start:data.Span.End]; !strings.HasPrefix(got, "data Order") {
		t.Fatalf("data span covers %q", got)
	}
	// The declaration span grows to the end of its last child line.
	if got := src[data.Span.Start:data.Span.End]; !strings.Contains(got, "std.id") {
		t.Fatalf("parent span does not cover the child line: %q", got)
	}
	child := data.BlockLines()[0]
	if child.Line != 4 || child.Col != 3 {
		t.Fatalf("child at %d:%d", child.Line, child.Col)
	}
}

func TestReadColonIsAWordSeparator(t *testing.T) {
	forms := mustRead(t, "rule sales.r:\n  subject: sales.order\n  is: positive\n")
	f := forms[0]
	if args := f.LineArgs(); len(args) != 1 || args[0].Text != "sales.r" {
		t.Fatalf("args = %v", args)
	}
	keys := f.BlockLines()
	for i, want := range []string{"subject", "is"} {
		if h, _ := keys[i].Head(); h != want {
			t.Fatalf("key %d = %q, want %q", i, h, want)
		}
		if vals := keys[i].LineArgs(); len(vals) != 1 {
			t.Fatalf("key %q values = %v", want, vals)
		}
	}
}

func TestReadLiteralsAndCollections(t *testing.T) {
	forms := mustRead(t, "x -5 3.5 \"text\" true nil\n")
	f := forms[0]
	kids := f.LineArgs()
	kinds := []FormKind{FormNumber, FormNumber, FormString, FormTruth, FormNil}
	for i, want := range kinds {
		if kids[i].Kind != want {
			t.Fatalf("child %d kind = %s, want %s", i, kids[i].Kind, want)
		}
	}
	if kids[2].Text != "text" {
		t.Fatalf("string text = %q", kids[2].Text)
	}

	vec := mustRead(t, "[1 \"two\" three]\n")[0]
	if vec.Kind != FormVector || len(vec.Children) != 3 {
		t.Fatalf("vector = %+v", vec)
	}
	mp := mustRead(t, "{ a 1 b 2 }\n")[0]
	if mp.Kind != FormMap || len(mp.Children) != 4 {
		t.Fatalf("map = %+v", mp)
	}
}

func TestReadCommentsAreIgnored(t *testing.T) {
	forms := mustRead(t, "; a comment\nnamespace sales ; trailing\ndata Order\n  ; inner comment\n  attribute id std.id\n")
	if len(forms) != 2 {
		t.Fatalf("forms = %d", len(forms))
	}
	if bl := forms[1].BlockLines(); len(bl) != 1 {
		t.Fatalf("block lines = %d", len(bl))
	}
}

func TestReadRefusesUnclosedGroup(t *testing.T) {
	_, err := Read([]byte("data Order (attribute id std.id\n"))
	ds, ok := err.(*Diagnostics)
	if !ok || len(ds.Items) == 0 {
		t.Fatalf("err = %v", err)
	}
	if ds.Items[0].Code != "E_UNCLOSED" {
		t.Fatalf("code = %s", ds.Items[0].Code)
	}
}

func TestReadRefusesUnexpectedClose(t *testing.T) {
	_, err := Read([]byte("data Order )\n"))
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_UNEXPECTED_CLOSE" {
		t.Fatalf("err = %v", err)
	}
}

func TestReadRefusesTabIndent(t *testing.T) {
	_, err := Read([]byte("namespace sales\n\tdata Order\n"))
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_TAB" || ds.Items[0].Line != 2 {
		t.Fatalf("err = %v", err)
	}
}

func TestReadRefusesIndentedTopLevel(t *testing.T) {
	_, err := Read([]byte("  namespace sales\n"))
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_INDENT" {
		t.Fatalf("err = %v", err)
	}
}

func TestReadIgnoresUTF8BOM(t *testing.T) {
	forms := mustRead(t, "\ufeffnamespace sales\ndata OrderLine\n  attribute quantity std.decimal\n")
	if len(forms) != 2 {
		t.Fatalf("forms = %d", len(forms))
	}
	if head, _ := forms[0].Head(); head != "namespace" {
		t.Fatalf("head = %q; a BOM is not part of the first symbol", head)
	}
}

func TestReadHandlesCRLF(t *testing.T) {
	forms := mustRead(t, "namespace sales\r\ndata Order\r\n  attribute id std.id\r\n")
	if len(forms) != 2 {
		t.Fatalf("forms = %d", len(forms))
	}
	if len(forms[1].BlockLines()) != 1 {
		t.Fatalf("children = %d", len(forms[1].BlockLines()))
	}
}

func TestReadIsDeterministic(t *testing.T) {
	src := []byte("namespace sales\ndata Order\n  attribute id std.id\n  relation lines to sales.order_line many\n    key sales.order.id -> sales.order_line.order_id\n")
	a := mustRead(t, string(src))
	b := mustRead(t, string(src))
	if len(a) != len(b) {
		t.Fatalf("lengths differ")
	}
	if a[0].String() != b[0].String() || a[1].String() != b[1].String() {
		t.Fatalf("forms differ: %s vs %s", a[0].String(), b[0].String())
	}
}
