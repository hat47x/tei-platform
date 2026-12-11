package studiohost

import (
	"testing"

	"tei/internal/graphview"
)

// The struct tests in graph_projection_declared_test.go fix what the host
// computes. This file fixes that the document the host ships for a
// declaration-driven layout reaches the real reference renderer with the same
// coordinates: a consumer never reads the struct, only the JSON, and geo/timeline
// are the two layouts whose points record a declared value rather than the
// layout's own choice.
//
// It reuses the answer shape and the runner from renderer_bridge_test.go: the
// question is the same one ("does the shipped document draw the placement"), only
// the layout that produced the placement is different.

// TestTheStudioHostDeclaredGeoDocumentReachesTheRenderer draws the map figure
// with the geo layout through the host and hands the shipped JSON to the real
// renderer.
func TestTheStudioHostDeclaredGeoDocumentReachesTheRenderer(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	figure := host.GraphProjection("workspace-1", "map", "", 0, 0)
	if figure.Failure != nil || figure.Value == nil {
		t.Fatalf("project the map figure: %+v", figure.Failure)
	}
	response := host.GraphProjectionDeclared("workspace-1", "map", "geo", 800, 600, geoDeclarations(*figure.Value))
	if response.Failure != nil {
		t.Fatalf("declared geo projection failed: %+v", response.Failure)
	}
	if response.Placement == nil || response.RendererInput == nil {
		t.Fatal("a declared geo placement must carry the placement and the renderer input")
	}
	answer := runStudioHostBridge(t, response)
	// Every projected node declared a position, so every node is placed, and every
	// placed point must be drawn at its own coordinate.
	if answer.Nodes != len(response.Placement.Points) {
		t.Fatalf("the renderer kept %d nodes for %d placed points", answer.Nodes, len(response.Placement.Points))
	}
	if !answer.EveryNodeHasPosition {
		t.Fatal("the renderer produced a node without a finite position")
	}
	if len(answer.NodesNotAtTheirPlacedPoint) != 0 {
		t.Fatalf("the renderer moved declared nodes away from their placed points: %v",
			answer.NodesNotAtTheirPlacedPoint)
	}
}

// TestTheStudioHostDeclaredTimelineDocumentReachesTheRenderer does the same for
// the time-series figure with the timeline layout and its declared instants.
func TestTheStudioHostDeclaredTimelineDocumentReachesTheRenderer(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	figure := host.GraphProjection("workspace-1", "time-series", "", 0, 0)
	if figure.Failure != nil || figure.Value == nil {
		t.Fatalf("project the time-series figure: %+v", figure.Failure)
	}
	response := host.GraphProjectionDeclared("workspace-1", "time-series", "timeline", 800, 600, timelineDeclarations(*figure.Value))
	if response.Failure != nil {
		t.Fatalf("declared timeline projection failed: %+v", response.Failure)
	}
	if response.Placement == nil || response.RendererInput == nil {
		t.Fatal("a declared timeline placement must carry the placement and the renderer input")
	}
	answer := runStudioHostBridge(t, response)
	if answer.Nodes != len(response.Placement.Points) {
		t.Fatalf("the renderer kept %d nodes for %d placed points", answer.Nodes, len(response.Placement.Points))
	}
	if !answer.EveryNodeHasPosition {
		t.Fatal("the renderer produced a node without a finite position")
	}
	if len(answer.NodesNotAtTheirPlacedPoint) != 0 {
		t.Fatalf("the renderer moved declared nodes away from their placed points: %v",
			answer.NodesNotAtTheirPlacedPoint)
	}
}

// TestTheStudioHostDeclaredGeoKeepsTheDeclarationOrder checks the drawn picture
// against the declaration rather than against the placement: the subject declared
// with the smallest x must be the leftmost drawn point. The fit is a uniform
// similarity transform, so order cannot swap, and a host that mixed two
// declarations would show up here even though the renderer agreed with the
// placement it was handed.
func TestTheStudioHostDeclaredGeoKeepsTheDeclarationOrder(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	figure := host.GraphProjection("workspace-1", "map", "", 0, 0)
	if figure.Failure != nil || figure.Value == nil {
		t.Fatalf("project the map figure: %+v", figure.Failure)
	}
	declarations := geoDeclarations(*figure.Value)
	response := host.GraphProjectionDeclared("workspace-1", "map", "geo", 800, 600, declarations)
	if response.Failure != nil {
		t.Fatalf("declared geo projection failed: %+v", response.Failure)
	}
	// The transform records the declared CRS and axis order; without it a drawn
	// point cannot be mapped back to the declared value.
	if response.Placement.Geo == nil {
		t.Fatal("the geo placement carries no transform")
	}
	if response.Placement.Geo.CRS != declarations.CRS {
		t.Fatalf("transform CRS = %q, want the declared %q", response.Placement.Geo.CRS, declarations.CRS)
	}
	if response.Placement.Geo.AxisOrder != declarations.AxisOrder {
		t.Fatalf("transform axis order = %q, want the declared %q",
			response.Placement.Geo.AxisOrder, declarations.AxisOrder)
	}

	// Map a declaration's subject to the projection's surface ID so the drawn
	// point can be found by identity, not by position in the list.
	surface := map[[3]string]string{}
	for _, node := range response.Value.Nodes {
		surface[[3]string{node.Key.Scope, node.Key.Subject.Kind, node.Key.Subject.ID}] = node.ID
	}
	var leftmost graphview.Point
	leftmostSet := false
	var leftmostDeclaredX float64
	for _, position := range declarations.Positions {
		id, found := surface[[3]string{position.Scope, position.Kind, position.ID}]
		if !found {
			continue // a declaration that addresses no projected node is named elsewhere; it draws nothing
		}
		if !leftmostSet || position.X < leftmostDeclaredX {
			leftmostDeclaredX = position.X
			for _, point := range response.Placement.Points {
				if point.ID == id {
					leftmost = point
					leftmostSet = true
				}
			}
		}
	}
	if !leftmostSet {
		t.Fatal("no declaration matched a drawn point")
	}
	for _, point := range response.Placement.Points {
		if point.X < leftmost.X {
			t.Fatalf("point %q is drawn at x=%v, left of the subject declared at the smallest x (%v); "+
				"the fit must not reorder declared values", point.ID, point.X, leftmostDeclaredX)
		}
	}
}
