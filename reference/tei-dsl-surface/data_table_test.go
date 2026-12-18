package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
)

// The product's Data item table is another authoring surface for the same
// semantic.Data. This source lowers it through the same `data` form the rest
// of the surface uses, so the candidate and the product Loader agree.
func TestDataTableSourceLowersToTheSameNamespaceAsTheProductLoader(t *testing.T) {
	sourcePath := filepath.Join("fixtures", "data-table.tei.md")
	b, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown(sourcePath, string(b))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}

	temp := t.TempDir()
	manifest := "workspace: p04_data_table\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "source.tei.md"), b, 0o644); err != nil {
		t.Fatalf("source: %v", err)
	}
	product := loadProductNamespace(t, temp, "sales")

	a, _ := json.Marshal(struct {
		Data        []semantic.Data       `json:"data"`
		Validations []semantic.Validation `json:"validations"`
	}{w.Namespace.Data, w.Namespace.Validations})
	c, _ := json.Marshal(struct {
		Data        []semantic.Data       `json:"data"`
		Validations []semantic.Validation `json:"validations"`
	}{product.Data, product.Validations})
	if string(a) != string(c) {
		t.Fatalf("data table namespace differs:\n surface: %s\n product: %s", a, c)
	}
}

// The display and description columns are carried by the attribute form.
func TestDataTableDisplayAndDescriptionAreLowered(t *testing.T) {
	src := "# table\n\n<!-- tei: data OrderLine in sales -->\n| attribute | type | required | display | description |\n| --- | --- | --- | --- | --- |\n| quantity | std.integer | yes | 数量 | 明細の数量 |\n"
	w, err := LowerMarkdown("inline", src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(w.Namespace.Data) != 1 || len(w.Namespace.Data[0].Attributes) != 1 {
		t.Fatalf("data = %+v", w.Namespace.Data)
	}
	attr := w.Namespace.Data[0].Attributes[0]
	if attr.Display != "数量" || attr.Description != "明細の数量" || !attr.Required {
		t.Fatalf("attribute = %+v", attr)
	}
}

func TestAttributeUnknownModifierIsRefused(t *testing.T) {
	src := `namespace sales
data OrderLine
  attribute quantity std.integer mystery
`
	_, err := lowerSource(t, src)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_ATTRIBUTE_MODIFIER" {
		t.Fatalf("err = %v", err)
	}
}

// The same Data declared twice in one source is refused, whichever surface
// declared it.
func TestDataTableAndRegionDataDuplicateIsRefused(t *testing.T) {
	src := "# table\n\n<!-- tei: data OrderLine in sales -->\n| attribute | type | required |\n| --- | --- | --- |\n| quantity | std.integer | yes |\n\n```tei\nnamespace sales\ndata OrderLine\n  attribute quantity std.integer\n```\n"
	forms, err := ReadMarkdown(src)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	_, err = Lower(forms)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_DUPLICATE_ID" {
		t.Fatalf("err = %v", err)
	}
}

// A Data table with no `required` column is still read; the attributes are
// optional because the table did not state otherwise.
func TestDataTableWithoutRequiredColumn(t *testing.T) {
	src := "# table\n\n<!-- tei: data OrderLine in sales -->\n| attribute | type |\n| --- | --- |\n| quantity | std.integer |\n"
	forms, err := ReadMarkdown(src)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := Lower(forms)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(w.Namespace.Data) != 1 || string(w.Namespace.Data[0].ID) != "sales.order_line" {
		t.Fatalf("data = %+v", w.Namespace.Data)
	}
	if strings.Contains(debugData(w), "required") {
		t.Fatalf("required was invented: %s", debugData(w))
	}
}

func TestDataTableExplanationPointsToOriginalCells(t *testing.T) {
	src := "# 項目\n\n<!-- tei: data OrderLine in sales -->\n| attribute | type |\n| --- | --- |\n| quantity | std.integer |\n"
	forms, err := ReadMarkdown(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(forms) != 2 || len(forms[1].Children) != 3 {
		t.Fatalf("unexpected table forms: %+v", forms)
	}
	for _, tc := range []struct {
		form      Form
		text      string
		line, col int
	}{
		{forms[0], "sales", 3, 29},
		{forms[1], "OrderLine", 3, 16},
		{forms[1].Children[2], "quantity", 6, 3},
		{forms[1].Children[2].Children[3], "std.integer", 6, 14},
	} {
		f := tc.form
		if f.Line != tc.line || f.Col != tc.col || f.Span.Start != strings.Index(src, tc.text) || f.Span.End != f.Span.Start+len(tc.text) {
			t.Errorf("%s: got %d:%d %+v", tc.text, f.Line, f.Col, f.Span)
		}
	}
	e := ExplainForms(forms)
	if len(e.Diagnostics) != 0 || len(e.Forms) != 2 || e.Forms[1].Line != 3 || e.Forms[1].Col != 16 {
		t.Fatalf("explanation lost the Data source location: %+v", e)
	}
}

func TestInvalidMarkedDataTableIsNotSilentlyDropped(t *testing.T) {
	src := "<!-- tei: data D in demo -->\n| attribute | type |\n| --- | --- |\n| a | string |\n\n```tei\nnamespace demo\ndata Other\n  attribute a std.text\n```\n"
	_, err := ReadMarkdown(src)
	ds, ok := err.(*Diagnostics)
	if !ok || len(ds.Items) != 1 || ds.Items[0].Code != "E_DATA_TABLE_PARSE" || ds.Items[0].Line != 4 || ds.Items[0].Col != 7 {
		t.Fatalf("expected refusal at the invalid type cell, got %v", err)
	}
}

func debugData(w *Workspace) string {
	b, _ := json.Marshal(w.Namespace.Data)
	return string(b)
}

// A Data item table with all five columns the product parser accepts projects
// description and display into the native attribute declaration; the reference
// and the product parser read the same cells (D4).
func TestDataTableColumnsFixtureProjectsFiveColumns(t *testing.T) {
	sourcePath := filepath.Join("fixtures", "data-table-columns.tei.md")
	b, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown(sourcePath, string(b))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	for _, want := range []string{"description", "display", "required"} {
		if !strings.Contains(native, want) {
			t.Fatalf("projected native misses %q:\n%s", want, native)
		}
	}
	for _, typ := range w.Namespace.Types {
		_ = typ
	}
}
