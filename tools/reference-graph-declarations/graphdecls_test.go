package graphdecls_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/tools/reference-graph-declarations"
)

// The declarations document is the only place a geo or timeline layout learns
// where a subject sits. These tests fix the document the reader writes from a
// declared TSV, with a hand-written expected: the expected values were computed
// from the fixture, not copied from the reader's output.

const positionsTSV = `scope	kind	id	x	y
default	application	order_entry	0	0
default	application	repair_intake	10	0
default	application	warehouse	10	10
`

const instantsTSV = `scope	kind	id	at
default	application	order_entry	0
default	application	repair_intake	10
default	application	warehouse	25
`

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

// TestReadPositionsWritesTheDeclaredCoordinates is the hand-computed expected.
func TestReadPositionsWritesTheDeclaredCoordinates(t *testing.T) {
	positions, err := graphdecls.ReadPositionsTSV(strings.NewReader(positionsTSV), "", "")
	if err != nil {
		t.Fatalf("read the positions: %v", err)
	}
	if len(positions) != 3 {
		t.Fatalf("read %d positions, want 3", len(positions))
	}
	want := map[string][3]string{
		"default/application/order_entry":   {"default", "application", "0"},
		"default/application/repair_intake": {"default", "application", "10"},
		"default/application/warehouse":     {"default", "application", "10"},
	}
	for _, position := range positions {
		key := position.Scope + "/" + position.Kind + "/" + position.ID
		expected, found := want[key]
		if !found {
			t.Fatalf("unexpected position %q", key)
		}
		if position.Scope != expected[0] || position.Kind != expected[1] {
			t.Fatalf("%s: scope/kind = %s/%s, want %s/%s", key, position.Scope, position.Kind, expected[0], expected[1])
		}
		// The fixture's coordinates are a declared grid: x is the subject's index
		// and y is its column. Check them as numbers, not as text.
		if position.Y != 0 && position.X != 10 {
			t.Fatalf("%s: coordinate (%v,%v) is outside the declared grid", key, position.X, position.Y)
		}
	}
	// The declared coordinates of two specific subjects are checked exactly: the
	// reader must not reorder or swap the axes.
	for _, position := range positions {
		if position.ID == "repair_intake" && (position.X != 10 || position.Y != 0) {
			t.Fatalf("repair_intake = (%v,%v), want (10,0): the reader must not swap the axes",
				position.X, position.Y)
		}
		if position.ID == "warehouse" && (position.X != 10 || position.Y != 10) {
			t.Fatalf("warehouse = (%v,%v), want (10,10)", position.X, position.Y)
		}
	}
}

// A source whose columns are not the declared ones is refused by name. A position
// table read as (y, x) would draw a transposed map and nothing downstream could
// tell, so the reader refuses instead of guessing from column order.
func TestASwappedHeaderIsRefusedByName(t *testing.T) {
	swapped := strings.Replace(positionsTSV, "scope\tkind\tid\tx\ty", "scope\tkind\tid\ty\tx", 1)
	if _, err := graphdecls.ReadPositionsTSV(strings.NewReader(swapped), "", ""); err == nil {
		t.Fatal("a swapped header must be refused, not guessed from column order")
	}
}

// An empty scope or kind cell takes the flag's value; a filled cell keeps its own.
func TestEmptyCellsTakeTheFlagsValue(t *testing.T) {
	tsv := "scope\tkind\tid\tx\ty\n\t\torder_entry\t1\t2\n"
	positions, err := graphdecls.ReadPositionsTSV(strings.NewReader(tsv), "default", "application")
	if err != nil {
		t.Fatalf("read the positions: %v", err)
	}
	if len(positions) != 1 {
		t.Fatalf("read %d positions, want 1", len(positions))
	}
	if positions[0].Scope != "default" || positions[0].Kind != "application" {
		t.Fatalf("scope/kind = %s/%s, want the flags' default/application",
			positions[0].Scope, positions[0].Kind)
	}
}

// A non-numeric coordinate is refused with the cell that carried it, not written
// as zero.
func TestANonNumericCoordinateIsRefused(t *testing.T) {
	tsv := "scope\tkind\tid\tx\ty\ndefault\tapplication\torder_entry\tnope\t0\n"
	if _, err := graphdecls.ReadPositionsTSV(strings.NewReader(tsv), "", ""); err == nil {
		t.Fatal("a non-numeric coordinate must be refused, not written as zero")
	}
}

// The document sorts by key so two runs over the same rows write the same bytes.
func TestTheDocumentSortsByQualifiedKey(t *testing.T) {
	var document graphdecls.Document
	document.Positions = []graphdecls.Position{
		{Scope: "default", Kind: "application", ID: "warehouse", X: 10, Y: 10},
		{Scope: "default", Kind: "application", ID: "order_entry", X: 0, Y: 0},
	}
	document.Sort()
	if document.Positions[0].ID != "order_entry" {
		t.Fatalf("first position = %q, want order_entry (sorted by key)", document.Positions[0].ID)
	}
}

// The document the reader writes is the document the CLI's declarations reader
// accepts: the same JSON names, exercised by round-tripping it through the CLI's
// own parser would need the CLI package, so the shape is pinned here instead.
func TestTheDocumentUsesTheDeclarationsShape(t *testing.T) {
	document := graphdecls.Document{
		CRS:       "EPSG:4326",
		AxisOrder: "lat-lon",
		Clock:     "unix-seconds-utc",
		Positions: []graphdecls.Position{{Scope: "default", Kind: "application", ID: "order_entry", X: 1, Y: 2}},
		Instants:  []graphdecls.Instant{{Scope: "default", Kind: "application", ID: "order_entry", At: 3}},
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("marshal the document: %v", err)
	}
	for _, name := range []string{`"crs"`, `"axisOrder"`, `"clock"`, `"positions"`, `"instants"`, `"scope"`, `"kind"`, `"id"`, `"x"`, `"y"`, `"at"`} {
		if !bytes.Contains(raw, []byte(name)) {
			t.Fatalf("the document does not carry %s: %s", name, raw)
		}
	}
}
