package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/graphedit"
	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/operations"
	"tei/internal/subject"
)

// `tei graph -edit` is the read-only surface of the edit session. These tests fix
// the two guarantees the package makes, at the CLI boundary where a caller
// actually reads them:
//
//   - a presentation edit changes coordinates and leaves the view fingerprint
//     untouched;
//   - a semantic edit is only ever a proposal, with an empty sourceWrites and
//     accepted false, and it writes nothing.
//
// They also fix that a blocked proposal is a well-formed answer (exit 0), not a
// command failure: the caller asked a question the view could not answer.

const editTestWorkspace = "../../reference/workspace"

// editFixture writes a placement document and returns its path plus the
// projection it was built from.
func editFixture(t *testing.T) (string, graphview.Projection) {
	t.Helper()
	key := func(id string) modelref.Key {
		return modelref.Key{Scope: "edit-cli-v1", Subject: subject.Subject{Kind: "data", ID: id}}
	}
	ref := func(id string) modelref.Ref {
		return modelref.Ref{Scope: "edit-cli-v1", Subject: subject.Subject{Kind: "data", ID: id}}
	}
	graph := modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes: []modelref.Node{
			{Key: key("a"), DisplayName: "A"},
			{Key: key("b"), DisplayName: "B"},
			{Key: key("c"), DisplayName: "C"},
		},
		Edges: []modelref.Edge{
			{From: key("a"), To: ref("b"), Relation: "reads"},
			{From: key("b"), To: ref("c"), Relation: "reads"},
		},
	}
	projection, err := graphview.Project(graphview.Request{
		Figure: graphview.FigureNetwork, Graph: graph,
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
	return path, projection
}

// writeJSONFile writes one JSON document and returns its path. It writes no BOM:
// a BOM is not JSON, and PowerShell's Set-Content adds one on this host.
func writeJSONFile(t *testing.T, name string, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// runEdit invokes the edit surface and decodes the envelope.
func runEdit(t *testing.T, args graphEditArgs) (map[string]any, string, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := graphEditJSON(&out, args)
	if err != nil {
		t.Fatalf("graph -edit returned a process error: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("graph -edit did not write JSON: %v\n%s", err, out.String())
	}
	if decoded["schemaVersion"] != "tei.cli.graph/v1" {
		t.Fatalf("edit schemaVersion = %v: %s", decoded["schemaVersion"], out.String())
	}
	return decoded, out.String(), code
}

func TestGraphEditAppliesLayoutWithoutChangingTheView(t *testing.T) {
	placementPath, _ := editFixture(t)
	opsPath := writeJSONFile(t, "ops.json", []graphedit.LayoutOp{
		{Kind: graphedit.LayoutAlignLeft, Reason: "align"},
	})
	envelope, text, code := runEdit(t, graphEditArgs{
		PlacementPath: placementPath, LayoutOpsPath: opsPath,
	})
	if code != 0 || envelope["ok"] != true {
		t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
	}
	result, _ := envelope["result"].(map[string]any)
	if result["mode"] != "layout" {
		t.Fatalf("mode = %v, want layout", result["mode"])
	}
	// The guarantee, read from the answer rather than trusted: both fingerprints
	// are present and equal.
	before, _ := result["projectionFingerprintBefore"].(string)
	after, _ := result["projectionFingerprintAfter"].(string)
	if before == "" || before != after {
		t.Fatalf("the view fingerprint moved: %q -> %q", before, after)
	}
	if result["canUndoLayout"] != true {
		t.Fatal("a layout edit did not leave an undo state")
	}
	// The edited placement is returned so the caller can keep it.
	placement, ok := result["placement"].(map[string]any)
	if !ok {
		t.Fatalf("no edited placement was returned: %s", text)
	}
	points, _ := placement["points"].([]any)
	if len(points) != 3 {
		t.Fatalf("points = %d, want 3", len(points))
	}
	// align-left puts every node on one column.
	firstX := points[0].(map[string]any)["x"]
	for _, raw := range points {
		if raw.(map[string]any)["x"] != firstX {
			t.Fatalf("align-left did not align every node on x=%v", firstX)
		}
	}
}

func TestGraphEditProposesWithoutWritingOrAccepting(t *testing.T) {
	placementPath, projection := editFixture(t)
	origin := projection.Nodes[0]
	intentPath := writeJSONFile(t, "intent.json", graphedit.Intent{
		Operation:   graphedit.SemanticRenameSymbol,
		Origin:      origin.ID,
		From:        origin.Key,
		DisplayName: "renamed by the view",
		Note:        "cli test",
	})
	envelope, text, code := runEdit(t, graphEditArgs{
		PlacementPath: placementPath, IntentPath: intentPath,
	})
	if code != 0 || envelope["ok"] != true {
		t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
	}
	result, _ := envelope["result"].(map[string]any)
	if result["mode"] != "proposal" {
		t.Fatalf("mode = %v, want proposal", result["mode"])
	}
	proposal, ok := result["proposal"].(map[string]any)
	if !ok {
		t.Fatalf("no proposal was returned: %s", text)
	}
	// The two guarantees must survive the JSON boundary, not only exist in Go.
	writes, present := proposal["sourceWrites"].([]any)
	if !present || len(writes) != 0 {
		t.Fatalf("sourceWrites = %v, want a present empty array", proposal["sourceWrites"])
	}
	if proposal["accepted"] != false {
		t.Fatalf("accepted = %v, want false", proposal["accepted"])
	}
	changes, _ := proposal["changes"].([]any)
	if len(changes) != 1 {
		t.Fatalf("changes = %v, want one", changes)
	}
	// The proposal names the base it was made against.
	base, _ := proposal["base"].(map[string]any)
	if base["graphFingerprint"] == "" || base["projectionFingerprint"] == "" {
		t.Fatalf("the proposal does not name its base: %v", base)
	}
}

// A blocked proposal is an answer, not a crash: exit 0 with a named reason and no
// changes. A script can read `blocked` without treating it as a failure.
func TestGraphEditBlockedProposalIsAWellFormedAnswer(t *testing.T) {
	placementPath, _ := editFixture(t)
	intentPath := writeJSONFile(t, "intent.json", graphedit.Intent{
		Operation:   graphedit.SemanticRenameSymbol,
		Origin:      "edit-cli-v1/data/not_shown",
		From:        modelref.Key{Scope: "edit-cli-v1", Subject: subject.Subject{Kind: "data", ID: "not_shown"}},
		DisplayName: "X",
	})
	envelope, text, code := runEdit(t, graphEditArgs{
		PlacementPath: placementPath, IntentPath: intentPath,
	})
	if code != 0 || envelope["ok"] != true {
		t.Fatalf("a blocked proposal must exit 0 with ok true: exit=%d %s", code, text)
	}
	result, _ := envelope["result"].(map[string]any)
	proposal, _ := result["proposal"].(map[string]any)
	if proposal["blocked"] != "origin-is-not-in-this-view" {
		t.Fatalf("blocked = %v", proposal["blocked"])
	}
	if changes, _ := proposal["changes"].([]any); len(changes) != 0 {
		t.Fatalf("a blocked proposal carries changes: %v", changes)
	}
	if proposal["accepted"] != false {
		t.Fatal("a blocked proposal must still report accepted false")
	}
}

func TestGraphEditRejectsBadArguments(t *testing.T) {
	placementPath, _ := editFixture(t)
	opsPath := writeJSONFile(t, "ops.json", []graphedit.LayoutOp{{Kind: graphedit.LayoutAlignLeft}})
	intentPath := writeJSONFile(t, "intent.json", graphedit.Intent{Operation: graphedit.SemanticRenameSymbol})

	for _, tc := range []struct {
		name    string
		args    graphEditArgs
		wantMsg string
	}{
		{
			name:    "both modes",
			args:    graphEditArgs{PlacementPath: placementPath, LayoutOpsPath: opsPath, IntentPath: intentPath},
			wantMsg: "not both",
		},
		{
			name:    "no mode",
			args:    graphEditArgs{PlacementPath: placementPath},
			wantMsg: "requires -layout-ops or -intent",
		},
		{
			name:    "no placement",
			args:    graphEditArgs{LayoutOpsPath: opsPath},
			wantMsg: "requires -placement",
		},
		{
			name:    "missing ops file",
			args:    graphEditArgs{PlacementPath: placementPath, LayoutOpsPath: filepath.Join(t.TempDir(), "nope.json")},
			wantMsg: "cannot read -layout-ops",
		},
		{
			name:    "unknown layout op",
			args:    graphEditArgs{PlacementPath: placementPath, LayoutOpsPath: writeJSONFile(t, "bad.json", []graphedit.LayoutOp{{Kind: "teleport"}})},
			wantMsg: "unknown layout op",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			envelope, text, code := runEdit(t, tc.args)
			if code != 2 {
				t.Fatalf("exit = %d, want 2: %s", code, text)
			}
			failure, _ := envelope["error"].(map[string]any)
			if failure["code"] != "INVALID_ARGUMENT" {
				t.Fatalf("error.code = %v: %s", failure["code"], text)
			}
			message, _ := failure["message"].(string)
			if !strings.Contains(message, tc.wantMsg) {
				t.Fatalf("message %q does not mention %q", message, tc.wantMsg)
			}
		})
	}
}

// A placement whose own points do not line up with its projection is a malformed
// document, not a broken Workspace: the session refuses to link a point to a
// subject it does not describe.
func TestGraphEditRejectsAMalformedPlacement(t *testing.T) {
	placementPath, _ := editFixture(t)
	var placement map[string]any
	raw, err := os.ReadFile(placementPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &placement); err != nil {
		t.Fatal(err)
	}
	// Drop a point but keep the projection. Open compares the two, so a point set
	// that does not cover the shown nodes must be refused rather than silently
	// linking the remaining points to the wrong subjects.
	points, _ := placement["points"].([]any)
	if len(points) < 2 {
		t.Fatalf("fixture has %d points, need at least 2", len(points))
	}
	placement["points"] = points[:1]
	badPath := writeJSONFile(t, "bad-placement.json", placement)

	opsPath := writeJSONFile(t, "ops.json", []graphedit.LayoutOp{{Kind: graphedit.LayoutAlignLeft}})
	envelope, text, code := runEdit(t, graphEditArgs{
		PlacementPath: badPath, LayoutOpsPath: opsPath,
	})
	if code != 2 {
		t.Fatalf("exit = %d, want 2: %s", code, text)
	}
	failure, _ := envelope["error"].(map[string]any)
	if failure["code"] != "INVALID_ARGUMENT" {
		t.Fatalf("error.code = %v: %s", failure["code"], text)
	}
}

// The reference Workspace can be projected, laid out, and edited through the same
// surface, so the CLI path is not only exercised on synthetic data.
func TestGraphEditWorksOnTheReferenceWorkspace(t *testing.T) {
	if _, err := os.Stat(editTestWorkspace); err != nil {
		t.Skip("the reference Workspace is not present")
	}
	projected, err := operations.ProjectWorkspaceGraph(editTestWorkspace, graphview.FigureNetwork)
	if err != nil {
		t.Fatalf("project the reference Workspace: %v", err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projected, Layout: "grid",
		Bounds: graphview.Bounds{Width: 800, Height: 600, Padding: 40},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(placement)
	if err != nil {
		t.Fatal(err)
	}
	placementPath := filepath.Join(t.TempDir(), "placement.json")
	if err := os.WriteFile(placementPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	opsPath := writeJSONFile(t, "ops.json", []graphedit.LayoutOp{{Kind: graphedit.LayoutAlignLeft}})
	envelope, text, code := runEdit(t, graphEditArgs{
		PlacementPath: placementPath, LayoutOpsPath: opsPath,
	})
	if code != 0 || envelope["ok"] != true {
		t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
	}
	result, _ := envelope["result"].(map[string]any)
	if result["projectionFingerprintBefore"] != result["projectionFingerprintAfter"] {
		t.Fatal("the view fingerprint moved on the reference Workspace")
	}
}
