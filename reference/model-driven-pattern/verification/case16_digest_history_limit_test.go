package mdpverify

import (
	"context"
	"database/sql"
	"testing"
)

// TestDetailDigestCannotDistinguishHistoryFixesTheVersionLimit measures the limit
// that keeps a digest from being a row version: the digest is a function of the
// current set only. Two different histories that end at the same set produce the
// same digest, and one set that moved away and back is indistinguishable from a
// set that never moved.
//
// This is the negative result U11 needs before deciding "digest required" versus
// "row version": the digest detects a change between the caller's read and the
// save, and it cannot say anything about changes before that read.
func TestDetailDigestCannotDistinguishHistoryFixesTheVersionLimit(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)

	world, resolver := loadWorld(t)
	ensureTables(t, writer, world)
	seedCoursesAndEnrollments(t, writer)

	adapter := newCollectionAdapter(world, writer)
	_ = resolver
	ctx := context.Background()

	// The seed for course 1 is two rows. Read its digest, then move the set away
	// and back: the same rows in the same order, restored exactly.
	before := readDetailDigest(t, reader, 1)

	// Replace the set with a different one, then restore the original rows by
	// deleting and re-inserting them with the same identity and values.
	// The restored rows match the seed exactly: same identity, same values. The
	// digest is a function of the rows' contents, so a restore that matches the
	// seed must reproduce the seed's digest.
	restore := []string{
		`DELETE FROM public.school_enrollments WHERE course_id=1`,
		`INSERT INTO public.school_enrollments (enrollment_id, course_id, student_id, grade, status)
		 VALUES (601, 1, 101, '80.0', 'graded'), (602, 1, 102, '70.0', 'graded')`,
	}
	if _, err := writer.ExecContext(ctx, restore[0]); err != nil {
		t.Fatalf("clear the detail set: %v", err)
	}
	if _, err := writer.ExecContext(ctx, restore[1]); err != nil {
		t.Fatalf("restore the detail set: %v", err)
	}
	after := readDetailDigest(t, reader, 1)

	if before != after {
		t.Fatalf("a set restored to its original rows changed the digest: %q != %q", before, after)
	}

	// A save against this digest cannot tell "the set never moved" from "the set
	// moved twice and came back". Both histories present the same current digest,
	// so the same save is accepted in both cases: the digest is a guard over the
	// read-to-save window only, not a version over the set's past.
	saved, err := adapter.save(ctx, "school.enrollment.save_all_direct", saveEnrollmentsRequest{
		CourseID:             1,
		ExpectedName:         "Algebra",
		NewName:              "Algebra",
		ExpectedDetailDigest: after,
		Enrollments: []enrollmentRow{
			{EnrollmentID: 750, StudentID: 110, Grade: "80.0", Status: "graded"},
		},
	})
	if err != nil {
		t.Fatalf("the save over the restored set is an execution error: %v", err)
	}
	if saved.Outcome != "saved" {
		t.Fatalf("outcome=%q", saved.Outcome)
	}

	// Independent read: the save replaced the restored set with one row, which is
	// the declared behaviour of the guard — and also the proof that nothing in the
	// digest remembered the move away and back.
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&count); err != nil {
		t.Fatalf("independent count: %v", err)
	}
	if count != 1 {
		t.Fatalf("the save left %d rows", count)
	}
	var student int64
	if err := reader.QueryRow(`SELECT student_id FROM public.school_enrollments WHERE course_id=1`).Scan(&student); err != nil {
		t.Fatalf("independent survivor read: %v", err)
	}
	if student != 110 {
		t.Fatalf("survivor=%d", student)
	}

	t.Logf("U11 observed: a digest restored to the same value is indistinguishable from a digest that never moved; " +
		"the guard covers the read-to-save window only, so deciding between a required digest and a row version " +
		"needs the row version's history, which the digest does not carry")
}
