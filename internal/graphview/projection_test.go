package graphview_test

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/subject"
)

// The fixture is read by hand below: three data nodes in a chain with one extra
// cross edge, plus an edge to an undeclared node.
//
//	a --reads--> b --reads--> c
//	a --writes-> c
//	a --reads--> missing (unresolvable)
func viewKey(id string) modelref.Key {
	return modelref.Key{Scope: "view-v1", Subject: subject.Subject{Kind: "data", ID: id}}
}

func viewRef(id string) modelref.Ref {
	return modelref.Ref{Scope: "view-v1", Subject: subject.Subject{Kind: "data", ID: id}}
}

func viewGraph() modelref.Graph {
	return modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes: []modelref.Node{
			{Key: viewKey("a"), DisplayName: "Order"},
			{Key: viewKey("b"), DisplayName: "Order line"},
			{Key: viewKey("c"), DisplayName: "Shipment"},
		},
		Edges: []modelref.Edge{
			{From: viewKey("a"), To: viewRef("b"), Relation: "reads"},
			{From: viewKey("b"), To: viewRef("c"), Relation: "reads"},
			{From: viewKey("a"), To: viewRef("c"), Relation: "writes"},
			{From: viewKey("a"), To: viewRef("missing"), Relation: "reads"},
		},
	}
}

func surfaceIDs(nodes []graphview.Node) []string {
	out := make([]string, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, node.Key.Subject.ID)
	}
	return out
}

func lossCodes(projection graphview.Projection) []graphview.LossCode {
	out := make([]graphview.LossCode, 0, len(projection.Losses))
	for _, loss := range projection.Losses {
		out = append(out, loss.Code)
	}
	return out
}

// A composed graph can carry one line whose evidence records several
// declarations. The projection surfaces that count so a consumer can see the
// line is a composite before anyone edits it.
func TestProjectionCarriesTheDeclarationCountOfACompositeLine(t *testing.T) {
	graph := modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes: []modelref.Node{
			{Key: viewKey("a")},
			{Key: viewKey("b")},
			{Key: viewKey("c")},
		},
		Edges: []modelref.Edge{
			{From: viewKey("a"), To: viewRef("b"), Relation: "reads", Evidence: []modelref.Evidence{
				{Authority: "source-observation", Context: "first declaration"},
				{Authority: "source-observation", Context: "second declaration"},
			}},
			{From: viewKey("b"), To: viewRef("c"), Relation: "reads"},
		},
	}
	projected, err := graphview.Project(graphview.Request{Figure: graphview.FigureNetwork, Graph: graph})
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if len(projected.Edges) != 2 {
		t.Fatalf("edges = %d, want 2", len(projected.Edges))
	}
	// A line without evidence does not claim a count, and the composite line
	// names its two declarations. The count is not evidence itself: it says
	// how many entries the edge carried, and nothing about acceptance.
	for _, edge := range projected.Edges {
		switch edge.ID {
		case "edge-0":
			if edge.DeclarationCount != 2 {
				t.Fatalf("composite edge declarationCount = %d, want 2", edge.DeclarationCount)
			}
		default:
			if edge.DeclarationCount != 0 {
				t.Fatalf("plain edge %s declarationCount = %d, want 0", edge.ID, edge.DeclarationCount)
			}
		}
	}
}

func TestProjectionKeepsQualifiedKeysAndDerivesSurfaceIDs(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureNetwork, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(surfaceIDs(projection.Nodes), want) {
		t.Fatalf("nodes = %v, want %v", surfaceIDs(projection.Nodes), want)
	}
	// The surface ID is not the subject ID: a consumer must resolve it back.
	node, found := projection.NodeByID("view-v1/data/a")
	if !found {
		t.Fatalf("surface id not found; nodes = %+v", projection.Nodes)
	}
	if node.Key != viewKey("a") {
		t.Fatalf("key = %+v, want %+v", node.Key, viewKey("a"))
	}
	if got, ok := graphview.KeyOf(projection, node.ID); !ok || got != viewKey("a") {
		t.Fatalf("KeyOf = %+v %v", got, ok)
	}
	if _, found := projection.NodeByID("a"); found {
		t.Fatal("the subject ID must not be usable as a surface ID")
	}
}

func TestProjectionReportsTheUnresolvableEdge(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureNetwork, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.SkippedEdges) != 1 {
		t.Fatalf("skipped = %+v, want one", projection.SkippedEdges)
	}
	if got := projection.SkippedEdges[0].Issue; got != modelref.EdgeIssueMissingReference {
		t.Fatalf("issue = %q, want %q", got, modelref.EdgeIssueMissingReference)
	}
	// The drawn edges are the three declared between shown nodes.
	if len(projection.Edges) != 3 {
		t.Fatalf("edges = %d, want 3", len(projection.Edges))
	}
}

// The flow figure draws one direction per pair: branching and merging stay,
// the edge that runs against a shown direction is a back-edge loss.
func TestFlowFigureKeepsBranchesAndNamesBackEdges(t *testing.T) {
	graph := modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes: []modelref.Node{
			{Key: viewKey("a")},
			{Key: viewKey("b")},
			{Key: viewKey("c")},
		},
		Edges: []modelref.Edge{
			// A branch out of a and a merge into c are drawn.
			{From: viewKey("a"), To: viewRef("b"), Relation: "sends"},
			{From: viewKey("a"), To: viewRef("c"), Relation: "sends"},
			{From: viewKey("b"), To: viewRef("c"), Relation: "sends"},
			// b -> a runs against the shown a -> b; it is named, not drawn.
			{From: viewKey("b"), To: viewRef("a"), Relation: "returns"},
		},
	}
	projection, err := graphview.Project(projectviewRequest(graphview.FigureFlow, graph))
	if err != nil {
		t.Fatal(err)
	}
	// Three of the four declared edges share the flow's direction.
	if len(projection.Edges) != 3 {
		t.Fatalf("edges = %d, want 3", len(projection.Edges))
	}
	counts := graphview.LossCounts(projection)
	if counts[graphview.LossBackEdge] != 1 {
		t.Fatalf("losses = %v, want exactly one back-edge", graphview.LossSummary(projection))
	}
}

// The state figure draws a statechart: transitions labeled by their event,
// self-transitions drawn, several different events between the same pair drawn
// separately. What it refuses is an arc that names no event.
func TestStateFigureDrawsTransitionsAndNamesEventlessArcs(t *testing.T) {
	graph := modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes: []modelref.Node{
			{Key: viewKey("a")},
			{Key: viewKey("b")},
		},
		Edges: []modelref.Edge{
			// Two different events between the same pair are two transitions.
			{From: viewKey("a"), To: viewRef("b"), Relation: "submit"},
			{From: viewKey("a"), To: viewRef("b"), Relation: "cancel"},
			// A self-transition is legitimate in a statechart.
			{From: viewKey("b"), To: viewRef("b"), Relation: "retry"},
			// An arc with no event is not a transition anyone can fire.
			{From: viewKey("b"), To: viewRef("a"), Relation: ""},
		},
	}
	projection, err := graphview.Project(projectviewRequest(graphview.FigureState, graph))
	if err != nil {
		t.Fatal(err)
	}
	// Three transitions are drawn; the eventless arc is named.
	if len(projection.Edges) != 3 {
		t.Fatalf("edges = %d, want 3", len(projection.Edges))
	}
	counts := graphview.LossCounts(projection)
	if counts[graphview.LossTransitionWithoutEvent] != 1 {
		t.Fatalf("losses = %v, want exactly one transition-without-event", graphview.LossSummary(projection))
	}
	// Self-transitions and parallel different-event transitions are drawn.
	// Surface IDs end in the subject ID, so the last path segment names the
	// state the edge touches.
	seenSelf, seenSubmit, seenCancel := false, 0, 0
	for _, edge := range projection.Edges {
		fromState := edge.From[strings.LastIndex(edge.From, "/")+1:]
		toState := edge.To[strings.LastIndex(edge.To, "/")+1:]
		if fromState == toState && edge.Relation == "retry" {
			seenSelf = true
		}
		if fromState == "a" && toState == "b" {
			switch edge.Relation {
			case "submit":
				seenSubmit++
			case "cancel":
				seenCancel++
			}
		}
	}
	if !seenSelf {
		t.Fatal("the self-transition is not drawn")
	}
	if seenSubmit != 1 || seenCancel != 1 {
		t.Fatalf("parallel different-event transitions drawn = submit %d, cancel %d, want 1 each", seenSubmit, seenCancel)
	}
}

func TestTableFigureReportsEveryEdgeAsALoss(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureTable, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.Edges) != 0 {
		t.Fatalf("a table figure drew %d edges", len(projection.Edges))
	}
	counts := graphview.LossCounts(projection)
	if counts[graphview.LossEdgeNotDrawable] != 3 {
		t.Fatalf("losses = %v, want three edge-not-drawable", graphview.LossSummary(projection))
	}
	// The loss must not read as "these nodes have no relations": the skipped
	// edge stays separate from the figure losses.
	if len(projection.SkippedEdges) != 1 {
		t.Fatalf("skipped = %+v", projection.SkippedEdges)
	}
}

func TestHierarchyReportsASecondParent(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureHierarchy, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	// c has two incoming edges (b reads c, a writes c). The hierarchy can show
	// one parent, so the second is a loss, not a silently dropped edge.
	if got := graphview.LossCounts(projection)[graphview.LossSecondParent]; got != 1 {
		t.Fatalf("second-parent losses = %d, want 1: %v", got, graphview.LossSummary(projection))
	}
	if len(projection.Edges) != 2 {
		t.Fatalf("edges = %d, want 2", len(projection.Edges))
	}
}

func TestMatrixShowsOneRelationAndNamesTheOther(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureMatrix, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	// reads has two drawable edges, writes one, so the matrix shows reads.
	relations := map[string]bool{}
	for _, edge := range projection.Edges {
		relations[edge.Relation] = true
	}
	if !relations["reads"] || relations["writes"] {
		t.Fatalf("matrix relations = %v, want only reads", relations)
	}
	if got := graphview.LossCounts(projection)[graphview.LossRelationNotInMatrix]; got != 1 {
		t.Fatalf("relation-not-in-matrix = %d, want 1: %v", got, graphview.LossSummary(projection))
	}
}

func TestProjectionRejectsASecondSelector(t *testing.T) {
	request := projectviewRequest(graphview.FigureNetwork, viewGraph())
	request.Roots = []modelref.Key{viewKey("a")}
	request.Keys = []modelref.Key{viewKey("b")}
	if _, err := graphview.Project(request); err == nil {
		t.Fatal("roots and keys together must be rejected")
	}
}

func TestProjectionRejectsAnUnknownFigure(t *testing.T) {
	request := projectviewRequest(graphview.Figure("spiral"), viewGraph())
	if _, err := graphview.Project(request); err == nil {
		t.Fatal("unknown figure must be rejected")
	}
}

func TestProjectionFromRootsNamesTheSelection(t *testing.T) {
	request := projectviewRequest(graphview.FigureNetwork, viewGraph())
	request.Roots = []modelref.Key{viewKey("a")}
	request.Direction = "outgoing"
	request.Depth = 1
	projection, err := graphview.Project(request)
	if err != nil {
		t.Fatal(err)
	}
	// One hop from a: b and c (a reads b, a writes c).
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(surfaceIDs(projection.Nodes), want) {
		t.Fatalf("nodes = %v, want %v", surfaceIDs(projection.Nodes), want)
	}
	if len(projection.Roots) != 1 || projection.Roots[0] != viewKey("a") {
		t.Fatalf("roots = %+v, want the requested root", projection.Roots)
	}
}

func TestProjectionNodeLimitReportsTruncation(t *testing.T) {
	request := projectviewRequest(graphview.FigureNetwork, viewGraph())
	request.NodeLimit = 2
	projection, err := graphview.Project(request)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b"}; !reflect.DeepEqual(surfaceIDs(projection.Nodes), want) {
		t.Fatalf("nodes = %v, want the first two in key order", surfaceIDs(projection.Nodes))
	}
	if graphview.LossCounts(projection)[graphview.LossTruncated] != 1 {
		t.Fatalf("losses = %v, want one truncated", graphview.LossSummary(projection))
	}
	// c is no longer shown, so every edge that touched it is a figure loss.
	if graphview.LossCounts(projection)[graphview.LossEdgeNotDrawable] == 0 {
		t.Fatalf("losses = %v, want the dropped edges named", graphview.LossSummary(projection))
	}
}

func TestShortenedLabelKeepsTheFullText(t *testing.T) {
	graph := viewGraph()
	graph.Nodes[0].DisplayName = "Order with a very long display name"
	request := projectviewRequest(graphview.FigureNetwork, graph)
	request.MaxLabels = 8
	projection, err := graphview.Project(request)
	if err != nil {
		t.Fatal(err)
	}
	node, _ := projection.NodeByID("view-v1/data/a")
	if !node.LabelCut || node.LabelFull != "Order with a very long display name" {
		t.Fatalf("node = %+v, want a cut label with the full text", node)
	}
	if len(node.Label) > 8 {
		t.Fatalf("label %q is longer than the limit", node.Label)
	}
	// The subject identity is not shortened with the label.
	if node.Key != viewKey("a") {
		t.Fatalf("key changed with the label: %+v", node.Key)
	}
}

func TestProjectionIsDeterministicAndJSONStable(t *testing.T) {
	request := projectviewRequest(graphview.FigureNetwork, viewGraph())
	first, err := graphview.Project(request)
	if err != nil {
		t.Fatal(err)
	}
	// The input order must not decide the output order.
	shuffled := viewGraph()
	sort.SliceStable(shuffled.Nodes, func(i, j int) bool { return shuffled.Nodes[i].Key.Subject.ID > shuffled.Nodes[j].Key.Subject.ID })
	sort.SliceStable(shuffled.Edges, func(i, j int) bool { return shuffled.Edges[i].Relation > shuffled.Edges[j].Relation })
	second, err := graphview.Project(projectviewRequest(graphview.FigureNetwork, shuffled))
	if err != nil {
		t.Fatal(err)
	}
	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatalf("projection is not order-independent:\n%s\n%s", firstJSON, secondJSON)
	}
	if first.GraphFingerprint != second.GraphFingerprint {
		t.Fatal("graph fingerprint changed with declaration order")
	}
}

// The central separation property: a layout may move nodes but may not change
// what the view says.
func TestEveryLayoutKeepsTheProjectionUnchanged(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureNetwork, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	bounds := graphview.Bounds{Width: 600, Height: 400, Padding: 40}
	for _, layout := range graphview.Layouts {
		t.Run(layout, func(t *testing.T) {
			request := graphview.LayoutRequest{Projection: projection, Layout: layout, Bounds: bounds}
			if layout == "geo" {
				// The geo layout refuses undeclared spatial meaning, so the
				// shared property is exercised with the declaration it
				// requires. a(0,0) b(10,0) c(10,10) into the 520x320 interior
				// fits at scale 32, offset (140, 40) — inside the bounds.
				request.Positions = []graphview.DeclaredPosition{
					{Key: viewKey("a"), X: 0, Y: 0},
					{Key: viewKey("b"), X: 10, Y: 0},
					{Key: viewKey("c"), X: 10, Y: 10},
				}
				request.CRS = "EPSG:4326"
				request.AxisOrder = "lat-lon"
			}
			if layout == "timeline" {
				// The timeline layout refuses an undeclared clock, so the
				// shared property is exercised with the declaration it
				// requires. a(0) b(10) c(25) into the 520-wide interior fits
				// at scale 20.8 — inside the bounds.
				request.Instants = []graphview.DeclaredInstant{
					{Key: viewKey("a"), At: 0},
					{Key: viewKey("b"), At: 10},
					{Key: viewKey("c"), At: 25},
				}
				request.Clock = "unix-seconds-utc"
			}
			placement, err := graphview.Lay(request)
			if err != nil {
				t.Fatal(err)
			}
			// Compare what the view says, not the Go value: a layout copies the
			// projection's slices, so a nil field and an empty one are the same
			// view. EqualProjection is the same comparison the edit session
			// uses to decide staleness.
			if !graphview.EqualProjection(placement.Projection, projection) {
				t.Fatal("the layout changed the projection")
			}
			if len(placement.Points) != len(projection.Nodes) {
				t.Fatalf("points = %d, nodes = %d", len(placement.Points), len(projection.Nodes))
			}
			if unplaced := placement.UnplacedNodes(); len(unplaced) != 0 {
				t.Fatalf("unplaced = %v", unplaced)
			}
			seen := map[string]bool{}
			for _, point := range placement.Points {
				if seen[point.ID] {
					t.Fatalf("duplicate point for %s", point.ID)
				}
				seen[point.ID] = true
				if point.X < 0 || point.X > bounds.Width || point.Y < 0 || point.Y > bounds.Height {
					t.Fatalf("point outside bounds: %+v", point)
				}
			}
		})
	}
}

func TestSameProjectionAndBoundsProduceTheSamePoints(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureNetwork, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	request := graphview.LayoutRequest{
		Projection: projection, Layout: "layered",
		Bounds: graphview.Bounds{Width: 500, Height: 300, Padding: 20},
	}
	first, err := graphview.Lay(request)
	if err != nil {
		t.Fatal(err)
	}
	second, err := graphview.Lay(request)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Points, second.Points) {
		t.Fatalf("layout is not deterministic: %v != %v", first.Points, second.Points)
	}
}

func TestLayeredLayoutPutsADependentBelowItsParent(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureHierarchy, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "layered",
		Bounds: graphview.Bounds{Width: 400, Height: 300, Padding: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := placement.PointFor("view-v1/data/a")
	b, _ := placement.PointFor("view-v1/data/b")
	c, _ := placement.PointFor("view-v1/data/c")
	// The hierarchy keeps the first incoming edge in canonical order for c,
	// which is a writes c (a sorts before b), so both b and c sit one layer
	// below a. The property under test is only that a dependent never sits
	// above its shown parent.
	if !(a.Y < b.Y && a.Y < c.Y) {
		t.Fatalf("layers are not top-down: a=%v b=%v c=%v", a, b, c)
	}
}

func TestLayoutRejectsImpossibleBounds(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureNetwork, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	for _, bounds := range []graphview.Bounds{
		{Width: 0, Height: 100},
		{Width: 100, Height: -1},
		{Width: 100, Height: 100, Padding: 50},
		{Width: 100, Height: 100, Padding: -1},
	} {
		if _, err := graphview.Lay(graphview.LayoutRequest{Projection: projection, Layout: "grid", Bounds: bounds}); err == nil {
			t.Fatalf("bounds %+v were accepted", bounds)
		}
	}
}

func TestLayoutReportsAFigureModeMismatch(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureHierarchy, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	// A hierarchy drawn by a grid is produced, but the pair is named as a loss.
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "grid",
		Bounds: graphview.Bounds{Width: 300, Height: 200, Padding: 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, loss := range placement.Losses {
		if loss.At == "layout" && loss.Code == graphview.LossEdgeNotDrawable {
			found = true
		}
	}
	if !found {
		t.Fatalf("a hierarchy/grid pair must be reported: %+v", placement.Losses)
	}
}

func TestRendererInputMatchesTheReferenceShape(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureNetwork, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "grid",
		Bounds: graphview.Bounds{Width: 400, Height: 300, Padding: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	input, err := graphview.RendererInput(placement)
	if err != nil {
		t.Fatal(err)
	}
	// The reference renderer requires positive width and height and every edge
	// endpoint to be a node that it was given.
	if input.Width <= 0 || input.Height <= 0 {
		t.Fatalf("size = %vx%v", input.Width, input.Height)
	}
	ids := map[string]bool{}
	for _, node := range input.Nodes {
		ids[node.ID] = true
	}
	for _, edge := range input.Edges {
		if !ids[edge.Source] || !ids[edge.Target] {
			t.Fatalf("dangling edge %+v", edge)
		}
		if edge.Source == edge.Target {
			t.Fatalf("the reference renderer refuses a self edge: %+v", edge)
		}
	}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"width", "height", "nodes", "edges"} {
		if _, exists := decoded[field]; !exists {
			t.Fatalf("renderer input is missing %q: %s", field, raw)
		}
	}
}

func TestRendererInputRefusesAnUnplacedEndpoint(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureNetwork, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection, Layout: "grid",
		Bounds: graphview.Bounds{Width: 300, Height: 200, Padding: 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	placement.Points = placement.Points[:1]
	if _, err := graphview.RendererInput(placement); err == nil {
		t.Fatal("an edge with an unplaced endpoint must be refused")
	}
}

func TestProjectionAuthorityLimitsAreStated(t *testing.T) {
	projection, err := graphview.Project(projectviewRequest(graphview.FigureNetwork, viewGraph()))
	if err != nil {
		t.Fatal(err)
	}
	if projection.Authority != "candidate-read-only" {
		t.Fatalf("authority = %q", projection.Authority)
	}
	if len(projection.AuthorityLimits) == 0 {
		t.Fatal("a view must state its authority limits")
	}
	if projection.SchemaVersion != graphview.SchemaVersion {
		t.Fatalf("schemaVersion = %q", projection.SchemaVersion)
	}
}

func TestProjectionRejectsAnAmbiguousSubject(t *testing.T) {
	graph := viewGraph()
	graph.Nodes = append(graph.Nodes, modelref.Node{Key: viewKey("a")})
	// Selecting the ambiguous subject must say so rather than pick one.
	request := projectviewRequest(graphview.FigureNetwork, graph)
	request.Roots = []modelref.Key{viewKey("a")}
	request.Direction = "both"
	request.Depth = 1
	if _, err := graphview.Project(request); err == nil {
		t.Fatal("an ambiguous root must be rejected")
	}
}

func projectviewRequest(figure graphview.Figure, graph modelref.Graph) graphview.Request {
	return graphview.Request{Figure: figure, Graph: graph}
}
