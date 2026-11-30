package operations

import (
	"strings"
	"testing"

	"tei/internal/syntax"
	"tei/internal/workspace"
)

// A one-record example whose day column is empty states a record that holds no
// day. That is not the same as a row nobody read: the empty cell is a value the
// author wrote nothing into, so the rule is undecided and the reason names the
// missing value (value-null) rather than an unread row.
//
// The answer alone does not tell the two apart: an empty cell and a `not-fetched`
// cell both leave the rule undecided. The expectation is therefore written as
// satisfied, which makes the check report the reason it reached. A reader that
// took the empty cell as a value would answer satisfied and report nothing; one
// that took it as unread reports the unread reason.
//
// The one-record day tests beside this one cover a written day and a day before
// its deadline; neither states what an empty day column means. The row form has
// that expectation already (rowset_date_absent_mapping_real_db_test.go reads it
// from real PostgreSQL rows), so the one-record form is the gap.
func TestAOneRecordDayCellLeftEmptyStatesANullDay(t *testing.T) {
	loaded := dayItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		dayItemExample(syntax.RuleExampleSatisfied, "", "2026-04-01"),
	}
	var reasons []string
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != RuleExampleMismatchCode {
			continue
		}
		reasons = append(reasons, diagnostic.Diagnostic.Message)
	}
	if len(reasons) == 0 {
		t.Fatal("an empty day cell was answered as a satisfied rule, not as a record holding no day")
	}
	for _, message := range reasons {
		if strings.Contains(message, "not-fetched") {
			t.Fatalf("an empty day cell was read as an unread row: %s", message)
		}
	}
}

// The word for "not read" is its own state, so a cell that writes it is reported
// as unread rather than as a record holding no day.
func TestAOneRecordDayCellWithTheNotReadWordStatesAnUnreadRow(t *testing.T) {
	loaded := dayItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		dayItemExample(syntax.RuleExampleSatisfied, "not-fetched", "2026-04-01"),
	}
	var reasons []string
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != RuleExampleMismatchCode {
			continue
		}
		reasons = append(reasons, diagnostic.Diagnostic.Message)
	}
	if len(reasons) == 0 {
		t.Fatal("the not-read word was answered as a satisfied rule, not as an unread row")
	}
	for _, message := range reasons {
		if !strings.Contains(message, "not-fetched") {
			t.Fatalf("the not-read word was not read as unread: %s", message)
		}
	}
}
