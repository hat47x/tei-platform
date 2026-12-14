package validation

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/subject"
)

// ValidateDeclaredNamespaceCount reports a database whose mappings declare more
// than one namespace, which SQLite cannot realize.
//
// The providers disagree about how many namespaces a database may address, and
// `tei validate` reported neither side:
//
//   - SQLite refuses. Measured: a database whose mappings write `table
//     public.orders` and `table shop.orders` validates `ok`, and
//     `tei desired-schema -provider sqlite` fails with "provider \"sqlite\" holds
//     one namespace (main), but the mappings declare 2 namespaces (public, shop),
//     so the tables they separate cannot be realized; give the database's
//     mappings one namespace or keep the database on a provider that holds
//     several".
//   - PostgreSQL accepts it. Measured: the same workspace builds
//     `CREATE TABLE "public"."orders"` and `CREATE TABLE "shop"."orders"`.
//
// So the same declaration is refused by one provider and accepted by another.
// The refusal reads well, but it arrives only when the author generates for
// SQLite; the validation every author runs says `ok`.
//
// This is a warning, not an error: one namespace per database is SQLite's
// property, not a limit of the meaning, and a provider that holds several
// namespaces may accept the mappings. What is wrong is letting an author ship a
// workspace one provider refuses without being told at validation time.
//
// The count is per database, because that is the unit the provider resolves:
// two databases each using one namespace is fine, and one database using two is
// not.
func ValidateDeclaredNamespaceCount(w ir.World) []Diagnostic {
	namespaces := map[core.CanonicalID]map[string]bool{}
	for _, mapping := range w.Persistence {
		namespace, ok := tableNamespace(mapping.Table)
		if !ok {
			continue
		}
		if namespaces[mapping.Database] == nil {
			namespaces[mapping.Database] = map[string]bool{}
		}
		namespaces[mapping.Database][namespace] = true
	}

	var out []Diagnostic
	for database, declared := range namespaces {
		if len(declared) < 2 {
			continue
		}
		ordered := make([]string, 0, len(declared))
		for namespace := range declared {
			ordered = append(ordered, namespace)
		}
		sort.Strings(ordered)
		databaseSubject := subject.Subject{Kind: "database", ID: string(database)}
		out = append(out, Diagnostic{
			Code:     "PERSISTENCE_NAMESPACE_COUNT",
			Severity: Warning,
			Message: fmt.Sprintf(
				"database %s has mappings in %d namespaces (%s); SQLite holds one namespace (main), so it refuses to realize these tables and PostgreSQL does not",
				database, len(ordered), strings.Join(ordered, ", ")),
			Subject: &databaseSubject,
		})
	}
	return out
}

// tableNamespace returns the schema part of a qualified table name. A table name
// without a schema has no declared namespace, so it is not counted: the provider
// supplies the default.
func tableNamespace(table string) (string, bool) {
	dot := strings.Index(table, ".")
	if dot <= 0 {
		return "", false
	}
	return table[:dot], true
}
