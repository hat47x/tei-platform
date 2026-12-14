package studiohost

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The host hands a consumer a JSON response; the consumer reads `rendererInput`
// from it and gives that to the reference renderer. The struct-level test in this
// package checks the conversion; it cannot see a JSON tag or nesting mistake,
// because a consumer never reads the struct.
//
// This test starts from the document the consumer actually receives: the host's
// response, serialized to JSON. It hands that document to the real TypeScript
// renderer and compares the coordinates the renderer keeps with the placement the
// same document carries.
//
// A skip is recorded as "not run", never as success: the check is a cross-language
// one and a machine without Node cannot answer it. The CI job that owns it asserts
// that no SKIP happened.

// studioHostBridgeAnswer is what the reference script reported.
type studioHostBridgeAnswer struct {
	Accepted                   bool     `json:"accepted"`
	Nodes                      int      `json:"nodes"`
	Edges                      int      `json:"edges"`
	EveryNodeHasPosition       bool     `json:"everyNodeHasPosition"`
	PlacementPoints            int      `json:"placementPoints"`
	NodesNotAtTheirPlacedPoint []string `json:"nodesNotAtTheirPlacedPoint"`
	NodeFields                 []string `json:"nodeFields"`
	EdgeFields                 []string `json:"edgeFields"`
}

// runStudioHostBridge writes the host's JSON response to a file, hands it to the
// reference renderer, and returns what the renderer kept.
func runStudioHostBridge(t *testing.T, response any) studioHostBridgeAnswer {
	t.Helper()
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed, so the Studio host's renderer contract cannot be checked here")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "reference", "tei-studio-graph", "renderer-input-coordinates.mjs"))
	if err != nil {
		t.Fatalf("resolve the reference script: %v", err)
	}
	if _, err := os.Stat(script); err != nil {
		t.Skipf("the reference script is not present: %v", err)
	}
	raw, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("marshal the host response: %v", err)
	}
	documentPath := filepath.Join(t.TempDir(), "response.json")
	if err := os.WriteFile(documentPath, raw, 0o600); err != nil {
		t.Fatalf("write the host response: %v", err)
	}
	command := exec.Command(nodePath, "--experimental-strip-types", script, documentPath)
	command.Dir = filepath.Dir(script)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("the reference renderer rejected the host document: %v\n%s", err, output)
	}
	var answer studioHostBridgeAnswer
	if err := json.Unmarshal(output, &answer); err != nil {
		t.Fatalf("the reference script did not answer with JSON: %v\n%s", err, output)
	}
	if !answer.Accepted {
		t.Fatalf("the renderer did not accept the host document: %s", output)
	}
	return answer
}

// TestTheStudioHostDocumentReachesTheReferenceRendererWithThePlacement is the
// cross-language check on the shipped document.
func TestTheStudioHostDocumentReachesTheReferenceRendererWithThePlacement(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	response := host.GraphProjection("workspace-1", "flow", "sequence", 600, 200)
	if response.Failure != nil {
		t.Fatalf("failure: %+v", response.Failure)
	}
	if response.Placement == nil || response.RendererInput == nil {
		t.Fatal("a placed flow must carry the placement and the renderer input")
	}
	answer := runStudioHostBridge(t, response)
	// The document's own placement is the authority: the renderer must keep one
	// node per point, at the point's coordinates.
	if answer.PlacementPoints != len(response.Placement.Points) {
		t.Fatalf("the document carried %d points, want %d", answer.PlacementPoints, len(response.Placement.Points))
	}
	if answer.Nodes != len(response.Placement.Points) {
		t.Fatalf("the renderer kept %d nodes, want one per point (%d)", answer.Nodes, len(response.Placement.Points))
	}
	if !answer.EveryNodeHasPosition {
		t.Fatal("the renderer produced a node without a finite position")
	}
	if len(answer.NodesNotAtTheirPlacedPoint) != 0 {
		t.Fatalf("the renderer moved nodes away from the placement points: %v",
			answer.NodesNotAtTheirPlacedPoint)
	}
	// The renderer copies display fields only; the document gained no authority
	// in the transfer.
	for _, field := range answer.NodeFields {
		switch field {
		case "id", "label", "x", "y":
		default:
			t.Fatalf("the renderer kept an unexpected node field %q", field)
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

// A response without a placement invents no renderer input, so a consumer that
// only asked for the figure has nothing to draw and nothing to mis-draw.
func TestTheStudioHostDocumentWithoutAPlacementCarriesNoRendererInput(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	response := host.GraphProjection("workspace-1", "flow", "", 0, 0)
	if response.Failure != nil {
		t.Fatalf("failure: %+v", response.Failure)
	}
	if response.Placement != nil || response.RendererInput != nil {
		t.Fatalf("without a layout the host invented a placement (%+v) or a renderer input (%+v)",
			response.Placement, response.RendererInput)
	}
}
