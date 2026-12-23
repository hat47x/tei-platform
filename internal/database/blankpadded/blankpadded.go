// Package blankpadded reads PostgreSQL's char(n) columns the way PostgreSQL
// means them (#9324). The driver hands over the text padded with blanks to the
// column's width, while the database neither compares nor measures those blanks.
// A rule that asked for "AB" was therefore answered about "AB     ".
//
// The type comes from the driver's result columns, not from a declaration: a
// mapping can say varchar or text and cannot say that the column is padded.
package blankpadded

import (
	"database/sql"
	"strings"
)

// columnType is the name the driver reports for char(n), and for a domain over
// it. varchar and text have other names: their trailing blanks are part of the
// value and tell rows apart.
const columnType = "BPCHAR"

// Columns reports, by position, which result columns are blank-padded.
func Columns(rows *sql.Rows) ([]bool, error) {
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	padded := make([]bool, len(types))
	for i, t := range types {
		padded[i] = t.DatabaseTypeName() == columnType
	}
	return padded, nil
}

// Text removes the padding: trailing U+0020 and nothing else, so a tab, an
// ideographic space and a leading blank stay. A value of blanks only becomes
// the empty string, which is a value and not NULL.
func Text(value string) string { return strings.TrimRight(value, " ") }

// Values removes the padding from the marked columns of one scanned row. A NULL
// stays nil.
func Values(row []any, padded []bool) {
	for i := range row {
		if i >= len(padded) || !padded[i] {
			continue
		}
		switch value := row[i].(type) {
		case string:
			row[i] = Text(value)
		case []byte:
			if value != nil {
				row[i] = []byte(Text(string(value)))
			}
		}
	}
}
