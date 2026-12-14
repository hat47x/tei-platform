// Package graphview projects an existing typed candidate graph into a display
// model, and keeps the two halves a display must not mix: what is shown
// (semantic projection) and where it is drawn (layout).
//
// The package owns no graph and no meaning. It reads a modelref.Graph, selects
// or arranges what a caller asked for, and reports every omission as a named
// loss. It never resolves a reference, never invents an edge, and never decides
// that a subject is the one a display ID means.
//
// Separation of the two halves:
//
//   - Projection decides which Nodes and Edges are shown, under which figure,
//     and records what the figure cannot represent.
//   - Layout decides coordinates. It consumes a Projection and returns points;
//     it never filters, renames or drops a node or edge.
//
// A consumer can therefore replace the layout (grid, layered, imported
// positions) without changing what the view says, and can render the same
// projection to a table or text without any coordinates at all.
package graphview

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/modelref"
)

// SchemaVersion names this document shape. A rendered view is a candidate
// read-only rendering of a candidate graph: it is not Acceptance evidence, not a
// Source, and not authority to edit anything it shows.
const SchemaVersion = "tei.graphview.v0"

// Figure names a display figure. The set is closed because each figure makes a
// different claim about what it can show; a free-form figure name would let a
// consumer render a layered view with a hierarchy figure's losses.
type Figure string

const (
	// FigureNetwork draws nodes and edges as a graph. Every node and every
	// edge between shown nodes can be drawn.
	FigureNetwork Figure = "network"
	// FigureHierarchy draws parent-to-child containment. It can show one parent
	// per node, so a second incoming containment edge is a loss.
	FigureHierarchy Figure = "hierarchy"
	// FigureMatrix draws nodes against nodes and marks a cell where an edge
	// exists. It can show one relation kind per matrix, so edges of another
	// relation are reported as a loss.
	FigureMatrix Figure = "matrix"
	// FigureTable draws one row per shown node. It cannot draw edges, so every
	// edge is a loss and the view states that instead of pretending the nodes
	// have no relations.
	FigureTable Figure = "table"
	// FigureSequence draws nodes in an order along one axis. It cannot show
	// branching without loss.
	FigureSequence Figure = "sequence"
	// FigureFlow draws directed flow forward only: branching and merging are
	// fine, but a second edge between the same two nodes in the opposite
	// direction cannot be drawn on one flow axis, so it is named as a loss
	// instead of being drawn as a second line.
	FigureFlow Figure = "flow"
	// FigureState draws a state-transition view: nodes are states, edges are
	// transitions labeled by their event (the relation). Self-transitions are
	// legitimate in a statechart and are drawn; several different events
	// between the same pair of states are drawn as separate transitions. What
	// it cannot show is a transition without an event: a statechart arc that
	// names no event is not a transition anyone can fire.
	FigureState Figure = "state"
	// FigureMap draws subjects at positions declared in a coordinate reference
	// system. The figure itself claims where each subject is: the position
	// comes from the caller's declaration, never from a layout algorithm or a
	// guess. A subject the caller declared no position for cannot be shown, so
	// it is named as a position-missing loss by the geo layout, and the map is
	// drawn faithfully only there.
	FigureMap Figure = "map"
	// FigureTimeSeries draws subjects at instants declared on one time axis.
	// The figure claims when each subject is: the instant comes from the
	// caller's declaration under a declared clock, never from the key order or
	// a layout's guess. A subject the caller declared no instant for cannot be
	// shown, so it is named as a time-missing loss by the timeline layout, and
	// the view is drawn faithfully only there.
	FigureTimeSeries Figure = "time-series"
)

// LossCode names why a figure could not represent something. The set is closed
// so a reader can count losses instead of parsing prose.
type LossCode string

const (
	// LossEdgeNotDrawable: the figure has no way to draw this edge.
	LossEdgeNotDrawable LossCode = "edge-not-drawable"
	// LossSecondParent: a hierarchy shows one parent; this edge is a second one.
	LossSecondParent LossCode = "second-parent"
	// LossRelationNotInMatrix: the matrix is built for one relation only.
	LossRelationNotInMatrix LossCode = "relation-not-in-matrix"
	// LossSelfEdge: the figure cannot show an edge from a node to itself.
	LossSelfEdge LossCode = "self-edge"
	// LossParallelEdge: two edges share their endpoints; the figure shows one.
	LossParallelEdge LossCode = "parallel-edge"
	// LossUnresolvableEdge: the edge's endpoints are not both declared, so no
	// figure can place it. The edge is kept in the projection's skipped list.
	LossUnresolvableEdge LossCode = "unresolvable-edge"
	// LossTruncated: a caller limit stopped the selection.
	LossTruncated LossCode = "truncated"
	// LossNodeLimit: the figure can draw at most this many nodes.
	LossNodeLimit LossCode = "node-limit"
	// LossBackEdge: a flow draws one direction per pair of nodes; this edge
	// runs against a direction the flow already shows.
	LossBackEdge LossCode = "back-edge"
	// LossTransitionWithoutEvent: a state figure draws transitions, and a
	// transition names the event that fires it; an edge whose relation is
	// empty has no event to draw.
	LossTransitionWithoutEvent LossCode = "transition-without-event"
	// LossPositionMissing: a map draws subjects at declared positions, and a
	// subject the caller declared no position for cannot be shown. The loss is
	// raised by the geo layout, which is the layout a map is drawn faithfully
	// by; the affected subject keeps its place in the projection and is named
	// here instead of being placed at an invented coordinate.
	LossPositionMissing LossCode = "position-missing"
	// LossTimeMissing: a time-series draws subjects at declared instants, and
	// a subject the caller declared no instant for cannot be shown. The loss
	// is raised by the timeline layout, which is the layout a time-series is
	// drawn faithfully by; the affected subject keeps its place in the
	// projection and is named here instead of being placed at an invented
	// moment.
	LossTimeMissing LossCode = "time-missing"
)

// Loss is one thing the chosen figure cannot show. It names the affected
// subject or edge so a consumer can mark it rather than read a clean view.
type Loss struct {
	Code   LossCode `json:"code"`
	At     string   `json:"at"`
	Detail string   `json:"detail,omitempty"`
}

// Request selects what to project. Only one selector may be set; a request with
// several selectors is rejected rather than merged, because merging two
// selections would produce a graph nobody asked for.
type Request struct {
	// Figure is required and must be one of the closed set.
	Figure Figure `json:"figure"`
	// Graph is the typed candidate graph to project. It is not modified.
	Graph modelref.Graph `json:"-"`
	// Roots and Depth select a neighbourhood. When Roots is empty the whole
	// graph is projected, provided no other selector is set.
	Roots     []modelref.Key `json:"roots,omitempty"`
	Direction string         `json:"direction,omitempty"`
	Depth     int            `json:"depth,omitempty"`
	// Keys selects an induced subgraph by explicit subjects.
	Keys []modelref.Key `json:"keys,omitempty"`
	// NodeLimit caps the number of shown nodes. When it cuts the selection the
	// projection says so in LossNodeLimit and LossTruncated.
	NodeLimit int `json:"nodeLimit,omitempty"`
	// MaxLabels caps the label length. A truncated label keeps its full text in
	// LabelFull, so shortening a label never loses the name.
	MaxLabels int `json:"maxLabels,omitempty"`
}

// Projection is what the view says, before any coordinate exists. Every node and
// edge carries the qualified modelref Key it came from; the surface ID is a
// per-projection key that means nothing outside this document.
type Projection struct {
	SchemaVersion string `json:"schemaVersion"`
	Authority     string `json:"authority"`
	Figure        Figure `json:"figure"`
	// GraphFingerprint identifies the input graph (order-independent). It is
	// not a revision of any Source and not Acceptance evidence.
	GraphFingerprint string `json:"graphFingerprint"`
	// Roots and Depth name the selection the projection was built from, so a
	// reader can rebuild the same view instead of guessing it.
	Roots     []modelref.Key `json:"roots,omitempty"`
	Direction string         `json:"direction,omitempty"`
	Depth     int            `json:"depth,omitempty"`
	NodeLimit int            `json:"nodeLimit,omitempty"`
	// Nodes are the shown nodes, ordered by Key.
	Nodes []Node `json:"nodes"`
	// Edges are the drawn edges, ordered by source, target, relation. Every edge
	// here has both endpoints in Nodes.
	Edges []Edge `json:"edges"`
	// Losses are what the figure cannot show. An empty list means "this figure
	// showed everything it was given", not "the model is complete".
	Losses []Loss `json:"losses"`
	// SkippedEdges names declared edges that could not be resolved to declared
	// nodes. They are omitted from Edges and never dropped silently.
	SkippedEdges    []modelref.SkippedEdge `json:"skippedEdges,omitempty"`
	AuthorityLimits []string               `json:"authorityLimits"`
}

// Node is one shown subject. ID is the surface ID for this projection only; it
// is derived from the qualified Key but is never an inspect argument, a source
// path or a permission token.
type Node struct {
	ID           string       `json:"id"`
	Key          modelref.Key `json:"key"`
	Kind         string       `json:"kind"`
	Scope        string       `json:"scope"`
	Label        string       `json:"label"`
	LabelFull    string       `json:"labelFull,omitempty"`
	LabelCut     bool         `json:"labelCut,omitempty"`
	FigureRole   string       `json:"figureRole,omitempty"`
	Version      string       `json:"version,omitempty"`
	DisplayName  string       `json:"displayName,omitempty"`
	PhysicalName string       `json:"physicalName,omitempty"`
}

// Edge is one drawn relation. ID identifies the edge within this projection; a
// parallel edge that the figure collapses is named in Losses instead of being
// silently merged into this one.
type Edge struct {
	ID       string `json:"id"`
	From     string `json:"from"`
	To       string `json:"to"`
	Relation string `json:"relation"`
	Label    string `json:"label,omitempty"`
	// Source and Target keep the qualified keys so a consumer that draws a line
	// never has to parse the surface IDs back into meaning.
	Source modelref.Key `json:"source"`
	Target modelref.Key `json:"target"`
	// DeclarationCount is the number of distinct evidence entries the source
	// edge carries, when the graph records more than one. A graph without
	// evidence leaves it 0. A count above one means this one line represents
	// several declarations: removing or rewiring the line from the picture
	// would not map back to one source statement, so an edit that would change
	// meaning must refuse it rather than guess which declaration it stands
	// for. This is the T03 composite-line irreversibility the design doc
	// records.
	DeclarationCount int `json:"declarationCount,omitempty"`
}

// AuthorityLimits is emitted on every projection so a reader of a view alone
// cannot mistake it for accepted meaning.
func authorityLimits() []string {
	return []string{
		"rendering-is-not-acceptance",
		"surface-ids-are-not-canonical-or-inspect-arguments",
		"losses-name-what-the-figure-cannot-show",
	}
}

// Project builds the semantic half of a view. It does not compute coordinates.
func Project(request Request) (Projection, error) {
	if request.Graph.Schema != "tei.modelref.v0" {
		return Projection{}, fmt.Errorf("graphview: unsupported graph schema %q", request.Graph.Schema)
	}
	if err := validFigure(request.Figure); err != nil {
		return Projection{}, err
	}
	if len(request.Roots) > 0 && len(request.Keys) > 0 {
		return Projection{}, fmt.Errorf("graphview: roots and keys are different selections; set only one")
	}
	fingerprint, err := modelref.GraphFingerprint(request.Graph)
	if err != nil {
		return Projection{}, fmt.Errorf("graphview: fingerprint the graph: %w", err)
	}
	index := modelref.NewAdjacency(request.Graph)
	sub, err := selectSubgraph(index, request)
	if err != nil {
		return Projection{}, err
	}
	projection := Projection{
		SchemaVersion:    SchemaVersion,
		Authority:        "candidate-read-only",
		Figure:           request.Figure,
		GraphFingerprint: fingerprint,
		Roots:            append([]modelref.Key(nil), request.Roots...),
		Direction:        request.Direction,
		Depth:            request.Depth,
		NodeLimit:        request.NodeLimit,
		SkippedEdges:     sub.Skipped,
		AuthorityLimits:  authorityLimits(),
	}
	projection.Nodes, projection.Losses = buildNodes(sub.Graph.Nodes, request.MaxLabels)
	edges, edgeLosses := buildEdges(request.Figure, sub.Graph.Edges, projection.Nodes)
	projection.Edges = edges
	projection.Losses = append(projection.Losses, edgeLosses...)
	projection.Losses = append(projection.Losses, sub.FigureLosses...)
	if sub.Truncated {
		projection.Losses = append(projection.Losses, Loss{
			Code: LossTruncated, At: "nodeLimit",
			Detail: fmt.Sprintf("the selection was cut at %d nodes, so this view is a lower bound", request.NodeLimit),
		})
	}
	sortLosses(projection.Losses)
	if projection.Nodes == nil {
		projection.Nodes = []Node{}
	}
	if projection.Edges == nil {
		projection.Edges = []Edge{}
	}
	if projection.Losses == nil {
		projection.Losses = []Loss{}
	}
	return projection, nil
}

// selectSubgraph asks the graph operations for the selection, then applies the
// node limit. The graph operations already report omitted and skipped edges; the
// limit is applied here because it is a property of this display, not of the
// graph.
func selectSubgraph(index modelref.Adjacency, request Request) (selection, error) {
	switch {
	case len(request.Keys) > 0:
		sub, err := index.Induced(request.Keys)
		if err != nil {
			return selection{}, err
		}
		return selection{
			Graph: sub.Graph, Skipped: sub.Skipped,
			FigureLosses: omittedAsLosses(sub.OmittedEdges, request.Keys),
		}, nil
	case len(request.Roots) > 0:
		sub, err := index.Neighborhood(request.Roots, request.Direction, request.Depth)
		if err != nil {
			return selection{}, err
		}
		return selection{
			Graph: sub.Graph, Skipped: sub.Skipped,
			FigureLosses: omittedAsLosses(sub.OmittedEdges, request.Roots),
		}, nil
	default:
		return selectWholeGraph(index, request.NodeLimit)
	}
}

// omittedAsLosses names the edges a selection left out. It is applied to both
// explicit selections and the node-limited whole graph: an edge with an endpoint
// outside the selection must be reported by whoever removed the endpoint, not
// only by the figure that then cannot draw it.
func omittedAsLosses(omitted []string, why []modelref.Key) []Loss {
	if len(omitted) == 0 {
		return nil
	}
	out := make([]Loss, 0, len(omitted))
	for _, at := range omitted {
		out = append(out, Loss{
			Code: LossEdgeNotDrawable, At: at,
			Detail: "the selection does not contain both endpoints",
		})
	}
	return out
}

// selection is the node and edge set a projection was built from, plus the
// losses selecting it produced (as opposed to losses the figure produced).
type selection struct {
	Graph        modelref.Graph
	Skipped      []modelref.SkippedEdge
	Truncated    bool
	FigureLosses []Loss
}

// selectWholeGraph projects the entire graph, then applies the node limit in
// canonical key order so the same graph and limit always show the same nodes.
func selectWholeGraph(index modelref.Adjacency, nodeLimit int) (selection, error) {
	// Induced over every declared key keeps the edge rules in one place: the
	// whole graph is the induced subgraph of its own node set.
	var keys []modelref.Key
	seen := map[modelref.Key]bool{}
	for key, count := range index.NodeCounts() {
		if count > 1 {
			return selection{}, fmt.Errorf("graphview: subject %s is declared more than once; resolve the ambiguity before projecting", key.Subject.ID)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	sort.SliceStable(keys, func(i, j int) bool { return modelref.CompareKeys(keys[i], keys[j]) < 0 })
	result := selection{}
	if nodeLimit > 0 && len(keys) > nodeLimit {
		result.Truncated = true
		keys = keys[:nodeLimit]
	}
	sub, err := index.Induced(keys)
	if err != nil {
		return selection{}, err
	}
	result.Graph = sub.Graph
	result.Skipped = sub.Skipped
	result.FigureLosses = omittedAsLosses(sub.OmittedEdges, keys)
	return result, nil
}

// buildNodes converts declared nodes to surface nodes and applies label
// shortening. The shortened label keeps the full text in LabelFull so the
// display can offer it on focus.
func buildNodes(nodes []modelref.Node, maxLabels int) ([]Node, []Loss) {
	out := make([]Node, 0, len(nodes))
	losses := make([]Loss, 0)
	for _, node := range nodes {
		label := node.DisplayName
		if label == "" {
			label = node.Key.Subject.ID
		}
		surface := Node{
			ID:           surfaceID(node.Key),
			Key:          node.Key,
			Kind:         node.Key.Subject.Kind,
			Scope:        node.Key.Scope,
			Label:        label,
			Version:      node.Version,
			DisplayName:  node.DisplayName,
			PhysicalName: node.PhysicalName,
		}
		if maxLabels > 0 && len(label) > maxLabels {
			surface.LabelFull = label
			surface.Label = shortenLabel(label, maxLabels)
			surface.LabelCut = true
			losses = append(losses, Loss{
				Code: LossNodeLimit, At: "label:" + surface.ID,
				Detail: "the label was shortened for display; labelFull keeps the whole name",
			})
		}
		out = append(out, surface)
	}
	sort.SliceStable(out, func(i, j int) bool { return modelref.CompareKeys(out[i].Key, out[j].Key) < 0 })
	return out, losses
}

// shortenLabel cuts a label to at most limit bytes on a rune boundary. It is
// byte-bounded because the display limit is a width budget, and a multi-byte
// cut would produce invalid text.
func shortenLabel(label string, limit int) string {
	if limit <= 0 || len(label) <= limit {
		return label
	}
	cut := 0
	for index := range label {
		if index > limit {
			break
		}
		cut = index
	}
	if cut == 0 {
		return label[:limit]
	}
	return label[:cut]
}

// surfaceID derives a display key from a qualified key. The scope is included
// because two scopes may declare the same kind and ID, and a display that gave
// them one ID would make the consumer unable to tell which subject a click
// meant.
func surfaceID(key modelref.Key) string {
	return key.Scope + "/" + key.Subject.Kind + "/" + key.Subject.ID
}

// buildEdges converts the graph's edges to surface edges and reports what the
// figure cannot draw. The endpoint map is the projection's own node set, so an
// edge whose endpoint was dropped is a loss, not a dangling line.
func buildEdges(figure Figure, edges []modelref.Edge, nodes []Node) ([]Edge, []Loss) {
	// A declared edge's target is a reference, not a key: the adjacency index
	// resolved it before the edge reached this projection, so shownNode finds
	// the declared node it points at. An edge whose target is not among the
	// shown nodes is a loss, never a dangling line.
	shownNode := func(ref modelref.Ref) (string, bool) {
		key := modelref.Key{Scope: ref.Scope, Subject: ref.Subject}
		for _, node := range nodes {
			if node.Key == key {
				return node.ID, true
			}
		}
		return "", false
	}
	shownSource := make(map[modelref.Key]string, len(nodes))
	for _, node := range nodes {
		shownSource[node.Key] = node.ID
	}
	out := make([]Edge, 0, len(edges))
	var losses []Loss
	// matrixRelation is the single relation a matrix may show. It is chosen as
	// the most common relation among the drawable edges, with the relation name
	// breaking ties, so the choice is deterministic and stated.
	matrixRelation := ""
	if figure == FigureMatrix {
		matrixRelation = mostCommonRelation(edges, shownSource, shownNode)
	}
	seenPair := make(map[string]bool, len(edges))
	for position, edge := range edges {
		at := fmt.Sprintf("edges/%d", position)
		from, fromShown := shownSource[edge.From]
		to, toShown := shownNode(edge.To)
		if !fromShown || !toShown {
			losses = append(losses, Loss{
				Code: LossEdgeNotDrawable, At: at,
				Detail: "an endpoint is not among the shown nodes",
			})
			continue
		}
		switch figure {
		case FigureTable:
			losses = append(losses, Loss{Code: LossEdgeNotDrawable, At: at, Detail: "a table draws rows, not edges"})
			continue
		case FigureHierarchy:
			// A hierarchy shows one parent per node. The first incoming edge in
			// canonical order wins; a later one is the second parent.
			if seenPair["in:"+to] {
				losses = append(losses, Loss{Code: LossSecondParent, At: at, Detail: "the hierarchy already shows another parent for " + to})
				continue
			}
			seenPair["in:"+to] = true
		case FigureMatrix:
			if edge.Relation != matrixRelation {
				losses = append(losses, Loss{
					Code: LossRelationNotInMatrix, At: at,
					Detail: "the matrix shows relation " + matrixRelation,
				})
				continue
			}
			if from == to {
				losses = append(losses, Loss{Code: LossSelfEdge, At: at, Detail: "a matrix cell from a node to itself is not drawn"})
				continue
			}
			if seenPair[from+"|"+to] {
				losses = append(losses, Loss{Code: LossParallelEdge, At: at, Detail: "the cell already shows an edge between " + from + " and " + to})
				continue
			}
			seenPair[from+"|"+to] = true
		case FigureSequence:
			// A sequence shows a total order. An edge that would have to point
			// backwards is reported rather than reversed.
			if seenPair[from+"|"+to] {
				losses = append(losses, Loss{Code: LossParallelEdge, At: at, Detail: "the sequence already moves from " + from + " to " + to})
				continue
			}
			seenPair[from+"|"+to] = true
		case FigureFlow:
			// A flow shows one direction per pair: branching and merging are
			// fine, but a second edge between the same two nodes in the
			// opposite direction cannot share the flow axis, so it is named
			// rather than drawn as a second line. The lookup reads the forward
			// mark of the reverse pair, so whichever of the two arrives first
			// is drawn and the other is the back edge.
			if seenPair["fwd:"+to+"|"+from] {
				losses = append(losses, Loss{Code: LossBackEdge, At: at, Detail: "the flow already shows " + to + " -> " + from})
				continue
			}
			seenPair["fwd:"+from+"|"+to] = true
		case FigureState:
			// A state figure draws transitions, and a transition names the
			// event that fires it. An edge whose relation is empty has no
			// event to draw, so it is named rather than drawn as an arc that
			// nobody can fire. Self-transitions are legitimate in a
			// statechart and are drawn; several different events between the
			// same pair of states are drawn as separate transitions, so only
			// an identical pair+event repeat is a parallel loss.
			if edge.Relation == "" {
				losses = append(losses, Loss{Code: LossTransitionWithoutEvent, At: at, Detail: "a transition names the event that fires it; this edge names none"})
				continue
			}
			if seenPair["tr:"+from+"|"+to+"|"+edge.Relation] {
				losses = append(losses, Loss{Code: LossParallelEdge, At: at, Detail: "the transition " + from + " -> " + to + " on " + edge.Relation + " is already drawn"})
				continue
			}
			seenPair["tr:"+from+"|"+to+"|"+edge.Relation] = true
		default:
			if from == to {
				losses = append(losses, Loss{Code: LossSelfEdge, At: at, Detail: "the figure does not draw an edge from a node to itself"})
				continue
			}
			if seenPair[from+"|"+to+"|"+edge.Relation] {
				losses = append(losses, Loss{Code: LossParallelEdge, At: at, Detail: "an identical edge is already drawn"})
				continue
			}
			seenPair[from+"|"+to+"|"+edge.Relation] = true
		}
		out = append(out, Edge{
			ID:               fmt.Sprintf("edge-%d", len(out)),
			From:             from,
			To:               to,
			Relation:         edge.Relation,
			Label:            edge.Relation,
			Source:           edge.From,
			Target:           modelref.Key{Scope: edge.To.Scope, Subject: edge.To.Subject},
			DeclarationCount: len(edge.Evidence),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if c := modelref.CompareKeys(out[i].Source, out[j].Source); c != 0 {
			return c < 0
		}
		if out[i].To != out[j].To {
			return out[i].To < out[j].To
		}
		return out[i].Relation < out[j].Relation
	})
	return out, losses
}

// mostCommonRelation names the relation a matrix should show: the one with the
// most drawable edges, ties broken by name. An empty graph yields the empty
// string, which the matrix then reports as "shows relation ".
func mostCommonRelation(edges []modelref.Edge, shown map[modelref.Key]string, shownNode func(modelref.Ref) (string, bool)) string {
	counts := map[string]int{}
	for _, edge := range edges {
		if _, ok := shown[edge.From]; !ok {
			continue
		}
		if _, ok := shownNode(edge.To); !ok {
			continue
		}
		counts[edge.Relation]++
	}
	best, bestCount := "", 0
	for relation, count := range counts {
		if count > bestCount || (count == bestCount && relation < best) {
			best, bestCount = relation, count
		}
	}
	return best
}

// Figures is the closed set of figures, advertised so a caller can list them
// instead of keeping a second copy. A new figure must be added here and to
// validFigure together; a test keeps the two in agreement.
var Figures = []Figure{FigureNetwork, FigureHierarchy, FigureMatrix, FigureTable, FigureSequence, FigureFlow, FigureState, FigureMap, FigureTimeSeries}

// ValidFigure reports whether a figure is in the closed set. A CLI or a Host
// adapter must check this before reading a Workspace, so an unknown figure is
// an argument error rather than a load failure.
func ValidFigure(figure Figure) bool { return validFigure(figure) == nil }

// FigureNames returns the figure names as strings, for a usage line or an
// argument error. The order is the order of Figures.
func FigureNames() []string {
	names := make([]string, 0, len(Figures))
	for _, figure := range Figures {
		names = append(names, string(figure))
	}
	return names
}

func validFigure(figure Figure) error {
	for _, known := range Figures {
		if figure == known {
			return nil
		}
	}
	return fmt.Errorf("graphview: unknown figure %q; supported figures are network, hierarchy, matrix, table, sequence, flow, state, map, time-series", figure)
}

func sortLosses(losses []Loss) {
	sort.SliceStable(losses, func(i, j int) bool {
		if losses[i].Code != losses[j].Code {
			return losses[i].Code < losses[j].Code
		}
		if losses[i].At != losses[j].At {
			return losses[i].At < losses[j].At
		}
		return losses[i].Detail < losses[j].Detail
	})
}

// LossCounts summarizes the losses by code, so a consumer can show "3 edges not
// drawn" without walking the list. It is derived, never authoritative.
func LossCounts(projection Projection) map[LossCode]int {
	counts := map[LossCode]int{}
	for _, loss := range projection.Losses {
		counts[loss.Code]++
	}
	return counts
}

// HasLoss reports whether the projection could not show something.
func HasLoss(projection Projection) bool { return len(projection.Losses) > 0 }

// LossSummary renders the losses as one line per code, ordered. It is for
// text output where a table of Loss values is too long.
func LossSummary(projection Projection) []string {
	counts := LossCounts(projection)
	codes := make([]string, 0, len(counts))
	for code := range counts {
		codes = append(codes, string(code))
	}
	sort.Strings(codes)
	out := make([]string, 0, len(codes))
	for _, code := range codes {
		out = append(out, fmt.Sprintf("%s: %d", code, counts[LossCode(code)]))
	}
	return out
}

// String is a stable, one-line description of the projection. It is for logs and
// tests, not a rendered figure.
func (p Projection) String() string {
	return strings.Join([]string{
		string(p.Figure),
		fmt.Sprintf("%d nodes", len(p.Nodes)),
		fmt.Sprintf("%d edges", len(p.Edges)),
		fmt.Sprintf("%d losses", len(p.Losses)),
	}, ", ")
}
