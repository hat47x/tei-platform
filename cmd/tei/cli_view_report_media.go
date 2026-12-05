package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/ir"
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

// headerDetailDocumentOf builds the header-detail document from the resolved
// view plus the values one real read returned.
func headerDetailDocumentOf(world ir.World, applicationID, patternID core.CanonicalID, rows reportmedia.ReadRows) (reportmedia.Document, error) {
	view, err := applicationview.BuildHeaderDetail(world, applicationID, patternID)
	if err != nil {
		return reportmedia.Document{}, err
	}
	return reportmedia.FromHeaderDetailRead(view, rows), nil
}

// browseDocumentOf builds the browse document from the resolved view plus the
// values one real read returned.
func browseDocumentOf(world ir.World, applicationID, patternID core.CanonicalID, rows reportmedia.ReadRows) (reportmedia.Document, error) {
	view, err := applicationview.BuildBrowse(world, applicationID, patternID)
	if err != nil {
		return reportmedia.Document{}, err
	}
	return reportmedia.FromBrowseRead(view, rows), nil
}

// writeReadMedium renders a read-backed document into one medium.
//
// The caller passes the resolved view and the rows separately so this function
// cannot build a document from a read alone: the structure has to come from the
// resolved meaning, and a medium that assembled its own columns would be a
// second reading of the model.
func writeReadMedium(
	out io.Writer,
	document reportmedia.Document,
	format string,
	book bool,
) (int, error) {
	rendered, err := reportmedia.RenderWithOptions(context.Background(), document, format,
		reportmedia.LayoutOptions{Book: book}, reportmedia.DefaultMaxBytes)
	if errors.Is(err, reportmedia.ErrUnsupportedCharacter) {
		return failViewMedium(out, format, err)
	}
	if err != nil {
		return failViewMedium(out, format, err)
	}
	if _, err := out.Write(rendered.Bytes); err != nil {
		return 2, err
	}
	return 0, nil
}

// failViewMedium reports a medium that could not be produced in the same
// envelope shape the other failures use.
func failViewMedium(out io.Writer, format string, err error) (int, error) {
	report := cliViewReport{
		SchemaVersion: "tei.cli.view/v0",
		Error: &cliInspectionFailure{
			Code:    "VIEW_MEDIUM_FAILED",
			Message: "view -format " + format + " " + err.Error(),
		},
	}
	return writeViewReport(out, report, 1)
}
