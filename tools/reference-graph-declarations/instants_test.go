package graphdecls_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"tei/tools/internal/postgresdb"
	"tei/tools/reference-graph-declarations"
)

// The timeline layout draws declared instants, and the reader writes them from a
// TSV or a real PostgreSQL relation. The positions half has its own tests; these
// cover the instants half, which until now was written but never exercised — a
// path that costs nothing to keep working and everything to discover broken on the
// one run that draws a timeline.
//
// The expected values are computed from the fixtures, not copied from the reader.

const instantsReaderTSV = `scope	kind	id	at
default	application	order_entry	0
default	application	repair_intake	90
default	application	warehouse	-30
`

// TestReadInstantsWritesTheDeclaredInstants is the hand-computed expected.
func TestReadInstantsWritesTheDeclaredInstants(t *testing.T) {
	instants, err := graphdecls.ReadInstantsTSV(strings.NewReader(instantsReaderTSV), "", "")
	if err != nil {
		t.Fatalf("read the instants: %v", err)
	}
	if len(instants) != 3 {
		t.Fatalf("read %d instants, want 3", len(instants))
	}
	// The fixture's instants are 0, 90 and -30: the negative one is deliberate.
	// A reader that clamped or took an absolute value would still produce three
	// rows, so the values themselves are checked.
	want := map[string]float64{
		"order_entry":   0,
		"repair_intake": 90,
		"warehouse":     -30,
	}
	for _, instant := range instants {
		expected, found := want[instant.ID]
		if !found {
			t.Fatalf("unexpected instant %q", instant.ID)
		}
		if instant.At != expected {
			t.Fatalf("%s: at = %v, want %v: the reader must carry the stored value", instant.ID, instant.At, expected)
		}
		if instant.Scope != "default" || instant.Kind != "application" {
			t.Fatalf("%s: scope/kind = %s/%s, want default/application",
				instant.ID, instant.Scope, instant.Kind)
		}
	}
}

// A header that names the position columns on an instant source is refused: at
// and y are both floats, so a swapped header would read a number and draw a
// timeline from coordinates without anything noticing.
func TestAnInstantSourceWithAPositionHeaderIsRefused(t *testing.T) {
	swapped := strings.Replace(instantsReaderTSV, "scope\tkind\tid\tat", "scope\tkind\tid\ty", 1)
	if _, err := graphdecls.ReadInstantsTSV(strings.NewReader(swapped), "", ""); err == nil {
		t.Fatal("an instant source with a position header must be refused, not read by column order")
	}
}

// A non-numeric instant is refused with the cell that carried it, not written as
// zero: zero is a real instant (the Unix epoch) and would pass as a declared time.
func TestANonNumericInstantIsRefused(t *testing.T) {
	tsv := "scope\tkind\tid\tat\ndefault\tapplication\torder_entry\tlater\n"
	if _, err := graphdecls.ReadInstantsTSV(strings.NewReader(tsv), "", ""); err == nil {
		t.Fatal("a non-numeric instant must be refused, not written as zero")
	}
}

// TestReadingInstantsFromRealPostgres is the real-database leg for instants. It
// needs a disposable PostgreSQL; without one the observation is NOT RUN.
func TestReadingInstantsFromRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_GRAPH_DECLARATIONS_PG_DSN")
	if dsn == "" {
		t.Skip("NOT RUN: TEI_GRAPH_DECLARATIONS_PG_DSN unset; this observation needs a disposable PostgreSQL")
	}
	db, err := postgresdb.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open the disposable database: %v", err)
	}
	defer db.Close()
	if _, err := db.ExecContext(context.Background(), `drop table if exists graph_instants`); err != nil {
		t.Fatalf("drop the fixture table: %v", err)
	}
	if _, err := db.ExecContext(context.Background(), `create table graph_instants (
		scope text not null,
		kind text not null,
		id text not null,
		at double precision not null
	)`); err != nil {
		t.Fatalf("create the fixture table: %v", err)
	}
	defer db.ExecContext(context.Background(), `drop table if exists graph_instants`)
	if _, err := db.ExecContext(context.Background(), `insert into graph_instants (scope, kind, id, at) values
		('default', 'application', 'order_entry', 0),
		('default', 'application', 'repair_intake', 90),
		('default', 'application', 'warehouse', -30)`); err != nil {
		t.Fatalf("insert the fixture rows: %v", err)
	}
	instants, err := graphdecls.ReadInstantsFromPostgres(dsn, "graph_instants", "default", "application")
	if err != nil {
		t.Fatalf("read the instants from PostgreSQL: %v", err)
	}
	if len(instants) != 3 {
		t.Fatalf("read %d instants, want 3", len(instants))
	}
	want := map[string]float64{"order_entry": 0, "repair_intake": 90, "warehouse": -30}
	for _, instant := range instants {
		expected, found := want[instant.ID]
		if !found {
			t.Fatalf("unexpected instant %q", instant.ID)
		}
		if instant.At != expected {
			t.Fatalf("%s: at = %v, want %v: the read must carry the stored value", instant.ID, instant.At, expected)
		}
	}
}
