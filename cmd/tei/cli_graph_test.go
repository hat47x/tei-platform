package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/graphview"
)

// The graph command is the read-only surface of the four view layers. These
// tests exercise the real binary against the reference Workspace, so a layer
// that stops composing is caught here rather than only in a unit test.

const graphTestWorkspace = "../../reference/workspace"

// graphOutcome invokes the command with a fresh buffer and returns the decoded
// envelope, the buffer's text and the exit code. The argument order matches how
// main.go calls it.
func graphOutcome(t *testing.T, workspace, figure, layout string, width, height, padding float64, extra int) (map[string]any, string, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := graphJSON(&out, workspace, figure, layout, width, height, padding, extra)
	if err != nil {
		t.Fatalf("graph returned a process error: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("graph did not write JSON: %v\n%s", err, out.String())
	}
	return decoded, out.String(), code
}

func TestGraphCommandProjectsTheReferenceWorkspace(t *testing.T) {
	envelope, text, code := graphOutcome(t, graphTestWorkspace, "network", "", 0, 0, 0, 0)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0: %s", code, text)
	}
	if envelope["schemaVersion"] != "tei.cli.graph/v1" {
		t.Fatalf("schemaVersion = %v", envelope["schemaVersion"])
	}
	if envelope["ok"] != true {
		t.Fatalf("ok = %v: %s", envelope["ok"], text)
	}
	result, ok := envelope["result"].(map[string]any)
	if !ok {
		t.Fatalf("result is not an object: %s", text)
	}
	projection, ok := result["projection"].(map[string]any)
	if !ok {
		t.Fatalf("result.projection is not an object: %s", text)
	}
	if projection["authority"] != "candidate-read-only" {
		t.Fatalf("authority = %v, want candidate-read-only", projection["authority"])
	}
	nodes, _ := projection["nodes"].([]any)
	if len(nodes) == 0 {
		t.Fatalf("the projection shows no node: %s", text)
	}
	// Every shown node names its qualified key, not only a display id.
	for _, raw := range nodes {
		node, _ := raw.(map[string]any)
		key, ok := node["key"].(map[string]any)
		if !ok {
			t.Fatalf("node %v has no key", node["id"])
		}
		if key["scope"] == "" || key["scope"] == nil {
			t.Fatalf("node %v lost its scope", node["id"])
		}
	}
	// Without -layout no coordinate is invented.
	if _, exists := result["placement"]; exists {
		t.Fatal("a placement was returned without -layout")
	}
}

func TestGraphCommandLaysOutWithoutChangingTheView(t *testing.T) {
	plain, _, _ := graphOutcome(t, graphTestWorkspace, "network", "", 0, 0, 0, 0)
	laid, text, code := graphOutcome(t, graphTestWorkspace, "network", "grid", 800, 600, 40, 0)
	if code != 0 {
		t.Fatalf("exit code = %d: %s", code, text)
	}
	plainResult, _ := plain["result"].(map[string]any)
	plainProjection, _ := plainResult["projection"].(map[string]any)
	laidResult, _ := laid["result"].(map[string]any)
	laidPlacement, ok := laidResult["placement"].(map[string]any)
	if !ok {
		t.Fatalf("no placement in the laid-out result: %s", text)
	}
	laidProjection, _ := laidPlacement["projection"].(map[string]any)
	// The view is the same; only coordinates were added.
	if plainProjection["graphFingerprint"] != laidProjection["graphFingerprint"] {
		t.Fatal("the layout changed the graph the view came from")
	}
	points, _ := laidPlacement["points"].([]any)
	if len(points) == 0 {
		t.Fatalf("no points were placed: %s", text)
	}
	nodes, _ := plainProjection["nodes"].([]any)
	if len(points) != len(nodes) {
		t.Fatalf("points = %d, nodes = %d", len(points), len(nodes))
	}
	bounds, _ := laidPlacement["bounds"].(map[string]any)
	if bounds["width"] != float64(800) || bounds["height"] != float64(600) {
		t.Fatalf("bounds = %v", bounds)
	}
	// Points stay inside the canvas.
	for _, raw := range points {
		point, _ := raw.(map[string]any)
		x, _ := point["x"].(float64)
		y, _ := point["y"].(float64)
		if x < 0 || x > 800 || y < 0 || y > 600 {
			t.Fatalf("point %v is outside the canvas", point)
		}
	}
}

// Every declared figure is reachable, and each states what it cannot draw.
func TestGraphCommandAcceptsEveryDeclaredFigure(t *testing.T) {
	for _, figure := range graphview.FigureNames() {
		t.Run(figure, func(t *testing.T) {
			envelope, text, code := graphOutcome(t, graphTestWorkspace, figure, "", 0, 0, 0, 0)
			if code != 0 {
				t.Fatalf("exit code = %d: %s", code, text)
			}
			if envelope["ok"] != true {
				t.Fatalf("ok = %v: %s", envelope["ok"], text)
			}
			result, _ := envelope["result"].(map[string]any)
			projection, _ := result["projection"].(map[string]any)
			if projection["figure"] != figure {
				t.Fatalf("figure = %v, want %s", projection["figure"], figure)
			}
			// The loss list is always present, even when empty: "nothing was
			// lost" and "no loss field" mean different things.
			if _, exists := projection["losses"]; !exists {
				t.Fatalf("the projection has no losses field: %s", text)
			}
		})
	}
}

func TestGraphCommandRejectsBadArguments(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    func() (map[string]any, string, int)
		wantMsg string
	}{
		{
			name:    "no workspace",
			args:    func() (map[string]any, string, int) { return graphOutcome(t, "", "network", "", 0, 0, 0, 0) },
			wantMsg: "-workspace",
		},
		{
			name:    "no figure",
			args:    func() (map[string]any, string, int) { return graphOutcome(t, graphTestWorkspace, "", "", 0, 0, 0, 0) },
			wantMsg: "-figure",
		},
		{
			name: "unknown figure",
			args: func() (map[string]any, string, int) {
				return graphOutcome(t, graphTestWorkspace, "spiral", "", 0, 0, 0, 0)
			},
			wantMsg: "network, hierarchy, matrix, table, sequence, flow, state, map, time-series",
		},
		{
			name: "layout without a canvas",
			args: func() (map[string]any, string, int) {
				return graphOutcome(t, graphTestWorkspace, "network", "grid", 0, 0, 0, 0)
			},
			wantMsg: "-width and -height",
		},
		{
			name: "negative padding",
			args: func() (map[string]any, string, int) {
				return graphOutcome(t, graphTestWorkspace, "network", "grid", 400, 300, -1, 0)
			},
			wantMsg: "-padding",
		},
		{
			name: "positional argument",
			args: func() (map[string]any, string, int) {
				return graphOutcome(t, graphTestWorkspace, "network", "", 0, 0, 0, 1)
			},
			wantMsg: "positional",
		},
		{
			name: "unknown layout",
			args: func() (map[string]any, string, int) {
				return graphOutcome(t, graphTestWorkspace, "network", "spiral", 400, 300, 0, 0)
			},
			wantMsg: "unknown layout",
		},
		{
			// The geo layout draws declared coordinates and the CLI has no
			// position input yet, so the refusal is the honest answer until
			// that surface exists.
			name: "geo layout without declared positions",
			args: func() (map[string]any, string, int) {
				return graphOutcome(t, graphTestWorkspace, "map", "geo", 400, 300, 0, 0)
			},
			wantMsg: "coordinate reference system",
		},
		{
			// The timeline layout draws declared instants and the CLI has no
			// instant input yet, so the refusal is the honest answer until
			// that surface exists.
			name: "timeline layout without declared instants",
			args: func() (map[string]any, string, int) {
				return graphOutcome(t, graphTestWorkspace, "time-series", "timeline", 400, 300, 0, 0)
			},
			wantMsg: "clock",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			envelope, text, code := tc.args()
			if code != 2 {
				t.Fatalf("exit code = %d, want 2: %s", code, text)
			}
			if envelope["ok"] != false {
				t.Fatalf("ok = %v, want false: %s", envelope["ok"], text)
			}
			failure, _ := envelope["error"].(map[string]any)
			if failure["code"] != "INVALID_ARGUMENT" {
				t.Fatalf("error.code = %v, want INVALID_ARGUMENT: %s", failure["code"], text)
			}
			message, _ := failure["message"].(string)
			if !strings.Contains(message, tc.wantMsg) {
				t.Fatalf("message %q does not mention %q", message, tc.wantMsg)
			}
		})
	}
}

func TestGraphFigureNamesMatchTheClosedSet(t *testing.T) {
	names := graphview.FigureNames()
	want := []string{"network", "hierarchy", "matrix", "table", "sequence", "flow", "state", "map", "time-series"}
	if len(names) != len(want) {
		t.Fatalf("figure names = %v, want %v", names, want)
	}
	for index := range want {
		if names[index] != want[index] {
			t.Fatalf("figure names = %v, want %v", names, want)
		}
		if !graphview.ValidFigure(graphview.Figure(want[index])) {
			t.Fatalf("%q is not accepted by ValidFigure", want[index])
		}
	}
	if graphview.ValidFigure("spiral") {
		t.Fatal("ValidFigure accepted an undeclared figure")
	}
}
