package migration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"tei/internal/environment"
)

// MigrationLockTimeout bounds how long an apply waits for the history lock
// before it stops without running anything. A concurrent apply of the same
// database holds the lock until its transaction ends; this bound keeps a
// second migrate from waiting forever behind it (ADR-0049, decision 4).
const (
	MigrationLockTimeout         = "5s"
	MigrationLockTimeoutDuration = 5 * time.Second
)

// DeclaredApplyPolicy carries consent for this invocation's one version.
// Schema and history checks always run inside the lock.
type DeclaredApplyPolicy struct {
	AllowDestructive bool
	// Recorded, when set, receives the history row once it is committed.
	Recorded *AppliedMigration
}

// ApplyDeclaredStepsInLockedTransaction applies a declared migration in one
// transaction that also takes the history table's advisory lock and re-reads
// the history inside the lock (ADR-0049, decision 4).
//
// The order inside the transaction is the order the ADR fixes: the lock
// timeout, then the lock, then the history re-read, then the destructive-operation and drift checks,
// then the statements and
// the history record, then the commit. A concurrent apply of the same database
// holds the lock until its transaction ends; this one waits up to the lock
// timeout, and inside the lock it sees the history that apply wrote.
//
// When Commit fails, reconcile the version through a new connection.
// A healthy connection in the pool says nothing about the original commit.
func ApplyDeclaredStepsInLockedTransaction(ctx context.Context, definition Definition, declarations []Definition, conn *sql.DB, dsn, expectedDatabase string, policy DeclaredApplyPolicy) error {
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

	// A direct caller must not be able to end the transaction through authored SQL.
	offending, err := DestructiveStatements(environment.ProviderPostgres, definition.ID, steps)
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("declared migration %s begin: %w", definition.ID, err)
	}
	if err := checkConnectedDatabase(ctx, tx, expectedDatabase); err != nil {
		_ = tx.Rollback()
		return err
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
	if err := checkPendingDeclaration(definition, declarations, history); err != nil {
		_ = tx.Rollback()
		return err
	}
	// The server this connection reached is recorded with the version and
	// compared with what the history recorded before. A credential whose value
	// now points at a different server is refused here instead of writing the
	// version against the wrong database.
	observedServer, err := ConnectionServerIdentity(ctx, tx)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("declared migration %s: %w", definition.ID, err)
	}
	if err := checkServerIdentity(history, observedServer); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := checkDeclaredApplyPolicy(ctx, tx, definition, declarations, history, offending, policy); err != nil {
		_ = tx.Rollback()
		return err
	}
	for i, step := range definition.Steps {
		if step.SQL == nil {
			continue
		}
		if step.Kind == StepVerify {
			// A verify step declares what it compares: an expected row count,
			// or the violation-rows form where a returned row is the failure.
			// The two run different checks; neither is inferred from the other.
			if IsViolationRowsDeclaration(step.Description) {
				if err := readVerifyViolation(ctx, tx, step.SQL.Source); err != nil {
					_ = tx.Rollback()
					return fmt.Errorf("migration %s verify step %d: %w", definition.ID, i+1, err)
				}
				continue
			}
			outcome, err := checkVerifyStep(ctx, i+1, step, environment.ProviderPostgres, func(ctx context.Context, query string) (int64, error) {
				return readVerifyCount(ctx, tx, query)
			})
			if err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("migration %s verify step %d: %w", definition.ID, i+1, err)
			}
			if !outcome.Satisfied {
				_ = tx.Rollback()
				return fmt.Errorf("migration %s verify step %d: measured %d, expected %d", definition.ID, i+1, outcome.Measured, expectedCount(step))
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, step.SQL.Source); err != nil {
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
	entry.ServerIdentity = observedServer
	if err := RecordAppliedMigration(ctx, tx, entry); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("declared migration %s: %w", definition.ID, err)
	}
	if err := tx.Commit(); err != nil {
		if refusedAtCommit(err) {
			return fmt.Errorf("declared migration %s was rolled back at commit: %w", definition.ID, err)
		}
		if err := committedOrLost(ctx, entry, dsn, expectedDatabase); err != nil {
			return err
		}
	}
	if policy.Recorded != nil {
		*policy.Recorded = entry
	}
	return nil
}

// refusedAtCommit reports that the database answered COMMIT with an error it only
// gives when it rolls back: a constraint (23), a serialization failure, a deadlock,
// or a deferred trigger's exception (P0). Any other error may come with a closed
// connection, and 40003 says the completion is unknown, so the history decides.
// The SQLSTATE is read without the driver's type: this package imports no driver.
func refusedAtCommit(err error) bool {
	var answer interface{ SQLState() string }
	if !errors.As(err, &answer) {
		return false
	}
	state := answer.SQLState()
	return strings.HasPrefix(state, "23") || strings.HasPrefix(state, "P0") || state == "40001" || state == "40P01"
}

// ErrDeclarationRefused indicates that no migration SQL was attempted.
var ErrDeclarationRefused = errors.New("declaration refused")

// Compare the target version under the lock before enforcing today's verify
// rules. Editing a released declaration to add an expectation changes its checksum.
func checkPendingDeclaration(def Definition, declarations []Definition, history HistorySnapshot) error {
	state, err := DeclaredMigrationState(def.Database, []Definition{def}, history, def.ID)
	if err != nil {
		return err
	}
	switch state.State {
	case RepoPending:
		if err := checkAppliedParents(def, declarations, history); err != nil {
			return fmt.Errorf("%w: %w", ErrDeclarationRefused, err)
		}
		if err := ValidatePostgresVerifySteps(def); err != nil {
			return fmt.Errorf("%w: %w", ErrDeclarationRefused, err)
		}
		return refuseUnreconciledHistory(def, declarations, history)
	case RepoApplied:
		if strings.TrimSpace(state.AppliedChecksum) == "" {
			return fmt.Errorf("%w: migration %s has no recorded checksum; reconcile its history before proceeding", ErrDeclarationRefused, def.ID)
		}
		return fmt.Errorf("%w: migration %s was already applied to %s at %s (checksum %s); refusing to apply it again", ErrDeclarationRefused, def.ID, def.Database, state.AppliedAt, state.AppliedChecksum)
	case RepoDiverged:
		return fmt.Errorf("%w: migration %s changed after it ran on %s (recorded checksum %s, declaration checksum %s)", ErrDeclarationRefused, def.ID, def.Database, state.AppliedChecksum, state.RepositoryChecksum)
	default:
		return fmt.Errorf("%w: migration %s has history state %s; reconcile its history before proceeding", ErrDeclarationRefused, def.ID, state.State)
	}
}

// refuseUnreconciledHistory refuses to add a version to a history that this
// Workspace cannot account for: a version it does not declare, one that changed
// after it ran, a failed one, or one without a checksum to compare (ADR-0049,
// decision 2). The named version may depend on what those versions did.
func refuseUnreconciledHistory(def Definition, declarations []Definition, history HistorySnapshot) error {
	comparison, err := CompareHistory(def.Database, declarations, history)
	if err != nil {
		return err
	}
	var found []string
	declare, reconcile := "", ""
	for _, entry := range comparison.Entries {
		reason := ""
		switch {
		case entry.State == RepoOrphanApplied:
			reason = "this Workspace does not declare it"
		case entry.State == RepoDiverged:
			reason = "its declaration changed after it ran"
		case entry.State == RepoFailed:
			reason = "it is recorded as failed"
		case entry.State == RepoApplied && strings.TrimSpace(entry.AppliedChecksum) == "":
			reason = "it is recorded without a checksum"
		default:
			continue
		}
		if entry.State == RepoOrphanApplied || entry.State == RepoDiverged {
			declare = ". Use a Workspace that declares the undeclared or changed versions as they ran, or apply to another database"
		} else {
			reconcile = ". Reconcile the history of the failed or unverifiable versions before proceeding"
		}
		found = append(found, fmt.Sprintf("%s (%s)", entry.ID, reason))
	}
	if len(found) == 0 {
		return nil
	}
	return fmt.Errorf("%w: the migration history of %s does not match this Workspace, so version %s was not applied: %s%s%s",
		ErrDeclarationRefused, def.Database, def.ID, strings.Join(found, ", "), declare, reconcile)
}

// checkAppliedParents follows only explicit dependencies. A parent's successful
// history and matching fingerprint suffice even if its old verify syntax could
// no longer be applied today. Never infer a dependency from the version name.
func checkAppliedParents(def Definition, declarations []Definition, history HistorySnapshot) error {
	if len(def.Parents) == 0 {
		return nil
	}
	comparison, err := CompareHistory(def.Database, declarations, history)
	if err != nil {
		return err
	}
	states := make(map[string]HistoryComparisonEntry)
	for _, entry := range comparison.Entries {
		states[entry.ID] = entry
	}
	parents := make(map[string][]string)
	for _, d := range declarations {
		if d.Database == def.Database {
			parents[d.ID] = d.Parents
		}
	}
	visiting := map[string]bool{def.ID: true}
	checked := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if visiting[id] {
			return fmt.Errorf("migration %s has a dependency cycle at %s", def.ID, id)
		}
		if checked[id] {
			return nil
		}
		ancestors, found := parents[id]
		if !found {
			return fmt.Errorf("migration %s requires parent %s in database %s", def.ID, id, def.Database)
		}
		state := states[id]
		if state.State != RepoApplied || state.AppliedChecksum == "" || state.AppliedChecksum != state.RepositoryChecksum {
			return fmt.Errorf("migration %s requires parent %s with successful history and a matching checksum (state %s)", def.ID, id, state.State)
		}
		visiting[id] = true
		for _, ancestor := range ancestors {
			if err := visit(ancestor); err != nil {
				return err
			}
		}
		delete(visiting, id)
		checked[id] = true
		return nil
	}
	for _, id := range def.Parents {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

// ErrCommitOutcomeUnknown means that the CLI must not report a rollback.
var ErrCommitOutcomeUnknown = errors.New("commit outcome unknown")

// Check the session that will read history and execute SQL. A pool-level
// probe could observe another session. Equal names do not identify a server.
func checkConnectedDatabase(ctx context.Context, tx *sql.Tx, expected string) error {
	if expected == "" {
		return fmt.Errorf("%w: missing database name in migration connection", ErrDeclarationRefused)
	}
	var actual string
	if err := tx.QueryRowContext(ctx, "SELECT pg_catalog.current_database()").Scan(&actual); err != nil {
		return errors.New("cannot read current_database() on migration connection")
	}
	if actual != expected {
		return fmt.Errorf("%w: current_database() differs from the configured database", ErrDeclarationRefused)
	}
	return nil
}

// Read committed gives the history query a fresh snapshot after lock acquisition,
// even when the server defaults to repeatable read. Do not expose connection
// errors here: they can contain credentials or other DSN details.
//
// The new connection may reach another server under the same database name. Only
// the row this transaction wrote shows that it committed, and only the server it
// ran on can show that it did not.
func committedOrLost(ctx context.Context, entry AppliedMigration, dsn, expectedDatabase string) error {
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
	if err := checkConnectedDatabase(ctx, tx, expectedDatabase); err != nil {
		return unknown("cannot verify history database")
	}
	if err := takeHistoryLock(ctx, tx); err != nil {
		return unknown("cannot acquire history lock")
	}
	history, err := ReadHistoryFromDatabase(ctx, tx, entry.Database)
	if err != nil {
		return unknown("cannot read history")
	}
	if slices.Contains(history.Entries, entry) {
		return nil
	}
	if slices.ContainsFunc(history.Entries, func(recorded AppliedMigration) bool { return recorded.ID == entry.ID }) {
		return unknown("the history row of this version is not the one this apply wrote")
	}
	server, err := ConnectionServerIdentity(ctx, tx)
	if err != nil || server == "" || server != entry.ServerIdentity {
		return unknown("cannot verify that the history is on the server this apply ran on")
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
