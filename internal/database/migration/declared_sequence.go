package migration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/environment"
)

// DeclaredSequenceResult preserves confirmed progress even if a later version
// fails or the final schema differs. Failed is empty for a final check error.
type DeclaredSequenceResult struct {
	Applied []string
	Skipped []string
	Failed  string
}

// DeclaredRun selects either the CLI's one version with its parent catalog,
// or a complete parent-first release with its final application schema.
type DeclaredRun struct {
	Declarations     []Definition
	OnlyVersion      *Definition
	Desired          physical.SchemaSnapshot
	AllowDestructive []string
	// ExclusiveBootstrap requires the caller to exclude application writers
	// for the entire run. The history lock only coordinates migrations.
	ExclusiveBootstrap bool
}

// ApplyDeclaredSequence commits each version independently with its history row.
// A single-version request reports an already applied version as a refusal.
func ApplyDeclaredSequence(ctx context.Context, db *sql.DB, dsn, expectedDatabase string, request DeclaredRun) (DeclaredSequenceResult, error) {
	var result DeclaredSequenceResult
	versions := request.Declarations
	desired := request.Desired
	var state *sequenceState
	if request.OnlyVersion != nil {
		versions = []Definition{*request.OnlyVersion}
	} else {
		if err := validateSequence(versions, desired, request.AllowDestructive); err != nil {
			return result, err
		}
		state = &sequenceState{fromEmpty: request.ExclusiveBootstrap}
	}
	for _, version := range versions {
		policy := DeclaredApplyPolicy{AllowDestructive: slices.Contains(request.AllowDestructive, version.ID), sequence: state}
		err := ApplyDeclaredStepsInLockedTransaction(ctx, version, request.Declarations, db, dsn, expectedDatabase, policy)
		var already *DeclarationAlreadyAppliedError
		switch {
		case err == nil:
			result.Applied = append(result.Applied, version.ID)
		case state != nil && errors.As(err, &already):
			result.Skipped = append(result.Skipped, version.ID)
		default:
			result.Failed = version.ID
			return result, err
		}
		if state != nil {
			state.completed++
		}
	}
	if state == nil {
		return result, nil
	}
	return result, state.verify(ctx, db, expectedDatabase, versions, desired)
}

func validateSequence(versions []Definition, desired physical.SchemaSnapshot, allowDestructive []string) error {
	if len(versions) == 0 || desired.Database == "" {
		return fmt.Errorf("a migration sequence requires versions and a target database")
	}
	seen := make(map[string]bool)
	for _, version := range versions {
		if version.Database != desired.Database || strings.TrimSpace(version.ID) == "" || seen[version.ID] {
			return fmt.Errorf("invalid or duplicate migration %q for %s", version.ID, desired.Database)
		}
		for _, parent := range version.Parents {
			if !seen[parent] {
				return fmt.Errorf("migration %s requires an earlier declaration for %s", version.ID, parent)
			}
		}
		seen[version.ID] = true
	}
	for _, id := range allowDestructive {
		if !seen[id] {
			return fmt.Errorf("unknown destructive migration %q", id)
		}
	}
	return nil
}

type sequenceState struct {
	server    string
	completed int
	fromEmpty bool
}

// Each version acquires its own lock. Reconcile the entire release again
// because another invocation may have committed between two versions.
func (s *sequenceState) check(ctx context.Context, tx *sql.Tx, versions []Definition, history HistorySnapshot, server string) error {
	if server == "" || (s.server != "" && s.server != server) {
		return fmt.Errorf("cannot confirm the migration server address and port across versions")
	}
	s.server = server
	comparison, err := CompareHistory(history.Database, versions, history)
	if err != nil {
		return err
	}
	applied := make(map[string]bool)
	for _, entry := range comparison.Entries {
		if entry.State == RepoPending {
			continue
		}
		if entry.State != RepoApplied || entry.AppliedChecksum == "" || entry.AppliedChecksum != entry.RepositoryChecksum {
			return fmt.Errorf("cannot reconcile migration %s in state %s", entry.ID, entry.State)
		}
		applied[entry.ID] = true
	}
	for _, entry := range history.Entries {
		if entry.ServerIdentity != server {
			return fmt.Errorf("cannot confirm the recorded server for migration %s", entry.ID)
		}
	}
	for i, version := range versions {
		if i < s.completed && !applied[version.ID] {
			return fmt.Errorf("migration %s disappeared from history", version.ID)
		}
		if applied[version.ID] {
			for _, parent := range version.Parents {
				if !applied[parent] {
					return fmt.Errorf("applied migration %s lacks parent %s", version.ID, parent)
				}
			}
		}
	}
	if s.completed == 0 && len(applied) == 0 {
		empty, err := emptyTargetDatabase(ctx, tx, history)
		if err != nil {
			return err
		}
		if !empty {
			return fmt.Errorf("database contains objects without migration history")
		}
	}
	// Consent can only be omitted while this invocation owns every commit.
	if len(applied) != s.completed {
		s.fromEmpty = false
	}
	return nil
}

func (s *sequenceState) verify(ctx context.Context, db *sql.DB, expectedDatabase string, versions []Definition, desired physical.SchemaSnapshot) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := checkConnectedDatabase(ctx, tx, expectedDatabase); err != nil {
		return err
	}
	if err := takeHistoryLock(ctx, tx); err != nil {
		return err
	}
	history, err := ReadHistoryFromDatabase(ctx, tx, desired.Database)
	if err != nil {
		return err
	}
	server, err := ConnectionServerIdentity(ctx, tx)
	if err != nil {
		return err
	}
	if err := s.check(ctx, tx, versions, history, server); err != nil {
		return err
	}
	provider := postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: tx}}
	actual, err := provider.Introspect(ctx, environment.DatabaseInstance{Definition: desired.Database, Provider: environment.ProviderPostgres})
	if err != nil {
		return err
	}
	diff, err := CompareApplicationSchema(desired, actual, environment.ProviderPostgres)
	if err != nil {
		return err
	}
	if len(diff.Changes) != 0 || len(diff.Undeclared) != 0 || len(diff.Unresolved) != 0 {
		return fmt.Errorf("final schema differs for %s (%d changes, %d undeclared, %d unresolved)", desired.Database, len(diff.Changes), len(diff.Undeclared), len(diff.Unresolved))
	}
	return nil
}
