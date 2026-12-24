package migration

import (
	"context"
	"database/sql"
	"fmt"

	"tei/internal/environment"
)

func checkDeclaredApplyPolicy(ctx context.Context, tx *sql.Tx, definition Definition, history HistorySnapshot, offending []DestructiveStatement, policy DeclaredApplyPolicy) error {
	if len(offending) != 0 && !policy.AllowDestructive {
		empty, err := emptyTargetDatabase(ctx, tx, history)
		if err != nil {
			return err
		}
		if !empty {
			return fmt.Errorf("%w: name this version with -allow-destructive %s:\n%s", ErrDeclarationRefused, definition.ID, DescribeDestructive(offending))
		}
	}
	if definition.BasedOnActualFingerprint == "" {
		return refuseTablesWithoutHistory(ctx, tx, definition, history)
	}
	instance := environment.DatabaseInstance{Definition: definition.Database, Provider: environment.ProviderPostgres}
	fingerprint, err := ObservationFingerprintFromDatabase(ctx, tx, instance)
	if err != nil {
		return err
	}
	if fingerprint != definition.BasedOnActualFingerprint {
		return fmt.Errorf("the database changed since version %s was planned: the version is based on %s and the database now is %s; refusing to run against a schema the plan did not see",
			definition.ID, definition.BasedOnActualFingerprint, fingerprint)
	}
	return nil
}

// refuseTablesWithoutHistory refuses a version that states no observation when the
// database holds tables but no history: nothing then shows that the version was
// written for those tables (ADR-0049, decision 1). A version with based-on is
// compared with the database instead. Tables of an extension do not count.
func refuseTablesWithoutHistory(ctx context.Context, tx *sql.Tx, definition Definition, history HistorySnapshot) error {
	if len(history.Entries) != 0 {
		return nil
	}
	var table sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT min(pg_catalog.format('%I.%I', ns.nspname, c.relname))
		FROM pg_catalog.pg_class AS c JOIN pg_catalog.pg_namespace AS ns ON ns.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p')
		  AND ns.nspname NOT IN ('pg_catalog', 'information_schema')
		  AND ns.nspname !~ '^pg_(toast|temp)'
		  AND NOT (ns.nspname = 'public' AND c.relname = $1)
		  AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_depend AS d
		    WHERE d.classid = 'pg_catalog.pg_class'::pg_catalog.regclass AND d.objid = c.oid AND d.deptype = 'e')`,
		MigrationHistoryTable).Scan(&table); err != nil {
		return fmt.Errorf("read whether the database holds tables: %w", err)
	}
	if !table.Valid {
		return nil
	}
	return fmt.Errorf("%w: the database holds tables (such as %s) but no migration history for %s, and version %s has no based-on, so nothing shows that it was written for this database. Observe the database and write the version with plan-migration, which records based-on, or add the line that migration-fingerprint -actual prints for that observation",
		ErrDeclarationRefused, table.String, definition.Database, definition.ID)
}

// emptyTargetDatabase checks the migration history and user-owned schema
// objects. pg_tables alone would miss views and sequences.
func emptyTargetDatabase(ctx context.Context, conn *sql.Tx, history HistorySnapshot) (bool, error) {
	if len(history.Entries) != 0 {
		return false, nil
	}
	var occupied bool
	if err := conn.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_catalog.pg_namespace AS ns
		WHERE ns.nspname NOT IN ('pg_catalog', 'information_schema')
		  AND ns.nspname !~ '^pg_(toast|temp)'
		  AND (ns.nspname <> 'public'
		       OR EXISTS (SELECT 1 FROM pg_catalog.pg_class AS c WHERE c.relnamespace = ns.oid)
		       OR EXISTS (SELECT 1 FROM pg_catalog.pg_proc AS p WHERE p.pronamespace = ns.oid)
		       OR EXISTS (SELECT 1 FROM pg_catalog.pg_type AS t WHERE t.typnamespace = ns.oid))
	)`).Scan(&occupied); err != nil {
		return false, fmt.Errorf("read whether the database holds schema objects: %w", err)
	}
	return !occupied, nil
}
