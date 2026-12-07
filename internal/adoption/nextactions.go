package adoption

import (
	"sort"

	"tei/internal/core"
	"tei/internal/releaseplan"
)

// NextActionSchemaVersion identifies the shape of one actionable plan slice.
const NextActionSchemaVersion = "tei.adoption.next-actions/v0"

// ActionKind is the closed set of things a caller can do next. It is coarser
// than NextStepKind on purpose: this slice answers "who acts", not "which
// declaration is missing", because a caller deciding whether to schedule work
// needs to know whether the work is its own or the Owner's.
type ActionKind string

const (
	// ActionObserve means re-reading the database is the next thing to do.
	// Nothing else can be decided until a fresh observation exists.
	ActionObserve ActionKind = "observe"
	// ActionAuthor means the caller can write a declaration (a Mapping, relation
	// storage, or a reconciled mapping) without an Owner decision.
	ActionAuthor ActionKind = "author"
	// ActionAskOwner means the next step is a decision this caller cannot make.
	// Re-reading will never unblock it.
	ActionAskOwner ActionKind = "ask-owner"
	// ActionNone means nothing is outstanding for this object.
	ActionNone ActionKind = "none"
)

// NextAction is one object's next doable step, with who does it.
type NextAction struct {
	// Object is the table or relation.
	Object string `json:"object"`
	// Aspect is "tables" or "relations".
	Aspect string `json:"aspect"`
	// Stage is where the object is now.
	Stage string `json:"stage"`
	// Coverage is the state the coverage plan reported.
	Coverage string `json:"coverage"`
	// Action says who moves next.
	Action ActionKind `json:"action"`
	// Gate is the gate that is blocking, when one is.
	Gate GateKind `json:"gate,omitempty"`
	// Owner names the surface that carries the action, when the action is not
	// "none" and a surface exists.
	Owner []OwnerHandoff `json:"owner,omitempty"`
	// Reasons explains the action, in the order it was decided.
	Reasons []string `json:"reasons"`
}

// NextActionTotals counts actions. The counts sum to Actions.
type NextActionTotals struct {
	Actions  int `json:"actions"`
	Observe  int `json:"observe"`
	Author   int `json:"author"`
	AskOwner int `json:"askOwner"`
	None     int `json:"none"`
}

// NextActionsReport is the actionable slice for one observation.
type NextActionsReport struct {
	SchemaVersion string           `json:"schemaVersion"`
	Effect        string           `json:"effect"`
	Database      core.CanonicalID `json:"database"`
	Actions       []NextAction     `json:"actions"`
	Totals        NextActionTotals `json:"totals"`
	// ActionMeaning states, for each action, what it means and what it does not.
	ActionMeaning []ActionMeaning `json:"actionMeaning"`
	// AuthorityLimits states what this slice is not.
	AuthorityLimits []string `json:"authorityLimits"`
}

// ActionMeaning defines one action as this slice uses it.
type ActionMeaning struct {
	Action ActionKind `json:"action"`
	Means  string     `json:"means"`
	IsNot  string     `json:"isNot"`
}

var nextActionAuthorityLimits = []string{
	"next-actions-report-is-read-only-and-does-not-perform-the-action",
	"an-observe-action-is-not-evidence-that-a-re-read-would-change-the-answer",
	"an-author-action-does-not-authorize-writing-a-declaration",
	"an-ask-owner-action-is-not-an-owner-decision",
	"this-slice-does-not-schedule-or-order-the-work",
}

var nextActionMeanings = []ActionMeaning{
	{
		Action: ActionObserve,
		Means:  "the next thing to do is read the database again; the object's coverage cannot be decided from the current observation",
		IsNot:  "a promise that another read will advance the object",
	},
	{
		Action: ActionAuthor,
		Means:  "a caller can write a declaration that would move the object forward, without an Owner decision",
		IsNot:  "permission to write, and not evidence that the write is correct",
	},
	{
		Action: ActionAskOwner,
		Means:  "the next step is a decision about meaning that re-reading will never produce",
		IsNot:  "an Owner decision, and not proof the Owner has not already decided",
	},
	{
		Action: ActionNone,
		Means:  "no adoption step is outstanding for this object",
		IsNot:  "evidence that the object is correct, tested, or migrated",
	},
}

// BuildNextActions reduces the stage report to what a caller can act on now. It
// answers one question the stage report deliberately does not: for each object,
// is the next move a re-read, a declaration, or a decision?
//
// The reduction is deliberately not a prioritisation. Ordering work by impact
// would require knowing business criticality, which no observation in this
// repository carries; reporting an order would invent one.
func BuildNextActions(stages StageReport) NextActionsReport {
	out := NextActionsReport{
		SchemaVersion:   NextActionSchemaVersion,
		Effect:          "read-only",
		Database:        stages.Database,
		Actions:         []NextAction{},
		ActionMeaning:   append([]ActionMeaning(nil), nextActionMeanings...),
		AuthorityLimits: append([]string(nil), nextActionAuthorityLimits...),
	}
	for _, entry := range stages.Entries {
		out.Actions = append(out.Actions, nextActionFor(entry))
	}
	sort.SliceStable(out.Actions, func(i, j int) bool {
		// Group by who acts first, then by object, so a reader can take the
		// owner-free work without scanning the whole list.
		if out.Actions[i].Action != out.Actions[j].Action {
			return out.Actions[i].Action < out.Actions[j].Action
		}
		if out.Actions[i].Aspect != out.Actions[j].Aspect {
			return out.Actions[i].Aspect < out.Actions[j].Aspect
		}
		return out.Actions[i].Object < out.Actions[j].Object
	})
	out.Totals = countNextActions(out.Actions)
	return out
}

// nextActionFor decides one object's action from its stage entry.
func nextActionFor(entry StageEntry) NextAction {
	out := NextAction{
		Object:   entry.Object,
		Aspect:   entry.Aspect,
		Stage:    string(entry.Stage),
		Coverage: entry.Coverage,
		Gate:     entry.GateKind,
		Reasons:  []string{},
	}

	// An object the stage report could not place is not done: "verify" means the
	// observation could not decide, so another read is the only way forward. This
	// check must come before the finished-object check below, because an
	// undecidable entry has no next stage and no gate either, and treating that
	// absence as "nothing outstanding" would report undecidable coverage as
	// finished.
	if entry.Stage == releaseplan.PhaseVerify {
		out.Action = ActionObserve
		out.Reasons = append(out.Reasons, "coverage-could-not-be-decided-from-this-observation")
		out.Reasons = append(out.Reasons, "another-read-is-the-only-way-to-decide-it")
		return out
	}
	// A finished object has nothing outstanding.
	if entry.NextStage == "" && entry.GateKind == "" {
		out.Action = ActionNone
		out.Reasons = append(out.Reasons, "no-next-stage-and-no-gate")
		return out
	}
	// A gate only the Owner can satisfy is a decision, and re-reading will not
	// unblock it. This is the distinction GateNeedsOwnerDecision carries.
	if GateNeedsAnOwnerDecision(entry.GateKind) {
		out.Action = ActionAskOwner
		out.Reasons = append(out.Reasons, "the-gate-is-a-decision-about-meaning")
		out.Reasons = append(out.Reasons, "re-reading-will-not-satisfy-it")
		out.Owner = ownerForGate(entry.GateKind, entry.Aspect, entry.Object)
		return out
	}
	// Every other gate is closed by writing a declaration. The object is not
	// blocked on a read: it is blocked on work the caller can do.
	out.Action = ActionAuthor
	out.Reasons = append(out.Reasons, "the-gate-is-closed-by-an-authored-declaration")
	out.Owner = ownerForGate(entry.GateKind, entry.Aspect, entry.Object)
	return out
}

// ownerForGate names the surface that carries a gate, when one exists. The
// mapping is by gate, not by object, because the gate already says what is
// missing. GateAcceptedBusinessKey is an Owner decision, so it names no authoring
// surface: pointing at one would suggest the caller could write the answer.
func ownerForGate(kind GateKind, aspect, object string) []OwnerHandoff {
	switch kind {
	case GateAcceptedBusinessKey:
		return []OwnerHandoff{{
			Command:       commandKnowledgeDataDesignReview,
			CandidateKind: "business-identity",
			Carries:       "the accepted Data whose business key the Owner has not yet named",
			DoesNotCarry:  "the decision itself; naming the business key is the Owner's",
			Prerequisite: &HandoffPrerequisite{
				Command:          commandKnowledgeContext,
				Produces:         "-data-design-candidate-fingerprint",
				Why:              "the review command accepts a candidate only by fingerprint; run knowledge-context with -disclose data-design to read the candidate fingerprints and their evidenceRequirementFingerprint",
				ReachableFromCLI: true,
			},
			Followable: false,
			Arguments:  reviewArgumentsForObject(object),
		}}
	case GateColumnsReconciled, GateAcceptedDataAndMapping, GateAcceptedRelationAndStorage,
		GateAcceptedRelationDeclared, GateRelationStored:
		// All of these are observable by re-reading after the declaration is
		// fixed. The handoff names the catalog read AND where its answer goes:
		// this plan reads a saved snapshot, so a fresh read closes the loop only
		// when its output is handed back as -observed. Naming the read without
		// naming the return path would let a caller re-read and learn nothing.
		return []OwnerHandoff{{
			Command:      commandObservedSchemaRead,
			Carries:      "the gate that the next declaration must close, confirmed by a fresh read whose snapshot is handed back to `tei adoption-plan -observed <snapshot>`",
			DoesNotCarry: "the declaration itself; this slice never writes one",
			Followable:   true,
			Arguments: []HandoffArgument{
				{
					Flag:      "-observed",
					ValueFrom: "the fresh snapshot the catalog read writes; hand it back to adoption-plan -observed to re-place the object",
				},
			},
		}}
	}
	return nil
}

func countNextActions(actions []NextAction) NextActionTotals {
	total := NextActionTotals{Actions: len(actions)}
	for _, action := range actions {
		switch action.Action {
		case ActionObserve:
			total.Observe++
		case ActionAuthor:
			total.Author++
		case ActionAskOwner:
			total.AskOwner++
		case ActionNone:
			total.None++
		}
	}
	return total
}
