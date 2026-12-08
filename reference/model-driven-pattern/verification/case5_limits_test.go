package mdpverify

import (
	"context"
	"database/sql"
	"sync"
	"testing"
)

// This file records the two limits that case 4 relies on. Each test PASSES
// when the limit is observed and would FAIL if the limit disappeared, so
// removing a guard cannot silently turn the limit into a guarantee.
//
// A limit demonstration is not a success claim: the outcome it expects is the
// unsafe one, written down so nobody reads it as protection.

// TestCollectionSaveHeaderOnlyGuardCannotSeeDetailOnlyChange shows the boundary
// of the header's expected state: two writers that both leave the header value
// unchanged cannot see each other, and the second detail set wins. The first
// writer is told it saved, and its detail rows are gone.
//
// This is the observed basis for a "detail-level expected state" being absent,
// not a claim that the save is safe under concurrent detail changes.
func TestCollectionSaveHeaderOnlyGuardCannotSeeDetailOnlyChange(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)
	second, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open the second writer: %v", err)
	}
	t.Cleanup(func() { second.Close() })
	second.SetMaxOpenConns(1)

	world, _ := loadWorld(t)
	ensureTables(t, writer, world)
	seedCoursesAndEnrollments(t, writer)

	// This case observes a World that declares no detail guard: a header-only
	// comparison. The authored workspace now declares detailGuard digest, so the
	// guard-free World is built here explicitly rather than assumed.
	world = worldWithoutDetailGuard(world)
	first := newCollectionAdapter(world, writer)
	other := newCollectionAdapter(world, second)
	// Both callers read the same header value, so both expect "Algebra".
	firstRequest := saveEnrollmentsRequest{
		CourseID:     1,
		ExpectedName: "Algebra",
		NewName:      "Algebra",
		Enrollments: []enrollmentRow{
			{EnrollmentID: 801, StudentID: 101, Grade: "91.0", Status: "graded"},
		},
	}
	secondRequest := saveEnrollmentsRequest{
		CourseID:     1,
		ExpectedName: "Algebra",
		NewName:      "Algebra",
		Enrollments: []enrollmentRow{
			{EnrollmentID: 802, StudentID: 102, Grade: "74.0", Status: "graded"},
		},
	}

	type outcome struct {
		kind string
		err  error
	}
	results := make(chan outcome, 2)
	var start sync.WaitGroup
	start.Add(2)
	run := func(adapter *collectionAdapter, request saveEnrollmentsRequest) {
		start.Done()
		start.Wait()
		result, err := adapter.save(context.Background(), "school.enrollment.save_all_direct", request)
		if err != nil {
			results <- outcome{err: err}
			return
		}
		results <- outcome{kind: string(result.Outcome)}
	}
	go run(first, firstRequest)
	go run(other, secondRequest)

	saved := 0
	for i := 0; i < 2; i++ {
		got := <-results
		if got.err != nil {
			t.Fatalf("a concurrent save failed as an execution error: %v", got.err)
		}
		if got.kind == "saved" {
			saved++
		}
	}
	// Both writers believe they saved: the header never changed, so the
	// expected-state comparison had nothing to compare against.
	if saved != 2 {
		t.Fatalf("expected both header-only-guarded saves to report saved, got %d", saved)
	}

	// The independent read shows only one detail set survives: the other writer's
	// rows were replaced without any conflict being reported.
	var rows int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&rows); err != nil {
		t.Fatalf("independent count: %v", err)
	}
	if rows != 1 {
		t.Fatalf("detail rows after two saves=%d, want 1 (the second set replaced the first)", rows)
	}
	var survivor int64
	if err := reader.QueryRow(`SELECT student_id FROM public.school_enrollments WHERE course_id=1`).Scan(&survivor); err != nil {
		t.Fatalf("independent survivor read: %v", err)
	}
	if survivor != 101 && survivor != 102 {
		t.Fatalf("unexpected surviving student %d", survivor)
	}

	t.Logf("U11 observed: the header expected-state cannot detect a detail-only concurrent change; "+
		"one writer reported saved and its rows were replaced (survivor student=%d)", survivor)
}

// TestRuleIsNotEnforcedWithoutPhysicalConstraint shows the other half of U10: the
// declared relation-unique rule alone did not stop a duplicate student. With the
// physical unique index the same input is a business conflict; dropping that
// index makes it a successful save. The declaration is not the enforcement.
func TestRuleIsNotEnforcedWithoutPhysicalConstraint(t *testing.T) {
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

	// The rule-enforcement observation is about the physical constraint, not the
	// digest guard, so it runs on a World that declares no guard.
	world = worldWithoutDetailGuard(world)
	adapter := newCollectionAdapter(world, writer)
	duplicate := saveEnrollmentsRequest{
		CourseID:     2,
		ExpectedName: "Geometry",
		NewName:      "Geometry",
		Enrollments: []enrollmentRow{
			{EnrollmentID: 901, StudentID: 555, Grade: "70.0", Status: "graded"},
			{EnrollmentID: 902, StudentID: 555, Grade: "71.0", Status: "graded"},
		},
	}

	ctx := context.Background()

	// 1. With the physical unique index, the duplicate is a business conflict.
	withIndex, err := adapter.save(ctx, "school.enrollment.save_all_direct", duplicate)
	if err != nil {
		t.Fatalf("save with the index is an execution error: %v", err)
	}
	if withIndex.Outcome != "conflict" {
		t.Fatalf("with the unique index the duplicate outcome=%q, want conflict", withIndex.Outcome)
	}

	// 2. Drop the index. The declaration is unchanged and the duplicate rule is
	// still declared, yet the same input now saves.
	if _, err := writer.ExecContext(ctx, `DROP INDEX IF EXISTS public.enrollment_student_unique`); err != nil {
		t.Fatalf("drop the unique index: %v", err)
	}
	withoutIndex, err := adapter.save(ctx, "school.enrollment.save_all_direct", duplicate)
	if err != nil {
		t.Fatalf("save without the index is an execution error: %v", err)
	}
	if withoutIndex.Outcome != "saved" {
		t.Fatalf("without the unique index the duplicate outcome=%q, want saved (the declaration did not stop it)", withoutIndex.Outcome)
	}
	var stored int
	if err := reader.QueryRow(
		`SELECT count(*) FROM public.school_enrollments WHERE course_id=2 AND student_id=555`,
	).Scan(&stored); err != nil {
		t.Fatalf("independent read of the duplicate: %v", err)
	}
	if stored != 2 {
		t.Fatalf("without the index the duplicate stored=%d rows, want 2", stored)
	}

	// Restore the declared state: remove the duplicate rows the unconstrained
	// save left, then recreate the index. The DDL mirrors the workspace's
	// unique-index declaration; it is not a new rule invented here.
	if _, err := writer.ExecContext(ctx, `DELETE FROM public.school_enrollments WHERE course_id=2 AND student_id=555`); err != nil {
		t.Fatalf("remove the duplicate rows: %v", err)
	}
	if _, err := writer.ExecContext(ctx, `CREATE UNIQUE INDEX enrollment_student_unique ON public.school_enrollments (student_id)`); err != nil {
		t.Fatalf("restore the unique index: %v", err)
	}

	t.Logf("U10 observed: with the declared physical unique index the duplicate is conflict; "+
		"without it the same declared rule lets %d rows through", stored)
}
