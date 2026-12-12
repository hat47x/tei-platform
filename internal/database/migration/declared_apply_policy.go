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
		return nil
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
