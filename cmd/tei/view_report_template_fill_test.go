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

const fillSheet = `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Order lines</t></is></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>item</t></is></c><c r="B2" t="inlineStr"><is><t>quantity</t></is></c></row></sheetData></worksheet>`

func fillTemplate(t *testing.T) []byte {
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
		if _, err = io.WriteString(entry, fillSheet); err != nil {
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
	if err := os.WriteFile(filepath.Join(root, "templates", "order-lines.xlsx"), fillTemplate(t), 0644); err != nil {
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
	root := fillWorkspace(t)
	stdout, code, stderr := runFillView(t, root, "lines")
	if code != 0 || stderr != "" || !bytes.HasPrefix(stdout, []byte("PK")) {
		t.Fatalf("exit=%d stderr=%q output=%s", code, stderr, stdout)
	}
	sheet := xlsxSheetOf(t, stdout)
	if !strings.Contains(sheet, fillSheet[len(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`):len(fillSheet)-len(`</sheetData></worksheet>`)]) {
		t.Fatalf("template rows changed: %s", sheet)
	}
	doc := reportmedia.Document{Source: reportmedia.Source{Template: &reportmedia.TemplateAsset{Path: "templates/order-lines.xlsx"}}, Sections: []reportmedia.Section{{Table: &reportmedia.Table{Columns: []string{"item", "quantity"}, Rows: [][]reportmedia.Cell{{reportmedia.Value("apple"), reportmedia.Value("2")}}}, Notes: []string{"after row"}}}}
	filled, ok, err := renderXLSXIntoDeclaredTemplate(doc, root)
	if !ok || err != nil {
		t.Fatalf("handled=%v err=%v", ok, err)
	}
	sheet = xlsxSheetOf(t, filled)
	if !strings.Contains(sheet, `r="A3"`) || !strings.Contains(sheet, "apple") || !strings.Contains(sheet, `r="B3"`) || !strings.Contains(sheet, `r="A4"`) || !strings.Contains(sheet, "after row") {
		t.Fatalf("row and note: %s", sheet)
	}
}

func TestViewXLSXFillPlacesTheNotes(t *testing.T) {
	stdout, code, stderr := runFillView(t, fillWorkspace(t), "lines")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q output=%s", code, stderr, stdout)
	}
	sheet := xlsxSheetOf(t, stdout)
	if !strings.Contains(sheet, `r="A3"`) || !strings.Contains(sheet, "The row set of this table was not fetched") {
		t.Fatalf("missing note: %s", sheet)
	}
}

func TestViewXLSXFillRefusesADocumentWithFields(t *testing.T) {
	stdout, code, _ := runFillView(t, fillWorkspace(t), "record")
	var result struct {
		OK    bool                           `json:"ok"`
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(stdout, &result); err != nil {
		t.Fatal(err)
	}
	if code != 1 || result.OK || result.Error.Code != "VIEW_FAILED" || !strings.Contains(result.Error.Message, "item") || !strings.Contains(result.Error.Message, "fixed area") {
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
	stdout, code, stderr := runFillView(t, fillWorkspace(t), "lines", "-report-issued-at", "2026-12-09T00:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q output=%s", code, stderr, stdout)
	}
	parts := bytes.SplitN(stdout, []byte("%\n"), 2)
	if len(parts) != 2 || !bytes.HasPrefix(parts[0], []byte("%TEI-REPORT-ISSUANCE/1\n")) || bytes.Contains(parts[0], []byte("face=")) || !bytes.HasPrefix(parts[1], []byte("PK")) {
		t.Fatalf("invalid issuance envelope: %q", stdout[:minInt(len(stdout), 300)])
	}
	xlsxSheetOf(t, parts[1])
}
