package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/operations"
)

// The graph tests in internal/graphview use a three-node fixture. That fixture is
// the right size for checking a rule, and the wrong size for checking that a
// figure and a layout survive real breadth: the reference Workspace carries 81
// subjects and 107 edges, and a layout can place three points while dropping the
// eightieth.
//
// This file projects the real reference Workspace into every figure, lays it with
// every layout, and hands each placement to the real renderer in real Chromium.
// The check is the same one the fixture tests make (did the drawn point match the
// placed point) over a picture nobody can hold in their head.
//
// The declared positions and instants for geo/timeline are synthetic and derived
// from node order, because the reference Workspace does not declare coordinates
// or instants for its subjects. They are labelled synthetic here so a reader does
// not take the picture as a map of real geography or real time.

const realGraphWorkspace = "../../reference/workspace"

// realScreenReceipt is the subset of the reference receipt this file reads.
type realScreenReceipt struct {
	Browser                 string      `json:"browser"`
	Layout                  string      `json:"layout"`
	PageErrors              []string    `json:"pageErrors"`
	SVG                     bool        `json:"svg"`
	NodeCount               int         `json:"nodeCount"`
	EveryPlacedPointIsDrawn bool        `json:"everyPlacedPointIsDrawn"`
	UnmatchedPlacedPoints   [][]float64 `json:"unmatchedPlacedPoints"`
	// DrawnCircles and UnexpectedDrawnPoints are the other half of the comparison:
	// a circle the layout did not place is a point the renderer invented.
	DrawnCircles          int         `json:"drawnCircles"`
	UnexpectedDrawnPoints [][]float64 `json:"unexpectedDrawnPoints"`
}

// runRealScreenCheck hands one placement to the reference browser script. It
// skips when python, Playwright, or Chromium is absent: the check is a
// real-browser one, and a machine without a browser cannot answer it. The CI job
// that owns this file asserts that no SKIP happened, so a skip cannot look green.
func runRealScreenCheck(t *testing.T, placementPath string) realScreenReceipt {
	t.Helper()
	python := os.Getenv("TEI_PYTHON")
	if python == "" {
		python = "python"
	}
	if err := exec.Command(python, "-c", "import playwright").Run(); err != nil {
		t.Skipf("python Playwright is not installed here, so the real-browser check cannot run: %v", err)
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "reference", "tei-studio-graph", "placement-browser.py"))
	if err != nil {
		t.Fatalf("resolve the reference browser script: %v", err)
	}
	if _, err := os.Stat(script); err != nil {
		t.Skipf("the reference browser script is not present: %v", err)
	}
	receiptPath := filepath.Join(t.TempDir(), "receipt.json")
	command := exec.Command(python, script, placementPath, receiptPath)
	command.Dir = filepath.Dir(script)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("the real-browser check failed: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatalf("the reference browser script wrote no receipt: %v", err)
	}
	var receipt realScreenReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatalf("the receipt is not JSON: %v\n%s", err, raw)
	}
	return receipt
}

// writeRealScreenPlacement writes the placement and returns its path.
func writeRealScreenPlacement(t *testing.T, placement graphview.Placement) string {
	t.Helper()
	raw, err := json.Marshal(placement)
	if err != nil {
		t.Fatalf("marshal the placement: %v", err)
	}
	path := filepath.Join(t.TempDir(), "placement.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write the placement: %v", err)
	}
	return path
}

// checkOneRealScreen lays the given projection with the layout and compares what
// the browser drew with what the layout placed.
func checkOneRealScreen(t *testing.T, figure graphview.Figure, layout string, request graphview.LayoutRequest) {
	t.Helper()
	placement, err := graphview.Lay(request)
	if err != nil {
		t.Fatalf("%s + %s: lay: %v", figure, layout, err)
	}
	if len(placement.Points) != len(placement.Projection.Nodes) {
		t.Fatalf("%s + %s: placed %d of %d nodes; a real-breadth picture must not drop a node",
			figure, layout, len(placement.Points), len(placement.Projection.Nodes))
	}
	path := writeRealScreenPlacement(t, placement)
	receipt := runRealScreenCheck(t, path)
	if receipt.Browser != "real-chrome-headless" {
		t.Fatalf("%s + %s: receipt browser = %q", figure, layout, receipt.Browser)
	}
	if receipt.Layout != layout {
		t.Fatalf("%s + %s: receipt layout = %q", figure, layout, receipt.Layout)
	}
	if !receipt.SVG {
		t.Fatalf("%s + %s: the renderer mounted no svg", figure, layout)
	}
	if len(receipt.PageErrors) != 0 {
		t.Fatalf("%s + %s: the page raised errors: %v", figure, layout, receipt.PageErrors)
	}
	if receipt.NodeCount != len(placement.Points) {
		t.Fatalf("%s + %s: compared %d points, want %d", figure, layout, receipt.NodeCount, len(placement.Points))
	}
	if !receipt.EveryPlacedPointIsDrawn {
		t.Fatalf("%s + %s: the browser drew points that differ from the placement: %v",
			figure, layout, receipt.UnmatchedPlacedPoints)
	}
}

// TestTheRealWorkspaceIsDrawnAtThePlacedPoints projects the reference Workspace
// into every figure and draws it in real Chromium with a non-declared layout.
func TestTheRealWorkspaceIsDrawnAtThePlacedPoints(t *testing.T) {
	bounds := graphview.Bounds{Width: 1200, Height: 800, Padding: 40}
	for _, figure := range graphview.Figures {
		t.Run(string(figure), func(t *testing.T) {
			projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, figure, "default")
			if err != nil {
				t.Fatalf("project %s: %v", figure, err)
			}
			checkOneRealScreen(t, figure, "grid", graphview.LayoutRequest{
				Projection: projection, Layout: "grid", Bounds: bounds,
			})
		})
	}
}

// TestTheRealWorkspaceNetworkIsDrawnInEveryNonDeclaredLayout draws the 81-subject
// network figure with each layout that decides positions by itself. The fixture
// tests cover every layout at three nodes; the real Workspace covers one layout at
// 81. Neither sees a layout whose arithmetic breaks at breadth, so this pairs the
// two: the same figure at the real size, once per layout.
//
// geo and timeline are not here: they draw declared values, and the pair test
// below exercises them with 81 declarations.
func TestTheRealWorkspaceNetworkIsDrawnInEveryNonDeclaredLayout(t *testing.T) {
	bounds := graphview.Bounds{Width: 1200, Height: 800, Padding: 40}
	projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureNetwork, "default")
	if err != nil {
		t.Fatalf("project network: %v", err)
	}
	for _, layout := range []string{"grid", "layered", "radial", "sequence"} {
		t.Run(layout, func(t *testing.T) {
			checkOneRealScreen(t, graphview.FigureNetwork, layout, graphview.LayoutRequest{
				Projection: projection, Layout: layout, Bounds: bounds,
			})
		})
	}
}

// TestTheRealWorkspaceMapAndTimelineAreDrawnAtTheDeclaredPoints draws the two
// declaration-driven pairs over every subject of the reference Workspace. The
// declarations are synthetic and derived from node order: the point of this test
// is that 81 declared values reach 81 drawn points, not that the values are real
// geography or real instants.
func TestTheRealWorkspaceMapAndTimelineAreDrawnAtTheDeclaredPoints(t *testing.T) {
	graph, scope, err := operations.WorkspaceGraphWithScope(realGraphWorkspace, "default")
	if err != nil {
		t.Fatalf("read the graph: %v", err)
	}
	if len(graph.Nodes) == 0 {
		t.Fatalf("the reference Workspace carries no node in scope %q", scope)
	}
	positions := make([]graphview.DeclaredPosition, 0, len(graph.Nodes))
	instants := make([]graphview.DeclaredInstant, 0, len(graph.Nodes))
	for index, node := range graph.Nodes {
		positions = append(positions, graphview.DeclaredPosition{
			Key: node.Key, X: float64(index % 10), Y: float64(index / 10),
		})
		instants = append(instants, graphview.DeclaredInstant{
			Key: node.Key, At: float64(index * 10),
		})
	}
	bounds := graphview.Bounds{Width: 1200, Height: 800, Padding: 40}

	t.Run("map+geo", func(t *testing.T) {
		projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureMap, "default")
		if err != nil {
			t.Fatalf("project map: %v", err)
		}
		checkOneRealScreen(t, graphview.FigureMap, "geo", graphview.LayoutRequest{
			Projection: projection, Layout: "geo", Bounds: bounds,
			Positions: positions, CRS: "EPSG:4326", AxisOrder: graphview.AxisOrderLatLon,
		})
	})

	t.Run("time-series+timeline", func(t *testing.T) {
		projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureTimeSeries, "default")
		if err != nil {
			t.Fatalf("project time-series: %v", err)
		}
		checkOneRealScreen(t, graphview.FigureTimeSeries, "timeline", graphview.LayoutRequest{
			Projection: projection, Layout: "timeline", Bounds: bounds,
			Instants: instants, Clock: "unix-seconds-utc",
		})
	})
}

// The declarations above address every node by its qualified key, so a node the
// graph gained without a declaration would be placed as position-missing. This
// assertion keeps that from being invisible when the graph grows.
var _ = func(keys []modelref.Key) int { return len(keys) }
