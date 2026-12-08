package validation

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/subject"
)

// ValidateRequiredNullabilityCorrespondence reports two declarations of the same
// fact that disagree: a semantic attribute that states it is required, carried
// onto a column the mapping allows to hold NULL.
//
// The two layers are separate on purpose. `semantic.Attribute.Required` says the
// meaning requires a value; `persistence.ColumnMapping.Nullability` says what the
// database creates. Nothing derives one from the other, and nothing compares
// them, so the two can disagree with `tei validate` reporting `ok`.
//
// Measured: a Data whose attribute `memo` states `required`, mapped to
// `storage varchar optional`, validates `ok`; its desired-schema emits
// `"memo" pg_catalog.varchar` with no `NOT NULL`. The database therefore accepts
// NULL for a value the meaning says must be present.
//
// This is a warning, not an error. The mapping is the database-owned decision
// and a legacy table may genuinely allow NULL. What is wrong is letting a reader
// believe the meaning's requirement is enforced when the column does not carry it.
//
// The reverse direction — an attribute that states nothing, onto a `required`
// column — is not reported here. A column may be stricter than the meaning on
// purpose (a table kept by another system, a migration constraint), and the
// meaning states no requirement that the column would be failing to carry. The
// reference workspace is exactly this shape: its semantic attributes state no
// `required` while every key column is `required` physically.
func ValidateRequiredNullabilityCorrespondence(w ir.World) []Diagnostic {
	attributes := map[core.CanonicalID]semantic.Attribute{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				attributes[attribute.ID] = attribute
			}
		}
	}
	if len(attributes) == 0 {
		return nil
	}

	var out []Diagnostic
	for _, mapping := range w.Persistence {
		mappingSubject := subject.Subject{Kind: "persistence-mapping", ID: string(mapping.ID)}
		for _, column := range mapping.Columns {
			attribute, declared := attributes[column.Attribute]
			if !declared || !attribute.Required {
				// The attribute states no requirement, so there is nothing the
				// column could be failing to carry.
				continue
			}
			if column.Nullability == persistence.Required {
				// The column carries the requirement. The two agree.
				continue
			}
			out = append(out, Diagnostic{
				Code:     "REQUIRED_NOT_CARRIED_BY_STORAGE",
				Severity: Warning,
				Message: fmt.Sprintf(
					"attribute %s states required but column %s.%s allows NULL: the database accepts an absent value for one the meaning says must be present",
					attribute.ID, mapping.Table, column.Column),
				Subject: &mappingSubject,
			})
		}
	}
	return out
}
