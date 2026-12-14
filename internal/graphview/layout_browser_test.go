package graphview_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/graphview"
)

// The Node bridge (layout_renderer_bridge_test.go) proves the reference renderer
// keeps the coordinates the layout computed. This file proves the same thing on a
// real screen: it mounts the renderer in real Chromium and reads back the
// `cx`/`cy` the SVG carries after mounting.
//
// Both are needed. A module can keep the value and a mount can still move it
// (translate, scale, animate), and a declared-driven layout (geo, timeline) has
// no second source for its point: a drawn point that differs from the placement
// answers a different declared value.
//
// A skip is recorded as "not run", never as success. The CI job that owns this
// check asserts that no SKIP happened, so a runner without Chromium cannot make
// this file look green.

// placementBrowserReceipt is what the reference browser script reported.
type placementBrowserReceipt struct {
	Schema                  string      `json:"schema"`
	Browser                 string      `json:"browser"`
	Layout                  string      `json:"layout"`
	PageErrors              []string    `json:"pageErrors"`
	SVG                     bool        `json:"svg"`
	NodeCount               int         `json:"nodeCount"`
	DrawnCircles            int         `json:"drawnCircles"`
	EveryPlacedPointIsDrawn bool        `json:"everyPlacedPointIsDrawn"`
	UnmatchedPlacedPoints   [][]float64 `json:"unmatchedPlacedPoints"`
	UnexpectedDrawnPoints   [][]float64 `json:"unexpectedDrawnPoints"`
}

// runPlacementBrowser hands the placement to the reference browser script and
// returns its receipt. It skips when python, Playwright, or Chromium is absent:
// the check is a real-browser one, and a machine without a browser cannot answer
// it.
func runPlacementBrowser(t *testing.T, placementPath string) placementBrowserReceipt {
	t.Helper()
	python := os.Getenv("TEI_PYTHON")
	if python == "" {
		python = "python"
	}
	// The script imports Playwright at module load, so asking the interpreter is
	// enough to know whether the check can run here.
	if err := exec.Command(python, "-c", "import playwright").Run(); err != nil {
		t.Skipf("python Playwright is not installed here, so the real-browser check cannot run: %v", err)
	}
	script := filepath.Join("..", "..", "reference", "tei-studio-graph", "placement-browser.py")
	if _, err := os.Stat(script); err != nil {
		t.Skipf("the reference browser script is not present: %v", err)
	}
	receiptPath := filepath.Join(t.TempDir(), "receipt.json")
	command := exec.Command(python, script, placementPath, receiptPath)
	command.Dir = filepath.Join("..", "..", "reference", "tei-studio-graph")
	output, err := command.CombinedOutput()
	if err != nil {
		// The script exits non-zero when the drawn points differ. That is a
		// failure, not a skip: it ran and disagreed.
		t.Fatalf("the real-browser check failed: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatalf("the reference browser script wrote no receipt: %v", err)
	}
	var receipt placementBrowserReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatalf("the receipt is not JSON: %v\n%s", err, raw)
	}
	return receipt
}

// TestTheRealBrowserDrawsEveryLayoutsPlacedPoints is the per-layout check on a
// real screen. Every layout in the closed set is mounted in Chromium and must
// draw exactly the points the layout computed.
func TestTheRealBrowserDrawsEveryLayoutsPlacedPoints(t *testing.T) {
	for _, layout := range graphview.Layouts {
		t.Run(layout, func(t *testing.T) {
			placement, path := bridgeLayoutPlacement(t, layout)
			receipt := runPlacementBrowser(t, path)

			if receipt.Schema != "tei.reference.graph-placement-browser-receipt/v0" {
				t.Fatalf("receipt schema = %q", receipt.Schema)
			}
			if receipt.Browser != "real-chrome-headless" {
				t.Fatalf("receipt browser = %q, want real-chrome-headless", receipt.Browser)
			}
			if receipt.Layout != layout {
				t.Fatalf("receipt layout = %q, want %q", receipt.Layout, layout)
			}
			if !receipt.SVG {
				t.Fatal("the renderer mounted no svg in the browser")
			}
			if len(receipt.PageErrors) != 0 {
				t.Fatalf("the page raised errors: %v", receipt.PageErrors)
			}
			if receipt.NodeCount != len(placement.Points) {
				t.Fatalf("the browser compared %d points, want %d", receipt.NodeCount, len(placement.Points))
			}
			if !receipt.EveryPlacedPointIsDrawn {
				t.Fatalf("the browser drew points the %s layout did not place, or missed placed ones: "+
					"unmatched %v, unexpected %v",
					layout, receipt.UnmatchedPlacedPoints, receipt.UnexpectedDrawnPoints)
			}
		})
	}
}
