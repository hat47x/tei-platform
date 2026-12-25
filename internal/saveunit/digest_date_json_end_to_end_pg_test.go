package saveunit_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// TestTheGenericStoreDigestsADateAndJSONDetailAttribute is the end-to-end half
// the read rule needs: a detail set whose declaration includes a calendar day and
// a JSON value is digested THROUGH the generic store against real PostgreSQL.
//
// Before detaildigest.TakesExactText was shared, the store cast only a decimal,
// so a day arrived as a time.Time and a JSON value as bytes and the canonical
// form refused both: this read failed outright. The test also changes one day
// and re-reads, so the answer shows the day is actually digested rather than
// ignored (a digest that never errors could otherwise be a digest of nothing).
func TestTheGenericStoreDigestsADateAndJSONDetailAttribute(t *testing.T) {
	dsn := os.Getenv("TEI_SAVEUNIT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_SAVEUNIT_PG_DSN unset")
	}
	if os.Getenv("TEI_SAVEUNIT_PG_CONFIRM_ISOLATED") != "tei_saveunit_e2e" {
		t.Fatal("refusing to create fixture tables without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	var current string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&current); err != nil || current != "tei_saveunit_e2e" {
		t.Fatalf("isolated database check failed: actual=%q err=%v", current, err)
	}

	world := canonicalizationWorld()
	// Add the two attributes the declaration gains, as OPTIONAL so the fixture's
	// seeded rows can leave them NULL.
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			if world.Semantics[i].Data[j].ID != "school.enrollment" {
				continue
			}
			world.Semantics[i].Data[j].Attributes = append(world.Semantics[i].Data[j].Attributes,
				semantic.Attribute{ID: core.MustCanonicalID("school.enrollment.counted_on"), TypeRef: "std.date"},
				semantic.Attribute{ID: core.MustCanonicalID("school.enrollment.detail"), TypeRef: "std.json"},
			)
		}
	}
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData != "school.enrollment" {
			continue
		}
		world.Persistence[i].Columns = append(world.Persistence[i].Columns,
			persistence.ColumnMapping{Attribute: core.MustCanonicalID("school.enrollment.counted_on"), Column: "counted_on", Storage: persistence.StorageDate, Nullability: persistence.Optional},
			persistence.ColumnMapping{Attribute: core.MustCanonicalID("school.enrollment.detail"), Column: "detail", Storage: persistence.StorageJSON, Nullability: persistence.Optional},
		)
	}

	for _, statement := range []string{
		`DROP TABLE IF EXISTS public.canon_enrollments`,
		`DROP TABLE IF EXISTS public.canon_courses`,
		`CREATE TABLE public.canon_courses (course_id bigint PRIMARY KEY, course_name text)`,
		`CREATE TABLE public.canon_enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id text, status text, counted_on date, detail jsonb)`,
		`INSERT INTO public.canon_courses VALUES (1, 'Algebra I')`,
		`INSERT INTO public.canon_enrollments VALUES (11, 1, 's1', 'active', DATE '2026-11-30', '{"grade":"B"}'::jsonb)`,
		`INSERT INTO public.canon_enrollments VALUES (12, 1, 's2', 'withdrawn', NULL, NULL)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("fixture %s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.canon_enrollments`)
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.canon_courses`)
	})

	mappings := []saveunit.PostgresStoreMapping{
		{
			Mapping: world.Persistence[0],
			Key:     []saveunit.KeyPart{{Label: "course_id", Attribute: "school.course.course_id"}},
		},
		{
			Mapping: world.Persistence[1],
			Key:     []saveunit.KeyPart{{Label: "enrollment_id", Attribute: "school.enrollment.enrollment_id"}},
		},
	}
	store, err := saveunit.NewPostgresStore(db, irSemanticWorld{world: world}, mappings)
	if err != nil {
		t.Fatalf("build the generic store: %v", err)
	}
	ref := saveunit.DetailSetRef{
		Relation:  "school.course.enrollments",
		Target:    "school.enrollment",
		Parent:    "school.course",
		ParentKey: courseKey("1"),
	}

	first, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("the store could not digest a detail set with a date and a JSON attribute: %v", err)
	}
	if first == "" {
		t.Fatalf("the digest is empty")
	}

	// DateStyle is a connection setting: date::text is spelled differently on
	// an ISO connection and on a SQL, DMY one. The date is read as time.Time
	// now, so the same unchanged rows must digest the same on both.
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	dmDB, err := sql.Open("pgx", dsn+separator+"options="+url.QueryEscape("-c DateStyle=SQL,DMY"))
	if err != nil {
		t.Fatalf("open a SQL, DMY connection: %v", err)
	}
	t.Cleanup(func() { dmDB.Close() })
	dmStore, err := saveunit.NewPostgresStore(dmDB, irSemanticWorld{world: world}, mappings)
	if err != nil {
		t.Fatalf("build the store on the SQL, DMY connection: %v", err)
	}
	dmFirst, err := dmStore.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("the SQL, DMY connection could not digest the date detail set: %v", err)
	}
	if dmFirst != first {
		t.Fatalf("the same date detail set digested differently on an ISO connection (%s) and a SQL, DMY connection (%s)", first, dmFirst)
	}

	// The day is really digested: change it and the answer changes.
	if _, err := db.ExecContext(ctx, `UPDATE public.canon_enrollments SET counted_on = DATE '2026-12-01' WHERE enrollment_id = 11`); err != nil {
		t.Fatalf("change the day: %v", err)
	}
	second, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("re-read the digest: %v", err)
	}
	if first == second {
		t.Fatalf("the digest did not change when the stored day changed (%s); the day is not part of the answer", first)
	}
	dmSecond, err := dmStore.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("the SQL, DMY connection could not digest the changed day: %v", err)
	}
	if dmSecond != second {
		t.Fatalf("the changed date digested differently on the two DateStyle connections: ISO %s, SQL, DMY %s", second, dmSecond)
	}

	// The JSON value is really digested too.
	if _, err := db.ExecContext(ctx, `UPDATE public.canon_enrollments SET detail = '{"grade":"A"}'::jsonb WHERE enrollment_id = 11`); err != nil {
		t.Fatalf("change the JSON value: %v", err)
	}
	third, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("re-read the digest after changing the JSON value: %v", err)
	}
	if second == third {
		t.Fatalf("the digest did not change when the stored JSON value changed (%s); the JSON value is not part of the answer", second)
	}
	t.Logf("the store digested a detail set with a date and a JSON attribute: %s → %s → %s", first, second, third)
}
