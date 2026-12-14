package graphdecls_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"tei/internal/studiohost"
	"tei/tools/internal/postgresdb"
	"tei/tools/reference-graph-declarations"
)

// The reader writes the document; the Studio host and the CLI read it. This file
// closes the loop: the document the reader emits parses into the shape the readers
// use, with the declared values intact.
//
// A real PostgreSQL source is exercised too, gated on a disposable database: a
// run that draws a map from a table must read the table, and a machine without a
// database cannot answer that. A skip is recorded as NOT RUN, never as success.

// TestTheDocumentParsesIntoTheHostShape is the document → reader contract.
func TestTheDocumentParsesIntoTheHostShape(t *testing.T) {
	var document graphdecls.Document
	document.CRS = "EPSG:4326"
	document.AxisOrder = "lat-lon"
	document.Clock = "unix-seconds-utc"
	document.Positions = []graphdecls.Position{
		{Scope: "default", Kind: "application", ID: "order_entry", X: 1.5, Y: -2.25},
	}
	document.Instants = []graphdecls.Instant{
		{Scope: "default", Kind: "application", ID: "order_entry", At: 1767225600},
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("marshal the document: %v", err)
	}
	var host studiohost.GraphDeclarations
	if err := json.Unmarshal(raw, &host); err != nil {
		t.Fatalf("the host shape could not read the reader's document: %v\n%s", err, raw)
	}
	if host.CRS != document.CRS || host.AxisOrder != document.AxisOrder || host.Clock != document.Clock {
		t.Fatalf("the host read %q/%q/%q, want %q/%q/%q",
			host.CRS, host.AxisOrder, host.Clock, document.CRS, document.AxisOrder, document.Clock)
	}
	if len(host.Positions) != 1 || len(host.Instants) != 1 {
		t.Fatalf("the host read %d positions and %d instants, want 1 and 1",
			len(host.Positions), len(host.Instants))
	}
	if host.Positions[0].X != 1.5 || host.Positions[0].Y != -2.25 {
		t.Fatalf("the host read (%v,%v), want (1.5,-2.25)",
			host.Positions[0].X, host.Positions[0].Y)
	}
	if host.Instants[0].At != 1767225600 {
		t.Fatalf("the host read at=%v, want 1767225600", host.Instants[0].At)
	}
}

// TestReadingPositionsFromRealPostgres is the real-database leg. It needs a
// disposable PostgreSQL: without one the observation is NOT RUN, and this test
// says so instead of passing on a synthetic substitute.
func TestReadingPositionsFromRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_GRAPH_DECLARATIONS_PG_DSN")
	if dsn == "" {
		t.Skip("NOT RUN: TEI_GRAPH_DECLARATIONS_PG_DSN unset; this observation needs a disposable PostgreSQL")
	}
	db, err := postgresdb.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open the disposable database: %v", err)
	}
	defer db.Close()
	// The table is created and dropped here: the observation is the read, and the
	// fixture must not outlive it.
	if _, err := db.ExecContext(context.Background(), `drop table if exists graph_positions`); err != nil {
		t.Fatalf("drop the fixture table: %v", err)
	}
	if _, err := db.ExecContext(context.Background(), `create table graph_positions (
		scope text not null,
		kind text not null,
		id text not null,
		x double precision not null,
		y double precision not null
	)`); err != nil {
		t.Fatalf("create the fixture table: %v", err)
	}
	defer db.ExecContext(context.Background(), `drop table if exists graph_positions`)
	// Hand-written rows: the expected read is these three, at these coordinates.
	if _, err := db.ExecContext(context.Background(), `insert into graph_positions (scope, kind, id, x, y) values
		('default', 'application', 'order_entry', 0, 0),
		('default', 'application', 'repair_intake', 10, 0),
		('default', 'application', 'warehouse', 10, 10)`); err != nil {
		t.Fatalf("insert the fixture rows: %v", err)
	}
	positions, err := graphdecls.ReadPositionsFromPostgres(dsn, "graph_positions", "default", "application")
	if err != nil {
		t.Fatalf("read the positions from PostgreSQL: %v", err)
	}
	if len(positions) != 3 {
		t.Fatalf("read %d positions, want 3", len(positions))
	}
	want := map[string][2]float64{
		"order_entry":   {0, 0},
		"repair_intake": {10, 0},
		"warehouse":     {10, 10},
	}
	for _, position := range positions {
		expected, found := want[position.ID]
		if !found {
			t.Fatalf("unexpected position %q", position.ID)
		}
		if position.X != expected[0] || position.Y != expected[1] {
			t.Fatalf("%s = (%v,%v), want (%v,%v): the read must carry the stored values",
				position.ID, position.X, position.Y, expected[0], expected[1])
		}
		// The id column is the subject id; the scope and kind columns are carried
		// as stored, not inferred from the flags.
		if position.Scope != "default" || position.Kind != "application" {
			t.Fatalf("%s: scope/kind = %s/%s, want the stored default/application",
				position.ID, position.Scope, position.Kind)
		}
	}
	// A relation that is not a table is refused by the query, not read as an
	// empty document: an empty document would draw every subject as
	// position-missing and look like a data problem.
	if _, err := graphdecls.ReadPositionsFromPostgres(dsn, "graph_positions_missing", "", ""); err == nil {
		t.Fatal("a missing relation must be refused, not read as an empty document")
	}
}
