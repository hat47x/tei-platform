package execution

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// PreflightSchemaVersion names the shape of a plan preflight.
const PreflightSchemaVersion = "tei.run-plan.preflight/v0"

// ErrRunPlanNotFound names a plan ID that no namespace declares.
var ErrRunPlanNotFound = errors.New("run plan not found")

// ErrRunPlanAmbiguous names a plan ID that matches more than one declaration
// once a short name is expanded.
var ErrRunPlanAmbiguous = errors.New("run plan ID is ambiguous")

// StepStatus is what the preflight says about one operation of a plan.
//
// The words are few, and each means one thing. "settled" is an operation an
// earlier attempt already finished, "ready" is one the next attempt would run,
// "blocked" is one a stop condition refuses before it starts, and
// "not-reached" is one after a refusal. A preflight never says "ran".
type StepStatus string

const (
	// StepSettled marks an operation recorded as finished in an earlier attempt.
	StepSettled StepStatus = "settled"
	// StepReady marks an operation the next attempt would run.
	StepReady StepStatus = "ready"
	// StepBlocked marks an operation a stop condition refuses before it starts.
	StepBlocked StepStatus = "blocked"
	// StepResolved marks an operation this attempt ran and that succeeded. It is
	// reserved for that: a step finished in an earlier attempt is StepSettled
	// (#6962 C3), and folding the two into one word would make a this-attempt
	// success and an already-done step read the same.
	StepResolved StepStatus = "resolved"
	// StepNotReached marks an operation the plan would not reach.
	StepNotReached StepStatus = "not-reached"
)

// PreflightStep is one operation of a plan, as the preflight reads it.
type PreflightStep struct {
	Operation string     `json:"operation"`
	Status    StepStatus `json:"status"`
	Detail    string     `json:"detail,omitempty"`
	// InputsNotRead names the supplied values this step's capability does not
	// declare. A plan has one value map for every step, so a name another step
	// declares would otherwise be carried here and ignored without a word.
	// Naming it makes the drop visible; it does not refuse the run, because a
	// shared map is a legitimate way to drive a plan.
	InputsNotRead []string `json:"inputsNotRead,omitempty"`
}

// Preflight is what a plan would do, decided without running anything.
//
// It answers the three questions a person asks before starting an unattended
// run: which run is this (runKey, attempt, fence epoch), what would happen to
// each operation, and which outputs the plan declares.
//
// It is not a second rule set. Decide, the recorded-steps skip and the
// unattended stop condition are the same code RunPlan uses, so a preflight
// that says "start" and a runner that refuses would be a defect here rather
// than a difference of opinion.
//
// It is also not an execution. No operation runs, no journal record is
// written, no business row is read. "ready" is what the declarations predict,
// not proof that the run will succeed.
type Preflight struct {
	SchemaVersion string   `json:"schemaVersion"`
	Effect        string   `json:"effect"`
	PlanID        string   `json:"planId"`
	RunKey        string   `json:"runKey"`
	Key           []string `json:"key"`
	KeyValues     []string `json:"keyValues"`
	Action        string   `json:"action"`
	Attempt       int      `json:"attempt"`
	FenceEpoch    int      `json:"fenceEpoch"`
	Decision      string   `json:"decision"`
	Autonomy      string   `json:"autonomy,omitempty"`
	Resume        string   `json:"resume,omitempty"`
	Concurrency   string   `json:"concurrency,omitempty"`
	// PreconditionsChecked says whether the stop conditions were consulted.
	// Only an unattended plan consults them, which is also true of the runner:
	// an attended plan leaves the refusal to the operation itself.
	PreconditionsChecked bool            `json:"preconditionsChecked"`
	Steps                []PreflightStep `json:"steps"`
	// StopAt names the operation the plan would stop before, when a stop
	// condition refuses it. Empty when every step would run.
	StopAt string `json:"stopAt,omitempty"`
	// Outputs lists the declared outputs. They are named, not read: reading
	// them would be a business-data read, and a preflight reads no data.
	Outputs []string `json:"outputs"`
	// Journal says whether a run record was observed: "absent" when no state
	// file was given, "missing" when one was given and holds no record for
	// this run key, "observed" when an earlier attempt was read.
	Journal string `json:"journal"`
	// Runnable is the one-line answer: the plan may start or resume now.
	// A refusal or a blocked step makes it false. It is a declaration-time
	// answer, not a reservation: another process may start the run first.
	Runnable bool `json:"runnable"`
	// DeclaredRequirements names every capability declaration the configured
	// execution environment does not supply (receipt required, detailGuard
	// digest). It is reported for attended and unattended plans alike: a
	// person reading the answer sees the declaration before running, and the
	// runner stops an unattended run on it.
	DeclaredRequirements []DeclaredRequirement `json:"declaredRequirements,omitempty"`
	// ConcurrencyReason says what the declared concurrency means for this
	// answer: that another run of the plan is unfinished, that one run at a
	// time was checked and is free, or that the declaration could not be
	// checked because no run-record source was supplied. An empty value means
	// the plan declares no concurrency strategy.
	ConcurrencyReason string `json:"concurrencyReason,omitempty"`
	// Delegation is the per-step material a scheduler or an executor
	// selection reads before it hands work to another execution
	// environment: which execution class each operation falls into, and
	// whether that work may be delegated to an environment that answers
	// only "admitted". It is omitted when the World was not supplied, because
	// "not read" must not be written as "nothing to delegate".
	Delegation []DelegationStep `json:"delegation,omitempty"`
	// Evidence states what a run of this plan would record, so a person
	// deciding whether to run can see the record before it exists. It is
	// derived from what the caller supplied, not from a flag this package
	// invents: a journal is a journal, a lifecycle store is a store.
	Evidence        RunEvidence `json:"evidence"`
	AuthorityLimits []string    `json:"authorityLimits"`
}

// DelegationStep is one plan operation's delegation material.
//
// It is a projection: the class, the remote binding and the eligibility reason
// are the ones the operation contract publishes, derived from the same
// declarations by the same functions. A caller must not re-derive them
// differently, so the profile names the operation rather than copying a second
// rule set into the planner.
type DelegationStep struct {
	Operation string `json:"operation"`
	Class     string `json:"class"`
	// Eligible states whether work may be handed to an execution environment
	// that answers only an admission. A declared data effect makes it
	// ineligible: an admission is not proof the effect landed.
	Eligible bool `json:"eligible"`
	// Reason names what would be lost by delegating anyway, or why nothing
	// is lost.
	Reason string `json:"reason"`
	// Entry names the declared remote binding entry, when the capability
	// declares one. It is the declaration's own word.
	Entry string `json:"entry,omitempty"`
	// Lookup states how a resume of this step would be looked up, when the
	// step declares a remote binding. A step that runs here has no external
	// lookup: its receipt is the run journal and the command lifecycle.
	Lookup *DelegationLookup `json:"lookup,omitempty"`
}

// PreflightRequest is what a preflight reads. Nothing here writes.
type PreflightRequest struct {
	Plan semantic.RunPlan
	// KeyValues are the values of the plan's declared keys, in declaration
	// order. A caller that has them by name uses KeyValuesFromInputs first.
	KeyValues []string
	// Journal is read for the last record of this run key; Append is never
	// called. A nil journal means the run state was not given: no earlier
	// attempt is visible, so the decision is to start.
	Journal Journal
	// Preconditions is the unattended stop condition. A nil value means no
	// check is configured, which for an unattended plan is not enough to run.
	Preconditions PreconditionFunc
	// Binding is the declaration this preflight is asking about. When it names
	// a plan or source revision and the recorded attempt names a different one,
	// the answer is "refuse": resuming would continue a declaration the earlier
	// attempt did not run under. An empty value claims nothing and keeps the
	// older behaviour.
	Binding runlog.Binding
	// Resolve, when given, is asked about each recorded-unresolved operation.
	// Without it the preflight reports such operations as blocked, exactly as
	// the runner does: the runner would stop and wait for a lookup. With it the
	// preflight can say what a lookup would conclude, so a person reading the
	// answer sees the resolved state instead of having to run the lookup by
	// hand. It must read only: the runner is the part that acts on an answer.
	Resolve StepResolver
	// World is the loaded declarations. It is read only to answer which
	// capability declarations a plan step would trip over; a request without
	// it reports no declared requirement, which is "not checked" rather than
	// "nothing is declared".
	World ir.World
	// Supplied is what the caller states its execution environment provides.
	// The zero value states nothing, and a capability declaring receipt or
	// detailGuard is then reported as unsatisfied instead of assumed met.
	Supplied SuppliedRequirements
	// LifecycleStore, when set and Resolve is nil, is where recorded attempts
	// are read from and where an executed run writes its receipts. The
	// preflight derives the receipt key from its own run key and attempt
	// (ReceiptKeys), so a reader built here and a writer built by the runner
	// from Attempt name the same operation identically. Supplying Resolve
	// instead keeps the caller in charge of the mapping.
	LifecycleStore command.StageLifecycle
	// Values are the operation input values the caller would run with, keyed
	// by input name. They are read only to report, per step, which supplied
	// names that step's capability does not declare: a step carries only
	// what it declares, so the rest would be ignored without a word. An
	// empty map reports nothing, which is "not checked" rather than "every
	// value is read".
	Values map[string]string
	// InFlight, when set, answers which runs of this plan are still unfinished.
	// A plan declaring `concurrency singleton` uses it to report a conflict;
	// without it the answer says the declaration was not checked, which is
	// different from "checked and free".
	InFlight RunRecords
}

// PreflightRun decides what the plan would do, without doing it.
func PreflightRun(req PreflightRequest) (Preflight, error) {
	plan := req.Plan
	out := Preflight{
		SchemaVersion: PreflightSchemaVersion,
		Effect:        "read-only",
		PlanID:        string(plan.ID),
		RunKey:        runlog.RunKey(string(plan.ID), req.KeyValues),
		KeyValues:     append([]string{}, req.KeyValues...),
		Key:           make([]string, 0, len(plan.Key)),
		Autonomy:      plan.Autonomy,
		Resume:        plan.Resume,
		Concurrency:   plan.Concurrency,
		Steps:         make([]PreflightStep, 0, len(plan.Operations)),
		Outputs:       []string{},
		Journal:       "absent",
		AuthorityLimits: []string{
			"a-preflight-does-not-execute-any-operation",
			"a-preflight-does-not-write-a-run-record",
			"a-preflight-does-not-read-business-data",
			"runnable-does-not-reserve-the-run",
			"preflight-does-not-accept-business-meaning",
		},
	}
	for _, key := range plan.Key {
		out.Key = append(out.Key, string(key))
	}
	for _, output := range plan.Outputs {
		out.Outputs = append(out.Outputs, string(output))
	}

	var last runlog.Record
	found := false
	if req.Journal != nil {
		record, ok, err := req.Journal.Last(out.RunKey)
		if err != nil {
			return Preflight{}, err
		}
		last, found = record, ok
		if found {
			out.Journal = "observed"
		} else {
			out.Journal = "missing"
		}
	}

	decision := runlog.DecideFor(plan.Resume, last, found, req.Binding)
	out.Action = string(decision.Action)
	out.Attempt = decision.Attempt
	out.FenceEpoch = decision.FenceEpoch
	out.Evidence = runEvidenceFor(out, req.Journal != nil, req.LifecycleStore != nil)
	// The resolver asks about the attempt that actually sent each unresolved
	// step, which the record carries. The latest attempt is not always the
	// sender: an attempt may only look and stop again.
	resolve := req.Resolve
	if resolve == nil && req.LifecycleStore != nil {
		resolve = ResolveFromReceipts(req.LifecycleStore, out.RunKey, last, found)
	}
	out.Decision = decision.Reason

	// A refusal decided nothing about the operations. Listing them as ready
	// would read as "these would have run", which is exactly the inference the
	// refusal exists to prevent.
	if decision.Action == runlog.Refuse {
		for _, operation := range plan.Operations {
			out.Steps = append(out.Steps, PreflightStep{
				Operation: string(operation),
				Status:    StepNotReached,
				Detail:    decision.Reason,
			})
		}
		out.Runnable = false
		return out, nil
	}

	var settled, unresolved []string
	if decision.Action == runlog.Resume {
		settled = append([]string{}, last.Steps...)
		unresolved = append([]string{}, last.Unresolved...)
	}
	out.PreconditionsChecked = plan.Autonomy == "unattended"

	// The declared requirements are reported for every run, attended or not:
	// a person reading the answer sees the declaration before running. The
	// stop below applies them only where nobody is present to notice the gap.
	out.DeclaredRequirements = DeclaredRequirementReport(req.World, plan, req.Supplied)
	requirementStops := RequirementStops(req.World, plan, req.Supplied)
	// The delegation material is a read-only projection of the same
	// declarations. It is reported even for a refused run: a person deciding
	// which work may leave this host needs the answer whatever the run's own
	// decision is.
	out.Delegation = DelegationStepsForPlan(req.World, plan)

	for _, operation := range plan.Operations {
		if containsStep(settled, string(operation)) {
			out.Steps = append(out.Steps, PreflightStep{
				Operation: string(operation),
				Status:    StepSettled,
				Detail:    "already finished in an earlier attempt",
			})
			continue
		}
		// The runner stops at the first blocked operation, so every operation
		// after it is not reached. The preflight says the same thing instead of
		// listing later operations as ready.
		if out.StopAt != "" {
			out.Steps = append(out.Steps, PreflightStep{
				Operation: string(operation),
				Status:    StepNotReached,
			})
			continue
		}
		// An unresolved effect is a stop condition of its own and it is
		// checked before the unattended conditions: the run would stop here
		// whatever the period says, because reprocessing a write that may have
		// landed is what the recovery rule forbids.
		if containsStep(unresolved, string(operation)) {
			// A resolver can answer the question the runner would ask. The
			// answers are reported, not acted on: this preflight never settles
			// a step, never clears the unresolved record, and never claims the
			// run may proceed past it.
			if resolve != nil {
				outcome, resolveErr := resolve(context.Background(), operation)
				switch {
				case resolveErr != nil:
					detail := reasonUnresolvedEffect + " (the lookup failed: " + resolveErr.Error() + ")"
					out.Steps = append(out.Steps, PreflightStep{
						Operation: string(operation),
						Status:    StepBlocked,
						Detail:    detail,
					})
					out.StopAt = string(operation)
					continue
				case outcome == ResolutionApplied:
					out.Steps = append(out.Steps, PreflightStep{
						Operation: string(operation),
						Status:    StepSettled,
						Detail:    "the earlier attempt's effect was found applied by the lookup",
					})
					continue
				case outcome == ResolutionNotApplied:
					out.Steps = append(out.Steps, PreflightStep{
						Operation: string(operation),
						Status:    StepReady,
						Detail:    "the earlier attempt's effect was found not applied by the lookup",
					})
					continue
				}
			}
			out.Steps = append(out.Steps, PreflightStep{
				Operation: string(operation),
				Status:    StepBlocked,
				Detail:    reasonUnresolvedEffect,
			})
			out.StopAt = string(operation)
			continue
		}
		if out.PreconditionsChecked {
			// A declared requirement the configured environment does not
			// supply is a stop of its own, and it is asked before the
			// caller's preconditions: the run would stop here whatever the
			// period says, because reporting success without the receipt or
			// the guard is the loss the declaration exists to prevent.
			if requirementStops != nil {
				if reason := requirementStops(operation); reason != "" {
					out.Steps = append(out.Steps, PreflightStep{
						Operation: string(operation),
						Status:    StepBlocked,
						Detail:    reason,
					})
					out.StopAt = string(operation)
					continue
				}
			}
			reason := reasonNoPreconditionCheck
			if req.Preconditions != nil {
				reason = req.Preconditions(operation)
			}
			if reason != "" {
				out.Steps = append(out.Steps, PreflightStep{
					Operation: string(operation),
					Status:    StepBlocked,
					Detail:    reason,
				})
				out.StopAt = string(operation)
				continue
			}
		}
		out.Steps = append(out.Steps, PreflightStep{Operation: string(operation), Status: StepReady})
	}

	// A step carries only the inputs its capability declares, so a value
	// supplied for another step would otherwise be dropped without a word.
	// The report names it; it does not refuse the run, because one shared
	// map driving several steps is a legitimate way to call a plan.
	if len(req.Values) > 0 {
		for i := range out.Steps {
			capability, ok := declaredCapabilityPointer(req.World, core.CanonicalID(out.Steps[i].Operation))
			if !ok {
				continue
			}
			notRead := InputsNotReadByStep(capability, req.Values)
			if len(notRead) > 0 {
				expected := expectedInputNamesForOperation(req.World, core.CanonicalID(out.Steps[i].Operation))
				if len(expected) > 0 {
					skip := make(map[string]bool, len(expected))
					for _, name := range expected {
						skip[name] = true
					}
					filtered := notRead[:0]
					for _, name := range notRead {
						if !skip[name] {
							filtered = append(filtered, name)
						}
					}
					notRead = filtered
				}
			}
			out.Steps[i].InputsNotRead = notRead
		}
	}

	// The run may start when no stop condition holds; the declared concurrency
	// is then checked with the same rule the runner applies, so a preflight
	// that says runnable and a runner that refuses would be a defect here.
	out.Runnable = out.StopAt == ""
	concurrency, err := checkSingleton(plan, out.RunKey, req.InFlight)
	if err != nil {
		return out, err
	}
	switch {
	case concurrency.conflict != "":
		out.ConcurrencyReason = concurrency.conflict
		out.Runnable = false
	case concurrency.notChecked != "":
		// The declaration could not be verified. The rest of the answer is
		// still the answer; this one question is reported as unasked rather
		// than answered, and the runner refuses to start on it.
		out.ConcurrencyReason = concurrency.notChecked
	case plan.Concurrency == "singleton":
		out.ConcurrencyReason = "the plan declares one run at a time and no other run of it is unfinished"
	}
	return out, nil
}

// KeyValuesFromInputs orders the values a caller supplied by name into the
// declaration order of the plan's keys.
//
// A key is named either by its canonical attribute ID (`sales.period.month`)
// or by its local name (`month`). The local name is accepted only when it
// names exactly one declared key: two namespaces that both declare `month`
// must be told apart, not guessed. A declared key with no value, or a value
// that names no declared key, is an error: a run key built from a partial or
// misspelled set would identify a different run.
func KeyValuesFromInputs(plan semantic.RunPlan, given map[string]string) ([]string, error) {
	if len(plan.Key) == 0 {
		return nil, fmt.Errorf("run plan %s declares no key, so a run cannot be identified", plan.ID)
	}
	// A name that matches no declared key is checked first. Otherwise a caller
	// that misspelled the only key would be told the key has no value, which
	// hides the typo behind a claim about the plan.
	declared := make(map[string]bool, len(plan.Key)*2)
	for _, key := range plan.Key {
		declared[string(key)] = true
		if index := strings.LastIndex(string(key), "."); index >= 0 && index+1 < len(string(key)) {
			declared[string(key)[index+1:]] = true
		}
	}
	var unknown []string
	for name := range given {
		if !declared[name] {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("run plan %s: %s names no declared key (%s)",
			plan.ID, strings.Join(unknown, ", "), joinCanonicalIDs(plan.Key))
	}
	chosen := make(map[core.CanonicalID]string, len(plan.Key))
	used := make(map[string]bool, len(given))
	for _, key := range plan.Key {
		candidates := []string{string(key)}
		if index := strings.LastIndex(string(key), "."); index >= 0 && index+1 < len(string(key)) {
			candidates = append(candidates, string(key)[index+1:])
		}
		found := ""
		for _, candidate := range candidates {
			if _, ok := given[candidate]; !ok || used[candidate] {
				continue
			}
			if found != "" {
				return nil, fmt.Errorf("run plan %s: %q and %q both name key %s; give one",
					plan.ID, found, candidate, key)
			}
			found = candidate
		}
		if found == "" {
			return nil, fmt.Errorf("run plan %s: no value was given for key %s", plan.ID, key)
		}
		chosen[key] = found
		used[found] = true
	}
	values := make([]string, 0, len(plan.Key))
	for _, key := range plan.Key {
		values = append(values, given[chosen[key]])
	}
	return values, nil
}

// joinCanonicalIDs renders IDs for an error message.
func joinCanonicalIDs(ids []core.CanonicalID) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, string(id))
	}
	return strings.Join(parts, ", ")
}

// FindRunPlan resolves a plan ID against the World.
//
// An exact canonical ID wins. A short name (`monthly_close`) is expanded only
// when exactly one declared plan ends with `.monthly_close`; two matches are
// reported as ambiguous rather than resolved by declaration order.
func FindRunPlan(world ir.World, id string) (semantic.RunPlan, error) {
	plans := DeclaredRunPlans(world)
	var exact, short []semantic.RunPlan
	suffix := "." + id
	for _, plan := range plans {
		if string(plan.ID) == id {
			exact = append(exact, plan)
			continue
		}
		if strings.HasSuffix(string(plan.ID), suffix) {
			short = append(short, plan)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return semantic.RunPlan{}, fmt.Errorf("%w: %q is declared more than once", ErrRunPlanAmbiguous, id)
	}
	switch len(short) {
	case 1:
		return short[0], nil
	case 0:
		return semantic.RunPlan{}, fmt.Errorf("%w: no declaration matches %q", ErrRunPlanNotFound, id)
	default:
		return semantic.RunPlan{}, fmt.Errorf("%w: %q matches %d declared plans; give the canonical ID",
			ErrRunPlanAmbiguous, id, len(short))
	}
}

// DeclaredRunPlans lists every plan the World declares, ordered by ID so the
// answer does not depend on the order the namespaces were loaded.
func DeclaredRunPlans(world ir.World) []semantic.RunPlan {
	var plans []semantic.RunPlan
	for _, namespace := range world.Semantics {
		plans = append(plans, namespace.RunPlans...)
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].ID < plans[j].ID })
	return plans
}
