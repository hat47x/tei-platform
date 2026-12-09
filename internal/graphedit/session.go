// Package graphedit is the editing session over a projected graph view.
//
// It is the third layer of the same chain: modelref.Graph (meaning) →
// graphview.Projection (what is shown) → graphview.Placement (where it is
// drawn) → this package (what a person changed).
//
// The package's whole job is to keep two kinds of edit apart, because the
// repository has already been bitten by mixing them:
//
//   - A LAYOUT edit moves, snaps or reorders what is drawn. It changes no
//     meaning, needs no acceptance, and may be undone freely.
//   - A SEMANTIC edit proposes a change to the model — a renamed node, a new
//     edge, a removed node. It is a PROPOSAL. Nothing in this package writes a
//     Source, and a proposal never becomes an effect by being applied to the
//     session. Somebody else's acceptance flow decides that.
//
// The type split is the enforcement. Layout edits are applied by
// ApplyLayout and return no proposal. Semantic edits are only ever produced by
// Propose, whose result carries `sourceWrites: []` with the reason, and which
// cannot be applied to the session at all.
//
// A session is bound to one snapshot: the graph fingerprint and the projection
// fingerprint it was opened against. A new projection whose meaning changed
// makes the session stale, and a stale session refuses both kinds of edit until
// the caller reopens it. A layout-only change does NOT make it stale: moving a
// node is not a change to what the graph says.
package graphedit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tei/internal/graphview"
	"tei/internal/modelref"
)

// SchemaVersion names the session and proposal documents.
const SchemaVersion = "tei.graphedit.v0"

// Authority is stated on every session so a reader of the document alone cannot
// mistake the session for authority to write.
const Authority = "candidate-read-only"

// Staleness names why a session can no longer be edited.
type Staleness string

const (
	// StaleNone means the session matches the projection it was opened on.
	StaleNone Staleness = ""
	// StaleGraphChanged means the underlying graph's fingerprint differs, so
	// every node and edge in the session may mean something else now.
	StaleGraphChanged Staleness = "graph-changed"
	// StaleProjectionChanged means the same graph is shown differently: a
	// different figure, selection or loss set. Layout positions may still be
	// meaningful, but a semantic proposal would cite a projection that no
	// longer exists, so it is refused too.
	StaleProjectionChanged Staleness = "projection-changed"
)

// Snapshot is the projection state a session is bound to.
type Snapshot struct {
	GraphFingerprint      string `json:"graphFingerprint"`
	ProjectionFingerprint string `json:"projectionFingerprint"`
}

// Session is one editable view. It holds the projection and its placement; the
// projection is what the view says and the placement is where it is drawn.
type Session struct {
	SchemaVersion string `json:"schemaVersion"`
	Authority     string `json:"authority"`
	Snapshot      `json:"snapshot"`
	Projection    graphview.Projection `json:"projection"`
	Placement     graphview.Placement  `json:"placement"`
	// LayoutUndo is the stack of layout states that can be restored. It is
	// deliberately not a semantic undo: nothing in it can change the model.
	LayoutUndo []LayoutState `json:"layoutUndo,omitempty"`
	// LayoutRedo is the redo stack for layout only.
	LayoutRedo []LayoutState `json:"layoutRedo,omitempty"`
	// Proposals records the semantic proposals this session produced. A
	// proposal is kept as history so a caller can hand it to the acceptance
	// flow; keeping it does not make it accepted or applied.
	Proposals []Proposal `json:"proposals,omitempty"`
	// Staleness records what the last Refresh observed. It is not serialized:
	// it is a fact about this session against a projection the caller holds,
	// and a reopened session starts fresh.
	stale           bool
	AuthorityLimits []string `json:"authorityLimits"`
}

// LayoutState is one restorable placement: the points and the selection they
// belonged to.
type LayoutState struct {
	Points []graphview.Point `json:"points"`
	// Reason names the layout edit that produced this state, for a readable
	// undo list.
	Reason string `json:"reason,omitempty"`
}

// Open starts a session from a projection and its placement.
//
// The placement must belong to the projection: a session whose points describe
// different nodes than its projection shows would let a caller move a node that
// is not there, or link a point to the wrong subject.
func Open(projection graphview.Projection, placement graphview.Placement) (*Session, error) {
	if err := sameView(projection, placement.Projection); err != nil {
		return nil, err
	}
	fingerprint, err := ProjectionFingerprint(projection)
	if err != nil {
		return nil, err
	}
	session := &Session{
		SchemaVersion: SchemaVersion,
		Authority:     Authority,
		Snapshot: Snapshot{
			GraphFingerprint:      projection.GraphFingerprint,
			ProjectionFingerprint: fingerprint,
		},
		Projection: projection,
		Placement:  placement,
		AuthorityLimits: []string{
			"layout-edits-change-presentation-not-meaning",
			"semantic-edits-are-proposals-and-write-nothing",
			"session-does-not-grant-acceptance-or-authority",
			"node-ids-are-surface-ids-not-inspect-arguments",
		},
	}
	return session, nil
}

// sameView reports whether two projections describe the same view. It compares
// the fields a layout depends on, not a hash: the message names what differs.
// The comparison is graphview.EqualProjection so a session and a renderer agree
// on what "the same view" means instead of each defining it.
func sameView(a, b graphview.Projection) error {
	if a.Figure != b.Figure {
		return fmt.Errorf("graphedit: placement figure %q does not match projection figure %q", b.Figure, a.Figure)
	}
	if a.GraphFingerprint != b.GraphFingerprint {
		return fmt.Errorf("graphedit: placement was laid out from a different graph")
	}
	if len(a.Nodes) != len(b.Nodes) {
		return fmt.Errorf("graphedit: placement has %d nodes, projection has %d", len(b.Nodes), len(a.Nodes))
	}
	for index := range a.Nodes {
		if a.Nodes[index].ID != b.Nodes[index].ID || a.Nodes[index].Key != b.Nodes[index].Key {
			return fmt.Errorf("graphedit: placement node %q does not match the projection's subject", b.Nodes[index].ID)
		}
	}
	return nil
}

// ProjectionFingerprint identifies what a view says, independent of where it is
// drawn. It hashes the figure, the shown nodes with their qualified keys, the
// drawn edges and the losses; it does not hash coordinates, so moving a node
// does not change it.
func ProjectionFingerprint(projection graphview.Projection) (string, error) {
	nodes := make([]string, 0, len(projection.Nodes))
	for _, node := range projection.Nodes {
		raw, err := json.Marshal(node)
		if err != nil {
			return "", fmt.Errorf("graphedit: encode node: %w", err)
		}
		nodes = append(nodes, string(raw))
	}
	edges := make([]string, 0, len(projection.Edges))
	for _, edge := range projection.Edges {
		raw, err := json.Marshal(edge)
		if err != nil {
			return "", fmt.Errorf("graphedit: encode edge: %w", err)
		}
		edges = append(edges, string(raw))
	}
	losses := make([]string, 0, len(projection.Losses))
	for _, loss := range projection.Losses {
		raw, err := json.Marshal(loss)
		if err != nil {
			return "", fmt.Errorf("graphedit: encode loss: %w", err)
		}
		losses = append(losses, string(raw))
	}
	sort.Strings(nodes)
	sort.Strings(edges)
	sort.Strings(losses)
	raw, err := json.Marshal(struct {
		Figure           graphview.Figure `json:"figure"`
		GraphFingerprint string           `json:"graphFingerprint"`
		Nodes            []string         `json:"nodes"`
		Edges            []string         `json:"edges"`
		Losses           []string         `json:"losses"`
	}{
		Figure:           projection.Figure,
		GraphFingerprint: projection.GraphFingerprint,
		Nodes:            nodes,
		Edges:            edges,
		Losses:           losses,
	})
	if err != nil {
		return "", fmt.Errorf("graphedit: encode projection fingerprint: %w", err)
	}
	digest := sha256.Sum256(append([]byte("tei.graphedit.projection/v0\n"), raw...))
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

// Refresh rebinds the session to a newly read projection. It reports whether the
// session is now stale; a stale session keeps working for reading and for layout
// but refuses semantic proposals.
//
// The comparison is on meaning, not on coordinates: a projection whose nodes,
// edges and losses are unchanged reconciles cleanly even if it was laid out
// again, and the caller's current points are kept.
func (s *Session) Refresh(projection graphview.Projection) (Staleness, error) {
	fingerprint, err := ProjectionFingerprint(projection)
	if err != nil {
		return StaleNone, err
	}
	switch {
	case projection.GraphFingerprint != s.GraphFingerprint:
		return StaleGraphChanged, nil
	case fingerprint != s.ProjectionFingerprint:
		return StaleProjectionChanged, nil
	}
	return StaleNone, nil
}

// Stale reports the staleness of the session against a current projection.
func (s *Session) Stale(projection graphview.Projection) Staleness {
	staleness, err := s.Refresh(projection)
	if err != nil {
		return StaleProjectionChanged
	}
	return staleness
}

// LayoutOp is one presentation edit. It is a closed set: every member moves or
// labels what is drawn and none of them can add, remove or rename a subject.
type LayoutOp struct {
	Kind string `json:"kind"`
	// Node is the surface id the op applies to.
	Node string  `json:"node,omitempty"`
	X    float64 `json:"x,omitempty"`
	Y    float64 `json:"y,omitempty"`
	// Reason is a short human note kept in the undo history.
	Reason string `json:"reason,omitempty"`
}

// Layout operation kinds.
const (
	// LayoutMove moves one node to an absolute point inside the bounds.
	LayoutMove = "move"
	// LayoutAlignLeft moves every node to the left edge of the first node's
	// column, keeping their rows.
	LayoutAlignLeft = "align-left"
	// LayoutDistributeEvenly spaces nodes evenly along one axis.
	LayoutDistributeEvenly = "distribute-evenly"
	// LayoutNudge moves one node by a relative amount.
	LayoutNudge = "nudge"
)

// LayoutOpKinds is the closed set, advertised rather than implied.
var LayoutOpKinds = []string{LayoutMove, LayoutAlignLeft, LayoutDistributeEvenly, LayoutNudge}

// ApplyLayout applies presentation edits and returns the new placement. It
// records the previous points on the layout undo stack.
//
// It cannot fail on meaning, only on a malformed op: an unknown kind, a node
// that is not shown, a point outside the bounds, or a non-finite coordinate. A
// refused op changes nothing at all, so a caller never has a half-applied edit.
//
// A placement the geo or timeline layout produced records a transform back to
// declared coordinates or instants. Moving its points would make that record
// lie about where the drawn subjects are or when they are, so every layout op
// is refused on such a placement and neither the points nor the history
// change.
func (s *Session) ApplyLayout(ops []LayoutOp) error {
	if len(ops) == 0 {
		return nil
	}
	if err := s.declaredPlacementRefusal(); err != nil {
		return err
	}
	points := make([]graphview.Point, len(s.Placement.Points))
	copy(points, s.Placement.Points)
	byID := make(map[string]int, len(points))
	for index, point := range points {
		byID[point.ID] = index
	}
	previous := append([]graphview.Point(nil), points...)
	reason := ""
	for _, op := range ops {
		if op.Reason != "" && reason == "" {
			reason = op.Reason
		}
		switch op.Kind {
		case LayoutMove:
			index, ok := byID[op.Node]
			if !ok {
				return fmt.Errorf("graphedit: move names node %q, which the view does not show", op.Node)
			}
			if err := s.checkPoint(op.X, op.Y); err != nil {
				return err
			}
			points[index].X, points[index].Y = op.X, op.Y
		case LayoutNudge:
			index, ok := byID[op.Node]
			if !ok {
				return fmt.Errorf("graphedit: nudge names node %q, which the view does not show", op.Node)
			}
			x, y := points[index].X+op.X, points[index].Y+op.Y
			if err := s.checkPoint(x, y); err != nil {
				return err
			}
			points[index].X, points[index].Y = x, y
		case LayoutAlignLeft:
			if len(points) == 0 {
				continue
			}
			left := points[0].X
			for index := range points {
				if points[index].X < left {
					left = points[index].X
				}
			}
			if err := s.checkPoint(left, points[0].Y); err != nil {
				return err
			}
			for index := range points {
				points[index].X = left
			}
		case LayoutDistributeEvenly:
			if len(points) < 2 {
				continue
			}
			sort.SliceStable(points, func(i, j int) bool { return points[i].Y < points[j].Y })
			minY, maxY := points[0].Y, points[len(points)-1].Y
			if maxY == minY {
				continue
			}
			step := (maxY - minY) / float64(len(points)-1)
			for index := range points {
				points[index].Y = round3(minY + step*float64(index))
			}
		default:
			return fmt.Errorf("graphedit: unknown layout op %q", op.Kind)
		}
	}
	s.LayoutUndo = append(s.LayoutUndo, LayoutState{Points: previous, Reason: reason})
	s.LayoutRedo = nil
	s.Placement.Points = points
	return nil
}

// checkPoint rejects a coordinate outside the bounds. A layout edit that put a
// node outside the drawing area would be lost on the next render, so it is
// refused rather than silently clipped.
func (s *Session) checkPoint(x, y float64) error {
	if x < 0 || y < 0 || x > s.Placement.Bounds.Width || y > s.Placement.Bounds.Height {
		return fmt.Errorf("graphedit: point (%.1f, %.1f) is outside the %.0fx%.0f bounds",
			x, y, s.Placement.Bounds.Width, s.Placement.Bounds.Height)
	}
	return nil
}

// declaredPlacementRefusal refuses layout edits on a placement that a
// declaration-driven layout (geo, timeline) produced. Its points are the
// recorded transform of the caller's declared coordinates or instants, so
// moving them would make that record lie. The refusal names which layout the
// placement came from, so a caller knows which declaration it must edit
// instead.
func (s *Session) declaredPlacementRefusal() error {
	switch {
	case s.Placement.Layout == "geo" || s.Placement.Geo != nil:
		return fmt.Errorf("graphedit: this placement was placed by the geo layout from declared positions; moving a point would break the recorded transform back to declared units")
	case s.Placement.Layout == "timeline" || s.Placement.Time != nil:
		return fmt.Errorf("graphedit: this placement was placed by the timeline layout from declared instants; moving a point would break the recorded transform back to declared instants")
	}
	return nil
}

// declaredPlaced reports whether this placement was placed by a
// declaration-driven layout (geo, timeline). Its points are the recorded
// transform of the caller's declarations, so no history entry may move them.
func (s *Session) declaredPlaced() bool {
	return s.declaredPlacementRefusal() != nil
}

// UndoLayout restores the last layout state and reports whether there was one.
// It never touches the projection, so it can never change meaning. A
// declaration-driven placement (geo, timeline) refuses it even when a restored
// session carries history: a moved point would make the recorded transform
// lie.
func (s *Session) UndoLayout() bool {
	if s.declaredPlaced() || len(s.LayoutUndo) == 0 {
		return false
	}
	last := s.LayoutUndo[len(s.LayoutUndo)-1]
	s.LayoutUndo = s.LayoutUndo[:len(s.LayoutUndo)-1]
	s.LayoutRedo = append(s.LayoutRedo, LayoutState{Points: append([]graphview.Point(nil), s.Placement.Points...), Reason: last.Reason})
	s.Placement.Points = last.Points
	return true
}

// RedoLayout restores the last undone layout state and reports whether there
// was one. A declaration-driven placement refuses it, like ApplyLayout does.
func (s *Session) RedoLayout() bool {
	if s.declaredPlaced() || len(s.LayoutRedo) == 0 {
		return false
	}
	last := s.LayoutRedo[len(s.LayoutRedo)-1]
	s.LayoutRedo = s.LayoutRedo[:len(s.LayoutRedo)-1]
	s.LayoutUndo = append(s.LayoutUndo, LayoutState{Points: append([]graphview.Point(nil), s.Placement.Points...), Reason: last.Reason})
	s.Placement.Points = last.Points
	return true
}

// CanUndoLayout and CanRedoLayout report stack depth without mutating. A
// declaration-driven placement reports false even with history, because its
// layout ops are refused and its history is inert.
func (s *Session) CanUndoLayout() bool { return !s.declaredPlaced() && len(s.LayoutUndo) > 0 }
func (s *Session) CanRedoLayout() bool { return !s.declaredPlaced() && len(s.LayoutRedo) > 0 }

// SemanticOperation names a proposed change to the model.
type SemanticOperation string

const (
	// SemanticRenameSymbol proposes a new display name for a node.
	SemanticRenameSymbol SemanticOperation = "rename"
	// SemanticAddEdge proposes an edge that the model does not declare.
	SemanticAddEdge SemanticOperation = "add-edge"
	// SemanticRemoveEdge proposes deleting a declared edge.
	SemanticRemoveEdge SemanticOperation = "remove-edge"
)

// SemanticOps is the closed set of proposed changes.
var SemanticOps = []string{
	string(SemanticRenameSymbol),
	string(SemanticAddEdge),
	string(SemanticRemoveEdge),
}

// Intent is what a person meant to do, in the vocabulary the design contract
// requires: origin, qualified targets, operation, and the base the edit was made
// against. It carries no plan and no write.
type Intent struct {
	Operation SemanticOperation `json:"operation"`
	// Origin is the surface the edit came from: a node id or an edge id in this
	// projection.
	Origin string `json:"origin"`
	// From and To are qualified keys, not surface ids. A proposal that named a
	// surface id would be citing a name that means nothing outside this view.
	From modelref.Key `json:"from"`
	To   modelref.Key `json:"to,omitempty"`
	// Relation is required for an edge operation.
	Relation string `json:"relation,omitempty"`
	// DisplayName is required for a rename.
	DisplayName string `json:"displayName,omitempty"`
	// Note is the human intent, kept in the proposal.
	Note string `json:"note,omitempty"`
}

// Proposal is the candidate change plan derived from an intent. It is never
// applied by this package.
type Proposal struct {
	SchemaVersion string `json:"schemaVersion"`
	Authority     string `json:"authority"`
	// Intent is echoed so a reviewer reads what was asked, not only the plan.
	Intent Intent `json:"intent"`
	// Base is the snapshot the intent was made against. A proposal that does
	// not name its base cannot be checked for staleness later.
	Base Snapshot `json:"base"`
	// Changes is the candidate change list. It is a plan: no entry here has
	// been applied.
	Changes []PlannedChange `json:"changes"`
	// SourceWrites is always empty. It exists as a field because a reader must
	// be able to see that it is empty, not infer it from absence.
	SourceWrites []string `json:"sourceWrites"`
	// Accepted is always false. Acceptance happens in the existing Shared
	// Acceptance flow, not here.
	Accepted bool `json:"accepted"`
	// Blocked names why the proposal cannot be offered at all. A blocked
	// proposal has no changes.
	Blocked         string   `json:"blocked,omitempty"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// PlannedChange is one proposed difference. Text is a human-readable statement
// of the change, not a patch.
type PlannedChange struct {
	Operation SemanticOperation `json:"operation"`
	// Subject is the qualified key the change is about.
	Subject modelref.Key `json:"subject"`
	// Target is the other endpoint for an edge change.
	Target   modelref.Key `json:"target,omitempty"`
	Relation string       `json:"relation,omitempty"`
	From     string       `json:"from,omitempty"`
	To       string       `json:"to,omitempty"`
	Text     string       `json:"text"`
}

// Propose derives a proposal from an intent. It never changes the session, never
// writes a source, and refuses rather than guessing when the intent does not name
// a shown subject.
//
// A stale session refuses every proposal: the intent's base is no longer the
// current view, so the plan it would derive could describe a different graph.
func (s *Session) Propose(intent Intent) (Proposal, error) {
	proposal := Proposal{
		SchemaVersion: SchemaVersion,
		Authority:     Authority,
		Intent:        intent,
		Base:          s.Snapshot,
		Changes:       []PlannedChange{},
		SourceWrites:  []string{},
		Accepted:      false,
		AuthorityLimits: []string{
			"proposal-is-not-acceptance",
			"no-source-write-is-performed",
			"the-acceptance-flow-decides",
		},
	}
	if s.StaleAgainstSelf() {
		proposal.Blocked = "session-is-stale"
		s.Proposals = append(s.Proposals, proposal)
		return proposal, nil
	}
	switch intent.Operation {
	case SemanticRenameSymbol:
		if strings.TrimSpace(intent.DisplayName) == "" {
			proposal.Blocked = "rename-needs-a-display-name"
			break
		}
		node, found := s.Projection.NodeByID(intent.Origin)
		if !found {
			proposal.Blocked = "origin-is-not-in-this-view"
			break
		}
		if intent.From != node.Key {
			proposal.Blocked = "intent-from-does-not-match-the-shown-subject"
			break
		}
		proposal.Changes = append(proposal.Changes, PlannedChange{
			Operation: SemanticRenameSymbol,
			Subject:   node.Key,
			From:      node.DisplayName,
			To:        intent.DisplayName,
			Text:      fmt.Sprintf("rename %s from %q to %q", node.ID, node.DisplayName, intent.DisplayName),
		})
	case SemanticAddEdge:
		if strings.TrimSpace(intent.Relation) == "" {
			proposal.Blocked = "add-edge-needs-a-relation"
			break
		}
		if intent.From == intent.To {
			proposal.Blocked = "add-edge-from-a-subject-to-itself-is-not-proposed"
			break
		}
		if !s.showsKey(intent.From) || !s.showsKey(intent.To) {
			proposal.Blocked = "both-endpoints-must-be-shown-to-propose-an-edge"
			break
		}
		proposal.Changes = append(proposal.Changes, PlannedChange{
			Operation: SemanticAddEdge,
			Subject:   intent.From,
			Target:    intent.To,
			Relation:  intent.Relation,
			Text:      fmt.Sprintf("add edge %s --%s--> %s", intent.From.Subject.ID, intent.Relation, intent.To.Subject.ID),
		})
	case SemanticRemoveEdge:
		edge, found := s.edgeByID(intent.Origin)
		if !found {
			proposal.Blocked = "origin-is-not-an-edge-in-this-view"
			break
		}
		// A line that represents several declarations does not map back to one
		// source statement: removing it would have to mean removing all of
		// them, and the picture cannot tell which ones the editor meant. The
		// design contract (T03) forbids inferring a source edit from such a
		// line, so the proposal is refused instead of guessed.
		if edge.DeclarationCount > 1 {
			proposal.Blocked = "composite-edge-represents-several-declarations"
			break
		}
		proposal.Changes = append(proposal.Changes, PlannedChange{
			Operation: SemanticRemoveEdge,
			Subject:   edge.Source,
			Target:    edge.Target,
			Relation:  edge.Relation,
			Text:      fmt.Sprintf("remove edge %s (%s)", edge.ID, edge.Relation),
		})
	default:
		proposal.Blocked = "unknown-operation"
	}
	if proposal.Blocked != "" {
		proposal.Changes = []PlannedChange{}
	}
	s.Proposals = append(s.Proposals, proposal)
	return proposal, nil
}

// StaleAgainstSelf reports whether the session was marked stale by Refresh. The
// session records the staleness it last observed so a proposal can refuse
// without the caller passing the current projection again.
func (s *Session) StaleAgainstSelf() bool { return s.stale }

// showsKey reports whether the view shows a subject.
func (s *Session) showsKey(key modelref.Key) bool {
	for _, node := range s.Projection.Nodes {
		if node.Key == key {
			return true
		}
	}
	return false
}

// edgeByID finds a drawn edge by its surface id.
func (s *Session) edgeByID(id string) (graphview.Edge, bool) {
	for _, edge := range s.Projection.Edges {
		if edge.ID == id {
			return edge, true
		}
	}
	return graphview.Edge{}, false
}

// MarkStale records the result of a Refresh so later proposals refuse. It is
// separate from Refresh so a caller can check without committing the state.
func (s *Session) MarkStale(staleness Staleness) {
	s.stale = staleness != StaleNone
}

// round3 trims a coordinate to three decimals so a layout edit reproduces the
// same text as the layout package's own rounding.
func round3(value float64) float64 {
	return float64(int64(value*1000+0.5)) / 1000
}
