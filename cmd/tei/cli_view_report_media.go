package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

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
//
// When issuedAt is set, the rendered bytes carry the issuance identity: the
// report, the medium, the content digest and the moment of issue. When the
// medium named the face that carried the text, the header also carries it, so
// a reader of the issued file can tell which face printed it. A file that
// was issued can then be recognised as the same act when it is handed over
// again, rather than as a file whose name happens to match.
func writeReadMedium(
	out io.Writer,
	document reportmedia.Document,
	root string,
	format string,
	layout reportmedia.LayoutOptions,
	issuedAt string,
	place reportmedia.XLSXTemplatePlace,
) (int, error) {
	var rendered reportmedia.Rendered
	var err error
	handled := false
	if format == reportmedia.FormatXLSX {
		var filled []byte
		filled, handled, err = renderXLSXIntoDeclaredTemplate(document, root, place)
		if handled && err == nil {
			rendered = reportmedia.Rendered{Bytes: filled, MediaType: reportmedia.MediaTypeXLSX, Format: reportmedia.FormatXLSX}
		}
	}
	if !handled {
		rendered, err = reportmedia.RenderWithOptions(context.Background(), document, format,
			layout, reportmedia.DefaultMaxBytes)
	}
	if err != nil {
		return failViewMedium(out, format, err)
	}
	content := rendered.Bytes
	if issuedAt != "" {
		issuance, err := reportmedia.NewIssuance(
			reportmedia.IssuanceInitial,
			document.Source.Pattern,
			format,
			content,
			issuedAt,
			nil,
		)
		if err != nil {
			return failViewMedium(out, format, err)
		}
		content = append(issuanceEnvelope(issuance, rendered.Face), content...)
	}
	if _, err := out.Write(content); err != nil {
		return 2, err
	}
	return 0, nil
}

// issuanceEnvelope is the header the issued bytes carry, including the face when named.
//
// It is a comment, not a wrapper: the bytes after it are the file a reader
// opens. Wrapping the file in an envelope would make every issued report
// something other than the report itself, and a reader would have to unwrap it
// before they could see anything.
func issuanceEnvelope(issuance reportmedia.Issuance, face string) []byte {
	var b strings.Builder
	b.WriteString("%TEI-REPORT-ISSUANCE/1\n")
	b.WriteString("kind=" + string(issuance.Kind) + "\n")
	b.WriteString("report=" + issuance.Report + "\n")
	b.WriteString("media=" + issuance.Media + "\n")
	b.WriteString("id=" + issuance.ID + "\n")
	b.WriteString("contentDigest=" + issuance.ContentDigest + "\n")
	b.WriteString("issuedAt=" + issuance.IssuedAt + "\n")
	if issuance.Replaces != "" {
		b.WriteString("replaces=" + issuance.Replaces + "\n")
	}
	if face != "" {
		b.WriteString("face=" + face + "\n")
	}
	b.WriteString("%\n")
	return []byte(b.String())
}

// failViewMedium reports a medium that could not be produced in the same
// envelope shape the other failures use.
func failViewMedium(out io.Writer, format string, err error) (int, error) {
	code := "VIEW_MEDIUM_FAILED"
	switch {
	case errors.Is(err, reportmedia.ErrUnsupportedFont):
		code = "VIEW_MEDIUM_UNSUPPORTED_FONT"
	case errors.Is(err, reportmedia.ErrUnsupportedCharacter):
		code = "VIEW_MEDIUM_UNSUPPORTED_TEXT"
	}
	report := cliViewReport{
		SchemaVersion: "tei.cli.view/v0",
		Error: &cliInspectionFailure{
			Code:    code,
			Message: "view -format " + format + " " + err.Error(),
		},
	}
	return writeViewReport(out, report, 1)
}
