package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/standardadapter"
)

// TestASaveLeavesColumnsTheModelDoesNotDeclareUntouched applies the observed
// business operation to a table that already exists and that has columns the
// model does not declare. That is the shape of applying common business
// functions to an existing database without changing its structure: TEI names
// only the columns it declares, so the others must keep their own values.
//
// The independent reader compares against the values this test wrote, not
// against what the adapter reports:
//   - a new row takes the database's DEFAULT for the undeclared columns (the
//     INSERT does not name them);
//   - a row that is kept across a replacement keeps the value it already had,
//     which is what an UPDATE that names only declared columns must do;
//   - a NOT NULL column without a default is the DECLARED LIMIT: inserting a
//     row into such a table cannot work without stating that column, and the
//     adapter does not try to.
func TestASaveLeavesColumnsTheModelDoesNotDeclareUntouched(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("existing-table save evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public collection tables without the explicit disposable database confirmation")
	}

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	ctx := context.Background()

	// An EXISTING table: two of its columns are not declared by the model.
	if _, err := writer.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.enrollments, public.courses;
		CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text);
		CREATE TABLE public.enrollments (
			enrollment_id bigint PRIMARY KEY,
			course_id bigint NOT NULL,
			student_id bigint NOT NULL,
			status text NOT NULL,
			-- Undeclared by the model, with a default: a new row takes it.
			legacy_note text DEFAULT 'kept',
			-- Undeclared by the model, NOT NULL with a default: a new row takes it.
			legacy_flag integer NOT NULL DEFAULT 7
		);
		INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra');
	`); err != nil {
		t.Fatalf("create the existing table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
	})

	adapter, err := standardadapter.NewCollection(collectionWorld(), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	emptyDigest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the empty digest: %v", err)
	}

	// A first save inserts a row into the existing table.
	first, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(emptyDigest, []map[string]any{{
		"school.enrollment.enrollment_id": int64(10),
		"school.enrollment.student_id":    int64(500),
		"school.enrollment.status":        "enrolled",
	}}))
	if err != nil {
		t.Fatalf("save into the existing table: %v", err)
	}
	if string(first.Outcome) != "saved" {
		t.Fatalf("first outcome=%q, want saved", first.Outcome)
	}
	var note, flag string
	if err := reader.QueryRowContext(ctx,
		`SELECT legacy_note, legacy_flag::text FROM public.enrollments WHERE enrollment_id = 10`).Scan(&note, &flag); err != nil {
		t.Fatalf("read the undeclared columns of the new row: %v", err)
	}
	if note != "kept" || flag != "7" {
		t.Fatalf("the new row took legacy_note=%q legacy_flag=%q, want the database defaults 'kept' and '7'", note, flag)
	}

	// Give the stored row a NON-default value in an undeclared column, then
	// replace the set while keeping that row: the value must survive.
	if _, err := writer.ExecContext(ctx, `UPDATE public.enrollments SET legacy_note = 'mine' WHERE enrollment_id = 10`); err != nil {
		t.Fatalf("set a non-default value: %v", err)
	}
	storedDigest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest after the first save: %v", err)
	}
	kept, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(storedDigest, []map[string]any{{
		"school.enrollment.enrollment_id": int64(10),
		"school.enrollment.student_id":    int64(500),
		"school.enrollment.status":        "graded",
	}}))
	if err != nil {
		t.Fatalf("replace the set keeping the row: %v", err)
	}
	if string(kept.Outcome) != "saved" {
		t.Fatalf("kept outcome=%q, want saved", kept.Outcome)
	}
	if err := reader.QueryRowContext(ctx,
		`SELECT legacy_note, status FROM public.enrollments WHERE enrollment_id = 10`).Scan(&note, &flag); err != nil {
		t.Fatalf("read the kept row: %v", err)
	}
	if note != "mine" {
		t.Fatalf("the kept row's undeclared column became %q, want the value it already had ('mine'): an UPDATE that names only declared columns must not reset it", note)
	}
	if flag != "graded" {
		t.Fatalf("the declared column status=%q, want graded (the declared update did not apply)", flag)
	}

	// The declared limit: an existing table whose undeclared column is NOT NULL
	// WITHOUT a default cannot take an inserted row, because the INSERT names
	// only the declared columns. The database refuses it and the save fails
	// rather than inventing a value.
	if _, err := writer.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.enrollments;
		CREATE TABLE public.enrollments (
			enrollment_id bigint PRIMARY KEY,
			course_id bigint NOT NULL,
			student_id bigint NOT NULL,
			status text NOT NULL,
			legacy_must text NOT NULL
		);
	`); err != nil {
		t.Fatalf("create the refusing table: %v", err)
	}
	emptyDigest, err = adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest of the refusing table: %v", err)
	}
	refused, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(emptyDigest, []map[string]any{{
		"school.enrollment.enrollment_id": int64(11),
		"school.enrollment.student_id":    int64(501),
		"school.enrollment.status":        "enrolled",
	}}))
	if err == nil {
		t.Fatalf("a save into a table with an undeclared NOT NULL column was accepted: %+v", refused)
	}
	var stored int
	if err := reader.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments`).Scan(&stored); err != nil {
		t.Fatalf("count after the refusal: %v", err)
	}
	if stored != 0 {
		t.Fatalf("a refused save left %d rows; the transaction must leave nothing", stored)
	}
	t.Logf("declared columns only: undeclared columns keep their values and defaults; an undeclared NOT NULL column without a default is refused by the database and nothing is stored")
}
