package graphview_test

import (
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
)

// This test pins the declared vocabulary as exact strings. The values are what a
// consumer reads in JSON; renaming one silently changes a contract, and a test
// that only compared constants with themselves would pass after any change.
func TestDeclaredVocabularyHasExactWireValues(t *testing.T) {
	// The document shape a saved view states.
	if graphview.SchemaVersion != "tei.graphview.v0" {
		t.Fatalf("SchemaVersion = %q", graphview.SchemaVersion)
	}

	figures := map[graphview.Figure]string{
		graphview.FigureNetwork:    "network",
		graphview.FigureHierarchy:  "hierarchy",
		graphview.FigureMatrix:     "matrix",
		graphview.FigureTable:      "table",
		graphview.FigureSequence:   "sequence",
		graphview.FigureFlow:       "flow",
		graphview.FigureState:      "state",
		graphview.FigureMap:        "map",
		graphview.FigureTimeSeries: "time-series",
	}
	if len(figures) != 9 {
		t.Fatalf("figures = %d, want 9", len(figures))
	}
	for figure, want := range figures {
		if string(figure) != want {
			t.Errorf("figure %q = %q, want %q", want, figure, want)
		}
	}

	losses := map[graphview.LossCode]string{
		graphview.LossEdgeNotDrawable:        "edge-not-drawable",
		graphview.LossSecondParent:           "second-parent",
		graphview.LossRelationNotInMatrix:    "relation-not-in-matrix",
		graphview.LossSelfEdge:               "self-edge",
		graphview.LossParallelEdge:           "parallel-edge",
		graphview.LossUnresolvableEdge:       "unresolvable-edge",
		graphview.LossTruncated:              "truncated",
		graphview.LossNodeLimit:              "node-limit",
		graphview.LossBackEdge:               "back-edge",
		graphview.LossTransitionWithoutEvent: "transition-without-event",
		graphview.LossPositionMissing:        "position-missing",
		graphview.LossTimeMissing:            "time-missing",
	}
	if len(losses) != 12 {
		t.Fatalf("loss codes = %d, want 12", len(losses))
	}
	for code, want := range losses {
		if string(code) != want {
			t.Errorf("loss code %q = %q, want %q", want, code, want)
		}
	}

	// The two closed sets are advertised rather than enumerated by a caller.
	if len(graphview.Layouts) != 6 {
		t.Fatalf("layouts = %v, want 6", graphview.Layouts)
	}
	axisOrders := map[string]string{
		"lon-lat": graphview.AxisOrderLonLat,
		"lat-lon": graphview.AxisOrderLatLon,
	}
	if len(axisOrders) != 2 {
		t.Fatalf("axis orders = %v, want 2", graphview.AxisOrders)
	}
	for literal, value := range axisOrders {
		if value != literal {
			t.Errorf("axis order constant = %q, want %q", value, literal)
		}
	}
	if len(modelref.WalkDirections) != 3 {
		t.Fatalf("walk directions = %v, want the trace directions", modelref.WalkDirections)
	}
}

// The edge issue values must be the ones TraceRow.Issue already carries. A second
// spelling in this package would make a trace and a walk disagree about why an
// edge could not be followed.
func TestWalkIssuesMatchTheExistingTraceVocabulary(t *testing.T) {
	want := map[string]string{
		"invalid-reference":   modelref.EdgeIssueInvalidReference,
		"invalid-source":      modelref.EdgeIssueInvalidSource,
		"ambiguous-source":    modelref.EdgeIssueAmbiguousSource,
		"missing-reference":   modelref.EdgeIssueMissingReference,
		"ambiguous-reference": modelref.EdgeIssueAmbiguousRef,
		"wrong-kind":          modelref.EdgeIssueWrongKind,
		"version-mismatch":    modelref.EdgeIssueVersionMismatch,
	}
	for literal, value := range want {
		if value != literal {
			t.Errorf("issue constant = %q, want %q", value, literal)
		}
	}
}

// A self-loop and a parallel edge are the two cases the figures collapse. Both
// codes must be reachable from a real projection, or the vocabulary is decorative.
func TestSelfAndParallelLossesAreProduced(t *testing.T) {
	graph := viewGraph()
	graph.Edges = append(graph.Edges,
		modelref.Edge{From: viewKey("a"), To: viewRef("a"), Relation: "reads"},
		modelref.Edge{From: viewKey("a"), To: viewRef("b"), Relation: "reads"},
	)
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: graph})
	if err != nil {
		t.Fatal(err)
	}
	counts := graphview.LossCounts(projection)
	if counts[graphview.LossSelfEdge] != 1 {
		t.Errorf("self-edge losses = %d, want 1: %v", counts[graphview.LossSelfEdge], graphview.LossSummary(projection))
	}
	if counts[graphview.LossParallelEdge] != 1 {
		t.Errorf("parallel-edge losses = %d, want 1: %v", counts[graphview.LossParallelEdge], graphview.LossSummary(projection))
	}
	if !graphview.HasLoss(projection) {
		t.Error("HasLoss is false for a projection that dropped two edges")
	}
}

// LossNodeLimit covers two different limits: a shortened label and a layout that
// could not honour the requested spacing. Both are reported, neither is silent.
func TestNodeLimitLossIsProducedByLabelShortening(t *testing.T) {
	graph := viewGraph()
	graph.Nodes[0].DisplayName = "a very long name that will not fit"
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureTable, Graph: graph, MaxLabels: 10})
	if err != nil {
		t.Fatal(err)
	}
	if graphview.LossCounts(projection)[graphview.LossNodeLimit] != 1 {
		t.Fatalf("losses = %v, want one node-limit", graphview.LossSummary(projection))
	}
	if got := projection.String(); got == "" {
		t.Fatal("String() is empty")
	}
	if projection.FigureOf() != graphview.FigureTable {
		t.Fatalf("FigureOf = %q", projection.FigureOf())
	}
}
