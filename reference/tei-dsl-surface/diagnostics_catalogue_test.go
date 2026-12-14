package dslsurface

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
)

// diagnosticPattern finds the diagnostic codes this package can emit.
var diagnosticPattern = regexp.MustCompile(`"(E_[A-Z_]+)"`)

// testFilePattern recognises unit tests of this package.
var testFileName = regexp.MustCompile(`_test\.go$`)

// TestDiagnosticCatalogueIsClassified holds the rule that a diagnostic code has
// a test that produces it (docs/adding-an-operator.md). Every code found in
// non-test sources must be produced by a case below, named by another unit test
// of this package, or listed in diagnosticNotYetExercised. The last list shrinks
// as cases are added; it exists so a new code cannot be added silently.
func TestDiagnosticCatalogueIsClassified(t *testing.T) {
	source := diagnosticCodesInSources(t)
	mentioned := codesMentionedInUnitTests(t)
	covered := map[string]bool{}
	for code := range mentioned {
		covered[code] = true
	}
	for code := range diagnosticCases {
		covered[code] = true
	}
	for code := range diagnosticNotYetExercised {
		covered[code] = true
	}
	var missing, stale []string
	for _, code := range source {
		if !covered[code] {
			missing = append(missing, code)
		}
	}
	for code := range covered {
		found := false
		for _, c := range source {
			if c == code {
				found = true
				break
			}
		}
		if !found {
			stale = append(stale, code)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("emitted but neither produced, mentioned, nor listed: %v", missing)
	}
	if len(stale) > 0 {
		t.Fatalf("classified but no source emits them: %v", stale)
	}
}

// TestDiagnosticCasesProduceTheirCode runs every producing case and requires the
// code it is registered under to appear in the diagnostics.
func TestDiagnosticCasesProduceTheirCode(t *testing.T) {
	for code, produce := range diagnosticCases {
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

// diagnosticCases triggers each code from a small bad input. A case returns the
// diagnostics a caller would observe.
var diagnosticCases = map[string]func(t *testing.T) *Diagnostics{
	"E_ATTRIBUTE_MODIFIER": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.text bogus\n")
	},
	"E_TAKES_MODIFIER": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\noperator demo.o\n  takes value: number bogus\n")
	},
	"E_RULE_IS": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.decimal\nrule demo.d.r\n  demo.d.a is 1\n")
	},
	"E_ATTRIBUTE_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute\n")
	},
	"E_TYPE_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ntype T\n")
	},
	"E_UNKNOWN_KEY": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  bogus line\n")
	},
	"E_RELATION_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  relation\n")
	},
	"E_MAX_LENGTH": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.text max-length 1.5\n")
	},
	"E_TAKES_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\noperator demo.o\n  takes value\n")
	},
	"E_IMPLEMENT_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\noperator o\nimplement o\n")
	},
	"E_STRING": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.text value \"unterminated\n")
	},
	"E_MAP_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\nmap a\n")
	},
	"E_RULE_UNKNOWN": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
		_, err := w.Decide("demo.no.such_rule", Rows{})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_ROWS_JSON": func(t *testing.T) *Diagnostics {
		dir := t.TempDir()
		path := filepath.Join(dir, "rows.json")
		if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		_, err := LoadRowsFile(path)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
}

// diagnosticNotYetExercised lists codes that no case above produces yet. An
// entry that gains a case must be removed from here.
var diagnosticNotYetExercised = map[string]string{
	"E_ATTRIBUTE_MODIFIER":          "attribute modifier shape",
	"E_CANDIDATE_KEY_FIELD":         "candidate-key field line",
	"E_CANDIDATE_KEY_SHAPE":         "candidate-key declaration shape",
	"E_CARDINALITY":                 "relation cardinality",
	"E_DATA_NAMESPACE":              "data id outside its namespace",
	"E_DATA_SHAPE":                  "data declaration shape",
	"E_DECLARATION":                 "declaration in an unexpected place",
	"E_DATA_TABLE_ATTRIBUTE":        "data table attribute row",
	"E_DATA_TABLE_DATA":             "data table data declaration",
	"E_DUPLICATE_ALIAS":             "duplicate map alias",
	"E_DUPLICATE_ID":                "duplicate declaration id",
	"E_DUPLICATE_IMPLEMENTATION":    "duplicate implementation selection",
	"E_DUPLICATE_MACRO":             "duplicate macro name",
	"E_EXAMPLE_CELL":                "example table cell shape",
	"E_EXAMPLE_DATA":                "example table data name",
	"E_EXAMPLE_DECIDE":              "example expectation cannot be decided",
	"E_EXAMPLE_ITEM":                "example item without rows",
	"E_EXAMPLE_ROW":                 "example table row shape",
	"E_EXAMPLE_RULE":                "example names an unknown rule",
	"E_EXAMPLE_TABLE":               "example markdown table shape",
	"E_FLAG_SHAPE":                  "refutes/confirms shape",
	"E_FUNCTIONAL_DEPENDENCY_SHAPE": "functional-dependency shape",
	"E_IMPLEMENT_OPERATOR":          "selection of an undeclared operator",
	"E_INPUT_UNBOUND":               "operator input the rule did not bind",
	"E_INPUT_UNKNOWN":               "rule input name the operator does not declare",
	"E_KEY_LINE":                    "candidate-key body line",
	"E_MACRO_ARGS":                  "macro parameter list",
	"E_MACRO_EXPLOSION":             "macro expansion size guard",
	"E_MACRO_RECURSION":             "macro recursion guard",
	"E_MACRO_SHAPE":                 "macro declaration shape",
	"E_MAP_ALIAS":                   "map alias shape",
	"E_MAP_TARGET":                  "map target is not canonical",
	"E_MARKDOWN_SCAN":               "markdown fence scan",
	"E_MULTILINE_CLOSE":             "parenthesised group close",
	"E_NAMESPACE":                   "namespace declaration",
	"E_NO_IMPLEMENTATION":           "selected implementation not provided",
	"E_OPERATION":                   "operator implementation error",
	"E_OPERATOR_INPUT_TYPE":         "operator input type",
	"E_OPERATOR_SHAPE":              "operator declaration shape",
	"E_OPERATOR_UNKNOWN":            "rule names an undeclared operator",
	"E_PROJECT_ATTRIBUTE":           "projection of an invalid attribute",
	"E_PROJECT_DATA":                "projection of an invalid data",
	"E_PROJECT_EXAMPLE_DATA":        "projection of an invalid example data",
	"E_PROJECT_EXAMPLE_EXPECTING":   "projection of an invalid expectation",
	"E_PROJECT_EXAMPLE_ITEM":        "projection of an invalid example item",
	"E_PROJECT_GROUPED":             "projection of a grouped rule",
	"E_PROJECT_NAMESPACE":           "projection of an empty namespace",
	"E_PROJECT_RELATION":            "projection of an invalid relation",
	"E_PROJECT_RULE":                "projection of an invalid rule",
	"E_PROJECT_TYPE":                "projection of an invalid type",
	"E_RELATION_KEY":                "relation key shape",
	"E_RELATION_TARGET":             "relation target",
	"E_ROLE_SHAPE":                  "role projection shape",
	"E_ROLE_SUBJECT":                "role subject",
	"E_ROW_ATTRIBUTE":               "row attribute id",
	"E_ROW_CSV":                     "csv row shape",
	"E_ROW_DATA":                    "row data id",
	"E_ROW_TYPE":                    "row cell type",
	"E_ROWS_ATTRIBUTE_ID":           "row set attribute id",
	"E_ROWS_CELL":                   "row set cell shape",
	"E_ROWS_COVERAGE":               "row set coverage",
	"E_ROWS_DATA_ID":                "row set data id",
	"E_ROWS_SHAPE":                  "row set object shape",
	"E_RULE_INPUT":                  "rule input line shape",
	"E_RULE_KIND":                   "rule kind this reference cannot evaluate",
	"E_RULE_RELATION":               "rule relation name",
	"E_RULE_SCOPE":                  "rule scope",
	"E_RULE_SHAPE":                  "rule declaration shape",
	"E_RULE_SUBJECT":                "rule subject attribute",
	"E_SYMBOL":                      "declaration symbol shape",
	"E_TAB":                         "tab indentation",
	"E_TYPE":                        "value type check",
	"E_TYPE_UNKNOWN":                "unknown type reference",
	"E_TYPE_VALUE":                  "type value shape",
	"E_UNCLOSED":                    "unclosed group",
	"E_UNEXPECTED_CLOSE":            "unexpected closing token",
	"E_UNKNOWN_HEAD":                "unknown directive head",
	"E_UNMAPPED":                    "value outside its declared type",
	"E_WORKSPACE_NAMESPACE":         "workspace namespace mismatch",
}

func lowerError(t *testing.T, src string) *Diagnostics {
	t.Helper()
	_, err := lowerSource(t, src)
	ds, ok := err.(*Diagnostics)
	if !ok {
		t.Fatalf("expected diagnostics, got %v", err)
	}
	return ds
}

func diagnosticCodesInSources(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	var codes []string
	seen := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if filepath.Ext(name) != ".go" || testFileName.MatchString(name) {
			continue
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, match := range diagnosticPattern.FindAllStringSubmatch(string(raw), -1) {
			if !seen[match[1]] {
				seen[match[1]] = true
				codes = append(codes, match[1])
			}
		}
	}
	sort.Strings(codes)
	return codes
}

func codesMentionedInUnitTests(t *testing.T) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	mentioned := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if !testFileName.MatchString(name) || name == "diagnostics_catalogue_test.go" {
			continue
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, match := range diagnosticPattern.FindAllStringSubmatch(string(raw), -1) {
			mentioned[match[1]] = true
		}
	}
	return mentioned
}
