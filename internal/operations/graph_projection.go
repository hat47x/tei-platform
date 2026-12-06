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
// "what does this Workspace mean": the graph it projects is the same typed
// candidate graph TraceWorkspace walks, and a projection is not Acceptance.
const graphProjectionDefaultScope = "reference-observation"

// GraphProjectionScope names the scope every projected subject is placed in.
// The typed graph places every subject in one scope, and the CLI has no scope
// flag yet, so a walk and a projection must use the same value or they would
// address different subjects.
func GraphProjectionScope() string { return graphProjectionDefaultScope }

// WorkspaceGraph reads the typed candidate graph of a Workspace without
// projecting it. A graph operation needs the graph itself: a projection has
// already dropped the edges the figure cannot draw, so walking it would answer
// about the picture instead of about the model.
func WorkspaceGraph(root string) (modelref.Graph, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return modelref.Graph{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	// index.Build mutates the loaded plugin definitions in place while
	// normalizing them, as TraceWorkspace documents. Nothing may read the World
	// concurrently with it, and this function reads everything after it returns.
	derived := index.Build(loaded.World)
	projection := derivedbridge.FromIndex(derived, graphProjectionDefaultScope)
	if len(projection.Graph.Nodes) == 0 && len(projection.Unresolved) != 0 {
		return modelref.Graph{}, fmt.Errorf(
			"graph: the typed graph carries no node in scope %q: %v",
			graphProjectionDefaultScope, projection.Unresolved)
	}
	return projection.Graph, nil
}

// ProjectWorkspaceGraph projects the typed candidate graph of a Workspace into
// one figure. It is read-only: no Source is written, no acceptance is recorded,
// and the projection names no implementation.
//
// The scope is fixed here because the typed graph places every subject in one,
// and the command that calls this has no scope flag yet. A Workspace whose graph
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
