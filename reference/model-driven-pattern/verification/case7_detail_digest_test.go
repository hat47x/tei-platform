package mdpverify

import (
	"context"
	"database/sql"
	"testing"
)

// readDetailDigest reads the same digest the adapter compares, from an independent
// connection, so the test's expected value is not produced by the writer.
func readDetailDigest(t *testing.T, reader *sql.DB, courseID int64) string {
	t.Helper()
	statement := `SELECT COALESCE(md5(string_agg(t.row_text, '|' ORDER BY t.student_id, t.enrollment_id)), 'empty')
	   FROM (
	     SELECT enrollment_id, student_id,
	            enrollment_id::text || ':' || student_id::text || ':' || grade::text || ':' || status AS row_text
	       FROM public.school_enrollments
	      WHERE course_id = $1
	   ) AS t`
	var digest string
	if err := reader.QueryRow(statement, courseID).Scan(&digest); err != nil {
		t.Fatalf("independent digest read: %v", err)
	}
	return digest
}

// TestDetailSetDigestDetectsAConcurrentDetailOnlyChange closes U11 for the route
// that accepts a digest: the caller states the digest it read, and a concurrent
// change to the detail set makes the save a business conflict instead of a silent
// last-write-wins replacement.
func TestDetailSetDigestDetectsAConcurrentDetailOnlyChange(t *testing.T) {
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

	// Both callers read the same header value and the same detail digest.
	digest := readDetailDigest(t, reader, 1)
	if digest == "" || digest == "empty" {
		t.Fatalf("the seeded course has no detail rows to digest: %q", digest)
	}
	firstRequest := saveEnrollmentsRequest{
		CourseID:             1,
		ExpectedName:         "Algebra",
		NewName:              "Algebra",
		ExpectedDetailDigest: digest,
		Enrollments: []enrollmentRow{
			{EnrollmentID: 2001, StudentID: 101, Grade: "91.0", Status: "graded"},
		},
	}

	// The first writer succeeds: header unchanged, digest matches.
	first, err := adapter.save(context.Background(), "school.enrollment.save_all_direct", firstRequest)
	if err != nil {
		t.Fatalf("the first save is an execution error: %v", err)
	}
	if first.Outcome != "saved" {
		t.Fatalf("the first save outcome=%q", first.Outcome)
	}
	var rows int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&rows); err != nil {
		t.Fatalf("independent count: %v", err)
	}
	if rows != 1 {
		t.Fatalf("the first save left %d rows", rows)
	}

	// A second caller still holds the OLD digest. Its save must conflict, even
	// though the header value it read is still current: the detail set changed.
	secondRequest := firstRequest
	secondRequest.NewName = "Algebra"
	secondRequest.Enrollments = []enrollmentRow{
		{EnrollmentID: 2002, StudentID: 102, Grade: "88.0", Status: "graded"},
	}
	// The header is unchanged ("Algebra"), so only the digest can detect the change.
	second, err := adapter.save(context.Background(), "school.enrollment.save_all_direct", secondRequest)
	if err != nil {
		t.Fatalf("the second save is an execution error: %v", err)
	}
	if second.Outcome != "conflict" {
		t.Fatalf("a stale detail digest was not a conflict: %q (payload=%+v)", second.Outcome, second.Payload)
	}
	// Independent read: the first writer's set is intact.
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&rows); err != nil {
		t.Fatalf("independent count after conflict: %v", err)
	}
	if rows != 1 {
		t.Fatalf("a refused save changed the detail set to %d rows", rows)
	}
	var survivor int64
	if err := reader.QueryRow(`SELECT student_id FROM public.school_enrollments WHERE course_id=1`).Scan(&survivor); err != nil {
		t.Fatalf("independent survivor read: %v", err)
	}
	if survivor != 101 {
		t.Fatalf("the refused save replaced the survivor: student=%d", survivor)
	}

	// The caller that re-reads the digest can save: the digest is a guard, not a
	// permanent lock.
	fresh := readDetailDigest(t, reader, 1)
	thirdRequest := saveEnrollmentsRequest{
		CourseID:             1,
		ExpectedName:         "Algebra",
		NewName:              "Algebra",
		ExpectedDetailDigest: fresh,
		Enrollments: []enrollmentRow{
			{EnrollmentID: 2003, StudentID: 103, Grade: "75.0", Status: "graded"},
		},
	}
	third, err := adapter.save(context.Background(), "school.enrollment.save_all_direct", thirdRequest)
	if err != nil {
		t.Fatalf("the re-read save is an execution error: %v", err)
	}
	if third.Outcome != "saved" {
		t.Fatalf("the re-read save outcome=%q", third.Outcome)
	}
	if err := reader.QueryRow(`SELECT student_id FROM public.school_enrollments WHERE course_id=1`).Scan(&survivor); err != nil {
		t.Fatalf("independent survivor read after re-read save: %v", err)
	}
	if survivor != 103 {
		t.Fatalf("the re-read save did not replace the set: student=%d", survivor)
	}

	t.Logf("U11 observed (digest route): a stale detail digest is a conflict and changes nothing; " +
		"a re-read digest saves. The header-only route cannot detect this change.")
}
