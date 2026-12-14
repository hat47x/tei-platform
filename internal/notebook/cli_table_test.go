package notebook

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestTableFromJSONRecognisesTheDeclaredShapes fixes the extraction contract
// against independent expected tables, not against a re-parse of the same
// document.
func TestTableFromJSONRecognisesTheDeclaredShapes(t *testing.T) {
	cases := map[string]struct {
		document string
		rows     int
		columns  []string
		cell     Value
	}{
		"columns-and-matrix": {
			document: `{"columns":["a","b"],"rows":[[1,"x"],[2,"y"]]}`,
			rows:     2,
			columns:  []string{"a", "b"},
			cell:     TextValue("x"),
		},
		"rows-of-objects": {
			document: `{"rows":[{"a":1,"b":"x"},{"a":2}]}`,
			rows:     2,
			columns:  []string{"a", "b"},
			cell:     TextValue("x"),
		},
		"entries-of-objects": {
			document: `{"entries":[{"subject":{"kind":"application","id":"order_entry"},"status":"indexed"},{"subject":{"kind":"semantic","id":"sales"},"status":"indexed"}]}`,
			rows:     2,
			columns:  []string{"status", "subject.id", "subject.kind"},
			cell:     TextValue("application"),
		},
	}
	for name, expected := range cases {
		t.Run(name, func(t *testing.T) {
			table, err := tableFromJSON([]byte(expected.document))
			if err != nil {
				t.Fatal(err)
			}
			if table.Height() != expected.rows {
				t.Fatalf("rows=%d want %d", table.Height(), expected.rows)
			}
			for i, column := range expected.columns {
				if table.Columns[i].Name != column {
					t.Fatalf("column %d=%q want %q (all %v)", i, table.Columns[i].Name, column, table.ColumnNames())
				}
			}
			if !table.Rows[0][len(expected.columns)-1].Equal(expected.cell) && !expected.cell.Equal(table.Rows[0][len(expected.columns)-1]) {
				t.Fatalf("last column of first row=%v want %v", table.Rows[0][len(expected.columns)-1], expected.cell)
			}
		})
	}
}

// TestTableFromJSONRefusesANoTableResponse keeps a scalar or metadata-only
// envelope from becoming an empty table.
func TestTableFromJSONRefusesANoTableResponse(t *testing.T) {
	for _, document := range []string{
		`{"ok":true,"result":{"schemaVersion":"x"}}`,
		`{"rows":[]}`,
		`"text"`,
	} {
		if _, err := tableFromJSON([]byte(document)); err == nil || !strings.Contains(err.Error(), "no table") {
			t.Errorf("%s error=%v", document, err)
		}
	}
}

// TestTableFromJSONPrefersTheLargestRowSet keeps a small metadata array from
// becoming the table when the response also carries a real row set.
func TestTableFromJSONPrefersTheLargestRowSet(t *testing.T) {
	document := `{"notes":[{"a":1},{"a":2}],"result":{"rows":[{"a":1},{"a":2},{"a":3}]}}`
	table, err := tableFromJSON([]byte(document))
	if err != nil {
		t.Fatal(err)
	}
	if table.Height() != 3 {
		t.Fatalf("rows=%d want the 3-row result", table.Height())
	}
}

// TestSessionCLIUsesTheRunner proves cli() is only a bridge: the session does
// not execute commands itself, and the runner receives the command and flags
// exactly as the cell wrote them.
func TestSessionCLIUsesTheRunner(t *testing.T) {
	var gotCommand string
	var gotArgs []string
	session := NewSession(SessionOptions{CommandRunner: func(command string, args []string) ([]byte, error) {
		gotCommand = command
		gotArgs = append([]string(nil), args...)
		return []byte(`{"columns":["a"],"rows":[[1],[2]]}`), nil
	}})
	observations, err := session.Execute(`rows = cli("model catalog", "-workspace", "reference/workspace")
count(rows)`)
	if err != nil {
		t.Fatal(err)
	}
	if gotCommand != "model catalog" || gotArgs[0] != "-workspace" || gotArgs[1] != "reference/workspace" {
		t.Fatalf("runner called with %q %v", gotCommand, gotArgs)
	}
	if observations[1].Value.Number != 2 {
		t.Fatalf("count=%v", observations[1].Value)
	}
}

// TestSessionCLIWithoutARunnerIsRefused keeps a session that is not attached
// to the CLI from inventing command execution.
func TestSessionCLIWithoutARunnerIsRefused(t *testing.T) {
	session := NewSession(SessionOptions{})
	if _, err := session.Execute(`cli("model catalog")`); err == nil || !strings.Contains(err.Error(), "no CLI runner") {
		t.Fatalf("error=%v", err)
	}
}

// TestSessionCLIRefusesANonTextArgument keeps a number or table from being
// passed where the command line is text.
func TestSessionCLIRefusesANonTextArgument(t *testing.T) {
	session := NewSession(SessionOptions{CommandRunner: func(string, []string) ([]byte, error) {
		return []byte(`{"columns":["a"],"rows":[[1]]}`), nil
	}})
	if _, err := session.Execute(`cli("model catalog", 1)`); err == nil || !strings.Contains(err.Error(), "must be text") {
		t.Fatalf("error=%v", err)
	}
}

// TestJSONAnyCellKeepsNestedAsText prevents a nested object from being
// silently dropped from a CLI table.
func TestJSONAnyCellKeepsNestedAsText(t *testing.T) {
	var value any
	decoder := json.NewDecoder(strings.NewReader(`{"nested":{"a":1}}`))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	cell := jsonAnyCell(value)
	if cell.Kind != KindText || !strings.Contains(cell.Text, `"a":1`) {
		t.Fatalf("cell=%v", cell)
	}
}
