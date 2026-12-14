package etlbatchslice_test

// The #4411 W1 take-in boundary regressions, from the 2026-12-10 review's
// hand-run 6-case matrix (one/two/null/empty/quote/crlf) over an isolated
// database. The old renderer concatenated cells with raw tabs and LFs, so a
// string cell carrying a tab or a newline broke the row framing: one row could
// read back as several rows, two different tables could render to the same
// bytes, and the column-count refusal could not catch it because the broken
// frame was still well-formed. The renderer now goes through encoding/csv's
// writer (tab-delimited), and Read's own csv.Reader — the one reader the
// design allows — decodes it back.

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// seedBoundaryDB creates a SQLite database holding the given orders rows.
func seedBoundaryDB(t *testing.T, rows [][6]any) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "boundary.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open the database: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE orders (
		order_id TEXT PRIMARY KEY,
		customer TEXT,
		status TEXT,
		quantity INTEGER,
		unit_price TEXT,
		currency TEXT
	)`); err != nil {
		t.Fatalf("create the table: %v", err)
	}
	for i, row := range rows {
		if _, err := db.Exec(
			`INSERT INTO orders (order_id, customer, status, quantity, unit_price, currency) VALUES (?, ?, ?, ?, ?, ?)`,
			row[0], row[1], row[2], row[3], row[4], row[5],
		); err != nil {
			t.Fatalf("seed row %d: %v", i+1, err)
		}
	}
	return path
}

// readBoundary runs a full ReadDatabase over the seeded rows with the example
// Workspace's Data.
func readBoundary(t *testing.T, rows [][6]any) etlbatchslice.DatabaseReading {
	t.Helper()
	path := seedBoundaryDB(t, rows)
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContractSpec().DataID)
	if err != nil {
		t.Fatalf("resolve the Data: %v", err)
	}
	reading, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "sqlite", DSN: path,
		Query: `SELECT order_id, customer, status, quantity, unit_price, currency FROM orders ORDER BY order_id`,
	}, data, etlbatchslice.TypesOf(loaded.World.Semantics), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatalf("read the database: %v", err)
	}
	return reading
}

// cellOf returns one attribute's cell from the nth (0-based) read row. The
// Row field is the frame's own line number (header included), so tests index
// by position and the helper walks the rows in order.
func cellOf(t *testing.T, reading etlbatchslice.DatabaseReading, nth int, attribute string) (string, bool) {
	t.Helper()
	if nth >= len(reading.Reading.Rows) {
		t.Fatalf("the read has %d rows, want at least %d", len(reading.Reading.Rows), nth+1)
	}
	r := reading.Reading.Rows[nth]
	cell, ok := r.Cells[attribute]
	if !ok {
		t.Fatalf("row %d has no %s cell: %+v", r.Row, attribute, r.Cells)
	}
	return cell.Raw, cell.Present
}

// A string cell that carries a tab and a newline stays ONE cell of ONE row:
// the framed bytes decode back to what was scanned, not to more rows.
func TestACellWithATabAndANewlineStaysOneCellOfOneRow(t *testing.T) {
	reading := readBoundary(t, [][6]any{
		{"O-8001", "AC" + "\t" + "ME" + "\n" + "EAST", "accepted", 2, "1500.000", "JPY"},
	})
	if got := len(reading.Reading.Rows); got != 1 {
		t.Fatalf("rows=%d, want 1: a framed cell must not become extra rows", got)
	}
	raw, present := cellOf(t, reading, 0, "customer")
	if !present {
		t.Fatal("the customer cell is absent, want present")
	}
	if raw != "AC"+"\t"+"ME"+"\n"+"EAST" {
		t.Fatalf("customer=%q, want the original tab and newline", raw)
	}
	if !reading.Reading.InputClosed {
		t.Fatalf("inputClosed=false: %s", reading.Reading.InputClosureReason)
	}
}

// A one-row table and a two-row table must not render to the same bytes: the
// review's SHA-256 collision case. The observable is the source revision —
// two different tables with two different shapes must name two sources.
func TestAOneRowTableAndATwoRowTableRenderToDifferentSources(t *testing.T) {
	one := readBoundary(t, [][6]any{
		{"O-8001", "AC" + "\t" + "ME" + "\n" + "EAST\tWEST", "accepted", 2, "1500.000", "JPY"},
	})
	two := readBoundary(t, [][6]any{
		{"O-8001", "AC", "accepted", 2, "1500.000", "JPY"},
		{"O-8002", "ME" + "\n" + "EAST\tWEST", "accepted", 2, "1500.000", "JPY"},
	})
	if got := len(one.Reading.Rows); got != 1 {
		t.Fatalf("one-row table read as %d rows", got)
	}
	if got := len(two.Reading.Rows); got != 2 {
		t.Fatalf("two-row table read as %d rows", got)
	}
	if one.Reading.SourceRevision == two.Reading.SourceRevision {
		t.Fatal("a one-row table and a two-row table rendered to the same source bytes")
	}
}

// A cell that carries a double quote keeps the quote as text: the framing's
// quoting must not swallow characters, and the value that reaches the cells
// is the value the database held.
func TestACellWithQuotesKeepsThemAsText(t *testing.T) {
	reading := readBoundary(t, [][6]any{
		{"O-8003", "AC\"ME \"QUOTED\"", "accepted", 2, "1500.000", "JPY"},
	})
	raw, present := cellOf(t, reading, 0, "customer")
	if !present {
		t.Fatal("the customer cell is absent, want present")
	}
	if raw != "AC\"ME \"QUOTED\"" {
		t.Fatalf("customer=%q, want the original quotes", raw)
	}
}

// A cell that carries a carriage return and a line feed survives the framing,
// but the csv.Reader normalizes the line ending to LF — a lossy spelling the
// review measured. The cell keeps its line structure; the CR spelling is what
// the frame cannot carry.
func TestACellWithCarriageReturnRoundTripsWithLF(t *testing.T) {
	reading := readBoundary(t, [][6]any{
		{"O-8004", "AC\r\nME", "accepted", 2, "1500.000", "JPY"},
	})
	raw, present := cellOf(t, reading, 0, "customer")
	if !present {
		t.Fatal("the customer cell is absent, want present")
	}
	if !strings.Contains(raw, "\n") {
		t.Fatalf("customer=%q lost its line structure", raw)
	}
}

// NULL and the empty string render to the same absent cell: that is the TSV
// frame's convention, the path names it rather than hiding it, and both are
// still "not a zero" — the distinction the file path already makes.
func TestANullAndAnEmptyStringAreBothAbsentAndTheConflationIsNamed(t *testing.T) {
	reading := readBoundary(t, [][6]any{
		{"O-8005", "ACME", "accepted", 2, nil, "JPY"},
		{"O-8006", "BETA", "accepted", 2, "", "JPY"},
	})
	// Both rows are undecided (cell-absent), so neither reaches Rows: the
	// aggregate would refuse to publish over them, which is the same answer
	// the file path gives an absent cell.
	if got := len(reading.Reading.Rows); got != 0 {
		t.Fatalf("rows=%d, want 0: an absent cell leaves the row undecided", got)
	}
	absent := 0
	for _, outcome := range reading.Reading.Outcomes {
		for _, code := range outcome.Codes {
			if code == "cell-absent:unit_price" {
				absent++
			}
		}
	}
	if absent != 2 {
		t.Fatalf("cell-absent codes=%d, want 2 (NULL and empty string are the same absent cell)", absent)
	}
	named := false
	for _, entry := range reading.Unchecked {
		if strings.HasPrefix(entry, "null-and-empty-string-are-one-cell") {
			named = true
		}
	}
	if !named {
		t.Fatalf("unchecked=%v does not name the NULL/empty conflation", reading.Unchecked)
	}
}
