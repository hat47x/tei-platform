package reportmedia

import (
	"strconv"

	"tei/internal/applicationview"
)

// FromBrowseRead projects one real browse read onto the browse document.
//
// The view supplies the columns and the declared sorts and filters; the read
// supplies the rows. Coverage is carried as the read reported it, not improved:
// a page of rows is a page, and the document says so instead of letting a
// reader take a partial read for the whole relation.
func FromBrowseRead(view applicationview.BrowseView, read ReadRows) Document {
	document := base(view.Application, view.Pattern, string(view.Kind), view.SemanticFingerprint, view.PrintTemplate)

	keys := read.KeyAttributes
	table := &Table{}
	columns := make([]string, 0, len(keys)+len(view.Columns))
	attributes := make([]string, 0, len(keys)+len(view.Columns))
	for _, key := range keys {
		columns = append(columns, labelOfBrowseAttribute(view, key))
		attributes = append(attributes, key)
	}
	for _, column := range view.Columns {
		columns = append(columns, column.Label)
		attributes = append(attributes, string(column.Attribute))
	}
	table.Columns = columns
	// The view carries no row set; the read does. When the read returned no
	// rows at all, the table says its rows were not fetched only if the read
	// itself did not run; a read that ran and returned zero rows is a zero-row
	// read, and the note beside it says that a zero-row read is not a claim
	// that the business has no rows.
	if read.Rows == nil {
		table.RowsNotFetched = true
	}
	for _, row := range read.Rows {
		cells := make([]Cell, 0, len(attributes))
		for i, attribute := range attributes {
			cell := cellOf(row.Fields[attribute])
			if i < len(keys) && cell.State == StateNotFetched {
				cell = Value(row.Key)
			}
			cells = append(cells, cell)
		}
		table.Rows = append(table.Rows, cells)
	}
	document.Sections = append(document.Sections, Section{Heading: "List", Table: table})

	if len(view.Sorts) > 0 {
		sorts := Section{Heading: "Sorts"}
		for _, sort := range view.Sorts {
			sorts.Fields = append(sorts.Fields, Field{Label: sort.Label, Value: Value(sort.Direction)})
		}
		document.Sections = append(document.Sections, sorts)
	}
	if len(view.Filters) > 0 {
		filters := Section{Heading: "Filters"}
		for _, filter := range view.Filters {
			detail := filter.Parameter
			if len(filter.Operators) > 0 {
				detail += " " + join(filter.Operators, ", ")
			}
			filters.Fields = append(filters.Fields, Field{Label: filter.Label, Value: Value(detail)})
		}
		document.Sections = append(document.Sections, filters)
	}
	return finishRead(document, read)
}

// labelOfBrowseAttribute finds the label the view gave a column, so a key column
// printed before the declared columns is named the same way the view names it.
func labelOfBrowseAttribute(view applicationview.BrowseView, attribute string) string {
	for _, column := range view.Columns {
		if string(column.Attribute) == attribute {
			return column.Label
		}
	}
	return attribute
}

// ReadRowCount is the number of rows a document was built from. It is used by a
// caller that wants to state the count without counting the printed cells, which
// a page break can split.
func ReadRowCount(read ReadRows) string { return strconv.Itoa(len(read.Rows)) }
