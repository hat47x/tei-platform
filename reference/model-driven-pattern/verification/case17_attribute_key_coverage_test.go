package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/environment"
)

// U2's remaining question is whether a relation whose parent key is carried by
// the child's ATTRIBUTE column (school.enrollment.course_id, mapped in the
// persistence) can claim complete coverage the way a relation-storage parent
// key can. The enrollments read is the accepted SQL shape (single-table
// equality + ORDER BY) and declares `covers school.course.enrollments`, but
// the parent key has no Relation Storage declaration — the same column is the
// attribute mapping's write target.

// TestAttributeCarriedParentKeyStaysPartialAndWhy measures today's answer: the
// enrollments read matches the accepted SQL shape and declares `covers`, but
// the parent key lives in the child's attribute column, so the coverage
// qualification stays partial with a reason naming the missing Relation
// Storage declaration.
func TestAttributeCarriedParentKeyStaysPartialAndWhy(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)

	world, resolver := loadWorld(t)
	ensureTables(t, writer, world)
	seedRosterLines(t, writer)
	// seedRosterLines seeds courses; add enrollments for course 1.
	ctx := context.Background()
	if _, err := writer.ExecContext(ctx, `DELETE FROM public.school_enrollments`); err != nil {
		t.Fatalf("clear enrollments: %v", err)
	}
	if _, err := writer.ExecContext(ctx, `INSERT INTO public.school_enrollments (enrollment_id, course_id, student_id, grade, status) VALUES
		(1, 1, 101, 80.0, 'graded'),
		(2, 1, 102, 70.0, 'graded')`); err != nil {
		t.Fatalf("seed enrollments: %v", err)
	}

	tx, err := writer.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatalf("begin read-only transaction: %v", err)
	}
	defer tx.Rollback()
	executor := sqlquery.Executor{
		Provider:     environment.ProviderPostgres,
		Realizations: world.ContractQuerySQLRealizations,
		Runner:       postgresquery.Runner{DB: tx},
	}
	registry := driver.ContractQueryExecutorMap{}
	for _, binding := range world.ContractQueryExecutorBindings {
		binding := binding
		registry[driver.ContractQueryExecutorRuntimeKey{
			Environment: binding.Environment,
			Instance:    binding.Instance,
			Capability:  binding.Executor,
		}] = executor
	}
	source := courseSource(1)
	executed, err := resolver.ExecuteHeaderDetailContractQueryInEnvironment(
		ctx,
		core.MustCanonicalID("development"),
		core.MustCanonicalID("enrollments"),
		core.MustCanonicalID("enrollments.course_enrollments"),
		source,
		0,
		registry,
	)
	if err != nil {
		t.Fatalf("attribute-carried-key read failed: %v", err)
	}
	if len(executed.Execution.Result.Rows) != 2 {
		t.Fatalf("rows=%d, want 2", len(executed.Execution.Result.Rows))
	}

	qualification := resolver.QualifyHeaderDetailCoverage(executed.Execution.Resolution, environment.ProviderPostgres)
	if qualification.Complete {
		t.Fatalf("an attribute-carried parent key must not claim complete coverage")
	}

	// Independent read: the rows are real.
	var seen int
	rows, err := reader.Query(`SELECT enrollment_id FROM public.school_enrollments WHERE course_id=1 ORDER BY student_id`)
	if err != nil {
		t.Fatalf("independent read: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		seen++
	}
	if seen != 2 {
		t.Fatalf("independent read saw %d rows, want 2", seen)
	}

	t.Logf("U2 observed (attribute-carried key): the read with the accepted SQL shape and a covers declaration "+
		"stays partial (reason: %q); the parent key is the attribute mapping's write target, so no Relation Storage declaration backs it",
		qualification.Reason)
}

// TestReParentingThroughTheAttributePathBreaksACompleteClaim is the
// counterexample U2 asks for: if completeness were declared on the
// attribute-carried parent key, an attribute-level update of course_id moves a
// row out of the "every row" answer without any relation write. The same
// column serves the attribute mapping and the relation key, so the claim has
// no guard.
func TestReParentingThroughTheAttributePathBreaksACompleteClaim(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)

	world, resolver := loadWorld(t)
	ensureTables(t, writer, world)
	seedRosterLines(t, writer)
	ctx := context.Background()
	if _, err := writer.ExecContext(ctx, `DELETE FROM public.school_enrollments`); err != nil {
		t.Fatalf("clear enrollments: %v", err)
	}
	if _, err := writer.ExecContext(ctx, `INSERT INTO public.school_enrollments (enrollment_id, course_id, student_id, grade, status) VALUES
		(1, 1, 101, 80.0, 'graded'),
		(2, 1, 102, 70.0, 'graded')`); err != nil {
		t.Fatalf("seed enrollments: %v", err)
	}

	// The hypothetical complete claim's basis: every row of the relation keyed
	// by course_id=1. The attribute mapping's write target is the same column,
	// so an attribute update re-parents a row.
	if _, err := writer.ExecContext(ctx,
		`UPDATE public.school_enrollments SET course_id=2 WHERE enrollment_id=2`); err != nil {
		t.Fatalf("attribute-path re-parenting: %v", err)
	}

	// The claimed-complete answer for course 1 now misses a row the claim
	// swore to include, and the relation gained a row it never counted: the
	// basis (parent key equality) tracks whatever the attribute wrote last.
	var inOne, inTwo int
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=1`).Scan(&inOne); err != nil {
		t.Fatal(err)
	}
	if err := reader.QueryRow(`SELECT count(*) FROM public.school_enrollments WHERE course_id=2`).Scan(&inTwo); err != nil {
		t.Fatal(err)
	}
	if inOne != 1 || inTwo != 1 {
		t.Fatalf("the re-parenting did not move the row: course1=%d course2=%d", inOne, inTwo)
	}

	// The relation-owned pattern cannot do this: the roster_line's parent key
	// is not a mapped attribute, so no attribute update can rewrite it. Verify
	// the roster read still returns exactly its two rows for course 1.
	tx, err := writer.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatalf("begin read-only transaction: %v", err)
	}
	defer tx.Rollback()
	executor := sqlquery.Executor{
		Provider:     environment.ProviderPostgres,
		Realizations: world.ContractQuerySQLRealizations,
		Runner:       postgresquery.Runner{DB: tx},
	}
	registry := driver.ContractQueryExecutorMap{}
	for _, binding := range world.ContractQueryExecutorBindings {
		binding := binding
		registry[driver.ContractQueryExecutorRuntimeKey{
			Environment: binding.Environment,
			Instance:    binding.Instance,
			Capability:  binding.Executor,
		}] = executor
	}
	executed, err := resolver.ExecuteHeaderDetailContractQueryInEnvironment(
		ctx,
		core.MustCanonicalID("development"),
		core.MustCanonicalID("courses"),
		core.MustCanonicalID("courses.course_roster_lines"),
		courseSource(1),
		0,
		registry,
	)
	if err != nil {
		t.Fatalf("relation-owned read failed: %v", err)
	}
	qualification := resolver.QualifyHeaderDetailCoverage(executed.Execution.Resolution, environment.ProviderPostgres)
	if !qualification.Complete {
		t.Fatalf("the relation-owned read must stay complete: %s", qualification.Reason)
	}

	t.Logf("U2 observed (counterexample): an attribute update re-parented a row through the same column that would "+
		"carry the complete claim; the relation-owned key has no attribute write path, so its complete answer held "+
		"(basis %q)", qualification.Basis)
}
