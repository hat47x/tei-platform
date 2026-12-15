package operations

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// executionContractWorld places the existing contractWorld capabilities in one
// run-plan. The plan order is create then update, so the update has a declared
// dependency and both operations have a plan position.
func executionContractWorld() ir.World {
	world := writeContractWorld()
	world.Semantics[0].RunPlans = []semantic.RunPlan{{
		ID:          "sales.customer.close",
		Operations:  []core.CanonicalID{"sales.customer.register", "sales.customer.rename"},
		Key:         []core.CanonicalID{"sales.customer.customer_id"},
		Concurrency: "singleton",
		Resume:      "checkpoint",
		Outputs:     []core.CanonicalID{"sales.customer"},
		Autonomy:    "attended",
	}}
	return world
}

func TestOperationContractCarriesTheRunPlanExecutionFace(t *testing.T) {
	contract, err := BuildOperationContract(executionContractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the create contract: %v", err)
	}
	if contract.Execution == nil {
		t.Fatal("the create operation is in a run-plan but the contract carries no execution face")
	}
	if contract.Execution.SchemaVersion != OperationExecutionSchemaVersion {
		t.Fatalf("schemaVersion=%q", contract.Execution.SchemaVersion)
	}
	if len(contract.Execution.Plans) != 1 {
		t.Fatalf("plans=%+v", contract.Execution.Plans)
	}
	plan := contract.Execution.Plans[0]
	if plan.Plan != "sales.customer.close" || plan.Position != 0 {
		t.Fatalf("plan=%+v", plan)
	}
	if plan.Resume != "checkpoint" || plan.Concurrency != "singleton" || plan.Autonomy != "attended" {
		t.Fatalf("the plan's declared resume/concurrency/autonomy were not carried: %+v", plan)
	}
	if len(plan.Operations) != 2 || plan.Operations[0] != "sales.customer.register" || plan.Operations[1] != "sales.customer.rename" {
		t.Fatalf("operations=%v", plan.Operations)
	}
	if len(plan.DependsOn) != 0 {
		t.Fatalf("the first plan operation has dependencies: %v", plan.DependsOn)
	}
	if len(plan.Key) != 1 || plan.Key[0] != "sales.customer.customer_id" {
		t.Fatalf("key=%v", plan.Key)
	}
	if plan.DueTime != "not-derived" || plan.DueTimeReason == "" {
		t.Fatalf("a due time was invented: %+v", plan)
	}
	if contract.Execution.Effect.Mode != "declared" ||
		contract.Execution.Effect.Kind != "create" ||
		contract.Execution.Effect.Data != "sales.customer" {
		t.Fatalf("effect=%+v", contract.Execution.Effect)
	}
	if contract.Execution.Effect.UnknownPolicy != "lookup-first" {
		t.Fatalf("unknown effect policy=%q; a declared effect that ends without a known outcome must be looked up", contract.Execution.Effect.UnknownPolicy)
	}
	if contract.Execution.Retry.Policy != "not-derived" || contract.Execution.Retry.MaxAttempts != 0 {
		t.Fatalf("a retry policy was invented: %+v", contract.Execution.Retry)
	}
	if contract.Execution.Resources.Derived {
		t.Fatalf("resource limits were invented: %+v", contract.Execution.Resources)
	}
	if contract.Execution.Delegation.ExternalExecution != "not-derived" {
		t.Fatalf("external execution was invented: %+v", contract.Execution.Delegation)
	}
	if !containsAuthorityLimit(contract.Execution.AuthorityLimits, "external-admission-is-not-execution") {
		t.Fatalf("authority limits=%v", contract.Execution.AuthorityLimits)
	}
}

func TestTheSecondPlanOperationNamesTheFirstAsItsDependency(t *testing.T) {
	contract, err := BuildOperationContract(executionContractWorld(), "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the update contract: %v", err)
	}
	if contract.Execution == nil || len(contract.Execution.Plans) != 1 {
		t.Fatalf("execution=%+v", contract.Execution)
	}
	plan := contract.Execution.Plans[0]
	if plan.Position != 1 || len(plan.DependsOn) != 1 || plan.DependsOn[0] != "sales.customer.register" {
		t.Fatalf("the update's declared position/dependency was not carried: %+v", plan)
	}
	if contract.Execution.Effect.Kind != "update" {
		t.Fatalf("effect=%+v", contract.Execution.Effect)
	}
}

func TestAnOperationOutsideAnyRunPlanHasNoExecutionFace(t *testing.T) {
	// The same world without the plan: absence must mean "no declared plan",
	// not "no execution" and not an empty execution object.
	world := writeContractWorld()
	contract, err := BuildOperationContract(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the contract: %v", err)
	}
	if contract.Execution != nil {
		t.Fatalf("an operation outside a run-plan carried an execution face: %+v", contract.Execution)
	}
}

func TestMultiplePlansAreReportedSeparately(t *testing.T) {
	world := executionContractWorld()
	world.Semantics[0].RunPlans = append(world.Semantics[0].RunPlans, semantic.RunPlan{
		ID:          "sales.customer.audit",
		Operations:  []core.CanonicalID{"sales.customer.register"},
		Key:         []core.CanonicalID{"sales.customer.customer_id"},
		Resume:      "none",
		Autonomy:    "unattended",
		Concurrency: "singleton",
	})
	contract, err := BuildOperationContract(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the contract: %v", err)
	}
	if contract.Execution == nil || len(contract.Execution.Plans) != 2 {
		t.Fatalf("two plans must be reported separately: %+v", contract.Execution)
	}
	if contract.Execution.Plans[0].Plan != "sales.customer.audit" || contract.Execution.Plans[1].Plan != "sales.customer.close" {
		t.Fatalf("plans are not deterministically ordered: %+v", contract.Execution.Plans)
	}
}

func TestExecutionAuthorityLimitsDoNotGrantExecution(t *testing.T) {
	contract, err := BuildOperationContract(executionContractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, limit := range contract.Execution.AuthorityLimits {
		joined += limit + " "
	}
	for _, expected := range []string{"execution-contract-is-not-execution-authority", "plan-membership-does-not-grant-scheduling-or-resource-reservation"} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("authority limits do not carry %q: %s", expected, joined)
		}
	}
}

func containsAuthorityLimit(limits []string, wanted string) bool {
	for _, limit := range limits {
		if limit == wanted {
			return true
		}
	}
	return false
}
