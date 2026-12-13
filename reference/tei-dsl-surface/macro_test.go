package dslsurface

import (
	"strings"
	"testing"
)

func TestMacroExpansionInheritsCallSitePosition(t *testing.T) {
	src := `namespace sales

macro defline
  params target
  template
    data $target
      attribute quantity std.decimal

defline OrderLine
`
	forms, err := Read([]byte(src))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	expanded, diags := expandMacros(forms)
	if len(diags) > 0 {
		t.Fatalf("expand: %v", (&Diagnostics{Items: diags}).Error())
	}
	// One namespace form and one expanded data form; the macro definition is
	// not part of the lowered surface.
	if len(expanded) != 2 {
		t.Fatalf("expanded forms = %d, want 2", len(expanded))
	}
	call := forms[len(forms)-1]
	if expanded[1].Line != call.Line || expanded[1].Col != call.Col {
		t.Fatalf("expanded data at %d:%d, call at %d:%d", expanded[1].Line, expanded[1].Col, call.Line, call.Col)
	}
	children := expanded[1].BlockLines()
	if len(children) != 1 {
		t.Fatalf("expanded children = %d", len(children))
	}
	if children[0].Line != call.Line || children[0].Col != call.Col {
		t.Fatalf("expanded attribute at %d:%d, call at %d:%d", children[0].Line, children[0].Col, call.Line, call.Col)
	}
	if got, _ := children[0].Head(); got != "attribute" {
		t.Fatalf("expanded child head = %q", got)
	}
}

func TestMacroSubstitutesParameters(t *testing.T) {
	src := `namespace sales
macro defpair
  params target name
  template
    data $target
      attribute $name std.decimal
defpair OrderLine quantity
`
	forms, err := Read([]byte(src))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	expanded, diags := expandMacros(forms)
	if len(diags) > 0 {
		t.Fatalf("expand: %v", (&Diagnostics{Items: diags}).Error())
	}
	data := expanded[1]
	if args := data.LineArgs(); len(args) != 1 || args[0].Text != "OrderLine" {
		t.Fatalf("data args = %v", args)
	}
	attr := data.BlockLines()[0]
	if args := attr.LineArgs(); len(args) != 2 || args[0].Text != "quantity" {
		t.Fatalf("attribute args = %v", args)
	}
}

func TestMacroArgumentCountRefused(t *testing.T) {
	_, err := Read([]byte(`namespace sales
macro defpair
  params target name
  template
    data $target
      attribute $name std.decimal
defpair OrderLine
`))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	forms, _ := Read([]byte(`namespace sales
macro defpair
  params target name
  template
    data $target
      attribute $name std.decimal
defpair OrderLine
`))
	_, diags := expandMacros(forms)
	if len(diags) == 0 || diags[0].Code != "E_MACRO_ARGS" {
		t.Fatalf("diags = %v", diags)
	}
	if diags[0].Line != 7 {
		t.Fatalf("macro error line = %d, want 7", diags[0].Line)
	}
}

func TestMacroInsideMacroIsRefused(t *testing.T) {
	forms, err := Read([]byte(`namespace sales
macro defouter
  params target
  template
    definner $target
macro definner
  params target
  template
    data $target
      attribute id std.text
defouter OrderLine
`))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	expanded, diags := expandMacros(forms)
	if len(diags) > 0 {
		t.Fatalf("expand: %v", diags)
	}
	// definner is expanded as a declaration call after the one-pass expansion;
	// the lowered surface refuses the unknown head instead of expanding twice.
	w, err := Lower(expanded)
	if err == nil {
		t.Fatalf("lower accepted a nested macro call: %s", mustJSON(t, w.Namespace))
	}
	if !strings.Contains(err.Error(), "E_UNKNOWN_HEAD") {
		t.Fatalf("error = %v", err)
	}
}

func TestDuplicateMacroRefused(t *testing.T) {
	forms, err := Read([]byte(`namespace sales
macro defline
  params target
  template
    data $target
      attribute id std.text
macro defline
  params target
  template
    data $target
      attribute id std.text
`))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	_, diags := expandMacros(forms)
	if len(diags) == 0 || diags[0].Code != "E_DUPLICATE_MACRO" {
		t.Fatalf("diags = %v", diags)
	}
}
