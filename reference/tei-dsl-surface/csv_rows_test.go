package dslsurface

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRowsCSVFileReadsDeclaredTypes(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	set, err := LoadRowsCSVFile(w, "sales.order_line", filepath.Join("fixtures", "rows.csv"), "")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(set.Rows) != 3 {
		t.Fatalf("rows = %d", len(set.Rows))
	}
	if set.Rows[0]["sales.order_line.quantity"] != (TypedValue{Kind: ValueNumber, Number: 3}) {
		t.Fatalf("first quantity = %+v", set.Rows[0]["sales.order_line.quantity"])
	}
	if !set.Rows[2]["sales.order_line.unit_price"].IsAbsent() {
		t.Fatalf("empty CSV cell is not absent: %+v", set.Rows[2]["sales.order_line.unit_price"])
	}
	if diags := ValidateRows(w, Rows{"sales.order_line": set}); len(diags) > 0 {
		t.Fatalf("validate: %v", diags)
	}
}

func TestLoadRowsCSVFileRefusesAnUnknownHeader(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	path := filepath.Join(t.TempDir(), "bad.csv")
	if err := os.WriteFile(path, []byte("sales.order_line.nothing\n1\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, err := LoadRowsCSVFile(w, "sales.order_line", path, "")
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_ROW_ATTRIBUTE" {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRowsCSVFileRefusesANonNumber(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	path := filepath.Join(t.TempDir(), "bad.csv")
	if err := os.WriteFile(path, []byte("sales.order_line.quantity\nthree\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, err := LoadRowsCSVFile(w, "sales.order_line", path, "")
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_ROW_TYPE" || !strings.Contains(ds.Items[0].Message, "line 2") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRowsCSVFileCarriesCoverage(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	set, err := LoadRowsCSVFile(w, "sales.order_line", filepath.Join("fixtures", "rows.csv"), "partial")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if set.Coverage != "partial" {
		t.Fatalf("coverage = %q", set.Coverage)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if code, err := sh.Execute(":rows-csv sales.order_line fixtures/rows.csv partial"); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "coverage=partial") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestLoadRowsCSVFileRefusesAnUnknownCoverage(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	_, err := LoadRowsCSVFile(w, "sales.order_line", filepath.Join("fixtures", "rows.csv"), "some")
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_ROW_CSV" {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRowsCSVFileRefusesANormalizableHeader(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	for _, header := range []string{
		" sales.order_line.quantity",
		"Sales.Order_Line.Quantity",
	} {
		path := filepath.Join(t.TempDir(), "bad.csv")
		if err := os.WriteFile(path, []byte(header+"\n3\n"), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		_, err := LoadRowsCSVFile(w, "sales.order_line", path, "")
		ds, ok := err.(*Diagnostics)
		if !ok || ds.Items[0].Code != "E_ROW_CSV" || !strings.Contains(ds.Items[0].Message, "canonical") {
			t.Fatalf("header %q: err = %v", header, err)
		}
	}
}

func TestLoadRowsCSVFileRefusesAWrongKindInANumberColumn(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	path := filepath.Join(t.TempDir(), "bad.csv")
	if err := os.WriteFile(path, []byte("sales.order_line.quantity\ntrue\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, err := LoadRowsCSVFile(w, "sales.order_line", path, "")
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_ROW_TYPE" {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRowsCSVFileRefusesANumberInATruthColumn(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Profile
  attribute active std.boolean
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	path := filepath.Join(t.TempDir(), "bad.csv")
	if err := os.WriteFile(path, []byte("sales.profile.active\n1\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, err = LoadRowsCSVFile(w, "sales.profile", path, "")
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_ROW_TYPE" {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRowsCSVFileDefaultsCoverageToComplete(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	set, err := LoadRowsCSVFile(w, "sales.order_line", filepath.Join("fixtures", "rows.csv"), "")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if set.Coverage != CoverageComplete {
		t.Fatalf("coverage = %q", set.Coverage)
	}
}

func TestParseRowsDefaultsCoverageToComplete(t *testing.T) {
	rows, err := ParseRows([]byte(`{"sales.order_line":{"rows":[{"sales.order_line.quantity":3}]}}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if rows["sales.order_line"].Coverage != CoverageComplete {
		t.Fatalf("coverage = %q", rows["sales.order_line"].Coverage)
	}
}

func TestLoadRowsCSVFileReadsUnreadCell(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	path := filepath.Join(t.TempDir(), "unread.csv")
	if err := os.WriteFile(path, []byte("sales.order_line.quantity\n\\N\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	set, err := LoadRowsCSVFile(w, "sales.order_line", path, "")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !set.Rows[0]["sales.order_line.quantity"].IsUnread() {
		t.Fatalf("cell = %+v", set.Rows[0]["sales.order_line.quantity"])
	}
	if diags := ValidateRows(w, Rows{"sales.order_line": set}); len(diags) > 0 {
		t.Fatalf("validate: %v", diags)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{"sales.order_line": set}}
	if _, err := sh.Execute(":rows-absent sales.order_line"); err != nil {
		t.Fatalf("rows-absent: %v", err)
	}
	if !strings.Contains(out.String(), "row 1 absent= unread=sales.order_line.quantity") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellRowsCSVShowsPartialCoverage(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := LoadRowsCSVFile(w, "sales.order_line", filepath.Join("fixtures", "rows.csv"), "partial")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{"sales.order_line": rows}}
	if _, err := sh.Execute(":rows"); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if !strings.Contains(out.String(), "coverage=partial") || !strings.Contains(out.String(), "form=csv") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellRowsCSV(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if code, err := sh.Execute(":rows-csv sales.order_line fixtures/rows.csv"); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "rows sales.order_line count=3 coverage=complete form=csv") {
		t.Fatalf("out = %s", out.String())
	}
	out.Reset()
	if code, err := sh.Execute(":check-rows"); err != nil || code != ShellOK {
		t.Fatalf("check-rows code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "ok rows") {
		t.Fatalf("out = %s", out.String())
	}
}
