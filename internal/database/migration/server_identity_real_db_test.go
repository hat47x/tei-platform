package migration_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"tei/internal/database/migration"
	"tei/internal/database/physical"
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
	return schemaDefinition(t, id, `CREATE TABLE IF NOT EXISTS public.server_identity_probe (`+tableColumnFor(id)+`)`)
}

func schemaDefinition(t *testing.T, id, statement string) migration.Definition {
	t.Helper()
	src := `migration ` + id + ` {
    database sales_core
    recovery forward-fix
    schema sql postgres {
        ` + statement + `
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

// applyServerIdentity runs one version, declared together with the earlier ones
// the database already holds, and returns the error it produced.
func applyServerIdentity(t *testing.T, db *sql.DB, definition migration.Definition, earlier ...migration.Definition) error {
	t.Helper()
	return migration.ApplyDeclaredStepsInLockedTransaction(
		context.Background(), definition, append(earlier, definition), db, "", currentDatabaseName(t, db), migration.DeclaredApplyPolicy{})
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
	if err := applyServerIdentity(t, db, second, first); err != nil {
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
	first := serverIdentityDefinition(t, "20261212_203")
	if err := applyServerIdentity(t, db, first); err != nil {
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

	err = applyServerIdentity(t, db, serverIdentityDefinition(t, "20261212_204"), first)
	if err == nil {
		t.Fatal("an apply whose server differed from the recorded one succeeded")
	}
	if !strings.Contains(err.Error(), otherServer) || !strings.Contains(err.Error(), observed) {
		t.Fatalf("the refusal does not name both servers: %v", err)
	}
	if got := len(historyRows(t, db)); got != 1 {
		t.Fatalf("history holds %d entries after the refusal, want 1", got)
	}

	// The comparison after an apply may reach another server too. One that has not
	// received the version, or where it ran separately, is not the applied database.
	compare := func(recorded migration.AppliedMigration) error {
		_, err := migration.CompareWithModel(context.Background(), db, currentDatabaseName(t, db), "sales_core", recorded, []migration.Definition{first},
			func() (physical.SchemaSnapshot, error) {
				return physical.SchemaSnapshot{Database: "sales_core"}, nil
			})
		return err
	}
	if err := compare(historyRows(t, db)[0]); err == nil || !strings.Contains(err.Error(), "the comparison reached server "+observed) {
		t.Fatalf("the model was compared on another server: %v", err)
	}
	set := func(column, value string) {
		t.Helper()
		if _, err := db.Exec(`UPDATE public.`+migration.MigrationHistoryTable+` SET `+column+` = $1`, value); err != nil {
			t.Fatal(err)
		}
	}
	set("server_identity", observed)
	row := historyRows(t, db)[0]
	if err := compare(row); err != nil {
		t.Fatalf("the recorded server was not compared: %v", err)
	}
	missing, elsewhere := row, row
	missing.ID, elsewhere.ServerIdentity = "20261212_204", otherServer
	for _, recorded := range []migration.AppliedMigration{missing, elsewhere} {
		if err := compare(recorded); err == nil || !strings.Contains(err.Error(), "does not hold the history row") {
			t.Fatalf("a database without the row this apply wrote was compared: %v", err)
		}
	}
	set("checksum", "")
	if err := compare(historyRows(t, db)[0]); err == nil || !strings.Contains(err.Error(), first.ID+" as this apply left it") {
		t.Fatalf("a version without a checksum was compared: %v", err)
	}
}

// A history table from before the column existed is refused until its owner adds
// the column. Its rows then carry no identity, which is skipped rather than
// guessed at, and a role that may only add history can apply the next version.
func TestUnknownServerIdentityIsNotCompared(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	first := serverIdentityDefinition(t, "20261212_205")
	if err := applyServerIdentity(t, db, first); err != nil {
		t.Fatalf("the first apply failed: %v", err)
	}
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	exec(`ALTER TABLE public.tei_migration_history DROP COLUMN server_identity`)
	next := schemaDefinition(t, "20261212_206", `ALTER TABLE public.server_identity_probe ADD COLUMN added text`)
	if err := applyServerIdentity(t, db, next, first); err == nil || !strings.Contains(err.Error(), `column "server_identity" does not exist`) {
		t.Fatalf("a history table without the column was not refused for it: %v", err)
	}
	exec(`ALTER TABLE public.tei_migration_history ADD COLUMN server_identity text NOT NULL DEFAULT ''`)

	role := fmt.Sprintf("tei_history_writer_%d", time.Now().UnixNano())
	exec(`CREATE ROLE ` + role + ` LOGIN PASSWORD 'local_fixture_only'`)
	t.Cleanup(func() { db.Exec(`DROP OWNED BY ` + role + `; DROP ROLE ` + role) })
	exec(`GRANT USAGE ON SCHEMA public TO ` + role)
	exec(`ALTER TABLE public.server_identity_probe OWNER TO ` + role)
	exec(`GRANT SELECT, INSERT ON public.tei_migration_history TO ` + role)
	u, err := url.Parse(realDSN(t))
	if err != nil {
		t.Fatalf("invalid DSN: %v", err)
	}
	u.User, u.Path = url.UserPassword(role, "local_fixture_only"), "/"+currentDatabaseName(t, db)
	writer, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatalf("database connection: %v", err)
	}
	defer writer.Close()
	if err := applyServerIdentity(t, writer, next, first); err != nil {
		t.Fatalf("a history without a recorded server refused the next apply: %v", err)
	}
	if got := len(historyRows(t, db)); got != 2 {
		t.Fatalf("history holds %d entries, want 2", got)
	}
}
