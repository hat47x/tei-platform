package reportmedia

import (
	"fmt"
	"sort"
)

// The template application contract checks that a document satisfies the rules
// its own template states, before the report is rendered.
//
// A template asset says which fields the report shows and which of them are
// required. The document carries the values. If the asset requires a field the
// document does not carry, the report would print a required item as missing —
// and a reader would not know whether the business had no value or the report
// forgot to fetch one. So the check runs before the render, and it names the
// field rather than leaving the reader to compare the two lists.

// TemplateCheck reports what a document satisfied and what it did not, against
// the rules its template states.
type TemplateCheck struct {
	// Satisfied lists the required fields the document carries.
	Satisfied []string `json:"satisfied,omitempty"`
	// Missing lists the required fields the document does not carry. A missing
	// field is a required one the report would print as not-fetched.
	Missing []string `json:"missing,omitempty"`
	// Unknown lists the fields the asset shows that the document does not
	// know. They are not required, so the report can be rendered, but the
	// reader should see that the layout names something the report does not
	// carry.
	Unknown []string `json:"unknown,omitempty"`
	// Lost names the fields the document carries that the asset does not show.
	// A value the report fetched but the layout drops is a loss the reader was
	// not told about: the reader sees fewer items than the report carried and
	// has no way to know which were dropped. Naming them keeps the loss from
	// being silent.
	Lost []string `json:"lost,omitempty"`
}

// LostFields returns the fields the document carries that the template does
// not show, so a caller can tell a reader which values were fetched but
// dropped by the layout.
func (c TemplateCheck) LostFields() []string { return c.Lost }

// OK reports whether the document satisfies the template: every required field
// is carried. A document that does not satisfy its template is not refused by
// this check — the check names the gap, and the caller decides whether to
// render anyway.
func (c TemplateCheck) OK() bool { return len(c.Missing) == 0 }

// ErrTemplateNotSatisfied reports that a document does not satisfy the rules
// its template states. It is a separate error from the medium refusals because
// the caller fixes it by fetching the missing values, not by changing the
// rendering.
var ErrTemplateNotSatisfied = fmt.Errorf("report does not satisfy its template")

// CheckTemplate checks a document against the semantics its template states.
//
// A required field is satisfied when the document carries it as a field with a
// value, or as a table column. A field the asset shows that the document does
// not carry is reported as unknown, because the layout naming it is a fact the
// reader should see. When repetitions are stated, a table column is lost if
// the detail band does not repeat it.
func CheckTemplate(document Document, semantics TemplateSemantics) TemplateCheck {
	carried := carriedFields(document)
	var check TemplateCheck
	for _, name := range semantics.Required {
		if carried[name] {
			check.Satisfied = append(check.Satisfied, name)
			continue
		}
		check.Missing = append(check.Missing, name)
	}
	shown := map[string]bool{}
	for _, name := range semantics.Fields {
		shown[name] = true
		if isRequired(semantics.Required, name) || carried[name] {
			continue
		}
		check.Unknown = append(check.Unknown, name)
	}
	// A field the document carried that the layout does not show is a loss. The
	// reader sees fewer items than the report carried, so the loss is named
	// rather than left to be discovered by comparing the report with the data.
	repeated := shown
	if len(semantics.Repeats) > 0 {
		repeated = map[string]bool{}
		for _, name := range semantics.Repeats {
			repeated[name] = true
		}
	}
	for _, section := range document.Sections {
		for _, field := range section.Fields {
			if carried[field.Label] && !shown[field.Label] && !isLost(check.Lost, field.Label) {
				check.Lost = append(check.Lost, field.Label)
			}
		}
		if section.Table == nil {
			continue
		}
		for _, column := range section.Table.Columns {
			if carried[column] && !repeated[column] && !isLost(check.Lost, column) {
				check.Lost = append(check.Lost, column)
			}
		}
	}
	sort.Strings(check.Lost)
	return check
}

// isLost reports whether the name is already recorded as lost.
func isLost(lost []string, name string) bool {
	for _, item := range lost {
		if item == name {
			return true
		}
	}
	return false
}

// AssertTemplate reports whether the document satisfies the template, and the
// fields it is missing when it does not.
func AssertTemplate(document Document, semantics TemplateSemantics) error {
	check := CheckTemplate(document, semantics)
	if !check.OK() {
		return fmt.Errorf("%w: the template requires %v which the report does not carry", ErrTemplateNotSatisfied, check.Missing)
	}
	return nil
}

// carriedFields collects the field names the document carries, from every
// section's fields and every table's columns. A template that shows a field is
// satisfied by either, because both are places the report prints a value.
func carriedFields(document Document) map[string]bool {
	carried := map[string]bool{}
	for _, section := range document.Sections {
		for _, field := range section.Fields {
			carried[field.Label] = true
		}
		if section.Table == nil {
			continue
		}
		for _, column := range section.Table.Columns {
			carried[column] = true
		}
	}
	return carried
}

// isRequired reports whether the name is in the required list.
func isRequired(required []string, name string) bool {
	for _, item := range required {
		if item == name {
			return true
		}
	}
	return false
}
