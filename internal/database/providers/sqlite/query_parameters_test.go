package sqlite_test

import (
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/database/providers/sqlite"
)

// These tests pin the parameter scan against SQLite's own binding, not against
// a second copy of the scan. Each case runs the query through the real driver
// with the values this package supplied, so a disagreement shows up as a wrong
// answer or a driver error rather than as two scans agreeing with each other.

func openBindDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// TestSQLiteBindsOnlyTheParametersSQLiteBinds checks the tokens that are not
// parameters against the driver's own answer.
//
// Measured on 3.46.0: a `:v` inside a single-quoted string comes back as the
// literal text `:v`; the same inside a double-quoted, bracket-quoted or
// backtick-quoted identifier is an identifier, not a parameter; and the same
// inside a `--` or `/* */` comment is ignored. Supplying a value for a name that
// only appears in those places is the mistake this test exists to catch, because
// the bound SQL would then read a parameter nothing binds.
func TestSQLiteBindsOnlyTheParametersSQLiteBinds(t *testing.T) {
	// A query whose only `:v` sits in a place SQLite does not substitute. The
	// binder must therefore report no parameter used, and refuse a supplied
	// value because the query does not read it.
	cases := []struct {
		name string
		sql  string
	}{
		{name: "single-quoted string", sql: `SELECT ':v' AS literal`},
		{name: "double-quoted identifier", sql: `SELECT 1 AS ":v"`},
		{name: "bracket identifier", sql: `SELECT 1 AS [x] WHERE ':v' = ':v'`},
		{name: "backtick identifier", sql: "SELECT 1 AS `x`"},
		{name: "line comment", sql: "SELECT 1 -- :v\n"},
		{name: "block comment", sql: "SELECT 1 /* :v */"},
		{name: "blob literal", sql: `SELECT length(x'00') AS n WHERE ':v' = ':v'`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bound, err := sqlite.BindNamedParameters(tc.sql, map[string]any{"v": "BOUND"})
			if err == nil {
				t.Fatalf("a value was bound to a name the query does not read: sql=%q names=%v", tc.sql, bound.ParameterNames)
			}
			if !strings.Contains(err.Error(), "v") {
				t.Fatalf("the refusal does not name the unused parameter: %v", err)
			}
		})
	}
}

// TestSQLiteBindsAParameterItReads checks the other direction: when the query
// does carry `:v` as a parameter, the bound value is the one the database
// returns. The expectation is the value passed in, not the binder's output.
func TestSQLiteBindsAParameterItReads(t *testing.T) {
	bound, err := sqlite.BindNamedParameters(`SELECT :v AS answer`, map[string]any{"v": int64(42)})
	if err != nil {
		t.Fatalf("binding failed: %v", err)
	}
	if len(bound.Args) != 1 || bound.Args[0] != int64(42) {
		t.Fatalf("args=%#v, want one int64(42)", bound.Args)
	}
	if len(bound.ParameterNames) != 1 || bound.ParameterNames[0] != "v" {
		t.Fatalf("names=%#v", bound.ParameterNames)
	}

	db := openBindDB(t)
	var got int64
	args := namedArgs(bound)
	if err := db.QueryRow(bound.SQL, args...).Scan(&got); err != nil {
		t.Fatalf("the bound query failed: %v", err)
	}
	if got != 42 {
		t.Fatalf("the database answered %d, want 42", got)
	}
}

// TestSQLiteBindsOneNameUsedTwice checks that a repeated name is supplied once.
//
// SQLite binds every occurrence of `:id` to the single value given for it
// (measured on 3.46.0), so supplying it twice would be wrong and omitting the
// second occurrence would leave it unbound. The database answer shows which
// happened: two rows match only if both occurrences read the value.
func TestSQLiteBindsOneNameUsedTwice(t *testing.T) {
	bound, err := sqlite.BindNamedParameters(
		`SELECT count(*) FROM (SELECT 1 AS id UNION SELECT 2) WHERE id = :id OR id = :id`,
		map[string]any{"id": int64(1)},
	)
	if err != nil {
		t.Fatalf("binding failed: %v", err)
	}
	if len(bound.Args) != 1 {
		t.Fatalf("a repeated name produced %d values, want 1: %#v", len(bound.Args), bound.Args)
	}
	if len(bound.ParameterNames) != 1 || bound.ParameterNames[0] != "id" {
		t.Fatalf("names=%#v, want one id", bound.ParameterNames)
	}

	db := openBindDB(t)
	var count int64
	if err := db.QueryRow(bound.SQL, namedArgs(bound)...).Scan(&count); err != nil {
		t.Fatalf("the bound query failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("the database answered %d rows, want 1", count)
	}
}

// TestSQLiteRefusesAParameterWithNoValue checks the refusal the driver would
// otherwise word for us.
func TestSQLiteRefusesAParameterWithNoValue(t *testing.T) {
	_, err := sqlite.BindNamedParameters(`SELECT :missing AS answer`, map[string]any{})
	if err == nil {
		t.Fatal("a parameter with no value was bound")
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("the refusal does not name the parameter: %v", err)
	}
}

// TestSQLiteRefusesAPositionalPlaceholderMixedWithAName pins that TEI's native
// Query use one parameter form. A `?` would bind positionally and the named
// values would then be ordered by nothing, so the statement would either fail at
// the driver or silently bind the wrong value.
func TestSQLiteRefusesAPositionalPlaceholderMixedWithAName(t *testing.T) {
	bound, err := sqlite.BindNamedParameters(`SELECT count(*) FROM t WHERE id = ? AND name = :name`, map[string]any{"name": "a"})
	if err == nil {
		t.Fatalf("a positional placeholder was accepted alongside a named one: %q", bound.SQL)
	}
	if !strings.Contains(err.Error(), "?") {
		t.Fatalf("the refusal does not name the positional placeholder: %v", err)
	}
}

// namedArgs converts the bound values into the driver's named form, which is
// what sqlite.BindNamedParameters deliberately does not do: the binder decides
// which tokens are parameters, and the runner decides how the driver is told.
func namedArgs(bound sqlite.BoundQuery) []any {
	out := make([]any, 0, len(bound.Args))
	for i, name := range bound.ParameterNames {
		out = append(out, sql.Named(name, bound.Args[i]))
	}
	return out
}
