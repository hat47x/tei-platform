package migration

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"tei/internal/core"
)

// ReadHistoryFromDatabase reads the applied-migration record TEI wrote for
// this database.
//
// A database TEI has never applied a migration to has no record table yet. That
// is an empty history, not an error: the first apply creates the table. The
// absence is tested with to_regclass so "no table" and "unreadable table" stay
// different answers — a permission failure must not be mistaken for a fresh
// database, because a fresh database is exactly what an apply proceeds on.
func ReadHistoryFromDatabase(ctx context.Context, db historyQueryer, database core.CanonicalID) (HistorySnapshot, error) {
	var present *string
	if err := db.QueryRowContext(ctx,
		`SELECT to_regclass($1)::text`, "public."+MigrationHistoryTable).Scan(&present); err != nil {
		return HistorySnapshot{}, fmt.Errorf("read whether the migration history table exists: %w", err)
	}
	if present == nil {
		return HistorySnapshot{Database: database, Tool: ToolNative}, nil
	}
	rows, err := db.QueryContext(ctx, readHistorySQL, string(database))
	if err != nil {
		return HistorySnapshot{}, fmt.Errorf("read the migration history: %w", err)
	}
	defer rows.Close()
	snapshot := HistorySnapshot{Database: database, Tool: ToolNative}
	for rows.Next() {
		var entry AppliedMigration
		var state, tool string
		if err := rows.Scan(&entry.Database, &entry.ID, &state, &entry.Checksum,
			&entry.AppliedAt, &tool, &entry.Description, &entry.ServerIdentity); err != nil {
			return HistorySnapshot{}, fmt.Errorf("read a migration history row: %w", err)
		}
		entry.State = AppliedState(state)
		entry.Tool = Tool(tool)
		snapshot.Entries = append(snapshot.Entries, entry)
	}
	if err := rows.Err(); err != nil {
		return HistorySnapshot{}, fmt.Errorf("read the migration history: %w", err)
	}
	return snapshot, nil
}

// RecordAppliedMigration writes one applied-migration row in the caller's
// transaction, so the row and the statements it describes land together.
func RecordAppliedMigration(ctx context.Context, tx *sql.Tx, entry AppliedMigration) error {
	if strings.TrimSpace(entry.ID) == "" {
		return fmt.Errorf("migration history entry has no ID")
	}
	if entry.Database == "" {
		return fmt.Errorf("migration history entry %s names no database", entry.ID)
	}
	if !entry.Tool.Valid() {
		return fmt.Errorf("migration history entry %s names tool %q, which is not a known tool",
			entry.ID, entry.Tool)
	}
	if _, err := tx.ExecContext(ctx, insertHistorySQL,
		string(entry.Database), entry.ID, string(entry.State), entry.Checksum,
		entry.AppliedAt, string(entry.Tool), entry.Description, entry.ServerIdentity); err != nil {
		return fmt.Errorf("record migration %s as applied: %w", entry.ID, err)
	}
	return nil
}

// NewAppliedEntry builds the record for a declaration that has just run.
//
// The checksum is the declaration's Fingerprint, so editing a declaration after
// it ran shows up as divergence rather than as a second migration that looks
// unrelated to the first.
func NewAppliedEntry(database core.CanonicalID, definition Definition, now time.Time) (AppliedMigration, error) {
	if definition.Database != database {
		return AppliedMigration{}, fmt.Errorf("migration %s belongs to database %s, not %s",
			definition.ID, definition.Database, database)
	}
	checksum, err := Fingerprint(definition)
	if err != nil {
		return AppliedMigration{}, fmt.Errorf("fingerprint migration %s: %w", definition.ID, err)
	}
	return AppliedMigration{
		Database:  database,
		ID:        definition.ID,
		State:     AppliedSucceeded,
		Checksum:  checksum,
		AppliedAt: now.UTC().Format(time.RFC3339),
		Tool:      ToolNative,
	}, nil
}

// DeclaredMigrationState returns what the record says about this one migration,
// using CompareHistory so the state words are the ones the reconcile path
// already reports. An empty state means the migration is pending.
func DeclaredMigrationState(database core.CanonicalID, defs []Definition, history HistorySnapshot, id string) (HistoryComparisonEntry, error) {
	comparison, err := CompareHistory(database, defs, history)
	if err != nil {
		return HistoryComparisonEntry{}, err
	}
	for _, entry := range comparison.Entries {
		if entry.ID == id {
			return entry, nil
		}
	}
	return HistoryComparisonEntry{Database: database, ID: id, State: RepoPending}, nil
}
