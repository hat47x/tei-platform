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
	"tei/internal/ir"
)

// TestRankingNativeSQLThenStandardUpdate is case 2 of #1127: a complex read that
// only Native SQL can express (a window-function rank over the class) is declared
// through the same Contract Query surface the standard operations use, and the
// update that follows it still runs through the derived standard operation.
//
// The read is executed exactly as the product CLI executes it: the Environment
// selects the Database instance, the Contract Query binding selects the executor
// capability, and the SQL realization supplies the statement. The expected
// ranking below is handwritten, so the test does not trust the SQL it is checking.
func TestRankingNativeSQLThenStandardUpdate(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)

	world, resolver := loadWorld(t)
	ensureTables(t, writer, world)
	seedFixture(t, writer)

	// Execute the ranking Contract Query through the Environment composition,
	// with the read-only transaction the product CLI uses.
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
	executed, err := resolver.ExecuteHeaderDetailContractQueryInEnvironment(
		ctx,
		core.MustCanonicalID("development"),
		core.MustCanonicalID(applicationID),
		core.MustCanonicalID("roster.class_roster"),
		classSource(1),
		0,
		registry,
	)
	if err != nil {
		t.Fatalf("ranking Contract Query execution failed: %v", err)
	}
	if len(executed.Execution.Result.Rows) != 4 {
		t.Fatalf("ranked rows=%d, want 4", len(executed.Execution.Result.Rows))
	}

	// The handwritten oracle: class 1 scores are 92.0, 92.0, 80.5, 55.0. A tie
	// is broken by student id, so the returned order must be 102, 103, 101, 104.
	//
	// The rank itself is NOT a returned attribute. Since a read may only return
	// columns the Desired Schema creates (#4359), the ranking is carried by the
	// SQL's ORDER BY over the window expression, and the typed result stays the
	// stored columns. The ordering is what this case proves.
	wantOrder := []int64{102, 103, 101, 104}
	if len(executed.Execution.Result.Rows) != len(wantOrder) {
		t.Fatalf("ranked rows=%d, want %d", len(executed.Execution.Result.Rows), len(wantOrder))
	}
	for i, row := range executed.Execution.Result.Rows {
		studentID := attributeInt64(t, row.Attributes, "school.student.student_id")
		if studentID != wantOrder[i] {
			t.Fatalf("row %d student=%d, want %d (order comes from the window expression)", i, studentID, wantOrder[i])
		}
	}
	// The rank column is not stored, so the ordering cannot have come from stored data.
	if _, ok := columnOrEmpty(world, "school_core.student", "school.student.rank"); ok {
		t.Fatal("the persistence mapping stores school.student.rank, so the ordering could come from stored data")
	}

	// Independent read: the same ranking recomputed by a separate handwritten
	// statement on a second connection must agree with the Contract Query.
	var directOrder []int64
	directRows, err := reader.QueryContext(ctx,
		`SELECT student_id FROM public.school_students WHERE class_id=1 ORDER BY score DESC, student_id`)
	if err != nil {
		t.Fatalf("independent ranking read: %v", err)
	}
	defer directRows.Close()
	for directRows.Next() {
		var studentID int64
		if err := directRows.Scan(&studentID); err != nil {
			t.Fatalf("independent ranking scan: %v", err)
		}
		directOrder = append(directOrder, studentID)
	}
	if len(directOrder) != 4 || directOrder[0] != 102 || directOrder[1] != 103 ||
		directOrder[2] != 101 || directOrder[3] != 104 {
		t.Fatalf("independent ranking=%v", directOrder)
	}

	// Coverage: the declared relation is `school.class.students`, and the SQL
	// this case runs is a window function. Qualification must not call that
	// complete. The reason is a limit of this route, and it is recorded here.
	qualification := resolver.QualifyHeaderDetailCoverage(executed.Execution.Resolution, environment.ProviderPostgres)
	if qualification.Complete {
		t.Fatal("a window-function read was qualified as complete relation coverage")
	}
	t.Logf("case 2 unsupported: relation coverage is partial (%s): %s", qualification.Basis, qualification.Reason)

	// The standard update still runs through the derived operation and its
	// declared binding, on the row the ranking just read.
	adapter := newStandardAdapter(world, writer)
	bindings := standardBindings{adapter: adapter}
	top, err := adapter.readStudent(ctx, 102)
	if err != nil {
		t.Fatalf("generated read of the top-ranked student: %v", err)
	}
	saved, err := resolver.InvokeCapability(
		ctx, applicationID, "school.student.save", bindings,
		saveRequest{StudentID: top.StudentID, ExpectedStatus: top.Status, NewStatus: "suspended"},
	)
	if err != nil {
		t.Fatalf("standard update after the ranking read failed: %v", err)
	}
	if saved.Result.Outcome != "saved" {
		t.Fatalf("standard update outcome=%q", saved.Result.Outcome)
	}
	var status string
	if err := reader.QueryRow(`SELECT status FROM public.school_students WHERE student_id=102`).Scan(&status); err != nil {
		t.Fatalf("independent read after update: %v", err)
	}
	if status != "suspended" {
		t.Fatalf("independent read after update=%q", status)
	}

	// A stale expected state is still a business conflict on this route, so the
	// Native SQL read does not weaken the standard update's concurrency rule.
	conflict, err := resolver.InvokeCapability(
		ctx, applicationID, "school.student.save", bindings,
		saveRequest{StudentID: top.StudentID, ExpectedStatus: top.Status, NewStatus: "suspended"},
	)
	if err != nil {
		t.Fatalf("conflicting update is an execution error: %v", err)
	}
	if conflict.Result.Outcome != "conflict" {
		t.Fatalf("replayed expected state outcome=%q", conflict.Result.Outcome)
	}
}

// attributeInt64 reads one typed attribute out of a Contract Query row. The
// value's JSON shape is provider-supplied, so the conversion is explicit and
// a failure is reported rather than silently defaulted.
func attributeInt64(t *testing.T, attributes map[core.CanonicalID]any, attribute string) int64 {
	t.Helper()
	value, ok := attributes[core.MustCanonicalID(attribute)]
	if !ok {
		t.Fatalf("row has no %s", attribute)
	}
	switch typed := value.(type) {
	case int64:
		return typed
	case int32:
		return int64(typed)
	case int:
		return int64(typed)
	case float64:
		return int64(typed)
	default:
		t.Fatalf("attribute %s has type %T, not an integer", attribute, value)
		return 0
	}
}

// columnOrEmpty reports whether one semantic attribute of one persistence
// mapping has a stored column. It reads the loaded World directly, so a missing
// column is visible without guessing at SQL.
func columnOrEmpty(world ir.World, mappingID, attribute string) (string, bool) {
	for _, mapping := range world.Persistence {
		if mapping.ID != core.MustCanonicalID(mappingID) {
			continue
		}
		return columnFor(mapping, core.MustCanonicalID(attribute))
	}
	return "", false
}
