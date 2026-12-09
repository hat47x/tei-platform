package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// fillSheet is the fixture asset's own form: a fixed area whose label cells
// name the places beside them, and the table's header row lower down. The
// record's field labels (受注番号, 顧客名) are named in the fixed area; the
// header row (item, quantity) is the table's own.
const fillSheet = `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
	`<row r="1"><c r="A1" t="inlineStr"><is><t>Order lines</t></is></c></row>` +
	`<row r="2"><c r="B2" t="inlineStr"><is><t>受注番号</t></is></c></row>` +
	`<row r="3"><c r="B3" t="inlineStr"><is><t>顧客名</t></is></c></row>` +
	`<row r="4"><c r="A4" t="inlineStr"><is><t>item</t></is></c><c r="B4" t="inlineStr"><is><t>quantity</t></is></c></row>` +
	`</sheetData></worksheet>`

// linesFillSheet is the fixture asset as the lines Pattern's projection fills
// it. The projection's table columns are the Query's declared result columns
// (order_no, displayed as 受注番号, then item and quantity), so the header row
// names them in that order. The record's field labels stay named once in the
// fixed area, so the record Patterns keep filling fillSheet.
const linesFillSheet = `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
	`<row r="1"><c r="A1" t="inlineStr"><is><t>Order lines</t></is></c></row>` +
	`<row r="2"><c r="B2" t="inlineStr"><is><t>受注番号</t></is></c></row>` +
	`<row r="3"><c r="B3" t="inlineStr"><is><t>顧客名</t></is></c></row>` +
	`<row r="4"><c r="A4" t="inlineStr"><is><t>受注番号</t></is></c><c r="B4" t="inlineStr"><is><t>item</t></is></c><c r="C4" t="inlineStr"><is><t>quantity</t></is></c></row>` +
	`</sheetData></worksheet>`

// belowFillSheet is the fixture asset drawn as a vertical form: the record's
// field labels sit with the value places under them, and the table's header
// row is lower down.
const belowFillSheet = `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
	`<row r="1"><c r="A1" t="inlineStr"><is><t>Order lines</t></is></c></row>` +
	`<row r="2"><c r="B2" t="inlineStr"><is><t>受注番号</t></is></c><c r="C2" t="inlineStr"><is><t>顧客名</t></is></c></row>` +
	`<row r="3"/>` +
	`<row r="4"><c r="A4" t="inlineStr"><is><t>item</t></is></c><c r="B4" t="inlineStr"><is><t>quantity</t></is></c></row>` +
	`</sheetData></worksheet>`

func fillTemplate(t *testing.T, sheet string) []byte {
	t.Helper()
	original, err := reportmedia.XLSX(reportmedia.Document{SchemaVersion: reportmedia.DocumentSchema, Title: "seed", Source: reportmedia.Source{Pattern: "seed"}})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(original), int64(len(original)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range reader.File {
		if f.Name != "xl/worksheets/sheet1.xml" {
			if err := w.Copy(f); err != nil {
				t.Fatal(err)
			}
			continue
		}
		entry, err := w.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(entry, sheet); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func fillWorkspace(t *testing.T) string {
	t.Helper()
	return fillWorkspaceWithTemplate(t, fillSheet)
}

// fillWorkspaceWithTemplate copies the template-fill fixture workspace and
// writes sheet as the asset the record pattern's declared template names.
func fillWorkspaceWithTemplate(t *testing.T, sheet string) string {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join("..", "..", "testdata", "template-fill")
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(root, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "templates"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "templates", "order-lines.xlsx"), fillTemplate(t, sheet), 0644); err != nil {
		t.Fatal(err)
	}
	return root
}

func runFillView(t *testing.T, root, pattern string, extra ...string) ([]byte, int, string) {
	t.Helper()
	args := []string{"-application", "order_entry", "-pattern", "order_entry." + pattern, "-format", "xlsx"}
	return runViewAt(t, root, append(args, extra...)...)
}

func TestViewXLSXRenderIntoTheDeclaredTemplate(t *testing.T) {
	// The lines projection's columns are the Query's declared result columns,
	// so the CLI fill needs the asset whose header row names them.
	root := fillWorkspaceWithTemplate(t, linesFillSheet)
	stdout, code, stderr := runFillView(t, root, "lines")
	if code != 0 || stderr != "" || !bytes.HasPrefix(stdout, []byte("PK")) {
		t.Fatalf("exit=%d stderr=%q output=%s", code, stderr, stdout)
	}
	sheet := xlsxSheetOf(t, stdout)
	if !strings.Contains(sheet, linesFillSheet[len(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`):len(linesFillSheet)-len(`</sheetData></worksheet>`)]) {
		t.Fatalf("template rows changed: %s", sheet)
	}
	// The synthetic document keeps the two-column shape of the fill itself:
	// it renders into the asset whose header row names exactly those columns.
	doc := reportmedia.Document{Source: reportmedia.Source{Template: &reportmedia.TemplateAsset{Path: "templates/order-lines.xlsx"}}, Sections: []reportmedia.Section{{Table: &reportmedia.Table{Columns: []string{"item", "quantity"}, Rows: [][]reportmedia.Cell{{reportmedia.Value("apple"), reportmedia.Value("2")}}}, Notes: []string{"after row"}}}}
	filled, ok, err := renderXLSXIntoDeclaredTemplate(doc, fillWorkspace(t), reportmedia.PlaceRight)
	if !ok || err != nil {
		t.Fatalf("handled=%v err=%v", ok, err)
	}
	sheet = xlsxSheetOf(t, filled)
	if !strings.Contains(sheet, `r="A5"`) || !strings.Contains(sheet, "apple") || !strings.Contains(sheet, `r="B5"`) || !strings.Contains(sheet, `r="A6"`) || !strings.Contains(sheet, "after row") {
		t.Fatalf("row and note: %s", sheet)
	}
}

func TestViewXLSXFillPlacesTheNotes(t *testing.T) {
	stdout, code, stderr := runFillView(t, fillWorkspaceWithTemplate(t, linesFillSheet), "lines")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q output=%s", code, stderr, stdout)
	}
	sheet := xlsxSheetOf(t, stdout)
	if !strings.Contains(sheet, `r="A5"`) || !strings.Contains(sheet, "The row set of this table was not fetched") {
		t.Fatalf("missing note: %s", sheet)
	}
}

func TestViewXLSXFillPlacesTheFieldsBesideTheirLabels(t *testing.T) {
	stdout, code, stderr := runFillView(t, fillWorkspace(t), "record")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q output=%s", code, stderr, stdout)
	}
	sheet := xlsxSheetOf(t, stdout)
	for _, want := range []string{
		// The label cells keep their text and the values sit in the empty
		// cells beside them.
		`<c r="B2" t="inlineStr"><is><t>受注番号</t></is></c>`,
		`<c r="C2" t="inlineStr"><is><t xml:space="preserve">—</t></is></c>`,
		`<c r="B3" t="inlineStr"><is><t>顧客名</t></is></c>`,
		`<c r="C3" t="inlineStr"><is><t xml:space="preserve">—</t></is></c>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("missing %q: %s", want, sheet)
		}
	}
}

func TestViewXLSXFillRefusesAFieldTheAssetDoesNotName(t *testing.T) {
	stdout, code, _ := runFillView(t, fillWorkspace(t), "record_gap")
	var result struct {
		OK    bool                           `json:"ok"`
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(stdout, &result); err != nil {
		t.Fatal(err)
	}
	if code != 1 || result.OK || result.Error.Code != "VIEW_FAILED" || !strings.Contains(result.Error.Message, "備考") {
		t.Fatalf("exit=%d result=%s", code, stdout)
	}
}

func TestViewXLSXWithoutADeclaredTemplateIsUnchanged(t *testing.T) {
	stdout, code, stderr := runFillView(t, fillWorkspace(t), "plain")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q output=%s", code, stderr, stdout)
	}
	sheet := xlsxSheetOf(t, stdout)
	if strings.Contains(sheet, "Order lines") || !strings.Contains(sheet, "order_entry.plain") {
		t.Fatalf("not the default workbook: %s", sheet)
	}
}

func TestViewXLSXTemplateIssuanceHasNoFace(t *testing.T) {
	stdout, code, stderr := runFillView(t, fillWorkspaceWithTemplate(t, linesFillSheet), "lines", "-report-issued-at", "2026-12-09T00:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q output=%s", code, stderr, stdout)
	}
	parts := bytes.SplitN(stdout, []byte("%\n"), 2)
	if len(parts) != 2 || !bytes.HasPrefix(parts[0], []byte("%TEI-REPORT-ISSUANCE/1\n")) || bytes.Contains(parts[0], []byte("face=")) || !bytes.HasPrefix(parts[1], []byte("PK")) {
		t.Fatalf("invalid issuance envelope: %q", stdout[:minInt(len(stdout), 300)])
	}
	xlsxSheetOf(t, parts[1])
}

func TestViewXLSXFillPlacesTheFieldsUnderTheirLabels(t *testing.T) {
	stdout, code, stderr := runFillView(t, fillWorkspaceWithTemplate(t, belowFillSheet), "record", "-report-template-place", "below")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q output=%s", code, stderr, stdout)
	}
	sheet := xlsxSheetOf(t, stdout)
	for _, want := range []string{
		// The label cells keep their text and the values sit in the cells
		// under them.
		`<c r="B2" t="inlineStr"><is><t>受注番号</t></is></c>`,
		`<c r="B3" t="inlineStr"><is><t xml:space="preserve">—</t></is></c>`,
		`<c r="C2" t="inlineStr"><is><t>顧客名</t></is></c>`,
		`<c r="C3" t="inlineStr"><is><t xml:space="preserve">—</t></is></c>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("missing %q: %s", want, sheet)
		}
	}
}

func TestViewReportTemplatePlaceIsRefusedOutsideXLSX(t *testing.T) {
	stdout, code, _ := runViewAt(t, fillWorkspace(t),
		"-application", "order_entry", "-pattern", "order_entry.record",
		"-format", "pdf", "-report-template-place", "below")
	var result struct {
		OK    bool                           `json:"ok"`
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(stdout, &result); err != nil {
		t.Fatal(err)
	}
	if code != 2 || result.OK || result.Error.Code != "INVALID_ARGUMENT" ||
		!strings.Contains(result.Error.Message, "-report-template-place requires -format xlsx") {
		t.Fatalf("exit=%d result=%s", code, stdout)
	}
}
