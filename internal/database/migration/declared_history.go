package migration

import (
	"context"
	"database/sql"
	"fmt"
	"hash/fnv"
	"time"
)

// MigrationHistoryTable is the table TEI writes its own applied-migration
// record into. It is operational state, not model: it says what has run against
// this database, which the Workspace cannot know because it does not observe
// the database's past.
const MigrationHistoryTable = "tei_migration_history"

// The table and lock are shared by the CLI and standalone PostgreSQL migrations.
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

// historyTableAddServerIdentity adds the column to a table an earlier TEI
// created. A database that already holds history keeps it, and the column
// starts empty for rows written before the identity was recorded.
const historyTableAddServerIdentity = `ALTER TABLE public.` + MigrationHistoryTable + `
	ADD COLUMN IF NOT EXISTS "server_identity" text NOT NULL DEFAULT ''`

// historyQueryer is the query surface reading the history needs. A connection
// and a transaction both carry it: the fast-path read runs on the connection,
// and the authoritative read runs inside the locked transaction (ADR-0049,
// decision 4).
type historyQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Reading old history must work before the first successful write adds the
// server_identity column. Only this historical field is optional.
const readHistorySQL = `SELECT "database", "id", "state", "checksum", "applied_at", "tool", "description",
		COALESCE(pg_catalog.to_jsonb(h) ->> 'server_identity', '')
	FROM public.` + MigrationHistoryTable + ` AS h WHERE "database" = $1 ORDER BY "id"`

const insertHistorySQL = `INSERT INTO public.` + MigrationHistoryTable + `
	("database", "id", "state", "checksum", "applied_at", "tool", "description", "server_identity")
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

// EnsureHistoryTable creates the record table when it is absent, inside the
// transaction the caller owns. A failed apply therefore leaves no table
// behind, which keeps "TEI has applied something here" honest.
func EnsureHistoryTable(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, historyTableDDL); err != nil {
		return fmt.Errorf("create the migration history table: %w", err)
	}
	if _, err := tx.ExecContext(ctx, historyTableAddServerIdentity); err != nil {
		return fmt.Errorf("add the server identity column to the migration history table: %w", err)
	}
	return nil
}

// ConnectionServerIdentity names the server a connection actually reached, as
// the address the client connected to. It answers a question the Workspace's
// declarations cannot: a database-instance names a definition and a provider,
// not a host, so nothing in the Workspace says which server a credential
// should reach. Recording what a connection reached lets a later apply notice
// that the same logical database is now served from somewhere else, which is
// what a swapped credential value looks like from the client's side.
//
// The address is read from the session rather than from the DSN: a DSN can be
// redirected, and the recorded value must describe the server that answered.
//
// A connection over a Unix socket has no address to report; the returned
// identity is then empty, and callers record nothing. That is a stated limit,
// not a silent pass: the check only refuses when both sides name a server.
func ConnectionServerIdentity(ctx context.Context, db historyQueryer) (string, error) {
	var address, port string
	if err := db.QueryRowContext(ctx,
		`SELECT coalesce(inet_server_addr()::text, ''), coalesce(inet_server_port()::text, '')`).
		Scan(&address, &port); err != nil {
		return "", fmt.Errorf("read the connected server's address: %w", err)
	}
	if address == "" || port == "" {
		return "", nil
	}
	return address + ":" + port, nil
}

// MigrationLockTimeout bounds how long an apply waits for the history lock
// before it stops without running anything. A concurrent apply of the same
// database holds the lock until its transaction ends; this bound keeps a
// second migrate from waiting forever behind it (ADR-0049, decision 4).
const (
	MigrationLockTimeout         = "5s"
	MigrationLockTimeoutDuration = 5 * time.Second
)

// HistoryLockKey derives the advisory-lock key the apply takes on the history
// table. Every migrate of one database takes this key, so two concurrent
// applies of the same database serialize: the second one waits, and inside the
// lock it reads the history the first one wrote (ADR-0049, decision 4).
func HistoryLockKey() int64 {
	hasher := fnv.New64a()
	fmt.Fprint(hasher, "public."+MigrationHistoryTable)
	return int64(hasher.Sum64())
}

// takeHistoryLock takes the history table's advisory lock inside the
// transaction, waiting at most the lock timeout. The try form is used in a
// loop because an advisory lock does not honor lock_timeout.
func takeHistoryLock(ctx context.Context, tx *sql.Tx) error {
	deadline := time.Now().Add(MigrationLockTimeoutDuration)
	for {
		var taken bool
		if err := tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock($1)", HistoryLockKey()).Scan(&taken); err != nil {
			return fmt.Errorf("take the history lock: %w", err)
		}
		if taken {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the history lock did not free within %s; another apply of this database is still running", MigrationLockTimeout)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("take the history lock: %w", ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}
