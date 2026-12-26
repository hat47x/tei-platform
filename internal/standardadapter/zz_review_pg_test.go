package standardadapter_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// The enrollment also belongs to a student whose enrollments an approval
// compares. A course's collection save changes the enrollment.
func TestReviewCollectionSaveAndTheOtherHeader(t *testing.T) {
	raw := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if raw == "" {
		t.Skip("TEI_CONCURRENT_PG_DSN unset")
	}
	dsn, err := url.Parse(raw)
	if err != nil {
		t.Fatal("not a URL")
	}
	q := dsn.Query()
	q.Set("lock_timeout", "300")
	dsn.RawQuery = q.Encode()
	db, err := sql.Open("pgx", dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	drop := `DROP TABLE IF EXISTS public.enrollments, public.courses, public.rv_students`
	for _, s := range []string{drop, `CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text)`,
		`CREATE TABLE public.rv_students (student_id bigint PRIMARY KEY)`,
		`CREATE TABLE public.enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id bigint NOT NULL, status text NOT NULL)`,
		`INSERT INTO public.courses VALUES (1, 'Algebra')`, `INSERT INTO public.rv_students VALUES (500)`,
		`INSERT INTO public.enrollments VALUES (10, 1, 500, 'enrolled')`} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(drop) })

	world := collectionWorld()
	school := &world.Semantics[0]
	school.Data = append(school.Data, semantic.Data{ID: "school.student", Attributes: []semantic.Attribute{{ID: "school.student.student_id", TypeRef: "std.identifier"}},
		Relations: []semantic.Relation{{ID: "school.student.enrollments", Target: "school.enrollment", Cardinality: "many",
			Keys: []semantic.RelationKey{{SourceAttribute: "school.student.student_id", TargetAttribute: "school.enrollment.student_id"}}}}})
	school.Capabilities = append(school.Capabilities,
		semantic.Capability{ID: "school.student.approve", DetailGuard: semantic.DetailGuardDigest, Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.student"}},
		semantic.Capability{ID: "school.enrollment.save", Inputs: []semantic.Parameter{{Name: "enrollment", Type: "school.enrollment"}},
			Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.enrollment"}})
	contract := &world.Databases[0].Contracts[0]
	contract.Reads = append(contract.Reads, "school.enrollment")
	contract.Writes = append(contract.Writes, "school.enrollment.status")
	world.Persistence = append(world.Persistence, persistence.Mapping{ID: "school_core.student", Database: "school_core", SemanticData: "school.student", Table: "public.rv_students",
		PrimaryKey: []core.CanonicalID{"school.student.student_id"},
		Columns:    []persistence.ColumnMapping{{Attribute: "school.student.student_id", Column: "student_id", Storage: persistence.StorageInt64, Nullability: persistence.Required}}})

	one, err := standardadapter.New(world, db, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatal(err)
	}
	many, err := standardadapter.NewCollection(world, db, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatal(err)
	}
	many.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	ctx := context.Background()
	digest, err := many.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatal(err)
	}
	holder, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if _, err := holder.Exec(`SELECT 1 FROM public.rv_students WHERE student_id=500 FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	_, err = one.Invoke(ctx, "school.enrollment.save", map[string]any{"school.enrollment.enrollment_id": int64(10), "school.enrollment.status": "left"})
	t.Logf("RESULT the student is held, one-row write: %v", err)
	result, err := many.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(digest, []map[string]any{
		{"school.enrollment.enrollment_id": int64(10), "school.enrollment.student_id": int64(500), "school.enrollment.status": "changed"}}))
	var status string
	_ = db.QueryRow(`SELECT status FROM public.enrollments WHERE enrollment_id=10`).Scan(&status)
	t.Logf("RESULT the student is held, the course's collection save: outcome=%q err=%v stored=%s", result.Outcome, err, status)
}
