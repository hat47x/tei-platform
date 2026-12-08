package reportmedia

import (
	"tei/internal/applicationview"
	"tei/internal/core"
)

// The adapters below turn the resolved views `tei view` already builds into the
// neutral document. They add no value the view did not carry: every item, label
// and page rule comes from the view, and every row is the placeholder row count
// the view holds rather than business data. The alternative — reading the
// Workspace again in the renderer — would create a second read whose coverage
// and revision nobody qualifies.

// FromRecord projects a record Pattern view.
func FromRecord(view applicationview.View) Document {
	document := base(view.Application, view.Pattern, string(view.Kind), view.SemanticFingerprint, view.PrintTemplate)
	section := Section{Heading: "Items"}
	for _, item := range view.Items {
		section.Fields = append(section.Fields, Field{Label: item.Label, Value: NotFetched()})
	}
	document.Sections = append(document.Sections, section)
	if len(view.Navigations) > 0 {
		navigation := Section{Heading: "Navigations"}
		for _, from := range view.Navigations {
			navigation.Fields = append(navigation.Fields, Field{
				Label: string(from.From),
				Value: Value(string(from.Kind) + " " + string(from.Data)),
			})
		}
		document.Sections = append(document.Sections, navigation)
	}
	if len(view.Commands) > 0 {
		commands := Section{Heading: "Commands"}
		for _, command := range view.Commands {
			label := command.Label
			if label == "" {
				label = string(command.Capability)
			}
			commands.Fields = append(commands.Fields, Field{
				Label: label,
				Value: Value(string(command.Capability)),
			})
		}
		document.Sections = append(document.Sections, commands)
	}
	if len(view.Hooks) > 0 {
		hooks := Section{Heading: "Hooks"}
		for _, hook := range view.Hooks {
			detail := hook.Phase
			if hook.Scope != "" {
				detail += " scope " + hook.Scope
			}
			if hook.Failure != "" {
				detail += " on-failure " + hook.Failure
			}
			hooks.Fields = append(hooks.Fields, Field{Label: hook.Phase, Value: Value(detail)})
		}
		document.Sections = append(document.Sections, hooks)
	}
	return finish(document)
}

// FromHeaderDetail projects a header-detail Pattern view: the header fields,
// the detail grid, and the aggregates the Pattern declared.
func FromHeaderDetail(view applicationview.HeaderDetailView) Document {
	document := base(view.Application, view.Pattern, string(view.Kind), view.SemanticFingerprint, view.PrintTemplate)
	header := Section{Heading: "Header"}
	for _, item := range view.HeaderItems {
		header.Fields = append(header.Fields, Field{Label: item.Label, Value: NotFetched()})
	}
	document.Sections = append(document.Sections, header)

	detail := Section{Heading: "Detail"}
	table := &Table{}
	for _, column := range view.DetailColumns {
		table.Columns = append(table.Columns, column.Label)
	}
	if view.PageBreak != nil && view.PageBreak.Rows > 0 {
		table.PageBreak = &PageBreak{Rows: view.PageBreak.Rows}
		table.RepeatHeader = view.PageBreak.RepeatHeader
	}
	for range view.DetailRows {
		row := make([]Cell, len(table.Columns))
		for i := range row {
			row[i] = NotFetched()
		}
		table.Rows = append(table.Rows, row)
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
	return finish(document)
}

// FromBrowse projects a browse Pattern view: the columns, the declared sorts
// and the filters a reader may use.
//
// The view carries no row set at all — it is the column definition of a query,
// not its result — so the table is marked RowsNotFetched. Without that mark an
// empty rows list would be indistinguishable from a query that returned no
// rows, and a reader could take "we did not read" for "there is nothing".
func FromBrowse(view applicationview.BrowseView) Document {
	document := base(view.Application, view.Pattern, string(view.Kind), view.SemanticFingerprint, view.PrintTemplate)
	table := &Table{RowsNotFetched: true}
	for _, column := range view.Columns {
		table.Columns = append(table.Columns, column.Label)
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
	return finish(document)
}

func base(application, pattern core.CanonicalID, kind, fingerprint, printTemplate string) Document {
	return Document{
		SchemaVersion: DocumentSchema,
		Title:         string(pattern),
		Source: Source{
			Application:         string(application),
			Pattern:             string(pattern),
			Kind:                kind,
			SemanticFingerprint: fingerprint,
			PrintTemplate:       printTemplate,
		},
	}
}

// finish adds the notes that keep the blank cells honest, then validates. The
// note is derived from the document itself, so a renderer never has to decide
// whether to explain a blank: the document already says it.
//
// A table whose rows were never fetched gets its own note. Without it, a browse
// report — which has columns and no rows — would look like a query that
// returned nothing, and a reader could take "we did not read" for "there is
// nothing". Zero not-fetched cells is not the same as zero missing meaning.
func finish(document Document) Document {
	var notes []string
	if document.NotFetchedCount() > 0 {
		notes = append(notes,
			"This report shows the headings and row count of the pattern projection, not business data.",
			"A dash marks a cell no value was fetched for; it is not an empty value.",
		)
	}
	if document.hasUnfetchedRows() {
		notes = append(notes,
			"The row set of this table was not fetched. An empty table here is not a query that returned no rows.",
		)
	}
	if len(notes) > 0 {
		document.Sections = append(document.Sections, Section{Heading: "Notes", Notes: notes})
	}
	document.Footer = append(document.Footer,
		"pattern: "+document.Source.Pattern,
		"semantics: "+document.Source.SemanticFingerprint,
		"format: "+DocumentSchema,
	)
	if document.Source.PrintTemplate != "" {
		document.Footer = append(document.Footer, "template: "+document.Source.PrintTemplate)
	}
	return document
}

func (d Document) hasUnfetchedRows() bool {
	for _, section := range d.Sections {
		if section.Table != nil && section.Table.RowsNotFetched {
			return true
		}
	}
	return false
}

func join(values []string, separator string) string {
	out := ""
	for i, value := range values {
		if i > 0 {
			out += separator
		}
		out += value
	}
	return out
}
