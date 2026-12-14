package reportmedia

import (
	"archive/zip"
	"io"
	"strings"
	"testing"
)

// workbookSheet returns the named part from an XLSX archive.
func workbookSheet(t *testing.T, bytes []byte, name string) string {
	t.Helper()
	archive, err := zip.NewReader(strings.NewReader(string(bytes)), int64(len(bytes)))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range archive.File {
		if entry.Name != name {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		data, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	return ""
}

// workbookDocument builds one document with a table the test can recognise.
func workbookDocument(title, value string) Document {
	return Document{
		SchemaVersion: DocumentSchema,
		Title:         title,
		Source:        Source{Application: "test", Pattern: "test", Kind: "test"},
		Sections: []Section{{
			Table: &Table{
				Columns:      []string{"name"},
				RepeatHeader: true,
				Rows:         [][]Cell{{Value(value)}},
			},
		}},
	}
}

// TestXLSXWorkbookHasOneSheetPerDocument fixes the reason the function exists:
// each table lands on its own worksheet, and the workbook names it.
func TestXLSXWorkbookHasOneSheetPerDocument(t *testing.T) {
	bytes, err := XLSXWorkbook([]Document{
		workbookDocument("明細", "East"),
		workbookDocument("集計", "165"),
	})
	if err != nil {
		t.Fatal(err)
	}
	book := workbookSheet(t, bytes, "xl/workbook.xml")
	if !strings.Contains(book, `name="明細"`) || !strings.Contains(book, `name="集計"`) {
		t.Fatalf("workbook does not name both sheets:\n%s", book)
	}
	if !strings.Contains(book, `r:id="rId1"`) || !strings.Contains(book, `r:id="rId2"`) {
		t.Fatalf("workbook does not point at both sheets:\n%s", book)
	}
	if first := workbookSheet(t, bytes, "xl/worksheets/sheet1.xml"); !strings.Contains(first, "East") {
		t.Fatalf("sheet1 lacks the first document's value:\n%s", first)
	}
	if second := workbookSheet(t, bytes, "xl/worksheets/sheet2.xml"); !strings.Contains(second, "165") {
		t.Fatalf("sheet2 lacks the second document's value:\n%s", second)
	}
	rels := workbookSheet(t, bytes, "xl/_rels/workbook.xml.rels")
	if !strings.Contains(rels, "sheet1.xml") || !strings.Contains(rels, "sheet2.xml") || !strings.Contains(rels, "styles.xml") {
		t.Fatalf("workbook rels=%s", rels)
	}
	types := workbookSheet(t, bytes, "[Content_Types].xml")
	if !strings.Contains(types, "sheet1.xml") || !strings.Contains(types, "sheet2.xml") {
		t.Fatalf("content types=%s", types)
	}
}

// TestXLSXWorkbookNamesAreUniqueAndLegal applies the Excel rules: illegal
// characters become '_', names longer than 31 are cut, and duplicates get a
// suffix so an existing sheet is never silently replaced.
func TestXLSXWorkbookNamesAreUniqueAndLegal(t *testing.T) {
	bytes, err := XLSXWorkbook([]Document{
		workbookDocument("a/b?c", "x"),
		workbookDocument("a_b_c", "y"),
		workbookDocument(strings.Repeat("長", 40), "z"),
	})
	if err != nil {
		t.Fatal(err)
	}
	book := workbookSheet(t, bytes, "xl/workbook.xml")
	if strings.Contains(book, `name="a/b?c"`) {
		t.Fatalf("illegal sheet name was written:\n%s", book)
	}
	if !strings.Contains(book, `name="a_b_c"`) || !strings.Contains(book, `name="a_b_c (2)"`) {
		t.Fatalf("duplicate names are not disambiguated:\n%s", book)
	}
	for _, run := range strings.Split(book, `name="`) {
		name, _, found := strings.Cut(run, `"`)
		if found && len([]rune(name)) > xlsxSheetNameLimit {
			t.Fatalf("sheet name %q exceeds the limit", name)
		}
	}
}

// TestXLSXWorkbookIsDeterministic keeps two renders diffable.
func TestXLSXWorkbookIsDeterministic(t *testing.T) {
	documents := []Document{workbookDocument("one", "1"), workbookDocument("two", "2")}
	first, err := XLSXWorkbook(documents)
	if err != nil {
		t.Fatal(err)
	}
	second, err := XLSXWorkbook(documents)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("two renders of one workbook differ")
	}
}

// TestXLSXWorkbookRefusesAnInvalidDocument keeps a guessed sheet out of the
// workbook.
func TestXLSXWorkbookRefusesAnInvalidDocument(t *testing.T) {
	broken := Document{SchemaVersion: DocumentSchema, Title: "broken"}
	if _, err := XLSXWorkbook([]Document{broken}); err == nil || !strings.Contains(err.Error(), "source pattern") {
		t.Fatalf("error=%v", err)
	}
	if _, err := XLSXWorkbook(nil); err == nil {
		t.Fatal("an empty workbook was accepted")
	}
}
