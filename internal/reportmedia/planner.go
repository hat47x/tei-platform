package reportmedia

// The planner contract answers a question before anything is rendered: how
// many pages will this document occupy, and where will each chapter start?
//
// A caller that issues a report needs that answer before it renders. An
// issuance record that says "3 pages" and a file that turns out to have 5
// would contradict each other, and a caller that reserves a page budget needs
// the number up front. The planner computes the answer from the same layout
// the renderer runs, so the plan and the file cannot disagree about it.

// LayoutPlan is the predicted layout of a document.
type LayoutPlan struct {
	// Pages is the number of pages the document occupies.
	Pages int `json:"pages"`
	// Chapters lists where each headed section starts, in the document's own
	// order. The numbers are the chapter numbers of this volume: they start at
	// 1 unless a continuation is given.
	Chapters []BookChapter `json:"chapters,omitempty"`
}

// PlanLayout predicts the layout of a document before it is rendered.
//
// The prediction is computed from the same layout the PDF writer runs, so a
// caller can plan an issuance and then render it and get the same page count.
// A plan is a prediction, not a promise: rendering the document is still what
// produces the file, and the plan says nothing about whether the bytes are
// correct.
func PlanLayout(document Document, options PDFOptions, prior *BookContinuation) (LayoutPlan, error) {
	contract, err := LayoutContractOf(document, options, prior)
	if err != nil {
		return LayoutPlan{}, err
	}
	return LayoutPlan{
		Pages:    contract.Numbering.Pages,
		Chapters: contract.Numbering.Chapters,
	}, nil
}
