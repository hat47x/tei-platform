package standardadapter_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/core"
	"tei/internal/database/persistence"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/ir"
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
func testWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "school",
			Data: []semantic.Data{{
				ID: "school.student",
				Attributes: []semantic.Attribute{
					{ID: "school.student.student_id", TypeRef: "std.identifier"},
					{ID: "school.student.full_name", TypeRef: "std.text"},
					{ID: "school.student.score", TypeRef: "std.integer"},
				},
			}},
			Capabilities: []semantic.Capability{
				{
					ID:     "school.student.register",
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "school.student"},
				},
				{
					ID:     "school.student.save",
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.student"},
				},
			},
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
			},
			PrimaryKey: []core.CanonicalID{"school.student.student_id"},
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
		score INTEGER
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
	if err := reader.QueryRow(`SELECT full_name, score FROM students WHERE student_id = 1`).
		Scan(&fullName, &score); err != nil {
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

	result, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.score":      int64(95),
	})
	if err != nil {
		t.Fatalf("update must complete: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeUpdated {
		t.Fatalf("update outcome=%s, want %s", result.Outcome, standardadapter.OutcomeUpdated)
	}

	var fullName string
	var score int64
	if err := reader.QueryRow(`SELECT full_name, score FROM students WHERE student_id = 1`).
		Scan(&fullName, &score); err != nil {
		t.Fatalf("independent read after update: %v", err)
	}
	// The named column changed; the column the input did not name did not.
	if score != 95 {
		t.Fatalf("score=%d, want 95", score)
	}
	if fullName != "Ada Lovelace" {
		t.Fatalf("an unnamed column changed: full_name=%q", fullName)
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

	// A second writer moves the value.
	if _, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.score":      int64(97),
	}); err != nil {
		t.Fatalf("second writer: %v", err)
	}

	// The stale caller still believes it read 91. It must not overwrite 97.
	result, err := adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id":     int64(1),
		"school.student.score":          int64(80),
		"expected:school.student.score": int64(91),
	})
	if err != nil {
		t.Fatalf("a stale expectation is an outcome, not an execution error: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeConflict {
		t.Fatalf("stale update outcome=%s, want %s", result.Outcome, standardadapter.OutcomeConflict)
	}
	var score int64
	if err := reader.QueryRow(`SELECT score FROM students WHERE student_id = 1`).Scan(&score); err != nil {
		t.Fatalf("independent read after stale update: %v", err)
	}
	if score != 97 {
		t.Fatalf("a refused stale update changed the row: score=%d, want 97", score)
	}

	// The caller that states the value it actually read is applied.
	result, err = adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id":     int64(1),
		"school.student.score":          int64(80),
		"expected:school.student.score": int64(97),
	})
	if err != nil {
		t.Fatalf("matching expectation: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeUpdated {
		t.Fatalf("matching expected state outcome=%s, want %s", result.Outcome, standardadapter.OutcomeUpdated)
	}
	if err := reader.QueryRow(`SELECT score FROM students WHERE student_id = 1`).Scan(&score); err != nil {
		t.Fatalf("independent read after matching update: %v", err)
	}
	if score != 80 {
		t.Fatalf("matching expected state was not applied: score=%d, want 80", score)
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
