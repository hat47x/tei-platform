package migration_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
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
	for _, mode := range []string{"applied", "failed", "checksum", "locked", "reconnect"} {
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
			if mode == "reconnect" {
				dsn = "postgres://user:private-marker@127.0.0.1:badport/db"
			}
			err = migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), def, pool, dsn, nil)
			if !committed {
				t.Fatalf("server never committed: %v", err)
			}
			var rows int
			if e := db.QueryRow("SELECT count(*) FROM public.tei_migration_history").Scan(&rows); e != nil || rows != 1 {
				t.Fatal("missing durable history")
			}
			if mode == "applied" {
				if err != nil {
					t.Fatalf("committed version reported as failed: %v", err)
				}
			} else if !errors.Is(err, migration.ErrCommitOutcomeUnknown) || strings.Contains(err.Error(), "private-marker") {
				t.Fatal("unconfirmed outcome must stay unknown without leaking connection details")
			}
		})
	}
}
