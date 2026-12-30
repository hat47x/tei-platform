package dslsurface

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"

	"tei/internal/semantic"
)

// LoadRowsCSVFile reads one Data's rows from a CSV file. The header cells are
// canonical attribute ids; each following line is one record. A cell is read in
// the type the attribute declares, so a number spelled "three" is refused
// instead of silently becoming text.
//
// An empty CSV cell is a record that holds no value; a text column's empty text
// cannot be written in CSV because the encoding gives it the same cell, and the
// examples' `""` distinction is left to the product example table.
func LoadRowsCSVFile(w *Workspace, dataID, path, coverage string) (RowSet, error) {
	switch coverage {
	case "":
		coverage = CoverageComplete
	case "complete", "partial":
	default:
		return RowSet{}, &Diagnostics{Items: []Diagnostic{{Code: "E_ROW_CSV", Message: fmt.Sprintf("CSV coverage must be complete or partial, got %q", coverage)}}}
	}
	data := w.dataByID(dataID)
	if data == nil {
		return RowSet{}, &Diagnostics{Items: []Diagnostic{{Code: "E_ROW_DATA", Message: fmt.Sprintf("CSV names data %s, which this source does not declare", dataID)}}}
	}
	f, err := os.Open(path)
	if err != nil {
		return RowSet{}, err
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return RowSet{}, &Diagnostics{Items: []Diagnostic{{Code: "E_ROW_CSV", Message: err.Error()}}}
	}
	if len(records) == 0 {
		return RowSet{Coverage: coverage}, nil
	}
	header := records[0]
	attrs := make([]*semantic.Attribute, 0, len(header))
	seen := map[string]bool{}
	for _, id := range header {
		if id != strings.TrimSpace(id) {
			return RowSet{}, &Diagnostics{Items: []Diagnostic{{Code: "E_ROW_CSV", Message: fmt.Sprintf("CSV header %q has surrounding space; a header is a canonical attribute id", id)}}}
		}
		if _, ok := parseCanonical(id); !ok {
			return RowSet{}, &Diagnostics{Items: []Diagnostic{{Code: "E_ROW_CSV", Message: fmt.Sprintf("CSV header %q is not a canonical attribute id; the reader does not fold case or normalise it", id)}}}
		}
		if seen[id] {
			return RowSet{}, &Diagnostics{Items: []Diagnostic{{Code: "E_ROW_CSV", Message: fmt.Sprintf("CSV header names attribute %s twice", id)}}}
		}
		seen[id] = true
		attr := attributeByID(data, id)
		if attr == nil {
			return RowSet{}, &Diagnostics{Items: []Diagnostic{{Code: "E_ROW_ATTRIBUTE", Message: fmt.Sprintf("CSV header names attribute %s, which %s does not declare", id, dataID)}}}
		}
		attrs = append(attrs, attr)
	}
	var rows []Row
	for i, record := range records[1:] {
		if len(record) != len(header) {
			return RowSet{}, &Diagnostics{Items: []Diagnostic{{Code: "E_ROW_CSV", Message: fmt.Sprintf("CSV line %d has %d cells, the header has %d", i+2, len(record), len(header))}}}
		}
		row := Row{}
		for j, cell := range record {
			value, dg := w.csvCellValue(attrs[j], strings.TrimSpace(cell))
			if dg != nil {
				return RowSet{}, &Diagnostics{Items: []Diagnostic{{Code: dg.Code, Message: fmt.Sprintf("CSV line %d: %s", i+2, dg.Message)}}}
			}
			row[string(attrs[j].ID)] = value
		}
		rows = append(rows, row)
	}
	return RowSet{Rows: rows, Coverage: coverage, Form: "csv"}, nil
}

func (w *Workspace) csvCellValue(attr *semantic.Attribute, cell string) (TypedValue, *Diagnostic) {
	if cell == "" {
		return TypedValue{Kind: ValueAbsent}, nil
	}
	if cell == `\N` {
		// The reader states that it did not return this column. It is not an
		// empty value: nobody read the cell.
		return TypedValue{Kind: ValueUnread}, nil
	}
	switch w.attributeKind(attr.TypeRef) {
	case "number":
		n, err := strconv.ParseFloat(cell, 64)
		if err != nil {
			return TypedValue{}, &Diagnostic{Code: "E_ROW_TYPE", Message: fmt.Sprintf("attribute %s reads a number, got %q", attr.ID, cell)}
		}
		return TypedValue{Kind: ValueNumber, Number: n}, nil
	case "truth":
		switch cell {
		case "true":
			return TypedValue{Kind: ValueTruth, Truth: true}, nil
		case "false":
			return TypedValue{Kind: ValueTruth}, nil
		}
		return TypedValue{}, &Diagnostic{Code: "E_ROW_TYPE", Message: fmt.Sprintf("attribute %s reads true or false, got %q", attr.ID, cell)}
	case "date":
		return TypedValue{Kind: ValueText, Text: cell}, nil
	default:
		return TypedValue{Kind: ValueText, Text: cell}, nil
	}
}
