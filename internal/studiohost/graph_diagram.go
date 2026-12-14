package studiohost

import (
	"tei/internal/modelref"
)

// GraphDiagramWalkRequest is one walk over a document draft's three-element
// diagram. The draft arrives as its JSON text, not as a path: the host never
// opens a renderer-named file, and the caller reads the draft with whatever
// tool produced it. Scope is required — a diagram names its model but not the
// reading context — and the selectors mirror the CLI's walk operations.
//
// The entrance that would take this request is NOT implemented in this
// change: adding a bridge method synchronizes four surfaces (client.mjs, the
// README counts, the surface inventory, and the byte-pinned workbench
// bundle), and the design doc records two placement options still to be
// decided with a real-screen acceptance. These types state the shape the
// entrance will take; they are used by no method yet.
type GraphDiagramWalkRequest struct {
	// DraftJSON is the document draft's JSON text. Both the bare draft and the
	// envelope `model document-draft` writes are accepted.
	DraftJSON string `json:"draftJson"`
	// Scope is the reading context the walk's keys are placed in.
	Scope string `json:"scope"`
	// Operation is one of degrees, neighborhood, reachable, paths or induced.
	Operation string `json:"operation"`
	Direction string `json:"direction,omitempty"`
	// From and To are subject IDs the diagram's nodes declare.
	From  string   `json:"from,omitempty"`
	To    string   `json:"to,omitempty"`
	Nodes []string `json:"nodes,omitempty"`
	// Depth is the neighborhood hop limit.
	Depth int `json:"depth,omitempty"`
	// MaxDepth and MaxPaths bound a path search.
	MaxDepth int `json:"maxDepth,omitempty"`
	MaxPaths int `json:"maxPaths,omitempty"`
	// SubjectKind narrows an ID declared by several kinds.
	SubjectKind string `json:"subjectKind,omitempty"`
}

// GraphDiagramWalkResponse carries the walk's answer in the same shape the CLI
// reports: the operation, its selectors, the graph fingerprint and scope the
// answer was computed from, the result document, and the limits that state the
// answer is a read-only candidate, not acceptance.
type GraphDiagramWalkResponse struct {
	OK      bool                   `json:"ok"`
	Value   *GraphDiagramWalkValue `json:"value,omitempty"`
	Failure *Failure               `json:"failure,omitempty"`
}

// GraphDiagramWalkValue is the walk document itself. Result carries the
// operation's own document: []Degree, Subgraph, Reachable or Paths, named by
// Operation.
type GraphDiagramWalkValue struct {
	Operation        string                 `json:"operation"`
	Direction        string                 `json:"direction,omitempty"`
	From             string                 `json:"from,omitempty"`
	To               string                 `json:"to,omitempty"`
	Nodes            []string               `json:"nodes,omitempty"`
	Depth            int                    `json:"depth,omitempty"`
	GraphFingerprint string                 `json:"graphFingerprint"`
	Scope            string                 `json:"scope"`
	Result           any                    `json:"result"`
	Skipped          []modelref.SkippedEdge `json:"skipped,omitempty"`
	AuthorityLimits  []string               `json:"authorityLimits"`
}
