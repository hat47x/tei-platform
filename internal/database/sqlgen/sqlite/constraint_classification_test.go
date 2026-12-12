package sqlite

import (
	"database/sql"
	"errors"
	"testing"

	"modernc.org/sqlite"

	_ "modernc.org/sqlite"
)

// The expectations in these tests come from a measured run against the real
// driver (modernc.org/sqlite 3.46.0, `:memory:`, foreign_keys=ON), not from
// hand-written error strings:
//
//	UNIQUE       code 2067  "constraint failed: UNIQUE constraint failed: child.code (2067)"
//	FOREIGN KEY   code 787  "constraint failed: FOREIGN KEY constraint failed (787)"
//	NOT NULL     code 1299  "constraint failed: NOT NULL constraint failed: child.qty (1299)"
//	CHECK         code 275  "constraint failed: CHECK constraint failed: qty >= 0 (275)"
//
// What makes this a defect test and not a wording test: before the classifiers
// read the extended code, every one of them matched the generic "constraint
// failed" phrase, so a FOREIGN KEY, NOT NULL or CHECK violation answered true
// to IsUniqueViolation. internal/standardadapter reads that answer as the
// business outcome "duplicate", so a broken reference or a missing value was
// reported as a duplicate key.

// violationFixture creates the tables the classifications are measured against
// and returns the four violations and a non-constraint error.
func violationFixture(t *testing.T) map[string]error {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range []string{
		`PRAGMA foreign_keys=ON`,
		`CREATE TABLE parent (id INTEGER PRIMARY KEY)`,
		`CREATE TABLE child (
			id        INTEGER PRIMARY KEY,
			parent_id INTEGER NOT NULL REFERENCES parent(id),
			code      TEXT NOT NULL UNIQUE,
			qty       INTEGER NOT NULL CHECK (qty >= 0)
		)`,
		`INSERT INTO parent VALUES (1)`,
		`INSERT INTO child VALUES (1, 1, 'A', 1)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("fixture %q: %v", statement, err)
		}
	}
	return map[string]error{
		"primary key": execErr(t, db, `INSERT INTO child VALUES (1, 1, 'B', 1)`),
		"unique":      execErr(t, db, `INSERT INTO child VALUES (2, 1, 'A', 1)`),
		"foreign key": execErr(t, db, `INSERT INTO child VALUES (3, 99, 'B', 1)`),
		"not null":    execErr(t, db, `INSERT INTO child (id, parent_id, code) VALUES (4, 1, 'C')`),
		"check":       execErr(t, db, `INSERT INTO child VALUES (5, 1, 'D', -1)`),
		"no table":    execErr(t, db, `INSERT INTO missing_table VALUES (1)`),
	}
}

func execErr(t *testing.T, db *sql.DB, statement string) error {
	t.Helper()
	_, err := db.Exec(statement)
	if err == nil {
		t.Fatalf("expected a violation from %q, got none", statement)
	}
	return err
}

// TestSQLiteConstraintClassifiersSeparateTheFourViolations is the fix the code
// change makes: on real SQLite, each violation answers true to exactly its own
// classifier, and a non-constraint error answers false to all four.
func TestSQLiteConstraintClassifiersSeparateTheFourViolations(t *testing.T) {
	dialect := NewDialect()
	violations := violationFixture(t)

	cases := []struct {
		violation string
		isUnique  bool
		isForeign bool
		isNull    bool
		isCheck   bool
	}{
		// A duplicate primary key and a duplicate unique index are different
		// extended codes (1555 and 2067) but the same business answer.
		{"primary key", true, false, false, false},
		{"unique", true, false, false, false},
		{"foreign key", false, true, false, false},
		{"not null", false, false, true, false},
		{"check", false, false, false, true},
		{"no table", false, false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.violation, func(t *testing.T) {
			err := violations[tc.violation]
			if got := dialect.IsUniqueViolation(err); got != tc.isUnique {
				t.Fatalf("IsUniqueViolation(%v) = %v, want %v", err, got, tc.isUnique)
			}
			if got := dialect.IsForeignKeyViolation(err); got != tc.isForeign {
				t.Fatalf("IsForeignKeyViolation(%v) = %v, want %v", err, got, tc.isForeign)
			}
			if got := dialect.IsNullViolation(err); got != tc.isNull {
				t.Fatalf("IsNullViolation(%v) = %v, want %v", err, got, tc.isNull)
			}
			if got := dialect.IsCheckViolation(err); got != tc.isCheck {
				t.Fatalf("IsCheckViolation(%v) = %v, want %v", err, got, tc.isCheck)
			}
		})
	}
}

// TestSQLiteConstraintClassifiersReadTheExtendedCode pins the code values the
// classifiers depend on, so a driver upgrade that changed them would stop the
// test instead of silently re-matching by message.
func TestSQLiteConstraintClassifiersReadTheExtendedCode(t *testing.T) {
	dialect := NewDialect()
	violations := violationFixture(t)
	for name, want := range map[string]int{
		"primary key": sqliteExtendedPrimaryKey,
		"unique":      sqliteExtendedUnique,
		"foreign key": sqliteExtendedForeignKey,
		"not null":    sqliteExtendedNotNull,
		"check":       sqliteExtendedCheck,
	} {
		code, ok := sqliteErrorCode(violations[name])
		if !ok {
			t.Fatalf("%s violation carries no SQLite result code: %v", name, violations[name])
		}
		if code != want {
			t.Fatalf("%s violation code = %d, want %d", name, code, want)
		}
	}
	_ = dialect
}

// TestSQLiteConstraintClassifiersFallBackToTheKindsOwnPhrase covers an error
// that carries no result code (a hand-built or already-wrapped message): only
// the violation's own phrase is accepted, and the generic "constraint failed"
// that all four share is not.
func TestSQLiteConstraintClassifiersFallBackToTheKindsOwnPhrase(t *testing.T) {
	dialect := NewDialect()
	cases := []struct {
		message   string
		isUnique  bool
		isForeign bool
		isNull    bool
		isCheck   bool
	}{
		{"constraint failed: UNIQUE constraint failed: orders.id", true, false, false, false},
		{"constraint failed: FOREIGN KEY constraint failed", false, true, false, false},
		{"constraint failed: NOT NULL constraint failed: orders.amount", false, false, true, false},
		{"constraint failed: CHECK constraint failed: qty >= 0", false, false, false, true},
		// The generic phrase alone names no kind, so no classifier claims it.
		{"constraint failed", false, false, false, false},
		{"database or disk is full", false, false, false, false},
	}
	for _, tc := range cases {
		err := plainError(tc.message)
		if got := dialect.IsUniqueViolation(err); got != tc.isUnique {
			t.Fatalf("%q: IsUniqueViolation = %v, want %v", tc.message, got, tc.isUnique)
		}
		if got := dialect.IsForeignKeyViolation(err); got != tc.isForeign {
			t.Fatalf("%q: IsForeignKeyViolation = %v, want %v", tc.message, got, tc.isForeign)
		}
		if got := dialect.IsNullViolation(err); got != tc.isNull {
			t.Fatalf("%q: IsNullViolation = %v, want %v", tc.message, got, tc.isNull)
		}
		if got := dialect.IsCheckViolation(err); got != tc.isCheck {
			t.Fatalf("%q: IsCheckViolation = %v, want %v", tc.message, got, tc.isCheck)
		}
	}
}

// sqliteErrorCode reports the driver's result code for err, and whether the
// error carried one at all.
func sqliteErrorCode(err error) (int, bool) {
	var driverErr *sqlite.Error
	if !errors.As(err, &driverErr) {
		return 0, false
	}
	return driverErr.Code(), true
}

// plainError builds an error with no driver code behind it, the shape a
// hand-built or already-translated message has.
func plainError(message string) error {
	return errors.New(message)
}
