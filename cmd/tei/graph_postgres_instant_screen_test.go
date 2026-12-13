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

// The positions half of this line is checked by
// graph_postgres_screen_test.go: rows in a real database → the document the
// command prints → the CLI's own reader → the geo layout → real Chromium.
//
// The instants half has no such test. Its reader has a real-database test and its
// timeline layout has screen tests, but never in one job - so nothing has taken a
// stored instant out of a database and looked at the screen it produced. A
// timeline is the layout whose arithmetic an instant most easily breaks (a
// negative instant, an instant far from the others, one identical pair), and the
// rows are where those values come from in a real run.
//
// This test runs the same line for instants. A machine without the database
// records the observation as NOT RUN; it never passes on a substitute.
func TestTheInstantRowsInRealPostgresReachTheRealScreen(t *testing.T) {
	dsn := os.Getenv("TEI_GRAPH_DECLARATIONS_PG_DSN")
	if dsn == "" {
		t.Skip("NOT RUN: TEI_GRAPH_DECLARATIONS_PG_DSN unset; this observation needs a disposable PostgreSQL and a browser")
	}
	projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureTimeSeries, "default")
	if err != nil {
		t.Fatalf("project the time-series figure: %v", err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open the disposable database: %v", err)
	}
	defer db.Close()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `drop table if exists graph_screen_instants`); err != nil {
		t.Fatalf("drop the fixture table: %v", err)
	}
	if _, err := db.ExecContext(ctx, `create table graph_screen_instants (
		scope text not null,
		kind text not null,
		id text not null,
		at double precision not null
	)`); err != nil {
		t.Fatalf("create the fixture table: %v", err)
	}
	defer db.ExecContext(ctx, `drop table if exists graph_screen_instants`)
	// The declared instants are the rows' own values, chosen to hold the shapes a
	// timeline's arithmetic meets at breadth: a negative instant, a pair sharing
	// one instant, and instants spaced far apart. They are not real times any
	// subject happened at — the test asks that the stored values reach the drawn
	// points, not that they mean a moment.
	var values []string
	for index, node := range projection.Nodes {
		at := index * 10
		switch index {
		case 1:
			at = -30 // before the origin: the transform must keep it left of the rest
		case 2:
			// The same instant as the previous subject: two instants that coincide
			// must still place two points at the same x.
			at = -30
		}
		values = append(values, fmt.Sprintf("('%s','%s','%s',%d)",
			node.Key.Scope, node.Key.Subject.Kind, node.Key.Subject.ID, at))
	}
	if _, err := db.ExecContext(ctx,
		`insert into graph_screen_instants (scope, kind, id, at) values `+strings.Join(values, ",")); err != nil {
		t.Fatalf("insert the fixture rows: %v", err)
	}

	instants, err := graphdecls.ReadInstantsFromPostgres(dsn, "graph_screen_instants", "", "")
	if err != nil {
		t.Fatalf("read the instants from PostgreSQL: %v", err)
	}
	if len(instants) != len(projection.Nodes) {
		t.Fatalf("read %d instants for %d projected subjects", len(instants), len(projection.Nodes))
	}

	// The document the command prints, written the same way it writes it.
	document := graphdecls.Document{
		Clock:    "unix-seconds-utc",
		Instants: instants,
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
	if declarations.Clock != "unix-seconds-utc" {
		t.Fatalf("the CLI read clock %q, want the declared unix-seconds-utc", declarations.Clock)
	}
	request := graphview.LayoutRequest{
		Projection: projection,
		Layout:     "timeline",
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
		Clock:      declarations.Clock,
	}
	for _, instant := range declarations.Instants {
		request.Instants = append(request.Instants, graphview.DeclaredInstant{
			Key: modelref.Key{Scope: instant.Scope, Subject: subject.Subject{Kind: instant.Kind, ID: instant.ID}},
			At:  instant.At,
		})
	}

	// The real screen: every point placed from the rows must be drawn where the
	// rows put it, and the transform must record the clock the rows were declared in.
	checkOneRealScreen(t, graphview.FigureTimeSeries, "timeline", request)
}
