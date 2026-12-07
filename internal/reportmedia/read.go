package reportmedia

import (
	"sort"
	"strconv"

	"tei/internal/applicationview"
)

// ReadRows is the row set one read of a contract query produced, as the runtime
// read reports it. It is the narrow shape this package needs: a business key, the
// attributes the read observed for that key, and each attribute's state.
//
// It is deliberately not the CLI's own result type. The document package has to
// stay usable from any caller that made the same kind of read, and the caller
// keeps ownership of what "present", "null" and "not fetched" mean at its
// boundary. This struct only asks for the three-state answer, already decided.
type ReadRows struct {
	// KeyAttributes are the attributes that identify a row. They are printed
	// first, in this order, so a reader can tie a printed line back to the row.
	KeyAttributes []string
	// Rows is the read's rows in the order the read returned them. The order is
	// the read's, not a sort the renderer chose.
	Rows []ReadRow
}

// ReadRow is one row of a read.
type ReadRow struct {
	Key    string
	Fields map[string]ReadField
}

// ReadField is one attribute's state in one row.
type ReadField struct {
	// State is one of the read states the caller distinguishes.
	State string
	// Value is the text the read observed. It is used only when State carries
	// a value, and it is text because TEI passes decimals as text so their
	// precision survives.
	Value string
}

// Read states a caller may report. They mirror the three states the document
// can draw, plus the caller's own "present" spelling, which is mapped to
// StateValue.
const (
	ReadStatePresent    = "present"
	ReadStateNull       = "null"
	ReadStateNotFetched = "not-fetched"
)

// FromHeaderDetailRead projects one real read onto the header-detail document.
//
// The view supplies the structure — the items, the columns, the declared page
// rule — and the read supplies the values. This is the whole point of the split:
// structure comes from the meaning, values come from the read, and the renderer
// receives both and invents neither.
//
// A read that does not carry a row for an attribute the view expects leaves that
// cell not-fetched rather than blank, so a partial read cannot look like a row
// of empty values.
func FromHeaderDetailRead(view applicationview.HeaderDetailView, read ReadRows) Document {
	document := base(view.Application, view.Pattern, string(view.Kind), view.SemanticFingerprint, view.PrintTemplate)

	keys := read.KeyAttributes
	if len(keys) == 0 {
		keys = headerDetailKeys(view)
	}

	header := Section{Heading: "Header"}
	// A header-detail read is keyed by the header record, so the header fields
	// carry the values of the row the read returned. Which row that is comes
	// from the caller; this package does not choose one when there are several.
	var only *ReadRow
	if len(read.Rows) == 1 {
		only = &read.Rows[0]
	}
	for _, item := range view.HeaderItems {
		cell := NotFetched()
		if only != nil {
			cell = cellOf((*only).Fields[string(item.Attribute)])
		}
		header.Fields = append(header.Fields, Field{Label: item.Label, Value: cell})
	}
	document.Sections = append(document.Sections, header)

	detail := Section{Heading: "Detail"}
	table := &Table{}
	columns := make([]string, 0, len(keys)+len(view.DetailColumns))
	attributes := make([]string, 0, len(keys)+len(view.DetailColumns))
	for _, key := range keys {
		columns = append(columns, labelOfAttribute(view, key))
		attributes = append(attributes, key)
	}
	for _, column := range view.DetailColumns {
		columns = append(columns, column.Label)
		attributes = append(attributes, string(column.Attribute))
	}
	table.Columns = columns
	if view.PageBreak != nil && view.PageBreak.Rows > 0 {
		table.PageBreak = &PageBreak{Rows: view.PageBreak.Rows}
		table.RepeatHeader = view.PageBreak.RepeatHeader
	}
	if read.Rows == nil {
		table.RowsNotFetched = true
	}
	for _, row := range read.Rows {
		cells := make([]Cell, 0, len(attributes))
		for i, attribute := range attributes {
			cell := cellOf(row.Fields[attribute])
			if i < len(keys) && cell.State == StateNotFetched {
				// The read identified this row by a key it did not also return
				// as a field. The key is observed, so it is printed.
				cell = Value(row.Key)
			}
			cells = append(cells, cell)
		}
		table.Rows = append(table.Rows, cells)
	}
	detail.Table = table
	document.Sections = append(document.Sections, detail)

	if len(view.Aggregates) > 0 {
		aggregates := Section{Heading: "Aggregates"}
		for _, aggregate := range view.Aggregates {
			label := aggregate.Name
			if aggregate.Label != "" {
				label = aggregate.Label
			}
			value := aggregate.Function
			if aggregate.Type != "" {
				value += " " + string(aggregate.Type)
			}
			aggregates.Fields = append(aggregates.Fields, Field{Label: label, Value: Value(value)})
		}
		document.Sections = append(document.Sections, aggregates)
	}
	return finishRead(document, read)
}

// cellOf maps one read field to a cell. An absent field, or a state this
// package does not know, is not-fetched: a read that did not say it observed a
// value must not become a printed value.
func cellOf(field ReadField) Cell {
	switch field.State {
	case ReadStatePresent, StateValue:
		return Value(field.Value)
	case ReadStateNull:
		return Null()
	default:
		return NotFetched()
	}
}

// headerDetailKeys returns the attributes of the header Data, in declaration
// order. A read that names its own key attributes overrides this.
func headerDetailKeys(view applicationview.HeaderDetailView) []string {
	keys := make([]string, 0, len(view.HeaderItems))
	for _, item := range view.HeaderItems {
		keys = append(keys, string(item.Attribute))
	}
	return keys
}

// labelOfAttribute finds the label the view gave an attribute, so a key column
// printed before the detail columns is named the same way the header names it.
func labelOfAttribute(view applicationview.HeaderDetailView, attribute string) string {
	for _, item := range view.HeaderItems {
		if string(item.Attribute) == attribute {
			return item.Label
		}
	}
	for _, item := range view.DetailColumns {
		if string(item.Attribute) == attribute {
			return item.Label
		}
	}
	return attribute
}

// finishRead adds the notes a read-derived document needs. The notes are
// derived from the document and the read, so a renderer never decides whether to
// explain a blank.
func finishRead(document Document, read ReadRows) Document {
	var notes []string
	nulls := document.nullCount()
	if nulls > 0 {
		notes = append(notes, "(null) marks a value the read observed as NULL; it is not an empty value.")
	}
	if document.NotFetchedCount() > 0 {
		notes = append(notes, "A dash marks a value this read did not return; it is not an empty value.")
	}
	if read.Rows == nil || len(read.Rows) == 0 {
		notes = append(notes, "No row was returned by this read. It is not a claim that the business has no rows.")
	}
	if len(notes) > 0 {
		document.Sections = append(document.Sections, Section{Heading: "Notes", Notes: notes})
	}
	document.Footer = append(document.Footer,
		"pattern: "+document.Source.Pattern,
		"semantics: "+document.Source.SemanticFingerprint,
		"rows: "+strconv.Itoa(len(read.Rows)),
		"format: "+DocumentSchema,
	)
	if document.Source.PrintTemplate != "" {
		document.Footer = append(document.Footer, "template: "+document.Source.PrintTemplate)
	}
	return document
}

// nullCount counts the cells the read observed as NULL. It is reported so a
// document can say which of the two non-value states it carries.
func (d Document) nullCount() int {
	count := 0
	for _, section := range d.Sections {
		for _, field := range section.Fields {
			if field.Value.State == StateNull {
				count++
			}
		}
		if section.Table == nil {
			continue
		}
		for _, row := range section.Table.Rows {
			for _, cell := range row {
				if cell.State == StateNull {
					count++
				}
			}
		}
	}
	return count
}

// SortedKeys is a reading aid for a caller that wants a stable order over a
// map of fields. It does not reorder the document.
func SortedKeys(fields map[string]ReadField) []string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
