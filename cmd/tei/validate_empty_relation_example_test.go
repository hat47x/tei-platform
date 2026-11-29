package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Section 8.2 decided how an empty relation is written as one example of a row
// operator: the mark carries the clause `over no rows`, and the table has its
// header and delimiter with no body row. The section states three expectations,
// and until now they were pinned only while scanning the markdown. This test
// drives all three through the product path: a Workspace, the Load, the example
// check against a selected implementation, and `tei validate` itself.
//
// The expectations are written from section 8.2, not from the code:
//
//	(1) an empty relation with the clause passes validate
//	(2) a body with no row and no clause is refused, and the refusal names the clause
//	(3) an empty cell is one row holding no value, not an empty relation
//
// The operator is `tei.number.every-at-most`: every row's value is at most its
// limit, which an empty relation satisfies because no row refutes it.

const emptyRelationData = "namespace organization\n\n" +
	"data Department {\n    attribute departmentId type std.identifier\n" +
	"    relation members to organization.membership many\n}\n\n" +
	"data Membership {\n    attribute personId type std.identifier\n" +
	"    attribute seatNumber type std.integer\n}\n"

const emptyRelationRules = "```tei\nnamespace organization\n\n" +
	"operator organization.every_seat_at_most:\n" +
	"  takes value: number of each row\n" +
	"  takes limit: number\n" +
	"  refutes on some rows\n\n" +
	"rule organization.department.members.seat_at_most:\n" +
	"  organization.membership.seat_number is organization.every_seat_at_most limit: 10 per organization.department.members\n```\n"

const emptyRelationSelection = "implementations:\n  - operator: organization.every_seat_at_most\n    use: tei.number.every-at-most\n"

const emptyRelationExampleDocument = "semantic/organization/seat-examples.tei.md"

// emptyRelationExamples writes the two tables the tests edit: one that states
// the empty relation and one that states a row whose seat is ten.
func emptyRelationExamples(emptyRows, statedRows string) string {
	return "# 席番号の例\n\n" +
		"<!-- tei: cases of organization.every_seat_at_most expecting satisfied over no rows -->\n" +
		"| value | limit |\n| --- | --- |\n" + emptyRows + "\n" +
		"<!-- tei: cases of organization.every_seat_at_most expecting satisfied -->\n" +
		"| value | limit |\n| --- | --- |\n" + statedRows + "\n"
}

func emptyRelationWorkspace(t *testing.T, examples string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":                      ruleExampleManifest + emptyRelationSelection,
		"semantic/organization/organization.tei":  emptyRelationData,
		"semantic/organization/seat-rules.tei.md": emptyRelationRules,
		emptyRelationExampleDocument:              examples,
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

// (1) The empty relation is one example, and the implementation this tei carries
// answers it satisfied, so validate reports nothing.
func TestValidateAcceptsTheEmptyRelationExample(t *testing.T) {
	code, report := runRuleExampleValidate(t, emptyRelationWorkspace(t,
		emptyRelationExamples("", "| 10 | 10 |")))
	if code != 0 || !report.OK || len(report.Diagnostics) != 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
}

// The empty relation is asked of the implementation rather than skipped: an
// implementation that answers the empty relation differently is refused, so the
// example states a question the operator really answers.
func TestValidateRefusesANonEmptyAnswerForTheEmptyRelation(t *testing.T) {
	examples := strings.Replace(emptyRelationExamples("", "| 10 | 10 |"),
		"expecting satisfied over no rows", "expecting not-satisfied over no rows", 1)
	code, report := runRuleExampleValidate(t, emptyRelationWorkspace(t, examples))
	if code != 1 || len(report.Diagnostics) == 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
	if !strings.Contains(report.Diagnostics[0].Diagnostic.Message, "TEI_OPERATOR_IMPLEMENTATION_MISMATCH") {
		t.Fatalf("the empty relation was not asked of the implementation: %q",
			report.Diagnostics[0].Diagnostic.Message)
	}
}

// (2) A table whose body the author left unwritten and whose mark has no clause
// is a writing mistake, not an empty relation, and the refusal names the clause.
func TestValidateRefusesAnEmptyTableWithoutTheClause(t *testing.T) {
	examples := strings.Replace(emptyRelationExamples("", "| 10 | 10 |"),
		" expecting satisfied over no rows", " expecting satisfied", 1)
	code, report := runRuleExampleValidate(t, emptyRelationWorkspace(t, examples))
	if code != 1 || len(report.Diagnostics) == 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
	var found bool
	for _, diagnostic := range report.Diagnostics {
		if !strings.Contains(diagnostic.Diagnostic.Message, "over no rows") {
			continue
		}
		found = true
	}
	if !found {
		t.Fatalf("the refusal does not name the clause: %+v", report.Diagnostics)
	}
}

// (3) One empty cell is one row that holds no value, and the example says so
// itself: a row with no value is undecided, so a table that states it satisfied
// is refused. Reading the empty cell as an empty relation would answer satisfied
// and pass, which is the mistake this pins.
func TestValidateReadsAnEmptyCellAsARowThatHoldsNoValue(t *testing.T) {
	examples := strings.Replace(emptyRelationExamples("", "| 10 | 10 |"),
		"| 10 | 10 |", "| | 10 |", 1)
	code, report := runRuleExampleValidate(t, emptyRelationWorkspace(t, examples))
	if code != 1 || len(report.Diagnostics) == 0 {
		t.Fatalf("code=%d report=%+v", code, report)
	}
	message := report.Diagnostics[0].Diagnostic.Message
	if !strings.Contains(message, "TEI_OPERATOR_IMPLEMENTATION_MISMATCH") {
		t.Fatalf("the empty cell was not read as a row: %q", message)
	}
	if !strings.Contains(message, "undecided") {
		t.Fatalf("the refusal does not say the row holds no value: %q", message)
	}
}
