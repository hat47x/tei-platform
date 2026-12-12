package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/graphview"
	"tei/internal/operations"
	"tei/internal/studiohost"
	"tei/tools/reference-graph-declarations"
)

// The declarations document now has a producer (tools/reference-graph-declarations,
// from a TSV or a real PostgreSQL table) and two consumers: the CLI's
// `-declarations` flag and the Studio host's GraphProjectionDeclared. Each link
// has its own test. This one closes the pair: the *same* document, read through
// both consumers, places the same points at the same coordinates.
//
// The two consumers reach the layout by different routes (a file flag versus a
// host method), so a document that one accepts and the other silently drops would
// leave the two surfaces drawing different pictures from the same declared data.

// declarationPairsFor generates one declared position per projected node, a grid
// in the projection's own scope: index x, column y. The values are declared, not
// derived from the model — the test is about the document surviving both routes.
func declarationPairsFor(t *testing.T, projection graphview.Projection) graphdecls.Document {
	t.Helper()
	var document graphdecls.Document
	document.CRS = "EPSG:4326"
	document.AxisOrder = graphview.AxisOrderLatLon
	for index, node := range projection.Nodes {
		document.Positions = append(document.Positions, graphdecls.Position{
			Scope: node.Key.Scope,
			Kind:  node.Key.Subject.Kind,
			ID:    node.Key.Subject.ID,
			X:     float64(index),
			Y:     float64(index % 2),
		})
	}
	return document
}

// pointCoordinates names a placement's points by their identity so two placements
// can be compared without depending on their order.
func pointCoordinates(placement graphview.Placement) map[string][2]float64 {
	points := make(map[string][2]float64, len(placement.Points))
	for _, point := range placement.Points {
		points[point.ID] = [2]float64{point.X, point.Y}
	}
	return points
}

// TestTheSameDeclarationsPlaceTheSamePointsInTheCLIAndTheHost is the pair check.
func TestTheSameDeclarationsPlaceTheSamePointsInTheCLIAndTheHost(t *testing.T) {
	workspace := graphTestWorkspace
	// The CLI route needs a projection to build the document from; the map figure
	// is the declared-driven one this document belongs to.
	// The host projects in the scope it fixes (reference-observation); the CLI
	// takes -scope. The pair below asks the CLI for the host scope so one
	// document addresses the same qualified keys on both routes.
	const pairScope = "reference-observation"
	figure, usedScope, err := operations.ProjectWorkspaceGraphInScope(workspace, graphview.FigureMap, pairScope)
	if err != nil {
		t.Fatalf("project the map figure: %v", err)
	}
	document := declarationPairsFor(t, figure)
	document.Sort()
	raw, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		t.Fatalf("marshal the declarations document: %v", err)
	}
	documentPath := filepath.Join(t.TempDir(), "declarations.json")
	if err := os.WriteFile(documentPath, raw, 0o600); err != nil {
		t.Fatalf("write the declarations document: %v", err)
	}

	// Path A: the CLI flag reads the file.
	var cliOut bytes.Buffer
	code, err := graphCommand(&cliOut, graphArgs{
		Workspace:        workspace,
		Figure:           "map",
		Layout:           "geo",
		Width:            1200,
		Height:           800,
		Scope:            pairScope,
		DeclarationsPath: documentPath,
	})
	if err != nil {
		t.Fatalf("the CLI returned a process error: %v", err)
	}
	if code != 0 {
		t.Fatalf("the CLI refused the document (exit %d): %s", code, cliOut.String())
	}
	var cliEnvelope struct {
		Result graphReport `json:"result"`
	}
	if err := json.Unmarshal(cliOut.Bytes(), &cliEnvelope); err != nil {
		t.Fatalf("the CLI did not write JSON: %v\n%s", err, cliOut.String())
	}
	if cliEnvelope.Result.Placement == nil {
		t.Fatalf("the CLI placed nothing: %s", cliOut.String())
	}
	if len(cliEnvelope.Result.DeclarationsUnmatched) != 0 {
		t.Fatalf("the CLI found declarations it could not place: %v", cliEnvelope.Result.DeclarationsUnmatched)
	}

	// Path B: the host method takes the same document as an argument.
	absoluteWorkspace, err := filepath.Abs(workspace)
	if err != nil {
		t.Fatalf("resolve the workspace path: %v", err)
	}
	host, err := studiohost.NewReadOnly([]string{absoluteWorkspace})
	if err != nil {
		t.Fatalf("the host refused the workspace: %v", err)
	}
	var hostDeclarations studiohost.GraphDeclarations
	if err := json.Unmarshal(raw, &hostDeclarations); err != nil {
		t.Fatalf("the host shape could not read the document: %v", err)
	}
	response := host.GraphProjectionDeclared("workspace-1", "map", "geo", 1200, 800, hostDeclarations)
	if response.Failure != nil {
		t.Fatalf("the host refused the document: %+v", response.Failure)
	}
	if response.Placement == nil {
		t.Fatal("the host placed nothing")
	}
	if len(response.DeclarationsUnmatched) != 0 {
		t.Fatalf("the host found declarations it could not place: %v", response.DeclarationsUnmatched)
	}

	// The pair claim: the same document places the same points.
	cliPoints := pointCoordinates(*cliEnvelope.Result.Placement)
	hostPoints := pointCoordinates(*response.Placement)
	if len(cliPoints) != len(hostPoints) {
		t.Fatalf("the CLI placed %d points and the host placed %d from the same document",
			len(cliPoints), len(hostPoints))
	}
	if usedScope != pairScope {
		t.Fatalf("the CLI projection used scope %q, want %q", usedScope, pairScope)
	}
	if len(cliPoints) != len(figure.Nodes) {
		t.Fatalf("placed %d points for %d declared subjects; every subject declared a position",
			len(cliPoints), len(figure.Nodes))
	}
	for id, cliPoint := range cliPoints {
		hostPoint, found := hostPoints[id]
		if !found {
			t.Fatalf("the host placed no point for %s although the CLI did", id)
		}
		if cliPoint != hostPoint {
			t.Fatalf("%s: the CLI placed (%v,%v) and the host placed (%v,%v) from the same document",
				id, cliPoint[0], cliPoint[1], hostPoint[0], hostPoint[1])
		}
	}
	// Both routes must record the same declared transform: the point coordinates
	// are only meaningful with the CRS and axis order the document stated.
	if cliEnvelope.Result.Placement.Geo == nil || response.Placement.Geo == nil {
		t.Fatal("a declared geo placement carries no transform")
	}
	if cliEnvelope.Result.Placement.Geo.CRS != document.CRS ||
		response.Placement.Geo.CRS != document.CRS {
		t.Fatalf("transforms: CLI %q host %q, want the declared %q",
			cliEnvelope.Result.Placement.Geo.CRS, response.Placement.Geo.CRS, document.CRS)
	}
	if cliEnvelope.Result.Placement.Geo.AxisOrder != document.AxisOrder ||
		response.Placement.Geo.AxisOrder != document.AxisOrder {
		t.Fatalf("axis orders: CLI %q host %q, want the declared %q",
			cliEnvelope.Result.Placement.Geo.AxisOrder, response.Placement.Geo.AxisOrder, document.AxisOrder)
	}
}
