package graphview_test

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/graphview"
)

// The layout layer computes one point per node and hands it to the renderer. Two
// things can go wrong between the two, and only one of them is caught by the
// acceptance bridge:
//
//   - the renderer refuses the document (renderer_bridge_test.go),
//   - the renderer accepts it and draws different coordinates (this file).
//
// The second matters most for the declared-driven layouts. geo and timeline are
// the only layouts whose point records a declared value rather than the layout's
// own choice, so a renderer that re-places or rounds a node would make the drawn
// position stop answering the declared CRS/instant. These tests hand every layout
// the layer implements to the real TypeScript renderer and compare the coordinates
// it keeps with the points the layer computed — hand-computed expectations where
// the layer's own values are derived (geo, timeline), so the comparison is not
// the implementation grading itself.
//
// The script skips rather than fails when node is unavailable: the bridge is a
// cross-language check and a machine without Node cannot answer it. A skip is
// recorded as "not run", never as success.

// bridgeGoLayout builds one placement for the named layout from the shared view
// fixture, then writes it where the reference script reads it.
func bridgeLayoutPlacement(t *testing.T, layout string) (graphview.Placement, string) {
	t.Helper()
	var request graphview.LayoutRequest
	switch layout {
	case "geo":
		projection, err := graphview.Project(graphview.Request{
			Figure: graphview.FigureMap, Graph: viewGraph(),
		})
		if err != nil {
			t.Fatalf("project the map figure: %v", err)
		}
		request = geoRequest(projection, declaredPositions())
	case "timeline":
		projection, err := graphview.Project(graphview.Request{
			Figure: graphview.FigureTimeSeries, Graph: viewGraph(),
		})
		if err != nil {
			t.Fatalf("project the time-series figure: %v", err)
		}
		request = timelineRequest(projection, declaredInstants())
	default:
		projection, err := graphview.Project(graphview.Request{
			Figure: graphview.FigureNetwork, Graph: viewGraph(),
		})
		if err != nil {
			t.Fatalf("project the network figure: %v", err)
		}
		request = graphview.LayoutRequest{
			Projection: projection,
			Layout:     layout,
			Bounds:     graphview.Bounds{Width: 1000, Height: 500, Padding: 40},
		}
	}
	placement, err := graphview.Lay(request)
	if err != nil {
		t.Fatalf("lay %s: %v", layout, err)
	}
	raw, err := json.Marshal(placement)
	if err != nil {
		t.Fatalf("marshal the %s placement: %v", layout, err)
	}
	path := filepath.Join(t.TempDir(), "placement.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write the %s placement: %v", layout, err)
	}
	return placement, path
}

// renderedCoordinates is what the real renderer reported drawing.
type renderedCoordinates struct {
	Accepted bool   `json:"accepted"`
	Layout   string `json:"layout"`
	Nodes    []struct {
		ID string  `json:"id"`
		X  float64 `json:"x"`
		Y  float64 `json:"y"`
	} `json:"nodes"`
	NodeCount            int      `json:"nodeCount"`
	EdgeCount            int      `json:"edgeCount"`
	EveryNodeHasPosition bool     `json:"everyNodeHasPosition"`
	DroppedPoints        []string `json:"droppedPoints"`
	NodeFields           []string `json:"nodeFields"`
	EdgeFields           []string `json:"edgeFields"`
}

// renderPlacement hands the placement to the reference renderer and returns what
// it drew. It skips when Node or the reference module is absent.
func renderPlacement(t *testing.T, path string) renderedCoordinates {
	t.Helper()
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed, so the rendered coordinates cannot be checked here")
	}
	script := filepath.Join("..", "..", "reference", "tei-studio-graph", "placement-coordinates.mjs")
	if _, err := os.Stat(script); err != nil {
		t.Skipf("the reference placement script is not present: %v", err)
	}
	command := exec.Command(nodePath, "--experimental-strip-types", script, path)
	command.Dir = filepath.Join("..", "..", "reference", "tei-studio-graph")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("the reference renderer rejected the placement: %v\n%s", err, output)
	}
	var answer renderedCoordinates
	if err := json.Unmarshal(output, &answer); err != nil {
		t.Fatalf("the reference script did not answer with JSON: %v\n%s", err, output)
	}
	if !answer.Accepted {
		t.Fatalf("the renderer did not accept the placement: %s", output)
	}
	return answer
}

// placedCoordinate returns the coordinate the renderer reported for one surface
// ID.
func placedCoordinate(answer renderedCoordinates, id string) (float64, float64, bool) {
	for _, node := range answer.Nodes {
		if node.ID == id {
			return node.X, node.Y, true
		}
	}
	return 0, 0, false
}

// TestTheRendererKeepsEveryLayoutsCoordinates is the per-layout check. Every
// layout in the closed set is handed to the real renderer, and the coordinates it
// keeps must equal the points the layer computed exactly: the layout is the only
// thing allowed to decide where a node goes, and a renderer that re-places or
// rounds would make the drawn position a second opinion.
func TestTheRendererKeepsEveryLayoutsCoordinates(t *testing.T) {
	for _, layout := range graphview.Layouts {
		t.Run(layout, func(t *testing.T) {
			placement, path := bridgeLayoutPlacement(t, layout)
			answer := renderPlacement(t, path)

			if answer.Layout != layout {
				t.Fatalf("the renderer read layout %q, want %q", answer.Layout, layout)
			}
			// A placement with N points must reach the renderer as N nodes. A
			// renderer that dropped one would report a smaller count and the
			// picture would silently lose a node.
			if answer.NodeCount != len(placement.Points) {
				t.Fatalf("the renderer drew %d nodes, want one per point (%d)",
					answer.NodeCount, len(placement.Points))
			}
			if len(answer.DroppedPoints) != 0 {
				t.Fatalf("the renderer dropped points %v", answer.DroppedPoints)
			}
			if !answer.EveryNodeHasPosition {
				t.Fatal("the renderer produced a node without a finite position")
			}
			for _, point := range placement.Points {
				x, y, found := placedCoordinate(answer, point.ID)
				if !found {
					t.Fatalf("the renderer did not draw %q, which the %s layout placed",
						point.ID, layout)
				}
				// The document carries the float64 the layer computed, so the
				// renderer must keep it bit-for-bit; a re-placement shows up as
				// any difference at all, not just a large one.
				if math.Abs(x-point.X) != 0 || math.Abs(y-point.Y) != 0 {
					t.Fatalf("%s: the renderer drew (%v,%v) where the %s layout placed (%v,%v)",
						point.ID, x, y, layout, point.X, point.Y)
				}
			}
			for _, field := range answer.NodeFields {
				switch field {
				case "id", "label", "x", "y":
				default:
					t.Fatalf("the renderer kept an unexpected node field %q; display fields are id, label, x, y", field)
				}
			}
		})
	}
}

// TestTheRendererKeepsTheDeclaredGeoPoints fixes the geo case to the values a
// person computes by hand from the declared coordinates and the bounds. The
// general per-layout check above compares the renderer with the layer; this one
// compares the layer through the renderer with the declaration, so a bug that
// moved both together would still fail here.
//
//	declared (CRS units)    interior 1000x500 (padding 0)
//	a (0, 0)                scale = min(1000/10, 500/10) = 50
//	b (10, 0)               offsetX = 250, offsetY = 0
//	c (10, 10)
//
//	a -> (250, 0)   b -> (750, 0)   c -> (750, 500)
func TestTheRendererKeepsTheDeclaredGeoPoints(t *testing.T) {
	placement, path := bridgeLayoutPlacement(t, "geo")
	answer := renderPlacement(t, path)
	want := map[string][2]float64{
		"view-v1/data/a": {250, 0},
		"view-v1/data/b": {750, 0},
		"view-v1/data/c": {750, 500},
	}
	for id, expected := range want {
		x, y, found := placedCoordinate(answer, id)
		if !found {
			t.Fatalf("the renderer did not draw %q", id)
		}
		if x != expected[0] || y != expected[1] {
			t.Fatalf("%s: the renderer drew (%v,%v), want (%v,%v) from the declared coordinates",
				id, x, y, expected[0], expected[1])
		}
	}
	// The placement must still record the transform a consumer maps back through;
	// without it the drawn point answers nothing about the declared value.
	if placement.Geo == nil || placement.Geo.Scale != 50 {
		t.Fatalf("the geo placement carries no scale 50 transform: %+v", placement.Geo)
	}
}

// TestTheRendererKeepsTheDeclaredInstants fixes the timeline case the same way.
// The declared instants 0/10/25 over a 1000-wide interior at y=50 give
// a -> (0, 50), b -> (400, 50), c -> (1000, 50).
func TestTheRendererKeepsTheDeclaredInstants(t *testing.T) {
	placement, path := bridgeLayoutPlacement(t, "timeline")
	answer := renderPlacement(t, path)
	want := map[string][2]float64{
		"view-v1/data/a": {0, 50},
		"view-v1/data/b": {400, 50},
		"view-v1/data/c": {1000, 50},
	}
	for id, expected := range want {
		x, y, found := placedCoordinate(answer, id)
		if !found {
			t.Fatalf("the renderer did not draw %q", id)
		}
		if x != expected[0] || y != expected[1] {
			t.Fatalf("%s: the renderer drew (%v,%v), want (%v,%v) from the declared instants",
				id, x, y, expected[0], expected[1])
		}
	}
	if placement.Time == nil {
		t.Fatal("the timeline placement carries no transform")
	}
}
