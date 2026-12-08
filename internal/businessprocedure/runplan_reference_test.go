package businessprocedure_test

import (
	"strings"
	"testing"

	"tei/internal/businessprocedure"
)

// The business procedure and the run plan are two declarations the reader
// otherwise has to hold together by hand: the procedure says what the business
// does, the plan says which declared execution could perform it. A step that
// names the plan connects them without either side restating the other.
//
// These tests fix that connection, including the case that must not be lost:
// an unresolved plan is named, not dropped, and a plan reference is never
// treated as an invocation.

func runPlanFixture(steps []businessprocedure.Step) businessprocedure.Fixture {
	return businessprocedure.Fixture{
		SchemaVersion: businessprocedure.FixtureSchemaVersion,
		ArtifactRole:  businessprocedure.FixtureArtifactRole,
		Application:   "order_entry",
		Procedure: businessprocedure.Procedure{
			ID:   "order-entry.acceptance",
			Name: "acceptance",
			Trigger: businessprocedure.Trigger{
				Status: businessprocedure.StatusCandidate,
				Text:   "an order is accepted",
			},
			Actor: businessprocedure.Actor{
				Status: businessprocedure.StatusCandidate,
				Label:  "acceptor",
			},
		},
		Steps: steps,
	}
}

// declaredRunPlan is one declared plan target, as the Source Index would report
// it: a definition-role reference with a position and the artifact digest.
func declaredRunPlan(id string) businessprocedure.Declared {
	return businessprocedure.Declared{
		Kind:        businessprocedure.ReferenceRunPlan,
		ID:          id,
		Subject:     "semantic-run-plan:" + id,
		Artifact:    "semantic/sales/order.tei",
		Line:        20,
		Column:      3,
		Role:        "definition",
		Fingerprint: "sha256:plan",
	}
}

// TestAStepResolvesTheRunPlanItNames is the core case: a step that names a
// declared plan gets the resolved plan and its Source location.
func TestAStepResolvesTheRunPlanItNames(t *testing.T) {
	fixture := runPlanFixture([]businessprocedure.Step{{
		ID:          "BP-A01",
		Action:      "accept the order",
		Realization: businessprocedure.RealizationSystem,
		RunPlan:     &businessprocedure.Reference{Kind: businessprocedure.ReferenceRunPlan, ID: "sales.monthly_close"},
	}})
	resolver := businessprocedure.NewResolver([]businessprocedure.Declared{
		declaredRunPlan("sales.monthly_close"),
	})
	projection := businessprocedure.Project(fixture, "fingerprint", resolver)

	if len(projection.Steps) != 1 {
		t.Fatalf("steps=%+v", projection.Steps)
	}
	step := projection.Steps[0]
	if step.RunPlan == nil {
		t.Fatalf("the run plan was not resolved: %+v", step)
	}
	if step.RunPlan.ID != "sales.monthly_close" || step.RunPlan.Subject != "semantic-run-plan:sales.monthly_close" {
		t.Fatalf("the resolved plan names the wrong thing: %+v", step.RunPlan)
	}
	if step.RunPlan.Artifact != "semantic/sales/order.tei" || step.RunPlan.Line != 20 {
		t.Fatalf("the resolved plan lost its Source position: %+v", step.RunPlan)
	}
	if step.UnresolvedRunPlan != nil {
		t.Fatalf("a resolved plan was also reported unresolved: %+v", step.UnresolvedRunPlan)
	}
}

// TestAnUnresolvedRunPlanIsNamedNotDropped keeps the missing plan visible: a
// reader must learn which plan the procedure meant, so they can fix the
// declaration, instead of seeing a step with nothing on it.
func TestAnUnresolvedRunPlanIsNamedNotDropped(t *testing.T) {
	fixture := runPlanFixture([]businessprocedure.Step{{
		ID:          "BP-A01",
		Action:      "accept the order",
		Realization: businessprocedure.RealizationSystem,
		RunPlan:     &businessprocedure.Reference{Kind: businessprocedure.ReferenceRunPlan, ID: "sales.monthly_close"},
	}})
	// No declared plan: the reference cannot resolve.
	resolver := businessprocedure.NewResolver(nil)
	projection := businessprocedure.Project(fixture, "fingerprint", resolver)

	if len(projection.Steps) != 1 {
		t.Fatalf("steps=%+v", projection.Steps)
	}
	step := projection.Steps[0]
	if step.RunPlan != nil {
		t.Fatalf("an unresolved plan was shown as resolved: %+v", step.RunPlan)
	}
	if step.UnresolvedRunPlan == nil || step.UnresolvedRunPlan.ID != "sales.monthly_close" {
		t.Fatalf("the unresolved plan was dropped: %+v", step.UnresolvedRunPlan)
	}
}

// TestARunPlanReferenceIsNotAnInvocation pins the boundary this connection must
// not cross: naming a plan says which declared execution *could* perform the
// work. It never says the step ran, and it never turns a business trigger into
// an automatic run.
func TestARunPlanReferenceIsNotAnInvocation(t *testing.T) {
	fixture := runPlanFixture([]businessprocedure.Step{{
		ID:          "BP-A01",
		Action:      "accept the order",
		Realization: businessprocedure.RealizationSystem,
		RunPlan:     &businessprocedure.Reference{Kind: businessprocedure.ReferenceRunPlan, ID: "sales.monthly_close"},
	}})
	resolver := businessprocedure.NewResolver([]businessprocedure.Declared{
		declaredRunPlan("sales.monthly_close"),
	})
	projection := businessprocedure.Project(fixture, "fingerprint", resolver)

	if projection.Trigger.Invocation {
		t.Fatal("a business trigger became an invocation")
	}
	for _, step := range projection.Steps {
		if step.AutoExecuted {
			t.Fatal("naming a run plan made the step auto-execute")
		}
	}
}

// TestAManualStepMayNameARunPlan keeps the reference usable where it belongs.
// A manual step is work a person performs; naming the plan that could carry it
// is a statement about the plan, not a claim that the step was performed by it,
// so the projection keeps it.
func TestAManualStepMayNameARunPlan(t *testing.T) {
	fixture := runPlanFixture([]businessprocedure.Step{{
		ID:                "BP-A02",
		Action:            "call the customer",
		Realization:       businessprocedure.RealizationManual,
		ManualInstruction: "call the customer and confirm",
		RunPlan:           &businessprocedure.Reference{Kind: businessprocedure.ReferenceRunPlan, ID: "sales.monthly_close"},
	}})
	resolver := businessprocedure.NewResolver([]businessprocedure.Declared{
		declaredRunPlan("sales.monthly_close"),
	})
	projection := businessprocedure.Project(fixture, "fingerprint", resolver)

	if len(projection.Steps) != 1 {
		t.Fatalf("steps=%+v", projection.Steps)
	}
	step := projection.Steps[0]
	if !step.Manual {
		t.Fatal("the step stopped being manual")
	}
	if step.RunPlan == nil || step.RunPlan.ID != "sales.monthly_close" {
		t.Fatalf("the manual step lost its run plan reference: %+v", step)
	}
}

// TestTheRunPlanReferenceKindIsResolvable guards the wiring: the kind must map
// to the Source Index subject kind that declares it, or a reference to it can
// never be located.
func TestTheRunPlanReferenceKindIsResolvable(t *testing.T) {
	// The projection refuses a kind it cannot locate. Naming a plan that the
	// index cannot place would make every plan reference unresolved.
	seen := false
	for _, declared := range []businessprocedure.Declared{
		declaredRunPlan("sales.monthly_close"),
	} {
		resolver := businessprocedure.NewResolver([]businessprocedure.Declared{declared})
		resolution := resolver.Resolve(businessprocedure.Reference{
			Kind: businessprocedure.ReferenceRunPlan,
			ID:   "sales.monthly_close",
		})
		if resolution.Resolved == nil {
			t.Fatalf("a declared run plan did not resolve: %+v", resolution)
		}
		if !strings.Contains(resolution.Resolved.Subject, "semantic-run-plan") {
			t.Fatalf("the resolved subject is not a run plan: %q", resolution.Resolved.Subject)
		}
		seen = true
	}
	if !seen {
		t.Fatal("the check ran without a declared plan")
	}
}
