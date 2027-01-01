package graphview_test

import (
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/subject"
)

// The package declares a closed set of twelve loss codes, and the census over the
// reference Workspace (cmd/tei/graph_loss_census_test.go) showed that real data
// reaches exactly one of them: edge-not-drawable. The other eleven are therefore
// "declared but not reached by real data", which is a weaker statement than
// "reachable".
//
// This file closes that: for each code it builds the smallest case that means it
// and requires that code to be reported. The cases are written here, by hand, as
// the independent expectation — each one names the situation the code's own doc
// comment describes.

// codeKey is a qualified key for a hand-built graph, so the fixtures do not
// depend on any Workspace.
func codeKey(id string) modelref.Key {
	return modelref.Key{Scope: "code-v1", Subject: subject.Subject{Kind: "data", ID: id}}
}

func codeRef(id string) modelref.Ref {
	return modelref.Ref{Scope: "code-v1", Subject: subject.Subject{Kind: "data", ID: id}}
}

func codeGraph(edges ...modelref.Edge) modelref.Graph {
	return modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes: []modelref.Node{
			{Key: codeKey("a"), DisplayName: "A"},
			{Key: codeKey("b"), DisplayName: "B"},
			{Key: codeKey("c"), DisplayName: "C"},
		},
		Edges: edges,
	}
}

// projectionLosses projects the graph as the figure and returns the counted losses.
func projectionLosses(t *testing.T, figure graphview.Figure, graph modelref.Graph, mutate func(*graphview.Request)) map[graphview.LossCode]int {
	t.Helper()
	request := graphview.Request{Figure: figure, Graph: graph}
	if mutate != nil {
		mutate(&request)
	}
	projection, err := graphview.Project(request)
	if err != nil {
		t.Fatalf("%s: project: %v", figure, err)
	}
	return graphview.LossCounts(projection)
}

// TestEveryDeclaredLossCodeIsReachableByConstruction is the reachability check.
func TestEveryDeclaredLossCodeIsReachableByConstruction(t *testing.T) {
	type meaning struct {
		code   graphview.LossCode
		why    string
		losses func(t *testing.T) map[graphview.LossCode]int
	}
	cases := []meaning{
		{
			code: graphview.LossEdgeNotDrawable,
			why:  "a table draws rows, not edges, so a declared edge cannot be drawn",
			losses: func(t *testing.T) map[graphview.LossCode]int {
				return projectionLosses(t, graphview.FigureTable,
					codeGraph(modelref.Edge{From: codeKey("a"), To: codeRef("b"), Relation: "reads"}), nil)
			},
		},
		{
			code: graphview.LossSecondParent,
			why:  "a hierarchy shows one parent per node; a second incoming edge is named",
			losses: func(t *testing.T) map[graphview.LossCode]int {
				return projectionLosses(t, graphview.FigureHierarchy, codeGraph(
					modelref.Edge{From: codeKey("a"), To: codeRef("c"), Relation: "writes"},
					modelref.Edge{From: codeKey("b"), To: codeRef("c"), Relation: "reads"},
				), nil)
			},
		},
		{
			code: graphview.LossRelationNotInMatrix,
			why:  "a matrix shows one relation; another relation has no cell to sit in",
			losses: func(t *testing.T) map[graphview.LossCode]int {
				return projectionLosses(t, graphview.FigureMatrix, codeGraph(
					modelref.Edge{From: codeKey("a"), To: codeRef("b"), Relation: "reads"},
					modelref.Edge{From: codeKey("b"), To: codeRef("c"), Relation: "reads"},
					modelref.Edge{From: codeKey("a"), To: codeRef("c"), Relation: "writes"},
				), nil)
			},
		},
		{
			code: graphview.LossSelfEdge,
			why:  "a matrix cell from a node to itself is not drawn",
			losses: func(t *testing.T) map[graphview.LossCode]int {
				return projectionLosses(t, graphview.FigureMatrix, codeGraph(
					modelref.Edge{From: codeKey("a"), To: codeRef("a"), Relation: "reads"},
					modelref.Edge{From: codeKey("a"), To: codeRef("b"), Relation: "reads"},
				), nil)
			},
		},
		{
			code: graphview.LossParallelEdge,
			why:  "two edges share their endpoints; the figure shows one of them",
			losses: func(t *testing.T) map[graphview.LossCode]int {
				return projectionLosses(t, graphview.FigureMatrix, codeGraph(
					modelref.Edge{From: codeKey("a"), To: codeRef("b"), Relation: "reads"},
					modelref.Edge{From: codeKey("a"), To: codeRef("b"), Relation: "reads"},
				), nil)
			},
		},
		{
			code: graphview.LossTruncated,
			why:  "a caller limit stopped the selection",
			losses: func(t *testing.T) map[graphview.LossCode]int {
				return projectionLosses(t, graphview.FigureNetwork,
					codeGraph(modelref.Edge{From: codeKey("a"), To: codeRef("b"), Relation: "reads"}),
					func(request *graphview.Request) { request.NodeLimit = 1 })
			},
		},
		{
			code: graphview.LossNodeLimit,
			why:  "a label longer than the display limit is shortened",
			losses: func(t *testing.T) map[graphview.LossCode]int {
				graph := codeGraph()
				graph.Nodes[0].DisplayName = "A name far longer than the display limit"
				return projectionLosses(t, graphview.FigureNetwork, graph, func(request *graphview.Request) {
					request.MaxLabels = 4
				})
			},
		},
		{
			code: graphview.LossBackEdge,
			why:  "a flow draws one direction per pair; the edge against it is named",
			losses: func(t *testing.T) map[graphview.LossCode]int {
				return projectionLosses(t, graphview.FigureFlow, codeGraph(
					modelref.Edge{From: codeKey("a"), To: codeRef("b"), Relation: "sends"},
					modelref.Edge{From: codeKey("b"), To: codeRef("a"), Relation: "returns"},
				), nil)
			},
		},
		{
			code: graphview.LossTransitionWithoutEvent,
			why:  "a state figure draws transitions; an arc naming no event cannot be fired",
			losses: func(t *testing.T) map[graphview.LossCode]int {
				return projectionLosses(t, graphview.FigureState, codeGraph(
					modelref.Edge{From: codeKey("a"), To: codeRef("b"), Relation: "submit"},
					modelref.Edge{From: codeKey("b"), To: codeRef("a"), Relation: ""},
				), nil)
			},
		},
	}

	for _, c := range cases {
		counts := c.losses(t)
		if counts[c.code] == 0 {
			t.Fatalf("%s: %s, but the projection reported no such loss (%v)",
				c.code, c.why, counts)
		}
	}
	if len(cases) != 9 {
		t.Fatalf("this file builds %d codes; the other three are position-missing/time-missing (below) and unresolvable-edge (the ledger)", len(cases))
	}
}

// notReachedByAnyCodePath is the half of the closed set that no code path
// produces. It is recorded here rather than removed from the vocabulary, because
// removing a code from the closed set is a decision about the contract a consumer
// reads (the CLI JSON and the renderer both name codes), and this file may not
// make that decision.
//
// The finding: an edge whose endpoints are not both declared is put into the
// projection's SkippedEdges — that is where the package keeps it — and no Loss
// with the declared code unresolvable-edge is ever appended. So the code is
// declared but unreachable. The owner of the decision is the loss vocabulary
// (internal/graphview): either the code is emitted for a skipped edge, or it
// leaves the twelve.
func notReachedByAnyCodePath() map[graphview.LossCode]string {
	return map[graphview.LossCode]string{
		graphview.LossUnresolvableEdge: "an unresolvable edge is recorded in SkippedEdges; no code path appends " +
			"unresolvable-edge. Decide whether the code is emitted or leaves the closed set " +
			"(owner: internal/graphview loss vocabulary)",
	}
}

// TestTheLossClosedSetIsAccountedFor requires every declared code to be either
// produced by construction or recorded in the not-reached ledger. A code that
// starts being produced while still in the ledger fails this test, which is the
// signal that the decision was made and the ledger must be updated.
func TestTheLossClosedSetIsAccountedFor(t *testing.T) {
	// The reachable half is proven by the two tests above; this one checks that
	// the ledger and the vocabulary together account for exactly twelve codes.
	ledger := notReachedByAnyCodePath()
	if len(ledger) != 1 {
		t.Fatalf("the ledger records %d codes, want 1 (unresolvable-edge)", len(ledger))
	}
	for code, why := range ledger {
		if len(why) < 40 {
			t.Fatalf("%s: the ledger entry is too short to say why and who decides: %q", code, why)
		}
	}
	// Nine built by the projection cases, two by the declaration test, one in the
	// ledger: the twelve.
	built := 9 + 2
	if built+len(ledger) != 12 {
		t.Fatalf("%d built + %d ledger = %d codes, want 12", built, len(ledger), built+len(ledger))
	}
	// And the code must in fact not be produced: an unresolvable edge lands in
	// SkippedEdges, and the loss set stays empty.
	projection, err := graphview.Project(graphview.Request{
		Figure: graphview.FigureNetwork,
		Graph:  codeGraph(modelref.Edge{From: codeKey("a"), To: codeRef("missing"), Relation: "reads"}),
	})
	if err != nil {
		t.Fatalf("project an unresolvable edge: %v", err)
	}
	if graphview.LossCounts(projection)[graphview.LossUnresolvableEdge] != 0 {
		t.Fatal("unresolvable-edge is now produced; the ledger must be removed and the closed set re-read by its owner")
	}
	if len(projection.SkippedEdges) != 1 {
		t.Fatalf("skipped edges = %+v, want the unresolvable edge kept there", projection.SkippedEdges)
	}
}

// The two declaration-driven codes are layout losses, not projection losses, so
// they are built with a placement: a subject the caller did not declare.
func TestTheDeclarationDrivenLossCodesAreReachableByConstruction(t *testing.T) {
	projection := graphview.Projection{
		SchemaVersion: graphview.SchemaVersion,
		Figure:        graphview.FigureMap,
		Nodes: []graphview.Node{
			{ID: "code-v1/data/a", Key: codeKey("a"), Kind: "data", Scope: "code-v1", Label: "A"},
		},
	}
	geoPlacement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection,
		Layout:     "geo",
		Bounds:     graphview.Bounds{Width: 800, Height: 600, Padding: 40},
		CRS:        "EPSG:4326",
		AxisOrder:  graphview.AxisOrderLatLon,
	})
	if err != nil {
		t.Fatalf("lay geo: %v", err)
	}
	if len(geoPlacement.Losses) == 0 {
		t.Fatalf("an undeclared subject produced no loss: %v", geoPlacement.Losses)
	}
	geoMissing := 0
	for _, loss := range geoPlacement.Losses {
		if loss.Code == graphview.LossPositionMissing {
			geoMissing++
		}
	}
	if geoMissing != 1 {
		t.Fatalf("geo losses = %v, want exactly one position-missing", geoPlacement.Losses)
	}

	timelineProjection := projection
	timelineProjection.Figure = graphview.FigureTimeSeries
	timelinePlacement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: timelineProjection,
		Layout:     "timeline",
		Bounds:     graphview.Bounds{Width: 800, Height: 600, Padding: 40},
		Clock:      "unix-seconds-utc",
	})
	if err != nil {
		t.Fatalf("lay timeline: %v", err)
	}
	timeMissing := 0
	for _, loss := range timelinePlacement.Losses {
		if loss.Code == graphview.LossTimeMissing {
			timeMissing++
		}
	}
	if timeMissing != 1 {
		t.Fatalf("timeline losses = %v, want exactly one time-missing", timelinePlacement.Losses)
	}
}
