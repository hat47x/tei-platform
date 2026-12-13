package main

import (
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/operations"
)

// The rows-to-screen test above needs a database and is NOT RUN without one. This
// test answers the half that a machine without a database can still answer: given
// the *declared* instants (the same shapes the rows carry — a negative instant, a
// pair sharing one instant, and instants spaced far apart), does the picture keep
// them?
//
// Agreement between the placement and the drawn points is not enough on its own:
// the renderer draws whatever the placement says, so it agrees even when the
// layout computed the wrong picture from the right declaration. These assertions
// compare the declaration with the drawn points instead.
func TestTheDeclaredInstantsKeepTheirOrderOnTheRealScreen(t *testing.T) {
	projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureTimeSeries, "default")
	if err != nil {
		t.Fatalf("project the time-series figure: %v", err)
	}

	// The declared instants, in the shapes a timeline's arithmetic meets at
	// breadth. They are declared, not derived: the test asks that they survive.
	declared := map[modelref.Key]float64{}
	request := graphview.LayoutRequest{
		Projection: projection,
		Layout:     "timeline",
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
		Clock:      "unix-seconds-utc",
	}
	for index, node := range projection.Nodes {
		at := float64(index * 10)
		switch index {
		case 1:
			at = -30 // before the origin
		case 2:
			at = -30 // the same instant as index 1
		}
		declared[node.Key] = at
		request.Instants = append(request.Instants, graphview.DeclaredInstant{Key: node.Key, At: at})
	}

	checkOneRealScreen(t, graphview.FigureTimeSeries, "timeline", request)
	placement, err := graphview.Lay(request)
	if err != nil {
		t.Fatalf("lay: %v", err)
	}

	// The transform records the declared clock; without it a drawn point cannot
	// be mapped back to the declared instant.
	if placement.Time == nil || placement.Time.Clock != "unix-seconds-utc" {
		t.Fatalf("the timeline placement carries no declared clock: %+v", placement.Time)
	}

	// Map a declaration's subject to the projection's surface ID so a drawn point
	// is found by identity, not by its position in the list.
	surface := map[modelref.Key]string{}
	for _, node := range projection.Nodes {
		surface[node.Key] = node.ID
	}
	drawn := map[string]graphview.Point{}
	for _, point := range placement.Points {
		drawn[point.ID] = point
	}

	// The subject declared at the smallest instant must be the leftmost drawn
	// point: the fit is a monotone transform in the declared instant.
	var smallest float64
	var smallestKey modelref.Key
	smallestSet := false
	for key, at := range declared {
		if !smallestSet || at < smallest {
			smallest, smallestKey, smallestSet = at, key, true
		}
	}
	if !smallestSet {
		t.Fatal("no instant was declared")
	}
	leftmost, ok := drawn[surface[smallestKey]]
	if !ok {
		t.Fatalf("the subject declared at the smallest instant was not drawn: %v", smallestKey)
	}
	for id, point := range drawn {
		if point.X < leftmost.X {
			t.Fatalf("point %q is drawn at x=%v, left of the subject declared at the smallest instant (%v)",
				id, point.X, smallest)
		}
	}

	// The two subjects declared at the same instant must be drawn at the same x:
	// a timeline that nudged one of them would be inventing a difference the
	// declaration does not carry.
	var sameInstantIDs []string
	for key, at := range declared {
		if at == smallest {
			sameInstantIDs = append(sameInstantIDs, surface[key])
		}
	}
	if len(sameInstantIDs) < 2 {
		t.Fatalf("the fixture declared only one instant at the minimum (%v); the coincidence check cannot mean anything", smallest)
	}
	first := drawn[sameInstantIDs[0]]
	for _, id := range sameInstantIDs[1:] {
		point := drawn[id]
		if point.X != first.X {
			t.Fatalf("subjects sharing the declared instant %v are drawn at x=%v and x=%v",
				smallest, first.X, point.X)
		}
	}
}
