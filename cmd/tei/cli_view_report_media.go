package main

import (
	"fmt"

	"tei/internal/applicationview"
	"tei/internal/reportmedia"
)

// isDocumentFormat reports whether a format is rendered from the neutral
// document rather than from the view's text or HTML form.
func isDocumentFormat(format string) bool { return reportmedia.IsFormat(format) }

// viewDocument turns a resolved view into the neutral document the medium
// renderers read. A view with no report form is an error rather than an empty
// sheet: a command pattern is not a report.
func viewDocument(view any) (reportmedia.Document, error) {
	switch value := view.(type) {
	case applicationview.View:
		return reportmedia.FromRecord(value), nil
	case applicationview.HeaderDetailView:
		return reportmedia.FromHeaderDetail(value), nil
	case applicationview.BrowseView:
		return reportmedia.FromBrowse(value), nil
	default:
		return reportmedia.Document{}, fmt.Errorf("%T has no report document", view)
	}
}
