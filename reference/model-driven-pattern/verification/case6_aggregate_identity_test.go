package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"tei/internal/security/effectcommit/submit"
)

// TestAggregateSaveCarriesIdentityAndSurvivesRetry is case 6: the header+detail
// save of case 5 through the existing effectcommit Runner. Case 5 proved the
// transaction boundary; this proves that the same boundary also carries an
// OperationID and a receipt, so a retry after a lost answer does not write a
// second time and a lookup can answer "did this already happen?".
func TestAggregateSaveCarriesIdentityAndSurvivesRetry(t *testing.T) {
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

	_, runner, grant := newAggregateFixture(t, dsn)
	adapter := &aggregateAdapter{world: world, runner: runner, grant: grant, status: writer}
	bindings := aggregateBindings{adapter: adapter}

	request := saveEnrollmentsRequest{
		CourseID:     1,
		ExpectedName: "Algebra",
		NewName:      "Algebra I",
		Enrollments: []enrollmentRow{
			{EnrollmentID: 1001, StudentID: 101, Grade: "90.0", Status: "graded"},
			{EnrollmentID: 1002, StudentID: 102, Grade: "85.0", Status: "graded"},
		},
	}

	// 1. First call: the Runner commits the header and the detail set as one
	// effect, and records a receipt for the derived OperationID.
	first, err := resolver.InvokeCapability(context.Background(), applicationID, "school.enrollment.save_all", bindings, request)
	if err != nil {
		t.Fatalf("aggregate save is an execution error: %v", err)
	}
	if first.Result.Outcome != "saved" {
		t.Fatalf("aggregate save outcome=%q", first.Result.Outcome)
	}
	// Independent read: the header and the two detail rows.
	var courseName string
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&courseName); err != nil {
		t.Fatalf("independent header read: %v", err)
	}
	if courseName != "Algebra I" {
		t.Fatalf("independent header read=%q", courseName)
	}
	var detailRows int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&detailRows); err != nil {
		t.Fatalf("independent detail count: %v", err)
	}
	if detailRows != 2 {
		t.Fatalf("independent detail count=%d, want 2", detailRows)
	}
	var receipts int
	if err := reader.QueryRow(`SELECT count(*) FROM "tei_mdp_aggregate"."receipts"`).Scan(&receipts); err != nil {
		t.Fatalf("independent receipt read: %v", err)
	}
	if receipts != 1 {
		t.Fatalf("receipts=%d, want 1", receipts)
	}

	// 2. Retry with the same content reuses the same OperationID: the Runner
	// replays and writes nothing.
	retry, err := resolver.InvokeCapability(context.Background(), applicationID, "school.enrollment.save_all", bindings, request)
	if err != nil {
		t.Fatalf("the retry is an execution error: %v", err)
	}
	if retry.Result.Outcome != "saved" {
		t.Fatalf("retry outcome=%q", retry.Result.Outcome)
	}
	payload, ok := retry.Result.Payload.(map[string]any)
	if !ok || payload["replayed"] != true {
		t.Fatalf("the retry did not report a replay: %+v", retry.Result.Payload)
	}
	if err := reader.QueryRow(`SELECT count(*) FROM "tei_mdp_aggregate"."receipts"`).Scan(&receipts); err != nil {
		t.Fatalf("independent receipt read after retry: %v", err)
	}
	if receipts != 1 {
		t.Fatalf("the retry added a receipt: %d", receipts)
	}
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&detailRows); err != nil {
		t.Fatalf("independent detail count after retry: %v", err)
	}
	if detailRows != 2 {
		t.Fatalf("the retry changed the detail set to %d rows", detailRows)
	}

	// 3. Lookup answers for the same operation without writing.
	lookup, err := adapter.lookup(context.Background(), request)
	if err != nil {
		t.Fatalf("lookup after the save: %v", err)
	}
	if lookup.Disposition != submit.Replayed {
		t.Fatalf("lookup disposition=%s, want replayed", lookup.Disposition)
	}

	// 4. A stale header expectation is the Runner's business denial, not an
	// execution error, and nothing is written.
	stale := saveEnrollmentsRequest{
		CourseID:     1,
		ExpectedName: "Geometry",
		NewName:      "Geometry",
		Enrollments:  []enrollmentRow{{EnrollmentID: 1003, StudentID: 103, Grade: "70.0", Status: "graded"}},
	}
	staleResult, err := resolver.InvokeCapability(context.Background(), applicationID, "school.enrollment.save_all", bindings, stale)
	if err != nil {
		t.Fatalf("a stale aggregate save is an execution error: %v", err)
	}
	if staleResult.Result.Outcome != "conflict" {
		t.Fatalf("stale aggregate save outcome=%q", staleResult.Result.Outcome)
	}
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&courseName); err != nil {
		t.Fatalf("independent header read after stale: %v", err)
	}
	if courseName != "Algebra I" {
		t.Fatalf("a denied aggregate save renamed the header to %q", courseName)
	}

	t.Logf("case 6 observed: the aggregate save carries an OperationID and a receipt, " +
		"a retry with the same content replays without a second write, and Lookup answers for the same operation")
}
