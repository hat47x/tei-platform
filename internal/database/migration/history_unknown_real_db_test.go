package migration_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// HIST-01 on a real PostgreSQL: a history row whose applied state does not say
// success or failure is refused both by the read the reconcile path uses and by
// the apply boundary, which must run no SQL and leave the row as it was.
func TestHistoryRowWithUnknownStateIsRefusedOnRealPostgreSQL(t *testing.T) {
	definition := migration.Definition{
		ID: "20261216_001", Database: core.MustCanonicalID("sales_core"), Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{{Kind: migration.StepSchema, SQL: &migration.SQLStep{
			Provider: environment.ProviderPostgres, Source: "CREATE TABLE public.unknown_state_probe (id bigint)",
		}}},
	}
	checksum, err := migration.Fingerprint(definition)
	if err != nil {
		t.Fatal(err)
	}
	// The matching checksum is what made an unknown row read as applied; the
	// other ID has no declaration, which must not turn it into an orphan.
	for name, row := range map[string]struct{ id, state string }{
		"unknown":          {definition.ID, "unknown"},
		"empty":            {definition.ID, ""},
		"unrecognized":     {definition.ID, "succeeded"},
		"unknown-other-id": {"20261215_001", "unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			db, dsn := historyTestDBWithDSN(t)
			if err := ensureHistoryTableTest(t.Context(), db); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO public.tei_migration_history
				("database", "id", "state", "checksum", "tool") VALUES ($1, $2, $3, $4, 'native')`,
				"sales_core", row.id, row.state, checksum); err != nil {
				t.Fatal(err)
			}

			history, err := migration.ReadHistoryFromDatabase(t.Context(), db, definition.Database)
			if err != nil || len(history.Entries) != 1 {
				t.Fatalf("read: entries=%d err=%v", len(history.Entries), err)
			}
			got, err := migration.CompareHistory(definition.Database, []migration.Definition{definition}, history)
			if err == nil || !strings.Contains(err.Error(), "unqualified applied state") || len(got.Entries) != 0 {
				t.Fatalf("compare: result=%#v err=%v", got, err)
			}

			err = migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), definition, nil, db, dsn,
				currentDatabaseName(t, db), migration.DeclaredApplyPolicy{})
			if err == nil || !strings.Contains(err.Error(), "unqualified applied state") {
				t.Fatalf("apply: %v", err)
			}
			var untouched bool
			if err := db.QueryRow(`SELECT to_regclass('public.unknown_state_probe') IS NULL
				AND count(*) = 1 AND bool_and("state" = $1) FROM public.tei_migration_history`, row.state).Scan(&untouched); err != nil || !untouched {
				t.Fatalf("refusal changed the database: untouched=%v err=%v", untouched, err)
			}
		})
	}
}

// Row level security hides history rows without an error, which reads as
// "pending". A role it applies to is refused; owner and bypass roles still read.
func TestHistoryFilteredByRowSecurityIsUnestablishedOnRealPostgreSQL(t *testing.T) {
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	reader, owner, bypass := "tei_rls_reader_"+suffix, "tei_rls_owner_"+suffix, "tei_rls_bypass_"+suffix
	// Registered before the database so the roles are dropped after it.
	var admin *sql.DB
	t.Cleanup(func() {
		if admin != nil {
			defer admin.Close()
			if _, err := admin.Exec("DROP ROLE IF EXISTS " + reader + ", " + owner + ", " + bypass); err != nil {
				t.Errorf("drop roles: %v", err)
			}
		}
	})
	db, dsn := historyTestDBWithDSN(t)
	admin, err := sql.Open("pgx", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureHistoryTableTest(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"CREATE ROLE " + reader + " LOGIN PASSWORD 'rls-test'",
		"CREATE ROLE " + owner + " LOGIN PASSWORD 'rls-test'",
		"CREATE ROLE " + bypass + " LOGIN BYPASSRLS PASSWORD 'rls-test'",
		"ALTER TABLE public.tei_migration_history OWNER TO " + owner,
		"GRANT SELECT ON public.tei_migration_history TO " + reader + ", " + bypass,
		`INSERT INTO public.tei_migration_history ("database", "id", "state", "tool")
			VALUES ('sales_core', '20261216_001', 'applied-succeeded', 'native')`,
		"ALTER TABLE public.tei_migration_history ENABLE ROW LEVEL SECURITY",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	as := func(role string) *sql.DB {
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatal("invalid DSN")
		}
		u.User = url.UserPassword(role, "rls-test")
		conn, err := sql.Open("pgx", u.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return conn
	}
	database := core.MustCanonicalID("sales_core")
	readable := func(name string, conn *sql.DB) {
		history, err := migration.ReadHistoryFromDatabase(t.Context(), conn, database)
		if err != nil || len(history.Entries) != 1 {
			t.Fatalf("%s: entries=%d err=%v", name, len(history.Entries), err)
		}
	}
	refused := func(name string, conn *sql.DB) {
		history, err := migration.ReadHistoryFromDatabase(t.Context(), conn, database)
		if err == nil || !strings.Contains(err.Error(), "unestablished") {
			t.Fatalf("%s: entries=%d err=%v", name, len(history.Entries), err)
		}
	}
	readable("superuser", db)
	readable("owner", as(owner))
	readable("bypass", as(bypass))
	readerConn := as(reader)
	refused("reader", readerConn)

	definition := migration.Definition{
		ID: "20261216_002", Database: database, Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{{Kind: migration.StepSchema, SQL: &migration.SQLStep{
			Provider: environment.ProviderPostgres, Source: "CREATE TABLE public.rls_probe (id bigint)",
		}}},
	}
	err = migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), definition, nil, readerConn, dsn,
		currentDatabaseName(t, db), migration.DeclaredApplyPolicy{})
	if err == nil || !strings.Contains(err.Error(), "unestablished") {
		t.Fatalf("apply: %v", err)
	}

	if _, err := db.Exec("ALTER TABLE public.tei_migration_history FORCE ROW LEVEL SECURITY"); err != nil {
		t.Fatal(err)
	}
	refused("forced owner", as(owner))
}

// Row level security enabled by another session just before the rows are read
// must not turn hidden rows into pending migrations.
func TestHistoryRowSecurityEnabledBeforeTheRowReadIsRefusedOnRealPostgreSQL(t *testing.T) {
	db, dsn := historyTestDBWithDSN(t)
	if err := ensureHistoryTableTest(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	role := fmt.Sprintf("tei_rls_late_%d", time.Now().UnixNano())
	t.Cleanup(func() {
		for _, statement := range []string{"DROP OWNED BY " + role, "DROP ROLE " + role} {
			if _, err := db.Exec(statement); err != nil {
				t.Errorf("%s: %v", statement, err)
			}
		}
	})
	for _, statement := range []string{
		"CREATE ROLE " + role + " LOGIN PASSWORD 'rls-test'",
		"GRANT SELECT ON public.tei_migration_history TO " + role,
		`INSERT INTO public.tei_migration_history ("database", "id", "state", "tool")
			VALUES ('sales_core', '20261231_001', 'applied-succeeded', 'native')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid DSN")
	}
	u.User = url.UserPassword(role, "rls-test")
	reader, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	database := core.MustCanonicalID("sales_core")
	read := func() (*lateRowSecurity, migration.HistorySnapshot, error) {
		tx, err := reader.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { tx.Rollback() })
		late := &lateRowSecurity{Tx: tx}
		history, err := migration.ReadHistoryFromDatabase(t.Context(), late, database)
		return late, history, err
	}
	// A queryer that is neither a transaction nor able to begin one is refused.
	if history, err := migration.ReadHistoryFromDatabase(t.Context(), struct{ queryerOnly }{reader}, database); err == nil ||
		!strings.Contains(err.Error(), "unestablished") || len(history.Entries) != 0 {
		t.Fatalf("no transaction: entries=%d err=%v", len(history.Entries), err)
	}
	// One connection, so that a setting left behind would show up.
	reader.SetMaxOpenConns(1)
	// The same statement is prepared and cached before the policy changes.
	late, history, err := read()
	if err != nil || len(history.Entries) != 1 {
		t.Fatalf("before: entries=%d err=%v", len(history.Entries), err)
	}
	var setting string
	if err := late.Tx.QueryRow("SELECT current_setting('row_security')").Scan(&setting); err != nil || setting != "on" {
		t.Fatalf("row_security after the read: %q %v", setting, err)
	}
	late.Tx.Rollback()

	tx, err := reader.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	late = &lateRowSecurity{Tx: tx, enable: func() error {
		_, err := db.ExecContext(context.Background(), "ALTER TABLE public.tei_migration_history ENABLE ROW LEVEL SECURITY")
		return err
	}}
	history, err = migration.ReadHistoryFromDatabase(t.Context(), late, database)
	if late.enabled != nil {
		t.Fatalf("enable row level security: %v", late.enabled)
	}
	if err == nil || !strings.Contains(err.Error(), "unestablished") || len(history.Entries) != 0 {
		t.Fatalf("after: entries=%d err=%v", len(history.Entries), err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := reader.QueryRow("SELECT current_setting('row_security')").Scan(&setting); err != nil || setting != "on" {
		t.Fatalf("row_security after rollback: %q %v", setting, err)
	}
}

type queryerOnly interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type lateRowSecurity struct {
	*sql.Tx
	enable  func() error
	enabled error
}

func (l *lateRowSecurity) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if l.enable != nil && strings.Contains(query, "ORDER BY") {
		l.enabled = l.enable()
	}
	return l.Tx.QueryContext(ctx, query, args...)
}
