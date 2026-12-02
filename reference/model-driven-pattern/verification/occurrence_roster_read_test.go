package mdpverify

import (
	"context"
	"database/sql"
	"math/big"
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/environment"
)

// TestParallelRosterOccurrencesReadByKey uses the existing authored roster
// contract and real Reader. Course and student values are deliberately equal;
// only the roster-line key distinguishes the two observations. This is a
// prerequisite of RQ-011, not evidence of an authorized attribute write or UI.
func TestParallelRosterOccurrencesReadByKey(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)
	world, resolver := loadWorld(t)
	ensureTables(t, writer, world)
	seedRosterLines(t, writer)
	ctx := context.Background()

	// Fixture setup only: the other course still has its own row. No product
	// update or rule enforcement is asserted by this direct SQL.
	if _, err := writer.ExecContext(ctx, `UPDATE public.school_roster_lines
		SET student_id=101 WHERE roster_line_id=2`); err != nil {
		t.Fatal(err)
	}
	type observation struct {
		Student int64
		Grade   string
		Status  string
	}
	// Independently authored expectation, not derived from query output.
	want := map[int64]observation{
		1: {101, "90", "graded"},
		2: {101, "85", "graded"},
	}
	decimal := func(raw any) string {
		t.Helper()
		var value string
		switch v := raw.(type) {
		case string:
			value = v
		case []byte:
			value = string(v)
		default:
			t.Fatalf("unexpected decimal representation %T", raw)
		}
		r, ok := new(big.Rat).SetString(value)
		if !ok {
			t.Fatalf("invalid exact decimal %q", value)
		}
		return r.RatString()
	}
	assertObservations := func(label string, got map[int64]observation) {
		t.Helper()
		for id, expected := range want {
			actual, ok := got[id]
			if !ok || actual != expected {
				t.Errorf("%s: roster_line_id=%d expected=%+v observed=%+v present=%v", label, id, expected, actual, ok)
			}
		}
		for id := range got {
			if _, ok := want[id]; !ok {
				t.Errorf("%s: unexpected roster_line_id=%d", label, id)
			}
		}
	}

	tx, err := writer.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	executor := sqlquery.Executor{
		Provider:     environment.ProviderPostgres,
		Realizations: world.ContractQuerySQLRealizations,
		Runner:       postgresquery.Runner{DB: tx},
	}
	registry := driver.ContractQueryExecutorMap{}
	for _, binding := range world.ContractQueryExecutorBindings {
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
		t.Fatal(err)
	}
	qualification := resolver.QualifyHeaderDetailCoverage(executed.Execution.Resolution, environment.ProviderPostgres)
	if !qualification.Complete {
		t.Fatalf("relation coverage not complete: %s", qualification.Reason)
	}
	result := executed.Execution.Result
	// The Resolver reports Semantic rows keyed by Canonical ID, so the mapping
	// is checked by reading the keys the executed Query declared, not by a
	// positional column table.
	expectedAttributes := []core.CanonicalID{
		core.MustCanonicalID("school.roster_line.roster_line_id"),
		core.MustCanonicalID("school.roster_line.student_id"),
		core.MustCanonicalID("school.roster_line.grade"),
		core.MustCanonicalID("school.roster_line.status"),
	}
	if len(result.Rows) != 2 {
		t.Fatalf("mapped rows=%d, want the two authored roster lines", len(result.Rows))
	}
	for index, row := range result.Rows {
		if len(row.Attributes) != len(expectedAttributes) {
			t.Fatalf("row %d carries %d attributes, want %d", index, len(row.Attributes), len(expectedAttributes))
		}
		for _, attribute := range expectedAttributes {
			if _, ok := row.Attributes[attribute]; !ok {
				t.Fatalf("row %d does not carry %s", index, attribute)
			}
		}
	}
	mapped := map[int64]observation{}
	for _, row := range result.Rows {
		id, idOK := row.Attributes[expectedAttributes[0]].(int64)
		student, studentOK := row.Attributes[expectedAttributes[1]].(int64)
		status, statusOK := row.Attributes[expectedAttributes[3]].(string)
		if !idOK || !studentOK || !statusOK {
			t.Fatalf("unexpected mapped row types: %T %T %T",
				row.Attributes[expectedAttributes[0]], row.Attributes[expectedAttributes[1]], row.Attributes[expectedAttributes[3]])
		}
		if _, duplicate := mapped[id]; duplicate {
			t.Fatalf("duplicate mapped roster_line_id=%d", id)
		}
		mapped[id] = observation{student, decimal(row.Attributes[expectedAttributes[2]]), status}
	}
	assertObservations("mapped query", mapped)

	// A second pool and a handwritten query establish the stored facts, not
	// the result reported by the Resolver. Do not rely on row ordering: the
	// authored query orders by student_id, which ties for these two rows.
	rows, err := reader.Query(`SELECT roster_line_id, student_id, grade::text, status
		FROM public.school_roster_lines WHERE course_id=1 ORDER BY roster_line_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	observed := map[int64]observation{}
	for rows.Next() {
		var id, student int64
		var grade, status string
		if err := rows.Scan(&id, &student, &grade, &status); err != nil {
			t.Fatal(err)
		}
		if _, duplicate := observed[id]; duplicate {
			t.Fatalf("duplicate stored roster_line_id=%d", id)
		}
		observed[id] = observation{student, decimal(grade), status}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	assertObservations("independent reader", observed)
}
