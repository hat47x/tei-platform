package reportmedia_test

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// lossDocument is a document that carries a field the template does not show,
// which is what makes a loss note necessary.
func lossDocument() (reportmedia.Document, reportmedia.TemplateSemantics) {
	document := reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "loss note",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{
			{Heading: "Header", Fields: []reportmedia.Field{
				{Label: "orderId", Value: reportmedia.Value("1001")},
				{Label: "externalId", Value: reportmedia.Value("X-1")},
			}},
		},
	}
	semantics := reportmedia.TemplateSemantics{
		Name:   "a4v1",
		Fields: []string{"orderId"},
	}
	return document, semantics
}

// The loss note names the dropped fields on the report itself, so the reader
// who sees fewer items also sees which were left out.
func TestApplyLossNoteNamesTheDroppedFields(t *testing.T) {
	document, semantics := lossDocument()
	check := reportmedia.CheckTemplate(document, semantics)
	if len(check.Lost) == 0 {
		t.Fatal("the fixture carries no loss to note")
	}
	document = reportmedia.ApplyLossNote(document, check)
	var note string
	for _, section := range document.Sections {
		if section.Heading == "Notes" {
			note = strings.Join(section.Notes, " ")
		}
	}
	if !strings.Contains(note, "externalId") {
		t.Fatalf("the note does not name the dropped field:\n%s", note)
	}
	if !strings.Contains(note, "does not show") {
		t.Fatalf("the note does not say the layout drops them:\n%s", note)
	}
}

// A document whose template shows everything gains no note: a report with no
// loss has nothing to explain.
func TestApplyLossNoteAddsNothingWhenThereIsNoLoss(t *testing.T) {
	document, semantics := lossDocument()
	// Drop the extra field, so the template shows everything the document has.
	document.Sections[0].Fields = document.Sections[0].Fields[:1]
	check := reportmedia.CheckTemplate(document, semantics)
	if len(check.Lost) != 0 {
		t.Fatalf("the fixture carries a loss it should not: %v", check.Lost)
	}
	before := len(document.Sections)
	document = reportmedia.ApplyLossNote(document, check)
	if len(document.Sections) != before {
		t.Fatal("a document with no loss gained a note")
	}
}

// The note is rendered by every medium, because it is part of the document's
// own text.
func TestApplyLossNoteReachesTheRenderedMedia(t *testing.T) {
	document, semantics := lossDocument()
	check := reportmedia.CheckTemplate(document, semantics)
	document = reportmedia.ApplyLossNote(document, check)
	xlsx, err := reportmedia.XLSX(document)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(workbookSheetText(t, xlsx), "externalId") {
		t.Fatal("the workbook does not carry the loss note")
	}
	rendered, err := reportmedia.PDF(document)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pdfText(t, rendered), "externalId") {
		t.Fatal("the PDF does not carry the loss note")
	}
}

// The note is added to an existing Notes section rather than adding a second
// one, so the reader sees one place that explains the report.
func TestApplyLossNoteJoinsTheExistingNotes(t *testing.T) {
	document, semantics := lossDocument()
	check := reportmedia.CheckTemplate(document, semantics)
	document.Sections = append(document.Sections, reportmedia.Section{
		Heading: "Notes",
		Notes:   []string{"an existing note"},
	})
	document = reportmedia.ApplyLossNote(document, check)
	noteSections := 0
	for _, section := range document.Sections {
		if section.Heading == "Notes" {
			noteSections++
		}
	}
	if noteSections != 1 {
		t.Fatalf("Notes sections = %d, want 1", noteSections)
	}
}

// workbookSheetText reads the sheet part out of a workbook the test wrote.
func workbookSheetText(t *testing.T, archive []byte) string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range reader.File {
		if file.Name != "xl/worksheets/sheet1.xml" {
			continue
		}
		opened, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer opened.Close()
		body, err := io.ReadAll(opened)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	t.Fatal("the workbook has no sheet part")
	return ""
}
