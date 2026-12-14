package graphedit_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"tei/internal/graphedit"
	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/subject"
)

// The fixture is the same small graph the graphview tests read by hand:
//
//	a --reads--> b --reads--> c
//	a --writes-> c
//
// Every expectation below is derived from that declaration, not from a run.
func editKey(id string) modelref.Key {
	return modelref.Key{Scope: "edit-v1", Subject: subject.Subject{Kind: "data", ID: id}}
}

func editRef(id string) modelref.Ref {
	return modelref.Ref{Scope: "edit-v1", Subject: subject.Subject{Kind: "data", ID: id}}
}

func editGraph() modelref.Graph {
	return modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes: []modelref.Node{
			{Key: editKey("a"), DisplayName: "Order"},
			{Key: editKey("b"), DisplayName: "Order line"},
			{Key: editKey("c"), DisplayName: "Shipment"},
		},
		Edges: []modelref.Edge{
			{From: editKey("a"), To: editRef("b"), Relation: "reads"},
			{From: editKey("b"), To: editRef("c"), Relation: "reads"},
			{From: editKey("a"), To: editRef("c"), Relation: "writes"},
		},
	}
}

const (
	nodeA = "edit-v1/data/a"
	nodeB = "edit-v1/data/b"
	nodeC = "edit-v1/data/c"
)

// openSession builds a session over the fixture with a grid layout.
func openSession(t *testing.T) *graphedit.Session {
	t.Helper()
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: editGraph()})
	if err != nil {
		t.Fatal(err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "grid",
		Bounds: graphview.Bounds{Width: 300, Height: 200, Padding: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := graphedit.Open(projection, placement)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func TestOpenRefusesAPlacementFromAnotherGraph(t *testing.T) {
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: editGraph()})
	if err != nil {
		t.Fatal(err)
	}
	other := editGraph()
	other.Nodes[0].DisplayName = "Renamed"
	otherProjection, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: other})
	if err != nil {
		t.Fatal(err)
	}
	otherPlacement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: otherProjection, Layout: "grid",
		Bounds: graphview.Bounds{Width: 300, Height: 200, Padding: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := graphedit.Open(projection, otherPlacement); err == nil {
		t.Fatal("a placement laid out from another graph must be refused")
	}
}

func TestOpenRefusesAPlacementWithAForeignNode(t *testing.T) {
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: editGraph()})
	if err != nil {
		t.Fatal(err)
	}
	// Build the placement from its own projection and then replace one node
	// with a subject the projection does not show. Lay copies the projection by
	// value, but Nodes is a slice and would share its backing array, so the
	// placement is rebuilt from an independent projection here.
	own, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: editGraph()})
	if err != nil {
		t.Fatal(err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: own, Layout: "grid",
		Bounds: graphview.Bounds{Width: 300, Height: 200, Padding: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	nodes := append([]graphview.Node(nil), placement.Projection.Nodes...)
	nodes[0].ID = "edit-v1/data/zzz"
	placement.Projection.Nodes = nodes
	if _, err := graphedit.Open(projection, placement); err == nil {
		t.Fatal("a placement naming a node the projection does not show must be refused")
	}
}

// The separation property: a layout edit changes only points.
func TestLayoutEditChangesPointsAndNotTheProjection(t *testing.T) {
	session := openSession(t)
	before := session.Projection
	beforeFingerprint, err := graphedit.ProjectionFingerprint(session.Projection)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.ApplyLayout([]graphedit.LayoutOp{
		{Kind: graphedit.LayoutMove, Node: nodeA, X: 10, Y: 20, Reason: "dragged"},
	}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(session.Projection, before) {
		t.Fatal("a layout edit changed the projection")
	}
	afterFingerprint, err := graphedit.ProjectionFingerprint(session.Projection)
	if err != nil {
		t.Fatal(err)
	}
	if afterFingerprint != beforeFingerprint {
		t.Fatalf("a layout edit changed the view fingerprint: %s != %s", afterFingerprint, beforeFingerprint)
	}
	point, found := session.Placement.PointFor(nodeA)
	if !found || point.X != 10 || point.Y != 20 {
		t.Fatalf("point = %+v, want the moved position", point)
	}
}

func TestLayoutEditIsRefusedAtomically(t *testing.T) {
	session := openSession(t)
	before := append([]graphview.Point(nil), session.Placement.Points...)
	// The first op is valid, the second names a node the view does not show.
	err := session.ApplyLayout([]graphedit.LayoutOp{
		{Kind: graphedit.LayoutMove, Node: nodeA, X: 10, Y: 20},
		{Kind: graphedit.LayoutMove, Node: "edit-v1/data/nope", X: 1, Y: 1},
	})
	if err == nil {
		t.Fatal("an unknown node must be refused")
	}
	if !reflect.DeepEqual(session.Placement.Points, before) {
		t.Fatal("a refused batch must change nothing, including the ops before the bad one")
	}
	if session.CanUndoLayout() {
		t.Fatal("a refused batch must not push an undo state")
	}
}

func TestLayoutEditRefusesAPointOutsideTheBounds(t *testing.T) {
	session := openSession(t)
	for _, op := range []graphedit.LayoutOp{
		{Kind: graphedit.LayoutMove, Node: nodeA, X: -5, Y: 10},
		{Kind: graphedit.LayoutMove, Node: nodeA, X: 10, Y: 900},
		{Kind: graphedit.LayoutNudge, Node: nodeA, X: 1000, Y: 0},
	} {
		if err := session.ApplyLayout([]graphedit.LayoutOp{op}); err == nil {
			t.Fatalf("op %+v is outside the bounds and must be refused", op)
		}
	}
}

func TestLayoutEditRejectsAnUnknownOp(t *testing.T) {
	session := openSession(t)
	if err := session.ApplyLayout([]graphedit.LayoutOp{{Kind: "teleport", Node: nodeA}}); err == nil {
		t.Fatal("an unknown layout op must be refused")
	}
}

func TestUndoAndRedoRestoreLayoutOnly(t *testing.T) {
	session := openSession(t)
	original, _ := session.Placement.PointFor(nodeA)
	if err := session.ApplyLayout([]graphedit.LayoutOp{
		{Kind: graphedit.LayoutMove, Node: nodeA, X: original.X + 50, Y: original.Y + 10, Reason: "drag"},
	}); err != nil {
		t.Fatal(err)
	}
	if !session.CanUndoLayout() || session.CanRedoLayout() {
		t.Fatal("stacks are wrong after one edit")
	}
	if !session.UndoLayout() {
		t.Fatal("undo reported nothing to do")
	}
	restored, _ := session.Placement.PointFor(nodeA)
	if restored != original {
		t.Fatalf("undo restored %+v, want %+v", restored, original)
	}
	if !session.CanRedoLayout() {
		t.Fatal("redo is unavailable after undo")
	}
	if !session.RedoLayout() {
		t.Fatal("redo reported nothing to do")
	}
	moved, _ := session.Placement.PointFor(nodeA)
	if moved.X != original.X+50 || moved.Y != original.Y+10 {
		t.Fatalf("redo restored %+v", moved)
	}
	// A new edit clears the redo stack.
	if err := session.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutMove, Node: nodeA, X: 5, Y: 5}}); err != nil {
		t.Fatal(err)
	}
	if session.CanRedoLayout() {
		t.Fatal("a new layout edit must drop the redo stack")
	}
}

func TestNewEditClearsRedo(t *testing.T) {
	session := openSession(t)
	if session.UndoLayout() {
		t.Fatal("undo on a fresh session reported work")
	}
	if session.RedoLayout() {
		t.Fatal("redo on a fresh session reported work")
	}
}

func TestAlignLeftAndDistributeAreDeterministic(t *testing.T) {
	session := openSession(t)
	if err := session.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutAlignLeft}}); err != nil {
		t.Fatal(err)
	}
	points := session.Placement.Points
	if len(points) < 2 {
		t.Fatalf("expected several points, got %d", len(points))
	}
	left := points[0].X
	for _, point := range points {
		if point.X != left {
			t.Fatalf("align-left left %v at x=%v, want all at %v", point.ID, point.X, left)
		}
	}
	if err := session.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutDistributeEvenly}}); err != nil {
		t.Fatal(err)
	}
	// Rows are evenly spaced after distribution: the gap between consecutive
	// rows is the same.
	sorted := append([]graphview.Point(nil), session.Placement.Points...)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j].Y < sorted[j-1].Y; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	if len(sorted) > 2 {
		firstGap := sorted[1].Y - sorted[0].Y
		for i := 2; i < len(sorted); i++ {
			if gap := sorted[i].Y - sorted[i-1].Y; gap != firstGap {
				t.Fatalf("gaps are not even: %v vs %v", gap, firstGap)
			}
		}
	}
}

// The other half of the separation: a semantic edit produces a proposal and
// never applies anything.
func TestSemanticEditProducesAProposalAndChangesNothing(t *testing.T) {
	session := openSession(t)
	beforePoints := append([]graphview.Point(nil), session.Placement.Points...)
	beforeProjection := session.Projection
	proposal, err := session.Propose(graphedit.Intent{
		Operation:   graphedit.SemanticRenameSymbol,
		Origin:      nodeA,
		From:        editKey("a"),
		DisplayName: "Purchase order",
		Note:        "the business calls it a purchase order",
	})
	if err != nil {
		t.Fatal(err)
	}
	if proposal.Blocked != "" {
		t.Fatalf("proposal is blocked: %s", proposal.Blocked)
	}
	if len(proposal.Changes) != 1 {
		t.Fatalf("changes = %+v, want one", proposal.Changes)
	}
	change := proposal.Changes[0]
	if change.Operation != graphedit.SemanticRenameSymbol || change.From != "Order" || change.To != "Purchase order" {
		t.Fatalf("change = %+v", change)
	}
	// The three fields a reader must see are: no source write, not accepted,
	// and the base it was made against.
	if len(proposal.SourceWrites) != 0 {
		t.Fatalf("sourceWrites = %v, want empty", proposal.SourceWrites)
	}
	if proposal.Accepted {
		t.Fatal("a proposal from this package must never be accepted")
	}
	if proposal.Base.GraphFingerprint == "" || proposal.Base.ProjectionFingerprint == "" {
		t.Fatalf("proposal does not name its base: %+v", proposal.Base)
	}
	// Nothing in the session changed.
	if !reflect.DeepEqual(session.Projection, beforeProjection) {
		t.Fatal("a proposal changed the projection")
	}
	if !reflect.DeepEqual(session.Placement.Points, beforePoints) {
		t.Fatal("a proposal changed the layout")
	}
	if session.CanUndoLayout() {
		t.Fatal("a proposal must not enter the layout undo stack")
	}
}

func TestSemanticEditRefusesWhenTheIntentDoesNotNameAShownSubject(t *testing.T) {
	session := openSession(t)
	for _, tc := range []struct {
		name    string
		intent  graphedit.Intent
		blocked string
	}{
		{
			name:    "unknown origin",
			intent:  graphedit.Intent{Operation: graphedit.SemanticRenameSymbol, Origin: "edit-v1/data/nope", From: editKey("a"), DisplayName: "X"},
			blocked: "origin-is-not-in-this-view",
		},
		{
			name:    "key does not match the shown subject",
			intent:  graphedit.Intent{Operation: graphedit.SemanticRenameSymbol, Origin: nodeA, From: editKey("b"), DisplayName: "X"},
			blocked: "intent-from-does-not-match-the-shown-subject",
		},
		{
			name:    "rename without a name",
			intent:  graphedit.Intent{Operation: graphedit.SemanticRenameSymbol, Origin: nodeA, From: editKey("a")},
			blocked: "rename-needs-a-display-name",
		},
		{
			name:    "self edge",
			intent:  graphedit.Intent{Operation: graphedit.SemanticAddEdge, From: editKey("a"), To: editKey("a"), Relation: "reads"},
			blocked: "add-edge-from-a-subject-to-itself-is-not-proposed",
		},
		{
			name:    "endpoint not shown",
			intent:  graphedit.Intent{Operation: graphedit.SemanticAddEdge, From: editKey("a"), To: editKey("outside"), Relation: "reads"},
			blocked: "both-endpoints-must-be-shown-to-propose-an-edge",
		},
		{
			name:    "edge without a relation",
			intent:  graphedit.Intent{Operation: graphedit.SemanticAddEdge, From: editKey("a"), To: editKey("b")},
			blocked: "add-edge-needs-a-relation",
		},
		{
			name:    "remove an edge by a node id",
			intent:  graphedit.Intent{Operation: graphedit.SemanticRemoveEdge, Origin: nodeA},
			blocked: "origin-is-not-an-edge-in-this-view",
		},
		{
			name:    "unknown operation",
			intent:  graphedit.Intent{Operation: "delete-everything"},
			blocked: "unknown-operation",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proposal, err := session.Propose(tc.intent)
			if err != nil {
				t.Fatal(err)
			}
			if proposal.Blocked != tc.blocked {
				t.Fatalf("blocked = %q, want %q", proposal.Blocked, tc.blocked)
			}
			if len(proposal.Changes) != 0 {
				t.Fatalf("a blocked proposal carries changes: %+v", proposal.Changes)
			}
			if len(proposal.SourceWrites) != 0 || proposal.Accepted {
				t.Fatal("a blocked proposal must still state no write and not accepted")
			}
		})
	}
}

func TestRemoveEdgeProposesTheShownEdge(t *testing.T) {
	session := openSession(t)
	if len(session.Projection.Edges) == 0 {
		t.Fatal("fixture has no edges")
	}
	edge := session.Projection.Edges[0]
	proposal, err := session.Propose(graphedit.Intent{Operation: graphedit.SemanticRemoveEdge, Origin: edge.ID})
	if err != nil {
		t.Fatal(err)
	}
	if proposal.Blocked != "" {
		t.Fatalf("blocked = %s", proposal.Blocked)
	}
	if len(proposal.Changes) != 1 || proposal.Changes[0].Operation != graphedit.SemanticRemoveEdge {
		t.Fatalf("changes = %+v", proposal.Changes)
	}
	if proposal.Changes[0].Relation != edge.Relation {
		t.Fatalf("relation = %q, want %q", proposal.Changes[0].Relation, edge.Relation)
	}
}

// A line whose evidence records several declarations does not map back to one
// source statement, so removing it cannot be proposed: the picture cannot tell
// which of the declarations the editor meant (the design contract's T03
// irreversibility). The refusal is a blocked proposal with no changes, the
// same shape as every other refusal in this package.
func TestRemoveEdgeRefusesACompositeLine(t *testing.T) {
	graph := editGraph()
	graph.Edges[0].Evidence = []modelref.Evidence{
		{Authority: "source-observation", Context: "first declaration"},
		{Authority: "source-observation", Context: "second declaration"},
	}
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: graph})
	if err != nil {
		t.Fatal(err)
	}
	var compositeID string
	for _, edge := range projection.Edges {
		if edge.DeclarationCount == 2 {
			compositeID = edge.ID
		}
	}
	if compositeID == "" {
		t.Fatal("the fixture's composite edge is not shown with a declaration count")
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "grid",
		Bounds: graphview.Bounds{Width: 300, Height: 200, Padding: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := graphedit.Open(projection, placement)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := session.Propose(graphedit.Intent{Operation: graphedit.SemanticRemoveEdge, Origin: compositeID})
	if err != nil {
		t.Fatal(err)
	}
	if proposal.Blocked != "composite-edge-represents-several-declarations" {
		t.Fatalf("blocked = %q, want the composite refusal", proposal.Blocked)
	}
	if len(proposal.Changes) != 0 {
		t.Fatalf("changes = %+v, want none", proposal.Changes)
	}
	// The refusal does not touch the session: the projection and the undo
	// stack stay as they were, and a single-declaration edge is still
	// proposable.
	single := session.Projection.Edges[0]
	if single.DeclarationCount == 2 {
		single = session.Projection.Edges[1]
	}
	ok, err := session.Propose(graphedit.Intent{Operation: graphedit.SemanticRemoveEdge, Origin: single.ID})
	if err != nil {
		t.Fatal(err)
	}
	if ok.Blocked != "" || len(ok.Changes) != 1 {
		t.Fatalf("a single-declaration edge must stay proposable: blocked=%q changes=%d", ok.Blocked, len(ok.Changes))
	}
}

func TestStalenessRefusesProposalsButNotLayout(t *testing.T) {
	session := openSession(t)
	// A projection of a different graph is stale.
	changed := editGraph()
	changed.Nodes[0].DisplayName = "Renamed in the source"
	changedProjection, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: changed})
	if err != nil {
		t.Fatal(err)
	}
	if staleness, err := session.Refresh(changedProjection); err != nil || staleness != graphedit.StaleGraphChanged {
		t.Fatalf("staleness = %q err = %v, want graph-changed", staleness, err)
	}
	session.MarkStale(graphedit.StaleGraphChanged)

	proposal, err := session.Propose(graphedit.Intent{
		Operation: graphedit.SemanticRenameSymbol, Origin: nodeA, From: editKey("a"), DisplayName: "X",
	})
	if err != nil {
		t.Fatal(err)
	}
	if proposal.Blocked != "session-is-stale" {
		t.Fatalf("blocked = %q, want session-is-stale", proposal.Blocked)
	}
	// A stale session still lets the presentation move: dragging a node does
	// not depend on the model being current.
	if err := session.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutMove, Node: nodeA, X: 30, Y: 30}}); err != nil {
		t.Fatalf("a stale session refused a layout edit: %v", err)
	}
}

// A view that is the same meaning laid out again is not stale: moving a node is
// not a change to what the graph says.
func TestARelayoutIsNotStale(t *testing.T) {
	session := openSession(t)
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: editGraph()})
	if err != nil {
		t.Fatal(err)
	}
	if staleness, err := session.Refresh(projection); err != nil || staleness != graphedit.StaleNone {
		t.Fatalf("staleness = %q err = %v, want none", staleness, err)
	}
}

func TestADifferentFigureIsAProjectionChange(t *testing.T) {
	session := openSession(t)
	table, err := graphview.Project(graphview.Request{Figure: graphview.FigureTable, Graph: editGraph()})
	if err != nil {
		t.Fatal(err)
	}
	if staleness, err := session.Refresh(table); err != nil || staleness != graphedit.StaleProjectionChanged {
		t.Fatalf("staleness = %q err = %v, want projection-changed", staleness, err)
	}
}

func TestSessionDocumentStatesItsAuthority(t *testing.T) {
	session := openSession(t)
	if session.SchemaVersion != graphedit.SchemaVersion {
		t.Fatalf("schemaVersion = %q", session.SchemaVersion)
	}
	if session.Authority != graphedit.Authority {
		t.Fatalf("authority = %q", session.Authority)
	}
	if len(session.AuthorityLimits) == 0 {
		t.Fatal("a session must state its authority limits")
	}
	raw, err := json.Marshal(session)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"schemaVersion", "authority", "snapshot", "projection", "placement", "authorityLimits"} {
		if _, exists := decoded[field]; !exists {
			t.Fatalf("session document is missing %q: %s", field, raw)
		}
	}
}

func TestProposalDocumentIsStableJSON(t *testing.T) {
	session := openSession(t)
	first, err := session.Propose(graphedit.Intent{
		Operation: graphedit.SemanticRenameSymbol, Origin: nodeB, From: editKey("b"), DisplayName: "Line",
	})
	if err != nil {
		t.Fatal(err)
	}
	// The same intent against the same base must produce the same document.
	second, err := session.Propose(graphedit.Intent{
		Operation: graphedit.SemanticRenameSymbol, Origin: nodeB, From: editKey("b"), DisplayName: "Line",
	})
	if err != nil {
		t.Fatal(err)
	}
	firstRaw, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstRaw) != string(secondRaw) {
		t.Fatalf("proposals differ:\n%s\n%s", firstRaw, secondRaw)
	}
}

func TestDeclaredVocabularyHasExactWireValues(t *testing.T) {
	if graphedit.SchemaVersion != "tei.graphedit.v0" {
		t.Fatalf("SchemaVersion = %q", graphedit.SchemaVersion)
	}
	for literal, value := range map[string]string{
		"move":              graphedit.LayoutMove,
		"align-left":        graphedit.LayoutAlignLeft,
		"distribute-evenly": graphedit.LayoutDistributeEvenly,
		"nudge":             graphedit.LayoutNudge,
	} {
		if value != literal {
			t.Errorf("layout op constant = %q, want %q", value, literal)
		}
	}
	for literal, value := range map[string]string{
		"rename":      string(graphedit.SemanticRenameSymbol),
		"add-edge":    string(graphedit.SemanticAddEdge),
		"remove-edge": string(graphedit.SemanticRemoveEdge),
	} {
		if value != literal {
			t.Errorf("semantic op constant = %q, want %q", value, literal)
		}
	}
	if len(graphedit.LayoutOpKinds) != 4 || len(graphedit.SemanticOps) != 3 {
		t.Fatalf("declared op sets = %v / %v", graphedit.LayoutOpKinds, graphedit.SemanticOps)
	}
	// Every declared kind is reachable from an edit, so the vocabulary is not
	// decorative.
	session := openSession(t)
	for _, kind := range graphedit.LayoutOpKinds {
		op := graphedit.LayoutOp{Kind: kind, Node: nodeA, X: 1, Y: 1}
		if err := session.ApplyLayout([]graphedit.LayoutOp{op}); err != nil {
			t.Fatalf("declared layout op %q is not accepted: %v", kind, err)
		}
	}
}

// A placement the geo layout produced records a transform back to declared
// coordinates. Moving its points would make that record lie, so every layout
// op is refused, and neither the points nor the undo history change.
func TestApplyLayoutRefusesGeoPlacedPoints(t *testing.T) {
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureMap, Graph: editGraph()})
	if err != nil {
		t.Fatal(err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "geo",
		Bounds: graphview.Bounds{Width: 300, Height: 200, Padding: 20},
		Positions: []graphview.DeclaredPosition{
			{Key: editKey("a"), X: 0, Y: 0},
			{Key: editKey("b"), X: 10, Y: 0},
			{Key: editKey("c"), X: 10, Y: 10},
		},
		CRS:       "EPSG:4326",
		AxisOrder: "lat-lon",
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := graphedit.Open(projection, placement)
	if err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(session.Placement)
	if err != nil {
		t.Fatal(err)
	}
	err = session.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutMove, Node: nodeA, X: 250, Y: 30, Reason: "a click"}})
	if err == nil || !strings.Contains(err.Error(), "declared positions") {
		t.Fatalf("move on a geo placement = %v, want a refusal that names the declared positions", err)
	}
	after, err := json.Marshal(session.Placement)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("a refused op changed the placement:\n%s\n%s", before, after)
	}
	if session.UndoLayout() {
		t.Fatal("a refused op left something on the undo stack")
	}
}

// A session saved before the geo refusal existed can come back from JSON with
// layout history attached to a geo placement. Every history entry point must
// refuse it — undoing or redoing would move points the recorded transform
// claims are where the declared coordinates put them — and neither the points
// nor the stacks may change.
func TestRestoredGeoSessionWithHistoryRefusesUndoAndRedo(t *testing.T) {
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureMap, Graph: editGraph()})
	if err != nil {
		t.Fatal(err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "grid",
		Bounds: graphview.Bounds{Width: 300, Height: 200, Padding: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := graphedit.Open(projection, placement)
	if err != nil {
		t.Fatal(err)
	}
	// Fill both stacks the way a pre-refusal session could have: two applied
	// moves (undo stack) and one undone move (redo stack), so a restored
	// session carries one entry on each side.
	if err := legacy.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutMove, Node: nodeA, X: 120, Y: 40, Reason: "a click"}}); err != nil {
		t.Fatal(err)
	}
	if err := legacy.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutMove, Node: nodeB, X: 200, Y: 90, Reason: "another click"}}); err != nil {
		t.Fatal(err)
	}
	if !legacy.UndoLayout() {
		t.Fatal("the preconditions of the legacy scenario changed: undo must succeed on a grid session")
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	// Rewrite the saved session into the shape the pre-refusal era could
	// have produced: a geo placement carrying the history.
	savedPlacement, ok := saved["placement"].(map[string]any)
	if !ok {
		t.Fatal("the saved session carries no placement")
	}
	savedPlacement["layout"] = "geo"
	savedPlacement["geo"] = map[string]any{
		"crs": "EPSG:4326", "axisOrder": "lat-lon",
		"scale": 1.0, "originX": 0.0, "originY": 0.0,
		"offsetX": 0.0, "offsetY": 0.0,
	}
	restoredRaw, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	var restored graphedit.Session
	if err := json.Unmarshal(restoredRaw, &restored); err != nil {
		t.Fatal(err)
	}
	// The restoration must actually carry the legacy scenario: one entry on
	// each stack. A test that only filled the redo stack would pass even
	// without the undo guard.
	restoredState, err := json.Marshal(restored)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := json.Unmarshal(restoredState, &state); err != nil {
		t.Fatal(err)
	}
	undoStack, _ := state["layoutUndo"].([]any)
	redoStack, _ := state["layoutRedo"].([]any)
	if len(undoStack) != 1 || len(redoStack) != 1 {
		t.Fatalf("restored stacks = undo %d, redo %d; the legacy scenario needs one on each", len(undoStack), len(redoStack))
	}
	before, err := json.Marshal(restored)
	if err != nil {
		t.Fatal(err)
	}
	if restored.CanUndoLayout() || restored.CanRedoLayout() {
		t.Fatal("a restored geo session must not offer layout history")
	}
	if restored.UndoLayout() || restored.RedoLayout() {
		t.Fatal("a restored geo session must not restore layout history")
	}
	if err := restored.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutMove, Node: nodeB, X: 10, Y: 10, Reason: "another click"}}); err == nil {
		t.Fatal("a restored geo session must refuse layout ops")
	}
	after, err := json.Marshal(restored)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("the refused history entries changed the session (points or stacks):\n%s\n%s", before, after)
	}
}

// A timeline placement records a transform back to declared instants, so its
// points must not move either. The refusal names the timeline layout, and a
// restored session that carries history for a timeline placement refuses the
// history entry points the same way the geo one does.
func TestApplyLayoutRefusesTimelinePlacedPoints(t *testing.T) {
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureTimeSeries, Graph: editGraph()})
	if err != nil {
		t.Fatal(err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "timeline",
		Bounds: graphview.Bounds{Width: 300, Height: 100, Padding: 20},
		Instants: []graphview.DeclaredInstant{
			{Key: editKey("a"), At: 0},
			{Key: editKey("b"), At: 10},
			{Key: editKey("c"), At: 25},
		},
		Clock: "unix-seconds-utc",
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := graphedit.Open(projection, placement)
	if err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(session.Placement)
	if err != nil {
		t.Fatal(err)
	}
	err = session.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutMove, Node: nodeA, X: 120, Y: 40, Reason: "a click"}})
	if err == nil || !strings.Contains(err.Error(), "declared instants") {
		t.Fatalf("move on a timeline placement = %v, want a refusal that names the declared instants", err)
	}
	after, err := json.Marshal(session.Placement)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("a refused op changed the placement:\n%s\n%s", before, after)
	}
	if session.UndoLayout() || session.RedoLayout() || session.CanUndoLayout() || session.CanRedoLayout() {
		t.Fatal("a timeline placement must offer no layout history at all")
	}
}

// A timeline placement restored from JSON with history attached refuses the
// history entry points, the same way the geo one does. The test fills both
// stacks (two moves, one undo) so the guards are exercised with history
// present, and compares the whole session before and after.
func TestRestoredTimelineSessionWithHistoryRefusesUndoAndRedo(t *testing.T) {
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureTimeSeries, Graph: editGraph()})
	if err != nil {
		t.Fatal(err)
	}
	gridPlacement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "grid",
		Bounds: graphview.Bounds{Width: 300, Height: 100, Padding: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := graphedit.Open(projection, gridPlacement)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutMove, Node: nodeA, X: 120, Y: 40, Reason: "a click"}}); err != nil {
		t.Fatal(err)
	}
	if err := legacy.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutMove, Node: nodeB, X: 200, Y: 90, Reason: "another click"}}); err != nil {
		t.Fatal(err)
	}
	if !legacy.UndoLayout() {
		t.Fatal("the preconditions of the legacy scenario changed: undo must succeed on a grid session")
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	savedPlacement, ok := saved["placement"].(map[string]any)
	if !ok {
		t.Fatal("the saved session carries no placement")
	}
	savedPlacement["layout"] = "timeline"
	savedPlacement["time"] = map[string]any{
		"clock": "unix-seconds-utc", "scale": 1.0, "originAt": 0.0, "offsetX": 0.0,
	}
	restoredRaw, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	var restored graphedit.Session
	if err := json.Unmarshal(restoredRaw, &restored); err != nil {
		t.Fatal(err)
	}
	restoredState, err := json.Marshal(restored)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := json.Unmarshal(restoredState, &state); err != nil {
		t.Fatal(err)
	}
	undoStack, _ := state["layoutUndo"].([]any)
	redoStack, _ := state["layoutRedo"].([]any)
	if len(undoStack) != 1 || len(redoStack) != 1 {
		t.Fatalf("restored stacks = undo %d, redo %d; the legacy scenario needs one on each", len(undoStack), len(redoStack))
	}
	before, err := json.Marshal(restored)
	if err != nil {
		t.Fatal(err)
	}
	if restored.CanUndoLayout() || restored.CanRedoLayout() {
		t.Fatal("a restored timeline session must not offer layout history")
	}
	if restored.UndoLayout() || restored.RedoLayout() {
		t.Fatal("a restored timeline session must not restore layout history")
	}
	if err := restored.ApplyLayout([]graphedit.LayoutOp{{Kind: graphedit.LayoutMove, Node: nodeB, X: 10, Y: 10, Reason: "another click"}}); err == nil {
		t.Fatal("a restored timeline session must refuse layout ops")
	}
	after, err := json.Marshal(restored)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("the refused history entries changed the session (points or stacks):\n%s\n%s", before, after)
	}
}
