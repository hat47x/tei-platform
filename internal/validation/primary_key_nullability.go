package validation

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/subject"
)

// ValidatePrimaryKeyNullability reports a primary key column the mapping allows
// to hold NULL.
//
// A primary key carries no NULL, but the providers disagree about what a
// declared nullable primary key means, and `tei validate` reported neither side:
//
//   - PostgreSQL refuses to build such a table. Measured: a mapping with
//     `column id storage int64 optional` and `primary-key id` validates `ok`, and
//     `tei desired-schema -provider postgres` fails with "primary key column id
//     of newly created table <table> is nullable; PostgreSQL would make it NOT
//     NULL and the declared schema would drift".
//   - SQLite emits it. Measured: the same workspace builds
//     `CREATE TABLE ... ("id" INTEGER, PRIMARY KEY ("id"))`, and SQLite reads an
//     `INTEGER PRIMARY KEY` as the rowid alias, so the column is not what the
//     declaration says either.
//
// So the same declaration is refused by one provider and accepted by another.
// That is the route difference the parity principle speaks about, and the cheapest
// place to surface it is the validation every author runs.
//
// This is a warning, not an error: a provider may have its own reading of a
// nullable primary key, and the mapping is the database-owned decision. What is
// wrong is letting an author ship a workspace that one provider refuses without
// being told at validation time.
func ValidatePrimaryKeyNullability(w ir.World) []Diagnostic {
	var out []Diagnostic
	for _, mapping := range w.Persistence {
		if len(mapping.PrimaryKey) == 0 {
			continue
		}
		keyed := map[core.CanonicalID]bool{}
		for _, attribute := range mapping.PrimaryKey {
			keyed[attribute] = true
		}
		mappingSubject := subject.Subject{Kind: "persistence-mapping", ID: string(mapping.ID)}
		for _, column := range mapping.Columns {
			if !keyed[column.Attribute] {
				continue
			}
			if column.Nullability == persistence.Required {
				continue
			}
			out = append(out, Diagnostic{
				Code:     "PERSISTENCE_PRIMARY_KEY_NULLABLE",
				Severity: Warning,
				Message: fmt.Sprintf(
					"column %s.%s is part of table %s's primary key but the mapping declares it %q: PostgreSQL refuses to build this table and would make the column NOT NULL, so the declared schema drifts",
					mapping.Table, column.Column, mapping.Table, string(column.Nullability)),
				Subject: &mappingSubject,
			})
		}
	}
	return out
}
