package diagrambridge_test

import (
	"testing"

	"tei/internal/documentdraft"
	"tei/internal/modelref/diagrambridge"
)

// The fixture is a small three-element diagram read by hand: one node per
// layer, two resolved edges, one edge whose endpoint the model does not
// declare (the diagram keeps it and names it in unresolvedEdges).
func bridgeContent() documentdraft.DiagramContent {
	return documentdraft.DiagramContent{
		ModelID: "m1",
		Nodes: []documentdraft.DiagramNode{
			{ID: "d1", Layer: "data", Name: "受注"},
			{ID: "f1", Layer: "function", Name: "受注登録"},
			{ID: "b1", Layer: "business", Name: "受注業務"},
		},
		Edges: []documentdraft.DiagramEdge{
			{ID: "e1", Kind: "business-to-function", Source: "cross-reference", FromID: "b1", FromLayer: "business", ToID: "f1", ToLayer: "function", Resolution: "resolved", Directed: true},
			{ID: "e2", Kind: "function-to-data", Source: "cross-reference", FromID: "f1", FromLayer: "function", ToID: "d1", ToLayer: "data", Resolution: "resolved", Directed: true},
			{ID: "e3", Kind: "business-to-data", Source: "cross-reference", FromID: "b1", FromLayer: "business", ToID: "missing", ToLayer: "data", Resolution: "unresolved"},
		},
		UnresolvedEdges: []string{"e3"},
	}
}

func TestDiagramGraphPlacesEachLayerInItsOwnClosedKind(t *testing.T) {
	graph, unresolved, err := diagrambridge.DiagramGraph(bridgeContent(), "diag-ctx")
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 3 {
		t.Fatalf("nodes = %d, want 3", len(graph.Nodes))
	}
	wantKinds := map[string]string{
		"d1": "three-element-data",
		"f1": "three-element-function",
		"b1": "three-element-business",
	}
	seen := map[string]string{}
	for _, node := range graph.Nodes {
		seen[node.Key.Subject.ID] = node.Key.Subject.Kind
		if node.Key.Scope != "diag-ctx" {
			t.Fatalf("node %s scope = %q, want the named scope", node.Key.Subject.ID, node.Key.Scope)
		}
	}
	for id, want := range wantKinds {
		if seen[id] != want {
			t.Fatalf("node %s kind = %q, want %q", id, seen[id], want)
		}
	}
	// The diagram's own unresolved edge travels through plus the bridge's
	// refusal for the same edge; the unknown-layer list only grows when a node
	// carries a layer outside the mapping.
	if len(unresolved) != 2 {
		t.Fatalf("unresolved = %v, want the two entries for e3", unresolved)
	}
}

func TestDiagramGraphKeepsOnlyEdgesWithBothEndpoints(t *testing.T) {
	graph, unresolved, err := diagrambridge.DiagramGraph(bridgeContent(), "diag-ctx")
	if err != nil {
		t.Fatal(err)
	}
	// An edge whose endpoint the model does not declare is named twice: once
	// from the diagram's own unresolvedEdges (the diagram kept the edge), once
	// from the bridge refusing to materialize an edge with a missing endpoint.
	// Both name the same fact from the two layers that saw it. The graph
	// carries only the two resolved edges.
	if len(graph.Edges) != 2 {
		t.Fatalf("edges = %d, want 2", len(graph.Edges))
	}
	found := map[string]bool{}
	for _, edge := range graph.Edges {
		found[edge.From.Subject.ID+"->"+edge.To.Subject.ID] = true
		if edge.From.Scope != "diag-ctx" || edge.To.Scope != "diag-ctx" {
			t.Fatalf("edge scope = %q/%q, want the named scope", edge.From.Scope, edge.To.Scope)
		}
	}
	if !found["b1->f1"] || !found["f1->d1"] {
		t.Fatalf("resolved edges missing: %v", found)
	}
	if len(unresolved) != 2 || unresolved[0] != "e3" || unresolved[1] != "edge-materializes-no-to:e3" {
		t.Fatalf("unresolved = %v, want the diagram's entry and the bridge's refusal", unresolved)
	}
}

func TestDiagramGraphRefusesAnEmptyScope(t *testing.T) {
	if _, _, err := diagrambridge.DiagramGraph(bridgeContent(), ""); err == nil {
		t.Fatal("an empty scope must be refused: a diagram names its model, not the reading context")
	}
}

func TestDiagramGraphNamesAnUnknownLayer(t *testing.T) {
	content := bridgeContent()
	content.Nodes = append(content.Nodes, documentdraft.DiagramNode{ID: "x1", Layer: "unknown-layer"})
	graph, unresolved, err := diagrambridge.DiagramGraph(content, "diag-ctx")
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 3 {
		t.Fatalf("nodes = %d, want the 3 mapped nodes only", len(graph.Nodes))
	}
	found := false
	for _, entry := range unresolved {
		if entry == "unknown-layer:x1:unknown-layer" {
			found = true
		}
	}
	if !found {
		t.Fatalf("unresolved = %v, want the unknown layer named", unresolved)
	}
}

func TestDiagramGraphIsDeterministic(t *testing.T) {
	first, _, err := diagrambridge.DiagramGraph(bridgeContent(), "diag-ctx")
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := diagrambridge.DiagramGraph(bridgeContent(), "diag-ctx")
	if err != nil {
		t.Fatal(err)
	}
	if first.Schema != "tei.modelref.v0" || second.Schema != "tei.modelref.v0" {
		t.Fatalf("schema = %q/%q", first.Schema, second.Schema)
	}
	if len(first.Nodes) != len(second.Nodes) || len(first.Edges) != len(second.Edges) {
		t.Fatal("two conversions of the same content disagree")
	}
	for i := range first.Nodes {
		if first.Nodes[i].Key != second.Nodes[i].Key {
			t.Fatalf("node %d order differs", i)
		}
	}
	for i := range first.Edges {
		if first.Edges[i].From != second.Edges[i].From || first.Edges[i].To != second.Edges[i].To || first.Edges[i].Relation != second.Edges[i].Relation {
			t.Fatalf("edge %d order differs", i)
		}
	}
}
