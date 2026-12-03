package operations

import (
	"fmt"

	"tei/internal/graphview"
	"tei/internal/index"
	"tei/internal/modelref/derivedbridge"
	"tei/internal/workspace"
)

// The graph projection is the read-only read of the four view layers over one
// Workspace. It answers "what would this figure show for this Workspace", never
// "what does this Workspace mean": the graph it projects is the same typed
// candidate graph TraceWorkspace walks, and a projection is not Acceptance.
const graphProjectionDefaultScope = "reference-observation"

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
	loaded, err := workspace.Load(root)
	if err != nil {
		return graphview.Projection{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	// index.Build mutates the loaded plugin definitions in place while
	// normalizing them, as TraceWorkspace documents. Nothing may read the World
	// concurrently with it, and this function reads everything after it returns.
	derived := index.Build(loaded.World)
	projection := derivedbridge.FromIndex(derived, graphProjectionDefaultScope)
	if len(projection.Graph.Nodes) == 0 && len(projection.Unresolved) != 0 {
		return graphview.Projection{}, fmt.Errorf(
			"graph: the typed graph carries no node in scope %q: %v",
			graphProjectionDefaultScope, projection.Unresolved)
	}
	projected, err := graphview.Project(graphview.Request{
		Figure: figure,
		Graph:  projection.Graph,
	})
	if err != nil {
		return graphview.Projection{}, err
	}
	return projected, nil
}
