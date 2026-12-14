package reportmedia_test

import (
	"context"
	"testing"

	"tei/internal/reportmedia"
)

// budgetDocument is a document a caller might plan a budget for: two headed
// sections, small enough that the size is stable between runs.
func budgetDocument() reportmedia.Document {
	return reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "budgeted",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{
			{Heading: "Header", Fields: []reportmedia.Field{
				{Label: "Report", Value: reportmedia.Value("Header summary")},
			}},
			{Heading: "Detail"},
		},
	}
}

// The budget predicts the exact number of bytes the rendered file will occupy:
// the render produces exactly that many bytes, because both come from the same
// layout run.
func TestPlanBudgetPredictsTheExactRenderedSize(t *testing.T) {
	budget, err := reportmedia.PlanBudget(budgetDocument(), "xlsx", reportmedia.LayoutOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if budget.Bytes <= 0 {
		t.Fatalf("bytes = %d, want a positive count", budget.Bytes)
	}
	if budget.Medium != "xlsx" {
		t.Fatalf("medium = %q", budget.Medium)
	}
	rendered, err := reportmedia.RenderWithOptions(testContext(), budgetDocument(), "xlsx", reportmedia.LayoutOptions{}, reportmedia.DefaultMaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	if rendered.Format != "xlsx" {
		t.Fatalf("rendered format = %q", rendered.Format)
	}
	if len(rendered.Bytes) != budget.Bytes {
		t.Fatalf("the plan said %d bytes, the render produced %d", budget.Bytes, len(rendered.Bytes))
	}
}

// The budget for a PDF also names the page count, because a caller that stores
// an issued PDF records both the size and the pages it occupies.
func TestPlanBudgetForPDFNamesThePages(t *testing.T) {
	budget, err := reportmedia.PlanBudget(budgetDocument(), "pdf", reportmedia.LayoutOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	if budget.Pages <= 0 {
		t.Fatalf("pages = %d, want a positive count", budget.Pages)
	}
	rendered, err := reportmedia.RenderWithOptions(testContext(), budgetDocument(), "pdf", reportmedia.LayoutOptions{Book: true}, reportmedia.DefaultMaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(rendered.Bytes) != budget.Bytes {
		t.Fatalf("the plan said %d bytes, the render produced %d", budget.Bytes, len(rendered.Bytes))
	}
}

// The two media occupy a different number of bytes for the same document, so a
// caller planning both needs two answers.
func TestPlanBudgetDiffersBetweenMedia(t *testing.T) {
	xlsx, err := reportmedia.PlanBudget(budgetDocument(), "xlsx", reportmedia.LayoutOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := reportmedia.PlanBudget(budgetDocument(), "pdf", reportmedia.LayoutOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	if xlsx.Bytes == pdf.Bytes {
		t.Fatalf("both media produced %d bytes", xlsx.Bytes)
	}
}

// An unknown medium is an input error, and the refusal names the medium rather
// than producing a budget of zero.
func TestPlanBudgetRefusesAnUnknownMedium(t *testing.T) {
	if _, err := reportmedia.PlanBudget(budgetDocument(), "docx", reportmedia.LayoutOptions{}); err == nil {
		t.Fatal("docx was accepted")
	}
}

// testContext returns the context the render calls in this file use.
func testContext() (ctx context.Context) { return context.Background() }
