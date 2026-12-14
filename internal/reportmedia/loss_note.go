package reportmedia

import (
	"strings"
)

// The loss note contract puts the loss a template causes on the report itself.
//
// A diagnosis that lives only in the code tells the caller which fields were
// dropped. A reader of the printed sheet sees neither the diagnosis nor the
// fields: they see fewer items than the report carried, and nothing on the
// paper says which. So the note is written into the document, where every
// medium renders it, and the fields are named so the reader knows exactly what
// was left out.

// ApplyLossNote writes the loss the template caused into the document's notes,
// naming each dropped field.
//
// The note is added to the document's own Notes section, so every medium
// renders it the way it renders the other notes. A caller that does not want
// the note does not call this; a caller that renders a document with a loss and
// no note leaves the reader uninformed.
func ApplyLossNote(document Document, check TemplateCheck) Document {
	if len(check.Lost) == 0 {
		return document
	}
	note := "The layout of this report does not show: " + joinList(check.Lost) +
		". Those values were fetched but the layout drops them."
	// The Notes section is the last one the finish() step adds; find it, or add
	// one if the document has no notes yet.
	for i := range document.Sections {
		if document.Sections[i].Heading == "Notes" {
			document.Sections[i].Notes = append(document.Sections[i].Notes, note)
			return document
		}
	}
	document.Sections = append(document.Sections, Section{Heading: "Notes", Notes: []string{note}})
	return document
}

// joinList joins the names with ", " and "and" before the last, the way a
// sentence lists them.
func joinList(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
