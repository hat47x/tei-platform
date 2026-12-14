package main

import (
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/operations"
	"tei/internal/subject"
)

// Every declaration-driven check so far declares every subject: the picture is
// complete and the only question is whether the points land where they were
// declared. The other half is the incomplete one — a caller declares some subjects
// and leaves the rest out. The layout must name the missing ones and place only
// what it was given; the screen must draw exactly those points and nothing else.
//
// Nothing checked the screen side of that: a renderer that invented a point for an
// undeclared subject, or drew one at the origin, would have passed every existing
// check because no existing check has a placement with a missing subject.

// partialPlacementRequest declares every other subject and leaves the rest
// undeclared. The undeclared half is exactly half of the subjects, so a placement
// that dropped or invented one is visible in the counts.
func partialPlacementRequest(t *testing.T, figure graphview.Figure, layout string) (graphview.LayoutRequest, map[string]bool) {
	t.Helper()
	projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, figure, "default")
	if err != nil {
		t.Fatalf("%s: project the real workspace: %v", figure, err)
	}
	request := graphview.LayoutRequest{
		Projection: projection,
		Layout:     layout,
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
	}
	declared := map[string]bool{}
	for index, node := range projection.Nodes {
		key := modelref.Key{Scope: node.Key.Scope, Subject: subject.Subject{Kind: node.Key.Subject.Kind, ID: node.Key.Subject.ID}}
		if index%2 == 1 {
			// This subject is deliberately not declared.
			continue
		}
		declared[node.ID] = true
		switch layout {
		case "geo":
			request.Positions = append(request.Positions, graphview.DeclaredPosition{
				Key: key, X: float64(index), Y: float64(index % 10),
			})
		case "timeline":
			request.Instants = append(request.Instants, graphview.DeclaredInstant{
				Key: key, At: float64(index * 10),
			})
		}
	}
	switch layout {
	case "geo":
		request.CRS = "EPSG:4326"
		request.AxisOrder = graphview.AxisOrderLatLon
	case "timeline":
		request.Clock = "unix-seconds-utc"
	default:
		t.Fatalf("the partial-declaration check only applies to geo and timeline, not %q", layout)
	}
	return request, declared
}

// TestThePartialDeclarationsAreMissingAndNotDrawn is the incomplete-declaration
// check on the real screen.
func TestThePartialDeclarationsAreMissingAndNotDrawn(t *testing.T) {
	cases := []struct {
		figure   graphview.Figure
		layout   string
		missCode graphview.LossCode
	}{
		{graphview.FigureMap, "geo", graphview.LossPositionMissing},
		{graphview.FigureTimeSeries, "timeline", graphview.LossTimeMissing},
	}
	for _, c := range cases {
		c := c
		t.Run(string(c.figure)+"/"+c.layout, func(t *testing.T) {
			request, declared := partialPlacementRequest(t, c.figure, c.layout)
			placement, err := graphview.Lay(request)
			if err != nil {
				t.Fatalf("%s + %s: lay: %v", c.figure, c.layout, err)
			}

			// Only the declared subjects are placed, and the count says so.
			if len(placement.Points) != len(declared) {
				t.Fatalf("%s + %s: placed %d points for %d declared subjects",
					c.figure, c.layout, len(placement.Points), len(declared))
			}
			if len(placement.Points) >= len(placement.Projection.Nodes) {
				t.Fatalf("%s + %s: the undeclared subjects were placed too", c.figure, c.layout)
			}
			for _, point := range placement.Points {
				if !declared[point.ID] {
					t.Fatalf("%s + %s: the layout placed %q, which the caller did not declare",
						c.figure, c.layout, point.ID)
				}
			}

			// Every undeclared subject is named by the expected loss, and nothing
			// else is named: a loss about a declared subject would mean the
			// declaration did not arrive.
			misdirected := 0
			named := map[string]bool{}
			for _, loss := range placement.Losses {
				if loss.Code != c.missCode {
					misdirected++
					continue
				}
				if declared[loss.At] {
					t.Fatalf("%s + %s: %q was declared but reported as %q",
						c.figure, c.layout, loss.At, loss.Code)
				}
				named[loss.At] = true
			}
			if misdirected != 0 {
				t.Fatalf("%s + %s: the placement reported %d losses other than %q",
					c.figure, c.layout, misdirected, c.missCode)
			}
			for _, node := range placement.Projection.Nodes {
				if declared[node.ID] {
					continue
				}
				if !named[node.ID] {
					t.Fatalf("%s + %s: subject %q was not declared and no loss names it",
						c.figure, c.layout, node.ID)
				}
			}

			// The real screen: exactly the placed points, nothing invented.
			path := writeRealScreenPlacement(t, placement)
			receipt := runRealScreenCheck(t, path)
			if receipt.Browser != "real-chrome-headless" {
				t.Fatalf("%s + %s: receipt browser = %q", c.figure, c.layout, receipt.Browser)
			}
			if !receipt.SVG {
				t.Fatalf("%s + %s: the renderer mounted no svg", c.figure, c.layout)
			}
			if len(receipt.PageErrors) != 0 {
				t.Fatalf("%s + %s: the page raised errors: %v", c.figure, c.layout, receipt.PageErrors)
			}
			if receipt.NodeCount != len(placement.Points) {
				t.Fatalf("%s + %s: the browser compared %d points, want %d",
					c.figure, c.layout, receipt.NodeCount, len(placement.Points))
			}
			if receipt.DrawnCircles != len(placement.Points) {
				t.Fatalf("%s + %s: the browser drew %d circles for %d placed points; an undeclared subject must not be drawn",
					c.figure, c.layout, receipt.DrawnCircles, len(placement.Points))
			}
			if !receipt.EveryPlacedPointIsDrawn {
				t.Fatalf("%s + %s: the browser did not draw every placed point: %v",
					c.figure, c.layout, receipt.UnmatchedPlacedPoints)
			}
			if len(receipt.UnexpectedDrawnPoints) != 0 {
				t.Fatalf("%s + %s: the browser drew points the layout did not place: %v",
					c.figure, c.layout, receipt.UnexpectedDrawnPoints)
			}
		})
	}
}
