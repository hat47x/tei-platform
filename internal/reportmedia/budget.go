package reportmedia

import (
	"context"
	"fmt"
)

// The budget contract answers the question an issuance planning has to settle
// before it renders: how many bytes will this report occupy?
//
// A caller that stores issued reports needs the size up front, because the
// budget is what stops a render from being accepted after it exceeded the
// space the caller reserved. A plan that predicted the page count but not the
// size would let a caller reserve too little and then refuse a render it had
// already recorded as issued.

// LayoutBudget is the predicted size of one medium's rendering of a document.
type LayoutBudget struct {
	// Medium is the medium the budget is for. The same document occupies a
	// different number of bytes as a workbook than as a PDF.
	Medium string `json:"medium"`
	// Bytes is the predicted size of the rendered file.
	Bytes int `json:"bytes"`
	// Pages is the number of pages the document occupies, when the medium has
	// pages. A workbook has none and reports 0.
	Pages int `json:"pages,omitempty"`
}

// PlanBudget predicts the size of the rendering for one medium.
//
// The prediction renders the document and measures what it produced, so the
// number a caller reserves is the number the render will need. It is a
// prediction, not a promise: rendering the document is still what produces the
// bytes, and the budget says nothing about whether the bytes are correct.
func PlanBudget(document Document, format string, options LayoutOptions) (LayoutBudget, error) {
	if !IsFormat(format) {
		return LayoutBudget{}, fmt.Errorf("unsupported report medium %q", format)
	}
	rendered, err := RenderWithOptions(context.Background(), document, format, options, DefaultMaxBytes)
	if err != nil {
		return LayoutBudget{}, err
	}
	budget := LayoutBudget{Medium: rendered.Format, Bytes: len(rendered.Bytes)}
	if format == FormatPDF {
		contract, err := LayoutContractOf(document, PDFOptions{Book: options.Book, Landscape: options.Landscape, Font: options.Font}, nil)
		if err != nil {
			return LayoutBudget{}, err
		}
		budget.Pages = contract.Numbering.Pages
	}
	return budget, nil
}
