package operations

import (
	"encoding/json"
	"reflect"
	"testing"

	"tei/internal/graphedit"
	"tei/internal/graphview"
	"tei/internal/index"
	"tei/internal/modelref"
	"tei/internal/modelref/derivedbridge"
	"tei/internal/workspace"
)

// This file proves the four view layers compose on the real reference
// Workspace, not only on synthetic fixtures:
//
//	index.Build → derivedbridge.FromIndex → graphview.Project → graphview.Lay
//	→ graphedit.Open
//
// Each layer is unit-tested on its own. This test is the join: it reads the
// Workspace graph the trace command already reads, projects it, lays it out,
// opens an edit session, moves a node, and checks that meaning did not change
// while presentation did.
//
// It is read-only: no Source is written and no acceptance is recorded.

const compositionScope = "reference-observation"

// referenceGraph loads the reference Workspace and returns the typed candidate
// graph the trace command sees.
func referenceGraph(t *testing.T) modelref.Graph {
	t.Helper()
	loaded, err := workspace.Load("../../reference/workspace")
	if err != nil {
		t.Fatalf("load reference workspace: %v", err)
	}
	derived := index.Build(loaded.World)
	projection := derivedbridge.FromIndex(derived, compositionScope)
	return projection.Graph
}

func TestTheFourViewLayersComposeOnTheReferenceWorkspace(t *testing.T) {
	graph := referenceGraph(t)
	if len(graph.Nodes) == 0 {
		t.Fatal("the reference Workspace projected no nodes")
	}

	// Layer 1: graph operations answer over the same graph.
	adjacency := modelref.NewAdjacency(graph)
	if skipped := adjacency.Skipped(); len(skipped) > len(graph.Edges) {
		t.Fatalf("more skipped edges (%d) than declared (%d)", len(skipped), len(graph.Edges))
	}
	if degrees := adjacency.Degrees(); len(degrees) != len(graph.Nodes) {
		t.Fatalf("degrees = %d, want one per node (%d)", len(degrees), len(graph.Nodes))
	}

	// Layer 2: project the whole graph as a network.
	projection, err := graphview.Project(graphview.Request{
		Figure: graphview.FigureNetwork,
		Graph:  graph,
	})
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if len(projection.Nodes) != len(graph.Nodes) {
		t.Fatalf("projection nodes = %d, want %d", len(projection.Nodes), len(graph.Nodes))
	}
	for _, node := range projection.Nodes {
		if node.Key.Scope != compositionScope {
			t.Fatalf("node %q scope = %q, want %q", node.ID, node.Key.Scope, compositionScope)
		}
		if node.Key.Subject.Kind == "" || node.Key.Subject.ID == "" {
			t.Fatalf("node %q lost its subject: %+v", node.ID, node.Key)
		}
	}
	shown := make(map[string]bool, len(projection.Nodes))
	for _, node := range projection.Nodes {
		shown[node.ID] = true
	}
	for _, edge := range projection.Edges {
		if !shown[edge.From] || !shown[edge.To] {
			t.Fatalf("edge %+v has an endpoint that is not shown", edge)
		}
	}

	// Layer 3: lay it out. The layout must not change the view.
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection,
		Layout:     "grid",
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
	})
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if len(placement.Points) != len(projection.Nodes) {
		t.Fatalf("points = %d, want %d", len(placement.Points), len(projection.Nodes))
	}
	if !graphview.EqualProjection(placement.Projection, projection) {
		t.Fatal("the layout changed what the view says")
	}
	// The reference SVG renderer refuses a self edge, so the adapter must not
	// produce one: a self edge is a reported loss, never a silently drawn loop.
	if _, err := graphview.RendererInput(placement); err != nil {
		t.Fatalf("renderer input: %v", err)
	}

	// Layer 4: open an edit session on the placed view.
	session, err := graphedit.Open(projection, placement)
	if err != nil {
		t.Fatalf("open session: %v", err)
	}
	fingerprintBefore, err := graphedit.ProjectionFingerprint(session.Projection)
	if err != nil {
		t.Fatal(err)
	}

	// A layout edit moves a real node and changes no meaning.
	if len(session.Placement.Points) == 0 {
		t.Fatal("no points to move")
	}
	first := session.Placement.Points[0]
	if err := session.ApplyLayout([]graphedit.LayoutOp{
		{Kind: graphedit.LayoutMove, Node: first.ID, X: 12, Y: 34, Reason: "dragged in the view"},
	}); err != nil {
		t.Fatalf("apply layout: %v", err)
	}
	moved, found := session.Placement.PointFor(first.ID)
	if !found || moved.X != 12 || moved.Y != 34 {
		t.Fatalf("point after move = %+v", moved)
	}
	fingerprintAfter, err := graphedit.ProjectionFingerprint(session.Projection)
	if err != nil {
		t.Fatal(err)
	}
	if fingerprintAfter != fingerprintBefore {
		t.Fatalf("a layout edit changed the view fingerprint: %s != %s", fingerprintAfter, fingerprintBefore)
	}

	// A semantic edit on a real subject is a proposal with no write.
	origin := session.Projection.Nodes[0]
	proposal, err := session.Propose(graphedit.Intent{
		Operation:   graphedit.SemanticRenameSymbol,
		Origin:      origin.ID,
		From:        origin.Key,
		DisplayName: "renamed in the view",
		Note:        "composition proof",
	})
	if err != nil {
		t.Fatalf("propose: %v", err)
	}
	if proposal.Blocked != "" {
		t.Fatalf("proposal blocked: %s", proposal.Blocked)
	}
	if len(proposal.SourceWrites) != 0 || proposal.Accepted {
		t.Fatalf("proposal claims a write or acceptance: %+v", proposal)
	}
	if proposal.Base.GraphFingerprint != session.Snapshot.GraphFingerprint ||
		proposal.Base.ProjectionFingerprint != session.Snapshot.ProjectionFingerprint {
		t.Fatal("proposal does not cite the session's base")
	}
	if len(proposal.Changes) != 1 || proposal.Changes[0].Subject != origin.Key {
		t.Fatalf("proposal changes = %+v", proposal.Changes)
	}

	// The session's view is still the projection that was opened.
	if !graphview.EqualProjection(session.Projection, projection) {
		t.Fatal("a proposal changed the session's projection")
	}

	// The proposal keeps its three guarantees through JSON.
	raw, err := json.Marshal(proposal)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		SourceWrites []string `json:"sourceWrites"`
		Accepted     bool     `json:"accepted"`
		Changes      []struct {
			Operation string `json:"operation"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.SourceWrites == nil || len(decoded.SourceWrites) != 0 {
		t.Fatalf("sourceWrites must be an empty array in JSON, got %v (%s)", decoded.SourceWrites, raw)
	}
	if decoded.Accepted {
		t.Fatal("accepted must be false in JSON")
	}
	if len(decoded.Changes) != 1 || decoded.Changes[0].Operation != "rename" {
		t.Fatalf("changes did not round trip: %s", raw)
	}
}

// The same graph projected into each figure must keep the same set of shown
// subjects. The figures differ in what they can draw, not in what they select.
func TestEveryFigureSelectsTheSameSubjectsOnTheReferenceWorkspace(t *testing.T) {
	graph := referenceGraph(t)
	var baseline []modelref.Key
	for _, figure := range []graphview.Figure{
		graphview.FigureNetwork, graphview.FigureHierarchy,
		graphview.FigureMatrix, graphview.FigureTable, graphview.FigureSequence,
	} {
		projection, err := graphview.Project(graphview.Request{Figure: figure, Graph: graph})
		if err != nil {
			t.Fatalf("project %s: %v", figure, err)
		}
		keys := make([]modelref.Key, 0, len(projection.Nodes))
		for _, node := range projection.Nodes {
			keys = append(keys, node.Key)
		}
		if baseline == nil {
			baseline = keys
			continue
		}
		if !reflect.DeepEqual(keys, baseline) {
			t.Fatalf("%s selects a different subject set than the network figure", figure)
		}
	}
}

// A projection whose graph changed is reported by the session as stale.
func TestAChangedReferenceGraphMakesTheSessionStale(t *testing.T) {
	graph := referenceGraph(t)
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: graph})
	if err != nil {
		t.Fatal(err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "grid",
		Bounds: graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := graphedit.Open(projection, placement)
	if err != nil {
		t.Fatal(err)
	}
	// Drop the first node and every edge leaving it: the graph changes.
	dropped := graph.Nodes[0].Key
	changed := modelref.Graph{Schema: graph.Schema}
	changed.Nodes = append(changed.Nodes, graph.Nodes[1:]...)
	for _, edge := range graph.Edges {
		if edge.From != dropped {
			changed.Edges = append(changed.Edges, edge)
		}
	}
	changedProjection, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: changed})
	if err != nil {
		t.Fatal(err)
	}
	if staleness, err := session.Refresh(changedProjection); err != nil || staleness != graphedit.StaleGraphChanged {
		t.Fatalf("staleness = %q err = %v, want graph-changed", staleness, err)
	}
	// The unchanged graph is still current.
	current, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: graph})
	if err != nil {
		t.Fatal(err)
	}
	if staleness, err := session.Refresh(current); err != nil || staleness != graphedit.StaleNone {
		t.Fatalf("unchanged graph staleness = %q err = %v", staleness, err)
	}
}

// The graph carries only the subject kinds the trace command advertises; the
// view does not invent a kind of its own.
func TestTheViewCarriesOnlyTheAdvertisedSubjectKinds(t *testing.T) {
	graph := referenceGraph(t)
	advertised := make(map[string]bool, len(TraceSubjectKinds))
	for _, kind := range TraceSubjectKinds {
		advertised[kind] = true
	}
	for _, node := range graph.Nodes {
		if !advertised[node.Key.Subject.Kind] {
			t.Fatalf("graph carries subject kind %q, which trace does not advertise", node.Key.Subject.Kind)
		}
	}
}
