package dslsurface

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// producedDiagnosticCases adds producing cases for diagnostic codes that were
// only mentioned by other unit tests of this package. It is the second half of
// the catalogue: diagnostics_catalogue_test.go holds the guard and the first
// 67 cases, and this file covers the remaining 26. Keep the two files' code
// lists disjoint: the guard unions this map.
var producedDiagnosticCases = map[string]func(t *testing.T) *Diagnostics{
	"E_CANDIDATE_KEY_FIELD": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\n"+
			"data D\n  attribute a std.text\n  candidate-key K\n    field missing\n")
	},
	"E_DATA_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata OrderLine\n")
	},
	"E_DUPLICATE_ALIAS": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.text\n"+
			"map qty as demo.d.a\nmap qty as demo.d.a\n")
	},
	"E_DUPLICATE_ID": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.text\n  attribute a std.text\n")
	},
	"E_DUPLICATE_IMPLEMENTATION": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\noperator demo.o\n  takes value: number\n"+
			"implement demo.o use tei.number.within\nimplement demo.o use tei.number.at-most\n")
	},
	"E_DUPLICATE_MACRO": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\n"+
			"macro m\n  params p\n  template\n    data $p\n"+
			"macro m\n  params p\n  template\n    data $p\n")
	},
	"E_EXAMPLE_DATA": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
		_, _, err := w.CheckExamples([]ExampleTable{{
			Data:    "demo.unknown",
			Headers: []string{"qty"},
			Rows:    [][]string{{"5"}},
		}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_FUNCTIONAL_DEPENDENCY_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.text\n"+
			"  functional-dependency FD\n    determinant a\n")
	},
	"E_IMPLEMENT_OPERATOR": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\nimplement demo.nope use tei.number.within\n")
	},
	"E_MACRO_ARGS": func(t *testing.T) *Diagnostics {
		return ExpandError(t, "namespace demo\nmacro m\n  params p\n  template\n    data $p\nm\n")
	},
	"E_MACRO_EXPLOSION": func(t *testing.T) *Diagnostics {
		// One call expands to more forms than the expansion limit allows.
		lines := strings.Repeat("    data X\n", maxMacroForms+10)
		src := "namespace demo\nmacro m\n  params p\n  template\n" + lines + "m D\n"
		return ExpandError(t, src)
	},
	"E_MACRO_RECURSION": func(t *testing.T) *Diagnostics {
		return ExpandError(t, "namespace demo\nmacro m\n  params p\n  template\n    m $p\nm D\n")
	},
	"E_MAP_ALIAS": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.text\nmap Qty as demo.d.a\n")
	},
	"E_MAP_TARGET": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.text\nmap qty as Qty\n")
	},
	"E_DATA_TABLE_PARSE": func(t *testing.T) *Diagnostics {
		_, dgs := ReadDataTables("<!-- tei: data D in demo -->\n| attribute | type |\n| --- | --- |\n| a | string |\n")
		return &Diagnostics{Items: dgs}
	},
	"E_MARKDOWN_SCAN": func(t *testing.T) *Diagnostics {
		_, dgs := ReadDataTables("```tei\nnamespace demo\n")
		if len(dgs) == 0 {
			t.Fatalf("an unclosed markdown fence was accepted")
		}
		return &Diagnostics{Items: dgs}
	},
	"E_MULTILINE_CLOSE": func(t *testing.T) *Diagnostics {
		return ReadError(t, "namespace demo\ndata OrderLine [\n  (x\n]\n")
	},
	"E_OPERATOR_UNKNOWN": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.decimal\n"+
			"rule demo.d.r\n  demo.d.a is bogus\n")
	},
	"E_PROJECT_EXAMPLE_EXPECTING": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
		_, err := ProjectExamples(w, []ExampleTable{{
			Data:         "demo.pair",
			Headers:      []string{"qty"},
			Rows:         [][]string{{"5"}},
			Expectations: []ExampleExpectation{{Rule: "demo.pair.qty_positive", Row: -1, Expect: "satisfied"}},
		}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_PROJECT_GROUPED": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "groups.demo.dsl"))
		_, err := ProjectMarkdown(w)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_ROLE_SHAPE": func(t *testing.T) *Diagnostics {
		w := &Workspace{Roles: []RoleBinding{{Subject: "demo.x", Role: RoleExample}}}
		ds := ValidateRoles(w)
		if len(ds) == 0 {
			t.Fatalf("role without keys was accepted")
		}
		return &Diagnostics{Items: ds}
	},
	"E_ROLE_SUBJECT": func(t *testing.T) *Diagnostics {
		w := &Workspace{Roles: []RoleBinding{{Subject: "NotCanonical", Role: RoleType}}}
		ds := ValidateRoles(w)
		if len(ds) == 0 {
			t.Fatalf("non-canonical role subject was accepted")
		}
		return &Diagnostics{Items: ds}
	},
	"E_ROWS_DATA_ID": func(t *testing.T) *Diagnostics {
		return rowsError(t, `{"notqualified": []}`)
	},
	"E_RULE_RELATION": func(t *testing.T) *Diagnostics {
		w, err := lowerSource(t, "namespace demo\ndata D\n  attribute a std.decimal\n"+
			"rule demo.d.r\n  demo.d.a is unique per demo.nope\n")
		if err != nil {
			t.Fatalf("lower: %v", err)
		}
		rows := Rows{"demo.d": RowSet{Rows: []Row{{"demo.d.a": {Kind: ValueNumber, Number: 1}}}, Coverage: CoverageComplete}}
		_, err = w.Decide("demo.d.r", rows)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_RULE_SCOPE": func(t *testing.T) *Diagnostics {
		w, err := lowerSource(t, "namespace demo\ndata D\n  attribute a std.decimal\n"+
			"operator demo.o\n  takes value: number of each row\nimplement demo.o use tei.number.every-at-most\n"+
			"rule demo.d.r\n  demo.d.a is demo.o\n")
		if err != nil {
			t.Fatalf("lower: %v", err)
		}
		rows := Rows{"demo.d": RowSet{Rows: []Row{{"demo.d.a": {Kind: ValueNumber, Number: 1}}}, Coverage: CoverageComplete}}
		_, err = w.Decide("demo.d.r", rows)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_TAB": func(t *testing.T) *Diagnostics {
		return ReadError(t, "namespace sales\n\tdata Order\n")
	},
	"E_UNKNOWN_HEAD": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\nattribute a std.text\n")
	},
}

// TestProducedDiagnosticCasesProduceTheirCode runs every case above and
// requires the code it is registered under to appear in the diagnostics.
func TestProducedDiagnosticCasesProduceTheirCode(t *testing.T) {
	for code, produce := range producedDiagnosticCases {
		code, produce := code, produce
		t.Run(code, func(t *testing.T) {
			ds := produce(t)
			for _, item := range ds.Items {
				if item.Code == code {
					return
				}
			}
			t.Fatalf("diagnostics = %+v, want a code %s", ds.Items, code)
		})
	}
}

// ExpandError reads one source and returns the diagnostics the macro expansion raises.
func ExpandError(t *testing.T, src string) *Diagnostics {
	t.Helper()
	forms, err := Read([]byte(src))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	_, diags := expandMacros(forms)
	if len(diags) == 0 {
		t.Fatalf("no expansion diagnostics")
	}
	return &Diagnostics{Items: diags}
}

// ReadError reads one source and returns the diagnostics the reader raises.
func ReadError(t *testing.T, src string) *Diagnostics {
	t.Helper()
	_, err := Read([]byte(src))
	ds, ok := err.(*Diagnostics)
	if !ok {
		t.Fatalf("expected diagnostics, got %v", err)
	}
	return ds
}

var _ = fmt.Sprintf
