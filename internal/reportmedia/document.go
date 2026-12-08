// Package reportmedia turns a resolved Application Pattern projection into one
// medium-neutral document, and renders that document into the media a reader
// asked for (XLSX, PDF). The document is derived from the same resolved view
// the HTML and print surfaces use, so the media do not each re-read the
// Workspace or restate the meaning.
//
// The package is pure: it opens no database, reads no file and decides no
// authority. It formats a value it was handed. A renderer therefore cannot
// widen a read, refresh a stale value, or turn a missing value into a default.
package reportmedia

import (
	"errors"
	"fmt"
	"strings"
)

// DocumentSchema is the version of the medium-neutral document contract. It is
// not a file format: XLSX and PDF are two renderings of it, and neither adds a
// field the document does not carry.
const DocumentSchema = "tei.reportmedia.document/v0"

// Cell states. A cell that the view did not carry is not an empty value: the
// print surfaces already render it blank, and a reader of a spreadsheet would
// otherwise read the blank as "the value is empty". The state travels with the
// cell so each renderer can say which it is.
const (
	// StateValue is a cell whose text the view supplied.
	StateValue = "value"
	// StateNotFetched is a cell the view did not supply a value for. It is the
	// state of every detail row the projection derives without reading data,
	// because that projection carries the row count and the columns but not the
	// business values.
	StateNotFetched = "not-fetched"
	// StateNull is a cell whose value the read observed as SQL NULL. It is a
	// read result, not a missing one: the row existed and the column held no
	// value.
	StateNull = "null"
)

// ErrUnsupportedCharacter reports text this medium cannot encode. It is
// returned instead of substituting or dropping the character, because a report
// that silently loses a glyph is worse than one that refuses to render.
var ErrUnsupportedCharacter = errors.New("report media cannot encode the text")

// Document is one medium-neutral report: what to print, in reading order, with
// the source revision it came from. A renderer adds layout; it adds no field.
type Document struct {
	SchemaVersion string    `json:"schemaVersion"`
	Title         string    `json:"title"`
	Source        Source    `json:"source"`
	Sections      []Section `json:"sections,omitempty"`
	Footer        []string  `json:"footer,omitempty"`
}

// Source names the resolved meaning the document was projected from, so a
// printed sheet can be compared with the revision it came from.
type Source struct {
	Application         string `json:"application"`
	Pattern             string `json:"pattern"`
	Kind                string `json:"kind"`
	SemanticFingerprint string `json:"semanticFingerprint,omitempty"`
	// PrintTemplate is the template the Pattern declared, when it declared one.
	// It is carried, not applied: this package has no template engine.
	PrintTemplate string `json:"printTemplate,omitempty"`
	// Template is the asset the declared template resolved to, when it
	// resolved. It carries the asset's path and the fingerprint of its bytes,
	// so a report issued from one version of a layout can be told apart from a
	// report issued from another that carries the same name.
	Template *TemplateAsset `json:"template,omitempty"`
}

// Section is one block of the document in reading order.
type Section struct {
	Heading string   `json:"heading,omitempty"`
	Fields  []Field  `json:"fields,omitempty"`
	Table   *Table   `json:"table,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// Field is a label and the value the view supplied for it.
type Field struct {
	Label string `json:"label"`
	Value Cell   `json:"value"`
}

// Table is a grid of cells with the page rule the Pattern declared.
type Table struct {
	Columns []string `json:"columns"`
	Rows    [][]Cell `json:"rows,omitempty"`
	// RowsNotFetched says the projection did not supply a row set at all, as
	// opposed to supplying an empty one. An empty Rows with this flag is "not
	// read", not "there are no rows"; without the flag it is a read that
	// returned nothing, which is still not a claim that the business has none.
	RowsNotFetched bool `json:"rowsNotFetched,omitempty"`
	// PageBreak is the declared split rule, when the Pattern declared one. A
	// renderer that paginates must honour it or say it did not.
	PageBreak *PageBreak `json:"pageBreak,omitempty"`
	// RepeatHeader asks each page after the first to repeat the column header.
	RepeatHeader bool `json:"repeatHeader,omitempty"`
}

// PageBreak is the declared number of rows per page. It is the author's rule
// for how to split, not a promise that the rows fit the paper.
type PageBreak struct {
	Rows int `json:"rows"`
}

// Cell is one value in a Field or a Table.
type Cell struct {
	Text string `json:"text"`
	// State is StateValue or StateNotFetched.
	State string `json:"state"`
}

// Value returns a cell that carries the view's text.
func Value(text string) Cell { return Cell{Text: text, State: StateValue} }

// NotFetched returns a cell the view did not supply a value for.
func NotFetched() Cell { return Cell{State: StateNotFetched} }

// Null returns a cell whose value the read observed as NULL.
//
// NULL is neither "not fetched" nor the empty string. A database NULL means the
// row was read and that column held no value; a not-fetched cell means nothing
// was read for it; an empty value means the row said the value is empty. Paper
// has to keep the three apart, so the medium draws NULL as "(null)" and the
// empty value as nothing.
func Null() Cell { return Cell{State: StateNull} }

// Display returns the text a medium must draw for this cell.
//
// A not-fetched cell is drawn as a dash and a NULL as "(null)", never as an
// empty string: the states must stay distinguishable on paper, where there is
// no hover text and no cell comment. A value cell whose text is empty is drawn
// empty, because that is what the view said. Collapsing any two of them would
// make the document's own note false for the third.
func (c Cell) Display() string {
	switch c.State {
	case StateNotFetched:
		return "—"
	case StateNull:
		return "(null)"
	}
	return c.Text
}

// NotFetchedCount counts the cells this document could not fill. A renderer
// that prints a note uses it; a document with zero such cells needs no note.
func (d Document) NotFetchedCount() int {
	count := 0
	for _, section := range d.Sections {
		for _, field := range section.Fields {
			if field.Value.State == StateNotFetched {
				count++
			}
		}
		if section.Table == nil {
			continue
		}
		for _, row := range section.Table.Rows {
			for _, cell := range row {
				if cell.State == StateNotFetched {
					count++
				}
			}
		}
	}
	return count
}

// Validate refuses a document a renderer would have to guess about. It is a
// structural check: it says nothing about whether the values are correct, and
// an empty table row is not evidence that the business has no rows.
func (d Document) Validate() error {
	if d.SchemaVersion != DocumentSchema {
		return fmt.Errorf("document schema %q is not %q", d.SchemaVersion, DocumentSchema)
	}
	if strings.TrimSpace(d.Title) == "" {
		return fmt.Errorf("document has no title")
	}
	if strings.TrimSpace(d.Source.Pattern) == "" {
		return fmt.Errorf("document names no source pattern")
	}
	for i, section := range d.Sections {
		if section.Table == nil {
			continue
		}
		if len(section.Table.Columns) == 0 {
			return fmt.Errorf("section %d has a table with no columns", i)
		}
		for j, row := range section.Table.Rows {
			if len(row) != len(section.Table.Columns) {
				return fmt.Errorf("section %d row %d has %d cells for %d columns",
					i, j, len(row), len(section.Table.Columns))
			}
		}
	}
	return nil
}

// mediaType names the bytes a renderer returns. The CLI needs it to say what
// it wrote, and a caller needs it to store the file without sniffing it.
const (
	MediaTypeXLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	MediaTypePDF  = "application/pdf"
)
