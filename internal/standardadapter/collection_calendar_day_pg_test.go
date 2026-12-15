package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// TestADetailSetWithACalendarDayIsReadableAndSavable is the calendar-day arm of
// the same read-path question: a detail set whose Data declares a `date`
// column. PostgreSQL hands a date column back as a `time.Time`, while the one
// canonical form the product uses for a calendar day takes the `YYYY-MM-DD`
// text (decision section 7). If the adapter's own SELECT does not read the
// column as text, the detail set cannot be digested at all, and no save that
// guards on the digest can run.
func TestADetailSetWithACalendarDayIsReadableAndSavable(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("calendar-day detail evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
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
		DROP TABLE IF EXISTS public.dated_enrollments, public.courses;
		CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text);
		CREATE TABLE public.dated_enrollments (
			enrollment_id bigint PRIMARY KEY,
			course_id bigint NOT NULL,
			student_id bigint NOT NULL,
			status text NOT NULL,
			counted_on date NOT NULL
		);
		INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra');
		INSERT INTO public.dated_enrollments VALUES (10, 1, 500, 'enrolled', DATE '2026-11-30');
	`); err != nil {
		t.Fatalf("create the dated fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.dated_enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
	})

	world := datedCollectionWorld()
	adapter, err := standardadapter.NewCollection(world, writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}

	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("reading the digest of a detail set with a date column failed: %v", err)
	}
	if !strings.HasPrefix(digest, "sha256:") {
		t.Fatalf("digest=%q, want a sha256 value", digest)
	}

	// The same set, stated with the digest just read, replaces it: the save
	// must also be able to carry the day as text.
	result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", map[string]any{
		"school.course.course_id": int64(1),
		"detail_digest":           digest,
		"school.course.enrollments": []any{map[string]any{
			"school.enrollment.enrollment_id": int64(10),
			"school.enrollment.student_id":    int64(500),
			"school.enrollment.status":        "graded",
			"school.enrollment.counted_on":    "2026-11-30",
		}},
	})
	if err != nil {
		t.Fatalf("saving a detail set with a date column failed: %v", err)
	}
	if string(result.Outcome) != "saved" {
		t.Fatalf("outcome=%q, want saved", result.Outcome)
	}

	var day, status string
	if err := reader.QueryRowContext(ctx,
		`SELECT counted_on::text, status FROM public.dated_enrollments WHERE enrollment_id = 10`).Scan(&day, &status); err != nil {
		t.Fatalf("read the stored row: %v", err)
	}
	if day != "2026-11-30" || status != "graded" {
		t.Fatalf("stored counted_on=%q status=%q, want 2026-11-30 and graded", day, status)
	}
	t.Logf("a detail set with a calendar day was digested and saved: digest=%s", digest)
}

// datedCollectionWorld is the collection fixture with one date attribute added
// to the detail Data, so the detail set carries a calendar day.
func datedCollectionWorld() ir.World {
	world := collectionWorld()
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData != "school.enrollment" {
			continue
		}
		world.Persistence[i].Table = "dated_enrollments"
		world.Persistence[i].Columns = append(world.Persistence[i].Columns,
			persistence.ColumnMapping{Attribute: "school.enrollment.counted_on", Column: "counted_on", Storage: persistence.StorageDate, Nullability: persistence.Required})
	}
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			if world.Semantics[i].Data[j].ID != "school.enrollment" {
				continue
			}
			world.Semantics[i].Data[j].Attributes = append(world.Semantics[i].Data[j].Attributes,
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.counted_on"), TypeRef: "std.date"})
		}
	}
	return world
}
