package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/environment"
)

// TestRelationOwnedParentKeyGetsCompleteCoverage closes U2 for the shape that can
// actually be claimed complete: the relation's parent key is stored by the
// relation itself (Relation Storage), the SQL is a plain single-table read by
// that key, and the binding states it returns every row. The derived surface and
// the coverage qualifier then agree instead of reporting `partial`.
//
// The pinned contrast is in case5/limits: a parent key that duplicates a semantic
// attribute column cannot be declared as Relation Storage, and a window function
// or LIMIT is not the accepted read shape, so those stay `partial`.
func TestRelationOwnedParentKeyGetsCompleteCoverage(t *testing.T) {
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
	// The courses application owns this header-detail pattern.
	source := courseSource(1)
	executed, err := resolver.ExecuteHeaderDetailContractQueryInEnvironment(
		ctx,
		core.MustCanonicalID("development"),
		core.MustCanonicalID("courses"),
		core.MustCanonicalID("courses.course_roster_lines"),
		source,
		0,
		registry,
	)
	if err != nil {
		t.Fatalf("relation-owned-key read failed: %v", err)
	}
	if len(executed.Execution.Result.Rows) != 2 {
		t.Fatalf("rows=%d, want 2", len(executed.Execution.Result.Rows))
	}

	// The declarative coverage must now be complete: the SQL is the accepted
	// shape, the mapping declares the relation storage, and the binding states
	// every row.
	qualification := resolver.QualifyHeaderDetailCoverage(executed.Execution.Resolution, environment.ProviderPostgres)
	if !qualification.Complete {
		t.Fatalf("a plain relation read was not qualified complete: %s", qualification.Reason)
	}

	// Independent read: the same rows by a handwritten statement.
	rows, err := reader.Query(`SELECT roster_line_id, student_id FROM public.school_roster_lines WHERE course_id=1 ORDER BY student_id`)
	if err != nil {
		t.Fatalf("independent read: %v", err)
	}
	defer rows.Close()
	var seen int
	for rows.Next() {
		var id, student int64
		if err := rows.Scan(&id, &student); err != nil {
			t.Fatalf("independent scan: %v", err)
		}
		seen++
	}
	if seen != 2 {
		t.Fatalf("independent read saw %d rows, want 2", seen)
	}

	t.Logf("U2 observed (relation-owned key): coverage complete with basis %q; "+
		"a window function, LIMIT, or a parent key that duplicates an attribute column stays partial", qualification.Basis)
}

// seedRosterLines seeds one course and its two roster lines by hand.
func seedRosterLines(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	for _, statement := range []string{
		`DELETE FROM public.school_roster_lines`,
		`DELETE FROM public.school_courses`,
		`INSERT INTO public.school_courses (course_id, course_name) VALUES (1, 'Algebra'), (2, 'Geometry')`,
		`INSERT INTO public.school_roster_lines (roster_line_id, course_id, student_id, grade, status) VALUES
			(1, 1, 101, 90.0, 'graded'),
			(2, 1, 102, 85.0, 'graded'),
			(3, 2, 201, 70.0, 'graded')`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed roster fixture: %v", err)
		}
	}
}

// courseSource builds the mapped source row a header-detail read starts from.
func courseSource(courseID int64) queryresult.MappedResult {
	return queryresult.MappedResult{
		Columns: []queryresult.Column{
			{Raw: "course_id", Attribute: core.MustCanonicalID("school.course.course_id")},
		},
		Rows: [][]any{{courseID}},
	}
}
