package artifact

import "fmt"

// PublicationRemediationKind is the closed vocabulary of candidate repairs for
// publication differences. It names an intent, never an executed effect.
type PublicationRemediationKind string

const (
	// PublicationRepublishSet means the declared repair is to publish the
	// current derived set again with the existing artifacts command. That
	// command writes files; this read does not run it.
	PublicationRepublishSet PublicationRemediationKind = "republish-artifact-set"
)

// PublicationRemediation is one candidate repair for one publication
// difference. It is a proposal derived from the comparison and the current set;
// it is not an authorization and not evidence that republishing succeeds.
type PublicationRemediation struct {
	DriftKind PublicationDriftKind       `json:"driftKind"`
	Subject   string                     `json:"subject"`
	Kind      PublicationRemediationKind `json:"kind"`
	// Why states the rule that produced this candidate.
	Why string `json:"why"`
	// Caveats name what applying this candidate does not establish.
	Caveats []string `json:"caveats,omitempty"`
}

// PublicationUnderived is one difference for which republishing is not
// proposed, with the current-set fact that leaves it without a candidate.
type PublicationUnderived struct {
	DriftKind PublicationDriftKind `json:"driftKind"`
	Subject   string               `json:"subject"`
	Reason    string               `json:"reason"`
}

// PublicationRemediationReport answers every publication difference with either
// one candidate or the fact that leaves it without one.
type PublicationRemediationReport struct {
	Candidates []PublicationRemediation `json:"candidates"`
	NotDerived []PublicationUnderived   `json:"notDerived"`
	Note       string                   `json:"note"`
	Unchecked  []string                 `json:"unchecked"`
}

// SuggestPublicationRemediation derives candidate repairs for the differences in
// one publication comparison.
//
// Republishing the current set is proposed only when the current derivation is
// publishable: it recorded no consistency findings, its manifest is complete,
// and no two artifacts want the same output file name. When the current set is
// not publishable, every difference is named as underived with the current-set
// fact that blocks it; publishing a set with findings or unresolved artifacts
// would publish gaps, which is not a repair.
//
// It writes nothing and publishes nothing. Every difference appears in exactly
// one of candidates and notDerived.
func SuggestPublicationRemediation(comparison PublicationComparison, current WorkspaceSet) PublicationRemediationReport {
	report := PublicationRemediationReport{
		Candidates: []PublicationRemediation{},
		NotDerived: []PublicationUnderived{},
		Note:       "candidates are proposals derived from the current artifact set; republishing writes files and is not done by this read",
		Unchecked: []string{
			"whether the republished directory is what a consumer actually serves",
			"whether files a consumer already copied are updated",
			"whether republishing succeeds: this read does not write or verify publication",
		},
	}
	if len(comparison.Drifts) == 0 {
		report.Note = "no difference was reported, so no repair is proposed; this says the compared sets agree, not that the publication or its consumers are healthy"
		return report
	}

	blocker := currentPublishBlocker(comparison, current)
	for _, drift := range comparison.Drifts {
		if blocker != "" {
			report.NotDerived = append(report.NotDerived, PublicationUnderived{
				DriftKind: drift.Kind,
				Subject:   drift.Subject,
				Reason:    blocker,
			})
			continue
		}
		report.Candidates = append(report.Candidates, PublicationRemediation{
			DriftKind: drift.Kind,
			Subject:   drift.Subject,
			Kind:      PublicationRepublishSet,
			Why:       "the published set and the current derivation differ; publishing the current set writes the declared artifacts and replaces or removes only unchanged files an earlier publication wrote; it is refused if a file under a name to be published was changed or was not written by a publication",
			Caveats: []string{
				"republishing replaces or removes files in the published directory; it does not update files a consumer already copied",
				"a successful publish does not establish that a consumer serves the new set, that the new set is accepted meaning, or that the difference was an incident",
			},
		})
	}
	return report
}

// currentPublishBlocker returns why the current set cannot be published, or the
// empty string when it can. The reasons are ordered so the first named cause is
// the one a reader should fix first.
func currentPublishBlocker(comparison PublicationComparison, current WorkspaceSet) string {
	for _, drift := range comparison.Drifts {
		if drift.Kind == PublicationFileNameCollision {
			return "two artifacts the current declaration produces want the same output file name; publishing such a set is refused, so the declaration must be changed before republishing"
		}
	}
	if len(current.Findings) > 0 {
		return fmt.Sprintf("the current derivation recorded %d consistency finding(s); publishing it would publish an inconsistent set", len(current.Findings))
	}
	if !current.Manifest.Complete {
		return "the current derivation has unresolved artifacts, so its manifest is not complete; publishing it would publish gaps"
	}
	return ""
}
