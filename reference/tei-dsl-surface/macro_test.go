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

// A template may invoke another macro. Expansion continues until no macro call
// remains, so the nested declaration is generated and lowered once.
func TestMacroInsideMacroExpands(t *testing.T) {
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
	w, err := Lower(expanded)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(w.Namespace.Data) != 1 || string(w.Namespace.Data[0].ID) != "sales.order_line" {
		t.Fatalf("data = %+v", w.Namespace.Data)
	}
}

// Two macro calls that generate the same declaration are a duplicate
// declaration, not a second identity.
func TestMacroGeneratedDuplicateIsRefused(t *testing.T) {
	forms, err := Read([]byte(`namespace sales
macro defline
  params target
  template
    data $target
      attribute id std.text
defline OrderLine
defline OrderLine
`))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	expanded, diags := expandMacros(forms)
	if len(diags) > 0 {
		t.Fatalf("expand: %v", diags)
	}
	_, err = Lower(expanded)
	if err == nil {
		t.Fatalf("duplicate macro-generated data was accepted")
	}
	if !strings.Contains(err.Error(), "E_DUPLICATE_ID") {
		t.Fatalf("err = %v", err)
	}
}

// A macro that calls itself, directly or through another macro, does not
// expand forever; the surface refuses it after a bounded number of rounds.
func TestRecursiveMacroIsRefused(t *testing.T) {
	for _, source := range []string{
		`namespace sales
macro loop
  params target
  template
    loop $target
loop OrderLine
`,
		`namespace sales
macro first
  params target
  template
    second $target
macro second
  params target
  template
    first $target
first OrderLine
`,
	} {
		forms, err := Read([]byte(source))
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		_, diags := expandMacros(forms)
		if len(diags) != 1 || diags[0].Code != "E_MACRO_RECURSION" {
			t.Fatalf("diags = %v for %q", diags, source)
		}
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
