package migration

import (
	"context"
	"database/sql"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"tei/internal/core"
)

// MigrationHistoryTable is the table TEI writes its own applied-migration
// record into. It is operational state, not model: it says what has run against
// this database, which the Workspace cannot know because it does not observe
// the database's past.
const MigrationHistoryTable = "tei_migration_history"

// historyTableColumns are the columns the record carries. They mirror
// AppliedMigration so a row can be read back without a second vocabulary.
const historyTableDDL = `CREATE TABLE IF NOT EXISTS public.` + MigrationHistoryTable + ` (
	"database" text NOT NULL,
	"id" text NOT NULL,
	"state" text NOT NULL,
	"checksum" text NOT NULL DEFAULT '',
	"applied_at" text NOT NULL DEFAULT '',
	"tool" text NOT NULL,
	"description" text NOT NULL DEFAULT '',
	"server_identity" text NOT NULL DEFAULT '',
	PRIMARY KEY ("database", "id")
)`

// historyQueryer is the query surface reading the history needs. A connection
// and a transaction both carry it: the fast-path read runs on the connection,
// and the authoritative read runs inside the locked transaction (ADR-0049,
// decision 4).
type historyQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// ReadHistoryFromDatabase reads the applied-migration record TEI wrote for
// this database.
//
// A database TEI has never applied a migration to has no record table yet. That
// is an empty history, not an error: the first apply creates the table. The
// absence is tested with to_regclass so "no table" and "unreadable table" stay
// different answers — a permission failure must not be mistaken for a fresh
// database, because a fresh database is exactly what an apply proceeds on.
// The same holds when row level security applies to the current role: the rows
// it hides look like migrations that never ran. The rows are therefore read with
// row_security off, which makes the server refuse the SELECT itself instead of
// filtering it, however recently the policy was enabled.
func ReadHistoryFromDatabase(ctx context.Context, db historyQueryer, database core.CanonicalID) (HistorySnapshot, error) {
	// SET LOCAL lasts for one transaction, so the read needs one.
	if pool, ok := db.(interface {
		BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
	}); ok {
		tx, err := pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return HistorySnapshot{}, fmt.Errorf("read the migration history: %w", err)
		}
		defer tx.Rollback()
		return ReadHistoryFromDatabase(ctx, tx, database)
	}
	// Outside a transaction SET LOCAL does nothing and the rows would be
	// filtered silently, so anything else is refused.
	if _, ok := db.(interface{ Commit() error }); !ok {
		return HistorySnapshot{}, unestablished(fmt.Errorf("the history is read in a transaction, or through a connection that can begin one"))
	}
	var present *string
	if err := db.QueryRowContext(ctx,
		`SELECT to_regclass($1)::text`, "public."+MigrationHistoryTable).Scan(&present); err != nil {
		return HistorySnapshot{}, fmt.Errorf("read whether the migration history table exists: %w", err)
	}
	if present == nil {
		return HistorySnapshot{Database: database, Tool: ToolNative}, nil
	}
	// The caller's transaction may go on to run migration statements, so the
	// setting is put back after the read. On an error it stays off and the
	// server may or may not have aborted the transaction: the caller rolls back.
	var previous string
	if err := db.QueryRowContext(ctx, `SELECT pg_catalog.current_setting('row_security')`).Scan(&previous); err != nil {
		return HistorySnapshot{}, fmt.Errorf("read the migration history: %w", err)
	}
	if _, err := db.ExecContext(ctx, `SET LOCAL row_security = off`); err != nil {
		return HistorySnapshot{}, fmt.Errorf("read the migration history: %w", err)
	}
	rows, err := db.QueryContext(ctx,
		`SELECT "database", "id", "state", "checksum", "applied_at", "tool", "description", "server_identity"
		 FROM public.`+MigrationHistoryTable+` WHERE "database" = $1 ORDER BY "id"`, string(database))
	if err != nil {
		return HistorySnapshot{}, unestablished(err)
	}
	defer rows.Close()
	snapshot := HistorySnapshot{Database: database, Tool: ToolNative}
	for rows.Next() {
		var entry AppliedMigration
		var state, tool string
		if err := rows.Scan(&entry.Database, &entry.ID, &state, &entry.Checksum,
			&entry.AppliedAt, &tool, &entry.Description, &entry.ServerIdentity); err != nil {
			return HistorySnapshot{}, unestablished(err)
		}
		entry.State = AppliedState(state)
		entry.Tool = Tool(tool)
		snapshot.Entries = append(snapshot.Entries, entry)
	}
	if err := rows.Err(); err != nil {
		return HistorySnapshot{}, unestablished(err)
	}
	if err := rows.Close(); err != nil {
		return HistorySnapshot{}, unestablished(err)
	}
	if _, err := db.ExecContext(ctx, `SELECT pg_catalog.set_config('row_security', $1, true)`, previous); err != nil {
		return HistorySnapshot{}, unestablished(err)
	}
	return snapshot, nil
}

func unestablished(err error) error {
	return fmt.Errorf("the migration history is unestablished: it cannot be confirmed that every row is visible to the current role: %w", err)
}

// EnsureHistoryTable creates the record table when it is absent, inside the
// transaction the caller owns. A failed apply therefore leaves no table
// behind, which keeps "TEI has applied something here" honest.
func EnsureHistoryTable(ctx context.Context, tx *sql.Tx) error {
	// CREATE TABLE IF NOT EXISTS needs CREATE on the schema even when the table exists.
	var present *string
	if err := tx.QueryRowContext(ctx,
		`SELECT to_regclass($1)::text`, "public."+MigrationHistoryTable).Scan(&present); err != nil {
		return fmt.Errorf("read whether the migration history table exists: %w", err)
	}
	if present != nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, historyTableDDL); err != nil {
		return fmt.Errorf("create the migration history table: %w", err)
	}
	return nil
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
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO public.`+MigrationHistoryTable+`
			("database", "id", "state", "checksum", "applied_at", "tool", "description", "server_identity")
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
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

// HistoryLockKey derives the advisory-lock key the apply takes on the history
// table. Every migrate of one database takes this key, so two concurrent
// applies of the same database serialize: the second one waits, and inside the
// lock it reads the history the first one wrote (ADR-0049, decision 4).
func HistoryLockKey() int64 {
	hasher := fnv.New64a()
	fmt.Fprint(hasher, "public."+MigrationHistoryTable)
	return int64(hasher.Sum64())
}
