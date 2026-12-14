package main

import (
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/operations"
	"tei/internal/subject"
)

// The screen tests draw one layout at 81 subjects and four layouts at one figure.
// The fixture tests cover every layout at three nodes. Neither walks every
// figure × every layout, so a layout that breaks at breadth on a figure nobody
// paired it with is invisible.
//
// This test places the real Workspace in all 9 figures × 6 layouts = 54
// combinations and fixes the invariants a placement must hold everywhere:
//
//   - the layout answers (no error) and the same input gives the same points;
//   - every loss is one of the 12 declared codes;
//   - a subject without a point is named by a loss (a layout may not drop it
//     silently);
//   - a declaration-driven layout (geo, timeline) places every subject when every
//     subject is declared.
//
// It needs no browser, so it runs in the ordinary Go test time.

// declaredLossCodes is the closed set, written out here as the independent
// expectation: a code the package grows without this list is a vocabulary change
// that must be looked at, not a quiet addition.
func declaredLossCodes() map[graphview.LossCode]bool {
	return map[graphview.LossCode]bool{
		graphview.LossEdgeNotDrawable:        true,
		graphview.LossSecondParent:           true,
		graphview.LossRelationNotInMatrix:    true,
		graphview.LossSelfEdge:               true,
		graphview.LossParallelEdge:           true,
		graphview.LossUnresolvableEdge:       true,
		graphview.LossTruncated:              true,
		graphview.LossNodeLimit:              true,
		graphview.LossBackEdge:               true,
		graphview.LossTransitionWithoutEvent: true,
		graphview.LossPositionMissing:        true,
		graphview.LossTimeMissing:            true,
	}
}

// combinationRequest builds the layout request for one figure × layout, with the
// declarations a declaration-driven layout needs. Each call returns a fresh
// request so the determinism check cannot be satisfied by the first call's
// leftovers.
func combinationRequest(t *testing.T, figure graphview.Figure, layout string, projection graphview.Projection) graphview.LayoutRequest {
	t.Helper()
	request := graphview.LayoutRequest{
		Projection: projection,
		Layout:     layout,
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
	}
	switch layout {
	case "geo":
		// A declared grid: index x, column y. The values are declared, not
		// derived from the model — this test is about the layout placing what it
		// was told, not about the values meaning a place.
		request.CRS = "EPSG:4326"
		request.AxisOrder = graphview.AxisOrderLatLon
		for index, node := range projection.Nodes {
			request.Positions = append(request.Positions, graphview.DeclaredPosition{
				Key: modelref.Key{Scope: node.Key.Scope, Subject: subject.Subject{Kind: node.Key.Subject.Kind, ID: node.Key.Subject.ID}},
				X:   float64(index), Y: float64(index % 10),
			})
		}
	case "timeline":
		request.Clock = "unix-seconds-utc"
		for index, node := range projection.Nodes {
			request.Instants = append(request.Instants, graphview.DeclaredInstant{
				Key: modelref.Key{Scope: node.Key.Scope, Subject: subject.Subject{Kind: node.Key.Subject.Kind, ID: node.Key.Subject.ID}},
				At:  float64(index * 10),
			})
		}
	}
	return request
}

// TestEveryFigureAndLayoutPlacesTheRealWorkspace is the 54-combination check.
func TestEveryFigureAndLayoutPlacesTheRealWorkspace(t *testing.T) {
	closed := declaredLossCodes()
	if len(closed) != 12 {
		t.Fatalf("the declared loss set has %d codes, want 12", len(closed))
	}
	for _, figure := range graphview.Figures {
		projection, scope, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, figure, "default")
		if err != nil {
			t.Fatalf("%s: project the real workspace: %v", figure, err)
		}
		if scope != "default" {
			t.Fatalf("%s: projection used scope %q, want default", figure, scope)
		}
		figure := figure
		for _, layout := range graphview.Layouts {
			layout := layout
			t.Run(string(figure)+"/"+layout, func(t *testing.T) {
				request := combinationRequest(t, figure, layout, projection)
				placement, err := graphview.Lay(request)
				if err != nil {
					t.Fatalf("%s + %s: lay: %v", figure, layout, err)
				}

				// The same input must give the same points, compared by identity
				// rather than by the order the layout happened to produce.
				again, err := graphview.Lay(combinationRequest(t, figure, layout, projection))
				if err != nil {
					t.Fatalf("%s + %s: lay again: %v", figure, layout, err)
				}
				if len(again.Points) != len(placement.Points) {
					t.Fatalf("%s + %s: two runs placed %d and %d points",
						figure, layout, len(placement.Points), len(again.Points))
				}
				first := map[string]graphview.Point{}
				for _, point := range placement.Points {
					first[point.ID] = point
				}
				for _, point := range again.Points {
					original, found := first[point.ID]
					if !found {
						t.Fatalf("%s + %s: the second run placed %q, the first did not",
							figure, layout, point.ID)
					}
					if point.X != original.X || point.Y != original.Y {
						t.Fatalf("%s + %s: %q moved between two runs: (%v,%v) then (%v,%v)",
							figure, layout, point.ID, original.X, original.Y, point.X, point.Y)
					}
				}

				// Every loss is a declared code, and it names something the
				// projection carries: a loss about nothing cannot be looked at.
				nodeIDs := map[string]bool{}
				for _, node := range projection.Nodes {
					nodeIDs[node.ID] = true
				}
				edgeIDs := map[string]bool{}
				for _, edge := range projection.Edges {
					edgeIDs[edge.ID] = true
				}
				// "layout" is the sentinel a figure×layout mismatch uses: some
				// losses are about the pair (a map is drawn faithfully only by
				// the geo layout), not about a subject. Every other loss must
				// name something this projection carries, so a loss about
				// nothing cannot be looked at.
				for _, loss := range placement.Losses {
					if !closed[loss.Code] {
						t.Fatalf("%s + %s: layout reported an undeclared loss code %q",
							figure, layout, loss.Code)
					}
					if loss.At == "" {
						t.Fatalf("%s + %s: loss %q names nothing", figure, layout, loss.Code)
					}
					if loss.At == "layout" {
						if loss.Detail == "" {
							t.Fatalf("%s + %s: a loss about the figure×layout pair must say which pair: %+v",
								figure, layout, loss)
						}
						continue
					}
					if !nodeIDs[loss.At] && !edgeIDs[loss.At] {
						t.Fatalf("%s + %s: loss %q names %q, which is neither a node, an edge, nor the layout",
							figure, layout, loss.Code, loss.At)
					}
				}

				// A subject without a point must be named by a loss. This is the
				// rule the package states: a layout that quietly omits a node
				// looks like a graph that does not contain it.
				placed := map[string]bool{}
				for _, point := range placement.Points {
					placed[point.ID] = true
				}
				lostNodes := map[string]bool{}
				for _, loss := range placement.Losses {
					if nodeIDs[loss.At] {
						lostNodes[loss.At] = true
					}
				}
				for id := range nodeIDs {
					if placed[id] || lostNodes[id] {
						continue
					}
					t.Fatalf("%s + %s: subject %q has neither a point nor a loss; a layout may not drop it silently",
						figure, layout, id)
				}

				// A declaration-driven layout declares every subject here, so it
				// must place every subject: a loss of position-missing/time-missing
				// would mean the declaration did not reach the layout.
				if layout == "geo" || layout == "timeline" {
					if len(placement.Points) != len(projection.Nodes) {
						t.Fatalf("%s + %s: placed %d of %d subjects although every subject was declared",
							figure, layout, len(placement.Points), len(projection.Nodes))
					}
					for _, loss := range placement.Losses {
						if loss.Code == graphview.LossPositionMissing || loss.Code == graphview.LossTimeMissing {
							t.Fatalf("%s + %s: the layout reported %q although every subject was declared (%s)",
								figure, layout, loss.Code, loss.At)
						}
					}
				}
			})
		}
	}
}
