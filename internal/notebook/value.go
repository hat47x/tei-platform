// Package notebook implements the interactive TEI notebook: a Markdown
// document whose fenced `tei` cells are executed in order against one session.
// The session reads tables from files and databases, transforms them, draws
// figures, evaluates arithmetic over aggregates, and writes the results as
// CSV, SVG, HTML and XLSX.
//
// The package is deliberately separate from the application DSL lowering: a
// notebook is a *trial* surface. It carries no authority to change a Workspace,
// opens a database read-only, and every artifact it writes names the statement
// that produced it, so a successful trial can be promoted to a reproducible
// report without becoming a second source of meaning.
package notebook

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Kind is the type of one evaluated value. The kinds are closed so a
// renderer or an exporter can refuse a value it does not know rather than
// formatting it as text and losing what it was.
type Kind string

const (
	// KindNull is an observed SQL NULL or an empty CSV cell. It is not the
	// empty text: a renderer must be able to draw them differently.
	KindNull Kind = "null"
	// KindNumber is a decimal value. It is kept as float64 while a notebook is
	// open; export formats decide their own text form from it.
	KindNumber Kind = "number"
	// KindText is text.
	KindText Kind = "text"
	// KindTruth is a boolean.
	KindTruth Kind = "truth"
	// KindTable is a rectangular row set.
	KindTable Kind = "table"
	// KindFigure is a rendered figure (an SVG document) produced by chart().
	KindFigure Kind = "figure"
)

// Value is one notebook value. Table and Figure are only valid as top-level
// bindings; a table cell holds a scalar kind and Validate refuses the rest.
type Value struct {
	Kind   Kind
	Number float64
	Text   string
	Truth  bool
	Table  *Table
	Figure string
}

// Null returns the null value.
func Null() Value { return Value{Kind: KindNull} }

// Number returns a numeric value.
func Number(v float64) Value { return Value{Kind: KindNumber, Number: v} }

// TextValue returns a text value.
func TextValue(v string) Value { return Value{Kind: KindText, Text: v} }

// TruthValue returns a boolean value.
func TruthValue(v bool) Value { return Value{Kind: KindTruth, Truth: v} }

// TableValue returns a table-valued binding.
func TableValue(t *Table) Value { return Value{Kind: KindTable, Table: t} }

// FigureValue returns a figure-valued binding.
func FigureValue(svg string) Value { return Value{Kind: KindFigure, Figure: svg} }

// IsScalar reports whether the value can be a table cell.
func (v Value) IsScalar() bool {
	switch v.Kind {
	case KindNull, KindNumber, KindText, KindTruth:
		return true
	}
	return false
}

// String renders a scalar for a person. A null draws as (null), never as an
// empty string, for the same reason reportmedia keeps the states distinct.
func (v Value) String() string {
	switch v.Kind {
	case KindNull:
		return "(null)"
	case KindNumber:
		return FormatNumber(v.Number)
	case KindText:
		return v.Text
	case KindTruth:
		if v.Truth {
			return "true"
		}
		return "false"
	case KindTable:
		if v.Table == nil {
			return "(empty table)"
		}
		return fmt.Sprintf("table(%d rows, %d columns)", len(v.Table.Rows), len(v.Table.Columns))
	case KindFigure:
		return "figure(svg)"
	}
	return string(v.Kind)
}

// FormatNumber renders a number without losing its value. Integral values do
// not grow a ".0" tail; every other value uses the shortest round-trippable
// form.
func FormatNumber(f float64) string {
	if math.IsNaN(f) {
		return "NaN"
	}
	if math.IsInf(f, 1) {
		return "+Inf"
	}
	if math.IsInf(f, -1) {
		return "-Inf"
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// NumberValue reads a scalar as a number. Truth is not a number here: a
// notebook must not silently turn a comparison into 1.
func (v Value) NumberValue() (float64, bool) {
	if v.Kind != KindNumber {
		return 0, false
	}
	return v.Number, true
}

// TruthValue reads a scalar as a boolean. A truth is the only boolean; text
// "true" is text.
func (v Value) TruthValue() (bool, bool) {
	if v.Kind != KindTruth {
		return false, false
	}
	return v.Truth, true
}

// TextValue reads a scalar as text, for column names and file paths. A number
// is not coerced into a name.
func (v Value) TextValue() (string, bool) {
	if v.Kind != KindText {
		return "", false
	}
	return v.Text, true
}

// Equal reports value equality. Numbers compare numerically, tables and
// figures compare by digest, and different kinds are never equal. This is the
// comparison expect() uses, so a truth never equals a number and null equals
// only null.
func (v Value) Equal(other Value) bool {
	if v.Kind != other.Kind {
		return false
	}
	switch v.Kind {
	case KindNull:
		return true
	case KindNumber:
		return v.Number == other.Number
	case KindText:
		return v.Text == other.Text
	case KindTruth:
		return v.Truth == other.Truth
	case KindTable:
		if v.Table == nil || other.Table == nil {
			return v.Table == nil && other.Table == nil
		}
		return v.Table.Digest() == other.Table.Digest()
	case KindFigure:
		return v.Figure == other.Figure
	}
	return false
}

// TypeName is the name a diagnostic uses.
func (v Value) TypeName() string { return string(v.Kind) }

// Column is one named column and the scalar kind its cells carry. A column
// has one kind because a spreadsheet column is read as one; a mixed column is
// read as text, which is a lossy choice the loader documents.
type Column struct {
	Name string
	Kind Kind
}

// Table is a rectangular row set: every row has exactly one cell per column.
// It is the unit a notebook transforms, draws, and exports.
type Table struct {
	Columns []Column
	Rows    [][]Value
}

// NewTable returns a table with the given column names. The kind of every
// column starts as null and is inferred by the loader or by AppendRow.
func NewTable(columns []string) *Table {
	defined := make([]Column, len(columns))
	for i, name := range columns {
		defined[i] = Column{Name: name, Kind: KindNull}
	}
	return &Table{Columns: defined}
}

// ColumnIndex returns the position of a named column.
func (t *Table) ColumnIndex(name string) (int, bool) {
	if t == nil {
		return 0, false
	}
	for i, column := range t.Columns {
		if column.Name == name {
			return i, true
		}
	}
	return 0, false
}

// ColumnNames returns the column names in order.
func (t *Table) ColumnNames() []string {
	if t == nil {
		return nil
	}
	names := make([]string, len(t.Columns))
	for i, column := range t.Columns {
		names[i] = column.Name
	}
	return names
}

// Width returns the number of columns.
func (t *Table) Width() int {
	if t == nil {
		return 0
	}
	return len(t.Columns)
}

// Height returns the number of rows.
func (t *Table) Height() int {
	if t == nil {
		return 0
	}
	return len(t.Rows)
}

// Validate refuses a table whose shape a renderer would have to guess about.
// It does not judge the business meaning of the values.
func (t *Table) Validate() error {
	if t == nil {
		return fmt.Errorf("table is nil")
	}
	if len(t.Columns) == 0 {
		return fmt.Errorf("table has no columns")
	}
	seen := map[string]bool{}
	for i, column := range t.Columns {
		if strings.TrimSpace(column.Name) == "" {
			return fmt.Errorf("column %d has no name", i)
		}
		if seen[column.Name] {
			return fmt.Errorf("column %q appears twice", column.Name)
		}
		seen[column.Name] = true
		switch column.Kind {
		case KindNull, KindNumber, KindText, KindTruth:
		default:
			return fmt.Errorf("column %q has non-scalar kind %q", column.Name, column.Kind)
		}
	}
	for i, row := range t.Rows {
		if len(row) != len(t.Columns) {
			return fmt.Errorf("row %d has %d cells for %d columns", i, len(row), len(t.Columns))
		}
		for j, cell := range row {
			if !cell.IsScalar() {
				return fmt.Errorf("row %d column %q holds a non-scalar %q", i, t.Columns[j].Name, cell.Kind)
			}
		}
	}
	return nil
}

// Cell returns the value at a position, or null when the position is outside
// the table. A caller that needs to distinguish "outside" from "null" checks
// the bounds itself.
func (t *Table) Cell(row, column int) Value {
	if t == nil || row < 0 || row >= len(t.Rows) || column < 0 || column >= len(t.Columns) {
		return Null()
	}
	return t.Rows[row][column]
}

// ColumnValues returns one column as values. It returns nil when the name is
// unknown; the caller reports that rather than reading a wrong column.
func (t *Table) ColumnValues(name string) ([]Value, bool) {
	index, ok := t.ColumnIndex(name)
	if !ok {
		return nil, false
	}
	values := make([]Value, len(t.Rows))
	for i := range t.Rows {
		values[i] = t.Cell(i, index)
	}
	return values, true
}

// InferKind reports the narrowest kind that can carry every non-null value:
// number when all are numbers, truth when all are truths, otherwise text.
// Null values are compatible with every kind. An empty column stays text so a
// later cell can be text without changing the column's shape.
func InferKind(values []Value) Kind {
	kind := KindNull
	for _, value := range values {
		if value.Kind == KindNull {
			continue
		}
		if kind == KindNull {
			kind = value.Kind
			continue
		}
		if kind == value.Kind {
			continue
		}
		return KindText
	}
	if kind == KindNull {
		return KindText
	}
	return kind
}

// Clone returns a deep copy. Transforms return new tables rather than mutating
// a binding, so a cell cannot change the value an earlier cell displayed.
func (t *Table) Clone() *Table {
	if t == nil {
		return nil
	}
	columns := append([]Column(nil), t.Columns...)
	rows := make([][]Value, len(t.Rows))
	for i, row := range t.Rows {
		rows[i] = append([]Value(nil), row...)
	}
	return &Table{Columns: columns, Rows: rows}
}

// Digest is a stable identity over the table's shape and values, used by
// expect() and by the promotion manifest. It is not a signature; it only makes
// "the same table" answerable within the notebook.
func (t *Table) Digest() string {
	return digestTable(t)
}
