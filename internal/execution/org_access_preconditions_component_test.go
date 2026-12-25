package execution_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
	"tei/internal/security/orgaccess"
	"tei/internal/semantic"
	"tei/internal/standardcomponent"
	"tei/internal/workspace"
)

// The approval component's declared capability is what a run plan would ask
// about. This reads the shipped example's own declaration instead of restating
// the identity, so the wiring between the standard component and the runner's
// stop condition is observed rather than assumed: if the declaration renames the
// capability, this test names the new one and the gating follows it.
//
// The example is read as a workspace. Resolving it is not a plugin selection, an
// invocation, an effect or an acceptance, and the report's declared composition
// is not a grant. What is proven here is narrower: the capability the component
// declares is the operation identity the production run plan gates.
func approvalComponentOperation(t *testing.T) core.CanonicalID {
	t.Helper()
	root := filepath.Join("..", "..", "examples", "standard-component-composition")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the shipped example workspace: %v", err)
	}
	components, bindings, err := workspace.ReadStandardDeclarations(loaded)
	if err != nil {
		t.Fatal(err)
	}
	report, err := standardcomponent.Resolve(loaded.World, components, bindings)
	if err != nil {
		t.Fatalf("resolve the example's standard components: %v", err)
	}
	for _, app := range report.Applications {
		if app.Component != "tei.std.approval" {
			continue
		}
		for _, function := range app.Functions {
			if function.ID != "approval.decide" {
				continue
			}
			for _, composition := range function.Composition {
				if composition.Kind == "capability" {
					return composition.ID
				}
			}
			t.Fatalf("approval.decide declares no capability in the shipped example")
		}
		t.Fatalf("the shipped example has no approval.decide function")
	}
	t.Fatalf("the shipped example declares no tei.std.approval component")
	return ""
}

// The declared capability is gated by the organization eligibility decision.
// Both directions are proven: a denial stops the unattended step before the
// operation runs, and an eligible decision lets it run.
func TestTheDeclaredApprovalCapabilityIsGatedByOrgAccess(t *testing.T) {
	operation := approvalComponentOperation(t)
	if strings.TrimSpace(string(operation)) == "" {
		t.Fatal("the shipped example declared no approval capability identity")
	}
	plan := semantic.RunPlan{
		ID:         "org.case.approve",
		Operations: []core.CanonicalID{operation},
		Autonomy:   "unattended",
	}
	run := func(t *testing.T, decisions execution.OrgAccessDecisions) (bool, []execution.StepResult, runlog.Status) {
		t.Helper()
		journal := &orgCaseJournal{}
		called := false
		step := func(_ context.Context, op core.CanonicalID) execution.StepResult {
			if op != operation {
				t.Fatalf("the runner called %q, want the declared capability %q", op, operation)
			}
			called = true
			return execution.StepResult{Operation: string(op), Status: "resolved"}
		}
		guards := execution.CombinePreconditions(execution.OrgAccessPreconditions(decisions))
		_, results, err := execution.RunPlan(context.Background(), plan, []string{"CASE-D1"}, journal, step, guards)
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		return called, results, journal.lastStatus(t)
	}

	t.Run("a denial stops the declared capability before it runs", func(t *testing.T) {
		called, results, status := run(t, func(core.CanonicalID) orgaccess.Decision {
			return orgaccess.Decision{Outcome: orgaccess.DecisionIneligible, Reason: orgaccess.ReasonSeparationOfDuties}
		})
		if called || len(results) != 1 || results[0].Status != "blocked" || status != runlog.Blocked {
			t.Fatalf("a separation-of-duties denial must stop the step: called=%v results=%+v status=%s", called, results, status)
		}
		if !strings.Contains(results[0].Detail, orgaccess.ReasonSeparationOfDuties) {
			t.Fatalf("detail=%q, want the denial reason named", results[0].Detail)
		}
	})

	t.Run("an eligible decision lets the declared capability run", func(t *testing.T) {
		called, results, status := run(t, func(core.CanonicalID) orgaccess.Decision {
			return orgaccess.Decision{Outcome: orgaccess.DecisionEligible, Reason: orgaccess.ReasonRole}
		})
		if !called || len(results) != 1 || results[0].Status != "resolved" || status != runlog.Completed {
			t.Fatalf("an eligible decision must let the declared capability run: called=%v results=%+v status=%s", called, results, status)
		}
	})
}

// Passing this gate is not a permission. The step's own declared permission
// requirements still apply, and neither check overrides the other: the composed
// answer reports the first check that has something to say.
func TestTheDeclaredApprovalCapabilityStillAnswersItsPermissionCheck(t *testing.T) {
	operation := approvalComponentOperation(t)
	plan := semantic.RunPlan{
		ID:         "org.case.approve",
		Operations: []core.CanonicalID{operation},
		Autonomy:   "unattended",
	}
	// The eligibility gate has no objection; the permission gate refuses.
	eligible := execution.OrgAccessPreconditions(func(core.CanonicalID) orgaccess.Decision {
		return orgaccess.Decision{Outcome: orgaccess.DecisionEligible, Reason: orgaccess.ReasonRole}
	})
	uncovered := func(core.CanonicalID) string { return "the granted permissions do not cover database:write sales" }

	journal := &orgCaseJournal{}
	called := false
	step := func(_ context.Context, op core.CanonicalID) execution.StepResult {
		called = true
		return execution.StepResult{Operation: string(op), Status: "resolved"}
	}
	_, results, err := execution.RunPlan(context.Background(), plan, []string{"CASE-E1"}, journal, step,
		execution.CombinePreconditions(eligible, uncovered))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if called || len(results) != 1 || results[0].Status != "blocked" {
		t.Fatalf("a permission refusal must survive the eligibility gate: called=%v results=%+v", called, results)
	}
	if !strings.Contains(results[0].Detail, "granted permissions") {
		t.Fatalf("detail=%q, want the permission refusal reported", results[0].Detail)
	}
}
