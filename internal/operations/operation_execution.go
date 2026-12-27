package operations

import (
	"sort"

	"tei/internal/businesscalendar"
	"tei/internal/core"
	"tei/internal/failure"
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
	SchemaVersion string                  `json:"schemaVersion"`
	Plans         []ExecutionPlanContract `json:"plans"`
	// Class is the closed execution class this operation falls into, derived
	// from its kind and its declarations. It is a projection of facts stated
	// elsewhere in the contract, so a scheduler or a delegation target can
	// read one word instead of re-deriving the classification.
	Class           string                    `json:"class"`
	ClassBasis      string                    `json:"classBasis"`
	Effect          ExecutionEffectContract   `json:"effect"`
	Retry           ExecutionRetryContract    `json:"retry"`
	Resources       ExecutionResourceContract `json:"resources"`
	Evidence        ExecutionEvidenceContract `json:"evidence"`
	Delegation      ExecutionDelegation       `json:"delegation"`
	AuthorityLimits []string                  `json:"authorityLimits"`
}

// Execution classes. The set is closed so a caller can branch on it exhaustively;
// a class this projection cannot decide is never guessed.
const (
	// ExecutionClassPureComputation is an operation with no declared data
	// effect: it answers from its inputs. That is the shape a deliberately
	// side-effect-free job, such as the ETL slice, has.
	ExecutionClassPureComputation = "pure-computation"
	// ExecutionClassBusinessEffect is an operation whose capability declares a
	// data effect that lands in a database the application owns.
	ExecutionClassBusinessEffect = "business-effect"
	// ExecutionClassExternalCall is an operation whose work is handed to a
	// declared external endpoint. Admission there is not an execution result.
	ExecutionClassExternalCall = "external-call"
)

// executionClassFor derives the class from the capability's declared effect and
// the declared remote binding. External execution and a declared data effect
// are reported together when both are declared: an operation that writes
// through a remote endpoint is both, and picking one would hide the other.
//
// A list or read operation is not classed here: it names no capability
// (operation.Binding is empty), so it has no execution face at all, and its
// kind already says it reads. Inventing a class for it would be a second word
// for the same fact.
func executionClassFor(effect ExecutionEffectContract, delegation ExecutionDelegation) (string, string) {
	if effect.Mode == "declared" && delegation.Mode == "declared" {
		return ExecutionClassBusinessEffect + "+" + ExecutionClassExternalCall,
			"the capability declares a data effect and its command pattern declares a remote binding; the work both writes and is handed to an external endpoint"
	}
	if effect.Mode == "declared" {
		return ExecutionClassBusinessEffect, "the capability declares a data effect"
	}
	if delegation.Mode == "declared" {
		return ExecutionClassExternalCall, "the capability's command pattern declares a remote binding; it declares no data effect"
	}
	return ExecutionClassPureComputation, "the capability declares neither a data effect nor a remote binding, so the operation answers from its inputs"
}

// ExecutionPlanContract is one run-plan that contains this operation's
// binding capability.
type ExecutionPlanContract struct {
	Plan                 string               `json:"plan"`
	Position             *int                 `json:"position,omitempty"`
	Positions            []int                `json:"positions"`
	Operations           []string             `json:"operations"`
	DependsOn            []string             `json:"dependsOn,omitempty"`
	RepeatedCapabilities []string             `json:"repeatedCapabilities,omitempty"`
	StepIdentityReason   string               `json:"stepIdentityReason,omitempty"`
	Key                  []string             `json:"key,omitempty"`
	Resume               string               `json:"resume"`
	ResumeReason         string               `json:"resumeReason"`
	Concurrency          string               `json:"concurrency"`
	ConcurrencyReason    string               `json:"concurrencyReason"`
	Autonomy             string               `json:"autonomy"`
	AutonomyReason       string               `json:"autonomyReason"`
	Outputs              []string             `json:"outputs,omitempty"`
	PeriodKeys           []ExecutionPeriodKey `json:"periodKeys,omitempty"`
	Period               string               `json:"period,omitempty"`
	Calendar             string               `json:"calendar,omitempty"`
	DueTime              string               `json:"dueTime"`
	DueTimeReason        string               `json:"dueTimeReason"`
}

// ExecutionPeriodKey reports the declarations claiming one key attribute.
// Candidates are declaration facts, not proof that a schedule can be derived.
type ExecutionPeriodKey struct {
	Key        string                     `json:"key"`
	State      string                     `json:"state"`
	Candidates []ExecutionPeriodCandidate `json:"candidates,omitempty"`
}

type ExecutionPeriodCandidate struct {
	Period   string `json:"period"`
	Calendar string `json:"calendar,omitempty"`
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

// ExecutionRetryContract is the retry face, split into the two decisions that
// belong to different owners.
//
// The per-failure class is already decided by the command boundary, which
// classifies every failure into the shared vocabulary in internal/failure
// (retryable, not_retryable, lookup_first, the last when an effect may have
// landed). The number of attempts and any backoff are declared nowhere: a
// scheduler, a host or an operator supplies them. Calling the whole question
// "not-derived" would hide the half that is already answered, and calling it
// declared would claim a policy no declaration states.
type ExecutionRetryContract struct {
	// Policy names who decides. "boundary-classified" means the class comes
	// from the execution boundary's failure classification; there is no
	// operation-level retry policy to read.
	Policy string `json:"policy"`
	// Vocabulary lists the closed set of classes the boundary can answer.
	// They are the shared failure vocabulary, not a new one.
	Vocabulary []string `json:"vocabulary"`
	// Attempts states where the attempt budget lives: it is not declared for
	// this operation, so the scheduler or host supplies it.
	Attempts    string `json:"attempts"`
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
// execution environment. It is derived from the same declaration the
// operation-api projection reads: a capability's command pattern that declares
// `bind http-api` names a remote realization, so the fact is stated once and
// copied here rather than declared twice.
//
// A remote binding is still not an execution: an admission is not an
// execution result, and the contract says so in its reason.
type ExecutionDelegation struct {
	// Mode is "not-derived" when no declaration names an external execution
	// environment, and "declared" when a command pattern binds one.
	Mode string `json:"mode"`
	// Entry names the binding entry (http-api) when one is declared. It is the
	// declaration's own word, not a transport derived from the operation kind.
	Entry string `json:"entry,omitempty"`
	// Route and Method are the declared endpoint. They are copied from the
	// binding, which the operation-api projection also reads, so the two
	// cannot disagree.
	Route  string `json:"route,omitempty"`
	Method string `json:"method,omitempty"`
	// SecretRef is the name of the environment secret that carries the
	// credential. It is a name, never the value.
	SecretRef string `json:"secretRef,omitempty"`
	Reason    string `json:"reason"`
}

// operationExecutionFor derives the execution face of one operation.
//
// The face is present when the operation has something to say about execution:
// a run-plan names its capability, its command pattern declares an external
// execution environment, or the capability declares a receipt or a detail
// guard. Otherwise it is absent, and absence means "no execution declaration
// belongs to this operation", not "no execution happens". Plans is empty when
// only the non-plan facts apply, which states "no declared plan" instead of
// hiding the other facts with it.
func operationExecutionFor(world ir.World, applicationID core.CanonicalID, operation Operation) *OperationExecution {
	if operation.Binding == "" {
		return nil
	}
	capability, ok := capabilityFor(world, core.CanonicalID(operation.Binding))
	if !ok {
		return nil
	}
	var plans []ExecutionPlanContract
	for _, namespace := range world.Semantics {
		for _, plan := range namespace.RunPlans {
			var positions []int
			for index, operationID := range plan.Operations {
				if string(operationID) == operation.Binding {
					positions = append(positions, index)
				}
			}
			if len(positions) == 0 {
				continue
			}
			plans = append(plans, executionPlanContract(world, plan, positions))
		}
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].Plan < plans[j].Plan })
	effect := executionEffectContract(capability)
	delegation := executionDelegationFor(world, applicationID, operation.Binding, routeBasis(operation.Basis, operation.OverriddenBy))
	if len(plans) == 0 && delegation.Mode != "declared" &&
		capability.Receipt != semantic.ReceiptRequired && capability.DetailGuard != semantic.DetailGuardDigest {
		return nil
	}
	if plans == nil {
		plans = []ExecutionPlanContract{}
	}
	class, classBasis := executionClassFor(effect, delegation)
	return &OperationExecution{
		SchemaVersion: OperationExecutionSchemaVersion,
		Plans:         plans,
		Class:         class,
		ClassBasis:    classBasis,
		Effect:        effect,
		Retry: ExecutionRetryContract{
			Policy:      "boundary-classified",
			Vocabulary:  retryVocabulary(),
			Attempts:    "not-declared",
			MaxAttempts: 0,
			Reason:      "the class of a failure is decided by the command boundary, which classifies it into the shared failure vocabulary (retryable, not_retryable, lookup_first when an effect may have landed); the number of attempts and any backoff are declared nowhere, so a scheduler or host supplies them",
		},
		Resources: ExecutionResourceContract{
			Derived: false,
			Reason:  "no declaration states CPU, memory, wall time, disk or transfer limits for this operation; a scheduler or host supplies them",
		},
		Evidence:   executionEvidenceFor(capability),
		Delegation: delegation,
		AuthorityLimits: []string{
			"execution-contract-is-not-execution-authority",
			"plan-membership-does-not-grant-scheduling-or-resource-reservation",
			"external-admission-is-not-execution",
			"unknown-effect-uses-the-shared-lookup-first-policy",
			"retry-resource-and-receipt-fields-do-not-prove-execution",
		},
	}
}

// retryVocabulary returns the closed set of failure classes the command
// boundary can answer, in the order the shared vocabulary declares them. The
// values are the ones internal/failure defines; this function only names them
// for a reader of the contract, so the contract cannot drift into a second
// vocabulary.
func retryVocabulary() []string {
	return []string{
		string(failure.Retryable),
		string(failure.NotRetryable),
		string(failure.LookupFirst),
	}
}

// executionDelegationFor reports whether the operation's command pattern
// declares an external execution environment. It reuses the binding lookup the
// operation-api projection already performs, so a route and method here and in
// the OpenAPI projection are the same values from the same declaration.
func executionDelegationFor(world ir.World, applicationID core.CanonicalID, bindingID, basis string) ExecutionDelegation {
	binding := httpBindingForCapability(world, applicationID, bindingID, basis)
	if binding == nil {
		return ExecutionDelegation{
			Mode:   "not-derived",
			Reason: "no declaration names an external execution environment for this operation; an admission from such an environment would still not be an execution result",
		}
	}
	return ExecutionDelegation{
		Mode:      "declared",
		Entry:     binding.Entry,
		Route:     binding.Route,
		Method:    binding.Method,
		SecretRef: binding.SecretRef,
		Reason:    "the command pattern of this capability declares this binding; it names where the work is handed to, not that the work ran, and an admission from it is still not an execution result",
	}
}

// executionEvidenceFor reports requirements and record locations, never
// claims that a particular attempt produced a receipt or an output.
func executionEvidenceFor(capability semantic.Capability) ExecutionEvidenceContract {
	out := ExecutionEvidenceContract{
		Journal:  "run-log",
		Attempts: "run-plan-runner",
		Receipt:  "not-declared",
		Outputs:  "declared-names-only",
		Reason:   "the run log records attempts; output names belong to the plan declaration. An observed output digest or a confirmed-result receipt is separate evidence, not supplied by this contract.",
	}
	if capability.Receipt == semantic.ReceiptRequired {
		out.Receipt = "required"
		out.Reason += " The bound capability declares receipt required; this is a requirement for an operation identity and confirmed-result record, not evidence that either was recorded."
	}
	return out
}

func executionPlanContract(world ir.World, plan semantic.RunPlan, positions []int) ExecutionPlanContract {
	out := ExecutionPlanContract{
		Plan:              string(plan.ID),
		Positions:         append([]int(nil), positions...),
		Operations:        canonicalStrings(plan.Operations),
		Key:               canonicalStrings(plan.Key),
		Resume:            resumeValue(plan.Resume),
		ResumeReason:      resumeReason(plan.Resume),
		Concurrency:       concurrencyValue(plan.Concurrency),
		ConcurrencyReason: concurrencyReason(plan.Concurrency),
		Autonomy:          autonomyValue(plan.Autonomy),
		AutonomyReason:    autonomyReason(plan.Autonomy),
		Outputs:           canonicalStrings(plan.Outputs),
		DueTime:           "not-derived",
		DueTimeReason:     "the run-plan declares which run a business date identifies, not when it starts; a scheduler or operator supplies the due time",
	}
	// A single occurrence has one position and preceding sequence. With
	// multiple occurrences the singular fields would silently choose a step.
	if len(positions) == 1 {
		position := positions[0]
		out.Position = &position
		if position > 0 {
			out.DependsOn = canonicalStrings(plan.Operations[:position])
		}
	}
	counts := make(map[core.CanonicalID]int)
	for _, capability := range plan.Operations {
		counts[capability]++
	}
	for capability, count := range counts {
		if count > 1 {
			out.RepeatedCapabilities = append(out.RepeatedCapabilities, string(capability))
		}
	}
	sort.Strings(out.RepeatedCapabilities)
	if len(out.RepeatedCapabilities) > 0 {
		out.StepIdentityReason = "the plan repeats a capability; the run log identifies steps by capability ID, not occurrence. These positions describe the declaration, not independently identifiable execution steps."
	}
	var candidates []ExecutionPeriodCandidate
	for _, key := range plan.Key {
		item := ExecutionPeriodKey{Key: string(key), State: "not-declared"}
		for _, period := range businesscalendar.PeriodsForBusinessDate(world, key) {
			item.Candidates = append(item.Candidates, ExecutionPeriodCandidate{
				Period: string(period.ID), Calendar: string(period.Calendar),
			})
		}
		switch len(item.Candidates) {
		case 1:
			item.State = "unique"
		default:
			if len(item.Candidates) > 1 {
				item.State = "ambiguous"
			}
		}
		out.PeriodKeys = append(out.PeriodKeys, item)
		candidates = append(candidates, item.Candidates...)
	}
	// The singular projection is available only if there is exactly one
	// candidate across all keys. Do not silently select among periods.
	if len(candidates) == 1 {
		out.Period = candidates[0].Period
		out.Calendar = candidates[0].Calendar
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
