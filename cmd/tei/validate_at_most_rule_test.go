package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `plan/NOW.md` road item 5 asks for the shipped implementations to cover the
// meanings the design states, for both the one-record and the row form. The row
// form tei.number.every-at-most shipped, but its one-record form did not, so an
// operator declared with two single-value inputs had no shipped implementation
// whose meaning is "the value is at most its limit".
//
// This test drives tei.number.at-most through `tei validate`: a Workspace, a
// rule over one record, the selection, and the operator's own examples checked
// against the implementation. The expected answers are written from the rows of
// the examples, not read back from the CLI.
//
//	example satisfied:     value 1,  limit 10   (1 <= 10)
//	example satisfied:     value 10, limit 10   (the bound is inclusive)
//	example not-satisfied: value 11, limit 10   (11 > 10)
const atMostData = "namespace organization\n\n" +
	"data Item {\n    attribute itemId type std.identifier\n" +
	"    attribute amount type std.decimal\n    attribute budget type std.decimal\n}\n"

const atMostRules = "```tei\nnamespace organization\n\n" +
	"operator organization.amount_at_most:\n" +
	"  takes value: number\n" +
	"  takes limit: number\n\n" +
	"rule organization.item.amount_within_budget:\n" +
	"  organization.item.amount is organization.amount_at_most limit: organization.item.budget\n```\n"

const atMostSelection = "implementations:\n  - operator: organization.amount_at_most\n    use: tei.number.at-most\n"

const atMostExampleDocument = "semantic/organization/amount-examples.tei.md"

// atMostExamples writes the one table the one-record form allows: an operator
// states its examples once, and each row states its own answer.
func atMostExamples(rows string) string {
	return "# 金額が上限以下の例\n\n" +
		"<!-- tei: cases of organization.amount_at_most -->\n" +
		"| value | limit | expect |\n| --- | --- | --- |\n" + rows + "\n"
}

func atMostWorkspace(t *testing.T, examples string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":                        ruleExampleManifest + atMostSelection,
		"semantic/organization/organization.tei":    atMostData,
		"semantic/organization/amount-rules.tei.md": atMostRules,
	}
	// A TEI Markdown source with no definition region defines nothing and is
	// refused, so the example document is written only when it states something.
	if examples != "" {
		files[atMostExampleDocument] = examples
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// The operator's own examples are asked of the implementation this tei carries,
// and it answers both as written.
func TestValidateAcceptsTheExamplesOfAOneRecordAtMostOperator(t *testing.T) {
	code, report := runRuleExampleValidate(t, atMostWorkspace(t,
		atMostExamples("| 1 | 10 | satisfied |\n| 10 | 10 | satisfied |\n| 11 | 10 | not-satisfied |")))
	if code != 0 || !report.OK || len(report.Diagnostics) != 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
}

// Changing only the answer an example states stops validate: the example now
// says something the selected implementation contradicts.
func TestValidateRefusesAOneRecordAtMostExampleWhoseAnswerChanged(t *testing.T) {
	code, report := runRuleExampleValidate(t, atMostWorkspace(t,
		atMostExamples("| 11 | 10 | satisfied |")))
	if code != 1 || len(report.Diagnostics) == 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
	if !strings.Contains(report.Diagnostics[0].Diagnostic.Message, "TEI_OPERATOR_IMPLEMENTATION_MISMATCH") {
		t.Fatalf("the example was not checked against the implementation: %q",
			report.Diagnostics[0].Diagnostic.Message)
	}
}

// An implementation that answers a different number question is not the
// implementation of this operator. The Workspace must still validate, because a
// declaration and a selection are not the same thing as an example: what is
// refused is the answered meaning, and this test pins that the operator's
// examples are where it shows.
func TestValidateAcceptsTheDeclarationWithoutExamples(t *testing.T) {
	code, report := runRuleExampleValidate(t, atMostWorkspace(t, ""))
	if code != 0 || !report.OK {
		t.Fatalf("code=%d report=%+v", code, report)
	}
}

// Among the attributes of its record, a rule may name one of the input's type.
// The model has no unit or currency, so money and a plain decimal are both
// numbers, while a day is not. An authoring form that offered fewer
// attributes than this would be guessing a unit (#5847).
func TestValidateNarrowsARuleInputByTypeAndNotByUnit(t *testing.T) {
	for _, c := range []struct {
		amount string
		code   string
	}{
		{amount: "std.money"},
		{amount: "std.date", code: "SEMANTIC_VALIDATION_OPERATOR_REQUIRES_NUMERIC_ATTRIBUTE"},
	} {
		t.Run(c.amount, func(t *testing.T) {
			root := atMostWorkspace(t, "")
			data := strings.Replace(atMostData, "amount type std.decimal", "amount type "+c.amount, 1)
			if data == atMostData {
				t.Fatal("the fixture no longer declares the amount this test changes")
			}
			if err := os.WriteFile(filepath.Join(root, "semantic/organization/organization.tei"), []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
			code, report := runRuleExampleValidate(t, root)
			if c.code == "" {
				if code != 0 || !report.OK || len(report.Diagnostics) != 0 {
					t.Fatalf("code=%d report=%+v", code, report)
				}
				return
			}
			if code != 1 || len(report.Diagnostics) != 1 || string(report.Diagnostics[0].Diagnostic.Code) != c.code {
				t.Fatalf("code=%d report=%+v", code, report)
			}
		})
	}
}
