package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/standardadapter"
)

// TestASaveComposesWithTheExistingTablesOwnMechanisms applies the same
// observed business operation to an existing table that carries its OWN
// machinery the model never declares: a GENERATED ALWAYS column and an audit
// trigger on the declared columns. Neither may be broken by the save.
//
// What the independent reader checks:
//   - the generated column is computed by the DATABASE for the new row (the
//     adapter did not write it, and could not: PostgreSQL refuses a write to a
//     generated column);
//   - the database's trigger sees exactly the three row-level effects the
//     replacement means (one insert, one update of the kept row, one delete of
//     the dropped row), so a batched statement did not hide a row's effect nor
//     invent one.
//
// This is the "apply common business functions to an existing database
// without changing its structure" claim measured against the database's own
// features rather than against what the adapter reports.
func TestASaveComposesWithTheExistingTablesOwnMechanisms(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("existing-table composition evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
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

	if _, err := writer.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.enrollments, public.enrollment_audit, public.courses;
		CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text);
		CREATE TABLE public.enrollments (
			enrollment_id bigint PRIMARY KEY,
			course_id bigint NOT NULL,
			student_id bigint NOT NULL,
			status text NOT NULL,
			-- Computed by the DATABASE, never written by the model.
			search_key text GENERATED ALWAYS AS (student_id::text || ':' || status) STORED
		);
		CREATE TABLE public.enrollment_audit (event text NOT NULL, enrollment_id bigint NOT NULL);
		CREATE FUNCTION public.audit_enrollments() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF TG_OP = 'INSERT' THEN
				INSERT INTO public.enrollment_audit VALUES ('insert', NEW.enrollment_id);
			ELSIF TG_OP = 'UPDATE' THEN
				INSERT INTO public.enrollment_audit VALUES ('update', NEW.enrollment_id);
			ELSE
				INSERT INTO public.enrollment_audit VALUES ('delete', OLD.enrollment_id);
			END IF;
			RETURN NULL;
		END $$;
		CREATE TRIGGER enrollments_audit
			AFTER INSERT OR UPDATE OR DELETE ON public.enrollments
			FOR EACH ROW EXECUTE FUNCTION public.audit_enrollments();
		INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra');
	`); err != nil {
		t.Fatalf("create the existing table and its mechanisms: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TRIGGER IF EXISTS enrollments_audit ON public.enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.enrollment_audit`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
		_, _ = writer.ExecContext(context.Background(), `DROP FUNCTION IF EXISTS public.audit_enrollments()`)
	})

	adapter, err := standardadapter.NewCollection(collectionWorld(), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}

	// Seed two rows so the replacement can keep one, change it, and drop the
	// other; these seeds also put audit rows in the way, so the counts are
	// compared as a DIFFERENCE around the save.
	for _, id := range []int64{20, 21} {
		if _, err := writer.ExecContext(ctx,
			`INSERT INTO public.enrollments (enrollment_id, course_id, student_id, status) VALUES ($1, 1, $2, 'enrolled')`,
			id, id+400); err != nil {
			t.Fatalf("seed row %d: %v", id, err)
		}
	}
	auditCount := func() map[string]int {
		t.Helper()
		rows, err := reader.Query(`SELECT event || ':' || enrollment_id FROM public.enrollment_audit`)
		if err != nil {
			t.Fatalf("read the audit: %v", err)
		}
		defer rows.Close()
		out := map[string]int{}
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err != nil {
				t.Fatalf("scan audit: %v", err)
			}
			out[key]++
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("audit rows: %v", err)
		}
		return out
	}
	beforeAudit := auditCount()

	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}
	// Keep 20 (its status changes → UPDATE), drop 21 (DELETE), add 22 (INSERT).
	result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(digest, []map[string]any{
		{
			"school.enrollment.enrollment_id": int64(20),
			"school.enrollment.student_id":    int64(420),
			"school.enrollment.status":        "graded",
		},
		{
			"school.enrollment.enrollment_id": int64(22),
			"school.enrollment.student_id":    int64(422),
			"school.enrollment.status":        "enrolled",
		},
	}))
	if err != nil {
		t.Fatalf("apply the replacement: %v", err)
	}
	if string(result.Outcome) != "saved" {
		t.Fatalf("outcome=%q, want saved", result.Outcome)
	}

	// 1. The database computed the generated column for the inserted row.
	var generated string
	if err := reader.QueryRowContext(ctx,
		`SELECT search_key FROM public.enrollments WHERE enrollment_id = 22`).Scan(&generated); err != nil {
		t.Fatalf("read the generated column: %v", err)
	}
	if generated != "422:enrolled" {
		t.Fatalf("generated search_key = %q, want the database's own computation \"422:enrolled\"", generated)
	}
	// The kept row's generated column follows its new status.
	var keptGenerated string
	if err := reader.QueryRowContext(ctx,
		`SELECT search_key FROM public.enrollments WHERE enrollment_id = 20`).Scan(&keptGenerated); err != nil {
		t.Fatalf("read the kept generated column: %v", err)
	}
	if keptGenerated != "420:graded" {
		t.Fatalf("kept generated search_key = %q, want \"420:graded\"", keptGenerated)
	}

	// 2. The database's trigger saw exactly one effect per row the replacement
	//    means, and nothing else.
	afterAudit := auditCount()
	delta := map[string]int{}
	for key, count := range afterAudit {
		if diff := count - beforeAudit[key]; diff != 0 {
			delta[key] = diff
		}
	}
	want := map[string]int{"insert:22": 1, "update:20": 1, "delete:21": 1}
	if len(delta) != len(want) {
		t.Fatalf("the trigger saw %v, want exactly %v", delta, want)
	}
	for key, count := range want {
		if delta[key] != count {
			t.Fatalf("the trigger saw %v, want exactly %v", delta, want)
		}
	}

	var stored int
	if err := reader.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments`).Scan(&stored); err != nil {
		t.Fatalf("count the stored rows: %v", err)
	}
	if stored != 2 {
		t.Fatalf("stored rows=%d, want 2 (20 kept, 21 dropped, 22 added)", stored)
	}
	t.Logf("the save composed with the existing table's generated column and audit trigger: trigger saw %v", delta)
}
