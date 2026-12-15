package execution_test

import (
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// requirementWorld declares one capability per requirement, plus one with
// none, so a plan can mix them and the report has to name only the declared
// ones.
func requirementWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Capabilities: []semantic.Capability{
				{ID: "sales.plain"},
				{ID: "sales.with_receipt", Receipt: semantic.ReceiptRequired},
				{ID: "sales.with_guard", DetailGuard: semantic.DetailGuardDigest},
			},
		}},
	}
}

func requirementPlan(operations ...core.CanonicalID) semantic.RunPlan {
	return semantic.RunPlan{ID: "sales.mixed", Operations: operations, Autonomy: "unattended", Resume: "checkpoint"}
}

// TestDeclaredRequirementsAreReportedPerOperation fixes the report: the
// declarations the configured environment does not supply are named
// individually, and a capability with no requirement is not listed.
func TestDeclaredRequirementsAreReportedPerOperation(t *testing.T) {
	world := requirementWorld()
	plan := requirementPlan("sales.plain", "sales.with_receipt", "sales.with_guard", "sales.with_receipt")

	got := execution.DeclaredRequirementReport(world, plan, execution.SuppliedRequirements{})
	if len(got) != 2 {
		t.Fatalf("report=%+v, want exactly the receipt and guard operations (a repeated operation is reported once)", got)
	}
	if got[0].Operation != "sales.with_receipt" || got[0].Requirement != "receipt" || got[0].Supplied {
		t.Fatalf("report[0]=%+v, want the receipt declaration named as supplied=false", got[0])
	}
	if got[1].Operation != "sales.with_guard" || got[1].Requirement != "detailGuard" || got[1].Supplied {
		t.Fatalf("report[1]=%+v, want the detailGuard declaration named as supplied=false", got[1])
	}
	for _, item := range got {
		if strings.Contains(item.Operation, "sales.plain") {
			t.Fatalf("an operation with no requirement was reported: %+v", item)
		}
		if item.Reason == "" {
			t.Fatalf("a reported requirement carries no reason: %+v", item)
		}
	}
}

// TestASuppliedRequirementIsNotReported fixes the responsibility side: a
// caller that states its environment supplies the requirement is not
// refused, so the check does not turn every declaration into an error.
func TestASuppliedRequirementIsNotReported(t *testing.T) {
	world := requirementWorld()
	plan := requirementPlan("sales.with_receipt")
	got := execution.DeclaredRequirementReport(world, plan, execution.SuppliedRequirements{OperationIdentity: true})
	if len(got) != 0 {
		t.Fatalf("a supplied receipt requirement was still reported: %+v", got)
	}

	plan = requirementPlan("sales.with_guard")
	got = execution.DeclaredRequirementReport(world, plan, execution.SuppliedRequirements{DetailSetDigest: true})
	if len(got) != 0 {
		t.Fatalf("a supplied detail guard was still reported: %+v", got)
	}
}

// TestTheUnattendedStopIsTheReportedRequirement fixes the connection between
// the report and the runner's stop hook: the same operation and the same
// reason, so a person reading the preflight reads what the runner would do.
func TestTheUnattendedStopIsTheReportedRequirement(t *testing.T) {
	world := requirementWorld()
	plan := requirementPlan("sales.with_receipt")
	report := execution.DeclaredRequirementReport(world, plan, execution.SuppliedRequirements{})
	if len(report) != 1 {
		t.Fatalf("report=%+v", report)
	}
	stops := execution.RequirementStops(world, plan, execution.SuppliedRequirements{})
	if stops == nil {
		t.Fatal("an unsatisfied declaration produced no stop hook")
	}
	reason := stops("sales.with_receipt")
	if reason != report[0].Reason {
		t.Fatalf("the stop reason %q does not match the reported reason %q; a preflight and a runner must not describe one refusal in two ways", reason, report[0].Reason)
	}
	if reason == "" {
		t.Fatal("the stop hook answered nothing for an unsatisfied declaration")
	}
}

// TestAnUnattendedPreflightStopsBeforeTheUnsatisfiedStep fixes that the
// preflight refuses the step instead of listing it as ready.
func TestAnUnattendedPreflightStopsBeforeTheUnsatisfiedStep(t *testing.T) {
	world := requirementWorld()
	plan := requirementPlan("sales.plain", "sales.with_receipt")
	out, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:     plan,
		World:    world,
		Supplied: execution.SuppliedRequirements{},
		// An unattended plan refuses to run with no precondition check at all,
		// so the check that would pass is supplied here: the stop this test
		// fixes must be the declared requirement, not the missing precondition.
		Preconditions: func(core.CanonicalID) string { return "" },
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Runnable {
		t.Fatal("an unattended plan with an unsatisfied declaration was reported runnable")
	}
	if out.StopAt != "sales.with_receipt" {
		t.Fatalf("stopAt=%q, want the unsatisfied operation", out.StopAt)
	}
	if len(out.Steps) != 2 {
		t.Fatalf("steps=%+v", out.Steps)
	}
	if out.Steps[0].Status != execution.StepReady {
		t.Fatalf("the first step was not ready: %+v", out.Steps[0])
	}
	if out.Steps[1].Status != execution.StepBlocked {
		t.Fatalf("the unsatisfied step was not blocked: %+v", out.Steps[1])
	}
	if !strings.Contains(out.Steps[1].Detail, "receipt required") {
		t.Fatalf("the blocked step does not name the declaration: %q", out.Steps[1].Detail)
	}
}

// TestAnAttendedPreflightReportsButDoesNotStop fixes the attended side: a
// person present is told about the declaration, and the plan is not refused,
// because the lookup a missing receipt would force is what attendance already
// provides.
func TestAnAttendedPreflightReportsButDoesNotStop(t *testing.T) {
	world := requirementWorld()
	attended := requirementPlan("sales.plain", "sales.with_receipt")
	attended.Autonomy = "attended"
	out, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:     attended,
		World:    world,
		Supplied: execution.SuppliedRequirements{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Runnable || out.StopAt != "" {
		t.Fatalf("an attended plan was stopped: runnable=%t stopAt=%q", out.Runnable, out.StopAt)
	}
	if len(out.DeclaredRequirements) != 1 {
		t.Fatalf("an attended plan must still report the declaration: %+v", out.DeclaredRequirements)
	}
}

// TestTheRunnerStopsOnAnUnsatisfiedDeclarationThroughCommands fixes the
// executed path: RunPlanThroughCommands carries the requirement stop, so a
// step whose declaration is unsatisfied does not run and the run is recorded
// blocked rather than completed.
func TestTheRunnerStopsOnAnUnsatisfiedDeclarationThroughCommands(t *testing.T) {
	world := requirementWorld()
	plan := requirementPlan("sales.with_guard")
	journal := runlog.File{Path: t.TempDir() + "/run.jsonl"}
	invoker := command.Invoker{
		World:      world,
		Executor:   command.ReferenceExecutor{World: world},
		Authorizer: command.ReferenceAuthorizer{},
		UnitOfWork: &command.MemoryUnitOfWork{},
	}
	_, results, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:      plan,
		KeyValues: []string{"2026-10"},
		Journal:   journal,
		World:     world,
		Supplied:  execution.SuppliedRequirements{},
		Commands:  execution.NewPlanCommands(world, "app"),
		Invoker:   invoker,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "blocked" {
		t.Fatalf("results=%+v, want one blocked step", results)
	}
	if !strings.Contains(results[0].Detail, "detailGuard digest") {
		t.Fatalf("the blocked step does not name the guard: %q", results[0].Detail)
	}
	last, ok, err := journal.Last(runlog.RunKey(string(plan.ID), []string{"2026-10"}))
	if err != nil || !ok {
		t.Fatalf("the blocked attempt was not recorded: ok=%t err=%v", ok, err)
	}
	if last.Status != runlog.Blocked {
		t.Fatalf("record status=%q, want blocked (a requirement refusal is a stop, not a failure)", last.Status)
	}
	if len(last.Steps) != 0 {
		t.Fatalf("a refused step was recorded as finished: %v", last.Steps)
	}
}

// TestEveryUnsatisfiedOperationIsReported fixes that a plan with more than one
// unsatisfied declaration names all of them, not just the first: a report that
// stopped at the first would let a reader think the rest are fine.
func TestEveryUnsatisfiedOperationIsReported(t *testing.T) {
	world := requirementWorld()
	plan := requirementPlan("sales.with_receipt", "sales.plain", "sales.with_guard")
	got := execution.DeclaredRequirementReport(world, plan, execution.SuppliedRequirements{})
	if len(got) != 2 {
		t.Fatalf("report=%+v, want both unsatisfied operations", got)
	}
	if got[0].Operation != "sales.with_receipt" || got[1].Operation != "sales.with_guard" {
		t.Fatalf("report order=%v, want declaration order", []string{got[0].Operation, got[1].Operation})
	}
	if got[0].Supplied || got[1].Supplied {
		t.Fatalf("a reported requirement claimed to be supplied: %+v", got)
	}
}

// TestAnUnresolvedStepIsAskedBeforeTheRequirementStop fixes the order the two
// callers share: an earlier attempt that ended without saying whether its
// effect landed is asked about first, because the lookup is what tells the run
// whether the step is already done. Only a step that would otherwise run is
// refused for an unsatisfied declaration.
func TestAnUnresolvedStepIsAskedBeforeTheRequirementStop(t *testing.T) {
	world := requirementWorld()
	plan := requirementPlan("sales.with_guard")
	journal := runlog.File{Path: t.TempDir() + "/run.jsonl"}
	// An earlier attempt recorded the guarded step as unresolved.
	if err := journal.Append(runlog.Record{
		RunKey:     runlog.RunKey(string(plan.ID), []string{"2026-10"}),
		PlanID:     string(plan.ID),
		Key:        []string{"2026-10"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Failed,
		Unresolved: []string{"sales.with_guard"},
	}); err != nil {
		t.Fatal(err)
	}
	out, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          plan,
		KeyValues:     []string{"2026-10"},
		Journal:       journal,
		World:         world,
		Supplied:      execution.SuppliedRequirements{},
		Preconditions: func(core.CanonicalID) string { return "" },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Steps) != 1 {
		t.Fatalf("steps=%+v", out.Steps)
	}
	// The unresolved effect is the reason reported: the lookup decides whether
	// the step is already done, so the requirement gap is not what stops it
	// here. Both are named in the answer when both apply.
	if out.Steps[0].Status != execution.StepBlocked {
		t.Fatalf("status=%q, want blocked on the unresolved effect", out.Steps[0].Status)
	}
	if !strings.Contains(out.Steps[0].Detail, "look") && !strings.Contains(out.Steps[0].Detail, "resolver") && !strings.Contains(out.Steps[0].Detail, "lookup") {
		t.Fatalf("the blocked step does not name the lookup: %q", out.Steps[0].Detail)
	}
	// The requirement is still reported, so a reader sees both facts.
	if len(out.DeclaredRequirements) != 1 {
		t.Fatalf("the declaration is no longer reported: %+v", out.DeclaredRequirements)
	}
}

// TestDeclarationOnlyWhenTheWorldIsGiven fixes the "not checked" rule: a
// request without the World reports nothing, because "no declaration was
// seen" must not be written as "nothing is declared".
func TestDeclarationOnlyWhenTheWorldIsGiven(t *testing.T) {
	plan := requirementPlan("sales.with_receipt")
	// The plan names an operation; without the World there is no capability
	// to read, so no requirement is reported and none is invented.
	got := execution.DeclaredRequirementReport(ir.World{}, plan, execution.SuppliedRequirements{})
	if len(got) != 0 {
		t.Fatalf("requirements were invented without a World: %+v", got)
	}
	if stops := execution.RequirementStops(ir.World{}, plan, execution.SuppliedRequirements{}); stops != nil {
		if reason := stops("sales.with_receipt"); reason != "" {
			t.Fatalf("a stop was invented without a World: %q", reason)
		}
	}
}
