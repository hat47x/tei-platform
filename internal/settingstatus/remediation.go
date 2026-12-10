package settingstatus

// RemediationKind is the closed vocabulary of candidate actions for settings
// findings. A candidate is an action an operator or the declaration's owner
// takes; this read executes none of them.
type RemediationKind string

const (
	// RemediationProvideRequiredSetting means the deployment must state the
	// required setting before the generated application can start.
	RemediationProvideRequiredSetting RemediationKind = "provide-required-setting"
	// RemediationDeliverSecretThroughAllowedChannel means the secret must be
	// delivered through a channel the declaration permits (handle or file).
	RemediationDeliverSecretThroughAllowedChannel RemediationKind = "deliver-secret-through-allowed-channel"
	// RemediationFixDuplicateDeclaration means the declaration is wrong: one
	// setting or sheet is declared twice.
	RemediationFixDuplicateDeclaration RemediationKind = "fix-duplicate-setting-declaration"
	// RemediationRemoveOrDeclareValue means an observed value names either a
	// declared setting or nothing; leaving it undeclared is the current state.
	RemediationRemoveOrDeclareValue RemediationKind = "remove-or-declare-value"
)

// Remediation is one candidate action for one finding.
type Remediation struct {
	FindingKind FindingKind     `json:"findingKind"`
	Sheet       string          `json:"sheet,omitempty"`
	Setting     string          `json:"setting,omitempty"`
	Kind        RemediationKind `json:"kind"`
	Why         string          `json:"why"`
	Caveats     []string        `json:"caveats,omitempty"`
}

// Underived is one finding for which no action is proposed, with the fact that
// leaves it without one.
type Underived struct {
	FindingKind FindingKind `json:"findingKind"`
	Sheet       string      `json:"sheet,omitempty"`
	Setting     string      `json:"setting,omitempty"`
	Reason      string      `json:"reason"`
}

// RemediationReport answers every finding with either one candidate action or
// the fact that leaves it without one.
type RemediationReport struct {
	Candidates []Remediation `json:"candidates"`
	NotDerived []Underived   `json:"notDerived"`
	Note       string        `json:"note"`
	Unchecked  []string      `json:"unchecked"`
}

// Suggest derives candidate actions for the findings of one settings check.
//
// The candidates are operator or declaration actions, not commands this read
// runs. A finding with no action (the check could not run at all) is reported
// as underived with the reason. Every finding appears in exactly one list.
func Suggest(findings []Finding) RemediationReport {
	report := RemediationReport{
		Candidates: []Remediation{},
		NotDerived: []Underived{},
		Note:       "candidates are proposed actions for the deployment owner or the declaration's owner; this read changes neither",
		Unchecked: []string{
			"whether the deployment's configuration is actually changed as the candidate describes",
			"whether a stated value has the declared type",
			"whether the generated application starts with the resulting configuration",
		},
	}
	for _, finding := range findings {
		switch finding.Kind {
		case FindingMissingRequired:
			report.Candidates = append(report.Candidates, Remediation{
				FindingKind: finding.Kind, Sheet: finding.Sheet, Setting: finding.Setting,
				Kind: RemediationProvideRequiredSetting,
				Why:  "the declaration marks this setting required and the observation states no value, so the generated application would refuse to start",
				Caveats: []string{
					"which channel supplies the value is the deployment's decision",
					"this read cannot write the deployment's configuration or a secret store",
				},
			})
		case FindingSecretStatedNonSecretly:
			report.Candidates = append(report.Candidates, Remediation{
				FindingKind: finding.Kind, Sheet: finding.Sheet, Setting: finding.Setting,
				Kind: RemediationDeliverSecretThroughAllowedChannel,
				Why:  "the declaration marks this setting secret and the deployment's declared channel may not carry a secret",
				Caveats: []string{
					"the allowed channels are a handle and a mounted file; this read does not change the binding",
					"moving a secret changes where the deployment obtains it, which this read cannot observe",
				},
			})
		case FindingDuplicateDeclaration:
			report.Candidates = append(report.Candidates, Remediation{
				FindingKind: finding.Kind, Sheet: finding.Sheet, Setting: finding.Setting,
				Kind: RemediationFixDuplicateDeclaration,
				Why:  "one setting or sheet is declared twice, so the declaration itself must be corrected",
				Caveats: []string{
					"the change is a Source edit and goes through the accepted authoring path, not this read",
				},
			})
		case FindingUndeclaredValue:
			report.Candidates = append(report.Candidates, Remediation{
				FindingKind: finding.Kind, Sheet: finding.Sheet, Setting: finding.Setting,
				Kind: RemediationRemoveOrDeclareValue,
				Why:  "the observation states a value for a name no sheet declares",
				Caveats: []string{
					"the value may belong to another application in the same deployment; removing it is not automatic",
				},
			})
		default:
			report.NotDerived = append(report.NotDerived, Underived{
				FindingKind: finding.Kind, Sheet: finding.Sheet, Setting: finding.Setting,
				Reason: "the declaration could not be checked, so no action about the deployment's configuration can be derived until the declaration is readable",
			})
		}
	}
	if len(report.Candidates) == 0 && len(report.NotDerived) == 0 {
		report.Note = "no finding was reported, so no action is proposed; this says the check passed for the observed configuration, not that the deployment is healthy"
	}
	return report
}
