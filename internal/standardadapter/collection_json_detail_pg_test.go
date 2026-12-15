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

// TestADetailSetWithADeclaredJSONIsReadableAndSavable is the JSON arm of the same
// question the calendar-day test asks: does the adapter's own SELECT hand a
// declared column over in the shape the one canonical form takes?
//
// A `jsonb` column reaches database/sql as bytes, while the canonical form for
// StorageJSON takes text. If the adapter reads the raw column, a detail set
// that declares a JSON attribute cannot be digested, and no digest-guarded save
// of such a set can run.
func TestADetailSetWithADeclaredJSONIsReadableAndSavable(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("declared JSON detail evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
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
		DROP TABLE IF EXISTS public.json_enrollments, public.courses;
		CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text);
		CREATE TABLE public.json_enrollments (
			enrollment_id bigint PRIMARY KEY,
			course_id bigint NOT NULL,
			student_id bigint NOT NULL,
			status text NOT NULL,
			detail jsonb NOT NULL
		);
		INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra');
		INSERT INTO public.json_enrollments VALUES (10, 1, 500, 'enrolled', '{"grade":"B"}');
	`); err != nil {
		t.Fatalf("create the JSON fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.json_enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
	})

	world := jsonCollectionWorld()
	adapter, err := standardadapter.NewCollection(world, writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}

	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("reading the digest of a detail set with a declared JSON attribute failed: %v", err)
	}
	if !strings.HasPrefix(digest, "sha256:") {
		t.Fatalf("digest=%q, want a sha256 value", digest)
	}

	// The write side of the same question: the caller states the JSON value as
	// text and the row is written and read back. A read-only fix would leave the
	// save half of the operation unmeasured.
	result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", map[string]any{
		"school.course.course_id": int64(1),
		"detail_digest":           digest,
		"school.course.enrollments": []any{map[string]any{
			"school.enrollment.enrollment_id": int64(10),
			"school.enrollment.student_id":    int64(500),
			"school.enrollment.status":        "graded",
			"school.enrollment.detail":        `{"grade":"A"}`,
		}},
	})
	if err != nil {
		t.Fatalf("saving a detail set with a declared JSON attribute failed: %v", err)
	}
	if string(result.Outcome) != "saved" {
		t.Fatalf("outcome=%q, want saved", result.Outcome)
	}
	var storedDetail, storedStatus string
	if err := reader.QueryRowContext(ctx,
		`SELECT detail::text, status FROM public.json_enrollments WHERE enrollment_id = 10`).Scan(&storedDetail, &storedStatus); err != nil {
		t.Fatalf("read the stored row: %v", err)
	}
	if !strings.Contains(storedDetail, `"A"`) || storedStatus != "graded" {
		t.Fatalf("stored detail=%q status=%q, want the stated JSON and graded", storedDetail, storedStatus)
	}
	t.Logf("a detail set with a declared JSON attribute was digested and saved: %s", digest)
}

// jsonCollectionWorld is the collection fixture with one JSON attribute added
// to the detail Data.
func jsonCollectionWorld() ir.World {
	world := collectionWorld()
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData != "school.enrollment" {
			continue
		}
		world.Persistence[i].Table = "json_enrollments"
		world.Persistence[i].Columns = append(world.Persistence[i].Columns,
			persistence.ColumnMapping{Attribute: "school.enrollment.detail", Column: "detail", Storage: persistence.StorageJSON, Nullability: persistence.Required})
	}
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			if world.Semantics[i].Data[j].ID != "school.enrollment" {
				continue
			}
			world.Semantics[i].Data[j].Attributes = append(world.Semantics[i].Data[j].Attributes,
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.detail"), TypeRef: "std.json"})
		}
	}
	return world
}
