package modelcases

import (
	"fmt"
	"sort"

	"tei/internal/core"
)

// ProcedureContext is the read-only projection of one business procedure the
// caller read. It carries only what links a case to a step: the step identities,
// their wording and realization, and the rule identities a step names. The
// procedure's own meaning is not restated here.
type ProcedureContext struct {
	ProcedureID   string                   `json:"procedureId"`
	Name          string                   `json:"name,omitempty"`
	Application   string                   `json:"application,omitempty"`
	TriggerStatus string                   `json:"triggerStatus,omitempty"`
	ActorStatus   string                   `json:"actorStatus,omitempty"`
	Steps         []ProcedureStepContext   `json:"steps"`
	Branches      []ProcedureBranchContext `json:"branches,omitempty"`
}

// ProcedureStepContext is one step of a procedure projection.
type ProcedureStepContext struct {
	ID          string   `json:"id"`
	Action      string   `json:"action,omitempty"`
	Realization string   `json:"realization,omitempty"`
	RuleIDs     []string `json:"ruleIds,omitempty"`
}

// ProcedureBranchContext is one branch a procedure states at a step.
type ProcedureBranchContext struct {
	ID      string `json:"id"`
	Label   string `json:"label,omitempty"`
	OnStep  string `json:"onStep,omitempty"`
	Outcome string `json:"outcome,omitempty"`
}

// ProcedureSummary is the procedure's part in one answer: which steps name a
// rule, and which named rules the generation could not exercise.
type ProcedureSummary struct {
	ProcedureID   string                   `json:"procedureId"`
	Name          string                   `json:"name,omitempty"`
	Application   string                   `json:"application,omitempty"`
	TriggerStatus string                   `json:"triggerStatus,omitempty"`
	ActorStatus   string                   `json:"actorStatus,omitempty"`
	Steps         []ProcedureStepSummary   `json:"steps"`
	Branches      []ProcedureBranchContext `json:"branches,omitempty"`
}

// ProcedureStepSummary is one step's linkage to the generated cases.
type ProcedureStepSummary struct {
	ID               string   `json:"id"`
	Action           string   `json:"action,omitempty"`
	Realization      string   `json:"realization,omitempty"`
	RuleIDs          []string `json:"ruleIds,omitempty"`
	RulesWithoutCase []string `json:"rulesWithoutCase,omitempty"`
}

// linkProcedures attaches procedure step identities to the cases of the rules
// they name, and reports the steps whose named rules no case exercises.
func linkProcedures(procedures []ProcedureContext, datasets []Dataset, facts workspaceFacts) ([]ProcedureSummary, []Finding) {
	var summaries []ProcedureSummary
	var findings []Finding

	// The cases are addressed by the rule they exercise.
	casesByRule := map[string][]*Case{}
	for datasetIndex := range datasets {
		for caseIndex := range datasets[datasetIndex].Cases {
			c := &datasets[datasetIndex].Cases[caseIndex]
			if c.Subject == "" {
				continue
			}
			casesByRule[c.Subject] = append(casesByRule[c.Subject], c)
		}
	}

	for _, procedure := range procedures {
		summary := ProcedureSummary{
			ProcedureID:   procedure.ProcedureID,
			Name:          procedure.Name,
			Application:   procedure.Application,
			TriggerStatus: procedure.TriggerStatus,
			ActorStatus:   procedure.ActorStatus,
			Steps:         []ProcedureStepSummary{},
			Branches:      procedure.Branches,
		}
		stepByID := map[string]ProcedureStepContext{}
		for _, step := range procedure.Steps {
			stepByID[step.ID] = step
			stepSummary := ProcedureStepSummary{
				ID:          step.ID,
				Action:      step.Action,
				Realization: step.Realization,
				RuleIDs:     step.RuleIDs,
			}
			for _, ruleID := range step.RuleIDs {
				cases := casesByRule[ruleID]
				if len(cases) == 0 {
					stepSummary.RulesWithoutCase = append(stepSummary.RulesWithoutCase, ruleID)
					findings = append(findings, Finding{
						Code:     FindingProcedureStepRuleWithoutCase,
						Severity: SeverityWarning,
						Subject:  procedure.ProcedureID + "/" + step.ID,
						Message:  stepWithoutCaseMessage(procedure, step, ruleID, facts),
					})
					continue
				}
				for _, c := range cases {
					if !containsString(c.ProcedureSteps, step.ID) {
						c.ProcedureSteps = append(c.ProcedureSteps, step.ID)
					}
				}
			}
			summary.Steps = append(summary.Steps, stepSummary)
		}
		// A branch states an outcome at a step. The generator's cases exercise
		// the step's rules, not the branch decision: no declaration links the
		// outcome to a rule answer, so the branch is named rather than claimed.
		for _, branch := range procedure.Branches {
			onStep := branch.OnStep
			if onStep == "" {
				onStep = "a step this projection does not name"
			} else if _, known := stepByID[branch.OnStep]; !known {
				onStep = branch.OnStep + " (not a step of this procedure)"
			}
			findings = append(findings, Finding{
				Code:     FindingProcedureBranchNotLinked,
				Severity: SeverityInfo,
				Subject:  procedure.ProcedureID + "/" + branch.ID,
				Message: fmt.Sprintf("the procedure states branch %q (%s) at step %s; no declaration links that outcome to a rule answer, so the generated cases exercise the step's rules and not the branch decision",
					branch.ID, branch.Outcome, onStep),
			})
		}
		if procedure.TriggerStatus == "candidate" || procedure.ActorStatus == "candidate" {
			findings = append(findings, Finding{
				Code:     FindingProcedureMeaningNotAccepted,
				Severity: SeverityInfo,
				Subject:  procedure.ProcedureID,
				Message: fmt.Sprintf("the procedure's trigger status is %q and its actor status is %q; the projection says the procedure's meaning is a candidate and this answer does not treat it as accepted",
					procedure.TriggerStatus, procedure.ActorStatus),
			})
		}
		summaries = append(summaries, summary)
	}
	// Stable order: the caller's order is kept, and the branches are ordered by
	// the procedure's own declaration order.
	for index := range summaries {
		sort.SliceStable(summaries[index].Steps, func(i, j int) bool { return summaries[index].Steps[i].ID < summaries[index].Steps[j].ID })
	}
	return summaries, findings
}

// stepWithoutCaseMessage says why a step's named rule has no case.
func stepWithoutCaseMessage(procedure ProcedureContext, step ProcedureStepContext, ruleID string, facts workspaceFacts) string {
	rule, known := facts.ruleByID[core.CanonicalID(ruleID)]
	if !known {
		return fmt.Sprintf("the procedure step %s names rule %s, which the loaded model does not declare; the case is not generated for another model",
			step.ID, ruleID)
	}
	_ = rule
	return fmt.Sprintf("the procedure step %s names rule %s, but this generator derived no case for it; see the rule's own RULE_NOT_DERIVED finding for why",
		step.ID, ruleID)
}

// containsString reports whether one list already holds the value.
func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
