package modelref

import (
	"fmt"
	"sort"
	"strings"
)

// This file adds read-only graph algorithms over the existing typed candidate
// graph. They are the "graph operation" half of the standard graph structure:
// the same Node and Edge values that Validate, Diff, Impact and Trace already
// read, walked in ways those one-hop and change-oriented reads do not cover.
//
// Three rules hold everywhere here.
//
//  1. An edge is walkable only when both endpoints resolve to exactly one
//     declared node. An edge that does not is reported with the same issue
//     vocabulary TraceRow uses (invalid-source, ambiguous-source,
//     missing-reference, ambiguous-reference, wrong-kind, version-mismatch,
//     invalid-reference) and is never silently dropped or guessed.
//  2. Every result is ordered by the canonical key and edge comparison, so two
//     runs over the same graph produce the same bytes. Nothing here iterates a
//     map into the output.
//  3. A result that a limit cut short says so. Truncation is reported, not
//     inferred from a small count.

// EdgeIssue names why an edge cannot be walked. The values are the same strings
// TraceRow.Issue carries, so a reader comparing a trace with a walk does not
// have to translate between two vocabularies.
const (
	EdgeIssueInvalidReference = "invalid-reference"
	EdgeIssueInvalidSource    = "invalid-source"
	EdgeIssueAmbiguousSource  = "ambiguous-source"
	EdgeIssueMissingReference = "missing-reference"
	EdgeIssueAmbiguousRef     = "ambiguous-reference"
	EdgeIssueWrongKind        = "wrong-kind"
	EdgeIssueVersionMismatch  = "version-mismatch"
)

// WalkDirections is the closed set of directions a walk accepts. It is the same
// set TraceDirections advertises, because both answer "which edges touch this
// subject" and a second spelling would be a second contract.
var WalkDirections = TraceDirections

// SkippedEdge is one declared edge the walk could not follow, with the reason
// and its position in the input graph. It is evidence of an incomplete walk, not
// a judgement about the model.
type SkippedEdge struct {
	At    string `json:"at"`
	Issue string `json:"issue"`
	Edge  Edge   `json:"edge"`
}

// Adjacency is one immutable, resolved index of a candidate graph. Building it
// resolves every endpoint once, so a walk over N edges does not re-resolve the
// graph for each hop.
//
// It is a read-only index, not a new graph: it holds no Acceptance, no rule
// policy and no revision. The zero value is not usable; call NewAdjacency.
type Adjacency struct {
	graph    Graph
	out      map[Key][]walkEdge
	in       map[Key][]walkEdge
	counts   map[Key]int
	skipped  []SkippedEdge
	resolved []walkEdge
}

// walkEdge is one edge with both endpoints resolved to declared keys.
type walkEdge struct {
	edge  Edge
	from  Key
	to    Key
	index int
}

// NewAdjacency resolves every edge of graph. The graph is copied by reference;
// callers must not mutate it afterwards.
func NewAdjacency(graph Graph) Adjacency {
	index := Adjacency{
		graph:  graph,
		out:    make(map[Key][]walkEdge, len(graph.Nodes)),
		in:     make(map[Key][]walkEdge, len(graph.Nodes)),
		counts: make(map[Key]int, len(graph.Nodes)),
	}
	for _, node := range graph.Nodes {
		index.counts[node.Key]++
	}
	lookup := newLookup(graph.Nodes)
	for position, edge := range graph.Edges {
		at := fmt.Sprintf("edges/%d", position)
		if !validKey(edge.From) || index.counts[edge.From] == 0 {
			index.skipped = append(index.skipped, SkippedEdge{At: at, Issue: EdgeIssueInvalidSource, Edge: edge})
			continue
		}
		if index.counts[edge.From] > 1 {
			index.skipped = append(index.skipped, SkippedEdge{At: at, Issue: EdgeIssueAmbiguousSource, Edge: edge})
			continue
		}
		target, issue := lookup.resolve(edge.To)
		if issue != "" {
			index.skipped = append(index.skipped, SkippedEdge{At: at, Issue: issue, Edge: edge})
			continue
		}
		walk := walkEdge{edge: edge, from: edge.From, to: target, index: position}
		index.out[walk.from] = append(index.out[walk.from], walk)
		index.in[walk.to] = append(index.in[walk.to], walk)
		index.resolved = append(index.resolved, walk)
	}
	sort.SliceStable(index.skipped, func(i, j int) bool {
		if index.skipped[i].Issue != index.skipped[j].Issue {
			return index.skipped[i].Issue < index.skipped[j].Issue
		}
		return CompareEdges(index.skipped[i].Edge, index.skipped[j].Edge) < 0
	})
	for key := range index.out {
		sortWalkEdges(index.out[key])
	}
	for key := range index.in {
		sortWalkEdges(index.in[key])
	}
	sortWalkEdges(index.resolved)
	return index
}

func sortWalkEdges(edges []walkEdge) {
	sort.SliceStable(edges, func(i, j int) bool {
		if c := CompareEdges(edges[i].edge, edges[j].edge); c != 0 {
			return c < 0
		}
		return edges[i].index < edges[j].index
	})
}

// Skipped returns the edges that could not be walked, ordered by issue then by
// canonical edge order. The caller reports them; this package never treats a
// skipped edge as absent from the model.
func (a Adjacency) Skipped() []SkippedEdge {
	return append([]SkippedEdge(nil), a.skipped...)
}

// NodeCounts returns how many times each key is declared. A count above one is
// an ambiguity the caller must resolve before trusting a walk through that key.
func (a Adjacency) NodeCounts() map[Key]int {
	out := make(map[Key]int, len(a.counts))
	for key, count := range a.counts {
		out[key] = count
	}
	return out
}

// Subgraph is the result of a selection: a candidate graph in the same
// tei.modelref.v0 shape, plus what the selection left out. Because it is the
// standard graph value, a caller can feed it straight back into Validate, Diff,
// Impact or Trace without a conversion.
type Subgraph struct {
	Schema string `json:"schema"`
	// Roots are the subjects the selection started from, in canonical order.
	Roots []Key `json:"roots"`
	// Depth is the hop limit the caller asked for; 0 means the roots only.
	Depth int `json:"depth"`
	// Direction is the walk direction the caller asked for.
	Direction string `json:"direction"`
	Graph     Graph  `json:"graph"`
	// OmittedEdges names declared edges that touch a selected node but were not
	// selected, so a reader cannot read the subgraph as the whole model. Each
	// entry is one input position, formatted "edges/<n>".
	OmittedEdges []string `json:"omittedEdges,omitempty"`
	// Boundary names selected nodes that an edge to an unselected node touches.
	// They are where the shown graph is not closed: an edge leaves or enters the
	// selection there, so a reader cannot read the subgraph as the whole model.
	Boundary []Key         `json:"boundary,omitempty"`
	Skipped  []SkippedEdge `json:"skipped,omitempty"`
	// Truncated reports that a limit cut the selection short.
	Truncated bool `json:"truncated,omitempty"`
}

// Neighborhood selects the roots and every node within depth hops of them in
// the requested direction. Depth 1 is one hop; depth 0 selects the roots only.
//
// A root that is not declared exactly once is an error rather than an empty
// result: "no such subject" and "a subject with no neighbours" are different
// answers and must not both come back as an empty graph.
func (a Adjacency) Neighborhood(roots []Key, direction string, depth int) (Subgraph, error) {
	selected, err := a.verifyRoots(roots)
	if err != nil {
		return Subgraph{}, err
	}
	if err := validateWalkDirection(direction); err != nil {
		return Subgraph{}, err
	}
	if depth < 0 {
		return Subgraph{}, &TraceError{Code: "INVALID_DEPTH", Message: "depth must not be negative"}
	}
	// Breadth-first over hops, so the frontier is exactly the nodes at that
	// distance. Each node is expanded once; a node reached again at a greater
	// depth does not extend the selection.
	for key := range selected {
		if _, exists := a.counts[key]; !exists {
			return Subgraph{}, &TraceError{Code: "SUBJECT_NOT_FOUND", Message: "subject does not exist in typed graph"}
		}
	}
	frontier := sortedKeys(selected)
	for hop := 0; hop < depth; hop++ {
		var next []Key
		seen := make(map[Key]bool, len(frontier))
		for _, key := range frontier {
			for _, walk := range a.walkEdges(key, direction) {
				other := walk.other(key)
				if selected[other] {
					continue
				}
				if seen[other] {
					continue
				}
				seen[other] = true
				next = append(next, other)
			}
		}
		if len(next) == 0 {
			break
		}
		sortKeys(next)
		for _, key := range next {
			selected[key] = true
		}
		frontier = next
	}
	return a.buildSubgraph(sortedKeys(selected), depth, direction, false), nil
}

// Reachable is Neighborhood with no depth limit: the full closure of the roots.
// A cycle does not stop it; the result names the keys that close a cycle so a
// reader is not left to assume the closure was acyclic.
type Reachable struct {
	Subgraph
	// Cycles names, per strongly connected component with more than one node or
	// a self-loop, its members in canonical order. It is empty for a DAG.
	Cycles [][]Key `json:"cycles,omitempty"`
	// Cyclic reports whether any cycle was found. It duplicates len(Cycles) > 0
	// so a caller reading only the boolean cannot miss a non-empty list.
	Cyclic bool `json:"cyclic"`
}

// ReachableFrom returns the full closure of roots in direction. An empty root
// set is an error, because a closure of nothing is indistinguishable from a
// closure that failed.
func (a Adjacency) ReachableFrom(roots []Key, direction string) (Reachable, error) {
	selected, err := a.verifyRoots(roots)
	if err != nil {
		return Reachable{}, err
	}
	if err := validateWalkDirection(direction); err != nil {
		return Reachable{}, err
	}
	stack := sortedKeys(selected)
	for len(stack) > 0 {
		key := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, walk := range a.walkEdges(key, direction) {
			other := walk.other(key)
			if _, reached := selected[other]; reached {
				continue
			}
			selected[other] = true
			stack = append(stack, other)
		}
	}
	keys := sortedKeys(selected)
	sub := a.buildSubgraph(keys, -1, direction, false)
	cycles := a.cyclesWithin(keys, direction)
	return Reachable{Subgraph: sub, Cycles: cycles, Cyclic: len(cycles) != 0}, nil
}

// cyclesWithin returns the strongly connected components of the induced
// selection that contain a cycle. The walk uses Tarjan's algorithm over the
// edges the direction selects, so a cycle reachable only against the direction
// is not reported as one.
func (a Adjacency) cyclesWithin(keys []Key, direction string) [][]Key {
	inSelection := make(map[Key]bool, len(keys))
	for _, key := range keys {
		inSelection[key] = true
	}
	index := make(map[Key]int, len(keys))
	low := make(map[Key]int, len(keys))
	onStack := make(map[Key]bool, len(keys))
	var stack []Key
	var components [][]Key
	counter := 0
	var strongConnect func(Key)
	strongConnect = func(node Key) {
		index[node] = counter
		low[node] = counter
		counter++
		stack = append(stack, node)
		onStack[node] = true
		for _, walk := range a.walkEdges(node, direction) {
			other := walk.other(node)
			if !inSelection[other] {
				continue
			}
			if _, visited := index[other]; !visited {
				strongConnect(other)
				if low[other] < low[node] {
					low[node] = low[other]
				}
				continue
			}
			if onStack[other] && index[other] < low[node] {
				low[node] = index[other]
			}
		}
		if low[node] != index[node] {
			return
		}
		var component []Key
		for {
			last := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[last] = false
			component = append(component, last)
			if last == node {
				break
			}
		}
		if len(component) > 1 {
			sortKeys(component)
			components = append(components, component)
			return
		}
		// A single node is a cycle only if it has an edge to itself.
		for _, walk := range a.walkEdges(node, direction) {
			if walk.other(node) == node {
				components = append(components, component)
				return
			}
		}
	}
	for _, key := range keys {
		if _, visited := index[key]; !visited {
			strongConnect(key)
		}
	}
	sort.SliceStable(components, func(i, j int) bool { return keyLess(components[i][0], components[j][0]) })
	return components
}

// PathLimits bounds a path search. Both values are required and must be
// positive; the search reports truncation instead of relying on a caller to
// notice that it stopped early.
type PathLimits struct {
	MaxDepth int `json:"maxDepth"`
	MaxPaths int `json:"maxPaths"`
}

// Paths is the result of a bounded simple-path search. A path never repeats a
// node, so the search terminates on a cycle; a self-loop is reported as a path
// of length one from a node to itself.
type Paths struct {
	From      Key    `json:"from"`
	To        Key    `json:"to"`
	Direction string `json:"direction"`
	// Paths holds each path as the keys visited, starting at From and ending at
	// To. Two paths that differ only in edge provenance are the same node
	// sequence and appear once; EdgePaths keeps the edges for each.
	Paths []Path `json:"paths"`
	// Truncated reports that MaxDepth or MaxPaths cut the search short. A
	// truncated result is a lower bound on the paths, never "all paths".
	Truncated bool          `json:"truncated,omitempty"`
	Skipped   []SkippedEdge `json:"skipped,omitempty"`
}

// Path is one node sequence and the edges that realise it. Edges[i] runs from
// Nodes[i] to Nodes[i+1].
type Path struct {
	Nodes []Key  `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// SimplePaths finds paths from one declared node to another without repeating a
// node. Both endpoints must be declared exactly once.
//
// A self-loop at the start node is a path of one edge when the start and the
// target are the same subject. Two paths that visit the same nodes in the same
// order through different edges appear once in Paths, because a path here is a
// node sequence; the first edge set in canonical order is the one kept.
func (a Adjacency) SimplePaths(from, to Key, direction string, limits PathLimits) (Paths, error) {
	if _, err := a.verifyRoots([]Key{from, to}); err != nil {
		return Paths{}, err
	}
	if err := validateWalkDirection(direction); err != nil {
		return Paths{}, err
	}
	if limits.MaxDepth <= 0 || limits.MaxPaths <= 0 {
		return Paths{}, &TraceError{Code: "INVALID_LIMIT", Message: "path search requires positive maxDepth and maxPaths"}
	}
	result := Paths{From: from, To: to, Direction: direction, Skipped: a.Skipped(), Paths: []Path{}}
	seenPath := make(map[string]bool)
	visited := map[Key]bool{from: true}
	nodes := []Key{from}
	var edges []Edge
	var extend func(current Key, depth int)
	extend = func(current Key, depth int) {
		for _, walk := range a.walkEdges(current, direction) {
			other := walk.other(current)
			if other == to {
				// Reaching the target ends this path: continuing past it would
				// repeat a node, which a simple path may not do. A self-loop at
				// the start is therefore a one-edge path from a node to itself.
				sequence := append(append([]Key(nil), nodes...), to)
				key := pathSequenceKey(sequence)
				if !seenPath[key] {
					seenPath[key] = true
					result.Paths = append(result.Paths, Path{
						Nodes: sequence,
						Edges: append(append([]Edge(nil), edges...), walk.edge),
					})
				}
				if len(result.Paths) >= limits.MaxPaths {
					result.Truncated = true
					return
				}
				continue
			}
			if visited[other] {
				continue
			}
			if depth+1 >= limits.MaxDepth {
				// An unexplored edge is left behind, so this is a lower bound on
				// the number of paths rather than all of them.
				result.Truncated = true
				continue
			}
			visited[other] = true
			nodes = append(nodes, other)
			edges = append(edges, walk.edge)
			extend(other, depth+1)
			nodes = nodes[:len(nodes)-1]
			edges = edges[:len(edges)-1]
			delete(visited, other)
			if len(result.Paths) >= limits.MaxPaths {
				result.Truncated = true
				return
			}
		}
	}
	extend(from, 0)
	return result, nil
}

// pathSequenceKey is an injective encoding of a node sequence, used only to
// recognise a repeated path. Each key is encoded with its own length so two
// different sequences cannot collide on a delimiter in a user-authored ID.
func pathSequenceKey(nodes []Key) string {
	var builder strings.Builder
	for _, node := range nodes {
		part := keyString(node)
		fmt.Fprintf(&builder, "%d:%s", len(part), part)
	}
	return builder.String()
}

// Degree is one node's edge counts. SelfLoops counts edges from the node to
// itself once; they are part of both In and Out, so In+Out is not the number of
// distinct edges.
type Degree struct {
	Key       Key  `json:"key"`
	In        int  `json:"in"`
	Out       int  `json:"out"`
	SelfLoops int  `json:"selfLoops"`
	Ambiguous bool `json:"ambiguous,omitempty"`
}

// Degrees returns the in and out degree of every declared node, ordered by key.
// A key declared more than once is reported as ambiguous and its counts are the
// sum of the declarations, because collapsing them would hide the ambiguity.
func (a Adjacency) Degrees() []Degree {
	out := make([]Degree, 0, len(a.counts))
	for key, count := range a.counts {
		degree := Degree{Key: key, Ambiguous: count > 1}
		for _, walk := range a.out[key] {
			degree.Out++
			if walk.to == key {
				degree.SelfLoops++
			}
		}
		for _, walk := range a.in[key] {
			degree.In++
			if walk.from == key {
				degree.SelfLoops++
			}
		}
		degree.SelfLoops /= 2
		out = append(out, degree)
	}
	sort.SliceStable(out, func(i, j int) bool { return keyLess(out[i].Key, out[j].Key) })
	return out
}

// Union merges candidate graphs into one candidate graph. It reports the merges
// that were not simple unions rather than resolving them silently:
//
//   - two declarations of one key with identical content merge into one node;
//   - two declarations of one key with different content are a conflicting
//     identity. The first graph's declaration is kept and the other is
//     reported, because Validate rejects duplicate-node-key and a caller that
//     wanted the other declaration has to choose it explicitly;
//   - edges are merged as a set over their canonical comparison, so an identical
//     edge from both inputs appears once.
//
// A scope is part of a key, so the same subject in two scopes stays two nodes.
// Union does not merge them and does not report a conflict.
func Union(graphs ...Graph) (Graph, []Diagnostic) {
	merged := Graph{Schema: "tei.modelref.v0", Nodes: []Node{}, Edges: []Edge{}}
	var diagnostics []Diagnostic
	if len(graphs) == 0 {
		return merged, diagnostics
	}
	declared := make(map[Key]Node, len(graphs[0].Nodes))
	order := make([]Key, 0, len(graphs[0].Nodes))
	for position, graph := range graphs {
		if graph.Schema != merged.Schema {
			diagnostics = append(diagnostics, Diagnostic{
				Code: "unsupported-schema",
				At:   fmt.Sprintf("graphs/%d/schema", position),
			})
			continue
		}
		for _, node := range graph.Nodes {
			previous, seen := declared[node.Key]
			if !seen {
				declared[node.Key] = node
				order = append(order, node.Key)
				continue
			}
			if nodesEqual(previous, node) {
				continue
			}
			diagnostics = append(diagnostics, Diagnostic{
				Code: "conflicting-node",
				At:   fmt.Sprintf("graphs/%d/nodes/%s", position, keyString(node.Key)),
			})
		}
	}
	sortKeys(order)
	for _, key := range order {
		merged.Nodes = append(merged.Nodes, declared[key])
	}
	type edgeSignature struct {
		from Key
		to   Ref
		rel  string
	}
	seenEdge := make(map[edgeSignature]map[string]bool, len(graphs[0].Edges))
	var edges []Edge
	for _, graph := range graphs {
		if graph.Schema != merged.Schema {
			continue
		}
		for _, edge := range graph.Edges {
			signature := edgeSignature{edge.From, edge.To, edge.Relation}
			provenance := evidenceKey(edge.Evidence)
			if seenEdge[signature] == nil {
				seenEdge[signature] = make(map[string]bool, 1)
			}
			if seenEdge[signature][provenance] {
				continue
			}
			seenEdge[signature][provenance] = true
			edges = append(edges, edge)
		}
	}
	sort.SliceStable(edges, func(i, j int) bool { return CompareEdges(edges[i], edges[j]) < 0 })
	merged.Edges = edges
	if merged.Edges == nil {
		merged.Edges = []Edge{}
	}
	return merged, diagnostics
}

func nodesEqual(a, b Node) bool {
	if a.Key != b.Key || a.Version != b.Version || a.DisplayName != b.DisplayName ||
		a.PhysicalName != b.PhysicalName {
		return false
	}
	return evidenceKey(a.Evidence) == evidenceKey(b.Evidence)
}

// Induced returns the subgraph on keys: every listed node, and only the edges
// whose both endpoints are listed. It is the projection primitive a view uses to
// say "show these subjects"; it does not decide which subjects those are.
func (a Adjacency) Induced(keys []Key) (Subgraph, error) {
	selected, err := a.verifyRoots(keys)
	if err != nil {
		return Subgraph{}, err
	}
	distance := make(map[Key]int, len(selected))
	for key := range selected {
		distance[key] = 0
	}
	return a.buildSubgraph(sortedKeys(selected), 0, "both", false), nil
}

// verifyRoots rejects a root that is not declared exactly once and returns the
// deduplicated root set. "Not declared" and "declared twice" are both errors:
// a walk from either would answer a question the caller did not ask.
func (a Adjacency) verifyRoots(roots []Key) (map[Key]bool, error) {
	selected := make(map[Key]bool, len(roots))
	for _, key := range roots {
		switch a.counts[key] {
		case 0:
			return nil, &TraceError{Code: "SUBJECT_NOT_FOUND", Message: "subject does not exist in typed graph: " + keyString(key)}
		case 1:
			selected[key] = true
		default:
			return nil, &TraceError{Code: "SUBJECT_AMBIGUOUS", Message: "subject is declared more than once in typed graph: " + keyString(key)}
		}
	}
	if len(selected) == 0 {
		// The caller asked to walk from nothing. That is not an empty answer:
		// an empty result would be indistinguishable from "these subjects have
		// no neighbours", so it is refused.
		return nil, &TraceError{Code: "SUBJECT_REQUIRED", Message: "a walk requires at least one root subject"}
	}
	return selected, nil
}

func validateWalkDirection(direction string) error {
	for _, allowed := range WalkDirections {
		if direction == allowed {
			return nil
		}
	}
	return &TraceError{Code: "INVALID_DIRECTION", Message: "direction must be one of " + strings.Join(WalkDirections, ", ")}
}

// walkEdges returns the edges the direction selects at one node, in canonical
// order. "both" concatenates outgoing and incoming and sorts the union, so a
// self-loop appears once.
func (a Adjacency) walkEdges(key Key, direction string) []walkEdge {
	switch direction {
	case "outgoing":
		return a.out[key]
	case "incoming":
		return a.in[key]
	}
	combined := make([]walkEdge, 0, len(a.out[key])+len(a.in[key]))
	combined = append(combined, a.out[key]...)
	combined = append(combined, a.in[key]...)
	sortWalkEdges(combined)
	return combined
}

// other returns the endpoint on the far side of the edge from node.
func (w walkEdge) other(node Key) Key {
	if w.from == node {
		return w.to
	}
	return w.from
}

// directionAllowsOutgoing reports whether the direction follows an edge from its
// source to its target.
func directionAllowsOutgoing(direction string) bool {
	return direction == "outgoing" || direction == "both"
}

// directionAllowsIncoming reports whether the direction follows an edge from its
// target back to its source.
func directionAllowsIncoming(direction string) bool {
	return direction == "incoming" || direction == "both"
}

// buildSubgraph assembles the selection into the standard graph value. Every
// edge of the input graph whose two endpoints are both selected is included, so
// a reader sees the whole declared relation among the selected nodes, not only
// the edges the walk happened to traverse. An edge with one endpoint outside the
// selection is named in OmittedEdges, and both endpoints of such an edge are
// boundary nodes.
func (a Adjacency) buildSubgraph(keys []Key, depth int, direction string, truncated bool) Subgraph {
	selected := make(map[Key]bool, len(keys))
	for _, key := range keys {
		selected[key] = true
	}
	nodes := make([]Node, 0, len(keys))
	boundary := make([]Key, 0)
	for _, node := range a.graph.Nodes {
		if !selected[node.Key] {
			continue
		}
		nodes = append(nodes, node)
	}
	sort.SliceStable(nodes, func(i, j int) bool { return keyLess(nodes[i].Key, nodes[j].Key) })
	edges := make([]Edge, 0, len(a.resolved))
	omitted := make([]string, 0)
	touchesBoundary := make(map[Key]bool)
	for _, walk := range a.resolved {
		fromIn, toIn := selected[walk.from], selected[walk.to]
		if fromIn && toIn {
			edges = append(edges, walk.edge)
			continue
		}
		if !fromIn && !toIn {
			continue
		}
		omitted = append(omitted, fmt.Sprintf("edges/%d", walk.index))
		// A node is on the boundary only when an edge the walk could follow
		// leads out of the selection. The direction decides which side of an
		// edge that is: walking outgoing out of a selected node, an edge into
		// the selection from outside is not somewhere the walk could go.
		if fromIn && directionAllowsOutgoing(direction) {
			touchesBoundary[walk.from] = true
		}
		if toIn && directionAllowsIncoming(direction) {
			touchesBoundary[walk.to] = true
		}
	}
	for _, key := range keys {
		if touchesBoundary[key] {
			boundary = append(boundary, key)
		}
	}
	sort.SliceStable(edges, func(i, j int) bool { return CompareEdges(edges[i], edges[j]) < 0 })
	sort.Strings(omitted)
	sub := Subgraph{
		Schema:       a.graph.Schema,
		Roots:        keys,
		Depth:        depth,
		Direction:    direction,
		Graph:        Graph{Schema: a.graph.Schema, Nodes: nodes, Edges: edges},
		OmittedEdges: omitted,
		Boundary:     boundary,
		Skipped:      a.Skipped(),
		Truncated:    truncated,
	}
	return sub
}

// sortedKeys returns the members of a set in canonical order.
func sortedKeys(set map[Key]bool) []Key {
	out := make([]Key, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sortKeys(out)
	return out
}
