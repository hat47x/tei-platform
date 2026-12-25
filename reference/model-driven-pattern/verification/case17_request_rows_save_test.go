package mdpverify

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"tei/internal/command"

	"tei/internal/saveunit"
)

// This is the multi-level save through the caller's row contract: the caller
// states detail rows as maps (attribute local names, plus the reserved "_kind"
// key), the exported converter turns them into EntityChange values, and one
// save unit applies the parent and its rows to a real database in one
// transaction.
//
// The application side writes no SQL, no table name, no column name and no key
// layout. Deletion is explicit (_kind=delete): a row the caller does not pass
// is left alone.
//
// What this test does NOT claim: the generic route derives no detail-set digest
// and no operation identity, so it does not satisfy the declared detailGuard
// digest / receipt required. That boundary stays as declared; the design
// document (plan/design/MULTI_LEVEL_SAVE_INPUT_DESIGN_2026-12.md) records it as
// an open question, and this test says so instead of implying parity.
//
// The test needs the fixture database (never a live one; it rewrites the school
// tables):
//
//	TEI_MDP_PG_DSN='postgres://.../tei_mdp_e2e?sslmode=disable' \
//	  TEI_MDP_PG_CONFIRM_ISOLATED=tei_mdp_e2e \
//	  go test ./reference/model-driven-pattern/verification -run TestRequestRowsSaveThroughTheGenericSaveUnitStore -v
func TestRequestRowsSaveThroughTheGenericSaveUnitStore(t *testing.T) {
	dsn := disposableDSN(t)

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)
	ctx := context.Background()

	world, _ := loadWorld(t)
	ensureTables(t, writer, world)
	seedCoursesAndEnrollments(t, writer)
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `delete from public.school_enrollments where course_id = 1 and enrollment_id >= 900`)
	})

	store, err := saveunit.NewPostgresStore(writer, semanticWorldOf(world), mappingsFromWorld(t, world))
	if err != nil {
		t.Fatalf("build the PostgreSQL save store from the workspace: %v", err)
	}
	saver := saveunit.NewSaver(
		saveunit.WithStore(store),
		saveunit.WithUnitOfWork(store.UnitOfWork()),
	)

	// 1. The caller's rows: two creates and one update, joined to the parent's
	// change in one save unit.
	children, err := command.PostgresRowsToChanges(world, "school.course", "school.enrollment", []map[string]string{
		{"_kind": "create", "enrollment_id": "901", "student_id": "111", "grade": "92.5", "status": "graded"},
		{"_kind": "create", "enrollment_id": "902", "student_id": "112", "grade": "88.0", "status": "graded"},
		{"_kind": "update", "enrollment_id": "601", "grade": "77.0"},
	})
	if err != nil {
		t.Fatalf("convert the caller's rows: %v", err)
	}
	if len(children) != 3 {
		t.Fatalf("children=%d", len(children))
	}
	unit := &saveunit.SaveUnit{
		Application: "roster",
		Pattern:     "roster.course_roster",
		World:       semanticWorldOf(world),
		Changes: []saveunit.EntityChange{{
			Data: "school.course", Kind: saveunit.ChangeKindUpdate, Key: courseKey("1"),
			Fields:    saveunit.PatchSet{"school.course.course_name": {Value: stringPtr("Algebra I")}},
			Relations: []saveunit.RelationChange{{Relation: "school.course.enrollments", Target: "school.enrollment", Kind: saveunit.ChangeKindUpdate, Children: children}},
		}},
	}
	if _, err := saver.Save(ctx, unit); err != nil {
		t.Fatalf("save the unit: %v", err)
	}

	// Independent read: the two new rows and the updated row are in the table.
	var count int
	if err := reader.QueryRowContext(ctx,
		`select count(*) from public.school_enrollments where course_id = 1 and enrollment_id in (901, 902)`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("created rows: count=%d err=%v", count, err)
	}
	var grade string
	if err := reader.QueryRowContext(ctx,
		`select grade::text from public.school_enrollments where enrollment_id = 601`).Scan(&grade); err != nil || grade != "77.0" {
		t.Fatalf("updated row: grade=%q err=%v", grade, err)
	}

	// 2. One explicit delete leaves the other row alone.
	children, err = command.PostgresRowsToChanges(world, "school.course", "school.enrollment", []map[string]string{
		{"_kind": "delete", "enrollment_id": "901"},
	})
	if err != nil {
		t.Fatalf("convert the delete row: %v", err)
	}
	unit = &saveunit.SaveUnit{
		Application: "roster",
		Pattern:     "roster.course_roster",
		World:       semanticWorldOf(world),
		Changes: []saveunit.EntityChange{{
			Data: "school.course", Kind: saveunit.ChangeKindUpdate, Key: courseKey("1"),
			// The parent's own column keeps its value; only the detail set changes.
			Fields:    saveunit.PatchSet{"school.course.course_name": {Value: stringPtr("Algebra I")}},
			Relations: []saveunit.RelationChange{{Relation: "school.course.enrollments", Target: "school.enrollment", Kind: saveunit.ChangeKindUpdate, Children: children}},
		}},
	}
	if _, err := saver.Save(ctx, unit); err != nil {
		t.Fatalf("save the delete: %v", err)
	}
	if err := reader.QueryRowContext(ctx,
		`select count(*) from public.school_enrollments where enrollment_id = 901`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("deleted row: count=%d err=%v", count, err)
	}
	if err := reader.QueryRowContext(ctx,
		`select count(*) from public.school_enrollments where enrollment_id = 902`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("row the delete did not name: count=%d err=%v", count, err)
	}

	// 3. A row outside the child Data's meaning is refused, not dropped.
	if _, err := command.PostgresRowsToChanges(world, "school.course", "school.enrollment", []map[string]string{
		{"_kind": "create", "enrollment_id": "904", "not_an_attribute": "x"},
	}); err == nil {
		t.Fatal("a row outside the meaning was accepted")
	}

	// 4. A row without the reserved kind key is refused: the operation is not
	// guessed, because a guessed default hides whether the row was meant to
	// exist.
	if _, err := command.PostgresRowsToChanges(world, "school.course", "school.enrollment", []map[string]string{
		{"enrollment_id": "905", "student_id": "115"},
	}); err == nil {
		t.Fatal("a row without the operation key was accepted")
	}

	// 5. The declared detailGuard digest is honoured by the generic route.
	//
	// The caller reads the set's digest through the same store, then states it
	// with the save. A current digest saves; a digest read before a concurrent
	// change conflicts and changes nothing.
	ref := saveunit.DetailSetRef{
		Relation:  "school.course.enrollments",
		Target:    "school.enrollment",
		Parent:    "school.course",
		ParentKey: courseKey("1"),
	}
	digest, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("read the detail digest: %v", err)
	}
	if digest == "" {
		t.Fatal("the store returned no digest")
	}

	unitWithDigest := func(rows []map[string]string, expected string) *saveunit.SaveUnit {
		converted, err := command.PostgresRowsToChanges(world, "school.course", "school.enrollment", rows)
		if err != nil {
			t.Fatalf("convert the caller's rows: %v", err)
		}
		return &saveunit.SaveUnit{
			Application: "roster",
			Pattern:     "roster.course_roster",
			World:       semanticWorldOf(world),
			Changes: []saveunit.EntityChange{{
				Data: "school.course", Kind: saveunit.ChangeKindUpdate, Key: courseKey("1"),
				Fields: saveunit.PatchSet{"school.course.course_name": {Value: stringPtr("Algebra I")}},
				Relations: []saveunit.RelationChange{{
					Relation: "school.course.enrollments", Target: "school.enrollment",
					Kind:                 saveunit.ChangeKindUpdate,
					Children:             converted,
					ExpectedDetailDigest: expected,
				}},
			}},
		}
	}

	// 5a. A caller stating the current digest saves.
	if _, err := saver.Save(ctx, unitWithDigest([]map[string]string{
		{"_kind": "create", "enrollment_id": "906", "student_id": "116", "grade": "81.0", "status": "graded"},
	}, digest)); err != nil {
		t.Fatalf("a current-digest save was refused: %v", err)
	}

	// The set moved, so the digest the caller holds is now stale.
	staleDigest := digest
	digest, err = store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("re-read the detail digest: %v", err)
	}
	if digest == staleDigest {
		t.Fatal("the digest did not change after a row was added")
	}

	// 5b. A caller holding the stale digest is refused as a business conflict,
	// and nothing is written.
	_, saveErr := saver.Save(ctx, unitWithDigest([]map[string]string{
		{"_kind": "create", "enrollment_id": "907", "student_id": "117", "grade": "82.0", "status": "graded"},
	}, staleDigest))
	if saveErr == nil {
		t.Fatal("a stale detail digest was accepted")
	}
	var code string
	var se *saveunit.SaveError
	if errors.As(saveErr, &se) {
		code = se.Code
	}
	if code != "SAVE_DETAIL_DIGEST_CONFLICT" {
		t.Fatalf("stale digest error code=%q (err=%v), want SAVE_DETAIL_DIGEST_CONFLICT", code, saveErr)
	}
	if err := reader.QueryRowContext(ctx,
		`select count(*) from public.school_enrollments where enrollment_id = 907`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("a refused stale-digest save wrote a row: count=%d err=%v", count, err)
	}

	// 5c is covered in internal/saveunit: a store without the capability refuses
	// rather than dropping the guard (TestSaverRefusesAStatedDigestWithoutReader).
}
