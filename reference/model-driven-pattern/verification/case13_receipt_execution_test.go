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

	contract, err := operations.BuildOperationContract(worldWithOneCollectionCapability(world), "roster", "roster.save_collection.school.course")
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

	// 3. The plain transaction route cannot honour `receipt required`: it has no
	// operation identity, so it leaves no confirmed-result record. The adapter
	// refuses before BeginTx, and nothing is written.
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
	// The suite shares one database, so record the state before the refused save.
	var nameBefore, detailBefore string
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=2`).Scan(&nameBefore); err != nil {
		t.Fatalf("read the header before the refusal: %v", err)
	}
	if err := reader.QueryRow(
		`SELECT count(*)::text FROM public.school_enrollments WHERE course_id=2`).Scan(&detailBefore); err != nil {
		t.Fatalf("read the detail count before the refusal: %v", err)
	}

	plainResult, plainErr := plain.save(ctx, "school.enrollment.save_all", plainRequest)
	if plainErr == nil {
		t.Fatalf("the plain route returned an answer for a capability it cannot serve: %+v", plainResult)
	}
	var courseName string
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=2`).Scan(&courseName); err != nil {
		t.Fatalf("independent header read after refusal: %v", err)
	}
	if courseName != nameBefore {
		t.Fatalf("the refused save wrote the header: %q", courseName)
	}
	var plainRows string
	if err := reader.QueryRow(
		`SELECT count(*)::text FROM public.school_enrollments WHERE course_id=2`).Scan(&plainRows); err != nil {
		t.Fatalf("independent detail read after refusal: %v", err)
	}
	if plainRows != detailBefore {
		t.Fatalf("the refused save changed the detail rows: %s -> %s", detailBefore, plainRows)
	}
	var receiptForPlain int
	if err := reader.QueryRow(`SELECT count(*) FROM "`+aggregateEffectSchema+`"."receipts" WHERE operation_id=$1`,
		plainRequest.operationID()).Scan(&receiptForPlain); err != nil {
		t.Fatalf("receipt read for the plain route's own operation identity: %v", err)
	}
	if receiptForPlain != 0 {
		t.Fatalf("the refused save left %d receipts", receiptForPlain)
	}

	// 4. The receipt route remains the way to execute this capability: a retry
	// with the same content replays from the receipt, which the plain route could
	// never answer.
	replayAgain, err := runner.Execute(ctx, req, grant)
	if err != nil {
		t.Fatalf("the retry after the refusal is an execution error: %v", err)
	}
	if replayAgain.Status != effectcommit.StatusReplayed {
		t.Fatalf("retry status=%s, want replayed", replayAgain.Status)
	}

	t.Logf("U9 observed: the contract's receipt requirement is met by the effectcommit route (committed, receipt " +
		"recorded, retry replays) and enforced against the plain transaction route, which is refused before BeginTx " +
		"and writes nothing (header, detail rows, receipts all unchanged)")
}

// TestStaleDetailDigestConflictsBeforeAnyWriteFixesTheOwnerComparison extends the
// receipt route with the owner-routine comparison: a save carrying a digest the
// caller read before someone else changed the detail set is refused as a business
// conflict, and nothing — header, detail rows, receipts — is written.
func TestStaleDetailDigestConflictsBeforeAnyWriteFixesTheOwnerComparison(t *testing.T) {
	dsn := disposableDSN(t)
	reader := independentReader(t, dsn)
	pool, runner, grant := newAggregateFixture(t, dsn)
	ctx := context.Background()

	world, resolver := loadWorld(t)
	_ = resolver
	contract, err := operations.BuildOperationContract(worldWithOneCollectionCapability(world), "roster", "roster.save_collection.school.course")
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	shape := contractInputsOf(contract)

	// The suite shares one database, so this test owns its header and detail set:
	// reset both to known rows before reading the digest. A student has at most one
	// enrollment over all courses, so another course's rows would refuse these.
	if _, err := pool.Exec(ctx,
		`INSERT INTO public.school_courses (course_id, course_name) VALUES (1, 'Algebra')
		   ON CONFLICT (course_id) DO UPDATE SET course_name = EXCLUDED.course_name;
		 DELETE FROM public.school_enrollments;
		 INSERT INTO public.school_enrollments (enrollment_id, course_id, student_id, grade, status) VALUES
		   (801, 1, 101, '70.0', 'graded'),
		   (802, 1, 102, '80.0', 'graded')`); err != nil {
		t.Fatalf("reset the detail set: %v", err)
	}

	// The digest the caller read, before the concurrent change.
	staleDigest := readDetailDigest(t, reader, 1)

	// A concurrent writer changes the detail set only; the header name stays the
	// same, so a header-only guard would see nothing.
	if _, err := pool.Exec(ctx,
		`INSERT INTO public.school_enrollments (enrollment_id, course_id, student_id, grade, status)
		 VALUES (803, 1, 103, '60.0', 'graded')`); err != nil {
		t.Fatalf("concurrent detail change: %v", err)
	}

	// The expected state is the header name that is present now.
	var currentName string
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&currentName); err != nil {
		t.Fatalf("read the current header name: %v", err)
	}

	request, err := collectionRequestFromInputs(shape, 1, map[string]string{
		shape.DigestInput:           staleDigest,
		"school.course.course_name": currentName,
	}, []enrollmentRow{
		{EnrollmentID: 4001, StudentID: 101, Grade: "93.0", Status: "graded"},
	}, currentName+" v2")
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

	result, err := runner.Execute(ctx, req, grant)
	if err != nil {
		t.Fatalf("the stale-digest save is an execution error, want a business conflict: %v", err)
	}
	if result.Status != effectcommit.StatusConflict {
		t.Fatalf("status=%s, want conflict", result.Status)
	}

	// Independent read: nothing was written. The header keeps its name, the
	// concurrent detail change stands, and no receipt was recorded.
	var name string
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&name); err != nil {
		t.Fatalf("independent header read: %v", err)
	}
	if name != currentName {
		t.Fatalf("the header was written despite the conflict: %q", name)
	}
	var extra int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE enrollment_id=803`).Scan(&extra); err != nil {
		t.Fatalf("independent detail read: %v", err)
	}
	if extra != 1 {
		t.Fatalf("the concurrent detail change was rolled back")
	}
	var receipts int
	if err := reader.QueryRow(`SELECT count(*) FROM "` + aggregateEffectSchema + `"."receipts"`).Scan(&receipts); err != nil {
		t.Fatalf("independent receipt read: %v", err)
	}
	if receipts != 0 {
		t.Fatalf("the refused save recorded %d receipts", receipts)
	}

	// The caller re-reads and saves with the fresh digest: the save commits and
	// the receipt lets a retry replay.
	freshDigest := readDetailDigest(t, reader, 1)
	freshRequest, err := collectionRequestFromInputs(shape, 1, map[string]string{
		shape.DigestInput:           freshDigest,
		"school.course.course_name": currentName,
	}, []enrollmentRow{
		{EnrollmentID: 4001, StudentID: 101, Grade: "93.0", Status: "graded"},
	}, currentName+" v2")
	if err != nil {
		t.Fatalf("build the fresh request: %v", err)
	}
	freshIntent, err := aggregateIntent(freshRequest)
	if err != nil {
		t.Fatalf("build the fresh intent: %v", err)
	}
	freshReq, err := submit.RequestFromGrant(aggregateSpec, grant, freshIntent)
	if err != nil {
		t.Fatalf("build the fresh request: %v", err)
	}
	first, err := runner.Execute(ctx, freshReq, grant)
	if err != nil {
		t.Fatalf("the fresh save is an execution error: %v", err)
	}
	if first.Status != effectcommit.StatusCommitted {
		t.Fatalf("fresh save status=%s, want committed", first.Status)
	}
	replay, err := runner.Execute(ctx, freshReq, grant)
	if err != nil {
		t.Fatalf("the retry is an execution error: %v", err)
	}
	if replay.Status != effectcommit.StatusReplayed {
		t.Fatalf("retry status=%s, want replayed", replay.Status)
	}

	t.Logf("U11 observed: the owner routine compares the detail digest in the same transaction " +
		"before replacing the set; a stale digest is a business conflict that writes nothing, " +
		"a fresh digest commits, and the retry replays from the receipt")
}
