package migration_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database/migration"
)

// Row level security is switched on by another connection between the check and
// the row read.
type racingQueryer struct {
	*sql.Tx
	change func() error
	got    error
}

func (r *racingQueryer) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.Contains(query, "ORDER BY") {
		r.got = r.change()
	}
	return r.Tx.QueryContext(ctx, query, args...)
}

func TestReviewHistoryRace(t *testing.T) {
	db, dsn := historyTestDBWithDSN(t)
	if err := ensureHistoryTableTest(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	role := fmt.Sprintf("tei_race_%d", time.Now().UnixNano())
	for _, q := range []string{
		"CREATE ROLE " + role + " LOGIN PASSWORD 'race'",
		"GRANT SELECT ON public.tei_migration_history TO " + role,
		`INSERT INTO public.tei_migration_history ("database","id","state","tool") VALUES ('sales_core','20261231_001','applied-succeeded','native'),('sales_core','20261231_002','applied-succeeded','native')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(role, "race")
	reader, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	database := core.MustCanonicalID("sales_core")
	plain, err := migration.ReadHistoryFromDatabase(t.Context(), reader, database)
	t.Logf("SAYS undisturbed read by a SELECT-only role | entries=%d err=%v", len(plain.Entries), err)
	for _, iso := range []sql.IsolationLevel{sql.LevelReadCommitted, sql.LevelRepeatableRead} {
		if _, err := db.Exec("ALTER TABLE public.tei_migration_history DISABLE ROW LEVEL SECURITY"); err != nil {
			t.Fatal(err)
		}
		tx, err := reader.BeginTx(t.Context(), &sql.TxOptions{Isolation: iso, ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		q := &racingQueryer{Tx: tx, change: func() error {
			c, err := db.Conn(context.Background())
			if err != nil {
				return err
			}
			defer c.Close()
			if _, err := c.ExecContext(context.Background(), "SET lock_timeout='2s'"); err != nil {
				return err
			}
			_, err = c.ExecContext(context.Background(), "ALTER TABLE public.tei_migration_history ENABLE ROW LEVEL SECURITY")
			c.ExecContext(context.Background(), "RESET lock_timeout")
			return err
		}}
		got, err := migration.ReadHistoryFromDatabase(t.Context(), q, database)
		t.Logf("SAYS %s | entries=%d err=%v | other connection=%v", iso, len(got.Entries), err, q.got)
		tx.Rollback()
	}
	db.Exec("REVOKE ALL ON public.tei_migration_history FROM " + role)
	db.Exec("DROP ROLE " + role)
}
