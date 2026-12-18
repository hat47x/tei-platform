package cemitadapter_test

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"tei/internal/codegen/conformance"
	"tei/internal/codegen/conformance/cemitadapter"
)

// casesRoot is the repository's C generator case tree.
func casesRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "..", "conformance", "cemit", "cases")
}

// describe renders a report one case per line, so a failure names every case
// instead of only the first.
func describe(report conformance.Report) string {
	var lines []string
	for _, one := range report.Cases {
		names := make([]string, 0, len(one.Checks))
		for name := range one.Checks {
			names = append(names, name)
		}
		sort.Strings(names)
		var details []string
		for _, name := range names {
			result := one.Checks[name]
			details = append(details, fmt.Sprintf("%s=%s", name, result.Status))
		}
		lines = append(lines, fmt.Sprintf("%s pass=%v %s", one.Dir, one.Pass, strings.Join(details, " ")))
	}
	return strings.Join(lines, "\n")
}

// TestCemitCasesPass runs the C generator through the same kit as the first
// generator. The case expectations are stated by the case files.
func TestCemitCasesPass(t *testing.T) {
	report, err := conformance.RunDir(casesRoot(t), cemitadapter.Adapter{})
	if err != nil {
		t.Fatalf("run the cases: %v", err)
	}
	if len(report.Cases) != 2 {
		t.Fatalf("ran %d cases, want 2:\n%s", len(report.Cases), describe(report))
	}
	// The kit selects an adapter by the ID a case declares. A test that calls
	// the ID directly keeps the ratchet from reading this method as unwired;
	// it also pins the name the case files must state.
	if got, want := (cemitadapter.Adapter{}).ID(), "cemit"; got != want {
		t.Fatalf("adapter ID=%q, want %q", got, want)
	}
	if report.Generator != "cemit" {
		t.Fatalf("report generator=%q, want cemit", report.Generator)
	}
	if !report.Pass {
		t.Fatalf("the cemit cases did not pass:\n%s", describe(report))
	}
	for _, one := range report.Cases {
		for check, result := range one.Checks {
			switch check {
			case conformance.CheckFormatting:
				// The output is C; gofmt does not judge it, so the check is
				// not-applicable and must say so rather than pass.
				if result.Status != conformance.StatusNotApplicable {
					t.Fatalf("%s formatting=%s, want not-applicable: %s", one.Dir, result.Status, result.Detail)
				}
				if !strings.Contains(result.Detail, "no .go file") {
					t.Fatalf("%s formatting does not state why it was not judged: %q", one.Dir, result.Detail)
				}
			default:
				if result.Status != conformance.StatusPass {
					t.Fatalf("%s reports %s=%s: %s", one.Dir, check, result.Status, result.Detail)
				}
			}
		}
	}
}

// TestTheCAdapterRefusesADesignOutsideItsContract is the negative control for
// the adapter: a Rule kind this adapter does not lower is reported as the
// diagnostic the case expects, not as a silently narrower generation.
func TestTheCAdapterRefusesADesignOutsideItsContract(t *testing.T) {
	output, err := (cemitadapter.Adapter{}).Generate([]byte(`{"rules":[{"id":"sales.order_line.quantity_within_limit","kind":"operator","attribute":"sales.order_line.quantity","attributeType":"std.decimal"}]}`))
	if err != nil {
		t.Fatalf("the adapter returned an error for a stated refusal: %v", err)
	}
	if len(output.Files) != 0 {
		t.Fatalf("the refusal produced %d file(s): %v", len(output.Files), output.Files)
	}
	if len(output.Diagnostics) != 1 || output.Diagnostics[0].Code != "UNSUPPORTED_RULE" {
		t.Fatalf("diagnostics=%+v, want one UNSUPPORTED_RULE", output.Diagnostics)
	}
}

// TestTheCAdapterReportsTheRuleItLowered pins the generated symbols the execution
// check would bind to, so a case cannot ask about a Rule the bundle left out.
func TestTheCAdapterReportsTheRuleItLowered(t *testing.T) {
	design := []byte(`{"prefix":"tei","rules":[{"id":"sales.order_line.quantity_positive","kind":"positive","attribute":"sales.order_line.quantity","attributeType":"std.decimal"}]}`)
	output, err := (cemitadapter.Adapter{}).Generate(design)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(output.Diagnostics) != 0 {
		t.Fatalf("the positive rule was refused: %+v", output.Diagnostics)
	}
	if len(output.Files) == 0 {
		t.Fatal("the generation wrote no file")
	}
	var paths []string
	for _, file := range output.Files {
		paths = append(paths, file.Path)
	}
	if len(output.Symbols) != 1 {
		t.Fatalf("symbols=%+v, want the one lowered Rule", output.Symbols)
	}
	symbol := output.Symbols[0]
	if symbol.Element != "sales.order_line.quantity_positive" || symbol.Decision == "" || symbol.File == "" {
		t.Fatalf("symbol=%+v", symbol)
	}
	found := false
	for _, path := range paths {
		if path == symbol.File {
			found = true
		}
	}
	if !found {
		t.Fatalf("the symbol names %q, which is not one of %v", symbol.File, paths)
	}
	// A case that declares execution is reported not-run rather than passing
	// on a harness that does not exist yet.
	answers, err := (cemitadapter.Adapter{}).Execute(design, output, conformance.Examples{
		Rows: []conformance.Example{{Name: "one", Values: map[string]*string{}, Expect: map[string]string{symbol.Element: "satisfied"}}},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(answers) != 1 || answers[0].Failure == "" {
		t.Fatalf("answers=%+v, want a stated failure instead of an answer", answers)
	}
}
