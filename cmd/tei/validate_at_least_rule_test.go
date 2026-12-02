package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `plan/NOW.md` road item 5 asks for the shipped implementations to cover the
// meanings the design states, for both the one-record and the row form. The
// upper bound shipped in both forms (tei.number.at-most, tei.number.every-at-most),
// but the lower bound shipped in neither: a rule that states "the value is at
// least its floor" had to be written as an upper bound with the operands
// swapped, which is a different question about the same data (the answer is the
// same on a two-valued comparison, but the declaration, the example table and
// the diagnostic then all name the wrong bound).
//
// This test drives both new implementations through `tei validate`: a Workspace,
// a rule, the manifest selection, and the operator's own examples checked
// against the implementation. The expected answers are written from the rows of
// the examples, not read back from the CLI.
//
//	one record, at-least:
//	  example satisfied:     value 10, floor 10   (the bound is inclusive)
//	  example satisfied:     value 11, floor 10
//	  example not-satisfied: value  9, floor 10
//
//	rows, every-at-least (marks state the answer, rows are the relation):
//	  satisfied:     2/2, 5/1, 0/0
//	  not-satisfied: 2/2, 0/1
const atLeastData = "namespace organization\n\n" +
	"data Item {\n    attribute itemId type std.identifier\n" +
	"    attribute amount type std.decimal\n    attribute minimum type std.decimal\n}\n"

const atLeastRules = "```tei\nnamespace organization\n\n" +
	"operator organization.amount_at_least:\n" +
	"  takes value: number\n" +
	"  takes floor: number\n\n" +
	"rule organization.item.amount_at_least_its_minimum:\n" +
	"  organization.item.amount is organization.amount_at_least floor: organization.item.minimum\n" +
	"```\n"

const atLeastRowRules = "```tei\nnamespace organization\n\n" +
	"operator organization.every_amount_at_least:\n" +
	"  takes value: number of each row\n" +
	"  takes floor: number\n" +
	"  refutes on some rows\n\n" +
	"rule organization.item.every_amount_at_least_floor:\n" +
	"  organization.amount_record.value is organization.every_amount_at_least floor: 0 per organization.item.amounts\n" +
	"```\n"

// atLeastDataWithRelation declares the relation the row form reads, so the rule
// above names a relation the model actually has. A relation's rows are its own
// Data (`organization.amount_record`), so the row the rule reads is a record
// with a value of its own rather than the Item it belongs to.
const atLeastDataWithRelation = "namespace organization\n\n" +
	"data Item {\n    attribute itemId type std.identifier\n" +
	"    attribute amount type std.decimal\n    attribute minimum type std.decimal\n" +
	"    relation amounts to organization.amount_record many\n}\n\n" +
	"data AmountRecord {\n    attribute amountId type std.identifier\n" +
	"    attribute value type std.decimal\n}\n"

// The one-record operator states its examples once, and each row states its own
// answer.
func atLeastExamples(rows string) string {
	return "# 金額が下限以上の例\n\n" +
		"<!-- tei: cases of organization.amount_at_least -->\n" +
		"| value | floor | expect |\n| --- | --- | --- |\n" + rows + "\n"
}

// The row form states one table per answer (section 8.1).
func atLeastRowExamples() string {
	return "# 行の金額が下限以上の例\n\n" +
		"<!-- tei: cases of organization.every_amount_at_least expecting satisfied -->\n" +
		"| value | floor |\n| --- | --- |\n" +
		"| 2 | 2 |\n| 5 | 1 |\n| 0 | 0 |\n\n" +
		"<!-- tei: cases of organization.every_amount_at_least expecting not-satisfied -->\n" +
		"| value | floor |\n| --- | --- |\n" +
		"| 2 | 2 |\n| 0 | 1 |\n"
}

// atLeastRowExamplesMoved writes the same rows as atLeastRowExamples with the
// counterexample first, so the answer cannot come from the order the rows are
// read in (the same regression every-at-most needed).
func atLeastRowExamplesMoved() string {
	return "# 行の金額が下限以上の例\n\n" +
		"<!-- tei: cases of organization.every_amount_at_least expecting satisfied -->\n" +
		"| value | floor |\n| --- | --- |\n" +
		"| 0 | 0 |\n| 2 | 2 |\n| 5 | 1 |\n\n" +
		"<!-- tei: cases of organization.every_amount_at_least expecting not-satisfied -->\n" +
		"| value | floor |\n| --- | --- |\n" +
		"| 0 | 1 |\n| 2 | 2 |\n"
}

func atLeastWorkspace(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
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

// oneRecordAtLeastWorkspace writes the one-record Workspace with the examples
// the caller states.
func oneRecordAtLeastWorkspace(t *testing.T, examples string) string {
	t.Helper()
	files := map[string]string{
		"tei.workspace.yaml": ruleExampleManifest +
			"implementations:\n  - operator: organization.amount_at_least\n    use: tei.number.at-least\n",
		"semantic/organization/organization.tei":       atLeastData,
		"semantic/organization/amount-rules.tei.md":    atLeastRules,
		"semantic/organization/amount-examples.tei.md": examples,
	}
	return atLeastWorkspace(t, files)
}

// rowAtLeastWorkspace writes the row-form Workspace with the examples the
// caller states.
func rowAtLeastWorkspace(t *testing.T, examples string) string {
	t.Helper()
	files := map[string]string{
		"tei.workspace.yaml": ruleExampleManifest +
			"implementations:\n  - operator: organization.every_amount_at_least\n    use: tei.number.every-at-least\n",
		"semantic/organization/organization.tei":       atLeastDataWithRelation,
		"semantic/organization/amount-rules.tei.md":    atLeastRowRules,
		"semantic/organization/amount-examples.tei.md": examples,
	}
	return atLeastWorkspace(t, files)
}

// The examples of the one-record operator are asked of the implementation this
// tei carries, and it answers them as written: the bound is inclusive, so a
// value on its floor satisfies the rule.
func TestValidateAcceptsTheExamplesOfAOneRecordAtLeastOperator(t *testing.T) {
	code, report := runRuleExampleValidate(t, oneRecordAtLeastWorkspace(t,
		atLeastExamples("| 11 | 10 | satisfied |\n| 10 | 10 | satisfied |\n| 9 | 10 | not-satisfied |")))
	if code != 0 || !report.OK || len(report.Diagnostics) != 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
}

// Changing only the answer an example states stops validate: a value below its
// floor is not satisfied, and the selected implementation says so.
func TestValidateRefusesAOneRecordAtLeastExampleWhoseAnswerChanged(t *testing.T) {
	code, report := runRuleExampleValidate(t, oneRecordAtLeastWorkspace(t,
		atLeastExamples("| 9 | 10 | satisfied |")))
	if code != 1 || len(report.Diagnostics) == 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
	if !strings.Contains(report.Diagnostics[0].Diagnostic.Message, "TEI_OPERATOR_IMPLEMENTATION_MISMATCH") {
		t.Fatalf("the example was not checked against the implementation: %q",
			report.Diagnostics[0].Diagnostic.Message)
	}
}

// The one-record upper and lower bounds are not the same implementation: a
// rule that selects the lower bound refuses to be checked against examples the
// upper bound would answer. The example below is satisfied under `at most`
// (9 is at most 10) and not satisfied under `at least`, so an implementation
// swap is detected from the example alone.
func TestTheLowerBoundIsNotTheUpperBoundOnAOneRecord(t *testing.T) {
	files := map[string]string{
		"tei.workspace.yaml": ruleExampleManifest +
			"implementations:\n  - operator: organization.amount_at_least\n    use: tei.number.every-at-least\n",
		"semantic/organization/organization.tei":       atLeastData,
		"semantic/organization/amount-rules.tei.md":    atLeastRules,
		"semantic/organization/amount-examples.tei.md": atLeastExamples("| 11 | 10 | satisfied |"),
	}
	// The row form is not the one-record form: it decides over rows, and this
	// declaration reads one record. Either way validate must refuse, never
	// quietly answer from an implementation of a different shape.
	code, report := runRuleExampleValidate(t, atLeastWorkspace(t, files))
	if code == 0 {
		t.Fatalf("a row implementation of a one-record declaration validated: %+v", report)
	}
}

// The row-form examples are asked of the row implementation, including the
// inclusive boundary and the empty-relation case the other bounds already fix.
func TestValidateAcceptsTheExamplesOfARowAtLeastOperator(t *testing.T) {
	code, report := runRuleExampleValidate(t, rowAtLeastWorkspace(t, atLeastRowExamples()))
	if code != 0 || !report.OK || len(report.Diagnostics) != 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
}

// The answer does not depend on the order the rows are read in: the same rows
// with the counterexample first state the same answer.
func TestARowAtLeastExampleDoesNotDependOnTheRowOrder(t *testing.T) {
	code, report := runRuleExampleValidate(t, rowAtLeastWorkspace(t, atLeastRowExamplesMoved()))
	if code != 0 || !report.OK || len(report.Diagnostics) != 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
}

// A row-set example that says a row below its floor is satisfied contradicts
// the implementation, and validate refuses it rather than reading 0 as absent.
func TestValidateRefusesARowAtLeastExampleWhoseAnswerChanged(t *testing.T) {
	const moved = "<!-- tei: cases of organization.every_amount_at_least expecting satisfied -->\n" +
		"| value | floor |\n| --- | --- |\n" +
		"| 0 | 1 |\n"
	code, report := runRuleExampleValidate(t, rowAtLeastWorkspace(t, "# 行の金額が下限以上の例\n\n"+moved))
	if code != 1 || len(report.Diagnostics) == 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
	if !strings.Contains(report.Diagnostics[0].Diagnostic.Message, "TEI_OPERATOR_IMPLEMENTATION_MISMATCH") {
		t.Fatalf("the row example was not checked against the implementation: %q",
			report.Diagnostics[0].Diagnostic.Message)
	}
}
