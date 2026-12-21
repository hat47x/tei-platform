package dslsurface

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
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
	covered := map[string]bool{}
	for code := range producedDiagnosticCases {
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
		t.Fatalf("emitted but neither produced by a case nor listed: %v", missing)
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
	"E_ROWS_CELL": func(t *testing.T) *Diagnostics {
		return rowsError(t, `{"demo.d.a": [{"demo.d.a": [1, 2]}]}`)
	},
	"E_ROWS_COVERAGE": func(t *testing.T) *Diagnostics {
		return rowsError(t, `{"demo.d.a": {"coverage": "weird", "rows": []}}`)
	},
	"E_ROWS_SHAPE": func(t *testing.T) *Diagnostics {
		return rowsError(t, `{"demo.d.a": "not a row set"}`)
	},
	"E_ROWS_ATTRIBUTE_ID": func(t *testing.T) *Diagnostics {
		return rowsError(t, `{"demo.d.a": [{"notqualified": 1}]}`)
	},
	"E_ROW_CSV": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "csv.demo.dsl"))
		_, err := LoadRowsCSVFile(w, "demo.line", filepath.Join("fixtures", "rows.csv"), "weird")
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_ROW_DATA": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "csv.demo.dsl"))
		_, err := LoadRowsCSVFile(w, "demo.nope", filepath.Join("fixtures", "rows.csv"), "")
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_ROW_ATTRIBUTE": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "csv.demo.dsl"))
		path := writeTempCSV(t, "demo.line.unknown\n1\n")
		_, err := LoadRowsCSVFile(w, "demo.line", path, "")
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_ROW_TYPE": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "csv.demo.dsl"))
		path := writeTempCSV(t, "demo.line.qty\nthree\n")
		_, err := LoadRowsCSVFile(w, "demo.line", path, "")
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_TYPE": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
		rows := Rows{"demo.pair": RowSet{Rows: []Row{{
			"demo.pair.qty": {Kind: ValueText, Text: "five"},
		}}, Coverage: CoverageComplete}}
		_, err := w.Decide("demo.pair.qty_positive", rows)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_OPERATION": func(t *testing.T) *Diagnostics {
		w, err := lowerSource(t, textLengthSource)
		if err != nil {
			t.Fatalf("lower: %v", err)
		}
		rows := Rows{"demo.item": RowSet{Rows: []Row{{
			"demo.item.code":  {Kind: ValueText, Text: "AB"},
			"demo.item.limit": {Kind: ValueNumber, Number: 1.5},
		}}, Coverage: CoverageComplete}}
		_, decideErr := w.Decide("demo.item.code_at_most", rows)
		ds, ok := decideErr.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", decideErr)
		}
		return ds
	},
	"E_NO_IMPLEMENTATION": func(t *testing.T) *Diagnostics {
		const src = `namespace demo
data D
  attribute a std.decimal
operator demo.o
  takes value: number
implement demo.o use tei.example.not-provided
rule demo.d.r
  demo.d.a is demo.o
`
		w, err := lowerSource(t, src)
		if err != nil {
			t.Fatalf("lower: %v", err)
		}
		_, err = w.Decide("demo.d.r", Rows{"demo.d": RowSet{Coverage: CoverageComplete}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_TYPE_UNKNOWN": func(t *testing.T) *Diagnostics {
		w, err := lowerSource(t, "namespace demo\ndata D\n  attribute a demo.missing\n")
		if err != nil {
			t.Fatalf("lower: %v", err)
		}
		ds := ValidateReferences(w)
		if len(ds) == 0 {
			t.Fatalf("no reference diagnostics")
		}
		return &Diagnostics{Items: ds}
	},
	"E_TYPE_VALUE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ntype T from std.text values 1 \"A\"\n")
	},
	"E_UNMAPPED": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\noperator o\n  takes value: number\n")
	},
	"E_NAMESPACE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace Other.Demo\ndata D\n")
	},
	"E_UNEXPECTED_CLOSE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo)\ndata D\n")
	},
	"E_UNCLOSED": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\n(data D\n")
	},
	"E_INDENT": func(t *testing.T) *Diagnostics {
		return lowerError(t, "  namespace demo\n")
	},
	"E_OPERATOR_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\noperator\n")
	},
	"E_OPERATOR_INPUT_TYPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\noperator demo.o\n  takes value: weird\n")
	},
	"E_RULE_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.decimal\nrule demo.d.r\n  demo.d.a positive\n")
	},
	"E_RULE_SUBJECT": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata A\n  attribute x std.decimal\ndata B\n  attribute y std.decimal\ndata Order\n  attribute id std.integer\n  relation items to demo.a many\nrule demo.b.all_positive\n  demo.b.y is positive per demo.order.items\n")
	},
	"E_RELATION_TARGET": func(t *testing.T) *Diagnostics {
		return ValidateReferencesError(t, "namespace demo\ndata D\n  attribute a std.decimal\n  relation r to demo.nous many\n")
	},
	"E_INPUT_UNBOUND": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.decimal\noperator demo.o\n  takes value: number\n  takes low: number\n  takes high: number\nrule demo.d.r\n  demo.d.a is demo.o low: 1\n")
	},
	"E_INPUT_UNKNOWN": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.decimal\n  attribute b std.decimal\noperator demo.o\n  takes value: number\nrule demo.d.r\n  demo.d.a is demo.o other: demo.d.b\n")
	},
	"E_CANDIDATE_KEY_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.decimal\n  candidate-key K K2\n")
	},
	"E_CARDINALITY": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata E\n  attribute a std.decimal\ndata D\n  attribute b std.decimal\n  relation r to demo.e most\n")
	},
	"E_DATA_NAMESPACE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata other.thing\n  attribute a std.decimal\n")
	},
	"E_DECLARATION": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\n1\n")
	},
	"E_FLAG_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\noperator demo.o\n  takes value: number\n  refutes on some\n")
	},
	"E_MACRO_SHAPE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\nmacro\n  params p\n  template\n    data D\n")
	},

	"E_KEY_LINE": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.decimal\n  candidate-key K\n    \"text\"\n")
	},
	"E_RELATION_KEY": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata B\n  attribute y std.decimal\ndata D\n  attribute b std.decimal\n  relation r to demo.b one\n    key demo.d.b b\n")
	},
	"E_RULE_INPUT": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D\n  attribute a std.decimal\noperator demo.o\n  takes value: number\n  takes low: number\nrule demo.d.r\n  demo.d.a is demo.o low\n")
	},
	"E_PROJECT_NAMESPACE": func(t *testing.T) *Diagnostics {
		_, err := ProjectNativeTEI(&Workspace{})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_PROJECT_TYPE": func(t *testing.T) *Diagnostics {
		w := &Workspace{Namespace: semantic.Namespace{ID: "demo", Types: []semantic.Type{{ID: "demo.t"}}}}
		_, err := ProjectNativeTEI(w)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_PROJECT_DATA": func(t *testing.T) *Diagnostics {
		w := &Workspace{Namespace: semantic.Namespace{ID: "demo", Data: []semantic.Data{{ID: "demo.d"}}}}
		_, err := ProjectNativeTEI(w)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_PROJECT_ATTRIBUTE": func(t *testing.T) *Diagnostics {
		w := &Workspace{Namespace: semantic.Namespace{ID: "demo", Data: []semantic.Data{{
			ID:         "demo.d",
			Symbol:     "d",
			Attributes: []semantic.Attribute{{ID: "demo.d.a"}},
		}}}}
		_, err := ProjectNativeTEI(w)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_PROJECT_RELATION": func(t *testing.T) *Diagnostics {
		w := &Workspace{Namespace: semantic.Namespace{ID: "demo", Data: []semantic.Data{{
			ID:        "demo.d",
			Symbol:    "d",
			Relations: []semantic.Relation{{ID: "demo.d.r"}},
		}}}}
		_, err := ProjectNativeTEI(w)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_PROJECT_RULE": func(t *testing.T) *Diagnostics {
		w, err := lowerSource(t, "namespace demo\ndata D\n  attribute a std.decimal\nrule demo.d.r\n  demo.d.a is positive\n")
		if err != nil {
			t.Fatalf("lower: %v", err)
		}
		w.Rules[0].Rule.Kind = "bogus"
		_, err = ProjectMarkdown(w)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_PROJECT_EXAMPLE_DATA": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
		_, err := ProjectExamples(w, []ExampleTable{{Data: "demo.unknown", Headers: []string{"id"}}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_PROJECT_EXAMPLE_ITEM": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
		_, err := ProjectExamples(w, []ExampleTable{{Data: "demo.pair", Headers: []string{"not_an_attribute"}}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_RULE_KIND": func(t *testing.T) *Diagnostics {
		w, err := lowerSource(t, "namespace demo\ndata D\n  attribute a std.decimal\nrule demo.d.r\n  demo.d.a is positive\n")
		if err != nil {
			t.Fatalf("lower: %v", err)
		}
		w.Rules[0].Rule.Kind = "bogus"
		_, err = w.Decide("demo.d.r", Rows{"demo.d": RowSet{Rows: []Row{{"demo.d.a": {Kind: ValueNumber, Number: 5}}}, Coverage: CoverageComplete}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_WORKSPACE_NAMESPACE": func(t *testing.T) *Diagnostics {
		_, err := LoadWorkspace(filepath.Join("fixtures", "workspace-one-concept"), "not-the-namespace")
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_EXAMPLE_ITEM": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
		_, _, err := w.CheckExamples([]ExampleTable{{Data: "demo.pair", Headers: []string{"bogus"}, Rows: [][]string{{"1"}}}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_EXAMPLE_CELL": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
		_, _, err := w.CheckExamples([]ExampleTable{{Data: "demo.pair", Headers: []string{"qty"}, Rows: [][]string{{"three"}}}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_EXAMPLE_ROW": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
		_, _, err := w.CheckExamples([]ExampleTable{{
			Data:         "demo.pair",
			Headers:      []string{"qty"},
			Rows:         [][]string{{"5"}},
			Expectations: []ExampleExpectation{{Rule: "demo.pair.qty_positive", Row: 5, Expect: "satisfied"}},
		}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_EXAMPLE_RULE": func(t *testing.T) *Diagnostics {
		w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
		_, _, err := w.CheckExamples([]ExampleTable{{
			Data:         "demo.pair",
			Headers:      []string{"qty"},
			Rows:         [][]string{{"5"}},
			Expectations: []ExampleExpectation{{Rule: "demo.unknown_rule", Row: 0, Expect: "satisfied"}},
		}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_EXAMPLE_DECIDE": func(t *testing.T) *Diagnostics {
		const src = `namespace demo
data D
  attribute a std.decimal
operator demo.o
  takes value: number
implement demo.o use tei.example.not-provided
rule demo.d.r
  demo.d.a is demo.o
`
		w, err := lowerSource(t, src)
		if err != nil {
			t.Fatalf("lower: %v", err)
		}
		_, _, err = w.CheckExamples([]ExampleTable{{
			Data:         "demo.d",
			Headers:      []string{"a"},
			Rows:         [][]string{{"5"}},
			Expectations: []ExampleExpectation{{Rule: "demo.d.r", Row: 0, Expect: "satisfied"}},
		}})
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_DATA_TABLE_ATTRIBUTE": func(t *testing.T) *Diagnostics {
		value := "v"
		_, dg := dataTableAttributeForm(semantic.Attribute{ID: "demo.d.a", Value: &value})
		if dg == nil {
			t.Fatalf("attribute form accepted a value it cannot carry")
		}
		return &Diagnostics{Items: []Diagnostic{*dg}}
	},
	"E_DATA_TABLE_DATA": func(t *testing.T) *Diagnostics {
		_, dgs := dataTableForms(syntax.DataTableAuthoring{Value: semantic.Data{ID: "demo.d", Symbol: "d", Description: "x"}})
		if len(dgs) == 0 {
			t.Fatalf("data form accepted description it cannot carry")
		}
		return &Diagnostics{Items: dgs}
	},
	"E_SYMBOL": func(t *testing.T) *Diagnostics {
		return lowerError(t, "namespace demo\ndata D$\n  attribute a std.text\n")
	},
	"E_EXAMPLE_TABLE": func(t *testing.T) *Diagnostics {
		const src = "<!-- tei: example of pair -->\n| qty |\n| --- |\n| 5 |\n"
		_, err := ReadExamples(src)
		ds, ok := err.(*Diagnostics)
		if !ok {
			t.Fatalf("err = %v", err)
		}
		return ds
	},
	"E_PRODUCT_NAMESPACE": func(t *testing.T) *Diagnostics {
		ds := ProjectabilityBoundaries(lowerFiles(t, filepath.Join("fixtures", "aggregates.demo.dsl")))
		if len(ds) == 0 {
			t.Fatalf("no projectability diagnostics")
		}
		return &Diagnostics{Items: ds}
	},
	"E_PRODUCT_RULE_ROW_FLAG": func(t *testing.T) *Diagnostics {
		ds := ProjectabilityBoundaries(lowerFiles(t, filepath.Join("fixtures", "sales.partial.dsl")))
		if len(ds) == 0 {
			t.Fatalf("no projectability diagnostics")
		}
		return &Diagnostics{Items: ds}
	},
}

// diagnosticNotYetExercised lists codes that no case above produces yet. An
// entry that gains a case must be removed from here.
// diagnosticNotYetExercised lists the codes the explanation surface emits on
// its defensive branches. ExplainSource wraps the reader and the lowering, and
// both always return *Diagnostics on a real refusal, so these wrappers are not
// reachable from a source input; a producing case would only assert the
// wrapper itself.
var diagnosticNotYetExercised = map[string]string{
	"E_READ":  "explain.go: Read returning a non-Diagnostics error; Read always returns *Diagnostics",
	"E_LOWER": "explain.go: Lower returning a non-Diagnostics error, and the nil-Workspace guard",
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

func ValidateReferencesError(t *testing.T, src string) *Diagnostics {
	t.Helper()
	w, err := lowerSource(t, src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	ds := ValidateReferences(w)
	if len(ds) == 0 {
		t.Fatalf("no reference diagnostics")
	}
	return &Diagnostics{Items: ds}
}

func rowsError(t *testing.T, src string) *Diagnostics {
	t.Helper()
	_, err := ParseRows([]byte(src))
	ds, ok := err.(*Diagnostics)
	if !ok {
		t.Fatalf("err = %v", err)
	}
	return ds
}

func writeTempCSV(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rows.csv")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	return path
}
