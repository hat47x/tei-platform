package graphview_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/subject"
)

// The Go adapter and the TypeScript renderer must agree on one contract. The Go
// unit tests check the shape the adapter emits; the reference module's own tests
// check the shapes it accepts. Neither would catch a field that one requires and
// the other omits, so this test hands a real placement to the real module.
//
// It skips rather than fails when `node` is unavailable: the bridge is a
// cross-language check, and a machine without Node cannot answer it. A skip is
// recorded as "not run", never as success.

// bridgeWorkspace is the fixture the placement is built from. It is synthetic on
// purpose: the bridge is about the document shape, and a synthetic graph keeps the
// expected counts independent of whatever the reference Workspace contains today.
func bridgeGraph() modelref.Graph {
	key := func(id string) modelref.Key {
		return modelref.Key{Scope: "bridge-v1", Subject: subject.Subject{Kind: "data", ID: id}}
	}
	ref := func(id string) modelref.Ref {
		return modelref.Ref{Scope: "bridge-v1", Subject: subject.Subject{Kind: "data", ID: id}}
	}
	return modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes: []modelref.Node{
			{Key: key("source"), DisplayName: "Source"},
			{Key: key("check"), DisplayName: "Check"},
			{Key: key("publish"), DisplayName: "Publish"},
		},
		Edges: []modelref.Edge{
			{From: key("source"), To: ref("check"), Relation: "reads"},
			{From: key("check"), To: ref("publish"), Relation: "reads"},
		},
	}
}

// writePlacement builds a placement, writes it as the CLI would, and returns the
// path.
func writePlacement(t *testing.T) string {
	t.Helper()
	projection, err := graphview.Project(graphview.Request{
		Figure: graphview.FigureNetwork, Graph: bridgeGraph(),
	})
	if err != nil {
		t.Fatal(err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "grid",
		Bounds: graphview.Bounds{Width: 480, Height: 160, Padding: 40},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(placement)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "placement.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestTheRendererAcceptsThePlacementTheLayerProduces is the cross-language check.
func TestTheRendererAcceptsThePlacementTheLayerProduces(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed, so the renderer contract cannot be checked here")
	}
	script := filepath.Join("..", "..", "reference", "tei-studio-graph", "renderer-bridge.mjs")
	if _, err := os.Stat(script); err != nil {
		t.Skipf("the reference bridge script is not present: %v", err)
	}
	placement := writePlacement(t)

	command := exec.Command(nodePath,
		"--experimental-strip-types", script, placement)
	command.Dir = filepath.Join("..", "..", "reference", "tei-studio-graph")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("the reference renderer rejected the placement: %v\n%s", err, output)
	}
	var answer struct {
		Accepted             bool     `json:"accepted"`
		Nodes                int      `json:"nodes"`
		Edges                int      `json:"edges"`
		EveryNodeHasPosition bool     `json:"everyNodeHasPosition"`
		NodeFields           []string `json:"nodeFields"`
		EdgeFields           []string `json:"edgeFields"`
	}
	if err := json.Unmarshal(output, &answer); err != nil {
		t.Fatalf("the bridge did not answer with JSON: %v\n%s", err, output)
	}
	if !answer.Accepted {
		t.Fatalf("the renderer did not accept the placement: %s", output)
	}
	// The fixture has 3 nodes and 2 edges; the renderer must have kept all of
	// them, not silently dropped the ones it could not place.
	if answer.Nodes != 3 || answer.Edges != 2 {
		t.Fatalf("the renderer kept %d nodes and %d edges, want 3 and 2", answer.Nodes, answer.Edges)
	}
	if !answer.EveryNodeHasPosition {
		t.Fatal("the renderer produced a node without a finite position")
	}
	// The renderer copies display fields only. A field that reads as meaning
	// appearing here would mean the view had gained authority in the transfer.
	for _, field := range answer.NodeFields {
		switch field {
		case "id", "label", "x", "y":
		default:
			t.Fatalf("the renderer kept an unexpected node field %q; display fields are id, label, x, y", field)
		}
	}
	for _, field := range answer.EdgeFields {
		switch field {
		case "id", "source", "target", "label", "via":
		default:
			t.Fatalf("the renderer kept an unexpected edge field %q", field)
		}
	}
}
