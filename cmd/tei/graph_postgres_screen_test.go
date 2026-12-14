package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/operations"
	"tei/internal/subject"
	"tei/tools/reference-graph-declarations"
)

// The declarations reader's real-database test and the real-screen test each run,
// but never in the same job: the first needs a PostgreSQL and the second needs a
// browser. So no test has ever taken a row out of a database and looked at the
// screen that row produced.
//
// This one runs the whole line where both are available: insert the rows → read
// them through the reader → write the document the command prints → the CLI's own
// reader → layout → real Chromium. A machine with only one of the two records the
// observation as NOT RUN; it never passes on a substitute.
func TestTheRowsInRealPostgresReachTheRealScreen(t *testing.T) {
	dsn := os.Getenv("TEI_GRAPH_DECLARATIONS_PG_DSN")
	if dsn == "" {
		t.Skip("NOT RUN: TEI_GRAPH_DECLARATIONS_PG_DSN unset; this observation needs a disposable PostgreSQL and a browser")
	}
	projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureMap, "default")
	if err != nil {
		t.Fatalf("project the map figure: %v", err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open the disposable database: %v", err)
	}
	defer db.Close()
	ctx := context.Background()
	// The fixture is this test's own table: it is created and dropped here so the
	// observation leaves the database as it found it.
	if _, err := db.ExecContext(ctx, `drop table if exists graph_screen_positions`); err != nil {
		t.Fatalf("drop the fixture table: %v", err)
	}
	if _, err := db.ExecContext(ctx, `create table graph_screen_positions (
		scope text not null,
		kind text not null,
		id text not null,
		x double precision not null,
		y double precision not null
	)`); err != nil {
		t.Fatalf("create the fixture table: %v", err)
	}
	defer db.ExecContext(ctx, `drop table if exists graph_screen_positions`)
	// One row per projected subject, at a declared grid. The values are the rows';
	// the test asks that the drawn points carry them.
	var values []string
	for index, node := range projection.Nodes {
		values = append(values, fmt.Sprintf("('%s','%s','%s',%d,%d)",
			node.Key.Scope, node.Key.Subject.Kind, node.Key.Subject.ID, index, index%10))
	}
	if _, err := db.ExecContext(ctx,
		`insert into graph_screen_positions (scope, kind, id, x, y) values `+strings.Join(values, ",")); err != nil {
		t.Fatalf("insert the fixture rows: %v", err)
	}

	positions, err := graphdecls.ReadPositionsFromPostgres(dsn, "graph_screen_positions", "", "")
	if err != nil {
		t.Fatalf("read the positions from PostgreSQL: %v", err)
	}
	if len(positions) != len(projection.Nodes) {
		t.Fatalf("read %d positions for %d projected subjects", len(positions), len(projection.Nodes))
	}

	// The document the command prints, written the same way it writes it.
	document := graphdecls.Document{
		CRS:       "EPSG:4326",
		AxisOrder: graphview.AxisOrderLatLon,
		Positions: positions,
	}
	document.Sort()
	raw, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		t.Fatalf("marshal the command output: %v", err)
	}
	path := filepath.Join(t.TempDir(), "declarations.json")
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatalf("write the command output: %v", err)
	}

	// The CLI's own reader, so an output the flag would reject fails here.
	declarations, err := readGraphDeclarations(path)
	if err != nil {
		t.Fatalf("the CLI's declarations reader rejected the document: %v", err)
	}
	request := graphview.LayoutRequest{
		Projection: projection,
		Layout:     "geo",
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
		CRS:        declarations.CRS,
		AxisOrder:  declarations.AxisOrder,
	}
	for _, position := range declarations.Positions {
		request.Positions = append(request.Positions, graphview.DeclaredPosition{
			Key: modelref.Key{Scope: position.Scope, Subject: subject.Subject{Kind: position.Kind, ID: position.ID}},
			X:   position.X, Y: position.Y,
		})
	}

	// The real screen: every point placed from the rows must be drawn where the
	// rows put it.
	checkOneRealScreen(t, graphview.FigureMap, "geo", request)
}
