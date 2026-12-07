package validation

import (
	"fmt"

	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/subject"
)

// ValidateDecimalWidthRounding reports a decimal column whose declared
// precision and scale give it a rounding rule that no semantic declaration
// states.
//
// The shape follows MAX_LENGTH_NOT_CARRIED_BY_STORAGE (varchar_width_correspondence.go),
// and the reason is the same kind: a bound the database enforces but the
// declaration does not mention. Here the bound is the other way round — the
// column enforces a width, and the attribute states no width, so a value
// outside that width is changed without the declaration saying it would be.
//
// Measured on PostgreSQL 17.12:
//
//	numeric(6,2)   stores 1.2345 as 1.23   (silent rounding, no error)
//	numeric(12,3)  stores 1.2345 as 1.235  (silent rounding)
//	numeric        stores 1.2345 as 1.2345 (no width, no rounding)
//	numeric(6,2)   refuses 10000.00        (numeric field overflow)
//
// So a declared width is a promise about the values the column admits, and the
// semantic layer holds no promise to compare it with: `std.decimal` states no
// precision. Before this check nothing told the author that choosing
// `decimal(6,2)` had introduced a rounding rule the design never stated.
//
// It is a warning, not an error. A fixed width is a legitimate choice — a
// legacy column, a provider limit, a fixed report layout — and the mapping
// should win for the DDL. What must not happen is a reader believing the
// attribute and the column say the same thing about which values survive.
func ValidateDecimalWidthRounding(w ir.World) []Diagnostic {
	var out []Diagnostic
	for _, mapping := range w.Persistence {
		mappingSubject := subject.Subject{Kind: "persistence-mapping", ID: string(mapping.ID)}
		for _, column := range mapping.Columns {
			precision, scale, declared := column.DecimalWidth()
			if !declared {
				// A bare decimal states no width, so the column rounds nothing
				// to a stated place. Saying anything here would report the
				// normal case as a problem.
				continue
			}
			out = append(out, Diagnostic{
				Code:     "DECIMAL_WIDTH_ROUNDS_VALUES",
				Severity: Warning,
				Message: fmt.Sprintf(
					"column %s.%s declares %s(%d,%d), which rounds values beyond that width without an error and refuses values beyond its precision; attribute %s states no decimal width, so the declaration does not say which values survive. State the width as the design's own bound, or leave the column as a bare decimal",
					mapping.Table, column.Column, persistence.StorageDecimal, precision, scale, column.Attribute),
				Subject: &mappingSubject,
			})
		}
	}
	return out
}
