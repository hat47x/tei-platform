package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"tei/internal/documentdraft"
	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/modelref/diagrambridge"
	"tei/internal/operations"
)

// The graph command is the read-only surface of the four view layers: it reads
// the same typed candidate graph `trace` reads, projects it into one figure, and
// optionally lays it out. It never writes a Source, never records acceptance and
// never returns a coordinate as meaning.
//
// Three decisions shape the surface:
//
//   - The projection is always the whole typed graph. A caller selects what to
//     see through the figure, not through a second selector that could disagree
//     with `trace`'s notion of a subject.
//   - Coordinates are only produced when a layout is requested and a size is
//     given. Without them the answer is the projection alone, so a caller that
//     only wants "what would this figure show" does not have to invent a canvas.
//   - A graph operation is a separate answer, not a different figure. When
//     -graph-op is given the result carries the operation's own document
//     (degrees, a closure, paths) instead of the figure projection, because a
//     walk result is not a view of the whole graph and must not be read as one.
const graphCommandName = "graph"

// GraphOperation names a read-only walk over the typed graph. The set is closed
// and each member answers a question the figure projection does not: a figure
// shows the whole graph, an operation answers from one subject.
type GraphOperation string

const (
	// GraphOperationDegrees counts the incoming and outgoing edges per node.
	GraphOperationDegrees GraphOperation = "degrees"
	// GraphOperationNeighborhood selects the subjects within a depth of a root.
	GraphOperationNeighborhood GraphOperation = "neighborhood"
	// GraphOperationReachable selects the full closure of a root and names the
	// cycles that close it.
	GraphOperationReachable GraphOperation = "reachable"
	// GraphOperationPaths finds simple paths between two subjects.
	GraphOperationPaths GraphOperation = "paths"
	// GraphOperationInduced selects the subgraph on an explicitly given set of
	// subjects: every listed node and only the edges whose both endpoints are
	// listed. It is the only operation that answers "show these subjects"
	// instead of "walk from one subject".
	GraphOperationInduced GraphOperation = "induced"
)

// GraphOperations is the closed set, advertised so a caller can list it
// instead of keeping a second copy.
var GraphOperations = []GraphOperation{
	GraphOperationDegrees, GraphOperationNeighborhood,
	GraphOperationReachable, GraphOperationPaths, GraphOperationInduced,
}

// graphSubjectKinds is the closed kind set a -subject-kind may name. It is the
// projection's own list, not a second copy: a kind the typed graph cannot carry
// would resolve to nothing and read as "no such subject".
var graphSubjectKinds = operations.TraceSubjectKinds

// validGraphSubjectKind reports whether a kind is in the closed set.
func validGraphSubjectKind(kind string) bool {
	for _, known := range graphSubjectKinds {
		if known == kind {
			return true
		}
	}
	return false
}

// graphOperationNames returns the operation names as strings for a usage line.
func graphOperationNames() []string {
	names := make([]string, 0, len(GraphOperations))
	for _, operation := range GraphOperations {
		names = append(names, string(operation))
	}
	return names
}

// validGraphOperation reports whether an operation is in the closed set.
func validGraphOperation(operation string) bool {
	for _, known := range GraphOperations {
		if string(known) == operation {
			return true
		}
	}
	return false
}

// graphReport is the command result. It carries the projection and, when a
// layout was requested, the placed view. An operation result replaces both: the
// caller asked a different question.
type graphReport struct {
	// Scope names the scope the typed graph was read in. The projection's
	// display keys derive from qualified keys in this scope; echoing it keeps
	// a caller from assuming which scope a key belongs to.
	Scope      string               `json:"scope"`
	Projection graphview.Projection `json:"projection"`
	Placement  *graphview.Placement `json:"placement,omitempty"`
}

// graphWalkReport is the result of a graph operation. It carries the operation's
// own document and the selectors it was asked with, so a reader can rebuild the
// same answer instead of guessing it.
type graphWalkReport struct {
	Operation string `json:"operation"`
	// Direction is the walk direction the caller asked for.
	Direction string `json:"direction,omitempty"`
	// From and To are the roots or endpoints, in the scope the graph carries.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Depth is the depth limit the caller asked for (neighborhood only).
	Depth int `json:"depth,omitempty"`
	// Nodes are the subject IDs an induced selection resolved to, in the order
	// the caller listed them. Other operations leave it empty.
	Nodes []string `json:"nodes,omitempty"`
	// GraphFingerprint identifies the typed graph the answer was computed from.
	// It is not a revision of any Source and not Acceptance evidence.
	GraphFingerprint string `json:"graphFingerprint"`
	// Scope names the scope the typed graph was read in, so the qualified keys
	// in the answer can be attributed to a scope without assuming the default.
	Scope string `json:"scope"`
	// Result is the operation's own document: []Degree, Subgraph, Reachable or
	// Paths. Its shape is named by Operation.
	Result any `json:"result"`
	// Skipped names declared edges the walk could not follow, with the reason
	// and the input position. A walk that dropped an edge says so.
	Skipped         []modelref.SkippedEdge `json:"skipped,omitempty"`
	AuthorityLimits []string               `json:"authorityLimits"`
}

// graphJSON projects a Workspace graph and optionally lays it out, or answers one
// graph operation over the same graph.
//
// The figure is required only for a projection. An operation is required only
// when the caller wants a walk. The two cannot be combined: a figure shows the
// whole graph and a walk answers from one subject, so a result that carried both
// would let a reader mistake the walk for the view.
func graphJSON(out io.Writer, workspacePath, figure, layout string, width, height, padding float64, extraArgs int) (int, error) {
	return graphCommand(out, graphArgs{
		Workspace: workspacePath, Figure: figure, Layout: layout,
		Width: width, Height: height, Padding: padding, ExtraArgs: extraArgs,
	})
}

// graphArgs is the parsed command input. Keeping it a struct means an operation
// can be added without widening every call site's parameter list again.
type graphArgs struct {
	Workspace string
	Figure    string
	Layout    string
	Width     float64
	Height    float64
	Padding   float64
	ExtraArgs int
	// Operation selects a walk instead of a projection.
	Operation string
	Direction string
	// From and To are subject IDs, not surface IDs: the CLI addresses a subject
	// the way trace does, so a caller never passes a display name.
	From  string
	To    string
	Depth int
	// DepthSet records whether the caller named -depth at all. The flag's
	// advertised default (1) belongs to neighborhood; an operation that takes
	// no depth must refuse an explicitly named one but accept the untouched
	// default.
	DepthSet bool
	// MaxDepth and MaxPaths bound a path search.
	MaxDepth int
	MaxPaths int
	// Nodes lists the subjects of an induced selection. They are subject IDs
	// like From and To, resolved the same way and in the order given.
	Nodes []string
	// SubjectKind narrows the resolution of an ambiguous ID. It is optional:
	// a caller that names one must mean that kind, so a kind that does not
	// match the resolution is refused rather than silently overriding it.
	SubjectKind string
	// Scope names the scope the typed graph is read in. An empty value takes
	// the documented default, which the answer echoes so the caller does not
	// have to assume it.
	Scope string
	// DiagramPath names a document draft carrying a three-element diagram. The
	// graph is then read from the draft's Diagram content instead of a
	// Workspace, and -workspace must not be given.
	DiagramPath string
}

// graphCommand validates the arguments, reads the graph source once, and answers.
func graphCommand(out io.Writer, args graphArgs) (int, error) {
	if args.Workspace == "" && args.DiagramPath == "" {
		return resultInvalidArgument(out, graphCommandName, "graph requires -workspace or -diagram")
	}
	if args.Workspace != "" && args.DiagramPath != "" {
		return resultInvalidArgument(out, graphCommandName,
			"graph reads one graph source; give -workspace or -diagram, not both")
	}
	if args.ExtraArgs != 0 {
		return resultInvalidArgument(out, graphCommandName, "graph does not accept positional arguments")
	}
	if args.Operation != "" {
		return graphOperationJSON(out, args)
	}
	if args.DiagramPath != "" && (args.Figure != "" || args.Layout != "") {
		// The figure surface reads a Workspace projection; a converted diagram
		// offers only the walks so far. The edit surface is a separate argument
		// struct (graphEditArgs) and cannot be combined here anyway.
		return resultInvalidArgument(out, graphCommandName,
			"graph -diagram answers -graph-op only; -figure and -edit read a Workspace")
	}
	if args.Figure == "" {
		return resultInvalidArgument(out, graphCommandName, "graph requires -figure or -graph-op")
	}
	if args.Layout != "" {
		if args.Width <= 0 || args.Height <= 0 {
			return resultInvalidArgument(out, graphCommandName, "graph requires positive -width and -height when -layout is given")
		}
		if args.Padding < 0 {
			return resultInvalidArgument(out, graphCommandName, "graph requires a non-negative -padding")
		}
	}
	if !graphview.ValidFigure(graphview.Figure(args.Figure)) {
		return resultInvalidArgument(out, graphCommandName,
			"graph requires -figure to be one of "+strings.Join(graphview.FigureNames(), ", "))
	}
	projected, usedScope, err := operations.ProjectWorkspaceGraphInScope(args.Workspace, graphview.Figure(args.Figure), args.Scope)
	if err != nil {
		return resultLoadFailure(out, graphCommandName, err)
	}
	report := graphReport{Scope: usedScope, Projection: projected}
	if args.Layout != "" {
		placement, err := graphview.Lay(graphview.LayoutRequest{
			Projection: projected,
			Layout:     args.Layout,
			Bounds:     graphview.Bounds{Width: args.Width, Height: args.Height, Padding: args.Padding},
		})
		if err != nil {
			return resultInvalidArgument(out, graphCommandName, err.Error())
		}
		report.Placement = &placement
	}
	return emitResult(out, resultEnvelope(graphCommandName, "", report), 0)
}

// graphOperationJSON answers one walk over the typed graph.
//
// Every argument problem is refused before the Workspace is read, so a typo in an
// operation name does not read as a broken Workspace.
func graphOperationJSON(out io.Writer, args graphArgs) (int, error) {
	if args.DiagramPath != "" {
		return graphDiagramOperationJSON(out, args)
	}
	if !validGraphOperation(args.Operation) {
		return resultInvalidArgument(out, graphCommandName,
			"graph requires -graph-op to be one of "+strings.Join(graphOperationNames(), ", "))
	}
	direction, err := graphDirection(args.Direction)
	if err != nil {
		return resultInvalidArgument(out, graphCommandName, err.Error())
	}
	// A degree is the count of edges in and out of a subject. It has no
	// direction to narrow by, so naming one is refused rather than echoed
	// back as if the count had been directional.
	if GraphOperation(args.Operation) == GraphOperationDegrees && args.Direction != "" {
		return resultInvalidArgument(out, graphCommandName,
			"graph -graph-op degrees counts both directions and takes no -direction")
	}
	// An induced selection takes a set of subjects, not a direction: the edges
	// it keeps are decided by membership, and an echoed direction would read as
	// if the selection had been narrowed by it.
	if GraphOperation(args.Operation) == GraphOperationInduced {
		if args.Direction != "" {
			return resultInvalidArgument(out, graphCommandName,
				"graph -graph-op induced selects by membership and takes no -direction")
		}
		if args.From != "" || args.To != "" {
			return resultInvalidArgument(out, graphCommandName,
				"graph -graph-op induced takes -nodes and no -from or -to")
		}
		if args.DepthSet && args.Depth != 0 {
			return resultInvalidArgument(out, graphCommandName,
				"graph -graph-op induced selects the listed subjects exactly and takes no -depth")
		}
	}
	if args.DepthSet && args.Depth < 0 {
		return resultInvalidArgument(out, graphCommandName, "graph requires a non-negative -depth")
	}
	if args.MaxDepth < 0 || args.MaxPaths < 0 {
		return resultInvalidArgument(out, graphCommandName, "graph requires non-negative -max-depth and -max-paths")
	}
	// A subject kind narrows an ambiguous ID, so it is only meaningful where an
	// ID is named. An unknown kind would silently resolve to nothing, which a
	// reader would take for "no such subject"; refuse it before any read.
	if args.SubjectKind != "" && !validGraphSubjectKind(args.SubjectKind) {
		return resultInvalidArgument(out, graphCommandName,
			"graph requires -subject-kind to be one of "+strings.Join(graphSubjectKinds, ", "))
	}
	// A subject kind narrows an ambiguous ID, so it is only meaningful where an
	// ID is named. Refusing it where no ID is named keeps the resolution of
	// every selector inside one helper.
	if args.SubjectKind != "" && args.From == "" && args.To == "" && len(args.Nodes) == 0 {
		return resultInvalidArgument(out, graphCommandName,
			"graph -subject-kind narrows an ID and requires -from, -to or -nodes")
	}
	// Each operation needs its own selectors; a missing one is the caller's
	// argument problem, not an empty answer.
	operation := GraphOperation(args.Operation)
	switch operation {
	case GraphOperationNeighborhood, GraphOperationReachable:
		if args.From == "" {
			return resultInvalidArgument(out, graphCommandName, "graph -graph-op "+args.Operation+" requires -from")
		}
	case GraphOperationPaths:
		if args.From == "" || args.To == "" {
			return resultInvalidArgument(out, graphCommandName, "graph -graph-op paths requires -from and -to")
		}
		if args.MaxDepth <= 0 || args.MaxPaths <= 0 {
			return resultInvalidArgument(out, graphCommandName, "graph -graph-op paths requires positive -max-depth and -max-paths")
		}
	case GraphOperationInduced:
		// An induced selection without subjects would be an empty graph, which
		// is indistinguishable from a failed read, so it is refused like the
		// other selectors before the Workspace is read.
		if len(args.Nodes) == 0 {
			return resultInvalidArgument(out, graphCommandName, "graph -graph-op induced requires -nodes")
		}
	}
	graph, usedScope, err := operations.WorkspaceGraphWithScope(args.Workspace, args.Scope)
	if err != nil {
		return resultLoadFailure(out, graphCommandName, err)
	}
	return graphOperationAnswer(out, args, operation, direction, usedScope, graph)
}

// graphOperationAnswer runs one already-validated operation over the given
// graph and emits the walk report. The Workspace path and the diagram path
// share it: the operation semantics do not depend on where the graph came
// from, and only the report's authority limits differ (a diagram graph is a
// projection of a separate artifact, not of this Workspace).
func graphOperationAnswer(out io.Writer, args graphArgs, operation GraphOperation, direction, usedScope string, graph modelref.Graph) (int, error) {
	fingerprint, err := modelref.GraphFingerprint(graph)
	if err != nil {
		return resultLoadFailure(out, graphCommandName, err)
	}
	adjacency := modelref.NewAdjacency(graph)
	// Resolve every selector the operation needs before walking, so a bad ID is
	// reported once as an argument problem rather than as a partial walk.
	var fromKey, toKey modelref.Key
	if args.From != "" {
		fromKey, err = graphRootKey(graph, args.From, args.SubjectKind)
		if err != nil {
			return graphWalkFailure(out, err)
		}
	}
	if args.To != "" {
		toKey, err = graphRootKey(graph, args.To, args.SubjectKind)
		if err != nil {
			return graphWalkFailure(out, err)
		}
	}
	report := graphWalkReport{
		Operation:        args.Operation,
		Direction:        direction,
		From:             args.From,
		To:               args.To,
		GraphFingerprint: fingerprint,
		Scope:            usedScope,
		AuthorityLimits: []string{
			"walk-result-is-not-a-view-of-the-whole-graph",
			"walk-result-is-not-acceptance",
			"skipped-edges-name-what-the-walk-could-not-follow",
			"subject-ids-are-the-graphs-ids-not-display-names",
		},
	}
	switch operation {
	case GraphOperationDegrees:
		report.Result = adjacency.Degrees()
		report.From, report.To, report.Direction = "", "", ""
	case GraphOperationNeighborhood:
		subgraph, err := adjacency.Neighborhood([]modelref.Key{fromKey}, direction, args.Depth)
		if err != nil {
			return graphWalkFailure(out, err)
		}
		report.Depth = args.Depth
		report.Result = subgraph
		report.Skipped = subgraph.Skipped
	case GraphOperationReachable:
		reachable, err := adjacency.ReachableFrom([]modelref.Key{fromKey}, direction)
		if err != nil {
			return graphWalkFailure(out, err)
		}
		report.Result = reachable
		report.Skipped = reachable.Skipped
	case GraphOperationPaths:
		paths, err := adjacency.SimplePaths(fromKey, toKey, direction,
			modelref.PathLimits{MaxDepth: args.MaxDepth, MaxPaths: args.MaxPaths})
		if err != nil {
			return graphWalkFailure(out, err)
		}
		report.Result = paths
		report.Skipped = paths.Skipped
	case GraphOperationInduced:
		// Every -nodes entry resolves before anything is selected, so one bad
		// ID is one argument error, not a partial selection.
		keys := make([]modelref.Key, 0, len(args.Nodes))
		for _, node := range args.Nodes {
			key, err := graphRootKey(graph, node, args.SubjectKind)
			if err != nil {
				return graphWalkFailure(out, err)
			}
			keys = append(keys, key)
		}
		subgraph, err := adjacency.Induced(keys)
		if err != nil {
			return graphWalkFailure(out, err)
		}
		// Echo the IDs as given. The selection itself is in canonical order;
		// the echo shows what the caller named. The direction is not echoed:
		// an induced selection keeps edges by membership, not by walking a
		// direction, and the subgraph's own direction field is "both" by
		// construction of Induced, not by a walk the caller asked for.
		report.Nodes = append([]string(nil), args.Nodes...)
		report.Direction = ""
		report.Result = subgraph
		report.Skipped = subgraph.Skipped
	}
	return emitResult(out, resultEnvelope(graphCommandName, "", report), 0)
}

// graphDiagramOperationJSON answers one walk over the typed graph converted
// from a document draft's three-element diagram (the diagrambridge path).
//
// The draft is a JSON document; the diagram content lives in the first
// occurrence whose content carries one. The scope is required: a diagram names
// its model but not the context it is read in, and a silent default would let
// a Workspace graph and a diagram graph share keys the caller never compared.
// The figure surface is not offered here: a figure of a diagram graph is the
// next acceptance step, and the walk operations are the read this entry
// certifies first.
func graphDiagramOperationJSON(out io.Writer, args graphArgs) (int, error) {
	if args.Workspace != "" {
		return resultInvalidArgument(out, graphCommandName,
			"graph -diagram reads the draft's diagram and takes no -workspace")
	}
	if !validGraphOperation(args.Operation) {
		return resultInvalidArgument(out, graphCommandName,
			"graph requires -graph-op to be one of "+strings.Join(graphOperationNames(), ", "))
	}
	if args.Scope == "" {
		return resultInvalidArgument(out, graphCommandName,
			"graph -diagram requires -scope: the draft names its model but not the reading context")
	}
	// The Workspace path validates the direction inside graphOperationJSON; the
	// diagram path answers through graphOperationAnswer directly, so it
	// validates here.
	direction, err := graphDirection(args.Direction)
	if err != nil {
		return resultInvalidArgument(out, graphCommandName, err.Error())
	}
	draft, err := readDiagramDraft(args.DiagramPath)
	if err != nil {
		return resultLoadFailure(out, graphCommandName, err)
	}
	graph, unresolved, err := diagrambridge.DiagramGraph(draft.content, args.Scope)
	if err != nil {
		return resultLoadFailure(out, graphCommandName, err)
	}
	if len(graph.Nodes) == 0 {
		return resultLoadFailure(out, graphCommandName,
			fmt.Errorf("graph -diagram: the draft %s carries no mappable diagram node (unresolved: %v)", args.DiagramPath, unresolved))
	}
	code, err := graphOperationAnswer(out, args, GraphOperation(args.Operation), direction, args.Scope, graph)
	if err != nil {
		return code, err
	}
	return code, nil
}

// diagramOccurrence is one occurrence of a draft, decoded only as far as the
// diagram read needs.
type diagramOccurrence struct {
	Content struct {
		Diagram *documentdraft.DiagramContent `json:"diagram"`
	} `json:"content"`
}

// diagramDraft is the part of a document draft this entry reads. It decodes
// only what the conversion needs, so a draft schema extension does not break
// the read. Both the bare draft and the envelope `model document-draft`
// writes are accepted; the envelope carries the draft itself under result.
type diagramDraft struct {
	Occurrences []diagramOccurrence `json:"occurrences"`
	// Result is the envelope's draft slot: the CLI answer wraps the draft in
	// {ok, result}, and result IS the draft object. Ok is checked when the
	// envelope shape is used.
	Result  *diagramEnvelope `json:"result,omitempty"`
	content documentdraft.DiagramContent
}

// diagramEnvelope is the CLI answer shape whose result slot holds the draft.
type diagramEnvelope struct {
	Ok *bool `json:"ok"`
	// The draft fields the envelope carries, decoded as a diagramDraft without
	// recursing into the envelope again.
	Occurrences []diagramOccurrence `json:"occurrences"`
}

// draftOccurrences returns the occurrence list from whichever shape the file
// uses: the bare draft, or the CLI envelope around it.
func (d *diagramDraft) draftOccurrences() []diagramOccurrence {
	if d.Result != nil {
		return d.Result.Occurrences
	}
	return d.Occurrences
}

// readDiagramDraft reads a draft document and takes the first occurrence whose
// content carries a diagram. Both the bare draft and the `model
// document-draft` CLI envelope are accepted; an envelope that reports
// ok=false is refused rather than mined for a diagram. A draft without a
// diagram occurrence is a load failure, not an empty graph: "no diagram" and
// "a diagram with no nodes" are different answers.
func readDiagramDraft(path string) (diagramDraft, error) {
	var draft diagramDraft
	raw, err := os.ReadFile(path)
	if err != nil {
		return diagramDraft{}, fmt.Errorf("graph -diagram: %w", err)
	}
	if err := json.Unmarshal(raw, &draft); err != nil {
		return diagramDraft{}, fmt.Errorf("graph -diagram: the draft is not a document draft JSON: %w", err)
	}
	if draft.Result != nil && draft.Result.Ok != nil && !*draft.Result.Ok {
		return diagramDraft{}, fmt.Errorf("graph -diagram: the draft document reports ok=false")
	}
	occurrences := draft.draftOccurrences()
	for _, occurrence := range occurrences {
		if occurrence.Content.Diagram != nil {
			draft.content = *occurrence.Content.Diagram
			return draft, nil
		}
	}
	return diagramDraft{}, fmt.Errorf("graph -diagram: the draft carries no diagram occurrence")
}

// graphNodeList collects the -nodes values of an induced selection. One value
// may carry several subject IDs separated by commas, because subject IDs are
// dotted names and never contain a comma; repeating -nodes appends more.
type graphNodeList []string

func (l *graphNodeList) String() string { return strings.Join(*l, ",") }

func (l *graphNodeList) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			// An empty entry cannot name a subject, so it is refused here
			// instead of becoming a SUBJECT_NOT_FOUND after the read.
			return &graphArgumentError{"graph -nodes does not accept an empty subject ID"}
		}
		*l = append(*l, part)
	}
	return nil
}

// graphDirection validates the walk direction, defaulting to both when the
// caller did not name one. An empty direction is "not specified", not a value,
// so it takes the default instead of failing.
func graphDirection(direction string) (string, error) {
	if direction == "" {
		return modelref.TraceDefaultDirection, nil
	}
	for _, allowed := range modelref.WalkDirections {
		if direction == allowed {
			return direction, nil
		}
	}
	return "", &graphArgumentError{"graph requires -direction to be one of " + strings.Join(modelref.WalkDirections, ", ")}
}

// graphArgumentError is an argument problem that carries its own message, so a
// helper can refuse without knowing the command name.
type graphArgumentError struct{ message string }

func (e *graphArgumentError) Error() string { return e.message }

// graphWalkFailure maps a walk error to the envelope. A missing or ambiguous
// subject is the caller's problem (exit 2); anything else is a load-class
// failure. The walk never invents a subject to keep going.
func graphWalkFailure(out io.Writer, err error) (int, error) {
	if typed, ok := err.(*modelref.TraceError); ok {
		switch typed.Code {
		case "SUBJECT_NOT_FOUND", "SUBJECT_AMBIGUOUS", "SUBJECT_REQUIRED",
			"INVALID_DIRECTION", "INVALID_DEPTH", "INVALID_LIMIT":
			return resultInvalidArgument(out, graphCommandName, typed.Message)
		}
	}
	return resultLoadFailure(out, graphCommandName, err)
}

// graphRootKey resolves a subject ID the caller passed to the qualified key the
// graph declares.
//
// A modelref.Key carries a kind as well as an ID, and the CLI does not ask for
// the kind by default: a caller says "sales.order.customer", not
// "semantic-relation sales.order.customer". So the key is resolved by looking
// the ID up in the graph's own node set, and the resolution refuses rather than
// guesses when the ID is unknown or matches more than one kind. Guessing a kind
// would walk a different subject than the caller named.
//
// wantKind is the optional -subject-kind the caller named to pick one of those
// kinds. An unknown kind is refused earlier; a kind that names none of the ID's
// declarations is refused here, because it would address a different subject
// than the one the graph declares.
func graphRootKey(graph modelref.Graph, subjectID, wantKind string) (modelref.Key, error) {
	var found []modelref.Key
	for _, node := range graph.Nodes {
		if node.Key.Subject.ID != subjectID {
			continue
		}
		found = append(found, node.Key)
	}
	switch len(found) {
	case 0:
		return modelref.Key{}, &modelref.TraceError{
			Code:    "SUBJECT_NOT_FOUND",
			Message: "the graph declares no subject with ID " + subjectID,
		}
	case 1:
		if wantKind != "" && found[0].Subject.Kind != wantKind {
			return modelref.Key{}, &modelref.TraceError{
				Code: "SUBJECT_NOT_FOUND",
				Message: "the ID " + subjectID + " is declared as " + found[0].Subject.Kind +
					", not as " + wantKind + "; the graph declares no such subject",
			}
		}
		return found[0], nil
	}
	kinds := make([]string, 0, len(found))
	for _, key := range found {
		if wantKind != "" && key.Subject.Kind == wantKind {
			return key, nil
		}
		kinds = append(kinds, key.Subject.Kind)
	}
	if wantKind != "" {
		return modelref.Key{}, &modelref.TraceError{
			Code: "SUBJECT_NOT_FOUND",
			Message: "the ID " + subjectID + " is declared by several kinds (" +
				strings.Join(kinds, ", ") + ") but as none named " + wantKind,
		}
	}
	sort.Strings(kinds)
	return modelref.Key{}, &modelref.TraceError{
		Code: "SUBJECT_AMBIGUOUS",
		Message: "the ID " + subjectID + " is declared by several kinds (" +
			strings.Join(kinds, ", ") + "); the CLI cannot choose one for you",
	}
}
