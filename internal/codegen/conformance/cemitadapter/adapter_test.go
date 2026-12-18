package cemitadapter_test

import (
	"fmt"
	"os"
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
	if len(report.Cases) != 6 {
		t.Fatalf("ran %d cases, want 6:\n%s", len(report.Cases), describe(report))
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

// TestTheKitRefusesAnExecutionExpectationTheGeneratedCFails is the negative
// control for the execution check: one expectation is changed from
// not-satisfied to satisfied, and the kit must report that row as a failure
// instead of accepting the run.
func TestTheKitRefusesAnExecutionExpectationTheGeneratedCFails(t *testing.T) {
	source := filepath.Join(casesRoot(t), "001-positive-decimal")
	root := t.TempDir()
	dest := filepath.Join(root, "001-positive-decimal")
	if err := os.CopyFS(dest, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	examples := `{
  "schema": "tei.codegen.conformance-examples/draft.1",
  "rows": [
    {
      "name": "zero",
      "values": {"sales.order_line.quantity": "0"},
      "expect": {"sales.order_line.quantity_positive": "satisfied"}
    }
  ]
}
`
	if err := os.WriteFile(filepath.Join(dest, "examples.json"), []byte(examples), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := conformance.RunDir(root, cemitadapter.Adapter{})
	if err != nil {
		t.Fatalf("run the case: %v", err)
	}
	if report.Pass {
		t.Fatalf("a wrong expectation was accepted:\n%s", describe(report))
	}
	result, ok := report.Cases[0].Checks[conformance.CheckExecution]
	if !ok {
		t.Fatalf("no execution result was reported:\n%s", describe(report))
	}
	if result.Status == conformance.StatusNotRun && strings.Contains(result.Detail, "no C compiler") {
		t.Skipf("no C compiler is available: %s", result.Detail)
	}
	if result.Status != conformance.StatusFail {
		t.Fatalf("execution=%s, want fail: %s", result.Status, result.Detail)
	}
}

// TestTheCHarnessKeepsPositiveAndNonNegativeApart pins the distinction the two
// case kinds exist for: the same value 0 is not-satisfied for a positive rule
// and satisfied for a non-negative one. Both answers are taken from running the
// generated C.
func TestTheCHarnessKeepsPositiveAndNonNegativeApart(t *testing.T) {
	value := "0"
	cases := []struct {
		name, design, element, want string
	}{
		{
			name:    "positive",
			design:  `{"prefix":"tei","rules":[{"id":"sales.order_line.quantity_positive","kind":"positive","attribute":"sales.order_line.quantity","attributeType":"std.decimal"}]}`,
			element: "sales.order_line.quantity_positive",
			want:    "not-satisfied",
		},
		{
			name:    "non-negative",
			design:  `{"prefix":"tei","rules":[{"id":"sales.order_line.discount_non_negative","kind":"non-negative","attribute":"sales.order_line.discount","attributeType":"std.decimal"}]}`,
			element: "sales.order_line.discount_non_negative",
			want:    "satisfied",
		},
	}
	for _, tc := range cases {
		output, err := (cemitadapter.Adapter{}).Generate([]byte(tc.design))
		if err != nil {
			t.Fatalf("%s: generate: %v", tc.name, err)
		}
		attribute := "sales.order_line.quantity"
		if tc.name == "non-negative" {
			attribute = "sales.order_line.discount"
		}
		answers, err := (cemitadapter.Adapter{}).Execute([]byte(tc.design), output, conformance.Examples{
			Rows: []conformance.Example{{Name: "zero", Values: map[string]*string{attribute: &value}, Expect: map[string]string{tc.element: tc.want}}},
		})
		if err != nil {
			t.Fatalf("%s: execute: %v", tc.name, err)
		}
		if len(answers) != 1 {
			t.Fatalf("%s: answers=%+v", tc.name, answers)
		}
		if failure := answers[0].Failure; failure != "" {
			if strings.Contains(failure, "no C compiler") {
				t.Skipf("no C compiler is available: %s", failure)
			}
			t.Fatalf("%s: %s", tc.name, failure)
		}
		if got := answers[0].Answers[tc.element]; got != tc.want {
			t.Fatalf("%s: zero answered %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestTheKitRefusesANonNegativeExpectationThatSaysZeroFails is the negative
// control for the second value-kind case: zero must be satisfied there, so an
// expectation that says not-satisfied must be refused.
func TestTheKitRefusesANonNegativeExpectationThatSaysZeroFails(t *testing.T) {
	source := filepath.Join(casesRoot(t), "003-non-negative")
	root := t.TempDir()
	dest := filepath.Join(root, "003-non-negative")
	if err := os.CopyFS(dest, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	examples := `{
  "schema": "tei.codegen.conformance-examples/draft.1",
  "rows": [
    {
      "name": "zero is accepted",
      "values": {"sales.order_line.discount": "0"},
      "expect": {"sales.order_line.discount_non_negative": "not-satisfied"}
    }
  ]
}
`
	if err := os.WriteFile(filepath.Join(dest, "examples.json"), []byte(examples), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := conformance.RunDir(root, cemitadapter.Adapter{})
	if err != nil {
		t.Fatalf("run the case: %v", err)
	}
	if report.Pass {
		t.Fatalf("a wrong non-negative expectation was accepted:\n%s", describe(report))
	}
	result, ok := report.Cases[0].Checks[conformance.CheckExecution]
	if !ok {
		t.Fatalf("no execution result was reported:\n%s", describe(report))
	}
	if result.Status == conformance.StatusNotRun && strings.Contains(result.Detail, "no C compiler") {
		t.Skipf("no C compiler is available: %s", result.Detail)
	}
	if result.Status != conformance.StatusFail {
		t.Fatalf("execution=%s, want fail: %s", result.Status, result.Detail)
	}
}

// TestTheCKernelAnswersAWithinRule runs the generated within check itself: the
// low bound is a constant, the high bound is a second attribute, and an absent
// high value mapped to zero decides only the zero value as satisfied.
func TestTheCHarnessAnswersAWithinRule(t *testing.T) {
	design := []byte(`{"prefix":"tei","rules":[{"id":"sales.order_line.quantity_within_limit","kind":"within","attribute":"sales.order_line.quantity","attributeType":"std.decimal","within":{"operator":"tei.number.within","highAttribute":"sales.order_line.max_quantity","highAttributeType":"std.decimal","low":"0","highAsZero":true}}]}`)
	output, err := (cemitadapter.Adapter{}).Generate(design)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(output.Diagnostics) != 0 {
		t.Fatalf("the within rule was refused: %+v", output.Diagnostics)
	}
	element := "sales.order_line.quantity_within_limit"
	low := "0"
	high := "2.5"
	positive := "1.5"
	above := "4"
	null := (*string)(nil)
	rows := []struct {
		name   string
		values map[string]*string
		want   string
	}{
		{"inclusive low", map[string]*string{"sales.order_line.quantity": &low, "sales.order_line.max_quantity": &high}, "satisfied"},
		{"inclusive high", map[string]*string{"sales.order_line.quantity": &high, "sales.order_line.max_quantity": &high}, "satisfied"},
		{"above high", map[string]*string{"sales.order_line.quantity": &above, "sales.order_line.max_quantity": &high}, "not-satisfied"},
		{"below low", map[string]*string{"sales.order_line.quantity": ptrOf("-1"), "sales.order_line.max_quantity": &high}, "not-satisfied"},
		{"null high mapped to zero accepts zero", map[string]*string{"sales.order_line.quantity": &low, "sales.order_line.max_quantity": null}, "satisfied"},
		{"null high mapped to zero excludes positive", map[string]*string{"sales.order_line.quantity": &positive, "sales.order_line.max_quantity": null}, "not-satisfied"},
		{"high not fetched", map[string]*string{"sales.order_line.quantity": &above}, "undecided"},
	}
	examples := conformance.Examples{}
	for _, row := range rows {
		examples.Rows = append(examples.Rows, conformance.Example{Name: row.name, Values: row.values, Expect: map[string]string{element: row.want}})
	}
	answers, err := (cemitadapter.Adapter{}).Execute(design, output, examples)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	for index, row := range rows {
		if failure := answers[index].Failure; failure != "" {
			if strings.Contains(failure, "no C compiler") {
				t.Skipf("no C compiler is available: %s", failure)
			}
			t.Fatalf("%s: %s", row.name, failure)
		}
		if got := answers[index].Answers[element]; got != row.want {
			t.Fatalf("%s: answered %q, want %q", row.name, got, row.want)
		}
	}
}

// TestTheAdapterRefusesAWithinRuleWithoutItsResolvedParts pins the design
// contract: a within rule that states no operator/high attribute is a stated
// refusal, not a silently different rule.
func TestTheAdapterRefusesAWithinRuleWithoutItsResolvedParts(t *testing.T) {
	design := []byte(`{"prefix":"tei","rules":[{"id":"sales.order_line.quantity_within_limit","kind":"within","attribute":"sales.order_line.quantity","attributeType":"std.decimal"}]}`)
	output, err := (cemitadapter.Adapter{}).Generate(design)
	if err != nil {
		t.Fatalf("the adapter returned an error for a stated refusal: %v", err)
	}
	if len(output.Diagnostics) != 1 || output.Diagnostics[0].Code != "UNSUPPORTED_RULE_DESIGN" {
		t.Fatalf("diagnostics=%+v, want one UNSUPPORTED_RULE_DESIGN", output.Diagnostics)
	}
}

// TestTheKitRefusesAWithinExpectationTheGeneratedCFails is the negative control
// for the within case: a value above the high bound must not be satisfied.
func TestTheKitRefusesAWithinExpectationTheGeneratedCFails(t *testing.T) {
	source := filepath.Join(casesRoot(t), "004-within")
	root := t.TempDir()
	dest := filepath.Join(root, "004-within")
	if err := os.CopyFS(dest, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	examples := `{
  "schema": "tei.codegen.conformance-examples/draft.1",
  "rows": [
    {
      "name": "just above high",
      "values": {"sales.order_line.quantity": "4", "sales.order_line.max_quantity": "2"},
      "expect": {"sales.order_line.quantity_within_limit": "satisfied"}
    }
  ]
}
`
	if err := os.WriteFile(filepath.Join(dest, "examples.json"), []byte(examples), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := conformance.RunDir(root, cemitadapter.Adapter{})
	if err != nil {
		t.Fatalf("run the case: %v", err)
	}
	if report.Pass {
		t.Fatalf("a wrong within expectation was accepted:\n%s", describe(report))
	}
	result, ok := report.Cases[0].Checks[conformance.CheckExecution]
	if !ok {
		t.Fatalf("no execution result was reported:\n%s", describe(report))
	}
	if result.Status == conformance.StatusNotRun && strings.Contains(result.Detail, "no C compiler") {
		t.Skipf("no C compiler is available: %s", result.Detail)
	}
	if result.Status != conformance.StatusFail {
		t.Fatalf("execution=%s, want fail: %s", result.Status, result.Detail)
	}
}

// ptrOf returns a pointer to text, for an example row that states a value.
func ptrOf(text string) *string { return &text }

// TestTheCHarnessAnswersARequiredIfRule runs the generated presence check: the
// rule speaks only about records whose trigger holds a value, and an unread
// trigger is undecided rather than satisfied.
func TestTheCHarnessAnswersARequiredIfRule(t *testing.T) {
	design := []byte(`{"prefix":"tei","rules":[{"id":"sales.order_line.discount_reason_required","kind":"required-if","attribute":"sales.order_line.discount_reason","comparedAttribute":"sales.order_line.discount"}]}`)
	output, err := (cemitadapter.Adapter{}).Generate(design)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(output.Diagnostics) != 0 {
		t.Fatalf("the required-if rule was refused: %+v", output.Diagnostics)
	}
	element := "sales.order_line.discount_reason_required"
	present := "A-100"
	null := (*string)(nil)
	trigger := "10"
	rows := []struct {
		name   string
		values map[string]*string
		want   string
	}{
		{"trigger and required hold a value", map[string]*string{"sales.order_line.discount": &trigger, "sales.order_line.discount_reason": &present}, "satisfied"},
		{"trigger holds a value and required does not", map[string]*string{"sales.order_line.discount": &trigger, "sales.order_line.discount_reason": null}, "not-satisfied"},
		{"trigger holds no value", map[string]*string{"sales.order_line.discount": null, "sales.order_line.discount_reason": null}, "satisfied"},
		{"trigger was not read and required holds no value", map[string]*string{"sales.order_line.discount_reason": null}, "undecided"},
		{"neither was read", map[string]*string{}, "undecided"},
	}
	examples := conformance.Examples{}
	for _, row := range rows {
		examples.Rows = append(examples.Rows, conformance.Example{Name: row.name, Values: row.values, Expect: map[string]string{element: row.want}})
	}
	answers, err := (cemitadapter.Adapter{}).Execute(design, output, examples)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	for index, row := range rows {
		if failure := answers[index].Failure; failure != "" {
			if strings.Contains(failure, "no C compiler") {
				t.Skipf("no C compiler is available: %s", failure)
			}
			t.Fatalf("%s: %s", row.name, failure)
		}
		if got := answers[index].Answers[element]; got != row.want {
			t.Fatalf("%s: answered %q, want %q", row.name, got, row.want)
		}
	}
}

// TestTheAdapterRefusesARequiredIfRuleWithoutItsTrigger pins the design
// contract: the attribute whose value makes the rule speak is stated.
func TestTheAdapterRefusesARequiredIfRuleWithoutItsTrigger(t *testing.T) {
	design := []byte(`{"prefix":"tei","rules":[{"id":"sales.order_line.discount_reason_required","kind":"required-if","attribute":"sales.order_line.discount_reason"}]}`)
	output, err := (cemitadapter.Adapter{}).Generate(design)
	if err != nil {
		t.Fatalf("the adapter returned an error for a stated refusal: %v", err)
	}
	if len(output.Diagnostics) != 1 || output.Diagnostics[0].Code != "UNSUPPORTED_RULE_DESIGN" {
		t.Fatalf("diagnostics=%+v, want one UNSUPPORTED_RULE_DESIGN", output.Diagnostics)
	}
}

// TestTheKitRefusesARequiredIfExpectationTheGeneratedCFails is the negative
// control for the presence case: a record whose trigger holds a value and whose
// required attribute does not must not be satisfied.
func TestTheKitRefusesARequiredIfExpectationTheGeneratedCFails(t *testing.T) {
	source := filepath.Join(casesRoot(t), "005-required-if")
	root := t.TempDir()
	dest := filepath.Join(root, "005-required-if")
	if err := os.CopyFS(dest, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	examples := `{
  "schema": "tei.codegen.conformance-examples/draft.1",
  "rows": [
    {
      "name": "trigger holds a value and required does not",
      "values": {"sales.order_line.discount": "10", "sales.order_line.discount_reason": null},
      "expect": {"sales.order_line.discount_reason_required": "satisfied"}
    }
  ]
}
`
	if err := os.WriteFile(filepath.Join(dest, "examples.json"), []byte(examples), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := conformance.RunDir(root, cemitadapter.Adapter{})
	if err != nil {
		t.Fatalf("run the case: %v", err)
	}
	if report.Pass {
		t.Fatalf("a wrong required-if expectation was accepted:\n%s", describe(report))
	}
	result, ok := report.Cases[0].Checks[conformance.CheckExecution]
	if !ok {
		t.Fatalf("no execution result was reported:\n%s", describe(report))
	}
	if result.Status == conformance.StatusNotRun && strings.Contains(result.Detail, "no C compiler") {
		t.Skipf("no C compiler is available: %s", result.Detail)
	}
	if result.Status != conformance.StatusFail {
		t.Fatalf("execution=%s, want fail: %s", result.Status, result.Detail)
	}
}

// TestTheCHarnessAnswersANotAfterRule runs the generated date check: two date
// readings decide one record, and an if-present rule says nothing about a
// record with no end date.
func TestTheCHarnessAnswersANotAfterRule(t *testing.T) {
	design := []byte(`{"prefix":"tei","rules":[{"id":"sales.order_line.shipped_not_after_deadline","kind":"not-after","attribute":"sales.order_line.shipped_on","attributeType":"std.date","comparedAttribute":"sales.order_line.deadline_on","ifPresent":true}]}`)
	output, err := (cemitadapter.Adapter{}).Generate(design)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(output.Diagnostics) != 0 {
		t.Fatalf("the not-after rule was refused: %+v", output.Diagnostics)
	}
	element := "sales.order_line.shipped_not_after_deadline"
	before, after := "2026-04-01", "2026-09-30"
	late, early := "2026-09-30", "2026-04-01"
	null := (*string)(nil)
	rows := []struct {
		name   string
		values map[string]*string
		want   string
	}{
		{"start before end", map[string]*string{"sales.order_line.shipped_on": &before, "sales.order_line.deadline_on": &after}, "satisfied"},
		{"one day", map[string]*string{"sales.order_line.shipped_on": &before, "sales.order_line.deadline_on": &before}, "satisfied"},
		{"start after end", map[string]*string{"sales.order_line.shipped_on": &late, "sales.order_line.deadline_on": &early}, "not-satisfied"},
		{"no end, if present", map[string]*string{"sales.order_line.shipped_on": &before, "sales.order_line.deadline_on": null}, "satisfied"},
		{"no start", map[string]*string{"sales.order_line.shipped_on": null, "sales.order_line.deadline_on": &after}, "undecided"},
		{"start not read and no end", map[string]*string{"sales.order_line.deadline_on": null}, "satisfied"},
		{"end not read", map[string]*string{"sales.order_line.shipped_on": &before}, "undecided"},
	}
	examples := conformance.Examples{}
	for _, row := range rows {
		examples.Rows = append(examples.Rows, conformance.Example{Name: row.name, Values: row.values, Expect: map[string]string{element: row.want}})
	}
	answers, err := (cemitadapter.Adapter{}).Execute(design, output, examples)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	for index, row := range rows {
		if failure := answers[index].Failure; failure != "" {
			if strings.Contains(failure, "no C compiler") {
				t.Skipf("no C compiler is available: %s", failure)
			}
			t.Fatalf("%s: %s", row.name, failure)
		}
		if got := answers[index].Answers[element]; got != row.want {
			t.Fatalf("%s: answered %q, want %q", row.name, got, row.want)
		}
	}
}

// TestTheAdapterRefusesANotAfterRuleWithoutItsEndDate pins the design contract:
// a not-after rule names the end date attribute it compares with.
func TestTheAdapterRefusesANotAfterRuleWithoutItsEndDate(t *testing.T) {
	design := []byte(`{"prefix":"tei","rules":[{"id":"sales.order_line.shipped_not_after_deadline","kind":"not-after","attribute":"sales.order_line.shipped_on","attributeType":"std.date"}]}`)
	output, err := (cemitadapter.Adapter{}).Generate(design)
	if err != nil {
		t.Fatalf("the adapter returned an error for a stated refusal: %v", err)
	}
	if len(output.Diagnostics) != 1 || output.Diagnostics[0].Code != "UNSUPPORTED_RULE_DESIGN" {
		t.Fatalf("diagnostics=%+v, want one UNSUPPORTED_RULE_DESIGN", output.Diagnostics)
	}
}

// TestTheKitRefusesANotAfterExpectationTheGeneratedCFails is the negative
// control for the date case: a start after the end must not be satisfied.
func TestTheKitRefusesANotAfterExpectationTheGeneratedCFails(t *testing.T) {
	source := filepath.Join(casesRoot(t), "006-not-after")
	root := t.TempDir()
	dest := filepath.Join(root, "006-not-after")
	if err := os.CopyFS(dest, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	examples := `{
  "schema": "tei.codegen.conformance-examples/draft.1",
  "rows": [
    {
      "name": "the start is after the end",
      "values": {"sales.order_line.shipped_on": "2026-09-30", "sales.order_line.deadline_on": "2026-04-01"},
      "expect": {"sales.order_line.shipped_not_after_deadline": "satisfied"}
    }
  ]
}
`
	if err := os.WriteFile(filepath.Join(dest, "examples.json"), []byte(examples), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := conformance.RunDir(root, cemitadapter.Adapter{})
	if err != nil {
		t.Fatalf("run the case: %v", err)
	}
	if report.Pass {
		t.Fatalf("a wrong not-after expectation was accepted:\n%s", describe(report))
	}
	result, ok := report.Cases[0].Checks[conformance.CheckExecution]
	if !ok {
		t.Fatalf("no execution result was reported:\n%s", describe(report))
	}
	if result.Status == conformance.StatusNotRun && strings.Contains(result.Detail, "no C compiler") {
		t.Skipf("no C compiler is available: %s", result.Detail)
	}
	if result.Status != conformance.StatusFail {
		t.Fatalf("execution=%s, want fail: %s", result.Status, result.Detail)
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
	// The execution check asks the generated C, not the adapter's opinion: a
	// present 4 must be answered "satisfied" by running the generated check.
	// A machine with no C compiler states that the answer was not observed.
	value := "4"
	answers, err := (cemitadapter.Adapter{}).Execute(design, output, conformance.Examples{
		Rows: []conformance.Example{{Name: "four", Values: map[string]*string{symbol.Element: nil, "sales.order_line.quantity": &value}, Expect: map[string]string{symbol.Element: "satisfied"}}},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(answers) != 1 {
		t.Fatalf("answers=%+v, want one row", answers)
	}
	if failure := answers[0].Failure; failure != "" {
		if strings.Contains(failure, "no C compiler") {
			t.Skipf("no C compiler is available: %s", failure)
		}
		t.Fatalf("the generated C gave no answer: %s", failure)
	}
	if got := answers[0].Answers[symbol.Element]; got != "satisfied" {
		t.Fatalf("the generated C answered 4 as %q, want satisfied", got)
	}
}
