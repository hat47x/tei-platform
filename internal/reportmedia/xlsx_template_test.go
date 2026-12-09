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
func templateHeaderRow(row int) string {
	return fmt.Sprintf(`<row r="%d"><c r="A%d" t="inlineStr"><is><t>item</t></is></c><c r="B%d" t="inlineStr"><is><t>quantity</t></is></c></row>`, row, row, row)
}
func templateHeader() string {
	return `<row r="1"><c r="A1" t="inlineStr"><is><t>受注一覧</t></is></c></row>` + templateHeaderRow(2)
}
func templateTable() reportmedia.Table {
	return reportmedia.Table{Columns: []string{"item", "quantity"}, Rows: [][]reportmedia.Cell{{reportmedia.NotFetched(), reportmedia.Value("2")}, {reportmedia.Null(), reportmedia.Value("x")}}}
}
func templateFill(table reportmedia.Table, fields []reportmedia.XLSXTemplateField, notes ...string) reportmedia.XLSXTemplateFill {
	return reportmedia.XLSXTemplateFill{Table: table, Fields: fields, Notes: notes}
}
func TestXLSXIntoTemplateFillsTheRowsUnderTheMatchedHeader(t *testing.T) {
	original := templateHeader() + `<row r="3"/>`
	out, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), nil), templateWorkbook(original))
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
	out, err := reportmedia.XLSXIntoTemplate(templateFill(table, nil, " not read ", "layout <loss>"), templateWorkbook(original))
	if err != nil {
		t.Fatal(err)
	}
	sheet := xlsxSheet(t, out)
	want := original + `<row r="4"><c r="A4" t="inlineStr"><is><t xml:space="preserve"> not read </t></is></c></row>` + `<row r="5"><c r="A5" t="inlineStr"><is><t xml:space="preserve">layout &lt;loss&gt;</t></is></c></row>`
	if !strings.Contains(sheet, want) {
		t.Fatalf("missing rows %s in %s", want, sheet)
	}
	table = templateTable()
	out, err = reportmedia.XLSXIntoTemplate(templateFill(table, nil, "note"), templateWorkbook(original))
	if err != nil {
		t.Fatal(err)
	}
	if sheet = xlsxSheet(t, out); !strings.Contains(sheet, `<row r="6"><c r="A6" t="inlineStr"><is><t xml:space="preserve">note</t></is></c></row>`) {
		t.Fatal(sheet)
	}
}
func TestXLSXIntoTemplateRefusesContentBelowTheMatchedHeader(t *testing.T) {
	_, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), nil), templateWorkbook(templateHeader()+`<row r="3"><c r="A3" t="str"><v>合計</v></c></row>`))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) || !strings.Contains(err.Error(), "row 3") {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesWhenNoRowNamesTheColumns(t *testing.T) {
	_, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), nil), templateWorkbook(strings.ReplaceAll(templateHeader(), "quantity", "price")))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) || !strings.Contains(err.Error(), "quantity") {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateReadsASharedStringsHeader(t *testing.T) {
	rows := `<row r="1"><c r="C1" t="s"><v>0</v></c><c r="D1" t="s"><v>1</v></c></row>`
	table := reportmedia.Table{Columns: []string{"品目", "数量"}, Rows: [][]reportmedia.Cell{{reportmedia.Value("a"), reportmedia.Value("1")}}}
	out, err := reportmedia.XLSXIntoTemplate(templateFill(table, nil), templateWorkbook(rows, `<si><t>品目</t></si>`, `<si><t>数量</t></si>`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xlsxSheet(t, out), `r="C2"`) {
		t.Fatal(xlsxSheet(t, out))
	}
}
func TestXLSXIntoTemplateKeepsEveryOtherEntryByteForByte(t *testing.T) {
	input := templateWorkbook(templateHeader())
	out, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), nil), input)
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
	a, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), nil), input)
	if err != nil {
		t.Fatal(err)
	}
	b, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), nil), input)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesBytesThatAreNotAWorkbook(t *testing.T) {
	_, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), nil), []byte("not a workbook"))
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
	_, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), nil), b.Bytes())
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) {
		t.Fatal(err)
	}
}

// templateForm is a form template's fixed area: label cells with the empty
// places beside them, and the table's header row lower down.
func templateForm() string {
	return `<row r="1"><c r="A1" t="inlineStr"><is><t>請求書</t></is></c><c r="B1" t="inlineStr"><is><t>受注番号</t></is></c></row>` +
		`<row r="3"><c r="B3" t="inlineStr"><is><t>顧客名</t></is></c></row>` +
		templateHeaderRow(5)
}
func TestXLSXIntoTemplateFillsTheFieldsBesideTheirLabels(t *testing.T) {
	original := templateForm()
	fields := []reportmedia.XLSXTemplateField{
		{Label: "受注番号", Value: reportmedia.Value("A-100")},
		{Label: "顧客名", Value: reportmedia.Null()},
	}
	out, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), fields, "note"), templateWorkbook(original))
	if err != nil {
		t.Fatal(err)
	}
	sheet := xlsxSheet(t, out)
	for _, s := range []string{
		// The label cells keep their text; only the empty places beside them
		// are written.
		`<c r="B1" t="inlineStr"><is><t>受注番号</t></is></c>`,
		`<c r="B3" t="inlineStr"><is><t>顧客名</t></is></c>`,
		`<c r="C1" t="inlineStr"><is><t xml:space="preserve">A-100</t></is></c>`,
		`<c r="C3" t="inlineStr"><is><t xml:space="preserve">(null)</t></is></c>`,
		`<row r="6">`, `<row r="7">`, `r="A6" t="inlineStr"`, `r="B7" t="inlineStr"`,
		`<row r="8"><c r="A8" t="inlineStr"><is><t xml:space="preserve">note</t></is></c></row>`,
	} {
		if !strings.Contains(sheet, s) {
			t.Errorf("missing %q in %s", s, sheet)
		}
	}
	if strings.Contains(sheet, "<dimension") {
		t.Fatal("stale dimension retained")
	}
}
func TestXLSXIntoTemplateRefusesAFieldTheTemplateDoesNotName(t *testing.T) {
	fields := []reportmedia.XLSXTemplateField{{Label: "顧客名", Value: reportmedia.Value("abc")}}
	_, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), fields), templateWorkbook(templateHeader()))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) ||
		!strings.Contains(err.Error(), `field "顧客名" is not named in the template`) ||
		!strings.Contains(err.Error(), "the cell to the right") {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesAnAmbiguousLabel(t *testing.T) {
	original := `<row r="1"><c r="A1" t="inlineStr"><is><t>顧客名</t></is></c><c r="B1" t="inlineStr"><is><t>顧客名</t></is></c></row>` + templateHeaderRow(2)
	fields := []reportmedia.XLSXTemplateField{{Label: "顧客名", Value: reportmedia.Value("abc")}}
	_, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), fields), templateWorkbook(original))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) ||
		!strings.Contains(err.Error(), `field "顧客名" is named by 2 cells; the asset must name one place`) {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesAValueCellThatAlreadyCarriesContent(t *testing.T) {
	original := `<row r="1"><c r="A1" t="inlineStr"><is><t>受注番号</t></is></c><c r="B1" t="inlineStr"><is><t>A-100</t></is></c></row>` + templateHeaderRow(2)
	fields := []reportmedia.XLSXTemplateField{{Label: "受注番号", Value: reportmedia.Value("A-200")}}
	_, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), fields), templateWorkbook(original))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) ||
		!strings.Contains(err.Error(), `the value cell B1 beside field "受注番号" already carries content`) {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesAFieldNamedByTheHeaderRow(t *testing.T) {
	fields := []reportmedia.XLSXTemplateField{{Label: "item", Value: reportmedia.Value("x")}}
	_, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), fields), templateWorkbook(templateHeader()))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) ||
		!strings.Contains(err.Error(), `field "item" is named by the table's header row`) {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesAValueCellBeyondTheColumnLimit(t *testing.T) {
	// XFD is the worksheet's last column, so the place beside the label falls
	// outside the sheet.
	original := `<row r="1"><c r="XFD1" t="inlineStr"><is><t>顧客名</t></is></c></row>` + templateHeaderRow(2)
	fields := []reportmedia.XLSXTemplateField{{Label: "顧客名", Value: reportmedia.Value("abc")}}
	_, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), fields), templateWorkbook(original))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) ||
		!strings.Contains(err.Error(), "the value cell XFE1 beside field") ||
		!strings.Contains(err.Error(), "16384-column limit") {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesAVerticalFormAsNotNamed(t *testing.T) {
	// The label's value place sits below it, and the cell beside the label
	// carries other content: a vertical form, which the right-adjacent
	// convention does not bind.
	original := `<row r="1"><c r="A1" t="inlineStr"><is><t>受注番号</t></is></c><c r="B1" t="inlineStr"><is><t>備考欄</t></is></c></row><row r="2"/>` + templateHeaderRow(3)
	fields := []reportmedia.XLSXTemplateField{{Label: "受注番号", Value: reportmedia.Value("A-100")}}
	_, err := reportmedia.XLSXIntoTemplate(templateFill(templateTable(), fields), templateWorkbook(original))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) ||
		!strings.Contains(err.Error(), `field "受注番号" is not named in the template`) ||
		!strings.Contains(err.Error(), "the cell to the right") {
		t.Fatal(err)
	}
}

// templateVerticalForm is a form template's fixed area drawn with the below
// convention: label cells with the empty places under them, and the table's
// header row lower down.
func templateVerticalForm() string {
	return `<row r="1"><c r="A1" t="inlineStr"><is><t>請求書</t></is></c></row>` +
		`<row r="2"><c r="B2" t="inlineStr"><is><t>受注番号</t></is></c><c r="C2" t="inlineStr"><is><t>顧客名</t></is></c></row>` +
		`<row r="3"/>` +
		templateHeaderRow(4)
}
func TestXLSXIntoTemplateFillsTheFieldsUnderTheirLabels(t *testing.T) {
	original := templateVerticalForm()
	fields := []reportmedia.XLSXTemplateField{
		{Label: "受注番号", Value: reportmedia.Value("A-100")},
		{Label: "顧客名", Value: reportmedia.Null()},
	}
	fill := templateFill(templateTable(), fields, "note")
	fill.Place = reportmedia.PlaceBelow
	out, err := reportmedia.XLSXIntoTemplate(fill, templateWorkbook(original))
	if err != nil {
		t.Fatal(err)
	}
	sheet := xlsxSheet(t, out)
	for _, s := range []string{
		// The label cells keep their text; the values land in the places
		// under them.
		`<c r="B2" t="inlineStr"><is><t>受注番号</t></is></c>`,
		`<c r="C2" t="inlineStr"><is><t>顧客名</t></is></c>`,
		`<c r="B3" t="inlineStr"><is><t xml:space="preserve">A-100</t></is></c>`,
		`<c r="C3" t="inlineStr"><is><t xml:space="preserve">(null)</t></is></c>`,
		// The table and the notes land as before.
		`<row r="5">`, `<row r="6">`, `r="A5" t="inlineStr"`, `r="B6" t="inlineStr"`,
		`<row r="7"><c r="A7" t="inlineStr"><is><t xml:space="preserve">note</t></is></c></row>`,
	} {
		if !strings.Contains(sheet, s) {
			t.Errorf("missing %q in %s", s, sheet)
		}
	}
	if strings.Contains(sheet, "<dimension") {
		t.Fatal("stale dimension retained")
	}
}
func TestXLSXIntoTemplateBelowRefusesAPlaceThatCarriesContent(t *testing.T) {
	// The label's value place under it carries text: the below convention
	// replaces empty cells only, so the asset must be fixed.
	original := `<row r="1"><c r="A1" t="inlineStr"><is><t>受注番号</t></is></c></row>` +
		`<row r="2"><c r="A2" t="inlineStr"><is><t>前回値</t></is></c></row>` + templateHeaderRow(3)
	fields := []reportmedia.XLSXTemplateField{{Label: "受注番号", Value: reportmedia.Value("A-100")}}
	fill := templateFill(templateTable(), fields)
	fill.Place = reportmedia.PlaceBelow
	_, err := reportmedia.XLSXIntoTemplate(fill, templateWorkbook(original))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) ||
		!strings.Contains(err.Error(), `the value cell A2 under field "受注番号" already carries content`) {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateBelowRefusesALabelOnTheLastRow(t *testing.T) {
	// The label sits on the worksheet's last row, so no place is under it.
	original := `<row r="1"><c r="A1" t="inlineStr"><is><t>顧客名</t></is></c></row>`
	fields := []reportmedia.XLSXTemplateField{{Label: "顧客名", Value: reportmedia.Value("abc")}}
	fill := templateFill(reportmedia.Table{}, fields)
	fill.Place = reportmedia.PlaceBelow
	_, err := reportmedia.XLSXIntoTemplate(fill, templateWorkbook(original))
	if !errors.Is(err, reportmedia.ErrInvalidTemplate) ||
		!strings.Contains(err.Error(), `field "顧客名" is on the last row; no place is under it`) {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateRefusesAnUnknownPlace(t *testing.T) {
	fill := templateFill(templateTable(), nil)
	fill.Place = "under"
	_, err := reportmedia.XLSXIntoTemplate(fill, templateWorkbook(templateHeader()))
	if err == nil || !strings.Contains(err.Error(), `unknown field place "under"`) {
		t.Fatal(err)
	}
}
func TestXLSXIntoTemplateBelowKeepsEveryOtherEntryByteForByte(t *testing.T) {
	input := templateWorkbook(templateVerticalForm())
	fields := []reportmedia.XLSXTemplateField{
		{Label: "受注番号", Value: reportmedia.Value("A-100")},
		{Label: "顧客名", Value: reportmedia.Null()},
	}
	fill := templateFill(templateTable(), fields, "note")
	fill.Place = reportmedia.PlaceBelow
	out, err := reportmedia.XLSXIntoTemplate(fill, input)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml"} {
		if xlsxEntry(t, input, name) != xlsxEntry(t, out, name) {
			t.Error(name)
		}
	}
}
