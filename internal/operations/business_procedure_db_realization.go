package operations

import (
	"sort"

	"tei/internal/businessprocedure"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/realization"
)

// BusinessProcedureDBRealizationSchemaVersion names the read-only answer shape
// that connects business-procedure steps to the DB realizations declared for
// the Pattern each step resolves to.
const BusinessProcedureDBRealizationSchemaVersion = "tei.business-procedure.db-realization/v0"

// Step statuses. A status says what this projection found in the declarations;
// it never authorizes the business step or binds the step's Effect, transaction
// or idempotency (those are the business-procedure and execution owners' words).
const (
	BusinessProcedureDBStepManual              = "manual-step"
	BusinessProcedureDBStepNoFunction          = "no-declared-function"
	BusinessProcedureDBStepUnresolved          = "unresolved-reference"
	BusinessProcedureDBStepReferenceNotDBQuery = "reference-not-db-query"
	BusinessProcedureDBStepBindingNotDeclared  = "binding-not-declared"
	BusinessProcedureDBStepNoRealization       = "no-declared-realization"
	BusinessProcedureDBStepBound               = "db-query-bound"
)

// BusinessProcedureDBRealizationForm is one declared execution form for the
// Query the step's Pattern is bound to.
type BusinessProcedureDBRealizationForm struct {
	Form     realization.DBExecutionForm `json:"form"`
	Callable string                      `json:"callable,omitempty"`
	Status   string                      `json:"status"`
	Reasons  []string                    `json:"reasons,omitempty"`
}

// BusinessProcedureDBRealizationTarget is one declared Pattern binding and the
// execution forms declared for its Contract Query.
type BusinessProcedureDBRealizationTarget struct {
	Application string                               `json:"application"`
	Pattern     string                               `json:"pattern"`
	Datasource  string                               `json:"datasource"`
	Database    core.CanonicalID                     `json:"database"`
	Contract    core.CanonicalID                     `json:"contract"`
	Query       core.LocalName                       `json:"query"`
	Provider    string                               `json:"provider"`
	Forms       []BusinessProcedureDBRealizationForm `json:"forms"`
}

// BusinessProcedureDBRealizationStep is one business step with its declared
// DB-realization view. It is a navigation projection: the procedure still owns
// the business meaning.
type BusinessProcedureDBRealizationStep struct {
	StepID        string                                 `json:"stepId"`
	Action        string                                 `json:"action,omitempty"`
	Realization   string                                 `json:"realization,omitempty"`
	Status        string                                 `json:"status"`
	ReferenceKind string                                 `json:"referenceKind,omitempty"`
	ReferenceID   string                                 `json:"referenceId,omitempty"`
	Targets       []BusinessProcedureDBRealizationTarget `json:"targets,omitempty"`
	Reasons       []string                               `json:"reasons,omitempty"`
}

// BusinessProcedureDBRealizationLimits are the fixed limits of this projection.
func BusinessProcedureDBRealizationLimits() []string {
	return []string{
		"projection-is-derived-and-read-only; it neither executes the procedure nor authorizes a step",
		"a-declared-execution-form-is-not-authorized-execution-and-no-Effect-transaction-or-idempotency-is-decided-here",
		"a-step-whose-reference-kind-is-not-an-application-pattern-is-not-bound-to-a-database-query-by-this-projection",
		"a-pattern-with-no-header-detail-binding-is-reported-as-binding-not-declared-instead-of-guessed",
	}
}

// DeriveBusinessProcedureDBRealizations maps the resolved steps of a
// business-procedure projection to the DB realizations declared for the
// Patterns they name.
func DeriveBusinessProcedureDBRealizations(steps []businessprocedure.StepView, world ir.World) []BusinessProcedureDBRealizationStep {
	stepsByID := make([]BusinessProcedureDBRealizationStep, 0, len(steps))
	seen := map[string]bool{}
	for _, step := range steps {
		if seen[step.ID] {
			continue
		}
		seen[step.ID] = true
		view := BusinessProcedureDBRealizationStep{
			StepID:      step.ID,
			Action:      step.Action,
			Realization: string(step.Realization),
		}
		switch {
		case step.Manual:
			view.Status = BusinessProcedureDBStepManual
			view.Reasons = []string{"manual-step-is-performed-by-a-person-and-has-no-database-query"}
		case step.UnresolvedFunction != nil:
			view.Status = BusinessProcedureDBStepUnresolved
			view.ReferenceKind = string(step.UnresolvedFunction.Kind)
			view.ReferenceID = step.UnresolvedFunction.ID
			view.Reasons = []string{"the-function-reference-did-not-resolve-to-one-declared-target"}
		case step.Function == nil:
			view.Status = BusinessProcedureDBStepNoFunction
			view.Reasons = []string{"the-step-declares-no-function"}
		default:
			view.ReferenceKind = string(step.Function.Kind)
			view.ReferenceID = step.Function.ID
			if step.Function.Kind != businessprocedure.ReferencePattern {
				view.Status = BusinessProcedureDBStepReferenceNotDBQuery
				view.Reasons = []string{"reference-kind-is-not-an-application-pattern-and-has-no-declared-header-detail-contract-query-binding"}
			} else {
				deriveBusinessProcedureTargets(&view, step.Function.ID, world)
			}
		}
		stepsByID = append(stepsByID, view)
	}
	sort.Slice(stepsByID, func(i, j int) bool { return stepsByID[i].StepID < stepsByID[j].StepID })
	return stepsByID
}

// deriveBusinessProcedureTargets fills the targets for a Pattern reference from
// the Workspace's header-detail bindings and the declared realizations.
func deriveBusinessProcedureTargets(view *BusinessProcedureDBRealizationStep, patternID string, world ir.World) {
	var bindings []realization.HeaderDetailContractQueryBinding
	for _, binding := range world.HeaderDetailContractQueryBindings {
		if string(binding.Pattern) != patternID {
			continue
		}
		bindings = append(bindings, binding)
	}
	sort.Slice(bindings, func(i, j int) bool {
		if bindings[i].Target.Database != bindings[j].Target.Database {
			return bindings[i].Target.Database < bindings[j].Target.Database
		}
		if bindings[i].Target.Contract != bindings[j].Target.Contract {
			return bindings[i].Target.Contract < bindings[j].Target.Contract
		}
		return bindings[i].Target.Query < bindings[j].Target.Query
	})
	if len(bindings) == 0 {
		view.Status = BusinessProcedureDBStepBindingNotDeclared
		view.Reasons = []string{"no-header-detail-contract-query-binding-names-this-pattern"}
		return
	}
	for _, binding := range bindings {
		target := BusinessProcedureDBRealizationTarget{
			Application: string(binding.Application),
			Pattern:     string(binding.Pattern),
			Datasource:  string(binding.Datasource),
			Database:    binding.Target.Database,
			Contract:    binding.Target.Contract,
			Query:       binding.Target.Query,
		}
		forms := declaredFormsForTarget(world, binding.Target)
		if len(forms) == 0 {
			target.Forms = nil
		} else {
			target.Forms = forms
		}
		view.Targets = append(view.Targets, target)
	}
	hasForms := false
	for _, target := range view.Targets {
		if len(target.Forms) > 0 {
			hasForms = true
		}
	}
	if hasForms {
		view.Status = BusinessProcedureDBStepBound
		return
	}
	view.Status = BusinessProcedureDBStepNoRealization
	view.Reasons = []string{"the-bound-contract-query-has-no-declared-realization"}
}

// declaredFormsForTarget derives the forms the Workspace declares for one
// Contract Query and provider pair, reusing the same candidate classification
// the plan projection uses.
func declaredFormsForTarget(world ir.World, target realization.ContractQueryTarget) []BusinessProcedureDBRealizationForm {
	surface := DeriveDBRealizationPlans(world, string(target.Database), string(target.Query), "")
	var out []BusinessProcedureDBRealizationForm
	for _, plan := range surface.Plans {
		if plan.Database != target.Database || plan.Contract != target.Contract || plan.Query != target.Query {
			continue
		}
		for _, candidate := range plan.Candidates {
			form := BusinessProcedureDBRealizationForm{
				Form:    candidate.Form,
				Status:  candidate.Status,
				Reasons: candidate.Reasons,
			}
			if candidate.Callable != nil {
				form.Callable = candidate.Callable.Identity()
			}
			out = append(out, form)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Form != out[j].Form {
			return out[i].Form < out[j].Form
		}
		return out[i].Callable < out[j].Callable
	})
	return out
}
