package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/modelref/diagrambridge"
	"tei/internal/operations"
	"tei/internal/subject"
)

// The graph command is the read-only surface of the four view layers: it reads
// the typed candidate graph of the Derived Index (`trace` also adds the
// derives-from edges of the decision tables), projects it into one figure, and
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
// Operators are the exception: only trace adds them, from the decision tables.
var graphSubjectKinds = slices.DeleteFunc(slices.Clone(operations.TraceSubjectKinds), func(kind string) bool {
	return kind == "semantic-operator"
})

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
	// DeclarationsUnmatched names the subjects a -declarations file declared
	// that no node of this projection carries. The layout drops them (a figure
	// cannot draw what it does not show), but a caller needs to see the drop:
	// an identifier typo otherwise appears only as position-missing on the
	// subject the author meant. Empty means every declaration addressed a
	// projected node.
	DeclarationsUnmatched []string `json:"declarationsUnmatched,omitempty"`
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
	// Nodes echoes the induced <kind>:<id> selectors in input order.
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
	Operation     string
	Direction     string
	SubjectKind   string
	SubjectID     string
	ToSubjectKind string
	ToSubjectID   string
	Depth         int
	// DepthSet records whether the caller named -depth at all. The flag's
	// advertised default (1) belongs to neighborhood; an operation that takes
	// no depth must refuse an explicitly named one but accept the untouched
	// default.
	DepthSet bool
	// MaxDepth and MaxPaths bound a path search.
	MaxDepth    int
	MaxPaths    int
	MaxDepthSet bool
	MaxPathsSet bool
	// Nodes lists the induced selection as <kind>:<id> selectors.
	Nodes []string
	// Scope names the scope the typed graph is read in. An empty value takes
	// the documented default, which the answer echoes so the caller does not
	// have to assume it.
	Scope string
	// DiagramPath names a document draft carrying a three-element diagram. The
	// graph is then read from the draft's Diagram content instead of a
	// Workspace, and -workspace must not be given.
	DiagramPath string
	// DeclarationsPath names a JSON file carrying the declared coordinates,
	// instants and clock that the geo and timeline layouts require. The file
	// is read only when the layout needs it; the other layouts ignore it.
	DeclarationsPath string
}

func (args graphArgs) hasSubjectFlags() bool {
	return args.SubjectKind != "" || args.SubjectID != "" || args.ToSubjectKind != "" || args.ToSubjectID != ""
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
		if args.Figure != "" {
			return resultInvalidArgument(out, graphCommandName, "graph takes either -figure or -graph-op")
		}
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
	if args.hasSubjectFlags() || len(args.Nodes) != 0 {
		return resultInvalidArgument(out, graphCommandName, "graph subject selectors require -graph-op")
	}
	if args.Layout != "" {
		if args.Width <= 0 || args.Height <= 0 {
			return resultInvalidArgument(out, graphCommandName, "graph requires positive -width and -height when -layout is given")
		}
		if args.Padding < 0 {
			return resultInvalidArgument(out, graphCommandName, "graph requires a non-negative -padding")
		}
		if args.Layout == "geo" || args.Layout == "timeline" {
			if args.DeclarationsPath == "" {
				return resultInvalidArgument(out, graphCommandName,
					"graph -layout "+args.Layout+" draws declared values; name a JSON file with -declarations")
			}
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
		layoutRequest := graphview.LayoutRequest{
			Projection: projected,
			Layout:     args.Layout,
			Bounds:     graphview.Bounds{Width: args.Width, Height: args.Height, Padding: args.Padding},
		}
		if args.Layout == "geo" || args.Layout == "timeline" {
			declarations, err := readGraphDeclarations(args.DeclarationsPath)
			if err != nil {
				return resultLoadFailure(out, graphCommandName, err)
			}
			layoutRequest.CRS = declarations.CRS
			layoutRequest.AxisOrder = declarations.AxisOrder
			layoutRequest.Clock = declarations.Clock
			// Resolve the declared subjects to the projection's nodes by
			// matching scope, kind and ID. The layout drops a declaration for a
			// subject the projection does not carry — a figure cannot draw what
			// it does not show — but dropping it silently would leave a typo in
			// the file visible only as position-missing on the subject the
			// author meant. So the ones that match no node are named in the
			// answer instead of being forgotten.
			projectedKey := make(map[modelref.Key]bool, len(projected.Nodes))
			for _, node := range projected.Nodes {
				projectedKey[node.Key] = true
			}
			unmatched := make([]string, 0, 0)
			for _, dp := range declarations.Positions {
				key := modelref.Key{Scope: dp.Scope, Subject: subject.Subject{Kind: dp.Kind, ID: dp.ID}}
				if !projectedKey[key] {
					unmatched = append(unmatched, declaredSubjectName(dp.Scope, dp.Kind, dp.ID))
				}
				layoutRequest.Positions = append(layoutRequest.Positions, graphview.DeclaredPosition{
					Key: key,
					X:   dp.X, Y: dp.Y,
				})
			}
			for _, di := range declarations.Instants {
				key := modelref.Key{Scope: di.Scope, Subject: subject.Subject{Kind: di.Kind, ID: di.ID}}
				if !projectedKey[key] {
					unmatched = append(unmatched, declaredSubjectName(di.Scope, di.Kind, di.ID))
				}
				layoutRequest.Instants = append(layoutRequest.Instants, graphview.DeclaredInstant{
					Key: key,
					At:  di.At,
				})
			}
			report.DeclarationsUnmatched = unmatched
		}
		placement, err := graphview.Lay(layoutRequest)
		if err != nil {
			return resultInvalidArgument(out, graphCommandName, err.Error())
		}
		report.Placement = &placement
	}
	return emitResult(out, resultEnvelope(graphCommandName, "", report), 0)
}

// graphDeclarationsFile is the shape of the JSON file the -declarations flag
// names. Subjects are addressed by scope, kind and ID, so a caller never has
// to know the projection's surface IDs.
type graphDeclarationsFile struct {
	CRS       string `json:"crs,omitempty"`
	AxisOrder string `json:"axisOrder,omitempty"`
	Clock     string `json:"clock,omitempty"`
	Positions []struct {
		Scope string  `json:"scope"`
		Kind  string  `json:"kind"`
		ID    string  `json:"id"`
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
	} `json:"positions,omitempty"`
	Instants []struct {
		Scope string  `json:"scope"`
		Kind  string  `json:"kind"`
		ID    string  `json:"id"`
		At    float64 `json:"at"`
	} `json:"instants,omitempty"`
}

// utf8BOM is the byte order mark a Windows editor writes in front of a UTF-8
// file. RFC 8259 lets a parser ignore a BOM at the start of the text, and the
// repository's own lexer already ignores one; a declarations file written by
// PowerShell's `Out-File -Encoding utf8` is a normal way to produce this file, so
// refusing it would report a parse error about a document the author cannot see
// anything wrong with.
var utf8BOM = []byte("\xef\xbb\xbf")

// declaredSubjectName writes one declared subject the way the declarations file
// addresses it. It is the identifier a caller can search for in their own file,
// not a surface ID.
func declaredSubjectName(scope, kind, id string) string {
	return scope + "/" + kind + "/" + id
}

func readGraphDeclarations(path string) (graphDeclarationsFile, error) {
	var decl graphDeclarationsFile
	raw, err := os.ReadFile(path)
	if err != nil {
		return decl, fmt.Errorf("graphview: read declarations file: %w", err)
	}
	// Only the leading BOM is ignored. A BOM anywhere else stays a parse error:
	// it means the bytes are not the single UTF-8 document the caller believes
	// they wrote.
	raw = bytes.TrimPrefix(raw, utf8BOM)
	if err := json.Unmarshal(raw, &decl); err != nil {
		return decl, fmt.Errorf("graphview: parse declarations file: %w", err)
	}
	return decl, nil
}

// graphOperationJSON answers one walk over the typed graph.
//
// Every argument problem is refused before the Workspace is read, so a typo in an
// operation name does not read as a broken Workspace.
func graphOperationJSON(out io.Writer, args graphArgs) (int, error) {
	if !validGraphOperation(args.Operation) {
		return resultInvalidArgument(out, graphCommandName,
			"graph requires -graph-op to be one of "+strings.Join(graphOperationNames(), ", "))
	}
	direction, err := graphDirection(args.Direction)
	if err != nil {
		return resultInvalidArgument(out, graphCommandName, err.Error())
	}
	operation := GraphOperation(args.Operation)
	switch operation {
	case GraphOperationDegrees:
		if args.Direction != "" {
			return resultInvalidArgument(out, graphCommandName,
				"graph -graph-op degrees counts both directions and takes no -direction")
		}
		if args.hasSubjectFlags() || len(args.Nodes) != 0 {
			return resultInvalidArgument(out, graphCommandName, "graph -graph-op degrees takes no subject selectors")
		}
	case GraphOperationInduced:
		if args.Direction != "" {
			return resultInvalidArgument(out, graphCommandName,
				"graph -graph-op induced selects by membership and takes no -direction")
		}
		if args.DepthSet {
			return resultInvalidArgument(out, graphCommandName,
				"graph -graph-op induced selects the listed subjects exactly and takes no -depth")
		}
		if args.hasSubjectFlags() {
			return resultInvalidArgument(out, graphCommandName,
				"graph -graph-op induced takes -nodes and no -subject-* or -to-subject-* flags")
		}
		if len(args.Nodes) == 0 {
			return resultInvalidArgument(out, graphCommandName, "graph -graph-op induced requires -nodes")
		}
	default:
		if len(args.Nodes) != 0 {
			return resultInvalidArgument(out, graphCommandName, "graph -nodes requires -graph-op induced")
		}
		if args.SubjectKind == "" || strings.TrimSpace(args.SubjectID) == "" {
			return resultInvalidArgument(out, graphCommandName,
				"graph -graph-op "+args.Operation+" requires -subject-kind and -subject-id")
		}
		if operation == GraphOperationPaths {
			if args.ToSubjectKind == "" || strings.TrimSpace(args.ToSubjectID) == "" {
				return resultInvalidArgument(out, graphCommandName,
					"graph -graph-op paths requires -to-subject-kind and -to-subject-id")
			}
			if args.MaxDepth <= 0 || args.MaxPaths <= 0 {
				return resultInvalidArgument(out, graphCommandName, "graph -graph-op paths requires positive -max-depth and -max-paths")
			}
		} else if args.ToSubjectKind != "" || args.ToSubjectID != "" {
			return resultInvalidArgument(out, graphCommandName, "graph -to-subject-* flags require -graph-op paths")
		}
	}
	if args.DepthSet && operation != GraphOperationNeighborhood {
		return resultInvalidArgument(out, graphCommandName, "graph -graph-op "+args.Operation+" takes no -depth")
	}
	if operation != GraphOperationPaths && (args.MaxDepthSet || args.MaxPathsSet || args.MaxDepth != 0 || args.MaxPaths != 0) {
		return resultInvalidArgument(out, graphCommandName, "graph -max-depth and -max-paths require -graph-op paths")
	}
	if args.DepthSet && args.Depth < 0 {
		return resultInvalidArgument(out, graphCommandName, "graph requires a non-negative -depth")
	}
	if args.MaxDepth < 0 || args.MaxPaths < 0 {
		return resultInvalidArgument(out, graphCommandName, "graph requires non-negative -max-depth and -max-paths")
	}

	kinds := graphSubjectKinds
	if args.DiagramPath != "" {
		if strings.TrimSpace(args.Scope) == "" {
			return resultInvalidArgument(out, graphCommandName,
				"graph -diagram requires -scope: the draft names its model but not the reading context")
		}
		kinds = diagrambridge.DiagramSubjectKinds
	}
	if err := validateGraphSubjectKinds(args, kinds); err != nil {
		return resultInvalidArgument(out, graphCommandName, err.Error())
	}

	var graph modelref.Graph
	usedScope := args.Scope
	if args.DiagramPath != "" {
		graph, err = readGraphDiagram(args.DiagramPath, usedScope)
	} else {
		graph, usedScope, err = operations.WorkspaceGraphWithScope(args.Workspace, args.Scope)
	}
	if err != nil {
		return resultLoadFailure(out, graphCommandName, err)
	}
	return graphOperationAnswer(out, args, operation, direction, usedScope, graph)
}

func validateGraphSubjectKinds(args graphArgs, kinds []string) error {
	if args.SubjectKind != "" && !slices.Contains(kinds, args.SubjectKind) {
		return fmt.Errorf("graph requires -subject-kind to be one of %s", strings.Join(kinds, ", "))
	}
	if args.ToSubjectKind != "" && !slices.Contains(kinds, args.ToSubjectKind) {
		return fmt.Errorf("graph requires -to-subject-kind to be one of %s", strings.Join(kinds, ", "))
	}
	for _, node := range args.Nodes {
		kind, id, found := strings.Cut(node, ":")
		if !found || kind == "" || strings.TrimSpace(id) == "" {
			return fmt.Errorf("graph -nodes requires <kind>:<id> entries, got %q", node)
		}
		if !slices.Contains(kinds, kind) {
			return fmt.Errorf("graph -nodes kind must be one of %s, got %q", strings.Join(kinds, ", "), kind)
		}
	}
	return nil
}

func graphSubjectKey(scope, kind, id string) modelref.Key {
	return modelref.Key{Scope: scope, Subject: subject.Subject{Kind: kind, ID: id}}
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
	fromKey := graphSubjectKey(usedScope, args.SubjectKind, args.SubjectID)
	report := graphWalkReport{
		Operation:        args.Operation,
		Direction:        direction,
		From:             args.SubjectID,
		To:               args.ToSubjectID,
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
		report.Skipped = adjacency.Skipped()
		report.Direction = ""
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
		toKey := graphSubjectKey(usedScope, args.ToSubjectKind, args.ToSubjectID)
		paths, err := adjacency.SimplePaths(fromKey, toKey, direction,
			modelref.PathLimits{MaxDepth: args.MaxDepth, MaxPaths: args.MaxPaths})
		if err != nil {
			return graphWalkFailure(out, err)
		}
		report.Result = paths
		report.Skipped = paths.Skipped
	case GraphOperationInduced:
		keys := make([]modelref.Key, 0, len(args.Nodes))
		for _, node := range args.Nodes {
			kind, id, _ := strings.Cut(node, ":")
			keys = append(keys, graphSubjectKey(usedScope, kind, id))
		}
		subgraph, err := adjacency.Induced(keys)
		if err != nil {
			return graphWalkFailure(out, err)
		}
		// Echo the selectors as given. The selection itself is in canonical order;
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

// readGraphDiagram projects the first diagram occurrence of the document draft.
func readGraphDiagram(path, scope string) (modelref.Graph, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return modelref.Graph{}, fmt.Errorf("graph -diagram: %w", err)
	}
	content, err := diagrambridge.ParseDiagramDraft(raw)
	if err != nil {
		return modelref.Graph{}, fmt.Errorf("graph -diagram: %w", err)
	}
	graph, unresolved, err := diagrambridge.DiagramGraph(content, scope)
	if err != nil {
		return modelref.Graph{}, err
	}
	if len(graph.Nodes) == 0 {
		return modelref.Graph{},
			fmt.Errorf("graph -diagram: the draft %s carries no mappable diagram node (unresolved: %v)", path, unresolved)
	}
	return graph, nil
}

// graphNodeList collects comma-separated, repeatable -nodes values in input order.
type graphNodeList []string

func (l *graphNodeList) String() string { return strings.Join(*l, ",") }

func (l *graphNodeList) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		*l = append(*l, strings.TrimSpace(part))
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
	return "", fmt.Errorf("graph requires -direction to be one of %s", strings.Join(modelref.WalkDirections, ", "))
}

// graphWalkFailure preserves modelref's distinction between a missing subject
// and an invalid walk request.
func graphWalkFailure(out io.Writer, err error) (int, error) {
	var typed *modelref.TraceError
	if errors.As(err, &typed) {
		return emitResult(out, resultFailure(graphCommandName, typed.Code, typed), envelopeExitCode(typed.Code))
	}
	return resultLoadFailure(out, graphCommandName, err)
}
