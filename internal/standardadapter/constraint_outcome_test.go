package standardadapter_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/standardadapter"
)

// These tests fix what a constraint violation means at the write boundary, on
// real SQLite with foreign-key enforcement on. Measured on modernc.org/sqlite
// 3.46.0:
//
//	duplicate primary key  1555  (UNIQUE constraint failed: students.student_id)
//	foreign key violation   787
//	check violation         275
//
// The defect they pin: the SQLite classifiers used to match the generic
// "constraint failed" phrase, so a FOREIGN KEY or CHECK violation answered
// "unique" and internal/standardadapter turned it into the business outcome
// `duplicate`. A broken reference or a failed check is a technical failure, not
// a duplicate key, and reporting it as one lets a caller accept a write that
// never happened.

// openConstraintDatabase creates the tables the violations need and returns a
// writer with foreign-key enforcement on.
//
// The pragma is per connection, and measured: without it a foreign key is not
// enforced at all (`PRAGMA foreign_keys` reads 0), which is why the DSN carries
// `_pragma=foreign_keys(1)`.
func openConstraintDatabase(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "constraint_outcomes.db")
	writer, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	writer.SetMaxOpenConns(1)

	statements := []string{
		`CREATE TABLE grades (score INTEGER PRIMARY KEY)`,
		`INSERT INTO grades VALUES (91)`,
		// The mapping under test declares students' four columns; the
		// reference and the check belong to the table, which this test writes
		// itself so the adapter cannot be what enforces them.
		`CREATE TABLE students (
			student_id INTEGER PRIMARY KEY,
			full_name  TEXT NOT NULL,
			score      INTEGER REFERENCES grades(score),
			status     TEXT,
			CHECK (score >= 0)
		)`,
	}
	for _, statement := range statements {
		if _, err := writer.Exec(statement); err != nil {
			t.Fatalf("fixture %q: %v", statement, err)
		}
	}
	var on int
	if err := writer.QueryRow(`PRAGMA foreign_keys`).Scan(&on); err != nil {
		t.Fatalf("read the foreign-key pragma: %v", err)
	}
	if on != 1 {
		t.Fatalf("foreign-key enforcement is off (PRAGMA foreign_keys=%d), so the reference violation below would not be observed", on)
	}
	return writer
}

func constraintAdapter(t *testing.T, writer *sql.DB) *standardadapter.Adapter {
	t.Helper()
	adapter, err := standardadapter.New(testWorld(), writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	return adapter
}

// TestADuplicatePrimaryKeyIsStillTheDuplicateOutcome is the regression guard for
// the fix: a duplicate primary key arrives with extended code 1555, not 2067,
// and must still be the declared business outcome rather than a failure.
func TestADuplicatePrimaryKeyIsStillTheDuplicateOutcome(t *testing.T) {
	writer := openConstraintDatabase(t)
	adapter := constraintAdapter(t, writer)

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
		"school.student.score":      int64(91),
	}
	result, err := adapter.Invoke(context.Background(), "school.student.register", second)
	if err != nil {
		t.Fatalf("a duplicate primary key must be an outcome, not a failure: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeDuplicate {
		t.Fatalf("duplicate outcome=%s, want %s", result.Outcome, standardadapter.OutcomeDuplicate)
	}
}

// TestAForeignKeyViolationIsNotTheDuplicateOutcome is the fix itself: the row a
// create names references a grade that does not exist, so the database refuses
// it. That is a technical failure; before the classifiers read the extended
// code it came back as the `duplicate` outcome.
func TestAForeignKeyViolationIsNotTheDuplicateOutcome(t *testing.T) {
	writer := openConstraintDatabase(t)
	adapter := constraintAdapter(t, writer)

	result, err := adapter.Invoke(context.Background(), "school.student.register", map[string]any{
		"school.student.student_id": int64(2),
		"school.student.full_name":  "Grace Hopper",
		// 99 is not in grades.
		"school.student.score": int64(99),
	})
	if err == nil {
		t.Fatalf("a foreign key violation was accepted as an outcome (%s); it is a technical failure", result.Outcome)
	}
	if result.Outcome == standardadapter.OutcomeDuplicate {
		t.Fatalf("a foreign key violation was reported as the duplicate outcome: %v", err)
	}

	// The refused row is not in the database: an independent read says so.
	var count int
	if err := writer.QueryRow(`SELECT count(*) FROM students WHERE student_id = 2`).Scan(&count); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if count != 0 {
		t.Fatalf("a refused foreign key left %d row(s) behind", count)
	}
}

// TestACheckViolationIsNotTheDuplicateOutcome is the same fix against the CHECK
// constraint: score -1 fails the table's own check and is not a duplicate.
func TestACheckViolationIsNotTheDuplicateOutcome(t *testing.T) {
	writer := openConstraintDatabase(t)
	adapter := constraintAdapter(t, writer)

	result, err := adapter.Invoke(context.Background(), "school.student.register", map[string]any{
		"school.student.student_id": int64(3),
		"school.student.full_name":  "Alan Turing",
		"school.student.score":      int64(-1),
	})
	if err == nil {
		t.Fatalf("a check violation was accepted as an outcome (%s); it is a technical failure", result.Outcome)
	}
	if result.Outcome == standardadapter.OutcomeDuplicate {
		t.Fatalf("a check violation was reported as the duplicate outcome: %v", err)
	}
}
