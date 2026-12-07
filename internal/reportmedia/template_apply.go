package reportmedia

import (
	"fmt"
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
}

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
// reader should see.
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
	for _, name := range semantics.Fields {
		if isRequired(semantics.Required, name) || carried[name] {
			continue
		}
		check.Unknown = append(check.Unknown, name)
	}
	return check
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
