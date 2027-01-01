package mdpverify

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// This is the fourth route for the same complex case: one header (course) with N
// detail rows (enrollments) saved in one transaction.
//
// case5_collection.go is the handwritten route. It is roughly thirteen
// kilobytes of per-case SQL: it resolves every column by name, builds the
// compare-and-swap statement, scopes the delete to the header, and inserts each
// row. Every one of those facts is already declared — the persistence mapping
// names the table and columns, the semantic relation names the parent/child key
// correspondence, and the candidate key names the business identity. The route
// below reads those declarations and writes nothing case-specific:
//
//	store, err := saveunit.NewPostgresStore(db, world, mappingsFromWorld(world))
//	saver := saveunit.NewSaver(saveunit.WithStore(store), saveunit.WithUnitOfWork(store.UnitOfWork()))
//	_, err = saver.Save(ctx, unit)
//
// That is the whole application-side code for the save. The unit still states
// the business intent (which header, which fields, which rows), because that is
// what a caller knows and the model does not; it states no SQL, no table name,
// no column name and no key layout.
//
// What this test does NOT claim: the generic route derives no detail-set digest
// and no operation identity, so it is weaker than the handwritten route's
// declared guard. The test says so below instead of letting the happy path imply
// parity.
func TestCollectionSaveThroughTheGenericSaveUnitStore(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)

	world, _ := loadWorld(t)
	ensureTables(t, writer, world)
	seedCoursesAndEnrollments(t, writer)

	// The store's mapping input is derived from the workspace, not written here.
	store, err := saveunit.NewPostgresStore(writer, semanticWorldOf(world), mappingsFromWorld(t, world))
	if err != nil {
		t.Fatalf("build the PostgreSQL save store from the workspace: %v", err)
	}
	saver := saveunit.NewSaver(
		saveunit.WithStore(store),
		saveunit.WithUnitOfWork(store.UnitOfWork()),
	)

	// 1. One unit renames the header and replaces its detail set.
	//
	// The intent below is the only application-side description of the save. It
	// names no table, no column, and no SQL.
	unit := &saveunit.SaveUnit{
		Application: "roster",
		Pattern:     "roster.course_roster",
		World:       semanticWorldOf(world),
		Changes: []saveunit.EntityChange{{
			Data: "school.course", Kind: saveunit.ChangeKindUpdate, Key: courseKey("1"),
			Fields: saveunit.PatchSet{"school.course.course_name": {Value: stringPtr("Algebra I")}},
			Relations: []saveunit.RelationChange{{
				Relation: "school.course.enrollments", Target: "school.enrollment",
				Kind: saveunit.ChangeKindUpdate,
				Children: []saveunit.EntityChange{
					{
						Data: "school.enrollment", Kind: saveunit.ChangeKindCreate, Key: enrollmentKey("701"),
						Fields: saveunit.PatchSet{
							"school.enrollment.student_id": {Value: stringPtr("111")},
							"school.enrollment.grade":      {Value: stringPtr("92.5")},
							"school.enrollment.status":     {Value: stringPtr("graded")},
						},
					},
					{
						Data: "school.enrollment", Kind: saveunit.ChangeKindCreate, Key: enrollmentKey("702"),
						Fields: saveunit.PatchSet{
							"school.enrollment.student_id": {Value: stringPtr("112")},
							"school.enrollment.grade":      {Value: stringPtr("88.0")},
							"school.enrollment.status":     {Value: stringPtr("graded")},
						},
					},
				},
			}},
		}},
	}
	result, err := saver.Save(context.Background(), unit)
	if err != nil {
		t.Fatalf("the declaration-driven save failed: %v", err)
	}
	if !result.Committed {
		t.Fatal("the save reported no commit")
	}

	// Independent read: a second pool, no writer involvement.
	var courseName string
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id = 1`).Scan(&courseName); err != nil {
		t.Fatalf("independent header read: %v", err)
	}
	if courseName != "Algebra I" {
		t.Fatalf("independent header read=%q, expected the value the unit named", courseName)
	}
	// The relation key was filled in from the parent: the unit never states
	// school.enrollment.course_id, and the rows must still carry it.
	//
	// The seeded fixture already holds three rows (601, 602 for course 1 and 603
	// for course 2); this unit adds 701 and 702. The generic route adds and
	// updates rows, it does not replace the detail set — that distinction is the
	// limit stated at the end of this test, and the count below is what keeps it
	// visible instead of letting the happy path imply a replacement.
	var rows, withCourse int
	if err := reader.QueryRow(`SELECT count(*), count(*) FILTER (WHERE course_id = 1) FROM public.school_enrollments`).Scan(&rows, &withCourse); err != nil {
		t.Fatalf("independent detail read: %v", err)
	}
	if rows != 5 || withCourse != 4 {
		t.Fatalf("detail rows=%d (course-scoped %d), expected the 3 seeded rows plus the 2 the unit added", rows, withCourse)
	}
	for id, want := range map[int64]string{701: "92.5", 702: "88.0"} {
		var grade string
		if err := reader.QueryRow(`SELECT grade::text FROM public.school_enrollments WHERE enrollment_id = $1`, id).Scan(&grade); err != nil {
			t.Fatalf("independent read of enrollment %d: %v", id, err)
		}
		if grade != want {
			t.Fatalf("enrollment %d grade=%q, expected %q", id, grade, want)
		}
		// The parent key the unit did not name.
		var courseID int64
		if err := reader.QueryRow(`SELECT course_id FROM public.school_enrollments WHERE enrollment_id = $1`, id).Scan(&courseID); err != nil {
			t.Fatalf("independent parent-key read of enrollment %d: %v", id, err)
		}
		if courseID != 1 {
			t.Fatalf("enrollment %d course_id=%d; the declared relation key was not filled from the parent", id, courseID)
		}
	}

	// 2. A partial header update leaves the columns it does not name.
	if _, err := saver.Save(context.Background(), &saveunit.SaveUnit{
		Application: "roster",
		Pattern:     "roster.course_roster",
		World:       semanticWorldOf(world),
		Changes: []saveunit.EntityChange{{
			Data: "school.course", Kind: saveunit.ChangeKindUpdate, Key: courseKey("1"),
			Fields: saveunit.PatchSet{"school.course.course_name": {Value: stringPtr("Algebra II")}},
		}},
	}); err != nil {
		t.Fatalf("partial header update failed: %v", err)
	}
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id = 1`).Scan(&courseName); err != nil {
		t.Fatalf("independent read after partial update: %v", err)
	}
	if courseName != "Algebra II" {
		t.Fatalf("course_name=%q", courseName)
	}
	// The detail rows were not part of the unit and must be untouched.
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments`).Scan(&rows); err != nil {
		t.Fatalf("independent detail count after partial update: %v", err)
	}
	if rows != 5 {
		t.Fatalf("a header-only unit changed the detail set: %d rows", rows)
	}

	// 3. A stale create is refused by the database's own key constraint, and the
	// refusal is a business answer rather than a host fault.
	_, err = saver.Save(context.Background(), &saveunit.SaveUnit{
		Application: "roster",
		Pattern:     "roster.course_roster",
		World:       semanticWorldOf(world),
		Changes: []saveunit.EntityChange{{
			Data: "school.enrollment", Kind: saveunit.ChangeKindCreate, Key: enrollmentKey("701"),
			Fields: saveunit.PatchSet{
				"school.enrollment.course_id":  {Value: stringPtr("1")},
				"school.enrollment.student_id": {Value: stringPtr("999")},
				"school.enrollment.grade":      {Value: stringPtr("50.0")},
				"school.enrollment.status":     {Value: stringPtr("graded")},
			},
		}},
	})
	if err == nil {
		t.Fatal("a duplicate enrollment id was accepted")
	}

	var reference *saveunit.ReferenceFailure
	if !errors.As(err, &reference) || reference.Code != saveunit.ReferenceRecordExists {
		t.Fatalf("err=%v, expected the reference RECORD_EXISTS refusal from the database constraint", err)
	}

	// The limits this route does not close, stated rather than implied: the
	// generic store compares nothing and records nothing, so it cannot honour the
	// declared detailGuard digest or the receipt requirement on its own. Closing
	// them is the follow-up, not something the happy path above proves.
	t.Log("limits: the generic store derives no detail-set digest and no operation identity; " +
		"the declared detailGuard digest and receipt required are NOT honoured by this route yet")
}

// mappingsFromWorld derives the store's mapping list from the workspace
// persistence declarations. Nothing here names a table or a column: the labels
// of the key parts are the local names of the attributes the candidate key
// already names.
func mappingsFromWorld(t *testing.T, world ir.World) []saveunit.PostgresStoreMapping {
	t.Helper()
	out := make([]saveunit.PostgresStoreMapping, 0, len(world.Persistence))
	for _, mapping := range world.Persistence {
		out = append(out, saveunit.PostgresStoreMapping{
			Mapping: mapping,
			Key:     keyPartsFor(t, world, mapping),
		})
	}
	return out
}

// keyPartsFor reads the first declared candidate key of a Data and binds each of
// its attributes to a key label: the attribute's local name. The label is the
// part a caller writes in an EntityChange key string ("course_id=1").
func keyPartsFor(t *testing.T, world ir.World, mapping persistence.Mapping) []saveunit.KeyPart {
	t.Helper()
	data, ok := findData(world, mapping.SemanticData)
	if !ok {
		t.Fatalf("%s has a persistence mapping but no Data", mapping.SemanticData)
	}
	var attributes []core.CanonicalID
	if len(data.CandidateKeys) > 0 {
		attributes = data.CandidateKeys[0].Attributes
	}
	if len(attributes) == 0 {
		attributes = mapping.PrimaryKey
	}
	parts := make([]saveunit.KeyPart, 0, len(attributes))
	for _, attribute := range attributes {
		parts = append(parts, saveunit.KeyPart{Label: localAttributeName(attribute), Attribute: attribute})
	}
	return parts
}

func findData(world ir.World, id core.CanonicalID) (semantic.Data, bool) {
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if data.ID == id {
				return data, true
			}
		}
	}
	return semantic.Data{}, false
}

func localAttributeName(attribute core.CanonicalID) string {
	text := string(attribute)
	if dot := strings.LastIndex(text, "."); dot >= 0 {
		return text[dot+1:]
	}
	return text
}

// semanticWorldOf adapts the loaded World to the save mechanism's minimal view.
func semanticWorldOf(world ir.World) saveunit.SemanticWorld {
	return worldSemantics{world: world}
}

type worldSemantics struct {
	world ir.World
}

func (w worldSemantics) Semantics() []semantic.Namespace { return w.world.Semantics }

func stringPtr(value string) *string { return &value }

func courseKey(id string) string {
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "school.course.course_id", Value: id})
}

func enrollmentKey(id string) string {
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "school.enrollment.enrollment_id", Value: id})
}
