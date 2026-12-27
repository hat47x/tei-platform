package migration_test

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// Review only: the reconnect after a lost reply reaches a second real server.
func TestReviewTwoServers(t *testing.T) {
	for _, mode := range []string{"empty", "applied-separately"} {
		t.Run(mode, func(t *testing.T) {
			name := fmt.Sprintf("tei_two_%d", time.Now().UnixNano())
			open := func(env string) (*sql.DB, string) {
				u, err := url.Parse(os.Getenv(env))
				if err != nil {
					t.Fatal(err)
				}
				admin, _ := sql.Open("pgx", u.String())
				defer admin.Close()
				if _, err := admin.Exec(`CREATE DATABASE "` + name + `"`); err != nil {
					t.Fatal(err)
				}
				u.Path = "/" + name
				db, _ := sql.Open("pgx", u.String())
				t.Cleanup(func() { db.Close() })
				return db, u.String()
			}
			a, dsnA := open("TEI_TEST_POSTGRES_DSN")
			b, dsnB := open("TEI_REVIEW_SECOND_DSN")
			ia, _ := migration.ConnectionServerIdentity(t.Context(), a)
			ib, _ := migration.ConnectionServerIdentity(t.Context(), b)
			t.Logf("servers %s and %s", ia, ib)
			if ia == ib {
				t.Fatal("not two servers")
			}
			def := migration.Definition{ID: "20261211_001", Database: core.MustCanonicalID("sales_core"), Recovery: migration.RecoveryForwardFix,
				Steps: []migration.Step{{Kind: migration.StepSchema, SQL: &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "CREATE TABLE public.two (id bigint)"}}}}
			if mode == "applied-separately" {
				if err := migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), def, nil, b, dsnB, name, migration.DeclaredApplyPolicy{}); err != nil {
					t.Fatal(err)
				}
				time.Sleep(1100 * time.Millisecond)
			}
			config, err := pgx.ParseConfig(dsnA)
			if err != nil {
				t.Fatal(err)
			}
			pool := sql.OpenDB(lostReplyConnector{stdlib.GetConnector(*config), func() {}})
			defer pool.Close()
			err = migration.ApplyDeclaredStepsInLockedTransaction(t.Context(), def, nil, pool, dsnB, name, migration.DeclaredApplyPolicy{})
			t.Logf("result: %v", err)
			if !errors.Is(err, migration.ErrCommitOutcomeUnknown) {
				t.Fatalf("another server decided the outcome: %v", err)
			}
		})
	}
}
