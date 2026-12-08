package reportmedia_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

func templateWorkbook(rowsXML string, withSharedStrings ...string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	entries := [][2]string{
		{"[Content_Types].xml", `<Types/>`}, {"_rels/.rels", `<Relationships/>`},
		{"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="report" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`},
		{"xl/styles.xml", `<styleSheet/>`},
		{"xl/worksheets/sheet1.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><dimension ref="A1:B3"/><cols><col min="1" max="2" width="20"/></cols><sheetData>` + rowsXML + `</sheetData><pageSetup orientation="landscape"/></worksheet>`},
	}
	if len(withSharedStrings) > 0 {
		entries = append(entries, [2]string{"xl/sharedStrings.xml", `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` + strings.Join(withSharedStrings, "") + `</sst>`})
	}
	for _, e := range entries {
		w, err := z.Create(e[0])
		if err != nil {
			panic(err)
		}
		if _, err = w.Write([]byte(e[1])); err != nil {
			panic(err)
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}
func templateHeader() string {
	return `<row r="1"><c r="A1" t="inlineStr"><is><t>受注一覧</t></is></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>item</t></is></c><c r="B2" t="inlineStr"><is><t>quantity</t></is></c></row>`
}
func templateTable() reportmedia.Table {
	return reportmedia.Table{Columns: []string{"item", "quantity"}, Rows: [][]reportmedia.Cell{{reportmedia.NotFetched(), reportmedia.Value("2")}, {reportmedia.Null(), reportmedia.Value("x")}}}
}
func TestXLSXIntoTemplateFillsTheRowsUnderTheMatchedHeader(t *testing.T) {
	original := templateHeader() + `<row r="3"/>`
	out, err := reportmedia.XLSXIntoTemplate(templateTable(), nil, templateWorkbook(original))
	if err != nil {
		t.Fatal(err)
	}
	sheet := xlsxSheet(t, out)
	for _, s := range []string{original, `<row r="4">`, `<row r="5">`, `r="A4" t="inlineStr"`, `r="B5" t="inlineStr"`, `>—</t>`, `>(null)</t>`, `>x</t>`, `<cols>`, `<pageSetup orientation="landscape"/>`} {
		if !strings.Contains(sheet, s) {
			t.Errorf("missing %q in %s", s, sheet)
		}
	}
	if strings.Contains(sheet, "<dimension") {
		t.Fatal("stale dimension retained")
	}
}
func TestXLSXIntoTemplatePlacesTheNotesAfterTheRows(t *testing.T) {
	original := templateHeader() + `<row r="3"/>`
	table := templateTable()
	table.Rows = nil
	out, err := reportmedia.XLSXIntoTemplate(table, []string{" not read ", "layout <loss>"}, templateWorkbook(original))
	if err != nil {
		t.Fatal(err)
	}
	sheet := xlsxSheet(t, out)
	want := original + `<row r="4"><c r="A4" t="inlineStr"><is><t xml:space="preserve"> not read </t></is></c></row>` + `<row r="5"><c r="A5" t="inlineStr"><is><t xml:space="preserve">layout &lt;loss&gt;</t></is></c></row>`
	if !strings.Contains(sheet, want) {
		t.Fatalf("missing rows %s in %s", want, sheet)
	}
	table = templateTable()
	out, err = reportmedia.XLSXIntoTemplate(table, []string{"note"}, templateWorkbook(original))
	if err != nil {
		t.Fatal(err)
	}
	if sheet = xlsxSheet(t, out); !strings.Contains(sheet, `<row r="6"><c r="A6" t="inlineStr"><is><t xml:space="preserve">note</t></is></c></row>`) {
		t.Fatal(sheet)
	}
}
func TestXLSXIntoTemplateRefusesContentBelowTheMatchedHeader(t *testing.T) {
	_, err := reportmedia.XLSXIntoTemplate(templateTable(), nil, templateWorkbook(templateHeader()+`<row r="3"><c r="A3" t="str"><v>合計</v></c></row>`))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) || !strings.Contains(err.Error(), "row 3") {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesWhenNoRowNamesTheColumns(t *testing.T) {
	_, err := reportmedia.XLSXIntoTemplate(templateTable(), nil, templateWorkbook(strings.ReplaceAll(templateHeader(), "quantity", "price")))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) || !strings.Contains(err.Error(), "quantity") {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateReadsASharedStringsHeader(t *testing.T) {
	rows := `<row r="1"><c r="C1" t="s"><v>0</v></c><c r="D1" t="s"><v>1</v></c></row>`
	table := reportmedia.Table{Columns: []string{"品目", "数量"}, Rows: [][]reportmedia.Cell{{reportmedia.Value("a"), reportmedia.Value("1")}}}
	out, err := reportmedia.XLSXIntoTemplate(table, nil, templateWorkbook(rows, `<si><t>品目</t></si>`, `<si><t>数量</t></si>`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xlsxSheet(t, out), `r="C2"`) {
		t.Fatal(xlsxSheet(t, out))
	}
}
func TestXLSXIntoTemplateKeepsEveryOtherEntryByteForByte(t *testing.T) {
	input := templateWorkbook(templateHeader())
	out, err := reportmedia.XLSXIntoTemplate(templateTable(), nil, input)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml"} {
		if xlsxEntry(t, input, name) != xlsxEntry(t, out, name) {
			t.Error(name)
		}
	}
}
func TestXLSXIntoTemplateIsDeterministic(t *testing.T) {
	input := templateWorkbook(templateHeader())
	a, err := reportmedia.XLSXIntoTemplate(templateTable(), nil, input)
	if err != nil {
		t.Fatal(err)
	}
	b, err := reportmedia.XLSXIntoTemplate(templateTable(), nil, input)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesBytesThatAreNotAWorkbook(t *testing.T) {
	_, err := reportmedia.XLSXIntoTemplate(templateTable(), nil, []byte("not a workbook"))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesATemplateWithoutTheWorksheetMapping(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range map[string]string{"xl/workbook.xml": `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet r:id="missing"/></sheets></workbook>`, "xl/_rels/workbook.xml.rels": `<Relationships/>`} {
		w, _ := z.Create(name)
		fmt.Fprint(w, body)
	}
	z.Close()
	_, err := reportmedia.XLSXIntoTemplate(templateTable(), nil, b.Bytes())
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) {
		t.Fatal(err)
	}
}
