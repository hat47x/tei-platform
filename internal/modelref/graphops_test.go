package modelref_test

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"

	"tei/internal/modelref"
	"tei/internal/subject"
)

// The expectations in this file were written from the fixture below by hand:
// each test states the answer the fixture declares, not a value copied from a
// run. The fixture is small enough to check by reading it.

func graphKey(kind, id string) modelref.Key {
	return modelref.Key{Scope: "ops-v1", Subject: subject.Subject{Kind: kind, ID: id}}
}

func graphRef(kind, id string) modelref.Ref {
	return modelref.Ref{Scope: "ops-v1", Subject: subject.Subject{Kind: kind, ID: id}}
}

// walkFixture is a chain a->b->c->d with a cycle c->a, a self-loop at d, a
// parallel edge a->b that differs only in relation, and one edge whose target
// is not declared.
//
//	a --reads--> b --reads--> c --reads--> d --reads--> d (self)
//	^                          |
//	+--------reads-------------+
//	a --writes-> b            (parallel to the reads edge)
//	a --reads--> missing      (unresolvable)
func walkFixture() modelref.Graph {
	return modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes: []modelref.Node{
			{Key: graphKey("data", "a")},
			{Key: graphKey("data", "b")},
			{Key: graphKey("data", "c")},
			{Key: graphKey("data", "d")},
		},
		Edges: []modelref.Edge{
			{From: graphKey("data", "a"), To: graphRef("data", "b"), Relation: "reads"},
			{From: graphKey("data", "b"), To: graphRef("data", "c"), Relation: "reads"},
			{From: graphKey("data", "c"), To: graphRef("data", "d"), Relation: "reads"},
			{From: graphKey("data", "d"), To: graphRef("data", "d"), Relation: "reads"},
			{From: graphKey("data", "c"), To: graphRef("data", "a"), Relation: "reads"},
			{From: graphKey("data", "a"), To: graphRef("data", "b"), Relation: "writes"},
			{From: graphKey("data", "a"), To: graphRef("data", "missing"), Relation: "reads"},
		},
	}
}

func keysOf(nodes []modelref.Node) []string {
	out := make([]string, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, node.Key.Subject.ID)
	}
	return out
}

func edgesOf(edges []modelref.Edge) []string {
	out := make([]string, 0, len(edges))
	for _, edge := range edges {
		out = append(out, edge.From.Subject.ID+"-"+edge.Relation+"->"+edge.To.Subject.ID)
	}
	return out
}

func TestNeighborhoodSelectsOneHopAndReportsTheBoundary(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())
	got, err := index.Neighborhood([]modelref.Key{graphKey("data", "b")}, "outgoing", 1)
	if err != nil {
		t.Fatal(err)
	}
	// One hop out of b is c; b and c are selected and the edge c->d leaves the
	// selection, so c is a boundary node. b is not: no edge of b reaches an
	// unselected node (b's only declared edge points at c, which is selected).
	if want := []string{"b", "c"}; !reflect.DeepEqual(keysOf(got.Graph.Nodes), want) {
		t.Fatalf("nodes = %v, want %v", keysOf(got.Graph.Nodes), want)
	}
	if want := []string{"b-reads->c"}; !reflect.DeepEqual(edgesOf(got.Graph.Edges), want) {
		t.Fatalf("edges = %v, want %v", edgesOf(got.Graph.Edges), want)
	}
	if want := []string{"c"}; !reflect.DeepEqual(idsOf(got.Boundary), want) {
		t.Fatalf("boundary = %v, want %v", idsOf(got.Boundary), want)
	}
	// Four declared edges touch b or c without having both endpoints in the
	// selection: a reads b (position 0), c reads d (2), c reads a (4) and
	// a writes b (5). The d self-loop touches neither, and a reads missing
	// touches neither selected node, so neither is listed.
	if want := []string{"edges/0", "edges/2", "edges/4", "edges/5"}; !reflect.DeepEqual(got.OmittedEdges, want) {
		t.Fatalf("omitted edges = %v, want %v", got.OmittedEdges, want)
	}
	if len(got.Skipped) != 1 || got.Skipped[0].Issue != modelref.EdgeIssueMissingReference {
		t.Fatalf("skipped = %+v, want one missing-reference", got.Skipped)
	}
	if got.Truncated {
		t.Fatal("a depth-limited walk that reached its depth is not a truncated search")
	}
}

func TestNeighborhoodDepthZeroSelectsOnlyTheRoot(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())
	got, err := index.Neighborhood([]modelref.Key{graphKey("data", "a")}, "both", 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a"}; !reflect.DeepEqual(keysOf(got.Graph.Nodes), want) {
		t.Fatalf("nodes = %v, want %v", keysOf(got.Graph.Nodes), want)
	}
	if len(got.Graph.Edges) != 0 {
		t.Fatalf("depth 0 selected edges: %v", edgesOf(got.Graph.Edges))
	}
}

func TestNeighborhoodRejectsAnUndeclaredOrAmbiguousRoot(t *testing.T) {
	graph := walkFixture()
	graph.Nodes = append(graph.Nodes, modelref.Node{Key: graphKey("data", "a")})
	index := modelref.NewAdjacency(graph)
	for _, tc := range []struct {
		name string
		root modelref.Key
		code string
	}{
		{"missing", graphKey("data", "nope"), "SUBJECT_NOT_FOUND"},
		{"ambiguous", graphKey("data", "a"), "SUBJECT_AMBIGUOUS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := index.Neighborhood([]modelref.Key{tc.root}, "both", 1)
			if err == nil {
				t.Fatal("expected an error")
			}
			var typed *modelref.TraceError
			if !asTraceError(err, &typed) || typed.Code != tc.code {
				t.Fatalf("err = %v, want code %s", err, tc.code)
			}
		})
	}
}

func TestReachableReportsTheCycleAndTheSelfLoop(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())
	got, err := index.ReachableFrom([]modelref.Key{graphKey("data", "a")}, "outgoing")
	if err != nil {
		t.Fatal(err)
	}
	// The closure of a follows reads and writes edges: a->b, b->c, c->d, d->d,
	// c->a. Everything declared except nothing is reachable.
	if want := []string{"a", "b", "c", "d"}; !reflect.DeepEqual(keysOf(got.Graph.Nodes), want) {
		t.Fatalf("nodes = %v, want %v", keysOf(got.Graph.Nodes), want)
	}
	// Every edge between selected nodes is kept, including the parallel
	// relation and the self-loop: the selection is induced, not just traversed.
	if want := []string{
		"a-reads->b", "a-writes->b",
		"b-reads->c",
		"c-reads->a", "c-reads->d",
		"d-reads->d",
	}; !reflect.DeepEqual(edgesOf(got.Graph.Edges), want) {
		t.Fatalf("edges = %v, want %v", edgesOf(got.Graph.Edges), want)
	}
	if !got.Cyclic || len(got.Cycles) != 2 {
		t.Fatalf("cyclic=%v cycles=%v, want two components (a-b-c and d)", got.Cyclic, idsOfSets(got.Cycles))
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(idsOf(got.Cycles[0]), want) {
		t.Fatalf("first cycle = %v, want %v", idsOf(got.Cycles[0]), want)
	}
	if want := []string{"d"}; !reflect.DeepEqual(idsOf(got.Cycles[1]), want) {
		t.Fatalf("second cycle = %v, want %v (the self-loop)", idsOf(got.Cycles[1]), want)
	}
}

func TestReachableIncomingFollowsTheReverseDirectionOnly(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())
	got, err := index.ReachableFrom([]modelref.Key{graphKey("data", "b")}, "incoming")
	if err != nil {
		t.Fatal(err)
	}
	// Incoming to b: a. Incoming to a: c. Incoming to c: b. Nothing else.
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(keysOf(got.Graph.Nodes), want) {
		t.Fatalf("nodes = %v, want %v", keysOf(got.Graph.Nodes), want)
	}
}

func TestSimplePathsFindsEveryPathAndStopsAtTheLimit(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())
	got, err := index.SimplePaths(graphKey("data", "a"), graphKey("data", "d"), "outgoing",
		modelref.PathLimits{MaxDepth: 8, MaxPaths: 8})
	if err != nil {
		t.Fatal(err)
	}
	// Two node sequences reach d from a without repeating a node: a-b-c-d, and
	// a-b-c-... no other. The parallel a->b edge is the same node sequence.
	if len(got.Paths) != 1 {
		t.Fatalf("paths = %v, want one", pathIDs(got.Paths))
	}
	if want := []string{"a", "b", "c", "d"}; !reflect.DeepEqual(idsOf(got.Paths[0].Nodes), want) {
		t.Fatalf("path = %v, want %v", idsOf(got.Paths[0].Nodes), want)
	}
	if got.Truncated {
		t.Fatal("a search that exhausted the graph is not truncated")
	}

	limited, err := index.SimplePaths(graphKey("data", "a"), graphKey("data", "d"), "outgoing",
		modelref.PathLimits{MaxDepth: 2, MaxPaths: 8})
	if err != nil {
		t.Fatal(err)
	}
	if len(limited.Paths) != 0 || !limited.Truncated {
		t.Fatalf("a depth-limited miss must be truncated and empty: %v truncated=%v", pathIDs(limited.Paths), limited.Truncated)
	}
}

func TestSimplePathsReportsASelfLoopAsAOneEdgePath(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())
	got, err := index.SimplePaths(graphKey("data", "d"), graphKey("data", "d"), "outgoing",
		modelref.PathLimits{MaxDepth: 2, MaxPaths: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Paths) != 1 || len(got.Paths[0].Edges) != 1 {
		t.Fatalf("self-loop paths = %v, want one one-edge path", pathIDs(got.Paths))
	}
}

func TestDegreesCountSelfLoopsOnce(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())
	degrees := map[string]modelref.Degree{}
	for _, degree := range index.Degrees() {
		degrees[degree.Key.Subject.ID] = degree
	}
	// a: out reads->b, writes->b, reads->missing (missing is not walkable, so it
	// is skipped and not counted). in: c.
	if got := degrees["a"]; got.Out != 2 || got.In != 1 || got.SelfLoops != 0 {
		t.Fatalf("a = %+v, want out 2 in 1 self 0", got)
	}
	if got := degrees["d"]; got.Out != 1 || got.In != 2 || got.SelfLoops != 1 {
		t.Fatalf("d = %+v, want out 1 in 2 self 1", got)
	}
	if got := degrees["b"]; got.Out != 1 || got.In != 2 || got.SelfLoops != 0 {
		t.Fatalf("b = %+v, want out 1 in 2 self 0", got)
	}
}

func TestInducedKeepsOnlyEdgesBetweenListedNodes(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())
	got, err := index.Induced([]modelref.Key{graphKey("data", "a"), graphKey("data", "b")})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a-reads->b", "a-writes->b"}; !reflect.DeepEqual(edgesOf(got.Graph.Edges), want) {
		t.Fatalf("edges = %v, want %v", edgesOf(got.Graph.Edges), want)
	}
	// The edge a->missing touches a selected node but not both, and so does the
	// c->d edge: both are named. A self-loop at d (d->d) does not touch the
	// selection at all and is not listed.
	if len(got.OmittedEdges) != 2 {
		t.Fatalf("omitted = %v, want two (a->missing and c->d)", got.OmittedEdges)
	}
}

func TestUnionMergesIdenticalDeclarationsAndReportsConflicts(t *testing.T) {
	left := modelref.Graph{Schema: "tei.modelref.v0", Nodes: []modelref.Node{
		{Key: graphKey("data", "a"), DisplayName: "A"},
		{Key: graphKey("data", "b"), DisplayName: "B"},
	}, Edges: []modelref.Edge{
		{From: graphKey("data", "a"), To: graphRef("data", "b"), Relation: "reads"},
	}}
	right := modelref.Graph{Schema: "tei.modelref.v0", Nodes: []modelref.Node{
		{Key: graphKey("data", "a"), DisplayName: "A"},
		{Key: graphKey("data", "c"), DisplayName: "C"},
	}, Edges: []modelref.Edge{
		{From: graphKey("data", "a"), To: graphRef("data", "b"), Relation: "reads"},
		{From: graphKey("data", "b"), To: graphRef("data", "c"), Relation: "reads"},
	}}
	merged, diagnostics := modelref.Union(left, right)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v, want none", diagnostics)
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(keysOf(merged.Nodes), want) {
		t.Fatalf("nodes = %v, want %v", keysOf(merged.Nodes), want)
	}
	if want := []string{"a-reads->b", "b-reads->c"}; !reflect.DeepEqual(edgesOf(merged.Edges), want) {
		t.Fatalf("edges = %v, want %v (the identical edge appears once)", edgesOf(merged.Edges), want)
	}

	conflicting := modelref.Graph{Schema: "tei.modelref.v0", Nodes: []modelref.Node{
		{Key: graphKey("data", "a"), DisplayName: "Renamed"},
	}}
	_, diagnostics = modelref.Union(left, conflicting)
	if len(diagnostics) != 1 || diagnostics[0].Code != "conflicting-node" {
		t.Fatalf("diagnostics = %+v, want one conflicting-node", diagnostics)
	}
}

func TestUnionKeepsTheSameSubjectInDifferentScopesApart(t *testing.T) {
	first := modelref.Graph{Schema: "tei.modelref.v0", Nodes: []modelref.Node{
		{Key: modelref.Key{Scope: "one", Subject: subject.Subject{Kind: "data", ID: "a"}}},
	}}
	second := modelref.Graph{Schema: "tei.modelref.v0", Nodes: []modelref.Node{
		{Key: modelref.Key{Scope: "two", Subject: subject.Subject{Kind: "data", ID: "a"}}},
	}}
	merged, diagnostics := modelref.Union(first, second)
	if len(diagnostics) != 0 {
		t.Fatalf("scopes are different identities, not conflicts: %+v", diagnostics)
	}
	if len(merged.Nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(merged.Nodes))
	}
}

func TestUnionReportsAnUnsupportedSchema(t *testing.T) {
	graph := modelref.Graph{Schema: "tei.modelref.v9"}
	_, diagnostics := modelref.Union(graph)
	if len(diagnostics) != 1 || diagnostics[0].Code != "unsupported-schema" {
		t.Fatalf("diagnostics = %+v, want one unsupported-schema", diagnostics)
	}
}

func TestGraphFingerprintIgnoresDeclarationOrderAndEvidenceOrder(t *testing.T) {
	graph := walkFixture()
	// Give one specific edge (a reads b) the same observation set in two
	// orders. The index is found by signature, not by position, so reordering
	// the edges below cannot move the evidence to a different edge.
	markEvidence := func(target *modelref.Graph, reversed bool) {
		want := modelref.Edge{
			From: graphKey("data", "a"), To: graphRef("data", "b"), Relation: "reads",
		}
		observations := []modelref.Evidence{
			{Authority: "proposal", Context: "a"},
			{Authority: "proposal", Context: "b"},
		}
		if reversed {
			observations[0], observations[1] = observations[1], observations[0]
		}
		for i := range target.Edges {
			if modelref.CompareEdges(target.Edges[i], want) == 0 {
				target.Edges[i].Evidence = observations
				return
			}
		}
		t.Fatal("fixture no longer declares the a reads b edge")
	}
	markEvidence(&graph, false)

	reordered := walkFixture()
	markEvidence(&reordered, true)
	sort.SliceStable(reordered.Nodes, func(i, j int) bool {
		return reordered.Nodes[i].Key.Subject.ID > reordered.Nodes[j].Key.Subject.ID
	})
	sort.SliceStable(reordered.Edges, func(i, j int) bool {
		return modelref.CompareEdges(reordered.Edges[i], reordered.Edges[j]) > 0
	})
	first, err := modelref.GraphFingerprint(graph)
	if err != nil {
		t.Fatal(err)
	}
	second, err := modelref.GraphFingerprint(reordered)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("fingerprints differ: %s != %s", first, second)
	}

	renamed := walkFixture()
	renamed.Nodes[0].DisplayName = "renamed"
	third, err := modelref.GraphFingerprint(renamed)
	if err != nil {
		t.Fatal(err)
	}
	if third == first {
		t.Fatal("a display rename must change the fingerprint")
	}
}

func TestCompareEdgesDistinguishesParallelRelationsAndProvenance(t *testing.T) {
	base := modelref.Edge{From: graphKey("data", "a"), To: graphRef("data", "b"), Relation: "reads"}
	other := base
	other.Relation = "writes"
	if modelref.CompareEdges(base, other) == 0 {
		t.Fatal("a different relation must not compare equal")
	}
	withEvidence := base
	withEvidence.Evidence = []modelref.Evidence{{Authority: "proposal"}}
	if modelref.CompareEdges(base, withEvidence) == 0 {
		t.Fatal("different provenance must not compare equal")
	}
	// Evidence order is a set, so the same observations in another order are the
	// same edge.
	first := base
	first.Evidence = []modelref.Evidence{{Authority: "proposal", Context: "x"}, {Authority: "proposal", Context: "y"}}
	second := base
	second.Evidence = []modelref.Evidence{{Authority: "proposal", Context: "y"}, {Authority: "proposal", Context: "x"}}
	if modelref.CompareEdges(first, second) != 0 {
		t.Fatal("evidence order must not change edge identity")
	}
}

func TestSubgraphIsAStandardGraphThatValidates(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())
	got, err := index.Neighborhood([]modelref.Key{graphKey("data", "b")}, "outgoing", 1)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(got.Graph)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := modelref.DecodeGraph(raw)
	if err != nil {
		t.Fatalf("a subgraph must decode as a standard graph: %v", err)
	}
	if !reflect.DeepEqual(decoded, got.Graph) {
		t.Fatal("subgraph roundtrip changed the graph")
	}
	// The fixture's rules are supplied by the extension, not the graph.
	rules := []modelref.Rule{{Relation: "reads", FromKind: "data", ToKind: "data", AcyclicGroup: "reads"}}
	if diagnostics := modelref.Validate(decoded, rules); len(diagnostics) != 0 {
		t.Fatalf("subgraph does not validate: %+v", diagnostics)
	}
}

func TestWalkRejectsAnUnknownDirection(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())
	_, err := index.Neighborhood([]modelref.Key{graphKey("data", "a")}, "sideways", 1)
	if err == nil {
		t.Fatal("expected an error")
	}
	var typed *modelref.TraceError
	if !asTraceError(err, &typed) || typed.Code != "INVALID_DIRECTION" {
		t.Fatalf("err = %v, want INVALID_DIRECTION", err)
	}
}

// A walk from nothing and a walk of negative depth are both caller mistakes, not
// empty answers: an empty graph would read as "no neighbours".
func TestWalkRejectsAnEmptyRootSetAndNegativeDepth(t *testing.T) {
	index := modelref.NewAdjacency(walkFixture())

	_, err := index.Neighborhood(nil, "outgoing", 1)
	var typed *modelref.TraceError
	if !asTraceError(err, &typed) || typed.Code != "SUBJECT_REQUIRED" {
		t.Fatalf("empty roots: err = %v, want SUBJECT_REQUIRED", err)
	}

	_, err = index.Neighborhood([]modelref.Key{graphKey("data", "a")}, "outgoing", -1)
	typed = nil
	if !asTraceError(err, &typed) || typed.Code != "INVALID_DEPTH" {
		t.Fatalf("negative depth: err = %v, want INVALID_DEPTH", err)
	}

	_, err = index.ReachableFrom(nil, "outgoing")
	typed = nil
	if !asTraceError(err, &typed) || typed.Code != "SUBJECT_REQUIRED" {
		t.Fatalf("empty roots to ReachableFrom: err = %v, want SUBJECT_REQUIRED", err)
	}

	_, err = index.SimplePaths(graphKey("data", "a"), graphKey("data", "d"), "outgoing",
		modelref.PathLimits{MaxDepth: 0, MaxPaths: 1})
	typed = nil
	if !asTraceError(err, &typed) || typed.Code != "INVALID_LIMIT" {
		t.Fatalf("zero maxDepth: err = %v, want INVALID_LIMIT", err)
	}
}

func asTraceError(err error, target **modelref.TraceError) bool {
	typed, ok := err.(*modelref.TraceError)
	if ok {
		*target = typed
	}
	return ok
}

func idsOf(keys []modelref.Key) []string {
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, key.Subject.ID)
	}
	return out
}

func idsOfSets(sets [][]modelref.Key) [][]string {
	out := make([][]string, 0, len(sets))
	for _, set := range sets {
		out = append(out, idsOf(set))
	}
	return out
}

func pathIDs(paths []modelref.Path) [][]string {
	out := make([][]string, 0, len(paths))
	for _, path := range paths {
		out = append(out, idsOf(path.Nodes))
	}
	return out
}
