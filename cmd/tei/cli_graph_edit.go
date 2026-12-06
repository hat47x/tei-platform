package main

import (
	"encoding/json"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"tei/internal/graphedit"
	"tei/internal/graphview"
)

// `tei graph -edit` is the read-only surface of the edit session: it derives a
// semantic proposal from an intent, or applies presentation edits and returns the
// resulting placement.
//
// Two decisions shape the surface.
//
//  1. **A semantic edit is only ever a proposal.** `Proposal.SourceWrites` is empty
//     and `Accepted` is false by construction in the package; this command cannot
//     turn either true and writes no Source. The acceptance flow lives elsewhere
//     and is not reachable from here.
//  2. **Presentation edits are applied to a placement the caller supplies.** A
//     session is bound to one placement, and the CLI is a single process: it
//     cannot keep a session alive between invocations. So a layout edit takes the
//     placement it edits and returns the edited one, and the caller keeps it.
const graphEditFlag = "edit"

// graphEditArgs is the edit surface's input. It is separate from graphArgs so a
// reading of the flag block shows which mode reads what.
//
// Every JSON input is a FILE PATH, not an inline JSON string. A layout operation
// list or an intent is a small JSON document, and passing one on the command line
// means every shell gets to reinterpret its quotes: PowerShell strips them and
// cmd.exe splits on them, so the same invocation behaves differently in each.
// A path has none of that ambiguity, and it lets a caller keep the document they
// proposed against.
type graphEditArgs struct {
	// PlacementPath is a placement document, as `tei graph -layout` emits it.
	// It is required for both modes: a session binds to one placement.
	PlacementPath string
	// LayoutOpsPath is a file holding one JSON array of graphedit.LayoutOp. When
	// present, the edit is a presentation edit and the answer is the placement.
	LayoutOpsPath string
	// IntentPath is a file holding one JSON graphedit.Intent. When present, the
	// edit is a semantic proposal and the answer is that proposal.
	IntentPath string
}

// graphEditJSON answers one edit. Exactly one of the two modes must be set: a
// caller that asked for both gets neither, because applying a presentation edit
// and proposing a semantic change in one invocation would hide which one the
// answer describes.
func graphEditJSON(out io.Writer, args graphEditArgs) (int, error) {
	if args.LayoutOpsPath != "" && args.IntentPath != "" {
		return resultInvalidArgument(out, graphCommandName,
			"graph -edit takes either -layout-ops or -intent, not both")
	}
	if args.LayoutOpsPath == "" && args.IntentPath == "" {
		return resultInvalidArgument(out, graphCommandName,
			"graph -edit requires -layout-ops or -intent")
	}
	if args.PlacementPath == "" {
		return resultInvalidArgument(out, graphCommandName,
			"graph -edit requires -placement (a document as `tei graph -layout` emits)")
	}
	placement, err := readPlacement(args.PlacementPath)
	if err != nil {
		return resultInvalidArgument(out, graphCommandName, err.Error())
	}
	// The session compares the placement's projection with the projection it is
	// opened against, but it does not check that the points cover the shown
	// nodes: a document read from disk can be truncated or edited by hand. A
	// missing point would let a layout edit produce a view that cannot be drawn,
	// so the boundary checks it.
	if err := placementCoversProjection(placement); err != nil {
		return resultInvalidArgument(out, graphCommandName, err.Error())
	}
	session, err := graphedit.Open(placement.Projection, placement)
	if err != nil {
		// The placement and its own projection disagree. That is a malformed
		// document, not a broken Workspace.
		return resultInvalidArgument(out, graphCommandName, err.Error())
	}
	if args.LayoutOpsPath != "" {
		return graphLayoutEditJSON(out, session, args.LayoutOpsPath)
	}
	return graphProposalJSON(out, session, args.IntentPath)
}

// placementCoversProjection refuses a placement whose points do not account for
// every node its projection shows.
//
// The session opens on a placement and a projection and checks that the two agree
// on the shown subjects. It does not check the points, because in the Go package a
// placement and its projection are produced together and cannot drift. A document
// read from disk can drift: it can be truncated, hand-edited, or written by an
// older version. An edit applied to such a document would move a node that is not
// there and return a view with a node that has no coordinate.
func placementCoversProjection(placement graphview.Placement) error {
	placed := make(map[string]bool, len(placement.Points))
	for _, point := range placement.Points {
		placed[point.ID] = true
	}
	var missing []string
	for _, node := range placement.Projection.Nodes {
		if !placed[node.ID] {
			missing = append(missing, node.ID)
		}
	}
	if len(missing) != 0 {
		sort.Strings(missing)
		return errError("graph cannot edit -placement: " + strconv.Itoa(len(missing)) +
			" of " + strconv.Itoa(len(placement.Projection.Nodes)) +
			" shown nodes have no point (" + strings.Join(missing, ", ") + ")")
	}
	// A point for a node the projection does not show is the other direction of
	// the same drift, and it must be refused too: editing it would move a point
	// that no subject owns.
	shown := make(map[string]bool, len(placement.Projection.Nodes))
	for _, node := range placement.Projection.Nodes {
		shown[node.ID] = true
	}
	var orphaned []string
	for _, point := range placement.Points {
		if !shown[point.ID] {
			orphaned = append(orphaned, point.ID)
		}
	}
	if len(orphaned) != 0 {
		sort.Strings(orphaned)
		return errError("graph cannot edit -placement: " + strconv.Itoa(len(orphaned)) +
			" points name no shown node (" + strings.Join(orphaned, ", ") + ")")
	}
	return nil
}

// readJSONFile reads one small JSON document, reporting the flag it came from.
func readJSONFile(path, flag string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, errError("graph cannot read " + flag + ": " + err.Error())
	}
	return raw, nil
}

// readPlacement reads a placement document from a path. A missing or malformed
// document is the caller's problem.
func readPlacement(path string) (graphview.Placement, error) {
	raw, err := readJSONFile(path, "-placement")
	if err != nil {
		return graphview.Placement{}, err
	}
	var placement graphview.Placement
	if err := json.Unmarshal(raw, &placement); err != nil {
		return graphview.Placement{}, errError("graph cannot parse -placement as a placement document: " + err.Error())
	}
	return placement, nil
}

// graphLayoutEditJSON applies presentation edits and returns the edited
// placement. It reports the loss-free guarantee the package provides: the
// projection is unchanged.
func graphLayoutEditJSON(out io.Writer, session *graphedit.Session, opsPath string) (int, error) {
	raw, err := readJSONFile(opsPath, "-layout-ops")
	if err != nil {
		return resultInvalidArgument(out, graphCommandName, err.Error())
	}
	var ops []graphedit.LayoutOp
	if err := json.Unmarshal(raw, &ops); err != nil {
		return resultInvalidArgument(out, graphCommandName,
			"graph cannot parse -layout-ops as a JSON array of layout operations: "+err.Error())
	}
	fingerprintBefore, err := graphedit.ProjectionFingerprint(session.Projection)
	if err != nil {
		return resultLoadFailure(out, graphCommandName, err)
	}
	if err := session.ApplyLayout(ops); err != nil {
		return resultInvalidArgument(out, graphCommandName, err.Error())
	}
	fingerprintAfter, err := graphedit.ProjectionFingerprint(session.Projection)
	if err != nil {
		return resultLoadFailure(out, graphCommandName, err)
	}
	report := graphEditReport{
		Mode:          "layout",
		Placement:     &session.Placement,
		CanUndoLayout: session.CanUndoLayout(),
		CanRedoLayout: session.CanRedoLayout(),
		AuthorityLimits: []string{
			"layout-edits-change-presentation-not-meaning",
			"the-projection-fingerprint-is-unchanged",
			"no-source-is-written",
		},
	}
	// The projection fingerprint must not move. Reporting the two values lets a
	// caller see the guarantee instead of trusting this command's word for it.
	report.ProjectionFingerprintBefore = fingerprintBefore
	report.ProjectionFingerprintAfter = fingerprintAfter
	return emitResult(out, resultEnvelope(graphCommandName, "layout", report), 0)
}

// graphProposalJSON derives a proposal from a semantic intent.
func graphProposalJSON(out io.Writer, session *graphedit.Session, intentPath string) (int, error) {
	raw, err := readJSONFile(intentPath, "-intent")
	if err != nil {
		return resultInvalidArgument(out, graphCommandName, err.Error())
	}
	var intent graphedit.Intent
	if err := json.Unmarshal(raw, &intent); err != nil {
		return resultInvalidArgument(out, graphCommandName,
			"graph cannot parse -intent as a JSON intent: "+err.Error())
	}
	proposal, err := session.Propose(intent)
	if err != nil {
		return resultLoadFailure(out, graphCommandName, err)
	}
	// A blocked proposal is a well-formed answer, not a command failure: the
	// caller asked a question the view could not answer, and the reason is the
	// answer. It exits 0 so a script can read `blocked` without treating it as a
	// crash, and it never reports a write.
	report := graphEditReport{
		Mode:     "proposal",
		Proposal: &proposal,
		AuthorityLimits: []string{
			"proposal-is-not-acceptance",
			"no-source-write-is-performed",
			"the-acceptance-flow-decides",
		},
	}
	return emitResult(out, resultEnvelope(graphCommandName, "proposal", report), 0)
}

// graphEditReport is the result of an edit. Exactly one of Placement and
// Proposal is set, and Mode says which.
type graphEditReport struct {
	Mode string `json:"mode"`
	// Placement is the edited view (layout mode).
	Placement *graphview.Placement `json:"placement,omitempty"`
	// Proposal is the candidate change plan (proposal mode).
	Proposal *graphedit.Proposal `json:"proposal,omitempty"`
	// ProjectionFingerprintBefore and After are both present in layout mode so
	// the "presentation changed, meaning did not" guarantee is visible, not
	// asserted.
	ProjectionFingerprintBefore string   `json:"projectionFingerprintBefore,omitempty"`
	ProjectionFingerprintAfter  string   `json:"projectionFingerprintAfter,omitempty"`
	CanUndoLayout               bool     `json:"canUndoLayout,omitempty"`
	CanRedoLayout               bool     `json:"canRedoLayout,omitempty"`
	AuthorityLimits             []string `json:"authorityLimits"`
}

// errError is an argument error that carries its own message, so the read helper
// can refuse without knowing the command name.
type errError string

func (e errError) Error() string { return string(e) }
