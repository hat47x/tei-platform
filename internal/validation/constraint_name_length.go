package validation

import (
	"fmt"

	"tei/internal/ir"
	"tei/internal/subject"
)

// maxPostgresIdentifierBytes is PostgreSQL's NAMEDATALEN-1. The provider refuses
// a declared constraint name longer than this instead of letting PostgreSQL
// truncate it silently.
const maxPostgresIdentifierBytes = 63

// ValidateDeclaredConstraintNameLength reports a declared unique-constraint or
// foreign-key name longer than PostgreSQL accepts.
//
// The providers disagree about a long declared name, and `tei validate` reported
// neither side:
//
//   - PostgreSQL refuses the build. Measured: a mapping whose `unique <72-byte
//     name>` covers one column validates `ok`, and `tei desired-schema -provider
//     postgres` fails with "declared name ... is 72 bytes; PostgreSQL truncates
//     identifiers to 63 bytes, so it is refused rather than silently truncated".
//   - SQLite emits it. Measured: the same workspace builds `CONSTRAINT "<72-byte
//     name>" UNIQUE (...)` unchanged.
//
// So the same declaration is refused by one provider and accepted by another.
// The check lives in the PostgreSQL provider's migration rendering, so an author
// who runs only `tei validate` learns about it when they generate for PostgreSQL.
//
// This is a warning, not an error: 63 bytes is PostgreSQL's limit, not a limit
// of the meaning, and a provider with a different limit may accept the name.
// What is wrong is letting an author ship a workspace one provider refuses without
// being told at validation time.
//
// The check covers the names the PostgreSQL provider actually refuses: unique
// constraints and foreign keys. It does not speak about table or index names,
// which the provider emits without a length check — those are truncated by
// PostgreSQL rather than refused, which is a separate question.
func ValidateDeclaredConstraintNameLength(w ir.World) []Diagnostic {
	var out []Diagnostic
	for _, mapping := range w.Persistence {
		mappingSubject := subject.Subject{Kind: "persistence-mapping", ID: string(mapping.ID)}
		report := func(kind, name string) {
			size := len([]byte(name))
			if size <= maxPostgresIdentifierBytes {
				return
			}
			out = append(out, Diagnostic{
				Code:     "PERSISTENCE_CONSTRAINT_NAME_TOO_LONG",
				Severity: Warning,
				Message: fmt.Sprintf(
					"%s %q on table %s is %d bytes; PostgreSQL truncates identifiers to %d bytes and refuses this rather than truncating it silently, so the table cannot be built for PostgreSQL",
					kind, name, mapping.Table, size, maxPostgresIdentifierBytes),
				Subject: &mappingSubject,
			})
		}
		for _, constraint := range mapping.UniqueConstraints {
			report("unique constraint", constraint.Name)
		}
		for _, foreignKey := range mapping.ForeignKeys {
			report("foreign key", foreignKey.Name)
		}
	}
	return out
}
