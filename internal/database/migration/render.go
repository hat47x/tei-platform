package migration

import (
	"fmt"

	"tei/internal/database/physical"
	"tei/internal/database/providers/mysql"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/providers/sqlite"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// Render delegates SQL generation to the selected database provider. The
// common migration layer retains the cross-provider safety boundary and
// provider selection; provider-specific SQL grammar lives with each provider.
func Render(provider environment.DatabaseProvider, diff schemadiff.Diff) ([]string, error) {
	if len(diff.Unresolved) > 0 {
		return nil, fmt.Errorf("migration SQL rendering requires a fully resolved schema diff: %d unresolved comparison(s)", len(diff.Unresolved))
	}
	switch provider {
	case environment.ProviderPostgres:
		for _, change := range diff.Changes {
			if change.Kind == schemadiff.DropTable {
				return nil, fmt.Errorf("postgres drop-table rendering requires complete provider partition observation")
			}
		}
		return postgres.RenderMigrationSQL(diff)
	case environment.ProviderSQLite:
		// SQLite's renderer owns its own refusals: the statement forms SQLite
		// supports are a strict subset of PostgreSQL's, so the provider itself
		// names the changes it cannot perform. No destructive-table readiness
		// observation is required here because DROP TABLE is an ordinary
		// statement in SQLite and has no partition/SELECT INHERITS equivalent.
		// A change SQLite cannot perform incrementally is refused with the
		// pointer to RenderWithDesired, which can rebuild the table.
		return sqlite.RenderMigrationSQL(diff)
	case environment.ProviderMySQL:
		// MySQL's renderer owns its own refusals the same way: the foreign-key
		// statements are added after every table exists (MySQL fails a CREATE
		// TABLE whose FOREIGN KEY names a missing table), and the change forms
		// it does not carry incrementally are refused by name.
		return mysql.RenderMigrationSQL(diff)
	default:
		return nil, fmt.Errorf("migration SQL rendering is not implemented for provider %q", provider)
	}
}

// RenderWithDesired renders one resolved Schema Diff with the Desired schema
// available to providers that need it.
//
// A provider whose database cannot perform a change incrementally may carry it
// another faithful way — SQLite carries a declared-type change as a table
// rebuild — and that form needs the Desired definition, not just the diff. A
// provider that does not need the Desired schema ignores it, so the entry point
// is the same for every provider and the caller never special-cases one.
func RenderWithDesired(provider environment.DatabaseProvider, diff schemadiff.Diff, desired *physical.SchemaSnapshot) ([]string, error) {
	if len(diff.Unresolved) > 0 {
		return nil, fmt.Errorf("migration SQL rendering requires a fully resolved schema diff: %d unresolved comparison(s)", len(diff.Unresolved))
	}
	switch provider {
	case environment.ProviderPostgres:
		for _, change := range diff.Changes {
			if change.Kind == schemadiff.DropTable {
				return nil, fmt.Errorf("postgres drop-table rendering requires complete provider partition observation")
			}
		}
		return postgres.RenderMigrationSQL(diff)
	case environment.ProviderSQLite:
		if desired != nil {
			return sqlite.RenderMigrationSQLWithDesired(diff, *desired)
		}
		return sqlite.RenderMigrationSQL(diff)
	case environment.ProviderMySQL:
		// MySQL's renderer owns its own refusals the same way: the foreign-key
		// statements are added after every table exists (MySQL fails a CREATE
		// TABLE whose FOREIGN KEY names a missing table), and the change forms
		// it does not carry incrementally are refused by name.
		return mysql.RenderMigrationSQL(diff)
	default:
		return nil, fmt.Errorf("migration SQL rendering is not implemented for provider %q", provider)
	}
}
