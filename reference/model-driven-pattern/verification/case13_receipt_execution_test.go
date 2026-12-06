package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"tei/internal/operations"
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
)

// TestDeclaredReceiptRequirementIsSatisfiedByTheReceiptRoute closes the gap left
// by the previous round: the contract states `receipt: true` because the
// capability declares it, and this test drives the same operation through a route
// that actually carries an operation identity and a confirmed-result record.
//
// It also shows the other side: the plain transaction route satisfies the digest
// guard but leaves no receipt, so the declaration would be unmet there. A
// requirement is only met by a route that records it.
func TestDeclaredReceiptRequirementIsSatisfiedByTheReceiptRoute(t *testing.T) {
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

	contract, err := operations.BuildOperationContract(world, "roster", "roster.save_collection.school.course")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	if contract.DetailSet == nil || !contract.DetailSet.Receipt {
		t.Fatalf("the workspace declares receipt required, but the contract does not state it: %+v", contract.DetailSet)
	}
	shape := contractInputsOf(contract)

	// 1. The receipt route: effectcommit.Runner carries the OperationID and the
	// confirmed-result record.
	_, runner, grant := newAggregateFixture(t, dsn)
	ctx := context.Background()
	request, err := collectionRequestFromInputs(shape, 1, map[string]string{
		shape.DigestInput:           readDetailDigest(t, reader, 1),
		"school.course.course_name": "Algebra",
	}, []enrollmentRow{
		{EnrollmentID: 4001, StudentID: 101, Grade: "93.0", Status: "graded"},
	}, "Algebra II")
	if err != nil {
		t.Fatalf("build the request from the contract inputs: %v", err)
	}
	intent, err := aggregateIntent(request)
	if err != nil {
		t.Fatalf("build the intent: %v", err)
	}
	req, err := submit.RequestFromGrant(aggregateSpec, grant, intent)
	if err != nil {
		t.Fatalf("build the request: %v", err)
	}
	first, err := runner.Execute(ctx, req, grant)
	if err != nil {
		t.Fatalf("the receipt route is an execution error: %v", err)
	}
	if first.Status != effectcommit.StatusCommitted {
		t.Fatalf("receipt route status=%s", first.Status)
	}
	// Independent read: the effect and its receipt exist.
	var name string
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&name); err != nil {
		t.Fatalf("independent header read: %v", err)
	}
	if name != "Algebra II" {
		t.Fatalf("independent header read=%q", name)
	}
	var receipts int
	if err := reader.QueryRow(`SELECT count(*) FROM "` + aggregateEffectSchema + `"."receipts"`).Scan(&receipts); err != nil {
		t.Fatalf("independent receipt read: %v", err)
	}
	if receipts != 1 {
		t.Fatalf("receipts=%d, want 1", receipts)
	}

	// 2. A retry with the same content reuses the OperationID and replays: the
	// confirmed-result record is what makes that answer possible.
	replay, err := runner.Execute(ctx, req, grant)
	if err != nil {
		t.Fatalf("the retry is an execution error: %v", err)
	}
	if replay.Status != effectcommit.StatusReplayed {
		t.Fatalf("retry status=%s, want replayed", replay.Status)
	}
	if err := reader.QueryRow(`SELECT count(*) FROM "` + aggregateEffectSchema + `"."receipts"`).Scan(&receipts); err != nil {
		t.Fatalf("independent receipt read after retry: %v", err)
	}
	if receipts != 1 {
		t.Fatalf("the retry added a receipt: %d", receipts)
	}

	// 3. The plain transaction route satisfies the digest guard but leaves no
	// receipt. The declaration is unmet there, which is why the contract states
	// the requirement rather than assuming every route meets it.
	plain := newCollectionAdapter(world, writer)
	plainRequest, err := collectionRequestFromInputs(shape, 2, map[string]string{
		shape.DigestInput:           readDetailDigest(t, reader, 2),
		"school.course.course_name": "Geometry",
	}, []enrollmentRow{
		{EnrollmentID: 4002, StudentID: 201, Grade: "66.0", Status: "graded"},
	}, "Geometry")
	if err != nil {
		t.Fatalf("build the plain request: %v", err)
	}
	plainResult, err := plain.save(ctx, "school.enrollment.save_all", plainRequest)
	if err != nil {
		t.Fatalf("the plain route is an execution error: %v", err)
	}
	if plainResult.Outcome != "saved" {
		t.Fatalf("plain route outcome=%q", plainResult.Outcome)
	}
	var stillOne int
	if err := reader.QueryRow(`SELECT count(*) FROM "` + aggregateEffectSchema + `"."receipts"`).Scan(&stillOne); err != nil {
		t.Fatalf("independent receipt read after plain save: %v", err)
	}
	if stillOne != 1 {
		t.Fatalf("the plain route wrote a receipt (%d), so the routes are not distinguishable", stillOne)
	}

	// 4. The two answers are distinguishable to a consumer. The receipt route's
	// receipt count is visible through the operation identity; the plain route's
	// answer states in its own payload that the declared requirement went unmet.
	// A consumer reading only "saved" from both routes could not tell them apart,
	// which is what U9 asked to make visible.
	plainReceipt, ok := plainResult.Payload.(map[string]any)["receipt"].(bool)
	if !ok || plainReceipt {
		t.Fatalf("the plain route did not state that its receipt requirement went unmet: %+v", plainResult.Payload)
	}
	plainNote, ok := plainResult.Payload.(map[string]any)["receiptNote"].(string)
	if !ok || plainNote == "" {
		t.Fatalf("the plain route states no reason for the unmet requirement")
	}
	var receiptForPlain int
	if err := reader.QueryRow(`SELECT count(*) FROM "`+aggregateEffectSchema+`"."receipts" WHERE operation_id=$1`,
		plainRequest.operationID()).Scan(&receiptForPlain); err != nil {
		t.Fatalf("receipt read for the plain route's own operation identity: %v", err)
	}
	if receiptForPlain != 0 {
		t.Fatalf("the plain route left %d receipts, so its answer and the store disagree", receiptForPlain)
	}

	t.Logf("U9 observed: the contract's receipt requirement is met by the effectcommit route (committed, receipt recorded, " +
		"retry replays) and is NOT met by the plain transaction route, which satisfies the digest guard but states in its " +
		"own answer that the confirmed-result record was not produced")
}
