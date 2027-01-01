package standardadapter_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/standardadapter"
)

// These tests fix what the generic adapter writes, using an expectation written
// from the declarations rather than read back from the adapter's answer.
//
// The World below is a small hand-built one so the expectation cannot be
// inherited from a fixture nobody re-read: one Data, one table, one create
// capability and one update capability. The SQLite file and its row contents
// are the observation, read through a second connection that the adapter never
// uses.

// testWorld declares one Data with a primary key and two effects. It is written
// by hand, not loaded from a fixture, so the test states what it expects rather
// than borrowing another file's assumptions.
// testWorld declares one Application whose Database Contract writes exactly one
// attribute of the Data, one create capability, one update capability bound to
// that application, and one persistence mapping.
//
// The Database Contract matters: an update's writable scope is derived from
// `write <attribute>` in the Contract the Application requires, not from what a
// caller happens to send. This world mirrors the reference workspace's `roster`
// application, which is the only one there that derives a scope (writing
// `school.student.status`); its `courses` and `enrollments` neighbours derive
// none and must therefore be refused.
//
// The Status attribute is the writable one; FullName and Score are stored but
// not writable, so a test can prove the adapter refuses to change them.
func testWorld() ir.World {
	return ir.World{
		Applications: []application.Application{{
			ID:           "roster",
			SemanticUses: []core.CanonicalID{"school"},
			Databases: []application.DatabaseRequirement{{
				Alias:          "school",
				TargetDatabase: "school_core",
				Access:         "read-write",
				RequiredContracts: []database.ContractRequirement{{
					ContractID:      "school_core.student",
					CompatibleMajor: 1,
				}},
			}},
		}},
		Semantics: []semantic.Namespace{{
			ID: "school",
			Data: []semantic.Data{{
				ID: "school.student",
				Attributes: []semantic.Attribute{
					{ID: "school.student.student_id", TypeRef: "std.identifier"},
					{ID: "school.student.full_name", TypeRef: "std.text"},
					{ID: "school.student.score", TypeRef: "std.integer"},
					{ID: "school.student.status", TypeRef: "std.code"},
				},
			}},
			Capabilities: []semantic.Capability{
				{
					ID:     "school.student.register",
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "school.student"},
				},
				{
					ID: "school.student.save",
					// The surface binds a capability to this Data only when the
					// capability names it in an input or output. Without this the
					// derivation leaves binding empty and the adapter refuses.
					Inputs: []semantic.Parameter{{Name: "student", Type: "school.student"}},
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.student"},
				},
			},
		}},
		// The Contract is what declares the writable attribute. Without it the
		// derivation reports updateScope.derived=false and the adapter refuses.
		Databases: []database.Database{{
			ID: "school_core",
			Contracts: []database.Contract{{
				ID:      "school_core.student",
				Version: database.ContractVersion{Major: 1},
				Reads:   []core.CanonicalID{"school.student"},
				Writes:  []core.CanonicalID{"school.student.status"},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "school_core.student",
			Database:     "school_core",
			SemanticData: "school.student",
			Table:        "students",
			Columns: []persistence.ColumnMapping{
				{Attribute: "school.student.student_id", Column: "student_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "school.student.full_name", Column: "full_name", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "school.student.score", Column: "score", Storage: persistence.StorageInt64, Nullability: persistence.Optional},
				{Attribute: "school.student.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
			},
			PrimaryKey: []core.CanonicalID{"school.student.student_id"},
		}},
		Bindings: []realization.CustomGoBinding{{
			Application: "roster",
			Capability:  "school.student.save",
		}},
	}
}

// openTestDatabase creates the table the mapping declares and returns two
// independent handles: one the adapter writes through, one the test reads
// through. Keeping them separate is what makes "the write reached the database"
// an observation instead of a restatement of the adapter's return value.
func openTestDatabase(t *testing.T) (writer, reader *sql.DB, path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "standard_adapter.db")
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	// A second handle is what makes the observation independent: the adapter
	// only ever uses the writer, so a value read here came from the database.
	var openErr error
	reader, openErr = sql.Open("sqlite", path)
	if openErr != nil {
		t.Fatalf("open reader: %v", openErr)
	}
	t.Cleanup(func() { reader.Close() })

	// The columns and their nullability mirror the mapping above. The test
	// writes this DDL itself rather than asking the model to generate it, so a
	// change to the generator cannot silently change what this test proves.
	if _, err := writer.Exec(`CREATE TABLE students (
		student_id INTEGER PRIMARY KEY,
		full_name TEXT NOT NULL,
		score INTEGER,
		status TEXT
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	return writer, reader, path
}

func newAdapter(t *testing.T, writer *sql.DB) *standardadapter.Adapter {
	t.Helper()
	adapter, err := standardadapter.New(testWorld(), writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	return adapter
}

// TestCreateWritesTheRowTheMappingDeclares is the create half: the call reports
// `created`, and an independent read sees exactly the values the input carried.
func TestCreateWritesTheRowTheMappingDeclares(t *testing.T) {
	writer, reader, _ := openTestDatabase(t)
	adapter := newAdapter(t, writer)

	result, err := adapter.Invoke(context.Background(), "school.student.register", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.full_name":  "Ada Lovelace",
		"school.student.score":      int64(91),
	})
	if err != nil {
		t.Fatalf("create must complete: %v", err)
	}
	if result.Mode != capabilityinvoke.ResultOutcome || result.Outcome != standardadapter.OutcomeCreated {
		t.Fatalf("create outcome=%s/%s, want outcome/%s", result.Mode, result.Outcome, standardadapter.OutcomeCreated)
	}

	// The independent read is the assertion that matters: the row exists and
	// its values are the ones the caller supplied, not a default or a zero.
	var fullName string
	var score int64
	var status sql.NullString
	if err := reader.QueryRow(`SELECT full_name, score, status FROM students WHERE student_id = 1`).
		Scan(&fullName, &score, &status); err != nil {
		t.Fatalf("independent read after create: %v", err)
	}
	if fullName != "Ada Lovelace" || score != 91 {
		t.Fatalf("stored row = (%q, %d), want (\"Ada Lovelace\", 91)", fullName, score)
	}
}

// TestCreateRefusesADuplicateKeyAsABusinessOutcome fixes that a unique
// violation is the declared `duplicate` outcome, not an execution error, and
// that the first row is unchanged.
func TestCreateRefusesADuplicateKeyAsABusinessOutcome(t *testing.T) {
	writer, reader, _ := openTestDatabase(t)
	adapter := newAdapter(t, writer)

	first := map[string]any{
		"school.student.student_id": int64(1),
		"school.student.full_name":  "Ada Lovelace",
		"school.student.score":      int64(91),
	}
	if _, err := adapter.Invoke(context.Background(), "school.student.register", first); err != nil {
		t.Fatalf("first create: %v", err)
	}

	second := map[string]any{
		"school.student.student_id": int64(1),
		"school.student.full_name":  "Grace Hopper",
		"school.student.score":      int64(88),
	}
	result, err := adapter.Invoke(context.Background(), "school.student.register", second)
	if err != nil {
		t.Fatalf("a duplicate key must be an outcome, not an execution error: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeDuplicate {
		t.Fatalf("duplicate outcome=%s, want %s", result.Outcome, standardadapter.OutcomeDuplicate)
	}

	var fullName string
	if err := reader.QueryRow(`SELECT full_name FROM students WHERE student_id = 1`).Scan(&fullName); err != nil {
		t.Fatalf("independent read after duplicate: %v", err)
	}
	if fullName != "Ada Lovelace" {
		t.Fatalf("a refused duplicate changed the row: %q", fullName)
	}
}

// TestUpdateChangesTheNamedColumnAndIsObserved is the update half: only the
// column the input names changes, and an independent read sees the new value.
func TestUpdateChangesTheNamedColumnAndIsObserved(t *testing.T) {
	writer, reader, _ := openTestDatabase(t)
	adapter := newAdapter(t, writer)

	if _, err := adapter.Invoke(context.Background(), "school.student.register", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.full_name":  "Ada Lovelace",
		"school.student.score":      int64(91),
	}); err != nil {
		t.Fatalf("seed create: %v", err)
	}

	// Only school.student.status is writable: the Application's Database Contract
	// declares `write school.student.status`. The expectation comes from that
	// declaration, not from what the adapter happens to accept.
	result, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id":      int64(1),
		"school.student.status":          "active",
		"expected:school.student.status": nil,
	})
	if err != nil {
		t.Fatalf("update must complete: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeUpdated {
		t.Fatalf("update outcome=%s, want %s", result.Outcome, standardadapter.OutcomeUpdated)
	}

	var fullName string
	var score int64
	var status sql.NullString
	if err := reader.QueryRow(`SELECT full_name, score, status FROM students WHERE student_id = 1`).
		Scan(&fullName, &score, &status); err != nil {
		t.Fatalf("independent read after update: %v", err)
	}
	// The writable column changed; the columns the input did not name did not.
	if !status.Valid || status.String != "active" {
		t.Fatalf("status=%v, want active", status)
	}
	if score != 91 {
		t.Fatalf("score=%d, want the seeded 91", score)
	}
	if fullName != "Ada Lovelace" {
		t.Fatalf("an unnamed column changed: full_name=%q", fullName)
	}
}

// TestAColumnOutsideTheDerivedScopeIsRefused is the conformance check this
// contract makes necessary. The Application writes only `school.student.status`,
// so a caller that sends `score` is asking to change a field the model never
// declared writable. Reporting success there would be a silent widening.
func TestAColumnOutsideTheDerivedScopeIsRefused(t *testing.T) {
	writer, _, _ := openTestDatabase(t)
	adapter := newAdapter(t, writer)
	if _, err := adapter.Invoke(context.Background(), "school.student.register", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.full_name":  "Ada Lovelace",
		"school.student.score":      int64(91),
	}); err != nil {
		t.Fatalf("seed create: %v", err)
	}
	_, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.score":      int64(95), // outside the derived scope
	})
	if err == nil {
		t.Fatal("a column outside the derived update scope must be refused")
	}
	if !strings.Contains(err.Error(), "outside the derived update scope") &&
		!strings.Contains(err.Error(), "does not include") {
		t.Fatalf("the refusal must name the scope: %v", err)
	}
}

// worldWithSecondMapping makes the roster application reach school.student
// through two persistence mappings, so its operation contract cannot be built.
func worldWithSecondMapping() ir.World {
	world := testWorld()
	// The second mapping lives in another Database the Application reaches by alias.
	second := world.Persistence[0]
	second.ID = "school_archive.student"
	second.Database = "school_archive"
	second.Table = "students_archive"
	world.Persistence = append(world.Persistence, second)
	world.Applications[0].Databases = append(world.Applications[0].Databases, application.DatabaseRequirement{
		Alias:          "archive",
		TargetDatabase: "school_archive",
		Access:         "read-write",
		RequiredContracts: []database.ContractRequirement{{
			ContractID:      "school_archive.student",
			CompatibleMajor: 1,
		}},
	})
	world.Databases = append(world.Databases, database.Database{
		ID: "school_archive",
		Contracts: []database.Contract{{
			ID:      "school_archive.student",
			Version: database.ContractVersion{Major: 1},
			Reads:   []core.CanonicalID{"school.student"},
			Writes:  []core.CanonicalID{"school.student.status"},
		}},
	})

	return world
}

// TestUpdateRefusalNamesWhyNoContractCouldBeBuilt fixes that the refusal keeps
// the cause. A Data stored by two persistence mappings makes the operation
// contract unbuildable ("more than one persistence mapping"); the adapter still
// refuses to write, and the error now says why instead of only "derives no
// writable scope".
func TestUpdateRefusalNamesWhyNoContractCouldBeBuilt(t *testing.T) {
	world := worldWithSecondMapping()
	writer, reader, _ := openTestDatabase(t)
	if _, err := writer.Exec(`INSERT INTO students (student_id, full_name, status) VALUES (1, 'Ada Lovelace', 'active')`); err != nil {
		t.Fatalf("seed row: %v", err)
	}
	adapter, err := standardadapter.New(world, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	_, err = adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.status":     "graduated",
	})
	if err == nil {
		t.Fatal("a Data with two persistence mappings has no contract, so the update must be refused")
	}
	for _, want := range []string{
		"the operation contract derives no writable scope",
		"will not infer a write scope from the caller's input",
		"more than one persistence mapping",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal must contain %q: %v", want, err)
		}
	}
	var status string
	if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if status != "active" {
		t.Fatalf("a refused update must not write: status = %q, want %q", status, "active")
	}
}

// TestUpdateRefusalKeepsAnUnbuildableOperationWhenAnotherDerivesAScope fixes
// that an operation whose contract cannot be built makes the capability
// ambiguous even though another application bound to it derives {status}.
func TestUpdateRefusalKeepsAnUnbuildableOperationWhenAnotherDerivesAScope(t *testing.T) {
	world := worldWithSecondMapping()
	ledger := world.Applications[0]
	ledger.ID = "ledger"
	ledger.Databases = world.Applications[0].Databases[:1]
	world.Applications = append(world.Applications, ledger)
	world.Bindings = append(world.Bindings, realization.CustomGoBinding{Application: "ledger", Capability: "school.student.save"})
	if _, err := operations.BuildOperationContract(world, "ledger", "ledger.update.school.student"); err != nil {
		t.Fatalf("the second application must still derive a scope: %v", err)
	}

	writer, reader, _ := openTestDatabase(t)
	if _, err := writer.Exec(`INSERT INTO students (student_id, full_name, status) VALUES (1, 'Ada Lovelace', 'active')`); err != nil {
		t.Fatalf("seed row: %v", err)
	}
	adapter, err := standardadapter.New(world, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	_, err = adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.status":     "graduated",
	})
	if err == nil {
		t.Fatal("an unbuildable bound operation must refuse the update")
	}
	for _, want := range []string{
		"operation roster.update.school.student",
		"more than one persistence mapping",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal must contain %q: %v", want, err)
		}
	}
	var status string
	if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if status != "active" {
		t.Fatalf("a refused update must not write: status = %q, want active", status)
	}
}

// TestUpdateRefusalKeepsTheUnderivedScopeReason covers the other refusal:
// the operation contract exists, but its required Contract declares no writes.
func TestUpdateRefusalKeepsTheUnderivedScopeReason(t *testing.T) {
	world := testWorld()
	world.Databases[0].Contracts[0].Writes = nil
	const wantReason = "no required Contract of the target Datasource declares a writable attribute"
	contract, err := operations.BuildOperationContract(world, "roster", "roster.update.school.student")
	if err != nil {
		t.Fatalf("the operation contract must still build: %v", err)
	}
	if contract.Binding != "school.student.save" || contract.UpdateScope == nil ||
		contract.UpdateScope.Derived || !strings.Contains(contract.UpdateScope.Reason, wantReason) {
		t.Fatalf("expected the bound update with an underived scope: %+v", contract)
	}

	writer, reader, _ := openTestDatabase(t)
	if _, err := writer.Exec(`INSERT INTO students (student_id, full_name, status) VALUES (1, 'Ada Lovelace', 'active')`); err != nil {
		t.Fatalf("seed row: %v", err)
	}
	adapter, err := standardadapter.New(world, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	_, err = adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.status":     "graduated",
	})
	if err == nil {
		t.Fatal("an underived scope must refuse the update")
	}
	for _, want := range []string{
		"the operation contract derives no writable scope",
		wantReason,
		"will not infer a write scope from the caller's input",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal must contain %q: %v", want, err)
		}
	}
	var status string
	if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil {
		t.Fatalf("independent read after refusal: %v", err)
	}
	if status != "active" {
		t.Fatalf("a refused update must not write: status = %q, want active", status)
	}
}

// TestUpdateWithExpectedStateRefusesAStaleCaller fixes the contract's
// `concurrency: expected-state`: a caller that states the value it read gets a
// `conflict` when the stored value moved, and the row keeps the other writer's
// value. This is the refusal the design record says must not be dropped.
func TestUpdateWithExpectedStateRefusesAStaleCaller(t *testing.T) {
	writer, reader, _ := openTestDatabase(t)
	adapter := newAdapter(t, writer)

	if _, err := adapter.Invoke(context.Background(), "school.student.register", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.full_name":  "Ada Lovelace",
		"school.student.score":      int64(91),
	}); err != nil {
		t.Fatalf("seed create: %v", err)
	}

	// A second writer moves the writable value.
	if _, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id":      int64(1),
		"school.student.status":          "active",
		"expected:school.student.status": nil,
	}); err != nil {
		t.Fatalf("second writer: %v", err)
	}

	// The stale caller still believes it read nothing there. It must not overwrite.
	result, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id":      int64(1),
		"school.student.status":          "archived",
		"expected:school.student.status": "pending",
	})
	if err != nil {
		t.Fatalf("a stale expectation is an outcome, not an execution error: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeConflict {
		t.Fatalf("stale update outcome=%s, want %s", result.Outcome, standardadapter.OutcomeConflict)
	}
	var status sql.NullString
	if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil {
		t.Fatalf("independent read after stale update: %v", err)
	}
	if !status.Valid || status.String != "active" {
		t.Fatalf("a refused stale update changed the row: status=%v, want active", status)
	}

	// The caller that states the value it actually read is applied.
	result, err = adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id":      int64(1),
		"school.student.status":          "archived",
		"expected:school.student.status": "active",
	})
	if err != nil {
		t.Fatalf("matching expectation: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeUpdated {
		t.Fatalf("matching expected state outcome=%s, want %s", result.Outcome, standardadapter.OutcomeUpdated)
	}
	if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil {
		t.Fatalf("independent read after matching update: %v", err)
	}
	if !status.Valid || status.String != "archived" {
		t.Fatalf("matching expected state was not applied: status=%v, want archived", status)
	}
}

// A version nobody compares would look like a guard, so stating one for a mapping
// that declares none is refused and the row keeps the other writer's value.
func TestAStatedVersionThatCannotBeComparedIsRefused(t *testing.T) {
	writer, reader, _ := openTestDatabase(t)
	adapter := newAdapter(t, writer)
	if _, err := writer.Exec(`INSERT INTO students VALUES (1, 'Ada Lovelace', 91, 'active')`); err != nil {
		t.Fatal(err)
	}
	_, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.status":     "archived",
		"expectedVersion":           "3",
	})
	if err == nil || !strings.Contains(err.Error(), "declares no version") {
		t.Fatalf("a version that is not compared was accepted: %v", err)
	}
	var status string
	if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil || status != "active" {
		t.Fatalf("status=%q err=%v, want active", status, err)
	}
	for _, stated := range []any{"", int64(3)} {
		_, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
			"school.student.student_id": int64(1), "school.student.status": "archived", "expectedVersion": stated,
		})
		if err == nil || !strings.Contains(err.Error(), "declares no version") {
			t.Fatalf("version %#v was accepted: %v", stated, err)
		}
	}
	// An explicit null states nothing, so there is nothing to compare.
	if _, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id": int64(1), "school.student.status": "archived", "expectedVersion": nil,
		"expected:school.student.status": "active",
	}); err != nil {
		t.Fatalf("a null version: %v", err)
	}
	if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil || status != "archived" {
		t.Fatalf("status=%q err=%v, want archived", status, err)
	}
}

// TestUpdateWithoutAKeyIsRefused fixes that the adapter will not scan a table
// it cannot identify one row in.
func TestUpdateWithoutAKeyIsRefused(t *testing.T) {
	writer, _, _ := openTestDatabase(t)
	adapter := newAdapter(t, writer)
	_, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.score": int64(70),
	})
	if err == nil {
		t.Fatal("an update with no business key must not run")
	}
}

// TestCapabilityWithoutAnEffectIsRefused fixes that the adapter writes only what
// a capability declares. A capability the World does not declare has no stated
// effect, and guessing create-or-update from the input would invent an intent.
func TestCapabilityWithoutAnEffectIsRefused(t *testing.T) {
	writer, _, _ := openTestDatabase(t)
	adapter := newAdapter(t, writer)
	// school.student.report is not in testWorld: the adapter must refuse rather
	// than treat an unknown capability as a generic write.
	_, err := adapter.Invoke(context.Background(), "school.student.report", map[string]any{
		"school.student.student_id": int64(1),
	})
	if err == nil {
		t.Fatal("a capability the World does not declare must not run")
	}
}

// TestInputTheMappingDoesNotStoreIsRefused fixes that a typo cannot silently
// write a value the model never declared. The create carries only known
// attributes, so it succeeds; a mapping with no matching column is the case
// where the adapter must refuse rather than write nothing.
func TestCreateWithNoStorableColumnIsRefused(t *testing.T) {
	writer, _, _ := openTestDatabase(t)
	adapter := newAdapter(t, writer)
	_, err := adapter.Invoke(context.Background(), "school.student.register", map[string]any{
		"school.student.unknown_attribute": "ignored",
	})
	if err == nil {
		t.Fatal("a create whose input the mapping does not store must be refused")
	}
}

// TestUpdateWithoutTheReadValueChangesNothing is N-1127-03: a caller that does
// not say what it read cannot be told from a stale one.
func TestUpdateWithoutTheReadValueChangesNothing(t *testing.T) {
	writer, reader, _ := openTestDatabase(t)
	adapter := newAdapter(t, writer)
	if _, err := writer.Exec(`INSERT INTO students (student_id, full_name, status) VALUES (1, 'Ada', 'theirs'), (2, 'Bob', NULL)`); err != nil {
		t.Fatal(err)
	}
	status := func(id int) string {
		t.Helper()
		var got sql.NullString
		if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = ?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if !got.Valid {
			return "NULL"
		}
		return got.String
	}
	const attribute, expected = "school.student.status", "expected:school.student.status"
	for _, c := range []struct {
		name    string
		id      int
		read    map[string]any
		outcome core.LocalName
		want    string
	}{
		{"nothing stated", 1, nil, "", "theirs"},
		{"another attribute stated", 1, map[string]any{"expected:school.student.full_name": "Ada"}, "", "theirs"},
		{"no value stated for a stored one", 1, map[string]any{expected: nil}, standardadapter.OutcomeConflict, "theirs"},
		{"a value stated for none", 2, map[string]any{expected: ""}, standardadapter.OutcomeConflict, "NULL"},
		{"none stated for none", 2, map[string]any{expected: nil}, standardadapter.OutcomeUpdated, "mine"},
		{"the stored value stated", 1, map[string]any{expected: "theirs"}, standardadapter.OutcomeUpdated, "mine"},
	} {
		inputs := map[string]any{"school.student.student_id": int64(c.id), attribute: "mine"}
		for name, value := range c.read {
			inputs[name] = value
		}
		result, err := adapter.Invoke(context.Background(), "school.student.save", inputs)
		if refused := c.outcome == ""; refused != (err != nil) || result.Outcome != c.outcome {
			t.Errorf("%s: outcome=%q err=%v, want %q", c.name, result.Outcome, err, c.outcome)
		}
		if err != nil && !strings.Contains(err.Error(), "does not state the value read for "+attribute) {
			t.Errorf("%s: refused for another reason: %v", c.name, err)
		}
		if got := status(c.id); got != c.want {
			t.Errorf("%s: stored status=%s, want %s", c.name, got, c.want)
		}
	}
}

// twoApplicationWorld adds a second Application that binds the same update
// capability and requires its own Database Contract writing `writes`. The
// expected scopes are stated here, not read back from the adapter.
func twoApplicationWorld(writes ...core.CanonicalID) ir.World {
	world := testWorld()
	world.Applications = append(world.Applications, application.Application{
		ID:           "billing",
		SemanticUses: []core.CanonicalID{"school"},
		Databases: []application.DatabaseRequirement{{
			Alias:          "school",
			TargetDatabase: "school_core",
			Access:         "read-write",
			RequiredContracts: []database.ContractRequirement{{
				ContractID:      "school_core.profile",
				CompatibleMajor: 1,
			}},
		}},
	})
	world.Databases[0].Contracts = append(world.Databases[0].Contracts, database.Contract{
		ID:      "school_core.profile",
		Version: database.ContractVersion{Major: 1},
		Reads:   []core.CanonicalID{"school.student"},
		Writes:  writes,
	})
	world.Bindings = append(world.Bindings, realization.CustomGoBinding{
		Application: "billing",
		Capability:  "school.student.save",
	})
	return world
}

func newAdapterFor(t *testing.T, world ir.World, writer *sql.DB) *standardadapter.Adapter {
	t.Helper()
	adapter, err := standardadapter.New(world, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	return adapter
}

// Two operations bound to one capability derive {status} and {full_name, score}.
// Picking either would let one caller's contract govern the other's write, so the
// update is refused and the refusal names both operations.
func TestUpdateIsRefusedWhenBoundOperationsDeriveDifferentScopes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		writes []core.CanonicalID
	}{
		{"different sizes", []core.CanonicalID{"school.student.full_name", "school.student.score"}},
		{"same size", []core.CanonicalID{"school.student.full_name"}},
	} {
		for _, reverse := range []bool{false, true} {
			name := tc.name
			if reverse {
				name += " reversed"
			}
			t.Run(name, func(t *testing.T) {
				world := twoApplicationWorld(tc.writes...)
				if reverse {
					world.Applications[0], world.Applications[1] = world.Applications[1], world.Applications[0]
				}
				writer, reader, _ := openTestDatabase(t)
				if _, err := writer.Exec(`INSERT INTO students (student_id, full_name, status) VALUES (1, 'Ada Lovelace', 'active')`); err != nil {
					t.Fatal(err)
				}
				adapter := newAdapterFor(t, world, writer)
				_, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
					"school.student.student_id": int64(1),
					"school.student.status":     "graduated",
				})
				if err == nil {
					t.Fatal("operations deriving different scopes must make the update ambiguous")
				}
				for _, want := range []string{"school.student.save", "ambiguous", "roster.", "billing.", "school.student.status", "school.student.full_name"} {
					if !strings.Contains(err.Error(), want) {
						t.Fatalf("the refusal must contain %q: %v", want, err)
					}
				}
				var status string
				if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil || status != "active" {
					t.Fatalf("refused update changed row: status = %q, %v", status, err)
				}
			})
		}
	}
}

// Two operations that derive the same scope are not ambiguous: the write works as
// it did with one operation.
func TestUpdateWorksWhenBoundOperationsDeriveTheSameScope(t *testing.T) {
	writer, reader, _ := openTestDatabase(t)
	adapter := newAdapterFor(t, twoApplicationWorld("school.student.status"), writer)
	ctx := context.Background()
	if _, err := adapter.Invoke(ctx, "school.student.register", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.full_name":  "Ada Lovelace",
	}); err != nil {
		t.Fatalf("seed create: %v", err)
	}
	if _, err := adapter.Invoke(ctx, "school.student.save", map[string]any{
		"school.student.student_id":      int64(1),
		"school.student.status":          "active",
		"expected:school.student.status": nil,
	}); err != nil {
		t.Fatalf("same scopes must still write: %v", err)
	}
	var status string
	if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil || status != "active" {
		t.Fatalf("status = %q, %v; want active", status, err)
	}
}
