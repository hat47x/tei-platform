package dslsurface

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func demoRows(t *testing.T) Rows {
	t.Helper()
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	if diags := ValidateRows(w, rows); len(diags) > 0 {
		t.Fatalf("valid rows: %v", diags)
	}
	return rows
}

func TestValidateRowsAcceptsTheFixture(t *testing.T) {
	demoRows(t)
}

func TestValidateRowsFindsAnUnknownAttribute(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.nothing": {Kind: ValueNumber, Number: 1}},
	}}}
	diags := ValidateRows(w, rows)
	if len(diags) != 1 || diags[0].Code != "E_ROW_ATTRIBUTE" || !strings.Contains(diags[0].Message, "sales.order_line.nothing") {
		t.Fatalf("diags = %v", diags)
	}
}

func TestValidateRowsFindsAnUnknownData(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows := Rows{"sales.unknown": RowSet{Rows: []Row{}}}
	diags := ValidateRows(w, rows)
	if len(diags) != 1 || diags[0].Code != "E_ROW_DATA" {
		t.Fatalf("diags = %v", diags)
	}
}

func TestValidateRowsFindsAWrongValueType(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.quantity": {Kind: ValueText, Text: "three"}},
	}}}
	diags := ValidateRows(w, rows)
	if len(diags) != 1 || diags[0].Code != "E_ROW_TYPE" || !strings.Contains(diags[0].Message, "number") {
		t.Fatalf("diags = %v", diags)
	}
}

func TestValidateRowsRefusesAnUnknownKind(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.quantity": {Kind: ValueKind("blob")}},
	}}}
	diags := ValidateRows(w, rows)
	if len(diags) != 1 || diags[0].Code != "E_ROW_TYPE" || !strings.Contains(diags[0].Message, "unknown value kind") {
		t.Fatalf("diags = %v", diags)
	}
}

func TestValidateRowsRefusesATruthColumnWithANumber(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Profile
  attribute active std.boolean
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rows := Rows{"sales.profile": RowSet{Rows: []Row{
		{"sales.profile.active": {Kind: ValueNumber, Number: 1}},
	}}}
	diags := ValidateRows(w, rows)
	if len(diags) != 1 || diags[0].Code != "E_ROW_TYPE" || !strings.Contains(diags[0].Message, "truth") {
		t.Fatalf("diags = %v", diags)
	}
}

func TestShellCheckRowsScopesToOneData(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows := demoRows(t)
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	if code, err := sh.Execute(":check-rows"); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "ok rows sets=1") {
		t.Fatalf("out = %s", out.String())
	}
	out.Reset()
	if code, err := sh.Execute(":check-rows sales.order_line"); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "ok rows data=sales.order_line") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellCheckRowsRefusesAnUnloadedData(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	sh := &Shell{Workspace: w, Out: &bytes.Buffer{}, Rows: Rows{}}
	if _, err := sh.Execute(":check-rows sales.order_line"); err == nil {
		t.Fatalf("err = nil")
	}
}

func TestShellCheckRowsChecksEveryLoadedSet(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows := Rows{
		"sales.order_line": RowSet{Rows: []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}}}, Coverage: CoverageComplete},
		"sales.order":      RowSet{Rows: []Row{{"sales.order.nothing": {Kind: ValueNumber, Number: 1}}}, Coverage: CoverageComplete},
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	code, err := sh.Execute(":check-rows")
	if err != nil {
		t.Fatalf("check-rows: %v", err)
	}
	if code != ShellFalse {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out.String(), "E_ROW_ATTRIBUTE") || !strings.Contains(out.String(), "sales.order.nothing") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestValidateRowsRefusesUnknownCoverage(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}}}, Coverage: "some"}}
	diags := ValidateRows(w, rows)
	if len(diags) != 1 || diags[0].Code != "E_ROWS_COVERAGE" || !strings.Contains(diags[0].Message, "some") {
		t.Fatalf("diags = %v", diags)
	}
}

func TestShellCheckRows(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	rows := demoRows(t)
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: rows}
	if code, err := sh.Execute(":check-rows"); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "ok rows") {
		t.Fatalf("out = %s", out.String())
	}

	rows["sales.order_line"] = RowSet{Rows: []Row{{"sales.order_line.nothing": {Kind: ValueNumber, Number: 1}}}}
	out.Reset()
	sh = &Shell{Workspace: w, Out: &out, Rows: rows}
	if code, err := sh.Execute(":check-rows"); err != nil || code != ShellFalse {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "row violation E_ROW_ATTRIBUTE") {
		t.Fatalf("out = %s", out.String())
	}
}
