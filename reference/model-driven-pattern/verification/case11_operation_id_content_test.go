package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
)

// TestAggregateOperationIDCannotBeReusedForChangedContent closes the remaining
// U12 convention: an OperationID identifies one request, not a course. Reusing it
// with a changed header or detail set is a conflict, not a replay and not a new
// save. A genuinely changed request needs a new OperationID.
func TestAggregateOperationIDCannotBeReusedForChangedContent(t *testing.T) {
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
	_, runner, grant := newAggregateFixture(t, dsn)
	ctx := context.Background()

	original := saveEnrollmentsRequest{
		CourseID:     1,
		ExpectedName: "Algebra",
		NewName:      "Algebra I",
		Enrollments: []enrollmentRow{
			{EnrollmentID: 1001, StudentID: 101, Grade: "90.0", Status: "graded"},
		},
	}
	intent, err := aggregateIntent(original)
	if err != nil {
		t.Fatalf("build original intent: %v", err)
	}
	req, err := submit.RequestFromGrant(aggregateSpec, grant, intent)
	if err != nil {
		t.Fatalf("build original request: %v", err)
	}
	first, err := runner.Execute(ctx, req, grant)
	if err != nil || first.Status != effectcommit.StatusCommitted {
		t.Fatalf("original save status=%s err=%v", first.Status, err)
	}

	changed := original
	changed.NewName = "Algebra II"
	changed.Enrollments = []enrollmentRow{
		{EnrollmentID: 1002, StudentID: 102, Grade: "85.0", Status: "graded"},
	}
	changedIntent, err := aggregateIntent(changed)
	if err != nil {
		t.Fatalf("build changed intent: %v", err)
	}
	if changedIntent.OperationID == intent.OperationID {
		t.Fatalf("the content-derived identity did not change with the request")
	}
	// The caller mistakenly reuses the original OperationID with changed bytes.
	changedIntent.OperationID = intent.OperationID
	changedReq, err := submit.RequestFromGrant(aggregateSpec, grant, changedIntent)
	if err != nil {
		t.Fatalf("build changed request: %v", err)
	}
	second, err := runner.Execute(ctx, changedReq, grant)
	if err != nil {
		t.Fatalf("changed content under the same OperationID is an execution error: %v", err)
	}
	if second.Status != effectcommit.StatusConflict {
		t.Fatalf("changed content under the same OperationID status=%s, want conflict", second.Status)
	}
	if got := submit.Classify(second, nil); got.Disposition != submit.NotCommitted || got.Status != effectcommit.StatusConflict {
		t.Fatalf("changed request classification=%+v", got)
	}

	// Independent read: neither the header nor the detail set changed.
	var name string
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&name); err != nil {
		t.Fatalf("independent header read: %v", err)
	}
	if name != "Algebra I" {
		t.Fatalf("changed content renamed the header to %q", name)
	}
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&count); err != nil {
		t.Fatalf("independent detail read: %v", err)
	}
	if count != 1 {
		t.Fatalf("changed content replaced the detail set: %d rows", count)
	}
	var student int64
	if err := reader.QueryRow(`SELECT student_id FROM public.school_enrollments WHERE course_id=1`).Scan(&student); err != nil {
		t.Fatalf("independent detail row read: %v", err)
	}
	if student != 101 {
		t.Fatalf("changed content replaced the original detail row: student=%d", student)
	}

	// The original request still replays: the rejected reuse did not poison the
	// receipt for the content that actually committed.
	replay, err := runner.Execute(ctx, req, grant)
	if err != nil || replay.Status != effectcommit.StatusReplayed {
		t.Fatalf("original request after rejected reuse status=%s err=%v", replay.Status, err)
	}

	t.Logf("U12 observed: an OperationID identifies one request; changed content under the same ID is a conflict, " +
		"the header and detail set stay unchanged, and the original content still replays")
}
