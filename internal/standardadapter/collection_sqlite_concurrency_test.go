package standardadapter_test

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"testing"

	_ "modernc.org/sqlite"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/standardadapter"
)

// TestTwoSQLiteDigestSavesDoNotLoseAnUpdate is the SQLite half of the same
// concurrency question the PostgreSQL suite asks
// (TestConcurrentDigestSavesSerializeOnTheParentRow): two callers hold the SAME
// stored digest and each replace the set with a different row. Exactly one
// replacement may be applied; the other must NOT report success and silently
// overwrite the winner.
//
// SQLite serializes writers with its own lock rather than a row lock, so the
// loser may be answered as a database lock error instead of a conflict outcome.
// That is what this test measures: either answer is safe as long as the two
// saves do not BOTH report success with both effects applied.
func TestTwoSQLiteDigestSavesDoNotLoseAnUpdate(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/concurrent.db"
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	db.SetMaxOpenConns(4)
	t.Cleanup(func() { db.Close() })

	if _, err := db.ExecContext(ctx, `
		CREATE TABLE courses (course_id INTEGER PRIMARY KEY, course_name TEXT);
		CREATE TABLE enrollments (
			enrollment_id INTEGER PRIMARY KEY,
			course_id INTEGER NOT NULL,
			student_id INTEGER NOT NULL,
			status TEXT NOT NULL
		);
		INSERT INTO courses (course_id, course_name) VALUES (1, 'Algebra');
		INSERT INTO enrollments VALUES (10, 1, 500, 'enrolled');
	`); err != nil {
		t.Fatalf("create the fixture: %v", err)
	}

	adapter, err := standardadapter.NewCollection(collectionWorld(), db, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}

	// Both callers read the same stored digest, which is the guard they share.
	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest: %v", err)
	}

	type attempt struct {
		status  string
		outcome string
		err     error
	}
	results := make([]attempt, 2)
	var wg sync.WaitGroup
	for i, status := range []string{"graded", "withdrawn"} {
		wg.Add(1)
		go func(index int, wantStatus string) {
			defer wg.Done()
			result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(digest, []map[string]any{{
				"school.enrollment.enrollment_id": int64(10),
				"school.enrollment.student_id":    int64(500),
				"school.enrollment.status":        wantStatus,
			}}))
			results[index] = attempt{status: wantStatus, outcome: string(result.Outcome), err: err}
		}(i, status)
	}
	wg.Wait()

	saved := 0
	for _, result := range results {
		// A lock error is a refusal: it must name what went wrong, not be silent.
		if result.err != nil && strings.Contains(strings.ToLower(result.err.Error()), "lock") {
			continue
		}
		if result.outcome == "saved" {
			saved++
			continue
		}
		// Any other answer that is neither saved nor a lock refusal is unexpected.
		if result.err == nil {
			// "conflict" is also allowed: it is the digest guard refusing.
			if result.outcome != "conflict" {
				t.Logf("other answer: status=%s outcome=%q", result.status, result.outcome)
			}
		}
	}

	var stored string
	if err := db.QueryRowContext(ctx, `SELECT status FROM enrollments WHERE enrollment_id = 10`).Scan(&stored); err != nil {
		t.Fatalf("read the stored row: %v", err)
	}
	if saved > 1 {
		t.Fatalf("%d saves reported saved; a lost update is possible (stored status=%q, results=%+v)", saved, stored, results)
	}
	if stored != "graded" && stored != "withdrawn" {
		t.Fatalf("stored status=%q is neither replacement", stored)
	}
	t.Logf("concurrent SQLite digest saves: saved=%d stored=%q results=%+v", saved, stored, results)
}
