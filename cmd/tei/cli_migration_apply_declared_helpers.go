package main

import (
	"context"
	"database/sql"
	"fmt"

	"tei/internal/database/migration"
)

// emptyTargetDatabase reports whether the target database holds nothing this
// run could destroy: no history entry and no table outside the system
// schemas. A database this empty is one a migration fills from nothing, so a
// destructive version cannot damage anything that pre-existed the run
// (ADR-0049, decision 3) and the version's naming is not required.
func emptyTargetDatabase(ctx context.Context, conn *sql.Tx, history migration.HistorySnapshot) (bool, error) {
	if len(history.Entries) != 0 {
		return false, nil
	}
	var tables int
	if err := conn.QueryRowContext(ctx,
		`SELECT count(*) FROM pg_tables
		 WHERE schemaname NOT IN ('pg_catalog', 'information_schema')`).Scan(&tables); err != nil {
		return false, fmt.Errorf("read whether the database holds tables: %w", err)
	}
	return tables == 0, nil
}
