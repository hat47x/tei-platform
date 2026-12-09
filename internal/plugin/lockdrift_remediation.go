package plugin

import "tei/internal/core"

// LockRemediationKind is the closed vocabulary of candidate repairs for Plugin
// Lock differences. It names an intent, never an executed effect.
type LockRemediationKind string

const (
	// LockRemediationIssueNewLock means the declared repair is to issue a new
	// Plugin Lock from the current declaration. That records the current pins;
	// this read does not issue or apply it.
	LockRemediationIssueNewLock LockRemediationKind = "issue-new-plugin-lock"
)

// LockRemediation is one candidate repair for one lock difference. It is a
// proposal derived from the comparison; it is not an authorization and not
// evidence that a host will load the new pins.
type LockRemediation struct {
	DriftKind LockDriftKind       `json:"driftKind"`
	Plugin    core.CanonicalID    `json:"plugin,omitempty"`
	Kind      LockRemediationKind `json:"kind"`
	Why       string              `json:"why"`
	Caveats   []string            `json:"caveats,omitempty"`
}

// LockUnderived is one difference for which issuing a new lock is not proposed,
// with the fact that leaves it without a candidate.
type LockUnderived struct {
	DriftKind LockDriftKind    `json:"driftKind"`
	Plugin    core.CanonicalID `json:"plugin,omitempty"`
	Reason    string           `json:"reason"`
}

// LockRemediationReport answers every lock difference with either one candidate
// or the fact that leaves it without one.
type LockRemediationReport struct {
	Candidates []LockRemediation `json:"candidates"`
	NotDerived []LockUnderived   `json:"notDerived"`
	Note       string            `json:"note"`
	Unchecked  []string          `json:"unchecked"`
}

// SuggestLockRemediation derives candidate repairs for the differences in one
// lock comparison.
//
// Issuing a new lock is proposed only when the current declaration resolves: a
// lock issued from an unresolved declaration would record a selection that does
// not exist. Every difference then gets one candidate; a difference is a reason
// to issue a new lock, not a reason to change the declaration.
//
// It issues nothing. Every difference appears in exactly one of candidates and
// notDerived.
func SuggestLockRemediation(report LockDriftReport) LockRemediationReport {
	out := LockRemediationReport{
		Candidates: []LockRemediation{},
		NotDerived: []LockUnderived{},
		Note:       "candidates are proposals derived from the current declaration; issuing a lock writes a configuration and is not done by this read",
		Unchecked: []string{
			"whether a host loads, installs or enables the pins a new lock would record",
			"whether the packages or artifacts behind the new pins exist",
			"whether a deployment run pinned to the old lock would accept the new one",
		},
	}
	if len(report.Drifts) == 0 {
		out.Note = "no difference was reported, so no repair is proposed; this says the lock and the current selection agree, not that the host state is healthy"
		return out
	}
	if report.Status == LockStatusUnresolved || !report.Current.Resolved {
		for _, drift := range report.Drifts {
			reason := "the current declaration does not resolve a selection, so a lock issued now would record no current pins"
			if drift.Kind == LockDriftSelectionUnresolved && drift.Reason != "" {
				reason = "the current declaration does not resolve a selection: " + drift.Reason
			}
			out.NotDerived = append(out.NotDerived, LockUnderived{
				DriftKind: drift.Kind,
				Plugin:    drift.Plugin,
				Reason:    reason,
			})
		}
		out.Note = "the current selection does not resolve, so no repair is proposed until the declaration resolves"
		return out
	}
	for _, drift := range report.Drifts {
		out.Candidates = append(out.Candidates, LockRemediation{
			DriftKind: drift.Kind,
			Plugin:    drift.Plugin,
			Kind:      LockRemediationIssueNewLock,
			Why:       "the lock and the current declaration's selection differ; issuing a new lock records the current pins",
			Caveats: []string{
				"a new lock is an explicit configuration change; this read does not issue or replace the lock",
				"plugin-lock -plugin-lock is a reissue and refuses changed pins by design; a new lock is issued without a previous lock",
				"a lock records configuration, not what a host installed, enabled or loaded",
			},
		})
	}
	return out
}
