package operations

import (
	"fmt"

	"tei/internal/graphview"
	"tei/internal/index"
	"tei/internal/modelref"
	"tei/internal/modelref/derivedbridge"
	"tei/internal/workspace"
)

// The graph projection is the read-only read of the four view layers over one
// Workspace. It answers "what would this figure show for this Workspace", never
// "what does this Workspace mean": the graph it projects is the typed candidate
// graph of the Derived Index, and a projection is not Acceptance. TraceWorkspace
// additionally walks the derives-from edges of the decision tables; this graph
// does not carry them.
const graphProjectionDefaultScope = "reference-observation"

// GraphProjectionScope names the scope the projection uses when the caller does
// not name one. The typed graph places every subject in the scope its caller
// supplies, so a graph command and a trace command must address the same scope
// or they would resolve the same ID to different keys. trace requires -scope
// explicitly; graph keeps the documented default so a first read needs no flag.
// Either way, the command answers with the scope it used, so a caller reading a
// key can see which scope it belongs to instead of assuming.
func GraphProjectionScope() string { return graphProjectionDefaultScope }

// WorkspaceGraphWithScope reads the typed candidate graph of a Workspace in the
// scope the caller names. An empty scope takes the default. The scope is part
// of every key the graph carries, so the same Workspace read under two scopes
// yields two graphs whose keys differ in the scope field alone.
func WorkspaceGraphWithScope(root, scope string) (modelref.Graph, string, error) {
	if scope == "" {
		scope = graphProjectionDefaultScope
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return modelref.Graph{}, scope, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	// index.Build mutates the loaded plugin definitions in place while
	// normalizing them, as TraceWorkspace documents. Nothing may read the World
	// concurrently with it, and this function reads everything after it returns.
	derived := index.Build(loaded.World)
	projection := derivedbridge.FromIndex(derived, scope)
	if len(projection.Graph.Nodes) == 0 && len(projection.Unresolved) != 0 {
		return modelref.Graph{}, scope, fmt.Errorf(
			"graph: the typed graph carries no node in scope %q: %v",
			scope, projection.Unresolved)
	}
	return projection.Graph, scope, nil
}

// WorkspaceGraph reads the typed candidate graph of a Workspace without
// projecting it, in the default scope. A graph operation needs the graph itself:
// a projection has already dropped the edges the figure cannot draw, so walking
// it would answer about the picture instead of about the model.
func WorkspaceGraph(root string) (modelref.Graph, error) {
	graph, _, err := WorkspaceGraphWithScope(root, "")
	return graph, err
}

// ProjectWorkspaceGraph projects the typed candidate graph of a Workspace into
// one figure. It is read-only: no Source is written, no acceptance is recorded,
// and the projection names no implementation.
//
// The scope is the one GraphProjectionScope names, because the typed graph
// places every subject in the scope its reader supplies. A Workspace whose graph
// carries no node in that scope is reported as an error rather than as an empty
// projection, so "this Workspace has nothing to draw" and "the scope is wrong"
// are not the same answer.
func ProjectWorkspaceGraph(root string, figure graphview.Figure) (graphview.Projection, error) {
	graph, err := WorkspaceGraph(root)
	if err != nil {
		return graphview.Projection{}, err
	}
	projected, err := graphview.Project(graphview.Request{
		Figure: figure,
		Graph:  graph,
	})
	if err != nil {
		return graphview.Projection{}, err
	}
	return projected, nil
}

// ProjectWorkspaceGraphInScope is ProjectWorkspaceGraph with an explicit scope.
// An empty scope takes the default. The caller that surfaces a scope flag uses
// this entry so the projection and the scope it was read under travel together.
func ProjectWorkspaceGraphInScope(root string, figure graphview.Figure, scope string) (graphview.Projection, string, error) {
	graph, used, err := WorkspaceGraphWithScope(root, scope)
	if err != nil {
		return graphview.Projection{}, used, err
	}
	projected, err := graphview.Project(graphview.Request{
		Figure: figure,
		Graph:  graph,
	})
	if err != nil {
		return graphview.Projection{}, used, err
	}
	return projected, used, nil
}
