package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"tei/internal/operations"
	"tei/internal/semantic/capabilityinvoke"
)

// TestCollectionSaveIsOneTransaction is the complex case: one header (course)
// with N detail rows (enrollments) saved in one operation, with the same
// operation contract as the simple cases — typed input, business key, rule,
// update scope, and a confirmed result — but a multi-level write.
//
// The route is handwritten on purpose: no standard derivation produces
// "replace a detail set", and saying so is part of the case. The transaction
// boundary is the point being proved.
func TestCollectionSaveIsOneTransaction(t *testing.T) {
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

	// The derived surface must NOT claim a detail-set replacement: the
	// derivation covers per-Data create/update only. This is the limit that
	// makes the complex case a handwritten one.
	surface, err := operations.SurfaceWorkspace(fixtureWorkspace(t), applicationID)
	if err != nil {
		t.Fatalf("derive operation surface: %v", err)
	}
	for _, operation := range surface.Operations {
		if operation.ID == "roster.save.school.enrollment" || operation.ID == "roster.update.school.enrollment" &&
			operation.Binding == "school.enrollment.save_all_direct" {
			t.Fatalf("the surface claims a collection save it cannot derive: %+v", operation)
		}
	}
	for _, operation := range surface.Operations {
		if operation.Target == "school.enrollment" && operation.Kind == "update" && operation.Binding != "" {
			t.Fatalf("per-Data update for enrollment unexpectedly bound: %+v", operation)
		}
	}

	adapter := newCollectionAdapter(world, writer)
	bindings := collectionBindings{adapter: adapter}

	// 1. Happy path: header + three detail rows in one call.
	request := saveEnrollmentsRequest{
		CourseID:             1,
		ExpectedName:         "Algebra",
		NewName:              "Algebra I",
		ExpectedDetailDigest: readDetailDigest(t, reader, 1),
		Enrollments: []enrollmentRow{
			{EnrollmentID: 701, StudentID: 101, Grade: "92.5", Status: "graded"},
			{EnrollmentID: 702, StudentID: 102, Grade: "88.0", Status: "graded"},
			{EnrollmentID: 703, StudentID: 103, Grade: "75.0", Status: "graded"},
		},
	}
	saved, err := resolver.InvokeCapability(context.Background(), applicationID, "school.enrollment.save_all_direct", bindings, request)
	if err != nil {
		t.Fatalf("collection save is an execution error: %v", err)
	}
	if saved.Result.Mode != capabilityinvoke.ResultOutcome || saved.Result.Outcome != "saved" {
		t.Fatalf("collection save result=%+v", saved.Result)
	}
	// Independent read: header, detail count, and each detail row on a second pool.
	var headerName string
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&headerName); err != nil {
		t.Fatalf("independent read of the header: %v", err)
	}
	if headerName != "Algebra I" {
		t.Fatalf("independent header read=%q", headerName)
	}
	var detailCount int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&detailCount); err != nil {
		t.Fatalf("independent detail count: %v", err)
	}
	if detailCount != 3 {
		t.Fatalf("independent detail count=%d, want 3", detailCount)
	}
	var grades int
	if err := reader.QueryRow(
		`SELECT count(*) FROM public.school_enrollments WHERE course_id=1 AND student_id IN (101,102,103)`).Scan(&grades); err != nil {
		t.Fatalf("independent detail identity read: %v", err)
	}
	if grades != 3 {
		t.Fatalf("independent detail identity count=%d", grades)
	}

	// 2. Detail-set replacement: a save with one row must leave exactly one.
	second := saveEnrollmentsRequest{
		CourseID:             1,
		ExpectedName:         "Algebra I",
		NewName:              "Algebra I",
		ExpectedDetailDigest: readDetailDigest(t, reader, 1),
		Enrollments: []enrollmentRow{
			{EnrollmentID: 704, StudentID: 104, Grade: "60.0", Status: "graded"},
		},
	}
	replaced, err := resolver.InvokeCapability(context.Background(), applicationID, "school.enrollment.save_all_direct", bindings, second)
	if err != nil {
		t.Fatalf("detail replacement is an execution error: %v", err)
	}
	if replaced.Result.Outcome != "saved" {
		t.Fatalf("detail replacement outcome=%q", replaced.Result.Outcome)
	}
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&detailCount); err != nil {
		t.Fatalf("independent count after replacement: %v", err)
	}
	if detailCount != 1 {
		t.Fatalf("replacement left %d rows", detailCount)
	}

	// 3. Rule violation inside the transaction: a duplicate student in the
	// detail set is the declared business conflict, and nothing is written.
	duplicate := saveEnrollmentsRequest{
		CourseID:             1,
		ExpectedName:         "Algebra I",
		NewName:              "Algebra I",
		ExpectedDetailDigest: readDetailDigest(t, reader, 1),
		Enrollments: []enrollmentRow{
			{EnrollmentID: 705, StudentID: 104, Grade: "61.0", Status: "graded"},
			{EnrollmentID: 706, StudentID: 104, Grade: "62.0", Status: "graded"},
		},
	}
	conflict, err := resolver.InvokeCapability(context.Background(), applicationID, "school.enrollment.save_all_direct", bindings, duplicate)
	if err != nil {
		t.Fatalf("rule violation is an execution error: %v", err)
	}
	if conflict.Result.Outcome != "conflict" {
		t.Fatalf("rule violation outcome=%q", conflict.Result.Outcome)
	}
	// Independent read: the previous detail set must still be there.
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&detailCount); err != nil {
		t.Fatalf("independent count after conflict: %v", err)
	}
	if detailCount != 1 {
		t.Fatalf("a refused save changed the detail set to %d rows", detailCount)
	}

	// 4. Stale header expectation: a caller that read another name conflicts,
	// and neither the header nor the detail set changes.
	stale := saveEnrollmentsRequest{
		CourseID:             1,
		ExpectedName:         "Geometry",
		NewName:              "Geometry I",
		ExpectedDetailDigest: readDetailDigest(t, reader, 1),
		Enrollments:          []enrollmentRow{{EnrollmentID: 707, StudentID: 101, Grade: "90.0", Status: "graded"}},
	}
	staleResult, err := resolver.InvokeCapability(context.Background(), applicationID, "school.enrollment.save_all_direct", bindings, stale)
	if err != nil {
		t.Fatalf("stale header is an execution error: %v", err)
	}
	if staleResult.Result.Outcome != "conflict" {
		t.Fatalf("stale header outcome=%q", staleResult.Result.Outcome)
	}
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&headerName); err != nil {
		t.Fatalf("independent header read after stale save: %v", err)
	}
	if headerName != "Algebra I" {
		t.Fatalf("a stale save renamed the header to %q", headerName)
	}
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&detailCount); err != nil {
		t.Fatalf("independent count after stale save: %v", err)
	}
	if detailCount != 1 {
		t.Fatalf("a stale save changed the detail set to %d rows", detailCount)
	}

	// 5. Zero detail rows: the header update still applies and the set becomes
	// empty. This is a valid result, not an error, and must not be confused with
	// "the save did nothing".
	empty := saveEnrollmentsRequest{
		CourseID:             2,
		ExpectedName:         "Geometry",
		NewName:              "Geometry",
		ExpectedDetailDigest: readDetailDigest(t, reader, 2),
		Enrollments:          nil,
	}
	emptyResult, err := resolver.InvokeCapability(context.Background(), applicationID, "school.enrollment.save_all_direct", bindings, empty)
	if err != nil {
		t.Fatalf("empty detail save is an execution error: %v", err)
	}
	if emptyResult.Result.Outcome != "saved" {
		t.Fatalf("empty detail save outcome=%q", emptyResult.Result.Outcome)
	}
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=2`).Scan(&detailCount); err != nil {
		t.Fatalf("independent count for the emptied course: %v", err)
	}
	if detailCount != 0 {
		t.Fatalf("the emptied course has %d rows", detailCount)
	}

	// Record the limit: the derived surface does not produce this operation, so
	// the collection save is a handwritten capability and its rules live in the
	// declaration/adapter instead of the derived contract.
	t.Logf("case 5 unsupported: the surface derives per-Data create/update only; "+
		"a header+detail replacement is a handwritten capability (binding=%s), and the header's expected state is the only concurrency guard",
		saved.Binding.Binding.Identity())
}

// seedCoursesAndEnrollments seeds two headers and their detail rows by hand, so
// the test's expected state is an independent oracle.
func seedCoursesAndEnrollments(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	for _, statement := range []string{
		`INSERT INTO public.school_courses (course_id, course_name) VALUES (1, 'Algebra'), (2, 'Geometry')`,
		`INSERT INTO public.school_enrollments (enrollment_id, course_id, student_id, grade, status) VALUES
			(601, 1, 101, '80.0', 'graded'),
			(602, 1, 102, '70.0', 'graded'),
			(603, 2, 201, '65.0', 'graded')`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed course fixture: %v", err)
		}
	}
}
