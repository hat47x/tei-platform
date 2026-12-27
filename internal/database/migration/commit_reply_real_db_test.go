package migration_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// Return a transport error after the real server has committed. The pool
// remains healthy, exactly the case in which Ping cannot prove rollback.
type lostReplyConnector struct {
	driver.Connector
	after func()
}

func (c lostReplyConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return lostReplyConn{conn, c.after}, nil
}

type lostReplyConn struct {
	driver.Conn
	after func()
}

func (c lostReplyConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return lostReplyTx{tx, c.after}, nil
}

type lostReplyTx struct {
	driver.Tx
	after func()
}

func (tx lostReplyTx) Commit() error {
	if err := tx.Tx.Commit(); err != nil {
		return err
	}
	tx.after()
	return errors.New("injected lost commit reply")
}

func TestDeclaredCommitReplyLost(t *testing.T) {
	for _, mode := range []string{"applied", "failed", "checksum", "locked", "reconnect", "other-database",
		"applied-separately", "not-committed", "other-server", "unidentified-server"} {
		t.Run(mode, func(t *testing.T) {
			db, dsn := historyTestDBWithDSN(t)
			config, err := pgx.ParseConfig(dsn)
			if err != nil {
				t.Fatal("invalid test connection")
			}
			committed := false
			pool := sql.OpenDB(lostReplyConnector{stdlib.GetConnector(*config), func() {
				committed = true
				switch mode {
				case "failed", "checksum":
					column := "state"
					if mode == "checksum" {
						column = "checksum"
					}
					if _, err := db.Exec("UPDATE public.tei_migration_history SET " + column + "='failed'"); err != nil {
						t.Fatal(err)
					}
				case "applied-separately":
					if _, err := db.Exec("UPDATE public.tei_migration_history SET applied_at='2026-01-01T00:00:00Z'"); err != nil {
						t.Fatal(err)
					}
				case "not-committed", "other-server", "unidentified-server":
					if _, err := db.Exec("DELETE FROM public.tei_migration_history"); err != nil {
						t.Fatal(err)
					}
				case "locked":
					blocker, err := db.Begin()
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = blocker.Rollback() })
					if _, err := blocker.Exec("SELECT pg_advisory_xact_lock($1)", migration.HistoryLockKey()); err != nil {
						t.Fatal(err)
					}
				}
			}})
			defer pool.Close()
			def := migration.Definition{
				ID:       "20261211_001",
				Database: core.MustCanonicalID("sales_core"),
				Recovery: migration.RecoveryForwardFix,
				Steps: []migration.Step{{
					Kind: migration.StepSchema,
					SQL:  &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "CREATE TABLE public.commit_receipt (id bigint)"},
				}},
			}
			if mode == "other-database" {
				_, dsn = historyTestDBWithDSN(t)
			}
			if mode == "reconnect" {
				dsn = "postgres://user:private-marker@127.0.0.1:badport/db"
			}
			if address, ok := map[string]string{"other-server": "'10.9.9.9'", "unidentified-server": "NULL"}[mode]; ok {
				// Only the new connection resolves this function before the built-in one.
				if _, err := db.Exec("CREATE SCHEMA elsewhere; CREATE FUNCTION elsewhere.inet_server_addr() RETURNS inet LANGUAGE sql AS $$ SELECT " + address + "::inet $$"); err != nil {
					t.Fatal(err)
				}
				u, err := url.Parse(dsn)
				if err != nil {
					t.Fatal("invalid test connection")
				}
				query := u.Query()
				query.Set("search_path", "elsewhere,pg_catalog,public")
				u.RawQuery = query.Encode()
				dsn = u.String()
			}
			err = migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), def, nil, pool, dsn, config.Database, migration.DeclaredApplyPolicy{})
			if !committed {
				t.Fatalf("server never committed: %v", err)
			}
			wantRows := 1
			if mode == "not-committed" || mode == "other-server" || mode == "unidentified-server" {
				wantRows = 0
			}
			var rows int
			if e := db.QueryRow("SELECT count(*) FROM public.tei_migration_history").Scan(&rows); e != nil || rows != wantRows {
				t.Fatalf("history holds %d rows, want %d: %v", rows, wantRows, e)
			}
			if mode == "applied" {
				if err != nil {
					t.Fatalf("committed version reported as failed: %v", err)
				}
			} else if mode == "not-committed" {
				if err == nil || errors.Is(err, migration.ErrCommitOutcomeUnknown) || !strings.Contains(err.Error(), "no version recorded") {
					t.Fatalf("a missing row on the same server is a failed commit: %v", err)
				}
			} else if !errors.Is(err, migration.ErrCommitOutcomeUnknown) || strings.Contains(err.Error(), "private-marker") {
				t.Fatal("unconfirmed outcome must stay unknown without leaking connection details")
			}
		})
	}
}

// A constraint checked at commit makes the database answer with an error. That is
// a rollback it reported, even with no connection target to read the history from.
func TestDeclaredCommitRefusedByDatabase(t *testing.T) {
	db, _ := historyTestDBWithDSN(t)
	def := migration.Definition{
		ID: "20261227_001", Database: core.MustCanonicalID("sales_core"), Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{
			{Kind: migration.StepSchema, SQL: &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "CREATE TABLE public.commit_refused (id bigint UNIQUE DEFERRABLE INITIALLY DEFERRED)"}},
			{Kind: migration.StepData, SQL: &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "INSERT INTO public.commit_refused VALUES (4242), (4242)"}},
		},
	}
	err := migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), def, nil, db, "", currentDatabaseName(t, db), migration.DeclaredApplyPolicy{})
	if err == nil || errors.Is(err, migration.ErrCommitOutcomeUnknown) || !strings.Contains(err.Error(), "SQLSTATE 23505") || strings.Contains(err.Error(), "4242") {
		t.Fatalf("a commit the database refused must be a rollback that names the cause and no row value: %v", err)
	}
	var unchanged bool
	if err := db.QueryRow("SELECT to_regclass('public.commit_refused') IS NULL AND to_regclass('public.tei_migration_history') IS NULL").Scan(&unchanged); err != nil || !unchanged {
		t.Fatalf("the refused commit left something behind: %v", err)
	}
}

func TestDeclaredWrongDatabase(t *testing.T) {
	actual, _ := historyTestDBWithDSN(t)
	_, expectedDSN := historyTestDBWithDSN(t)
	def := migration.Definition{
		ID: "20261211_002", Database: core.MustCanonicalID("sales_core"), Recovery: migration.RecoveryForwardFix,
		Steps: []migration.Step{{Kind: migration.StepSchema, SQL: &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "CREATE TABLE public.wrong_target(id integer)"}}},
	}
	config, err := pgx.ParseConfig(expectedDSN)
	if err != nil {
		t.Fatal("invalid expected DSN")
	}
	err = migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), def, nil, actual, expectedDSN, config.Database, migration.DeclaredApplyPolicy{})
	var changed bool
	if e := actual.QueryRow("SELECT to_regclass('public.wrong_target') IS NOT NULL OR to_regclass('public.tei_migration_history') IS NOT NULL").Scan(&changed); e != nil {
		t.Fatal(e)
	}
	if !errors.Is(err, migration.ErrDeclarationRefused) || !strings.Contains(err.Error(), "current_database") || changed {
		t.Fatalf("wrong target: refused=%v changed=%v", errors.Is(err, migration.ErrDeclarationRefused), changed)
	}
}

// Generated callers use the transaction boundary directly. Its guards must
// hold without a CLI callback.
func TestDeclaredApplyBoundaryEnforcesDriftAndConsent(t *testing.T) {
	t.Run("drift", func(t *testing.T) {
		db, dsn := historyTestDBWithDSN(t)
		definition := migration.Definition{
			ID: "20261212_602", Database: "sales_core",
			Recovery:                 migration.RecoveryForwardFix,
			BasedOnActualFingerprint: "sha256:never-observed",
			Steps: []migration.Step{{Kind: migration.StepSchema, SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres, Source: "CREATE TABLE public.drift_guard_probe (id bigint)",
			}}},
		}
		err := migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), definition, nil, db, dsn, currentDatabaseName(t, db),
			migration.DeclaredApplyPolicy{AllowDestructive: true})
		if err == nil || !strings.Contains(err.Error(), "the database changed since version") {
			t.Fatalf("the direct caller ignored the observation fingerprint: %v", err)
		}
		var unchanged bool
		if err := db.QueryRow(`SELECT to_regclass('public.drift_guard_probe') IS NULL
			AND to_regclass('public.tei_migration_history') IS NULL`).Scan(&unchanged); err != nil || !unchanged {
			t.Fatalf("drift refusal changed the database: %v", err)
		}
	})
	t.Run("destructive consent", func(t *testing.T) {
		db, dsn := historyTestDBWithDSN(t)
		if _, err := db.Exec("CREATE TABLE public.consent_guard_probe (id bigint); INSERT INTO public.consent_guard_probe VALUES (1)"); err != nil {
			t.Fatal(err)
		}
		definition := migration.Definition{
			ID: "20261212_603", Database: "sales_core", Recovery: migration.RecoveryForwardFix,
			Steps: []migration.Step{{Kind: migration.StepData, SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres, Source: "DELETE FROM public.consent_guard_probe",
			}}},
		}
		// Naming a destructive version does not stand in for based-on.
		if err := migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), definition, nil, db, dsn, currentDatabaseName(t, db),
			migration.DeclaredApplyPolicy{AllowDestructive: true}); !errors.Is(err, migration.ErrDeclarationRefused) || !strings.Contains(err.Error(), "no migration history") {
			t.Fatalf("a version without based-on ran on tables without history: %v", err)
		}
		definition = basedOnNow(t, db, definition)
		apply := func(policy migration.DeclaredApplyPolicy) error {
			return migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), definition, nil, db, dsn, currentDatabaseName(t, db), policy)
		}
		if err := apply(migration.DeclaredApplyPolicy{}); !errors.Is(err, migration.ErrDeclarationRefused) || !strings.Contains(err.Error(), "-allow-destructive "+definition.ID) {
			t.Fatalf("expected refusal before a destructive write: %v", err)
		}
		var unchanged bool
		if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM public.consent_guard_probe WHERE id=1)
			AND to_regclass('public.tei_migration_history') IS NULL`).Scan(&unchanged); err != nil || !unchanged {
			t.Fatalf("consent refusal changed data or history: %v", err)
		}
		if err := apply(migration.DeclaredApplyPolicy{AllowDestructive: true}); err != nil {
			t.Fatal(err)
		}
		var applied bool
		if err := db.QueryRow(`SELECT NOT EXISTS (SELECT 1 FROM public.consent_guard_probe)
			AND (SELECT count(*)=1 FROM public.tei_migration_history WHERE id=$1 AND state='applied')`, definition.ID).Scan(&applied); err != nil || !applied {
			t.Fatalf("the explicitly allowed version did not apply: %v", err)
		}
	})
	t.Run("existing sequence without tables", func(t *testing.T) {
		db, dsn := historyTestDBWithDSN(t)
		if _, err := db.Exec("CREATE SEQUENCE public.consent_guard_sequence"); err != nil {
			t.Fatal(err)
		}
		definition := migration.Definition{
			ID: "20261212_604", Database: "sales_core", Recovery: migration.RecoveryForwardFix,
			Steps: []migration.Step{{Kind: migration.StepSchema, SQL: &migration.SQLStep{
				Provider: environment.ProviderPostgres, Source: "DROP SEQUENCE public.consent_guard_sequence",
			}}},
		}
		err := migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), definition, nil, db, dsn, currentDatabaseName(t, db), migration.DeclaredApplyPolicy{})
		if !errors.Is(err, migration.ErrDeclarationRefused) {
			t.Fatalf("a database with a sequence requires consent: %v", err)
		}
		var preserved bool
		if err := db.QueryRow(`SELECT to_regclass('public.consent_guard_sequence') IS NOT NULL
			AND to_regclass('public.tei_migration_history') IS NULL`).Scan(&preserved); err != nil || !preserved {
			t.Fatalf("consent refusal changed the existing sequence or history: %v", err)
		}
	})

}
