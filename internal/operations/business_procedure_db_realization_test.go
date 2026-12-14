package operations

import (
	"strings"
	"testing"

	"tei/internal/businessprocedure"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/realization"
)

func businessProcedureStep(id string, realization businessprocedure.Realization, manual bool, function *businessprocedure.Reference) businessprocedure.StepView {
	step := businessprocedure.StepView{
		ID:          id,
		Action:      "action-" + id,
		Realization: realization,
		Manual:      manual,
	}
	if function != nil {
		if function.ID == "unresolved.pattern" {
			step.UnresolvedFunction = function
		} else {
			step.Function = &businessprocedure.ResolvedReference{Kind: function.Kind, ID: function.ID}
		}
	}
	return step
}

func TestBusinessProcedureDBRealizationsMapPatternSteps(t *testing.T) {
	world := dbRealizationPlanFixture()
	world.HeaderDetailContractQueryBindings = []realization.HeaderDetailContractQueryBinding{{
		Application: "order_entry",
		Pattern:     "order_entry.order_lines",
		Datasource:  "sales",
		Target: realization.ContractQueryTarget{
			Database: "master_data",
			Contract: "master_data.customer",
			Query:    "find_by_id",
		},
		CoversRelation: "sales.order.lines",
	}}
	steps := []businessprocedure.StepView{
		businessProcedureStep("A01", businessprocedure.RealizationManual, true, nil),
		businessProcedureStep("A02", businessprocedure.RealizationApplication, false, &businessprocedure.Reference{Kind: businessprocedure.ReferencePattern, ID: "order_entry.order_lines"}),
		businessProcedureStep("A03", businessprocedure.RealizationApplication, false, &businessprocedure.Reference{Kind: businessprocedure.ReferencePattern, ID: "order_entry.order_record"}),
		businessProcedureStep("A04", businessprocedure.RealizationSystem, false, &businessprocedure.Reference{Kind: businessprocedure.ReferenceValidation, ID: "sales.order_line.quantity_positive"}),
		businessProcedureStep("A05", businessprocedure.RealizationApplication, false, &businessprocedure.Reference{Kind: businessprocedure.ReferencePattern, ID: "unresolved.pattern"}),
		businessProcedureStep("A06", businessprocedure.RealizationApplication, false, nil),
	}
	stepsByID := map[string]BusinessProcedureDBRealizationStep{}
	for _, step := range DeriveBusinessProcedureDBRealizations(steps, world) {
		stepsByID[step.StepID] = step
	}
	if stepsByID["A01"].Status != BusinessProcedureDBStepManual {
		t.Fatalf("manual step status changed: %#v", stepsByID["A01"])
	}
	if stepsByID["A02"].Status != BusinessProcedureDBStepBound || len(stepsByID["A02"].Targets) != 1 {
		t.Fatalf("bound pattern step changed: %#v", stepsByID["A02"])
	}
	target := stepsByID["A02"].Targets[0]
	if target.Database != "master_data" || target.Contract != "master_data.customer" || target.Query != "find_by_id" || target.Datasource != "sales" {
		t.Fatalf("binding target changed: %#v", target)
	}
	forms := map[realization.DBExecutionForm]string{}
	for _, form := range target.Forms {
		forms[form.Form] = form.Status
	}
	if forms[realization.DBExecutionFormNativeSQL] != DBRealizationCandidateExecutable ||
		forms[realization.DBExecutionFormDatabaseFunction] != DBRealizationCandidateExecutable {
		t.Fatalf("declared forms changed: %#v", target.Forms)
	}
	if stepsByID["A03"].Status != BusinessProcedureDBStepBindingNotDeclared {
		t.Fatalf("unbound pattern status changed: %#v", stepsByID["A03"])
	}
	if stepsByID["A04"].Status != BusinessProcedureDBStepReferenceNotDBQuery {
		t.Fatalf("validation reference status changed: %#v", stepsByID["A04"])
	}
	if stepsByID["A05"].Status != BusinessProcedureDBStepUnresolved {
		t.Fatalf("unresolved reference status changed: %#v", stepsByID["A05"])
	}
	if stepsByID["A06"].Status != BusinessProcedureDBStepNoFunction {
		t.Fatalf("a step without a function was filled in: %#v", stepsByID["A06"])
	}
	if len(BusinessProcedureDBRealizationLimits()) == 0 {
		t.Fatalf("the projection states no limits")
	}
	for _, limit := range BusinessProcedureDBRealizationLimits() {
		if !strings.Contains(limit, "read-only") && !strings.Contains(limit, "not") && !strings.Contains(limit, "no-") {
			t.Fatalf("a limit does not state what it excludes: %q", limit)
		}
	}
}

func TestBusinessProcedureDBRealizationsReportNoRealization(t *testing.T) {
	world := ir.World{}
	world.HeaderDetailContractQueryBindings = []realization.HeaderDetailContractQueryBinding{{
		Application: "order_entry",
		Pattern:     "order_entry.order_lines",
		Datasource:  "sales",
		Target: realization.ContractQueryTarget{
			Database: "master_data",
			Contract: "master_data.customer",
			Query:    "find_by_id",
		},
	}}
	steps := []businessprocedure.StepView{
		businessProcedureStep("B01", businessprocedure.RealizationApplication, false, &businessprocedure.Reference{Kind: businessprocedure.ReferencePattern, ID: "order_entry.order_lines"}),
	}
	stepsDerived := DeriveBusinessProcedureDBRealizations(steps, world)
	if len(stepsDerived) != 1 {
		t.Fatalf("steps = %d, want 1", len(stepsDerived))
	}
	if stepsDerived[0].Status != BusinessProcedureDBStepNoRealization {
		t.Fatalf("a binding with no realization was accepted: %#v", stepsDerived[0])
	}
	if len(stepsDerived[0].Targets) != 1 || len(stepsDerived[0].Targets[0].Forms) != 0 {
		t.Fatalf("a target without forms was filled in: %#v", stepsDerived[0].Targets)
	}
}

var _ = core.CanonicalID("")
