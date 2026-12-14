package standardadapter_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"os"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"

	"tei/internal/standardadapter"
)

// countingConnector opens the real PostgreSQL connection and counts the
// statements the adapter sends through database/sql. The count is the point:
// the batching claim is "one statement for the removals and one for the new
// rows", and a test that only checks the final rows cannot tell a batched write
// from a per-row loop that happens to end in the same state.
type countingConnector struct {
	dsn     string
	execs   *atomic.Int64
	queries *atomic.Int64
}

func (c countingConnector) Connect(context.Context) (driver.Conn, error) {
	conn, err := (&stdlib.Driver{}).Open(c.dsn)
	if err != nil {
		return nil, err
	}
	return countingConn{inner: conn, execs: c.execs, queries: c.queries}, nil
}

func (c countingConnector) Driver() driver.Driver {
	return countingDriver{dsn: c.dsn, execs: c.execs, queries: c.queries}
}

type countingDriver struct {
	dsn     string
	execs   *atomic.Int64
	queries *atomic.Int64
}

func (d countingDriver) Open(dsn string) (driver.Conn, error) {
	return countingConnector{d.dsn, d.execs, d.queries}.Connect(context.Background())
}

type countingConn struct {
	inner   driver.Conn
	execs   *atomic.Int64
	queries *atomic.Int64
}

func (c countingConn) Prepare(query string) (driver.Stmt, error) { return c.inner.Prepare(query) }
func (c countingConn) Close() error                              { return c.inner.Close() }
func (c countingConn) Begin() (driver.Tx, error)                 { return c.inner.Begin() }

func (c countingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if beginner, ok := c.inner.(driver.ConnBeginTx); ok {
		return beginner.BeginTx(ctx, opts)
	}
	return c.inner.Begin()
}

func (c countingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.execs.Add(1)
	if execer, ok := c.inner.(driver.ExecerContext); ok {
		return execer.ExecContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func (c countingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.queries.Add(1)
	if queryer, ok := c.inner.(driver.QueryerContext); ok {
		return queryer.QueryContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

// TestTheBatchedWriteSendsOneInsertAndOneDeletePerChunk measures the statements
// the replacement actually sends: a set of three stored rows replaced by one
// new row must issue exactly one DELETE (the removals batched) and one INSERT,
// not three of each. The final state is asserted too, so a batching that also
// dropped the wrong rows cannot pass.
func TestTheBatchedWriteSendsOneInsertAndOneDeletePerChunk(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("concurrent PostgreSQL evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public collection tables without the explicit disposable database confirmation")
	}

	var execs, queries atomic.Int64
	db := sql.OpenDB(countingConnector{dsn: dsn, execs: &execs, queries: &queries})
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	for _, statement := range []string{
		`DROP TABLE IF EXISTS public.enrollments`,
		`DROP TABLE IF EXISTS public.courses`,
		`CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text)`,
		`CREATE TABLE public.enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id bigint NOT NULL, status text NOT NULL)`,
		`INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra')`,
		`INSERT INTO public.enrollments (enrollment_id, course_id, student_id, status) VALUES
			(10, 1, 500, 'enrolled'), (11, 1, 501, 'enrolled'), (12, 1, 502, 'enrolled')`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.enrollments`)
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
	})

	adapter, err := standardadapter.NewCollection(collectionWorld(), db, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}

	beforeExecs, beforeQueries := execs.Load(), queries.Load()
	// One new key, three stored keys gone.
	result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(digest, []map[string]any{{
		"school.enrollment.enrollment_id": int64(20),
		"school.enrollment.student_id":    int64(510),
		"school.enrollment.status":        "graded",
	}}))
	if err != nil {
		t.Fatalf("apply the replacement: %v", err)
	}
	if string(result.Outcome) != "saved" {
		t.Fatalf("outcome=%q, want saved", result.Outcome)
	}
	execsDelta := execs.Load() - beforeExecs
	queriesDelta := queries.Load() - beforeQueries

	// lock (query) + digest read (query) + one DELETE + one INSERT.
	if execsDelta != 2 {
		t.Fatalf("the replacement sent %d write statements, want 2 (one DELETE, one INSERT)", execsDelta)
	}
	if queriesDelta != 2 {
		t.Fatalf("the replacement sent %d read statements, want 2 (lock and stored set)", queriesDelta)
	}

	var stored int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments WHERE course_id = 1`).Scan(&stored); err != nil {
		t.Fatalf("count stored rows: %v", err)
	}
	if stored != 1 {
		t.Fatalf("stored rows=%d, want 1 (three removed, one inserted)", stored)
	}
	t.Logf("three removed and one inserted: %d write statements, %d read statements", execsDelta, queriesDelta)

	// An empty replacement removes the set in ONE statement and writes nothing
	// else (#1129). The digest of the current set is stated, so this is a
	// legitimate empty save, not a refused input.
	currentDigest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest before the empty replacement: %v", err)
	}
	beforeExecs, beforeQueries = execs.Load(), queries.Load()
	empty, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(currentDigest, nil))
	if err != nil {
		t.Fatalf("apply the empty replacement: %v", err)
	}
	if string(empty.Outcome) != "saved" {
		t.Fatalf("empty outcome=%q, want saved", empty.Outcome)
	}
	execsDelta = execs.Load() - beforeExecs
	queriesDelta = queries.Load() - beforeQueries
	if execsDelta != 1 {
		t.Fatalf("the empty replacement sent %d write statements, want 1 (one DELETE)", execsDelta)
	}
	if queriesDelta != 2 {
		t.Fatalf("the empty replacement sent %d read statements, want 2 (lock and stored set)", queriesDelta)
	}
	if stored := countRows(t, db, ctx); stored != 0 {
		t.Fatalf("stored rows=%d after the empty replacement, want 0", stored)
	}
	t.Logf("three removed by an empty replacement: %d write statements, %d read statements", execsDelta, queriesDelta)

	// A replacement that only adds rows writes them in ONE statement: the
	// multi-row INSERT is what the batching buys for the insert side.
	emptyDigest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the empty-set digest: %v", err)
	}
	threeNew := []map[string]any{
		{"school.enrollment.enrollment_id": int64(30), "school.enrollment.student_id": int64(520), "school.enrollment.status": "enrolled"},
		{"school.enrollment.enrollment_id": int64(31), "school.enrollment.student_id": int64(521), "school.enrollment.status": "enrolled"},
		{"school.enrollment.enrollment_id": int64(32), "school.enrollment.student_id": int64(522), "school.enrollment.status": "graded"},
	}
	beforeExecs, beforeQueries = execs.Load(), queries.Load()
	added, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(emptyDigest, threeNew))
	if err != nil {
		t.Fatalf("apply the insert-only replacement: %v", err)
	}
	if string(added.Outcome) != "saved" {
		t.Fatalf("insert-only outcome=%q, want saved", added.Outcome)
	}
	execsDelta = execs.Load() - beforeExecs
	queriesDelta = queries.Load() - beforeQueries
	if execsDelta != 1 {
		t.Fatalf("the insert-only replacement sent %d write statements, want 1 (one multi-row INSERT)", execsDelta)
	}
	if queriesDelta != 2 {
		t.Fatalf("the insert-only replacement sent %d read statements, want 2", queriesDelta)
	}
	if stored := countRows(t, db, ctx); stored != 3 {
		t.Fatalf("stored rows=%d after the insert-only replacement, want 3", stored)
	}
	t.Logf("three inserted at once: %d write statements, %d read statements", execsDelta, queriesDelta)
}

// countRows counts the detail rows of parent 1 through the same pool the
// adapter wrote with, so the measure and the state come from one connection
// configuration.
func countRows(t *testing.T, db *sql.DB, ctx context.Context) int {
	t.Helper()
	var stored int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments WHERE course_id = 1`).Scan(&stored); err != nil {
		t.Fatalf("count stored rows: %v", err)
	}
	return stored
}
