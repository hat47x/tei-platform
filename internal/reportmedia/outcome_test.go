package reportmedia_test

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// outcomeRendered is what a render of the budget document produced.
func outcomeRendered(t *testing.T) reportmedia.Rendered {
	t.Helper()
	document := reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "outcome",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{
			{Heading: "Header", Fields: []reportmedia.Field{
				{Label: "Report", Value: reportmedia.Value("summary")},
			}},
		},
	}
	rendered, err := reportmedia.RenderWithOptions(testContext(), document, "xlsx", reportmedia.LayoutOptions{}, reportmedia.DefaultMaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	return rendered
}

// The outcome says what the act produced: the medium, the size, and whether
// the render stayed within the budget the caller reserved.
func TestPlanIssuanceOutcomeRecordsWhatTheActProduced(t *testing.T) {
	rendered := outcomeRendered(t)
	outcome, err := reportmedia.PlanIssuanceOutcome(rendered, reportmedia.DefaultMaxBytes, 0)
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Medium != "xlsx" {
		t.Fatalf("medium = %q", outcome.Medium)
	}
	if outcome.Bytes != len(rendered.Bytes) {
		t.Fatalf("bytes = %d, want %d", outcome.Bytes, len(rendered.Bytes))
	}
	if !outcome.WithinBudget {
		t.Fatal("a render within its budget was recorded as outside it")
	}
}

// A render that exceeded its budget produced no file to deliver, so the
// outcome records that and the reason names both numbers.
func TestAssertBudgetNamesTheNumbers(t *testing.T) {
	rendered := outcomeRendered(t)
	outcome, err := reportmedia.PlanIssuanceOutcome(rendered, reportmedia.DefaultMaxBytes, 0)
	if err != nil {
		t.Fatal(err)
	}
	tight := 10
	outcome.Bytes = len(rendered.Bytes)
	outcome.WithinBudget = false
	err = outcome.AssertBudget(tight)
	if !errors.Is(err, reportmedia.ErrRenderBudget) {
		t.Fatalf("err = %v, want ErrRenderBudget", err)
	}
	// The reason carries both numbers, so the caller's record says what the
	// render needed and what was reserved.
	if !strings.Contains(err.Error(), "bytes for a budget of") {
		t.Fatalf("the reason does not name the numbers: %v", err)
	}
}

// A render that stayed within its budget asserts cleanly.
func TestAssertBudgetAcceptsAWithinBudgetOutcome(t *testing.T) {
	rendered := outcomeRendered(t)
	outcome, err := reportmedia.PlanIssuanceOutcome(rendered, reportmedia.DefaultMaxBytes, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := outcome.AssertBudget(reportmedia.DefaultMaxBytes); err != nil {
		t.Fatal(err)
	}
}

// An outcome without a medium or without bytes is refused: a record that says
// an act happened but not what it produced is not an outcome.
func TestPlanIssuanceOutcomeRefusesAnEmptyRender(t *testing.T) {
	if _, err := reportmedia.PlanIssuanceOutcome(reportmedia.Rendered{}, reportmedia.DefaultMaxBytes, 0); err == nil {
		t.Fatal("an outcome without a medium was accepted")
	}
	empty := reportmedia.Rendered{Format: "xlsx", Bytes: nil}
	if _, err := reportmedia.PlanIssuanceOutcome(empty, reportmedia.DefaultMaxBytes, 0); err == nil {
		t.Fatal("an outcome without bytes was accepted")
	}
}

// A budget that was not reserved is refused. A caller that recorded an outcome
// without saying what space it reserved could not be checked later.
func TestPlanIssuanceOutcomeRefusesAnUnreservedBudget(t *testing.T) {
	rendered := outcomeRendered(t)
	if _, err := reportmedia.PlanIssuanceOutcome(rendered, 0, 0); err == nil {
		t.Fatal("an outcome without a reserved budget was accepted")
	}
}
