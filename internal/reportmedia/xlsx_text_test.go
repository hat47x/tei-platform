package reportmedia_test

import (
	"encoding/xml"
	"errors"
	"testing"

	"tei/internal/reportmedia"
)

func TestXLSXRefusesUnrepresentableText(t *testing.T) {
	for _, text := range []string{"A\x00B", "A\x01B", "A\uFFFEB", "A\uFFFFB", "A\xffB"} {
		document := asciiDocument()
		document.Sections[1].Table.Rows[0][1] = reportmedia.Value(text)
		out, err := reportmedia.XLSX(document)
		if len(out) != 0 || !errors.Is(err, reportmedia.ErrUnsupportedCharacter) {
			t.Errorf("input %q: bytes=%d err=%v", text, len(out), err)
		}
	}
	document := asciiDocument()
	document.Footer = []string{"bad\x00note"}
	if out, err := reportmedia.XLSX(document); len(out) != 0 || !errors.Is(err, reportmedia.ErrUnsupportedCharacter) {
		t.Errorf("footer: bytes=%d err=%v", len(out), err)
	}
}

func TestXLSXTemplateRefusesUnrepresentableText(t *testing.T) {
	const bad = "A\x01B"
	template := templateWorkbook(templateForm())
	table := templateTable()
	table.Rows[0][0] = reportmedia.Value(bad)
	for _, fill := range []reportmedia.XLSXTemplateFill{
		templateFill(table, nil),
		templateFill(templateTable(), nil, bad),
		templateFill(templateTable(), []reportmedia.XLSXTemplateField{{Label: "受注番号", Value: reportmedia.Value(bad)}}),
	} {
		out, err := reportmedia.XLSXIntoTemplate(fill, template)
		if len(out) != 0 || !errors.Is(err, reportmedia.ErrUnsupportedCharacter) {
			t.Errorf("template: bytes=%d err=%v", len(out), err)
		}
	}
}

func TestXLSXTextRoundTripsThroughXML(t *testing.T) {
	const want = "日本語 &<>\t\r\n\uFFFD😀"
	document := asciiDocument()
	document.Sections[1].Table.Rows[0][1] = reportmedia.Value(want)
	normal, err := reportmedia.XLSX(document)
	if err != nil {
		t.Fatal(err)
	}
	table := templateTable()
	table.Rows[0][0] = reportmedia.Value(want)
	filled, err := reportmedia.XLSXIntoTemplate(templateFill(table, nil), templateWorkbook(templateHeader()))
	if err != nil {
		t.Fatal(err)
	}
	for _, workbook := range [][]byte{normal, filled} {
		var sheet struct {
			Rows []struct {
				Cells []struct {
					Text string `xml:"is>t"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		if err := xml.Unmarshal([]byte(xlsxSheet(t, workbook)), &sheet); err != nil {
			t.Fatal(err)
		}
		matches := 0
		for _, row := range sheet.Rows {
			for _, cell := range row.Cells {
				if cell.Text == want {
					matches++
				}
			}
		}
		if matches != 1 {
			t.Errorf("expected one unmodified value, got %d", matches)
		}
	}
}
