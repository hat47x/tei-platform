package threeelement

import (
	"fmt"
	"sort"
)

// Obligation regression: when a model changes, which verification obligations
// does the change add, remove, or change the status of?
//
// This is the 回帰試験 view of #4134. An obligation list alone cannot answer it:
// a model edit that silently drops a key attribute removes a check nobody will
// run again unless the removal is visible. The pairing therefore compares two
// DiscoverObligations reports and names every difference.
//
// What it must not be read as: that the change is safe, that the remaining
// obligations are sufficient, or that an empty difference proves equivalence.
// Two models can state the same obligations and still differ in ways this
// projection never looks at.

// ObligationChangeKind is the closed vocabulary of how one obligation differs
// between two models.
const (
	// ObligationChangeAdded: the after model states an obligation the before
	// model did not. A reviewer must decide whether the test it asks for exists.
	ObligationChangeAdded = "added"
	// ObligationChangeRemoved: the before model stated an obligation the after
	// model no longer does. The check it asked for may now go unperformed.
	ObligationChangeRemoved = "removed"
	// ObligationChangeStatus: the same obligation is stated by both, but its
	// status changed, so whether a test can settle it from the model alone
	// changed. This is not an add or a removal.
	ObligationChangeStatus = "status-changed"
)

var obligationChangeKindList = []string{
	ObligationChangeAdded, ObligationChangeRemoved, ObligationChangeStatus,
}

// ObligationChangeKinds returns the closed set of change kinds.
func ObligationChangeKinds() []string {
	return append([]string(nil), obligationChangeKindList...)
}

// ObligationChange is one difference between two models' obligation lists.
type ObligationChange struct {
	Kind        string `json:"kind"`        // one of ObligationChangeKinds()
	SubjectKind string `json:"subjectKind"` // the declaration's element kind
	SubjectID   string `json:"subjectId"`
	Detail      string `json:"detail,omitempty"`
	// ObligationKind is the kind of obligation this change is about, so a reader
	// can tell a lost uniqueness check from a lost relation check.
	ObligationKind string `json:"obligationKind"`
	// BeforeStatus and AfterStatus are present for a status change only. An added
	// obligation has no before status and a removed one has no after status, so
	// the fields stay empty rather than inventing a value.
	BeforeStatus string `json:"beforeStatus,omitempty"`
	AfterStatus  string `json:"afterStatus,omitempty"`
	// Claim is the after model's claim when there is one, else the before model's.
	// It is prose and is not part of the comparison; it is carried so a reviewer
	// can read what the change means without opening the model.
	Claim string `json:"claim,omitempty"`
}

// ObligationRegression is the read-only comparison of two models' obligations.
type ObligationRegression struct {
	SchemaVersion string                  `json:"schemaVersion"`
	BeforeID      string                  `json:"beforeId"`
	AfterID       string                  `json:"afterId"`
	Changes       []ObligationChange      `json:"changes"`
	Summary       ObligationChangeSummary `json:"summary"`
	// EmptyMeans is present only when Changes is empty.
	EmptyMeans      string   `json:"emptyMeans,omitempty"`
	NotCovered      []string `json:"notCovered"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// ObligationChangeSummary counts the differences, so a caller can tell an empty
// comparison from one it failed to read.
type ObligationChangeSummary struct {
	Total      int            `json:"total"`
	ByKind     map[string]int `json:"byKind"`
	ByStatusOf int            `json:"byStatusChange"`
}

// Obligation regression schema version, distinct from the model's own version.
const obligationRegressionSchemaVersion = "tei.three-element.obligation-regression/v0"

// What the regression does not judge. They are values, not prose.
const (
	// ObligationRegressionNotCoveredEquivalence: an empty change list is not a
	// proof that the two models are equivalent.
	ObligationRegressionNotCoveredEquivalence = "model-equivalence"
	// ObligationRegressionNotCoveredSufficiency: the comparison counts the
	// obligations the models state, not whether they are the right ones.
	ObligationRegressionNotCoveredSufficiency = "obligation-sufficiency"
	// ObligationRegressionNotCoveredTestExecution: nothing here runs a test, and
	// nothing here decides whether the test a change asks for already exists.
	ObligationRegressionNotCoveredTestExecution = "test-execution"
	// ObligationRegressionNotCoveredRuntime: no database or provider is read.
	ObligationRegressionNotCoveredRuntime = "runtime-state"
)

// obligationIdentity is the part of an obligation that decides whether two
// reports are about the same check. The claim text is deliberately excluded: it
// is prose, and a model edit that only rewords it must not look like a change to
// the check.
func obligationIdentity(o Obligation) string {
	return o.Kind + "\x00" + o.SubjectKind + "\x00" + o.SubjectID + "\x00" + o.Detail
}

// CompareObligations reports how the obligation list changed from before to after.
//
// The comparison is by declaration, not by text: the same check stated twice with
// different wording is one check. A status change is reported separately from an
// add or a removal, because the three lead a reviewer to different places.
func CompareObligations(before, after ThreeElementModel) ObligationRegression {
	beforeReport := DiscoverObligations(before)
	afterReport := DiscoverObligations(after)

	out := ObligationRegression{
		SchemaVersion: obligationRegressionSchemaVersion,
		BeforeID:      before.ModelID,
		AfterID:       after.ModelID,
		Changes:       []ObligationChange{},
		Summary: ObligationChangeSummary{
			ByKind: map[string]int{},
		},
		NotCovered: []string{
			ObligationRegressionNotCoveredEquivalence,
			ObligationRegressionNotCoveredSufficiency,
			ObligationRegressionNotCoveredTestExecution,
			ObligationRegressionNotCoveredRuntime,
		},
		AuthorityLimits: []string{
			"regression-reports-what-changed-in-the-obligation-list-not-what-is-safe",
			"an-empty-change-list-does-not-prove-the-models-are-equivalent",
			"a-removed-obligation-may-leave-a-check-unperformed",
			"the-comparison-does-not-run-a-test-and-does-not-decide-whether-one-exists",
			"claim-text-is-excluded-from-the-comparison-so-rewording-is-not-a-change",
		},
	}

	beforeByIdentity := map[string]Obligation{}
	for _, obligation := range beforeReport.Obligations {
		beforeByIdentity[obligationIdentity(obligation)] = obligation
	}
	afterByIdentity := map[string]Obligation{}
	for _, obligation := range afterReport.Obligations {
		afterByIdentity[obligationIdentity(obligation)] = obligation
	}

	// Removals first, then additions, then status changes: a reviewer reads what
	// was lost before what appeared.
	for identity, obligation := range beforeByIdentity {
		if _, ok := afterByIdentity[identity]; ok {
			continue
		}
		out.Changes = append(out.Changes, ObligationChange{
			Kind: ObligationChangeRemoved, ObligationKind: obligation.Kind,
			SubjectKind: obligation.SubjectKind, SubjectID: obligation.SubjectID,
			Detail: obligation.Detail, BeforeStatus: obligation.Status,
			Claim: obligation.Claim,
		})
	}
	for identity, obligation := range afterByIdentity {
		if _, ok := beforeByIdentity[identity]; ok {
			continue
		}
		out.Changes = append(out.Changes, ObligationChange{
			Kind: ObligationChangeAdded, ObligationKind: obligation.Kind,
			SubjectKind: obligation.SubjectKind, SubjectID: obligation.SubjectID,
			Detail: obligation.Detail, AfterStatus: obligation.Status,
			Claim: obligation.Claim,
		})
	}
	for identity, afterObligation := range afterByIdentity {
		beforeObligation, ok := beforeByIdentity[identity]
		if !ok || beforeObligation.Status == afterObligation.Status {
			continue
		}
		out.Changes = append(out.Changes, ObligationChange{
			Kind: ObligationChangeStatus, ObligationKind: afterObligation.Kind,
			SubjectKind: afterObligation.SubjectKind, SubjectID: afterObligation.SubjectID,
			Detail:       afterObligation.Detail,
			BeforeStatus: beforeObligation.Status, AfterStatus: afterObligation.Status,
			Claim: afterObligation.Claim,
		})
	}

	sort.SliceStable(out.Changes, func(i, j int) bool {
		a, b := out.Changes[i], out.Changes[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.ObligationKind != b.ObligationKind {
			return a.ObligationKind < b.ObligationKind
		}
		if a.SubjectKind != b.SubjectKind {
			return a.SubjectKind < b.SubjectKind
		}
		if a.SubjectID != b.SubjectID {
			return a.SubjectID < b.SubjectID
		}
		return a.Detail < b.Detail
	})

	out.Summary.Total = len(out.Changes)
	for _, change := range out.Changes {
		out.Summary.ByKind[change.Kind]++
	}
	out.Summary.ByStatusOf = out.Summary.ByKind[ObligationChangeStatus]
	if out.Summary.Total == 0 {
		out.EmptyMeans = "both models state the same obligations; this does not prove the models are equivalent"
	}
	return out
}

// DescribeObligationChange renders one change for a human reader, so a caller
// does not invent its own wording for the same fact.
func DescribeObligationChange(change ObligationChange) string {
	switch change.Kind {
	case ObligationChangeAdded:
		return fmt.Sprintf("+%s %s:%s %s", change.ObligationKind, change.SubjectKind, change.SubjectID, change.Claim)
	case ObligationChangeRemoved:
		return fmt.Sprintf("-%s %s:%s %s", change.ObligationKind, change.SubjectKind, change.SubjectID, change.Claim)
	case ObligationChangeStatus:
		return fmt.Sprintf("~%s %s:%s %s -> %s", change.ObligationKind, change.SubjectKind,
			change.SubjectID, change.BeforeStatus, change.AfterStatus)
	}
	return ""
}
