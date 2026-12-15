package standardadapter_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/standardadapter"
)

// TestAnSQLiteDetailSetCanDeclareEveryStorageTheCanonicalFormSupports is the
// SQLite half of TestADetailSetCanDeclareEveryStorageTheCanonicalFormSupports.
// It is hermetic (in memory, no DSN) and needs no PostgreSQL.
//
// SQLite's own realization declares every one of these as TEXT or INTEGER, so
// this test is also what says the adapter's reading rule does not depend on a
// PostgreSQL-only spelling: the same declaration is read and saved here, on the
// other provider, through the same code path.
func TestAnSQLiteDetailSetCanDeclareEveryStorageTheCanonicalFormSupports(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/sqlite_all_storage.db"
	dsn := "file:" + path + "?_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })

	if _, err := db.ExecContext(ctx, `
		CREATE TABLE courses (course_id INTEGER PRIMARY KEY, course_name TEXT);
		CREATE TABLE all_storage_enrollments (
			enrollment_id INTEGER PRIMARY KEY,
			course_id INTEGER NOT NULL,
			student_id INTEGER NOT NULL,
			status TEXT NOT NULL,
			is_active INTEGER NOT NULL,
			counted_on TEXT NOT NULL,
			detail TEXT NOT NULL,
			score TEXT NOT NULL
		);
		INSERT INTO courses (course_id, course_name) VALUES (1, 'Algebra');
		INSERT INTO all_storage_enrollments
			VALUES (10, 1, 500, 'enrolled', 1, '2026-11-30', '{"grade":"B"}', '7.50');
	`); err != nil {
		t.Fatalf("create the SQLite fixture: %v", err)
	}

	adapter, err := standardadapter.NewCollection(allStorageCollectionWorld(), db, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the SQLite collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}

	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("a SQLite detail set declaring every accepted storage could not be digested: %v", err)
	}
	if !strings.HasPrefix(digest, "sha256:") {
		t.Fatalf("digest=%q, want a sha256 value", digest)
	}

	result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", map[string]any{
		"school.course.course_id": int64(1),
		"detail_digest":           digest,
		"school.course.enrollments": []any{map[string]any{
			"school.enrollment.enrollment_id": int64(10),
			"school.enrollment.student_id":    int64(500),
			"school.enrollment.status":        "graded",
			"school.enrollment.is_active":     false,
			"school.enrollment.counted_on":    "2026-12-01",
			"school.enrollment.detail":        `{"grade":"A"}`,
			"school.enrollment.score":         "9.5",
		}},
	})
	if err != nil {
		t.Fatalf("a SQLite detail set declaring every accepted storage could not be saved: %v", err)
	}
	if string(result.Outcome) != "saved" {
		t.Fatalf("outcome=%q, want saved", result.Outcome)
	}

	var status, day, detail, score string
	var active int64
	if err := db.QueryRowContext(ctx,
		`SELECT status, is_active, counted_on, detail, score
		 FROM all_storage_enrollments WHERE enrollment_id = 10`).
		Scan(&status, &active, &day, &detail, &score); err != nil {
		t.Fatalf("read the stored row: %v", err)
	}
	if status != "graded" || active != 0 || day != "2026-12-01" ||
		!strings.Contains(detail, `"A"`) || !strings.HasPrefix(score, "9.5") {
		t.Fatalf("stored status=%q active=%d counted_on=%q detail=%q score=%q; want graded/0/2026-12-01/\"A\"/9.5",
			status, active, day, detail, score)
	}
	t.Logf("every accepted storage round-tripped on SQLite: digest=%s", digest)
}
