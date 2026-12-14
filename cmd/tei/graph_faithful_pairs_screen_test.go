package main

import (
	"testing"

	"tei/internal/graphview"
	"tei/internal/operations"
)

// The real-screen checks cover every figure at grid, network at four layouts, and
// the two declaration-driven pairs. A figure's *faithful* layout — the one the
// package says draws it without a figure×layout loss — is not always grid, so
// some faithful pairs have never been drawn at 81 subjects: hierarchy/layered,
// sequence/sequence, flow/sequence, state/layered (and table, which has no
// mismatch penalty, at a non-grid layout).
//
// This test draws those pairs. The pairs are the census's faithful ones
// (cmd/tei/graph_loss_census_test.go records which pair carries no loss); drawing
// them is the point, not discovering them again.

// faithfulPairsNotYetDrawn is the table. Each pair is one the census records as
// loss-free and the existing screen tests do not draw.
func faithfulPairsNotYetDrawn() []struct {
	figure graphview.Figure
	layout string
} {
	return []struct {
		figure graphview.Figure
		layout string
	}{
		{graphview.FigureHierarchy, "layered"},
		{graphview.FigureSequence, "sequence"},
		{graphview.FigureFlow, "sequence"},
		{graphview.FigureState, "layered"},
		{graphview.FigureTable, "layered"},
	}
}

// TestTheFaithfulPairsAreDrawnOnTheRealScreen draws each faithful pair at the
// full breadth of the reference Workspace and requires the browser's circles to be
// exactly the placed points.
func TestTheFaithfulPairsAreDrawnOnTheRealScreen(t *testing.T) {
	bounds := graphview.Bounds{Width: 1200, Height: 800, Padding: 40}
	for _, pair := range faithfulPairsNotYetDrawn() {
		pair := pair
		t.Run(string(pair.figure)+"/"+pair.layout, func(t *testing.T) {
			projection, scope, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, pair.figure, "default")
			if err != nil {
				t.Fatalf("%s: project the real workspace: %v", pair.figure, err)
			}
			if scope != "default" {
				t.Fatalf("%s: projection used scope %q, want default", pair.figure, scope)
			}
			checkOneRealScreen(t, pair.figure, pair.layout, graphview.LayoutRequest{
				Projection: projection, Layout: pair.layout, Bounds: bounds,
			})
		})
	}
}
