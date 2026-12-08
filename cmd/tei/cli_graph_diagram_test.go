package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The -diagram entry reads a document draft's three-element diagram and
// answers the walk operations over it. The fixture is a minimal draft whose
// occurrence carries the same content the bridge tests read by hand.
func writeDiagramDraft(t *testing.T, dir string) string {
	t.Helper()
	draft := map[string]any{
		"schemaVersion": "tei.document-draft/v0",
		"occurrences": []map[string]any{
			{
				"occurrenceId": "occ-diagram-1",
				"kind":         "diagram",
				"content": map[string]any{
					"diagram": map[string]any{
						"modelId": "m1",
						"nodes": []map[string]any{
							{"id": "d:1", "layer": "data", "name": "受注"},
							{"id": "f1", "layer": "function", "name": "受注登録"},
							{"id": "b1", "layer": "business", "name": "受注業務"},
						},
						"edges": []map[string]any{
							{"id": "e1", "kind": "business-to-function", "source": "cross-reference", "fromId": "b1", "fromLayer": "business", "toId": "f1", "toLayer": "function", "resolution": "resolved", "directed": true},
							{"id": "e2", "kind": "function-to-data", "source": "cross-reference", "fromId": "f1", "fromLayer": "function", "toId": "d:1", "toLayer": "data", "resolution": "resolved", "directed": true},
						},
					},
				},
			},
		},
	}
	raw, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "draft.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runGraphDiagram(t *testing.T, args graphArgs) (map[string]any, string, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := graphCommand(&out, args)
	if err != nil {
		t.Fatalf("graph returned a process error: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("graph did not write JSON: %v\n%s", err, out.String())
	}
	if decoded["schemaVersion"] != "tei.cli.graph/v1" {
		t.Fatalf("diagram schemaVersion = %v: %s", decoded["schemaVersion"], out.String())
	}
	return decoded, out.String(), code
}

func TestGraphDiagramAnswersDegreesOverTheConvertedGraph(t *testing.T) {
	path := writeDiagramDraft(t, t.TempDir())
	envelope, text, code := runGraphDiagram(t, graphArgs{
		DiagramPath: path, Operation: "degrees", Scope: "diag-ctx",
	})
	if code != 0 || envelope["ok"] != true {
		t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
	}
	result, _ := envelope["result"].(map[string]any)
	if result["scope"] != "diag-ctx" {
		t.Fatalf("scope = %v, want the named scope", result["scope"])
	}
	degrees, ok := result["result"].([]any)
	if !ok || len(degrees) != 3 {
		t.Fatalf("degrees = %v, want one entry per diagram node", result["result"])
	}
	// Every entry names its converted kind, so a reader sees the node came
	// from the diagram, not from a Workspace.
	for _, raw := range degrees {
		degree, _ := raw.(map[string]any)
		key, _ := degree["key"].(map[string]any)
		subject, _ := key["subject"].(map[string]any)
		kind, _ := subject["kind"].(string)
		if !strings.HasPrefix(kind, "three-element-") {
			t.Fatalf("degree key kind = %q, want a three-element kind", kind)
		}
	}
}

func TestGraphDiagramAnswersInduced(t *testing.T) {
	path := writeDiagramDraft(t, t.TempDir())
	envelope, text, code := runGraphDiagram(t, graphArgs{
		DiagramPath: path, Operation: "induced",
		Nodes: []string{"three-element-business:b1", "three-element-function:f1"}, Scope: "diag-ctx",
	})
	if code != 0 || envelope["ok"] != true {
		t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
	}
	result, _ := envelope["result"].(map[string]any)
	sub, _ := result["result"].(map[string]any)
	graph, _ := sub["graph"].(map[string]any)
	nodes, _ := graph["nodes"].([]any)
	edges, _ := graph["edges"].([]any)
	if len(nodes) != 2 || len(edges) != 1 {
		t.Fatalf("induced = %d nodes %d edges, want 2 and 1: %s", len(nodes), len(edges), text)
	}
}

func TestGraphDiagramRequiresAScopeAndRefusesAWorkspace(t *testing.T) {
	path := writeDiagramDraft(t, t.TempDir())
	t.Run("no scope", func(t *testing.T) {
		envelope, text, code := runGraphDiagram(t, graphArgs{
			DiagramPath: path, Operation: "degrees",
		})
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "INVALID_ARGUMENT" {
			t.Fatalf("error.code = %v", failure["code"])
		}
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "requires -scope") {
			t.Fatalf("message %q does not name the scope", message)
		}
	})
	t.Run("with -workspace", func(t *testing.T) {
		envelope, text, code := runGraphDiagram(t, graphArgs{
			DiagramPath: path, Operation: "degrees", Scope: "s",
			Workspace: graphTestWorkspace,
		})
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "not both") {
			t.Fatalf("message %q does not refuse the workspace", message)
		}
	})
	t.Run("draft without a diagram", func(t *testing.T) {
		empty := filepath.Join(t.TempDir(), "empty.json")
		if err := os.WriteFile(empty, []byte(`{"schemaVersion":"tei.document-draft/v0","occurrences":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		envelope, text, code := runGraphDiagram(t, graphArgs{
			DiagramPath: empty, Operation: "degrees", Scope: "s",
		})
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "WORKSPACE_LOAD_FAILED" {
			t.Fatalf("error.code = %v, want WORKSPACE_LOAD_FAILED", failure["code"])
		}
	})
}

func TestGraphDiagramRejectsAFigureAndACombinedSource(t *testing.T) {
	path := writeDiagramDraft(t, t.TempDir())
	t.Run("figure with a diagram", func(t *testing.T) {
		envelope, text, code := runGraphDiagram(t, graphArgs{
			DiagramPath: path, Figure: "network", Scope: "s",
		})
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "-graph-op only") {
			t.Fatalf("message %q does not name the refusal", message)
		}
	})
	t.Run("both sources", func(t *testing.T) {
		envelope, text, code := runGraphDiagram(t, graphArgs{
			DiagramPath: path, Workspace: graphTestWorkspace,
			Operation: "degrees", Scope: "s",
		})
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "not both") {
			t.Fatalf("message %q does not name the conflict", message)
		}
	})
}

func TestGraphDiagramWalkSelectors(t *testing.T) {
	draft := writeDiagramDraft(t, t.TempDir())
	args := graphArgs{
		DiagramPath: draft, Scope: "diagram-scope", Operation: "paths",
		SubjectKind: "three-element-business", SubjectID: "b1",
		ToSubjectKind: "three-element-data", ToSubjectID: "d:1",
		Direction: "outgoing", MaxDepth: 2, MaxPaths: 1,
	}
	envelope, text, code := runGraphDiagram(t, args)
	if code != 0 {
		t.Fatalf("paths exit=%d: %s", code, text)
	}
	paths, _ := walkResult(t, envelope)["paths"].([]any)
	if len(paths) != 1 {
		t.Fatalf("want one path between the named subjects: %s", text)
	}

	args.Operation = "induced"
	args.SubjectKind, args.SubjectID, args.ToSubjectKind, args.ToSubjectID, args.Direction = "", "", "", "", ""
	args.Nodes = []string{"three-element-data:d:1"}
	envelope, text, code = runGraphDiagram(t, args)
	if code != 0 {
		t.Fatalf("induced exit=%d: %s", code, text)
	}
	result := envelope["result"].(map[string]any)
	nodes := result["nodes"].([]any)
	if len(nodes) != 1 || nodes[0] != "three-element-data:d:1" {
		t.Fatalf("induced did not preserve the colon in the ID: %s", text)
	}
}

func TestGraphDiagramRejectsWorkspaceKindsBeforeReading(t *testing.T) {
	for _, args := range []graphArgs{
		{Operation: "reachable", SubjectKind: "semantic-data", SubjectID: "d:1"},
		{Operation: "paths", SubjectKind: "three-element-business", SubjectID: "b1",
			ToSubjectKind: "semantic-data", ToSubjectID: "d:1", MaxDepth: 2, MaxPaths: 1},
		{Operation: "induced", Nodes: []string{"semantic-data:d:1"}},
	} {
		t.Run(args.Operation, func(t *testing.T) {
			args.DiagramPath, args.Scope = filepath.Join(t.TempDir(), "absent.json"), "diagram-scope"
			envelope, text, code := runGraphDiagram(t, args)
			failure, _ := envelope["error"].(map[string]any)
			if code != 2 || failure["code"] != "INVALID_ARGUMENT" ||
				!strings.Contains(failure["message"].(string), "three-element-data") {
				t.Fatalf("exit=%d, want a kind error before reading the draft: %s", code, text)
			}
		})
	}
}
