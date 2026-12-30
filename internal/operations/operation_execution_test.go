package operations

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"tei/internal/application"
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
	// Pin the public schema independently of the implementation constant.
	const wantSchema = "tei.operations.operation-execution/v0"
	if contract.Execution.SchemaVersion != wantSchema {
		t.Fatalf("schemaVersion=%q, want %q", contract.Execution.SchemaVersion, wantSchema)
	}
	wire, err := json.Marshal(contract)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Execution struct {
			SchemaVersion string `json:"schemaVersion"`
		} `json:"execution"`
	}
	if err := json.Unmarshal(wire, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Execution.SchemaVersion != wantSchema {
		t.Fatalf("JSON execution.schemaVersion=%q, want %q", envelope.Execution.SchemaVersion, wantSchema)
	}
	if len(contract.Execution.Plans) != 1 {
		t.Fatalf("plans=%+v", contract.Execution.Plans)
	}
	plan := contract.Execution.Plans[0]
	if plan.Plan != "sales.customer.close" || plan.Position == nil || *plan.Position != 0 {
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
	// Retry is split by owner: the failure class comes from the command
	// boundary's shared vocabulary, and the attempt budget is declared
	// nowhere. Neither half may be fabricated into the other.
	if contract.Execution.Retry.Policy != "boundary-classified" || contract.Execution.Retry.MaxAttempts != 0 {
		t.Fatalf("the retry face is not split as declared: %+v", contract.Execution.Retry)
	}
	if contract.Execution.Retry.Attempts != "not-declared" {
		t.Fatalf("an attempt budget was invented: %+v", contract.Execution.Retry)
	}
	if want := []string{"retryable", "not_retryable", "lookup_first"}; !reflect.DeepEqual(contract.Execution.Retry.Vocabulary, want) {
		t.Fatalf("retry vocabulary=%v, want the shared %v", contract.Execution.Retry.Vocabulary, want)
	}
	if contract.Execution.Resources.Derived {
		t.Fatalf("resource limits were invented: %+v", contract.Execution.Resources)
	}
	if contract.Execution.Delegation.Mode != "not-derived" {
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
	if plan.Position == nil || *plan.Position != 1 || len(plan.DependsOn) != 1 || plan.DependsOn[0] != "sales.customer.register" {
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

// declaredDelegationWorld adds the `bind http-api` declaration to the
// operation's command pattern, the same declaration the operation-api
// projection reads for its x-tei-transport section.
func declaredDelegationWorld() ir.World {
	world := executionContractWorld()
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID:         "app.register_command",
		Kind:       application.PatternCommand,
		Capability: "sales.customer.register",
		Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
			Capability: "sales.customer.register",
			Bindings: []application.InteractionBinding{{
				Entry:      "http-api",
				Route:      "/customers",
				Method:     "post",
				BodyFormat: "json",
				SecretRef:  "customer-api-credential",
			}},
		}}},
	})
	return world
}

// TestDeclaredDelegationIsReadFromTheSameBindingTheAPIDs tests that a remote
// realization declared once is reported by the execution face with the same
// route, method and secret *name* the operation-api projection publishes.
func TestDeclaredDelegationIsReadFromTheSameBindingTheAPIDs(t *testing.T) {
	contract, err := BuildOperationContract(declaredDelegationWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatal(err)
	}
	if contract.Execution == nil {
		t.Fatal("no execution face")
	}
	delegation := contract.Execution.Delegation
	if delegation.Mode != "declared" {
		t.Fatalf("delegation=%+v, want a declared remote binding", delegation)
	}
	if delegation.Entry != "http-api" || delegation.Route != "/customers" || delegation.Method != "post" {
		t.Fatalf("delegation=%+v, want the binding's own entry, route and method", delegation)
	}
	if delegation.SecretRef != "customer-api-credential" {
		t.Fatalf("secretRef=%q, want the declared secret name", delegation.SecretRef)
	}
	if !strings.Contains(delegation.Reason, "still not an execution result") {
		t.Fatalf("the reason does not keep the admission/execution line: %q", delegation.Reason)
	}
}

// TestAnOperationWithoutABindingReportsNoDelegation fixes the gap side: no
// declaration means a reason, not an invented endpoint.
func TestAnOperationWithoutABindingReportsNoDelegation(t *testing.T) {
	contract, err := BuildOperationContract(executionContractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatal(err)
	}
	delegation := contract.Execution.Delegation
	if delegation.Mode != "not-derived" {
		t.Fatalf("delegation=%+v, want not-derived", delegation)
	}
	if delegation.Entry != "" || delegation.Route != "" || delegation.Method != "" || delegation.SecretRef != "" {
		t.Fatalf("delegation=%+v invented a binding", delegation)
	}
}

// TestTheExecutionClassComposesExistingDeclarations fixes the closed class
// vocabulary: each class is a projection of facts stated elsewhere in the
// contract, so a caller branching on one word and a caller reading the effect
// and delegation sections cannot disagree.
func TestTheExecutionClassComposesExistingDeclarations(t *testing.T) {
	effectNone := executionEffectContract(semantic.Capability{})
	effectDeclared := executionEffectContract(semantic.Capability{
		Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.customer"},
	})
	delegNone := executionDelegationFor(ir.World{}, "", "", "")
	delegDeclared := ExecutionDelegation{Mode: "declared", Entry: "http-api", Route: "/customers", Method: "post"}

	cases := []struct {
		name        string
		effect      ExecutionEffectContract
		delegation  ExecutionDelegation
		wantClass   string
		wantBasisIn string
	}{
		{
			name:   "no effect and no remote binding is pure computation",
			effect: effectNone, delegation: delegNone,
			wantClass: ExecutionClassPureComputation, wantBasisIn: "neither a data effect nor a remote binding",
		},
		{
			name:   "a declared effect is a business effect",
			effect: effectDeclared, delegation: delegNone,
			wantClass: ExecutionClassBusinessEffect, wantBasisIn: "declares a data effect",
		},
		{
			name:   "a declared remote binding alone is an external call",
			effect: effectNone, delegation: delegDeclared,
			wantClass: ExecutionClassExternalCall, wantBasisIn: "declares no data effect",
		},
		{
			name:   "both are named, neither hides the other",
			effect: effectDeclared, delegation: delegDeclared,
			wantClass: ExecutionClassBusinessEffect + "+" + ExecutionClassExternalCall, wantBasisIn: "both",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			class, basis := executionClassFor(testCase.effect, testCase.delegation)
			if class != testCase.wantClass {
				t.Fatalf("class=%q, want %q", class, testCase.wantClass)
			}
			if !strings.Contains(basis, testCase.wantBasisIn) {
				t.Fatalf("basis=%q does not name %q", basis, testCase.wantBasisIn)
			}
		})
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

func TestExecutionPlanReportsPeriodCandidatesForEveryKey(t *testing.T) {
	const (
		other core.CanonicalID = "sales.customer.customer_id"
		day   core.CanonicalID = "sales.customer.business_date"
		end   core.CanonicalID = "sales.customer.end_date"
	)
	world := executionContractWorld()
	plan := world.Semantics[0].RunPlans[0]
	month := semantic.Period{ID: "sales.month", BusinessDate: day, Calendar: "sales.calendar"}
	year := semantic.Period{ID: "sales.year", BusinessDate: day}
	closing := semantic.Period{ID: "sales.closing", BusinessDate: end}
	for _, tc := range []struct {
		name     string
		keys     []core.CanonicalID
		periods  []semantic.Period
		want     []ExecutionPeriodKey
		singular string
		calendar string
	}{
		{
			name:    "non-date then date",
			keys:    []core.CanonicalID{other, day},
			periods: []semantic.Period{month},
			want: []ExecutionPeriodKey{
				{Key: string(other), State: "not-declared"},
				{Key: string(day), State: "unique", Candidates: []ExecutionPeriodCandidate{{Period: "sales.month", Calendar: "sales.calendar"}}},
			},
			singular: "sales.month", calendar: "sales.calendar",
		},
		{
			name:    "two date keys",
			keys:    []core.CanonicalID{day, end},
			periods: []semantic.Period{closing, month},
			want: []ExecutionPeriodKey{
				{Key: string(day), State: "unique", Candidates: []ExecutionPeriodCandidate{{Period: "sales.month", Calendar: "sales.calendar"}}},
				{Key: string(end), State: "unique", Candidates: []ExecutionPeriodCandidate{{Period: "sales.closing"}}},
			},
		},
		{
			name:    "ambiguous in reverse declaration order",
			keys:    []core.CanonicalID{day},
			periods: []semantic.Period{year, month},
			want: []ExecutionPeriodKey{
				{Key: string(day), State: "ambiguous", Candidates: []ExecutionPeriodCandidate{{Period: "sales.month", Calendar: "sales.calendar"}, {Period: "sales.year"}}},
			},
		},
		{
			name:    "unique period without calendar",
			keys:    []core.CanonicalID{end},
			periods: []semantic.Period{closing},
			want: []ExecutionPeriodKey{
				{Key: string(end), State: "unique", Candidates: []ExecutionPeriodCandidate{{Period: "sales.closing"}}},
			},
			singular: "sales.closing",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan.Key = tc.keys
			world.Semantics[0].Periods = tc.periods
			got := executionPlanContract(world, plan, []int{0})
			if !reflect.DeepEqual(got.PeriodKeys, tc.want) || got.Period != tc.singular || got.Calendar != tc.calendar {
				t.Fatalf("period keys=%+v period=%q calendar=%q, want %+v %q %q", got.PeriodKeys, got.Period, got.Calendar, tc.want, tc.singular, tc.calendar)
			}
			// The candidate order cannot depend on namespace/declaration order.
			reversed := append([]semantic.Period(nil), tc.periods...)
			for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
				reversed[i], reversed[j] = reversed[j], reversed[i]
			}
			world.Semantics[0].Periods = reversed
			if other := executionPlanContract(world, plan, []int{0}); !reflect.DeepEqual(got, other) {
				t.Fatalf("reordering period declarations changed the projection: %+v", other)
			}
		})
	}
}

func TestExecutionReceiptAgreesWithTheCollectionContract(t *testing.T) {
	for _, tc := range []struct {
		name    string
		require bool
		want    string
	}{
		{"undeclared", false, "not-declared"},
		{"required", true, "required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := collectionTestWorld(true)
			capability := &world.Semantics[0].Capabilities[0]
			if tc.require {
				capability.Receipt = semantic.ReceiptRequired
			}
			world.Semantics[0].RunPlans = []semantic.RunPlan{{
				ID:         "sales.order.save_plan",
				Operations: []core.CanonicalID{capability.ID},
				Key:        []core.CanonicalID{"sales.order.order_id"},
			}}
			contract, err := BuildOperationContract(world, "order_entry", "order_entry.save_collection.sales.order")
			if err != nil {
				t.Fatal(err)
			}
			if contract.DetailSet == nil || contract.DetailSet.Receipt != tc.require {
				t.Fatalf("detail receipt = %+v, want required=%t", contract.DetailSet, tc.require)
			}
			if contract.Execution == nil {
				t.Fatal("the collection operation has no execution projection")
			}
			got := contract.Execution.Evidence
			if got.Receipt != tc.want || got.Journal != "run-log" || got.Outputs != "declared-names-only" {
				t.Fatalf("evidence = %+v, want receipt=%q and declared outputs only", got, tc.want)
			}
			if !strings.Contains(got.Reason, "output names belong to the plan declaration") ||
				!strings.Contains(got.Reason, "separate evidence, not supplied by this contract") {
				t.Fatalf("evidence reason conflates a declaration and observation: %q", got.Reason)
			}
			if tc.require && !strings.Contains(got.Reason, "not evidence that either was recorded") {
				t.Fatalf("receipt requirement is not qualified: %q", got.Reason)
			}
		})
	}
}

func TestRepeatedCapabilityPositionsDoNotClaimDistinctExecutionSteps(t *testing.T) {
	world := executionContractWorld()
	world.Semantics[0].RunPlans[0].Operations = []core.CanonicalID{
		"sales.customer.register", "sales.customer.rename", "sales.customer.register",
	}
	for _, tc := range []struct {
		operation string
		positions []int
		singular  bool
		depends   []string
	}{
		{"app.create.sales.customer", []int{0, 2}, false, nil},
		{"app.update.sales.customer", []int{1}, true, []string{"sales.customer.register"}},
	} {
		t.Run(tc.operation, func(t *testing.T) {
			contract, err := BuildOperationContract(world, "app", core.CanonicalID(tc.operation))
			if err != nil {
				t.Fatal(err)
			}
			if contract.Execution == nil || len(contract.Execution.Plans) != 1 {
				t.Fatalf("execution = %+v, want one plan", contract.Execution)
			}
			plan := contract.Execution.Plans[0]
			if !reflect.DeepEqual(plan.Positions, tc.positions) ||
				!reflect.DeepEqual(plan.DependsOn, tc.depends) {
				t.Fatalf("positions=%v dependsOn=%v, want %v / %v", plan.Positions, plan.DependsOn, tc.positions, tc.depends)
			}
			if tc.singular {
				if plan.Position == nil || *plan.Position != tc.positions[0] {
					t.Fatalf("position=%v, want %d", plan.Position, tc.positions[0])
				}
			} else if plan.Position != nil {
				t.Fatalf("ambiguous occurrence has a singular position: %d", *plan.Position)
			}
			if !reflect.DeepEqual(plan.RepeatedCapabilities, []string{"sales.customer.register"}) ||
				!strings.Contains(plan.StepIdentityReason, "not occurrence") {
				t.Fatalf("the repeated capability's identity limitation was hidden: %+v", plan)
			}
		})
	}
}
