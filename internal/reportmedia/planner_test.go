package reportmedia_test

import (
	"testing"

	"tei/internal/reportmedia"
)

// plannerDocument is a document a caller might plan an issuance for: two headed
// sections, so the plan has chapters to name.
func plannerDocument() reportmedia.Document {
	return reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "planned",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{
			{Heading: "Header"},
			{Heading: "Detail"},
		},
	}
}

// The plan predicts the page count the rendered file will have, so a caller can
// plan an issuance and then render it and get the same number.
func TestPlanLayoutPredictsTheRenderedPageCount(t *testing.T) {
	plan, err := reportmedia.PlanLayout(plannerDocument(), reportmedia.PDFOptions{Book: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Pages <= 0 {
		t.Fatalf("pages = %d, want a positive count", plan.Pages)
	}
	// The rendered file must have the same page count.
	rendered, err := reportmedia.PDFWithOptions(plannerDocument(), reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, rendered)
	if len(pages) != plan.Pages {
		t.Fatalf("the plan said %d pages, the file has %d", plan.Pages, len(pages))
	}
}

// The plan names the chapters in the document's own order, and the chapter
// numbers start at 1 when no continuation is given.
func TestPlanLayoutNamesTheChaptersInOrder(t *testing.T) {
	plan, err := reportmedia.PlanLayout(plannerDocument(), reportmedia.PDFOptions{Book: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(plan.Chapters))
	}
	if plan.Chapters[0].Number != 1 || plan.Chapters[0].Heading != "Header" {
		t.Fatalf("first chapter = %+v", plan.Chapters[0])
	}
	if plan.Chapters[1].Number != 2 || plan.Chapters[1].Heading != "Detail" {
		t.Fatalf("second chapter = %+v", plan.Chapters[1])
	}
}

// A continuation carries into the plan, so a caller planning volume 2 gets the
// chapter numbers volume 2 will carry.
func TestPlanLayoutCarriesAContinuation(t *testing.T) {
	prior := reportmedia.BookContinuation{Series: "sales.manual", PreviousChapter: 5, PreviousPages: 40}
	plan, err := reportmedia.PlanLayout(continuationDocument(), reportmedia.PDFOptions{Book: true}, &prior)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(plan.Chapters))
	}
	if plan.Chapters[0].Number != 6 {
		t.Fatalf("the first chapter is %d, want 6", plan.Chapters[0].Number)
	}
}

// The plan and the contract agree, because both are computed from the same
// layout. Two answers would leave a caller unable to tell which to trust.
func TestPlanLayoutAgreesWithTheContract(t *testing.T) {
	plan, err := reportmedia.PlanLayout(plannerDocument(), reportmedia.PDFOptions{Book: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := reportmedia.LayoutContractOf(plannerDocument(), reportmedia.PDFOptions{Book: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Pages != contract.Numbering.Pages {
		t.Fatalf("the plan says %d pages, the contract says %d", plan.Pages, contract.Numbering.Pages)
	}
	if len(plan.Chapters) != len(contract.Numbering.Chapters) {
		t.Fatalf("chapter counts differ: %d vs %d", len(plan.Chapters), len(contract.Numbering.Chapters))
	}
	for i := range plan.Chapters {
		if plan.Chapters[i] != contract.Numbering.Chapters[i] {
			t.Fatalf("chapter %d differs: %+v vs %+v", i, plan.Chapters[i], contract.Numbering.Chapters[i])
		}
	}
}
