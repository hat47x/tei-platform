// Package diagrambridge turns a three-element DiagramContent into the standard
// typed graph, so the same projection and graph operations a Workspace graph
// answers can answer over a three-element model. The design doc records the
// open question "who owns the conversion from a DiagramContent to this type";
// this package answers it: a bridge beside derivedbridge owns it, because both
// are read-only projections INTO modelref, and neither mutates its input.
//
// The conversion is a read-only projection of declared content. It invents no
// element mapping (the model's own layer field names what each element is), no
// relation, and no resolution: an edge the diagram reports unresolved stays in
// the Unresolved list and out of the graph, exactly as derivedbridge keeps
// unknown targets out while naming them.
package diagrambridge

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/documentdraft"
	"tei/internal/modelref"
	"tei/internal/subject"
)

// DiagramSubjectKinds is the closed kind set a converted diagram places its
// nodes in. The three-element layers (data | function | business) do not map
// onto the Workspace projection's kinds (semantic-data, application-pattern,
// ...): a Function element is not an application pattern, and borrowing that
// kind would read the model as something it never declared. The prefix names
// the source, so a key from a converted diagram can never be mistaken for a
// key a Workspace graph or trace resolves: trace refuses these kinds with
// UNSUPPORTED_SUBJECT_KIND, which is the honest answer — a three-element model
// is a separate artifact, not a Workspace.
var DiagramSubjectKinds = []string{
	"three-element-data",
	"three-element-function",
	"three-element-business",
}

// diagramLayerKind maps the diagram's own layer vocabulary to this bridge's
// closed subject kinds. The mapping is closed: an unknown layer is reported
// per node rather than guessed.
func diagramLayerKind(layer string) (string, bool) {
	switch layer {
	case "data":
		return "three-element-data", true
	case "function":
		return "three-element-function", true
	case "business":
		return "three-element-business", true
	}
	return "", false
}

// DiagramGraph converts one DiagramContent into the standard graph shape in
// the scope the caller names. An empty scope is refused here rather than
// defaulted: the diagram names its own model, and a caller that does not name
// the context it reads in would silently share keys with a Workspace graph.
//
// The result carries the graph and the unresolved references the diagram
// already named, plus one entry per node whose layer is not in the closed
// mapping. Nothing is dropped silently: every edge the content declares either
// lands in the graph with both endpoints materialized, or its edge ID lands in
// Unresolved.
func DiagramGraph(content documentdraft.DiagramContent, scope string) (modelref.Graph, []string, error) {
	if strings.TrimSpace(scope) == "" {
		return modelref.Graph{}, nil, fmt.Errorf("diagram graph: a scope is required; the diagram names its model but not the reading context")
	}
	var unresolved []string
	unresolved = append(unresolved, content.UnresolvedEdges...)
	graph := modelref.Graph{Schema: "tei.modelref.v0"}
	keys := make(map[string]modelref.Key, len(content.Nodes))
	order := make([]string, 0, len(content.Nodes))
	for _, node := range content.Nodes {
		kind, ok := diagramLayerKind(node.Layer)
		if !ok {
			unresolved = append(unresolved, "unknown-layer:"+node.ID+":"+node.Layer)
			continue
		}
		key := modelref.Key{Scope: scope, Subject: subject.Subject{Kind: kind, ID: node.ID}}
		keys[node.ID] = key
		order = append(order, node.ID)
		graph.Nodes = append(graph.Nodes, modelref.Node{
			Key:         key,
			DisplayName: node.Name,
		})
	}
	sort.Slice(graph.Nodes, func(i, j int) bool { return modelref.CompareKeys(graph.Nodes[i].Key, graph.Nodes[j].Key) < 0 })
	for _, edge := range content.Edges {
		from, ok := keys[edge.FromID]
		if !ok {
			unresolved = append(unresolved, "edge-materializes-no-from:"+edge.ID)
			continue
		}
		to, ok := keys[edge.ToID]
		if !ok {
			unresolved = append(unresolved, "edge-materializes-no-to:"+edge.ID)
			continue
		}
		graph.Edges = append(graph.Edges, modelref.Edge{
			From:     from,
			To:       modelref.Ref{Scope: to.Scope, Subject: to.Subject},
			Relation: edge.Kind,
		})
	}
	sort.SliceStable(graph.Edges, func(i, j int) bool { return modelref.CompareEdges(graph.Edges[i], graph.Edges[j]) < 0 })
	sort.Strings(unresolved)
	if graph.Edges == nil {
		graph.Edges = []modelref.Edge{}
	}
	return graph, unresolved, nil
}
