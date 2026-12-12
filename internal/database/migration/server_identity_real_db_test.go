package migration_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/syntax"
)

// The server identity recorded with a version answers "which server did this
// run against?" — a question the Workspace cannot answer, because a
// database-instance names a definition and a provider, not a host. These tests
// check the record and the refusal on a throwaway database the test creates
// and drops.

// serverIdentityDefinition parses one declaration with a schema step so the
// apply has something to run.
func serverIdentityDefinition(t *testing.T, id string) migration.Definition {
	t.Helper()
	src := `migration ` + id + ` {
    database sales_core
    recovery forward-fix
    schema sql postgres {
        CREATE TABLE IF NOT EXISTS public.server_identity_probe (` + tableColumnFor(id) + `)
    }
}`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("parse the declaration: %v", err)
	}
	return definition
}

// tableColumnFor gives each version a column of its own, so two versions can
// both run against the same table.
func tableColumnFor(id string) string {
	return `"` + strings.ReplaceAll(id, "_", "") + `" text`
}

// applyServerIdentity runs one version and returns the error it produced.
func applyServerIdentity(t *testing.T, db *sql.DB, definition migration.Definition) error {
	t.Helper()
	return migration.ApplyDeclaredStepsInLockedTransaction(
		context.Background(), definition, []migration.Definition{definition}, db, "", currentDatabaseName(t, db), migration.DeclaredApplyPolicy{})
}

// historyRows reads the entries of one logical database.
func historyRows(t *testing.T, db *sql.DB) []migration.AppliedMigration {
	t.Helper()
	history, err := migration.ReadHistoryFromDatabase(context.Background(), db, "sales_core")
	if err != nil {
		t.Fatalf("read the history: %v", err)
	}
	return history.Entries
}

// The identity the connection reached is written with the version, and a
// second version on the same database is accepted because the two records
// agree about the server.
func TestServerIdentityIsRecordedAndMatchesTheNextApply(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	first := serverIdentityDefinition(t, "20261212_201")
	if err := applyServerIdentity(t, db, first); err != nil {
		t.Fatalf("the first apply failed: %v", err)
	}
	entries := historyRows(t, db)
	if len(entries) != 1 {
		t.Fatalf("history has %d entries after one apply, want 1", len(entries))
	}
	observed, err := migration.ConnectionServerIdentity(context.Background(), db)
	if err != nil {
		t.Fatalf("read the connection's server identity: %v", err)
	}
	if observed == "" {
		t.Skip("this connection reports no server address (Unix socket), so the identity is not recorded")
	}
	if entries[0].ServerIdentity != observed {
		t.Fatalf("recorded server identity %q, the connection reports %q", entries[0].ServerIdentity, observed)
	}

	second := serverIdentityDefinition(t, "20261212_202")
	if err := applyServerIdentity(t, db, second); err != nil {
		t.Fatalf("a second version on the same server was refused: %v", err)
	}
	if len(historyRows(t, db)) != 2 {
		t.Fatalf("history does not hold both versions")
	}
}

// When the recorded server differs from the one the connection reached, the
// apply is refused and no new row is written. The test states the other
// server explicitly, the way a swapped credential value looks from the client.
func TestChangedServerIdentityIsRefused(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	if err := applyServerIdentity(t, db, serverIdentityDefinition(t, "20261212_203")); err != nil {
		t.Fatalf("the first apply failed: %v", err)
	}
	observed, err := migration.ConnectionServerIdentity(context.Background(), db)
	if err != nil {
		t.Fatalf("read the connection's server identity: %v", err)
	}
	if observed == "" {
		t.Skip("this connection reports no server address (Unix socket), so the identity is not compared")
	}
	otherServer := "10.9.9.9:5432"
	if otherServer == observed {
		t.Skip("the test's other server address equals the real one")
	}
	if _, err := db.Exec(
		`UPDATE public.`+migration.MigrationHistoryTable+` SET "server_identity" = $1 WHERE "database" = $2`,
		otherServer, "sales_core"); err != nil {
		t.Fatalf("rewrite the recorded server: %v", err)
	}

	err = applyServerIdentity(t, db, serverIdentityDefinition(t, "20261212_204"))
	if err == nil {
		t.Fatal("an apply whose server differed from the recorded one succeeded")
	}
	if !strings.Contains(err.Error(), otherServer) || !strings.Contains(err.Error(), observed) {
		t.Fatalf("the refusal does not name both servers: %v", err)
	}
	if got := len(historyRows(t, db)); got != 1 {
		t.Fatalf("history holds %d entries after the refusal, want 1", got)
	}
}

// A row written before the column existed carries no identity. It is skipped
// rather than guessed at, so upgrading the binary does not refuse a database
// whose history predates the record.
func TestUnknownServerIdentityIsNotCompared(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	if err := applyServerIdentity(t, db, serverIdentityDefinition(t, "20261212_205")); err != nil {
		t.Fatalf("the first apply failed: %v", err)
	}
	if _, err := db.Exec(
		`UPDATE public.`+migration.MigrationHistoryTable+` SET "server_identity" = '' WHERE "database" = $1`,
		"sales_core"); err != nil {
		t.Fatalf("clear the recorded server: %v", err)
	}
	if err := applyServerIdentity(t, db, serverIdentityDefinition(t, "20261212_206")); err != nil {
		t.Fatalf("a history without a recorded server refused the next apply: %v", err)
	}
}

func TestDeclaredLegacyHistoryWithoutServerColumn(t *testing.T) {
	db := historyTestDB(t)
	first := serverIdentityDefinition(t, "20261212_207")
	if err := applyServerIdentity(t, db, first); err != nil {
		t.Fatal(err)
	}
	before := historyRows(t, db)[0]
	if _, err := db.Exec("ALTER TABLE public.tei_migration_history DROP COLUMN server_identity"); err != nil {
		t.Fatal(err)
	}
	before.ServerIdentity = ""
	if rows := historyRows(t, db); len(rows) != 1 || rows[0] != before {
		t.Fatalf("legacy row changed: %+v", rows)
	}
	var skip *migration.DeclarationAlreadyAppliedError
	if err := applyServerIdentity(t, db, first); !errors.Is(err, migration.ErrDeclarationRefused) || errors.As(err, &skip) {
		t.Fatalf("unverified version must remain a refusal: %v", err)
	}
	var added bool
	if err := db.QueryRow(`SELECT EXISTS (
		SELECT FROM information_schema.columns WHERE table_schema='public'
		AND table_name='tei_migration_history' AND column_name='server_identity'
	)`).Scan(&added); err != nil || added {
		t.Fatalf("read or refusal upgraded the table: %v", err)
	}
	if err := applyServerIdentity(t, db, serverIdentityDefinition(t, "20261212_208")); err != nil {
		t.Fatal(err)
	}
	observed, err := migration.ConnectionServerIdentity(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	if rows := historyRows(t, db); len(rows) != 2 || rows[0] != before || rows[1].ServerIdentity != observed {
		t.Fatalf("unexpected rows after history upgrade: %+v", rows)
	}
}
