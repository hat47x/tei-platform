package writingprobe

import (
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
)

// The writing domain's own reader, for the hand-off records the Cultural
// Substrate Weaving workflow produces. The shape is that domain's, not the game
// domain's: inputs, runs, fragments and author decisions instead of ticks,
// actors and events.
//
// The enumeration sources are the workflow's SKILL.md distinctions, the way the
// game domain's enumeration sources were the game's own constants.

// Attributions are the four labels a human gives a fragment.
var Attributions = []string{
	"source_material",
	"generated_proposal",
	"contact_reading",
	"author_stated",
}

// DecisionKinds are the four things an author can decide about a fragment.
var DecisionKinds = []string{"adopt", "reject", "hold", "unresolved"}

// Handoff is one hand-off document: the materials, runs, fragments and
// decisions of a writing workflow.
type Handoff struct {
	Schema      string       `json:"schema"`
	StudyInputs []StudyInput `json:"study_inputs"`
	Runs        []StudyRun   `json:"runs"`
	Fragments   []Fragment   `json:"fragments"`
	Decisions   []Decision   `json:"decisions"`
}

// StudyInput is one material handed to a run.
type StudyInput struct {
	InputID        string `json:"input_id"`
	SourceRevision string `json:"source_revision"`
	ContentSha256  string `json:"content_sha256"`
	Ordinal        int64  `json:"ordinal"`
}

// StudyRun is one independent run of one model.
type StudyRun struct {
	RunID              string `json:"run_id"`
	ModelRef           string `json:"model_ref"`
	HarnessRef         string `json:"harness_ref"`
	IndependentContext bool   `json:"independent_context"`
	StartedAt          string `json:"started_at"`
}

// Fragment is one fragment the author chose to hand off.
type Fragment struct {
	FragmentID   string `json:"fragment_id"`
	StudyInputID string `json:"study_input_id"`
	RunID        string `json:"run_id"`
	Ordinal      int64  `json:"ordinal"`
	Attribution  string `json:"attribution"`
	BodySha256   string `json:"body_sha256"`
}

// Decision is one author decision.
type Decision struct {
	DecisionID string `json:"decision_id"`
	FragmentID string `json:"fragment_id"`
	Decision   string `json:"decision"`
	AuthorRef  string `json:"author_ref"`
	DecidedAt  string `json:"decided_at"`
}

// Finding is one statement about a hand-off. It is a report, never a repair.
type Finding struct {
	Code    string
	Subject string
	Detail  string
}

// Finding codes.
const (
	FindingAttributionUnrecorded = "ATTRIBUTION_UNRECORDED"
	FindingDecisionUnrecorded    = "DECISION_UNRECORDED"
	FindingOrdinalOutOfRange     = "ORDINAL_OUT_OF_RANGE"
)

// DecodeHandoff reads one hand-off document.
func DecodeHandoff(data []byte) (Handoff, error) {
	var handoff Handoff
	if err := json.Unmarshal(data, &handoff); err != nil {
		return Handoff{}, fmt.Errorf("hand-off is not JSON: %w", err)
	}
	if handoff.Schema == "" {
		return Handoff{}, fmt.Errorf("hand-off states no schema")
	}
	return handoff, nil
}

// OrdinalReadings returns, per fragment, the ordinal the record states, as an
// exact decimal. A reading the rule will decide on.
func OrdinalReadings(handoff Handoff) map[string]*big.Rat {
	readings := make(map[string]*big.Rat, len(handoff.Fragments))
	for _, fragment := range handoff.Fragments {
		readings[fragment.FragmentID] = big.NewRat(fragment.Ordinal, 1)
	}
	return readings
}

// AttributionsOutsideEnumeration reports fragments whose label the workflow's
// own distinction set does not list.
func AttributionsOutsideEnumeration(handoff Handoff) []Finding {
	recorded := map[string]bool{}
	for _, attribution := range Attributions {
		recorded[attribution] = true
	}
	var findings []Finding
	for _, fragment := range handoff.Fragments {
		if recorded[fragment.Attribution] {
			continue
		}
		findings = append(findings, Finding{
			Code:    FindingAttributionUnrecorded,
			Subject: fragment.FragmentID,
			Detail:  fmt.Sprintf("attribution %q is not in the workflow's four distinctions", fragment.Attribution),
		})
	}
	return sortFindings(findings)
}

// DecisionsOutsideEnumeration reports decisions whose kind the workflow's own
// set does not list.
func DecisionsOutsideEnumeration(handoff Handoff) []Finding {
	recorded := map[string]bool{}
	for _, decision := range DecisionKinds {
		recorded[decision] = true
	}
	var findings []Finding
	for _, decision := range handoff.Decisions {
		if recorded[decision.Decision] {
			continue
		}
		findings = append(findings, Finding{
			Code:    FindingDecisionUnrecorded,
			Subject: decision.DecisionID,
			Detail:  fmt.Sprintf("decision %q is not in the workflow's four kinds", decision.Decision),
		})
	}
	return sortFindings(findings)
}

// OrdinalsOutside reports fragments whose ordinal falls outside the closed
// interval the rule names. The interval is the caller's, because the
// declaration cannot state one.
func OrdinalsOutside(readings map[string]*big.Rat, low, high *big.Rat) []Finding {
	var findings []Finding
	for subject, value := range readings {
		if value == nil {
			continue
		}
		if value.Cmp(low) >= 0 && value.Cmp(high) <= 0 {
			continue
		}
		findings = append(findings, Finding{
			Code:    FindingOrdinalOutOfRange,
			Subject: subject,
			Detail:  fmt.Sprintf("ordinal %s is outside [%s, %s]", value.RatString(), low.RatString(), high.RatString()),
		})
	}
	return sortFindings(findings)
}

func sortFindings(findings []Finding) []Finding {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Code != findings[j].Code {
			return findings[i].Code < findings[j].Code
		}
		return findings[i].Subject < findings[j].Subject
	})
	return findings
}
