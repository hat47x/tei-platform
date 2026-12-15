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

// TestADetailSetCanDeclareEveryStorageTheCanonicalFormSupports closes the
// question the calendar-day and JSON tests each asked for one storage: does the
// adapter's own SELECT hand EVERY declared storage over in the shape the one
// canonical form takes?
//
// The set declares one attribute per storage the canonical form supports:
// Int64, Varchar, Boolean, Date, JSON and Decimal. StorageDateTimeTZ is absent
// on purpose: PostgreSQL renders a moment as text in the SESSION's timezone, so
// a digest over that text would depend on the session, and the canonical form
// refuses it as a declared limit (see readsAsText). Excluding it here is what
// makes the claim exact: every storage the canonical form ACCEPTS is readable
// and writable against a real PostgreSQL table.
func TestADetailSetCanDeclareEveryStorageTheCanonicalFormSupports(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("all-storage detail evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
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
		DROP TABLE IF EXISTS public.all_storage_enrollments, public.courses;
		CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text);
		CREATE TABLE public.all_storage_enrollments (
			enrollment_id bigint PRIMARY KEY,
			course_id bigint NOT NULL,
			student_id bigint NOT NULL,
			status text NOT NULL,
			is_active boolean NOT NULL,
			counted_on date NOT NULL,
			detail jsonb NOT NULL,
			score numeric(12,2) NOT NULL
		);
		INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra');
		INSERT INTO public.all_storage_enrollments
			VALUES (10, 1, 500, 'enrolled', true, DATE '2026-11-30', '{"grade":"B"}', 7.50);
	`); err != nil {
		t.Fatalf("create the all-storage fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.all_storage_enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
	})

	world := allStorageCollectionWorld()
	adapter, err := standardadapter.NewCollection(world, writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}

	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("a detail set declaring every storage the canonical form accepts could not be digested: %v", err)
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
		t.Fatalf("a detail set declaring every accepted storage could not be saved: %v", err)
	}
	if string(result.Outcome) != "saved" {
		t.Fatalf("outcome=%q, want saved", result.Outcome)
	}

	var status, day, detail, score string
	var active bool
	if err := reader.QueryRowContext(ctx,
		`SELECT status, is_active, counted_on::text, detail::text, score::text
		 FROM public.all_storage_enrollments WHERE enrollment_id = 10`).
		Scan(&status, &active, &day, &detail, &score); err != nil {
		t.Fatalf("read the stored row: %v", err)
	}
	if status != "graded" || active != false || day != "2026-12-01" ||
		!strings.Contains(detail, `"A"`) || !strings.HasPrefix(score, "9.5") {
		t.Fatalf("stored status=%q active=%v counted_on=%q detail=%q score=%q; want graded/false/2026-12-01/\"A\"/9.5",
			status, active, day, detail, score)
	}
	t.Logf("every accepted storage round-tripped: digest=%s", digest)
}

// allStorageCollectionWorld is the collection fixture with one attribute per
// storage the canonical form accepts added to the detail Data.
func allStorageCollectionWorld() ir.World {
	world := collectionWorld()
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData != "school.enrollment" {
			continue
		}
		world.Persistence[i].Table = "all_storage_enrollments"
		world.Persistence[i].Columns = append(world.Persistence[i].Columns,
			persistence.ColumnMapping{Attribute: "school.enrollment.is_active", Column: "is_active", Storage: persistence.StorageBoolean, Nullability: persistence.Required},
			persistence.ColumnMapping{Attribute: "school.enrollment.counted_on", Column: "counted_on", Storage: persistence.StorageDate, Nullability: persistence.Required},
			persistence.ColumnMapping{Attribute: "school.enrollment.detail", Column: "detail", Storage: persistence.StorageJSON, Nullability: persistence.Required},
			persistence.ColumnMapping{Attribute: "school.enrollment.score", Column: "score", Storage: persistence.StorageDecimal, Nullability: persistence.Required},
		)
	}
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			if world.Semantics[i].Data[j].ID != "school.enrollment" {
				continue
			}
			world.Semantics[i].Data[j].Attributes = append(world.Semantics[i].Data[j].Attributes,
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.is_active"), TypeRef: "std.boolean"},
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.counted_on"), TypeRef: "std.date"},
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.detail"), TypeRef: "std.json"},
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.score"), TypeRef: "std.decimal"},
			)
		}
	}
	return world
}
