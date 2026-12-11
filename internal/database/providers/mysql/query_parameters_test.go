package mysql

import (
	"strings"
	"testing"
)

// Every expectation here was measured on MySQL 8.4.11 with
// go-sql-driver/mysql v1.9.3 before it was written: the positional form binds,
// the named form is refused by the driver, and each of the lexing cases returns
// the literal unchanged (see the doc comment on BindNamedParameters).

func TestBindNamedParametersRewritesToPositionalSlots(t *testing.T) {
	bound, err := BindNamedParameters(
		"SELECT order_id FROM orders WHERE order_id = :order_id ORDER BY order_id",
		map[string]any{"order_id": int64(1001)},
	)
	if err != nil {
		t.Fatalf("binding failed: %v", err)
	}
	if bound.SQL != "SELECT order_id FROM orders WHERE order_id = ? ORDER BY order_id" {
		t.Fatalf("SQL = %q", bound.SQL)
	}
	if len(bound.Args) != 1 || bound.Args[0] != int64(1001) {
		t.Fatalf("Args = %#v", bound.Args)
	}
	if len(bound.ParameterNames) != 1 || bound.ParameterNames[0] != "order_id" {
		t.Fatalf("ParameterNames = %#v", bound.ParameterNames)
	}
}

// TestBindNamedParametersKeepsOneScopePerOccurrence pins the positional
// difference from SQLite: SQLite binds a name once and every occurrence shares
// that value; MySQL binds positionally, so each occurrence becomes its own
// slot and supplies the value again.
func TestBindNamedParametersKeepsOneScopePerOccurrence(t *testing.T) {
	bound, err := BindNamedParameters(
		"SELECT id FROM t WHERE id = :id OR id = :id",
		map[string]any{"id": int64(7)},
	)
	if err != nil {
		t.Fatalf("binding failed: %v", err)
	}
	if strings.Count(bound.SQL, "?") != 2 {
		t.Fatalf("want two positional slots, SQL = %q", bound.SQL)
	}
	if len(bound.Args) != 2 || bound.Args[0] != int64(7) || bound.Args[1] != int64(7) {
		t.Fatalf("Args = %#v", bound.Args)
	}
	if len(bound.ParameterNames) != 2 {
		t.Fatalf("ParameterNames = %#v", bound.ParameterNames)
	}
}

func TestBindNamedParametersIgnoresQuotedAndCommentedText(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   string
	}{
		// Measured: SELECT ':v' returns ":v".
		{"single-quoted literal", `SELECT ':v' AS s, :v AS p`, `SELECT ':v' AS s, ? AS p`},
		// Measured: SELECT ":v" returns ":v" (the default sql_mode reads
		// double quotes as a string delimiter).
		{"double-quoted literal", `SELECT ":v" AS s, :v AS p`, `SELECT ":v" AS s, ? AS p`},
		// Measured: SELECT 1 AS `:v` runs.
		{"backtick identifier", "SELECT 1 AS `:v`, :v AS p", "SELECT 1 AS `:v`, ? AS p"},
		// Measured: the literal survives both escape forms.
		{"doubled quote keeps the literal open", `SELECT 'it''s :v' AS s, :v AS p`, `SELECT 'it''s :v' AS s, ? AS p`},
		{"backslash escape keeps the literal open", `SELECT 'it\'s :v' AS s, :v AS p`, `SELECT 'it\'s :v' AS s, ? AS p`},
		// Measured: SELECT 1 AS s # :v comment runs.
		{"hash comment", "SELECT 1 AS s # :v comment\n, :v AS p", "SELECT 1 AS s # :v comment\n, ? AS p"},
		// Measured: SELECT 1 AS s -- :v comment runs.
		{"dash comment", "SELECT 1 AS s -- :v comment\n, :v AS p", "SELECT 1 AS s -- :v comment\n, ? AS p"},
		// Measured: SELECT 1 /* :v */ AS s runs.
		{"block comment", `SELECT 1 /* :v */ AS s, :v AS p`, `SELECT 1 /* :v */ AS s, ? AS p`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bound, err := BindNamedParameters(tc.source, map[string]any{"v": "bound"})
			if err != nil {
				t.Fatalf("binding failed: %v", err)
			}
			if bound.SQL != tc.want {
				t.Fatalf("SQL = %q, want %q", bound.SQL, tc.want)
			}
			if len(bound.Args) != 1 {
				t.Fatalf("Args = %#v", bound.Args)
			}
		})
	}
}

// TestBindNamedParametersRefusesDashDashWithoutSpace pins the measured lexing
// rule: MySQL reads `--` as a comment only when whitespace or a control
// character follows. `SELECT 1-1 AS s --1` is a syntax error on 8.4.11, so a
// `:v` right after `--` is a parameter here, not a comment body.
func TestBindNamedParametersRefusesDashDashWithoutSpace(t *testing.T) {
	bound, err := BindNamedParameters("SELECT :v AS a --1", map[string]any{"v": int64(1)})
	if err != nil {
		t.Fatalf("binding failed: %v", err)
	}
	if bound.SQL != "SELECT ? AS a --1" {
		t.Fatalf("SQL = %q", bound.SQL)
	}
	if len(bound.Args) != 1 || bound.Args[0] != int64(1) {
		t.Fatalf("Args = %#v", bound.Args)
	}
}

func TestBindNamedParametersRefusesMissingValue(t *testing.T) {
	_, err := BindNamedParameters("SELECT :order_id AS o", map[string]any{})
	if err == nil {
		t.Fatal("a parameter with no value was accepted")
	}
	if !strings.Contains(err.Error(), "order_id") {
		t.Fatalf("the refusal does not name the missing parameter: %v", err)
	}
}

func TestBindNamedParametersRefusesUnusedValue(t *testing.T) {
	_, err := BindNamedParameters("SELECT :order_id AS o", map[string]any{"order_id": 1, "ordered_on": "2026-04-01"})
	if err == nil {
		t.Fatal("an unused parameter value was accepted")
	}
	if !strings.Contains(err.Error(), "ordered_on") {
		t.Fatalf("the refusal does not name the unused parameter: %v", err)
	}
}

func TestBindNamedParametersRefusesPositionalMix(t *testing.T) {
	_, err := BindNamedParameters("SELECT ?, :order_id", map[string]any{"order_id": 1})
	if err == nil {
		t.Fatal("a positional placeholder mixed with a named parameter was accepted")
	}
	if !strings.Contains(err.Error(), "?") {
		t.Fatalf("the refusal does not name the placeholder: %v", err)
	}
}

func TestBindNamedParametersLeavesUnterminatedTextRefused(t *testing.T) {
	if _, err := BindNamedParameters("SELECT 'unterminated :v", map[string]any{"v": 1}); err == nil {
		t.Fatal("an unterminated string literal was accepted")
	}
	if _, err := BindNamedParameters("SELECT 1 /* :v ", map[string]any{"v": 1}); err == nil {
		t.Fatal("an unterminated block comment was accepted")
	}
}
