package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"tei/internal/standardadapter"
)

// A raised default isolation level is refused where the write pool is opened and
// when it reconnects, and a write that meets a concurrent change answers the
// declared conflict even on a pool a Host opened itself.
func TestTheAdapterWritesAtReadCommittedWhateverTheDefault(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("concurrent PostgreSQL evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to change the default of a database without the explicit disposable database confirmation")
	}
	ctx := context.Background()
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	exec := func(statement string) {
		t.Helper()
		if _, err := admin.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	exec(`DROP TABLE IF EXISTS public.adapter_students`)
	exec(`CREATE TABLE public.adapter_students (student_id bigint PRIMARY KEY, full_name text NOT NULL, score bigint)`)
	t.Cleanup(func() {
		_, _ = admin.ExecContext(ctx, `ALTER DATABASE tei_concurrent_e2e RESET default_transaction_isolation`)
		_, _ = admin.ExecContext(ctx, `DROP TABLE IF EXISTS public.adapter_students`)
	})

	opened, err := standardadapter.OpenPostgres(ctx, dsn)
	if err != nil {
		t.Fatalf("control: the default level must open: %v", err)
	}
	t.Cleanup(func() { opened.Close() })
	for _, level := range []string{"repeatable read", "serializable"} {
		t.Run(level, func(t *testing.T) {
			exec(`ALTER DATABASE tei_concurrent_e2e SET default_transaction_isolation = '` + level + `'`)
			if pool, err := standardadapter.OpenPostgres(ctx, dsn); err == nil || !strings.Contains(err.Error(), "ENVIRONMENT_PREREQUISITE_MISMATCH") {
				if pool != nil {
					pool.Close()
				}
				t.Errorf("open under %s: %v, want ENVIRONMENT_PREREQUISITE_MISMATCH", level, err)
			}
			opened.SetMaxIdleConns(0) // the next use reconnects
			if err := opened.PingContext(ctx); err == nil || !strings.Contains(err.Error(), "ENVIRONMENT_PREREQUISITE_MISMATCH") {
				t.Errorf("reconnect under %s: %v, want ENVIRONMENT_PREREQUISITE_MISMATCH", level, err)
			}

			own, err := sql.Open("pgx", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer own.Close()
			adapter, err := standardadapter.New(pgTestWorld(), own, standardadapter.PostgresDialect(), "school_core")
			if err != nil {
				t.Fatal(err)
			}
			exec(`DELETE FROM public.adapter_students`)
			exec(`INSERT INTO public.adapter_students (student_id, full_name, score) VALUES (1, 'Ada Lovelace', 50)`)
			other, err := admin.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer other.Rollback()
			if _, err := other.ExecContext(ctx, `UPDATE public.adapter_students SET score = 60 WHERE student_id = 1`); err != nil {
				t.Fatal(err)
			}
			outcome, failed := "", error(nil)
			done := make(chan struct{})
			go func() {
				defer close(done)
				result, err := adapter.Invoke(ctx, "school.student.save", map[string]any{
					"school.student.student_id": int64(1), "school.student.score": int64(70), "expected:school.student.score": int64(50),
				})
				outcome, failed = string(result.Outcome), err
			}()
			waiting := false
			for end := time.Now().Add(10 * time.Second); !waiting && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
				if err := admin.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting); err != nil {
					t.Fatal(err)
				}
			}
			if !waiting {
				t.Error("the write never waited for the other writer")
			}
			if err := other.Commit(); err != nil {
				t.Fatal(err)
			}
			<-done
			t.Logf("RESULT default=%s: outcome=%q err=%v", level, outcome, failed)
			if failed != nil || outcome != string(standardadapter.OutcomeConflict) {
				t.Errorf("outcome=%q err=%v, want conflict", outcome, failed)
			}
		})
	}
}
