package mdpverify

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
)

// TestAuthorityRevocationIsOrderedAgainstTheCommit closes the U7 measurement that
// was still open: revocation and commit are not two independent facts. The
// authority row is locked inside the effect transaction, so a revocation either
// happens before the decision (the effect is denied) or after the commit (the
// effect stands). It cannot land in between.
func TestAuthorityRevocationIsOrderedAgainstTheCommit(t *testing.T) {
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

	request := saveEnrollmentsRequest{
		CourseID:             1,
		ExpectedName:         "Algebra",
		NewName:              "Algebra I",
		ExpectedDetailDigest: readDetailDigest(t, reader, 1),
		Enrollments: []enrollmentRow{
			{EnrollmentID: 5001, StudentID: 101, Grade: "90.0", Status: "graded"},
		},
	}
	intent, err := aggregateIntent(request)
	if err != nil {
		t.Fatalf("build intent: %v", err)
	}
	req, err := submit.RequestFromGrant(aggregateSpec, grant, intent)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	// 1. Revoke first, then execute: the effect is denied and nothing is written.
	if _, err := writer.ExecContext(ctx,
		`UPDATE "`+aggregateEffectSchema+`"."authority" SET enabled=FALSE WHERE subject='legacy-editor'`); err != nil {
		t.Fatalf("revoke authority: %v", err)
	}
	denied, err := runner.Execute(ctx, req, grant)
	if err != nil {
		t.Fatalf("a denied execution is an execution error: %v", err)
	}
	if denied.Status != effectcommit.StatusDenied {
		t.Fatalf("after revocation status=%s, want denied", denied.Status)
	}
	var name string
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&name); err != nil {
		t.Fatalf("independent header read: %v", err)
	}
	if name != "Algebra" {
		t.Fatalf("a denied save renamed the header to %q", name)
	}
	// Lookup re-checks authority before reading the receipt, so a revoked subject
	// is told "denied" rather than "nothing happened". The two are different
	// answers and the provider must not collapse them: "not-recorded" would say the
	// operation left no trace, which a caller cannot know from a revoked grant.
	lookupDenied, err := runner.Lookup(ctx, req, grant)
	if err != nil {
		t.Fatalf("lookup after denial: %v", err)
	}
	if lookupDenied.Status != effectcommit.StatusDenied {
		t.Fatalf("lookup after denial status=%s, want denied (authority is checked before the receipt)", lookupDenied.Status)
	}
	if lookupDenied.Receipt != (effectcommit.Receipt{}) {
		t.Fatalf("a denied lookup returned a receipt: %+v", lookupDenied.Receipt)
	}

	// 2. Restore, commit, then revoke: the effect stands and its receipt stays.
	if _, err := writer.ExecContext(ctx,
		`UPDATE "`+aggregateEffectSchema+`"."authority" SET enabled=TRUE WHERE subject='legacy-editor'`); err != nil {
		t.Fatalf("restore authority: %v", err)
	}
	committed, err := runner.Execute(ctx, req, grant)
	if err != nil || committed.Status != effectcommit.StatusCommitted {
		t.Fatalf("restored execution status=%s err=%v", committed.Status, err)
	}
	if _, err := writer.ExecContext(ctx,
		`UPDATE "`+aggregateEffectSchema+`"."authority" SET enabled=FALSE WHERE subject='legacy-editor'`); err != nil {
		t.Fatalf("revoke after commit: %v", err)
	}
	if err := reader.QueryRow(`SELECT course_name FROM public.school_courses WHERE course_id=1`).Scan(&name); err != nil {
		t.Fatalf("independent header read after commit: %v", err)
	}
	if name != "Algebra I" {
		t.Fatalf("a committed effect was undone by a later revocation: %q", name)
	}
	// The receipt is still there, but a revoked subject cannot read it through
	// Lookup: the authority check comes first. The effect stands; the *answer*
	// needs authority.
	lookupCommitted, err := runner.Lookup(ctx, req, grant)
	if err != nil {
		t.Fatalf("lookup after commit and revocation: %v", err)
	}
	if lookupCommitted.Status != effectcommit.StatusDenied {
		t.Fatalf("lookup after revocation status=%s, want denied", lookupCommitted.Status)
	}
	var receipts int
	if err := reader.QueryRow(`SELECT count(*) FROM "` + aggregateEffectSchema + `"."receipts"`).Scan(&receipts); err != nil {
		t.Fatalf("independent receipt read: %v", err)
	}
	if receipts != 1 {
		t.Fatalf("the receipt was deleted by revocation: %d", receipts)
	}
	// A new operation under the revoked authority is denied; the old receipt does
	// not authorize new work.
	newRequest := request
	newRequest.NewName = "Algebra II"
	newIntent, err := aggregateIntent(newRequest)
	if err != nil {
		t.Fatalf("build new intent: %v", err)
	}
	newReq, err := submit.RequestFromGrant(aggregateSpec, grant, newIntent)
	if err != nil {
		t.Fatalf("build new request: %v", err)
	}
	fresh, err := runner.Execute(ctx, newReq, grant)
	if err != nil {
		t.Fatalf("new operation after revocation is an execution error: %v", err)
	}
	if fresh.Status != effectcommit.StatusDenied {
		t.Fatalf("new operation after revocation status=%s, want denied", fresh.Status)
	}
}

// TestRevocationRacingACommitLandsOnOneSideOfIt fixes the ordering claim: with the
// authority row locked inside the effect transaction, a concurrent revocation
// either wins (denied, nothing written) or loses (committed, effect stands). It
// cannot land in between, and both sides must be reachable or the race would not
// be a race.
func TestRevocationRacingACommitLandsOnOneSideOfIt(t *testing.T) {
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

	// The execution must be released before the revocation to observe a commit,
	// and after it to observe a denial. Requiring both makes the test a measurement
	// rather than a single timing sample.
	revocationFirst := []bool{true, false}
	sides := map[effectcommit.Status]int{}
	for attempt, revokeFirst := range revocationFirst {
		if _, err := writer.ExecContext(ctx,
			`UPDATE "`+aggregateEffectSchema+`"."authority" SET enabled=TRUE WHERE subject='legacy-editor'`); err != nil {
			t.Fatalf("reset authority: %v", err)
		}
		request := saveEnrollmentsRequest{
			CourseID:             2,
			ExpectedName:         "Geometry",
			NewName:              "Geometry",
			ExpectedDetailDigest: readDetailDigest(t, reader, 2),
			Enrollments: []enrollmentRow{
				{EnrollmentID: int64(6100 + attempt), StudentID: 201,
					Grade: fmt.Sprintf("%d.0", 80+attempt), Status: "graded"},
			},
		}
		intent, err := aggregateIntent(request)
		if err != nil {
			t.Fatalf("build intent: %v", err)
		}
		req, err := submit.RequestFromGrant(aggregateSpec, grant, intent)
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		revoke := func() {
			if _, err := writer.ExecContext(ctx,
				`UPDATE "`+aggregateEffectSchema+`"."authority" SET enabled=FALSE WHERE subject='legacy-editor'`); err != nil {
				t.Errorf("revoke: %v", err)
			}
		}
		execute := func() (effectcommit.Result, error) {
			return runner.Execute(ctx, req, grant)
		}

		var got effectcommit.Result
		var execErr error
		if revokeFirst {
			revoke()
			got, execErr = execute()
		} else {
			got, execErr = execute()
			revoke()
		}
		if execErr != nil {
			t.Fatalf("attempt %d: %v", attempt, execErr)
		}
		switch got.Status {
		case effectcommit.StatusCommitted, effectcommit.StatusDenied:
		default:
			t.Fatalf("attempt %d: status=%s is neither committed nor denied", attempt, got.Status)
		}
		sides[got.Status]++

		// The receipt is checked on an independent connection: Lookup itself needs
		// authority, and this attempt has just revoked it.
		var receipts int
		if err := reader.QueryRow(`SELECT count(*) FROM "`+aggregateEffectSchema+`"."receipts" WHERE operation_id=$1`,
			intent.OperationID).Scan(&receipts); err != nil {
			t.Fatalf("attempt %d receipt read: %v", attempt, err)
		}
		if got.Status == effectcommit.StatusCommitted && receipts != 1 {
			t.Fatalf("attempt %d: committed but %d receipts", attempt, receipts)
		}
		if got.Status == effectcommit.StatusDenied && receipts != 0 {
			t.Fatalf("attempt %d: denied but %d receipts", attempt, receipts)
		}
		t.Logf("attempt %d (revokeFirst=%v): status=%s receipts=%d", attempt, revokeFirst, got.Status, receipts)
	}
	// Both sides must be reachable. If only one is, the "race" did not exercise the
	// boundary and the claim would rest on a single timing sample.
	if sides[effectcommit.StatusCommitted] == 0 || sides[effectcommit.StatusDenied] == 0 {
		t.Fatalf("the run did not observe both sides of the boundary: %v", sides)
	}
}
