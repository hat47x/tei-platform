package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"tei/internal/operations"
)

// TestDeclaredDigestInputReachesTheExecutionRoute closes the gap left by the
// previous round: the contract named the digest input, and this test drives the
// same save through the adapter using only that name.
//
// The two halves matter together:
//   - a caller who supplies the current digest saves,
//   - a caller who supplies a stale digest conflicts and nothing is written.
//
// The digest value itself is read from the database, so the test does not invent
// a canonical serialisation the adapter would have to match.
func TestDeclaredDigestInputReachesTheExecutionRoute(t *testing.T) {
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

	// The contract is the source of the input names.
	contract, err := operations.BuildOperationContract(world, "roster", "roster.save_collection.school.course")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	shape := contractInputsOf(contract)
	if shape.DigestInput == "" {
		t.Fatalf("the workspace declares detailGuard digest, but the contract names no digest input: %+v", contract.DetailSet)
	}
	if shape.DetailSet != "school.course.enrollments" {
		t.Fatalf("detailSet input=%q", shape.DetailSet)
	}

	adapter := newCollectionAdapter(world, writer)
	ctx := context.Background()

	// 1. A caller that omits the declared input is refused before any write.
	if _, err := collectionRequestFromInputs(shape, 1, map[string]string{}, nil, "Algebra I"); err == nil {
		t.Fatalf("a caller that stated no digest was accepted although the contract requires one")
	}

	// 1b. The adapter itself refuses the digest-less call: the declared guard is
	// enforced in the execution route, not only in the request builder.
	if _, err := adapter.save(ctx, "school.enrollment.save_all", saveEnrollmentsRequest{
		CourseID: 1, ExpectedName: "Algebra", NewName: "Algebra I",
	}); err == nil {
		t.Fatalf("the adapter accepted a digest-less save although the capability declares detailGuard digest")
	}

	// 2. A caller that states the current digest saves. The caller obtains the
	// digest where the contract says it comes from (the binding's provider), and
	// the independent reader checks that value instead of supplying it.
	if contract.DetailSet.DigestSource != "binding" {
		t.Fatalf("digestSource=%q; the contract must say where the digest input comes from", contract.DetailSet.DigestSource)
	}
	current, err := adapter.currentDetailDigest(ctx, 1)
	if err != nil {
		t.Fatalf("read the digest from the binding's provider: %v", err)
	}
	if independent := readDetailDigest(t, reader, 1); current != independent {
		t.Fatalf("the provider answered digest %q, the independent read %q", current, independent)
	}
	request, err := collectionRequestFromInputs(shape, 1, map[string]string{
		shape.DigestInput:           current,
		"school.course.course_name": "Algebra",
	}, []enrollmentRow{
		{EnrollmentID: 3001, StudentID: 101, Grade: "91.0", Status: "graded"},
	}, "Algebra I")
	if err != nil {
		t.Fatalf("build the request from the contract inputs: %v", err)
	}
	saved, err := adapter.save(ctx, "school.enrollment.save_all", request)
	if err != nil {
		t.Fatalf("the current-digest save is an execution error: %v", err)
	}
	if saved.Outcome != "saved" {
		t.Fatalf("current-digest outcome=%q", saved.Outcome)
	}
	var rows int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&rows); err != nil {
		t.Fatalf("independent detail count: %v", err)
	}
	if rows != 1 {
		t.Fatalf("the save left %d rows", rows)
	}

	// 3. A caller that states the digest it read BEFORE the save conflicts: the
	// name from the contract is enough to carry the guard through to the adapter.
	staleRequest, err := collectionRequestFromInputs(shape, 1, map[string]string{
		shape.DigestInput:           current, // the pre-save digest, now stale
		"school.course.course_name": "Algebra I",
	}, []enrollmentRow{
		{EnrollmentID: 3002, StudentID: 102, Grade: "80.0", Status: "graded"},
	}, "Algebra I")
	if err != nil {
		t.Fatalf("build the stale request: %v", err)
	}
	stale, err := adapter.save(ctx, "school.enrollment.save_all", staleRequest)
	if err != nil {
		t.Fatalf("the stale-digest save is an execution error: %v", err)
	}
	if stale.Outcome != "conflict" {
		t.Fatalf("stale-digest outcome=%q, want conflict", stale.Outcome)
	}
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&rows); err != nil {
		t.Fatalf("independent detail count after conflict: %v", err)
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

	t.Logf("U9 observed: the contract's digest input name (%s) carries the guard into the adapter; "+
		"a current digest saves, a stale digest conflicts and changes nothing, and an omitted digest is refused before any write",
		shape.DigestInput)
}
