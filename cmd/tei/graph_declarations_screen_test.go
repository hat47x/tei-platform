package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/operations"
	"tei/internal/subject"
	"tei/tools/reference-graph-declarations"
)

// The producer of a declarations document (tools/reference-graph-declarations)
// and the real screen have separate tests: one writes and parses the document, the
// other draws a synthetic declaration. Neither would catch a producer whose output
// the CLI's own reader rejects, or a document whose declared coordinates the
// browser draws somewhere else.
//
// This test runs the whole line once: rows → the document the command prints →
// the CLI's declarations reader → the layout → real Chromium.

// declaredGridTSV writes one row per projected node: x is the node's index and y
// is its index modulo ten. The values are declared, not derived from the model;
// the test asks that they survive to the drawn points.
func declaredGridTSV(projection graphview.Projection) string {
	var builder strings.Builder
	builder.WriteString("scope\tkind\tid\tx\ty\n")
	for index, node := range projection.Nodes {
		builder.WriteString(node.Key.Scope)
		builder.WriteString("\t")
		builder.WriteString(node.Key.Subject.Kind)
		builder.WriteString("\t")
		builder.WriteString(node.Key.Subject.ID)
		builder.WriteString("\t")
		builder.WriteString(strconv.Itoa(index))
		builder.WriteString("\t")
		builder.WriteString(strconv.Itoa(index % 10))
		builder.WriteString("\n")
	}
	return builder.String()
}

// TestTheDeclarationsCommandOutputIsDrawnOnTheRealScreen is the end-to-end line.
func TestTheDeclarationsCommandOutputIsDrawnOnTheRealScreen(t *testing.T) {
	projection, usedScope, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureMap, "default")
	if err != nil {
		t.Fatalf("project the map figure: %v", err)
	}
	if usedScope != "default" {
		t.Fatalf("projection used scope %q, want default", usedScope)
	}

	// The rows the command reads.
	positions, err := graphdecls.ReadPositionsTSV(strings.NewReader(declaredGridTSV(projection)), "", "")
	if err != nil {
		t.Fatalf("read the positions: %v", err)
	}
	if len(positions) != len(projection.Nodes) {
		t.Fatalf("read %d positions for %d nodes", len(positions), len(projection.Nodes))
	}

	// The document the command prints: the same struct, sorted and indented the
	// same way cmd/tei-graph-declarations does.
	document := graphdecls.Document{
		CRS:       "EPSG:4326",
		AxisOrder: graphview.AxisOrderLatLon,
		Positions: positions,
	}
	document.Sort()
	raw, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		t.Fatalf("marshal the document the command prints: %v", err)
	}
	path := filepath.Join(t.TempDir(), "declarations.json")
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatalf("write the command output: %v", err)
	}

	// The CLI's own reader: a document the command prints must be one the flag
	// accepts, and the acceptance is checked by the same function the flag uses.
	declarations, err := readGraphDeclarations(path)
	if err != nil {
		t.Fatalf("the CLI's declarations reader rejected the command's output: %v", err)
	}
	if declarations.CRS != document.CRS || declarations.AxisOrder != document.AxisOrder {
		t.Fatalf("the CLI read %q/%q, want the declared %q/%q",
			declarations.CRS, declarations.AxisOrder, document.CRS, document.AxisOrder)
	}
	if len(declarations.Positions) != len(document.Positions) {
		t.Fatalf("the CLI read %d positions, want %d", len(declarations.Positions), len(document.Positions))
	}

	// The layout the CLI builds from that file.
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

	// And the real screen: every placed point must be drawn at its coordinate.
	checkOneRealScreen(t, graphview.FigureMap, "geo", request)
}
