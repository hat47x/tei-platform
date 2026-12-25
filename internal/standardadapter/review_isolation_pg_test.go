package standardadapter_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/standardadapter"
)

// Verification only: a colleague adds a line while this save waits for the parent.
func TestReviewCollectionSaveUnderARaisedDefaultIsolation(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Fatal("TEI_CONCURRENT_PG_DSN unset")
	}
	ctx := context.Background()
	line := func(id, student int64) map[string]any {
		return map[string]any{"school.enrollment.enrollment_id": id, "school.enrollment.student_id": student, "school.enrollment.status": "enrolled"}
	}
	for _, level := range []string{"read committed", "repeatable read", "serializable"} {
		t.Run(level, func(t *testing.T) {
			open := func(d string) *sql.DB {
				db, err := sql.Open("pgx", d)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { db.Close() })
				return db
			}
			other := open(dsn)
			app := open(dsn + "&application_name=review-app&default_transaction_isolation=" + map[string]string{"read committed": "read%20committed", "repeatable read": "repeatable%20read", "serializable": "serializable"}[level])
			for _, s := range []string{
				`DROP TABLE IF EXISTS public.enrollments`, `DROP TABLE IF EXISTS public.courses`,
				`CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text)`,
				`CREATE TABLE public.enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL REFERENCES public.courses, student_id bigint NOT NULL, status text NOT NULL)`,
				`INSERT INTO public.courses VALUES (1, 'Algebra')`,
				`INSERT INTO public.enrollments VALUES (10, 1, 500, 'enrolled')`,
			} {
				if _, err := other.ExecContext(ctx, s); err != nil {
					t.Fatal(err)
				}
			}
			adapter, err := standardadapter.NewCollection(collectionWorld(), app, standardadapter.PostgresDialect(), "school_core")
			if err != nil {
				t.Fatal(err)
			}
			adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
			digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
			if err != nil {
				t.Fatal(err)
			}
			tx, err := other.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			var one int
			if err := tx.QueryRow(`select 1 from public.courses where course_id=1 for update`).Scan(&one); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`insert into public.enrollments values (11, 1, 501, 'enrolled')`); err != nil {
				t.Fatal(err)
			}
			answer := make(chan string, 1)
			go func() {
				result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(digest, []map[string]any{line(10, 500), line(12, 502)}))
				answer <- fmt.Sprintf("outcome=%q err=%v", result.Outcome, err)
			}()
			blocked := false
			for i := 0; i < 100 && !blocked; i++ {
				time.Sleep(50 * time.Millisecond)
				if err := other.QueryRow(`select exists(select 1 from pg_stat_activity where application_name='review-app' and wait_event_type='Lock')`).Scan(&blocked); err != nil {
					t.Fatal(err)
				}
			}
			if !blocked {
				t.Fatal("the save did not wait for the parent")
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			got := <-answer
			var rows string
			if err := other.QueryRow(`select string_agg(enrollment_id::text, ',' order by enrollment_id) from public.enrollments`).Scan(&rows); err != nil {
				t.Fatal(err)
			}
			t.Logf("MEASURED default=%s: %s rows=%s", level, got, rows)
			if got != `outcome="conflict" err=<nil>` || rows != "10,11" {
				t.Errorf("the save went on although the set had changed")
			}
		})
	}
}
