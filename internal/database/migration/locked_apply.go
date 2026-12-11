package migration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// MigrationLockTimeout bounds how long an apply waits for the history lock
// before it stops without running anything. A concurrent apply of the same
// database holds the lock until its transaction ends; this bound keeps a
// second migrate from waiting forever behind it (ADR-0049, decision 4).
const (
	MigrationLockTimeout         = "5s"
	MigrationLockTimeoutDuration = 5 * time.Second
)

// PrepareFunc runs inside the locked transaction after the history re-read. It
// reports whether the version is already recorded — another migrate that just
// finished wins — and performs the pre-run checks the ADR orders inside the
// transaction, among them the drift check a version's based-on carries
// (ADR-0049, decisions 3-4).
type PrepareFunc func(ctx context.Context, tx *sql.Tx) (alreadyRecorded bool, err error)

// RunFunc runs the version's statements and writes the history record, inside
// the same transaction the prepare ran in.
type RunFunc func(ctx context.Context, tx *sql.Tx) error

// ApplyDeclaredStepsInLockedTransaction applies a declared migration in one
// transaction that also takes the history table's advisory lock and re-reads
// the history inside the lock (ADR-0049, decision 4).
//
// The order inside the transaction is the order the ADR fixes: the lock
// timeout, then the lock, then the history re-read, then the caller's
// preparation — the drift check a based-on carries — then the statements and
// the history record, then the commit. A concurrent apply of the same database
// holds the lock until its transaction ends; this one waits up to the lock
// timeout, and inside the lock it sees the history that apply wrote.
//
// When Commit fails, reconcile the version through a new connection.
// A healthy connection in the pool says nothing about the original commit.
func ApplyDeclaredStepsInLockedTransaction(ctx context.Context, definition Definition, conn *sql.DB, dsn string, prepare PrepareFunc, run RunFunc) error {
	if run == nil {
		return fmt.Errorf("declared migration apply has no runner")
	}
	if strings.TrimSpace(definition.ID) == "" {
		return fmt.Errorf("declared migration apply needs a migration ID")
	}
	if definition.Database == "" {
		return fmt.Errorf("declared migration %s names no database", definition.ID)
	}
	if !definition.Recovery.Valid() {
		return fmt.Errorf("declared migration %s declares recovery %q, which is not one of %s; a declaration must say how a failed attempt is recovered",
			definition.ID, definition.Recovery, recoveryList())
	}
	if len(definition.Realizations) != 0 {
		return fmt.Errorf("declared migration %s carries %d realization(s); a declared migration states its SQL in steps, and a Definition holding both a diff and declared SQL is ambiguous about what the database should become",
			definition.ID, len(definition.Realizations))
	}
	steps, err := declaredStatements(definition)
	if err != nil {
		return err
	}
	if len(steps) == 0 {
		return fmt.Errorf("declared migration %s carries no SQL step, so there is nothing to apply", definition.ID)
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("declared migration %s begin: %w", definition.ID, err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("SET LOCAL lock_timeout = '%s'", MigrationLockTimeout)); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("declared migration %s set the lock timeout: %w", definition.ID, err)
	}
	// The advisory lock is taken with a bounded try, because an advisory lock
	// does not honor lock_timeout: a second migrate stops rather than waiting
	// forever behind a first one that never finishes.
	if err := takeHistoryLock(ctx, tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	history, err := ReadHistoryFromDatabase(ctx, tx, definition.Database)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("declared migration %s re-read the history inside the lock: %w", definition.ID, err)
	}
	for _, entry := range history.Entries {
		if entry.ID == definition.ID && entry.State == AppliedSucceeded {
			_ = tx.Rollback()
			return fmt.Errorf("declared migration %s is already recorded as applied at %s; refusing to run it again",
				definition.ID, entry.AppliedAt)
		}
	}
	if prepare != nil {
		alreadyRecorded, err := prepare(ctx, tx)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		if alreadyRecorded {
			_ = tx.Rollback()
			return fmt.Errorf("declared migration %s is already recorded as applied; refusing to run it again", definition.ID)
		}
	}
	for _, statement := range steps {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("declared migration %s execution: %w", definition.ID, err)
		}
	}
	if err := EnsureHistoryTable(ctx, tx); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("declared migration %s: %w", definition.ID, err)
	}
	entry, err := NewAppliedEntry(definition.Database, definition, time.Now())
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := RecordAppliedMigration(ctx, tx, entry); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("declared migration %s: %w", definition.ID, err)
	}
	if err := tx.Commit(); err != nil {
		return committedOrLost(ctx, entry, dsn)
	}
	return nil
}

// ErrCommitOutcomeUnknown means that the CLI must not report a rollback.
var ErrCommitOutcomeUnknown = errors.New("commit outcome unknown")

// Read committed gives the history query a fresh snapshot after lock acquisition,
// even when the server defaults to repeatable read. Do not expose connection
// errors here: they can contain credentials or other DSN details.
func committedOrLost(ctx context.Context, entry AppliedMigration, dsn string) error {
	unknown := func(reason string) error {
		return fmt.Errorf("declared migration %s: %w (%s); reconcile history before retrying", entry.ID, ErrCommitOutcomeUnknown, reason)
	}
	if strings.TrimSpace(dsn) == "" {
		return unknown("no connection target")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*MigrationLockTimeoutDuration)
	defer cancel()
	probe, err := sql.Open("pgx", dsn)
	if err != nil {
		return unknown("cannot open history connection")
	}
	defer probe.Close()
	tx, err := probe.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: true})
	if err != nil {
		return unknown("cannot start history observation")
	}
	defer tx.Rollback()
	if err := takeHistoryLock(ctx, tx); err != nil {
		return unknown("cannot acquire history lock")
	}
	history, err := ReadHistoryFromDatabase(ctx, tx, entry.Database)
	if err != nil {
		return unknown("cannot read history")
	}
	for _, recorded := range history.Entries {
		if recorded.ID != entry.ID {
			continue
		}
		if recorded.State == AppliedSucceeded && recorded.Checksum == entry.Checksum && recorded.Tool == entry.Tool {
			return nil
		}
		return unknown("history does not match the expected successful version")
	}
	return fmt.Errorf("declared migration %s: commit failed; no version recorded under the history lock", entry.ID)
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
