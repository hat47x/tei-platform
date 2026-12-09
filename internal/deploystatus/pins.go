package deploystatus

import (
	"fmt"
	"sort"

	deploymentdurable "tei/internal/deployment/durable"
)

// PinDriftKind classifies one difference between the implementation set a
// durable run is pinned to and the implementation set the current declaration
// resolves.
type PinDriftKind string

const (
	// PinDriftPluginLockMoved means the run recorded a plugin-lock fingerprint
	// and the current declaration's lock resolves to another fingerprint.
	PinDriftPluginLockMoved PinDriftKind = "plugin-lock-pin-moved"
	// PinDriftRuntimePolicyMoved means the run recorded a runtime-policy
	// fingerprint and the current declaration's policy resolves to another
	// fingerprint.
	PinDriftRuntimePolicyMoved PinDriftKind = "runtime-policy-pin-moved"
	// PinDriftRunUnpinned means the run records no pin at all (a legacy or
	// malformed run), so its place in the current declaration cannot be
	// checked. It is not "pinned to nothing".
	PinDriftRunUnpinned PinDriftKind = "run-has-no-pins"
)

// PinDrift is one difference between the run's pins and the current
// declaration's resolved fingerprints.
type PinDrift struct {
	Kind PinDriftKind `json:"kind"`
	// Recorded and Current name the fingerprints on both sides. For
	// PinDriftRunUnpinned both are empty and Reason explains the gap.
	Recorded string `json:"recorded,omitempty"`
	Current  string `json:"current,omitempty"`
	Reason   string `json:"reason"`
}

// PinObservation is the current side of a pin comparison: the fingerprints a
// caller resolved from the current declaration. Checked says whether they were
// resolved at all; an empty observation is not a mismatch.
type PinObservation struct {
	Checked                  bool
	PluginLockFingerprint    string
	RuntimePolicyFingerprint string
}

// PinReport states whether a durable run is pinned to the implementation set
// the current declaration resolves to. It is not a resume, a run start or an
// authorization.
type PinReport struct {
	Checked bool `json:"checked"`
	// RunPinned reports whether the run records any pin. An unpinned run has
	// no recorded side to compare.
	RunPinned                bool       `json:"runPinned"`
	RunPluginLockFingerprint string     `json:"runPluginLockFingerprint,omitempty"`
	CurrentPluginLock        string     `json:"currentPluginLockFingerprint,omitempty"`
	RunRuntimePolicy         string     `json:"runRuntimePolicyFingerprint,omitempty"`
	CurrentRuntimePolicy     string     `json:"currentRuntimePolicyFingerprint,omitempty"`
	Drifts                   []PinDrift `json:"drifts"`
	Note                     string     `json:"note"`
	Unchecked                []string   `json:"unchecked"`
}

// ComparePins compares the implementation set a run is pinned to with the
// fingerprints resolved from the current declaration.
//
// A run whose plugin lock or runtime policy moved cannot be continued under the
// current declaration: the deployment commands refuse to resume or dispatch it
// until the decision is explicit. This comparison states that fact; it does not
// decide what the operator does next.
//
// It reads only the run and the supplied observation; it resolves nothing,
// loads no plugin and writes nothing. An unchecked observation yields no drift:
// "not compared" is not "matches".
func ComparePins(run deploymentdurable.Run, observation PinObservation) PinReport {
	report := PinReport{
		Checked: observation.Checked,
		Drifts:  []PinDrift{},
		Note:    "this comparison states whether the run is pinned to the implementation set the current declaration resolves; it does not resume, dispatch, start or authorize a run, and a matching pin does not establish that the environment is healthy",
		Unchecked: []string{
			"whether a host loaded or installed the plugins either side names",
			"whether the supplied plugin lock is current or authorized",
			"whether starting or resuming a run is acceptable for the business",
		},
	}
	if !observation.Checked {
		report.Note = "no current plugin lock was supplied, so the run's pins were not compared with the current declaration; this is not a match"
		report.Unchecked = append(report.Unchecked,
			"whether the run's pinned implementation set matches the current declaration (no plugin lock was supplied)")
		return report
	}
	report.RunPinned = run.PluginLockFingerprint != "" || run.RuntimePolicyFingerprint != ""
	report.RunPluginLockFingerprint = run.PluginLockFingerprint
	report.CurrentPluginLock = observation.PluginLockFingerprint
	report.RunRuntimePolicy = run.RuntimePolicyFingerprint
	report.CurrentRuntimePolicy = observation.RuntimePolicyFingerprint
	if !report.RunPinned {
		report.Drifts = append(report.Drifts, PinDrift{
			Kind: PinDriftRunUnpinned,
			Reason: fmt.Sprintf(
				"the run (formatVersion %d) records no plugin lock or runtime policy fingerprint, so it cannot be checked against the current declaration",
				run.FormatVersion),
		})
		return report
	}
	if run.PluginLockFingerprint != "" && observation.PluginLockFingerprint == "" {
		report.Unchecked = append(report.Unchecked,
			"whether the run's plugin-lock pin matches: the supplied lock resolved no plugin-lock fingerprint")
	}
	if run.RuntimePolicyFingerprint != "" && observation.RuntimePolicyFingerprint == "" {
		report.Unchecked = append(report.Unchecked,
			"whether the run's runtime-policy pin matches: the supplied lock resolved no runtime-policy fingerprint")
	}
	if run.PluginLockFingerprint != "" && observation.PluginLockFingerprint != "" && run.PluginLockFingerprint != observation.PluginLockFingerprint {
		report.Drifts = append(report.Drifts, PinDrift{
			Kind:     PinDriftPluginLockMoved,
			Recorded: run.PluginLockFingerprint,
			Current:  observation.PluginLockFingerprint,
			Reason:   "the current declaration's plugin lock resolves to another fingerprint than the run recorded",
		})
	}
	if run.RuntimePolicyFingerprint != "" && observation.RuntimePolicyFingerprint != "" && run.RuntimePolicyFingerprint != observation.RuntimePolicyFingerprint {
		report.Drifts = append(report.Drifts, PinDrift{
			Kind:     PinDriftRuntimePolicyMoved,
			Recorded: run.RuntimePolicyFingerprint,
			Current:  observation.RuntimePolicyFingerprint,
			Reason:   "the current declaration's runtime policy resolves to another fingerprint than the run recorded",
		})
	}
	sort.Slice(report.Drifts, func(i, j int) bool { return report.Drifts[i].Kind < report.Drifts[j].Kind })
	return report
}

// PinRemediationKind is the closed vocabulary of candidate actions for pin
// differences.
type PinRemediationKind string

const (
	// PinRemediationStartNewRun means the declared repair is to start a new
	// durable run under the current declaration. It is an explicit operator
	// decision; this read does not start it.
	PinRemediationStartNewRun PinRemediationKind = "start-new-deployment-run"
)

// PinRemediation is one candidate action for one pin difference.
type PinRemediation struct {
	DriftKind PinDriftKind       `json:"driftKind"`
	Kind      PinRemediationKind `json:"kind"`
	Why       string             `json:"why"`
	Caveats   []string           `json:"caveats,omitempty"`
}

// PinUnderived is one difference for which no action is proposed.
type PinUnderived struct {
	DriftKind PinDriftKind `json:"driftKind"`
	Reason    string       `json:"reason"`
}

// PinRemediationReport answers every pin drift with either one candidate or the
// fact that leaves it without one.
type PinRemediationReport struct {
	Candidates []PinRemediation `json:"candidates"`
	NotDerived []PinUnderived   `json:"notDerived"`
	Note       string           `json:"note"`
	Unchecked  []string         `json:"unchecked"`
}

// SuggestPinRemediation derives candidate actions for the pin differences of
// one comparison. The candidate is always a new run: the existing run cannot be
// continued under the current declaration, and this read does not choose a run
// ID, an observation or a moment to start it.
func SuggestPinRemediation(report PinReport, run deploymentdurable.Run) PinRemediationReport {
	out := PinRemediationReport{
		Candidates: []PinRemediation{},
		NotDerived: []PinUnderived{},
		Note:       "candidates are proposed operator actions; this read starts and resumes no run",
		Unchecked: []string{
			"whether a new run's actions are safe to repeat",
			"whether the operator accepts the current declaration as the one to run",
			"whether the old run's recorded history is required for the decision",
		},
	}
	if !report.Checked {
		out.Note = "the pins were not compared, so no action is proposed; supplying the current plugin lock enables the comparison"
		return out
	}
	if len(report.Drifts) == 0 {
		out.Note = "the run and the current declaration resolve to the same pins, so no action is proposed; this does not establish that the run may be resumed for the business"
		return out
	}
	for _, drift := range report.Drifts {
		out.Candidates = append(out.Candidates, PinRemediation{
			DriftKind: drift.Kind,
			Kind:      PinRemediationStartNewRun,
			Why:       fmt.Sprintf("the run (%s@%s) is pinned to an implementation set the current declaration does not resolve; a new run records the current pins", run.SolutionID, run.SolutionVersion),
			Caveats: []string{
				"starting a new run is an explicit operator decision; this read does not choose the run ID, observation or moment",
				"the run's history is retained; it is not rewritten to the new pins",
				"whether repeating the run's actions is safe is not established here",
			},
		})
	}
	return out
}
