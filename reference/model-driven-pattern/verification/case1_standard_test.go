package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/operations"
	"tei/internal/semantic/capabilityinvoke"
)

// TestStandardMasterMaintenance drives the derived standard operations of one
// master (school.student) through the bound capabilities into real PostgreSQL,
// then reads the stored state back through a second connection.
//
// This is case 1 of #1127: nothing about the table, the columns or the
// statements is authored for this route. The operation contract's attribute
// IDs, business key and expected-state rule are what the caller supplies; the
// Persistence Mapping is what decides the SQL.
func TestStandardMasterMaintenance(t *testing.T) {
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

	// The derived surface must actually offer the four operations this case
	// claims, with the expected-state concurrency and the declared rule.
	surface, err := operations.SurfaceWorkspace(fixtureWorkspace(t), applicationID)
	if err != nil {
		t.Fatalf("derive operation surface: %v", err)
	}
	kinds := map[string]operations.Operation{}
	for _, operation := range surface.Operations {
		if operation.Target == "school.student" {
			kinds[operation.Kind] = operation
		}
	}
	for _, kind := range []string{"list", "read", "create", "update"} {
		if _, ok := kinds[kind]; !ok {
			t.Fatalf("the surface does not derive %s for school.student; operations=%+v", kind, surface.Operations)
		}
	}
	if kinds["update"].Concurrency != "expected-state" {
		t.Fatalf("derived update concurrency=%q, want expected-state", kinds["update"].Concurrency)
	}
	if kinds["create"].Binding != "school.student.register" || kinds["update"].Binding != "school.student.save" {
		t.Fatalf("derived bindings are %q/%q", kinds["create"].Binding, kinds["update"].Binding)
	}
	if len(kinds["create"].Preconditions) != 1 || kinds["create"].Preconditions[0] != "school.student.score_positive" {
		t.Fatalf("derived create preconditions=%v", kinds["create"].Preconditions)
	}

	adapter := newStandardAdapter(world, writer)
	bindings := standardBindings{adapter: adapter}
	mapping, err := adapter.mapForData("school.student")
	if err != nil {
		t.Fatalf("resolve the student persistence mapping: %v", err)
	}

	// list: generated SELECT ordered by the business key.
	students, err := adapter.listStudents(context.Background())
	if err != nil {
		t.Fatalf("generated list failed: %v", err)
	}
	if len(students) != 6 {
		t.Fatalf("generated list returned %d rows, want 6", len(students))
	}
	// The seed is a handwritten INSERT, so the order and values here are an
	// independent oracle for what the standard path reads.
	if students[0].StudentID != 101 || students[0].FullName != "Sato" || students[0].Status != "enrolled" {
		t.Fatalf("first listed row=%+v", students[0])
	}

	// create: generated INSERT through the declared create binding.
	created, err := resolver.InvokeCapability(
		context.Background(), applicationID, "school.student.register", bindings,
		registerRequest{StudentID: 301, ClassID: 1, FullName: "Kobayashi", Score: "66.5", Status: "enrolled"},
	)
	if err != nil {
		t.Fatalf("standard create is an execution error: %v", err)
	}
	if created.Result.Mode != capabilityinvoke.ResultOutcome || created.Result.Outcome != "created" {
		t.Fatalf("standard create result=%+v", created.Result)
	}
	if created.Binding.Binding.Identity() != "roster/school.student.register" {
		t.Fatalf("create ran binding %s", created.Binding.Binding.Identity())
	}
	// Independent read: a second pool, not the writer and not the response.
	var storedName, storedStatus string
	if err := reader.QueryRow(
		`SELECT full_name, status FROM `+mapping.Table+` WHERE `+columnOrFail(t, mapping, "school.student.student_id")+`=301`,
	).Scan(&storedName, &storedStatus); err != nil {
		t.Fatalf("independent read after create: %v", err)
	}
	if storedName != "Kobayashi" || storedStatus != "enrolled" {
		t.Fatalf("independent read after create=%q/%q", storedName, storedStatus)
	}

	// A second create of the same business key is the declared business
	// outcome "duplicate", not an execution error.
	duplicate, err := resolver.InvokeCapability(
		context.Background(), applicationID, "school.student.register", bindings,
		registerRequest{StudentID: 301, ClassID: 1, FullName: "Kobayashi", Score: "66.5", Status: "enrolled"},
	)
	if err != nil {
		t.Fatalf("duplicate create is an execution error: %v", err)
	}
	if duplicate.Result.Outcome != "duplicate" {
		t.Fatalf("duplicate create outcome=%q", duplicate.Result.Outcome)
	}
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM ` + mapping.Table + ` WHERE ` +
		columnOrFail(t, mapping, "school.student.student_id") + `=301`).Scan(&count); err != nil {
		t.Fatalf("independent count: %v", err)
	}
	if count != 1 {
		t.Fatalf("duplicate create left %d rows", count)
	}

	// update: generated expected-state CAS through the declared update binding.
	before, err := adapter.readStudent(context.Background(), 301)
	if err != nil {
		t.Fatalf("generated read failed: %v", err)
	}
	saved, err := resolver.InvokeCapability(
		context.Background(), applicationID, "school.student.save", bindings,
		saveRequest{StudentID: 301, ExpectedStatus: before.Status, NewStatus: "suspended"},
	)
	if err != nil {
		t.Fatalf("standard expected-state update is an execution error: %v", err)
	}
	if saved.Result.Outcome != "saved" {
		t.Fatalf("standard update outcome=%q", saved.Result.Outcome)
	}
	if err := reader.QueryRow(`SELECT status FROM ` + mapping.Table + ` WHERE ` +
		columnOrFail(t, mapping, "school.student.student_id") + `=301`).Scan(&storedStatus); err != nil {
		t.Fatalf("independent read after update: %v", err)
	}
	if storedStatus != "suspended" {
		t.Fatalf("independent read after update=%q", storedStatus)
	}

	// The consumed expected state cannot be replayed: the second writer sees a
	// conflict and the stored row does not change.
	conflict, err := resolver.InvokeCapability(
		context.Background(), applicationID, "school.student.save", bindings,
		saveRequest{StudentID: 301, ExpectedStatus: before.Status, NewStatus: "suspended"},
	)
	if err != nil {
		t.Fatalf("conflicting update is an execution error: %v", err)
	}
	if conflict.Result.Outcome != "conflict" {
		t.Fatalf("replayed expected state outcome=%q", conflict.Result.Outcome)
	}
	if err := reader.QueryRow(`SELECT status FROM ` + mapping.Table + ` WHERE ` +
		columnOrFail(t, mapping, "school.student.student_id") + `=301`).Scan(&storedStatus); err != nil {
		t.Fatalf("independent read after conflict: %v", err)
	}
	if storedStatus != "suspended" {
		t.Fatalf("a refused update changed the row to %q", storedStatus)
	}

	// Record the limit this case cannot remove: the derived update names the
	// business key and the expected-state rule, but not which attributes may
	// change. This route takes that scope from the Contract's
	// `write school.student.status`, which is a declaration outside the
	// operation surface. See reference/model-driven-pattern/README.md.
	t.Logf("case 1 unsupported: derived update carries no writable-attribute scope; "+
		"it comes from the Contract declaration (mapping=%s)", mapping.ID)
}

// columnOrFail is a test-only convenience: it stops the case when the mapping
// loses the column the assertion needs, instead of compiling a broken statement.
func columnOrFail(t *testing.T, mapping persistence.Mapping, attribute string) string {
	t.Helper()
	column, ok := columnFor(mapping, core.MustCanonicalID(attribute))
	if !ok {
		t.Fatalf("mapping %s lost column for %s", mapping.ID, attribute)
	}
	return column
}
