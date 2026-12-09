package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"

	"tei/internal/standardadapter"
)

// TestConcurrentExpectedStateUpdatesSerializeOnOneRow measures what the design
// record left unmeasured: two writers racing on the SAME expected state of the
// SAME row, in real concurrent transactions against real PostgreSQL.
//
// The earlier sequential test proves the CAS logic when one writer has already
// committed. This one proves the race itself: both writers read nothing - they
// are handed identical inputs including the same expected value - and the row
// must end with exactly ONE of the two values. PostgreSQL's row lock serializes
// the two UPDATEs; the loser's WHERE clause then matches zero rows, so it must
// answer `conflict`, never overwrite.
//
// What this test does NOT claim: which writer wins is scheduling-dependent, so
// the assertion is on the outcome PAIR (exactly one updated, exactly one
// conflict) and on the final row, not on the winner's identity. Nor does it
// claim anything about isolation levels other than the adapter's own
// transaction defaults.
func TestConcurrentExpectedStateUpdatesSerializeOnOneRow(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("concurrent PostgreSQL evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public.adapter_students without the explicit disposable database confirmation")
	}

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	// One independent reader, shared by both goroutines' verification and the
	// final assertion. The adapter never uses it.
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })

	ctx := context.Background()
	if _, err := writer.ExecContext(ctx, `DROP TABLE IF EXISTS public.adapter_students`); err != nil {
		t.Fatalf("drop leftover table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.adapter_students`)
	})
	if _, err := writer.ExecContext(ctx, `CREATE TABLE public.adapter_students (
		student_id bigint PRIMARY KEY,
		full_name text NOT NULL,
		score bigint
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	adapter, err := standardadapter.New(pgTestWorld(), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}

	// Seed the row both writers will race on. Both are handed the same expected
	// value 50, which is what the seed stores.
	if _, err := writer.ExecContext(ctx,
		`INSERT INTO public.adapter_students (student_id, full_name, score) VALUES (1, 'Ada Lovelace', 50)`); err != nil {
		t.Fatalf("seed row: %v", err)
	}

	// Two concurrent writes with identical expected states but different new
	// values. The winner decides which value the row ends with.
	const writers = 2
	type attempt struct {
		value   int64
		outcome core.LocalName
		err     error
	}
	results := make([]attempt, writers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	values := [writers]int64{70, 90}
	for i := 0; i < writers; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start // both writers fire together
			res, err := adapter.Invoke(ctx, "school.student.save", map[string]any{
				"school.student.student_id":     int64(1),
				"school.student.score":          values[i],
				"expected:school.student.score": int64(50),
			})
			results[i] = attempt{value: values[i], err: err}
			if err == nil {
				results[i].outcome = res.Outcome
			}
		}()
	}
	close(start)
	wg.Wait()

	// Neither writer may end in an execution error: a lost race is the declared
	// `conflict` business answer, not a failure whose effect is unknown.
	updated, conflicted := 0, 0
	for i, res := range results {
		if res.err != nil {
			t.Fatalf("writer %d (value %d) failed as an execution error: %v", i, res.value, res.err)
		}
		switch res.outcome {
		case standardadapter.OutcomeUpdated:
			updated++
		case standardadapter.OutcomeConflict:
			conflicted++
		default:
			t.Fatalf("writer %d answered %q, want updated or conflict", i, res.outcome)
		}
	}
	if updated != 1 || conflicted != 1 {
		t.Fatalf("outcomes updated=%d conflict=%d, want exactly one of each", updated, conflicted)
	}

	// The row must end with the winner's value, and an independent connection
	// proves it reached the database.
	var score int64
	if err := reader.QueryRowContext(ctx,
		`SELECT score FROM public.adapter_students WHERE student_id = 1`).Scan(&score); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if score != 70 && score != 90 {
		t.Fatalf("score=%d, want exactly one writer's value (70 or 90)", score)
	}
}
