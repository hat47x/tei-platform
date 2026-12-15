package operations

import (
	"sort"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// OperationExecutionSchemaVersion identifies the execution half of the
// operation contract. It is a read-only projection of the declarations an
// operation already has: run-plan membership, order, key, resume and autonomy.
// It does not add a scheduler, a resource reservation or an execution engine.
const OperationExecutionSchemaVersion = "tei.operations.operation-execution/v0"

// OperationExecution is the execution face of one operation contract. The
// operation may belong to zero plans (then Execution is absent), one plan, or
// several. Each plan is reported separately: a contract must not silently pick
// one plan when two declarations place the operation differently.
type OperationExecution struct {
	SchemaVersion   string                    `json:"schemaVersion"`
	Plans           []ExecutionPlanContract   `json:"plans"`
	Effect          ExecutionEffectContract   `json:"effect"`
	Retry           ExecutionRetryContract    `json:"retry"`
	Resources       ExecutionResourceContract `json:"resources"`
	Evidence        ExecutionEvidenceContract `json:"evidence"`
	Delegation      ExecutionDelegation       `json:"delegation"`
	AuthorityLimits []string                  `json:"authorityLimits"`
}

// ExecutionPlanContract is one run-plan that contains this operation's
// binding capability.
type ExecutionPlanContract struct {
	Plan          string   `json:"plan"`
	Position      int      `json:"position"`
	Operations    []string `json:"operations"`
	DependsOn     []string `json:"dependsOn,omitempty"`
	Key           []string `json:"key,omitempty"`
	Resume        string   `json:"resume,omitempty"`
	Concurrency   string   `json:"concurrency,omitempty"`
	Autonomy      string   `json:"autonomy,omitempty"`
	Outputs       []string `json:"outputs,omitempty"`
	Period        string   `json:"period,omitempty"`
	Calendar      string   `json:"calendar,omitempty"`
	DueTime       string   `json:"dueTime"`
	DueTimeReason string   `json:"dueTimeReason"`
}

// ExecutionEffectContract is what the operation's capability declares about
// its effect. A run that ends without saying whether the effect landed is
// always lookup-first; it is never rounded to success or to no effect.
type ExecutionEffectContract struct {
	Mode               string `json:"mode"`
	Kind               string `json:"kind,omitempty"`
	Data               string `json:"data,omitempty"`
	UnknownPolicy      string `json:"unknownPolicy"`
	UnknownPolicyBasis string `json:"unknownPolicyBasis"`
}

// ExecutionRetryContract is the retry face. The operation contract has no
// declaration of attempts or backoff, so it reports the gap instead of
// inventing a policy.
type ExecutionRetryContract struct {
	Policy      string `json:"policy"`
	MaxAttempts int    `json:"maxAttempts,omitempty"`
	Reason      string `json:"reason"`
}

// ExecutionResourceContract is the resource face. No declaration supplies
// CPU, memory, wall time or disk limits for one operation, so none are
// invented.
type ExecutionResourceContract struct {
	Derived bool   `json:"derived"`
	Reason  string `json:"reason"`
}

// ExecutionEvidenceContract names the evidence an execution plan can leave and
// the evidence it cannot. It distinguishes the run log from a receipt, and a
// declared output name from an observed output digest.
type ExecutionEvidenceContract struct {
	Journal  string `json:"journal"`
	Attempts string `json:"attempts"`
	Receipt  string `json:"receipt"`
	Outputs  string `json:"outputs"`
	Reason   string `json:"reason"`
}

// ExecutionDelegation is where an execution may be handed to another
// execution environment. TEI has no declaration for that here, and an
// admission is not an execution.
type ExecutionDelegation struct {
	ExternalExecution string `json:"externalExecution"`
	Reason            string `json:"reason"`
}

// operationExecutionFor derives the execution face of one operation. It
// returns nil when the operation is not bound to a capability that any
// run-plan names: absence means "no declared plan", not "no execution".
func operationExecutionFor(world ir.World, operation Operation) *OperationExecution {
	if operation.Binding == "" {
		return nil
	}
	capability, ok := findCapability(world, core.CanonicalID(operation.Binding))
	if !ok {
		return nil
	}
	var plans []ExecutionPlanContract
	for _, namespace := range world.Semantics {
		for _, plan := range namespace.RunPlans {
			position := -1
			for index, operationID := range plan.Operations {
				if string(operationID) == operation.Binding {
					position = index
					break
				}
			}
			if position < 0 {
				continue
			}
			plans = append(plans, executionPlanContract(world, plan, position))
		}
	}
	if len(plans) == 0 {
		return nil
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].Plan < plans[j].Plan })
	effect := executionEffectContract(capability)
	return &OperationExecution{
		SchemaVersion: OperationExecutionSchemaVersion,
		Plans:         plans,
		Effect:        effect,
		Retry: ExecutionRetryContract{
			Policy: "not-derived",
			Reason: "no declaration states a retry count, backoff or retryable class for this operation; a caller must not infer one from the run-plan",
		},
		Resources: ExecutionResourceContract{
			Derived: false,
			Reason:  "no declaration states CPU, memory, wall time, disk or transfer limits for this operation; a scheduler or host supplies them",
		},
		Evidence: ExecutionEvidenceContract{
			Journal:  "run-log",
			Attempts: "run-plan-runner",
			Receipt:  "not-declared",
			Outputs:  "declared-names-only",
			Reason:   "the run log records attempts and the plan's declared output names; an observed output digest or a confirmed-result receipt is a separate observation, not supplied by this contract",
		},
		Delegation: ExecutionDelegation{
			ExternalExecution: "not-derived",
			Reason:            "no declaration names an external execution environment for this operation; an admission from such an environment would still not be an execution result",
		},
		AuthorityLimits: []string{
			"execution-contract-is-not-execution-authority",
			"plan-membership-does-not-grant-scheduling-or-resource-reservation",
			"external-admission-is-not-execution",
			"unknown-effect-uses-the-shared-lookup-first-policy",
			"retry-resource-and-receipt-fields-state-their-own-absence",
		},
	}
}

func findCapability(world ir.World, id core.CanonicalID) (semantic.Capability, bool) {
	for _, namespace := range world.Semantics {
		for _, capability := range namespace.Capabilities {
			if capability.ID == id {
				return capability, true
			}
		}
	}
	return semantic.Capability{}, false
}

func executionPlanContract(world ir.World, plan semantic.RunPlan, position int) ExecutionPlanContract {
	out := ExecutionPlanContract{
		Plan:          string(plan.ID),
		Position:      position,
		Operations:    canonicalStrings(plan.Operations),
		Key:           canonicalStrings(plan.Key),
		Resume:        plan.Resume,
		Concurrency:   plan.Concurrency,
		Autonomy:      plan.Autonomy,
		Outputs:       canonicalStrings(plan.Outputs),
		DueTime:       "not-derived",
		DueTimeReason: "the run-plan declares which run a business date identifies, not when it starts; a scheduler or operator supplies the due time",
	}
	if position > 0 {
		out.DependsOn = canonicalStrings(plan.Operations[:position])
	}
	if len(plan.Key) > 0 {
		if period, calendar, ok := periodForBusinessDate(world, plan.Key[0]); ok {
			out.Period = period
			out.Calendar = calendar
		}
	}
	return out
}

func canonicalStrings(ids []core.CanonicalID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, string(id))
	}
	return out
}

// periodForBusinessDate finds the period whose business date is one of the
// plan's key attributes. An empty calendar stays empty: the period did not
// declare one, so the contract must not assume a default.
func periodForBusinessDate(world ir.World, key core.CanonicalID) (string, string, bool) {
	for _, namespace := range world.Semantics {
		for _, period := range namespace.Periods {
			if period.BusinessDate == key {
				return string(period.ID), string(period.Calendar), true
			}
		}
	}
	return "", "", false
}

func executionEffectContract(capability semantic.Capability) ExecutionEffectContract {
	effect := ExecutionEffectContract{
		Mode:               "none",
		UnknownPolicy:      "not-applicable",
		UnknownPolicyBasis: "the capability declares no data effect",
	}
	if capability.Effect == nil {
		return effect
	}
	effect.Mode = "declared"
	effect.Kind = string(capability.Effect.Kind)
	effect.Data = string(capability.Effect.Data)
	effect.UnknownPolicy = "lookup-first"
	effect.UnknownPolicyBasis = "a declared effect that ends without a known outcome is looked up before reprocessing; an admission or a completed status alone is not an applied effect"
	return effect
}
