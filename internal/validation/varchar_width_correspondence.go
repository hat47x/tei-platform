package validation

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/subject"
)

// ValidateVarcharWidthCorrespondence reports a physical varchar column whose
// declared width disagrees with the maximum length its semantic attribute
// states.
//
// The two layers are separate on purpose: the attribute says what the meaning
// allows, the column says what the database creates. `tei desired-schema`
// already derives one from the other when the mapping leaves the width open
// (`realization.WithSemanticVarcharWidths`). This check speaks about the case
// that derivation deliberately does not touch: **a mapping that states its own
// width**. There the mapping wins, and a reader must not assume the two agree.
//
// It is a warning, not an error. A mapping may state a narrower or wider column
// on purpose — a legacy table, a provider limit, a fixed layout — and neither
// declaration is wrong by itself. What is wrong is letting a reader believe the
// two are the same number.
//
// A declared max-length whose destination cannot carry a width is also reported.
// A `text` column holds no length, so the database does not enforce the bound
// this attribute states: a value longer than max-length is stored, and nothing
// tells the author. Measured: `max-length 20` onto `storage text` gives
// `pg_catalog.text`, and 21 characters are accepted.
func ValidateVarcharWidthCorrespondence(w ir.World) []Diagnostic {
	attributes := map[core.CanonicalID]semantic.Attribute{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				attributes[attribute.ID] = attribute
			}
		}
	}
	var out []Diagnostic
	for _, mapping := range w.Persistence {
		mappingSubject := subject.Subject{Kind: "persistence-mapping", ID: string(mapping.ID)}
		for _, column := range mapping.Columns {
			attribute, declared := attributes[column.Attribute]
			if !declared || attribute.MaxLength == nil {
				// The attribute states no length. "Nobody stated one" is not a
				// disagreement with whatever the mapping chose, and it is not a
				// bound the destination fails to carry.
				continue
			}
			if column.Storage == persistence.StorageText {
				// A text column holds no length, so the database does not
				// enforce the bound. This is the one case where the declaration
				// is silently dropped rather than enforced, so it is reported
				// even though no two numbers disagree: there is no second
				// number to compare with.
				out = append(out, Diagnostic{
					Code:     "MAX_LENGTH_NOT_CARRIED_BY_STORAGE",
					Severity: Warning,
					Message: fmt.Sprintf(
						"attribute %s states max-length %d but column %s.%s is stored as text, which holds no length: the database does not enforce the declared bound",
						attribute.ID, *attribute.MaxLength, mapping.Table, column.Column),
					Subject: &mappingSubject,
				})
				continue
			}
			if column.Storage != persistence.StorageVarchar {
				continue
			}
			if column.MaxLength == nil {
				// The mapping leaves the width open and `desired-schema`
				// derives it from the attribute, so the two agree by
				// construction. Saying anything here would report the normal
				// case as a problem.
				continue
			}
			columnWidth, attributeWidth := *column.MaxLength, *attribute.MaxLength
			if columnWidth == attributeWidth {
				continue
			}
			out = append(out, Diagnostic{
				Code:     "VARCHAR_WIDTH_CORRESPONDENCE",
				Severity: Warning,
				Message: fmt.Sprintf(
					"column %s.%s declares varchar(%d) but its attribute %s states max-length %d; the mapping wins for the DDL, and a reader must not treat the two as the same bound",
					mapping.Table, column.Column, columnWidth, attribute.ID, attributeWidth),
				Subject: &mappingSubject,
			})
		}
	}
	return out
}
