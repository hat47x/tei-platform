package notebook

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"tei/internal/reportmedia"
	"testing"
)

// exportTable is the fixture for the export tests: a Japanese heading and a
// null cell, so the sheet's text and the NULL marker are both checked.
func exportTable() *Table {
	return &Table{
		Columns: []Column{{Name: "地域", Kind: KindText}, {Name: "amount", Kind: KindNumber}},
		Rows: [][]Value{
			{TextValue("東"), Number(10)},
			{TextValue("西"), Null()},
		},
	}
}

// TestWriteCSVFileConcurrentNoClobber is the race the review named: a check
// followed by a rename let two writers both publish. Exactly one writer must
// win and the winner's bytes must stay valid.
func TestWriteCSVFileConcurrentNoClobber(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "out.csv")
	var wait sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			results <- WriteCSVFile(path, exportTable())
		}()
	}
	wait.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		if !strings.Contains(err.Error(), "refusing to overwrite") && !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("concurrent loser error=%v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("winners=%d, want exactly one", successes)
	}
	bytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(bytes) != "地域,amount\n東,10\n西,\n" {
		t.Fatalf("winner bytes=%q", bytes)
	}
}

// TestWriteXLSXNullAndJapaneseHeading checks the sheet's content through the
// file, not through the function's return value: a NULL draws its marker and
// text survives as UTF-8.
func TestWriteXLSXNullAndJapaneseHeading(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "out.xlsx")
	if err := WriteXLSX(path, "売上", []NamedTable{{Name: "明細", Table: exportTable()}}); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	var sheet string
	for _, entry := range archive.File {
		if entry.Name != "xl/worksheets/sheet1.xml" {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		bytes, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		sheet = string(bytes)
	}
	for _, want := range []string{"明細", "東", "(null)"} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet lacks %q", want)
		}
	}
	book := exportPart(t, path, "xl/workbook.xml")
	if !strings.Contains(book, `name="明細"`) {
		t.Errorf("workbook does not name the table sheet: %s", book)
	}
}

// TestWriteXLSXIsDeterministic keeps two renders of one document diffable.
func TestWriteXLSXIsDeterministic(t *testing.T) {
	directory := t.TempDir()
	first := filepath.Join(directory, "a.xlsx")
	second := filepath.Join(directory, "b.xlsx")
	tables := []NamedTable{{Name: "明細", Table: exportTable()}}
	if err := WriteXLSX(first, "売上", tables); err != nil {
		t.Fatal(err)
	}
	if err := WriteXLSX(second, "売上", tables); err != nil {
		t.Fatal(err)
	}
	a, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("two renders of the same document differ")
	}
}

// TestWriteXLSXRefusesAMissingDirectory keeps an export from creating a
// directory the caller never checked.
func TestWriteXLSXRefusesAMissingDirectory(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "missing", "out.xlsx")
	if err := WriteXLSX(path, "売上", []NamedTable{{Name: "明細", Table: exportTable()}}); err == nil {
		t.Fatal("a missing directory was accepted")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a file was created in a missing directory")
	}
}

// exportPart reads one part of an XLSX archive for the export tests.
func exportPart(t *testing.T, path, name string) string {
	t.Helper()
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, entry := range archive.File {
		if entry.Name != name {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		bytes, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		return string(bytes)
	}
	return ""
}

// TestWriteXLSXUsesOneSheetPerTable is the Excel-replacement shape: two bound
// tables become two worksheets, and a multi-sheet workbook gets an index sheet
// that names the report and the tables.
func TestWriteXLSXUsesOneSheetPerTable(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "two.xlsx")
	tables := []NamedTable{
		{Name: "orders", Table: exportTable()},
		{Name: "summary", Table: &Table{Columns: []Column{{Name: "total", Kind: KindNumber}}, Rows: [][]Value{{Number(20)}}}},
	}
	if err := WriteXLSX(path, "売上", tables); err != nil {
		t.Fatal(err)
	}
	book := exportPart(t, path, "xl/workbook.xml")
	for _, name := range []string{"index", "orders", "summary"} {
		if !strings.Contains(book, `name="`+name+`"`) {
			t.Errorf("workbook lacks sheet %q: %s", name, book)
		}
	}
	index := exportPart(t, path, "xl/worksheets/sheet1.xml")
	if !strings.Contains(index, "売上") || !strings.Contains(index, "orders, summary") {
		t.Fatalf("index sheet lacks the workbook title or table list: %s", index)
	}
	if orders := exportPart(t, path, "xl/worksheets/sheet2.xml"); !strings.Contains(orders, "東") {
		t.Fatalf("orders sheet lacks its row: %s", orders)
	}
	if summary := exportPart(t, path, "xl/worksheets/sheet3.xml"); !strings.Contains(summary, "20") {
		t.Fatalf("summary sheet lacks its value: %s", summary)
	}
}

// TestWritePDFUsesTheReportMediaRenderer checks the PDF contract through the
// bytes: a PDF header, determinism, and no-clobber.
func TestWritePDFUsesTheReportMediaRenderer(t *testing.T) {
	directory := t.TempDir()
	first := filepath.Join(directory, "a.pdf")
	second := filepath.Join(directory, "b.pdf")
	table := &Table{
		Columns: []Column{{Name: "region", Kind: KindText}, {Name: "amount", Kind: KindNumber}},
		Rows:    [][]Value{{TextValue("East"), Number(10)}, {TextValue("West"), Null()}},
	}
	tables := []NamedTable{{Name: "detail", Table: table}}
	if err := WritePDF(first, "sales", tables, false, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := WritePDF(second, "sales", tables, false, false, nil); err != nil {
		t.Fatal(err)
	}
	a, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(a, []byte("%PDF-")) {
		t.Fatalf("pdf header=%q", a[:min(len(a), 20)])
	}
	if !bytes.Equal(a, b) {
		t.Fatal("two renders differ")
	}
	if err := WritePDF(first, "sales", tables, false, false, nil); err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("overwrite error=%v", err)
	}
}

// TestWritePDFRefusesJapaneseWithoutAFont follows reportmedia: the built-in
// faces cannot carry Japanese, so the render stops rather than substituting.
func TestWritePDFRefusesJapaneseWithoutAFont(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jp.pdf")
	if err := WritePDF(path, "売上", []NamedTable{{Name: "明細", Table: exportTable()}}, false, false, nil); err == nil {
		t.Fatal("Japanese text without a font was accepted")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a refused PDF left a file")
	}
}

// TestWritePDFNeedsATable keeps an empty report from being written.
func TestWritePDFNeedsATable(t *testing.T) {
	if err := WritePDF(filepath.Join(t.TempDir(), "empty.pdf"), "title", nil, false, false, nil); err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Fatalf("error=%v", err)
	}
}

// TestWriteXLSXTemplateFillsOneTable checks the template path through the
// produced file: the template's header row names the columns and the rows are
// written under it.
func TestWriteXLSXTemplateFillsOneTable(t *testing.T) {
	directory := t.TempDir()
	templatePath := filepath.Join(directory, "template.xlsx")
	templateDocument := reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "form",
		Source:        reportmedia.Source{Application: "test", Pattern: "test", Kind: "test"},
		Sections: []reportmedia.Section{{Table: &reportmedia.Table{
			Columns: []string{"region", "amount"},
		}}},
	}
	template, err := reportmedia.XLSX(templateDocument)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(templatePath, template, 0o600); err != nil {
		t.Fatal(err)
	}
	table := &Table{
		Columns: []Column{{Name: "region", Kind: KindText}, {Name: "amount", Kind: KindNumber}},
		Rows:    [][]Value{{TextValue("East"), Number(10)}, {TextValue("West"), Number(20)}},
	}
	out := filepath.Join(directory, "filled.xlsx")
	if err := WriteXLSXTemplate(out, "filled", []NamedTable{{Name: "orders", Table: table}}, template, "right"); err != nil {
		t.Fatal(err)
	}
	sheet := exportPart(t, out, "xl/worksheets/sheet1.xml")
	for _, want := range []string{"East", "West", "10", "20"} {
		if !strings.Contains(sheet, want) {
			t.Errorf("filled sheet lacks %q", want)
		}
	}
	if err := WriteXLSXTemplate(out, "filled", []NamedTable{{Name: "a", Table: table}, {Name: "b", Table: table}}, template, "right"); err == nil {
		t.Fatal("two tables filled one template")
	}
	if err := WriteXLSXTemplate(out, "filled", []NamedTable{{Name: "orders", Table: table}}, template, "left"); err == nil {
		t.Fatal("unknown place was accepted")
	}
}
