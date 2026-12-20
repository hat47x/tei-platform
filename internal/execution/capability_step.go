package execution

import (
	"context"
	"fmt"
	"strings"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// CommandInvoker is the slice of the command boundary a plan step uses.
//
// It is the Invoker itself: the boundary that already validates typed inputs,
// checks the period, authorizes the caller, records the attempt, and reports an
// unknown effect. A run step must not restate those rules, so it calls the
// boundary instead of a narrower or wider one.
type CommandInvoker = command.Invoker

// PlanCommands resolves one plan operation to the command boundary's Request.
//
// A plan names capabilities; the command boundary needs an application, a
// pattern and a capability. The pattern is derived from the application's
// declarations: the patterns that use the operation's capability. One capability
// served by exactly one declared command pattern in the application is the case
// a plan can call without the caller naming the pattern by hand; more than one
// is ambiguous and is reported, not guessed at.
type PlanCommands struct {
	// Application is the application the plan runs inside.
	Application core.CanonicalID
	// world is the normalized declarations, read once.
	world ir.World
}

// NewPlanCommands builds the resolver over a loaded World.
func NewPlanCommands(world ir.World, application core.CanonicalID) PlanCommands {
	return PlanCommands{Application: application, world: world}
}

// Request resolves one operation to a command Request, with the values the
// caller supplied for that operation's inputs.
//
// The values are keyed by input name (`order=101` names the input `order`), the
// same spelling `tei view -command -input` uses, so one source of values serves
// both the single command and the plan that runs it.
func (p PlanCommands) Request(operation core.CanonicalID, values map[string]string) (command.Request, error) {
	patterns := p.patternsFor(operation)
	switch {
	case len(patterns) == 0:
		return command.Request{}, fmt.Errorf("operation %s: no declared command pattern in application %s uses this capability, so the plan cannot call it", operation, p.Application)
	case len(patterns) > 1:
		names := make([]string, 0, len(patterns))
		for _, pattern := range patterns {
			names = append(names, string(pattern.ID))
		}
		return command.Request{}, fmt.Errorf("operation %s: %d declared command patterns use this capability (%s); name the one to run instead of letting the plan pick", operation, len(patterns), strings.Join(names, ", "))
	}
	pattern := patterns[0]
	inputs := declaredInputs(p.capability(operation), values)
	// Expected-state and business-version bindings are declared on the
	// pattern's command, not on the capability. They are read by the same
	// command boundary as preconditions, so the filter must carry them too;
	// dropping them here would make the plan report a missing expected state
	// even though the caller supplied it under the declared name.
	for _, command := range patternCommands(pattern, operation) {
		for _, binding := range command.Inputs {
			if !binding.Expected {
				continue
			}
			value, ok := values[binding.Name]
			if !ok {
				continue
			}
			if inputs == nil {
				inputs = map[string]string{}
			}
			inputs[binding.Name] = value
		}
	}
	return command.Request{
		Application: p.Application,
		Pattern:     pattern.ID,
		Capability:  operation,
		// Only the inputs this capability declares, plus the expected-state
		// bindings its selected command declares, are carried. The plan has
		// one value map for every step, and each capability declares which
		// names it reads, so passing the rest would hand the boundary values
		// it ignores without a word. Filtering here makes "this step read
		// this value" a fact rather than a guess; the names left out are
		// reported by the preflight answer instead.
		Inputs: inputs,
	}, nil
}

// patternCommands returns the commands a pattern declares for one capability.
// A command pattern carries the capability itself; a record pattern carries it
// inside the interaction.
func patternCommands(pattern application.Pattern, capability core.CanonicalID) []application.InteractionCommand {
	if pattern.Interaction == nil {
		return nil
	}
	var out []application.InteractionCommand
	for _, command := range pattern.Interaction.Commands {
		if command.Capability == capability {
			out = append(out, command)
		}
	}
	return out
}

// capability returns the declared capability the operation names.
func (p PlanCommands) capability(operation core.CanonicalID) *semantic.Capability {
	for i := range p.world.Semantics {
		for j := range p.world.Semantics[i].Capabilities {
			if p.world.Semantics[i].Capabilities[j].ID == operation {
				return &p.world.Semantics[i].Capabilities[j]
			}
		}
	}
	return nil
}

// patternsFor returns the patterns of the application that run the capability,
// in declaration order. Both a command pattern that names the capability
// directly and a record pattern whose interaction commands include it count:
// `BuildCommandPlan` plans both, so the plan may call both.
func (p PlanCommands) patternsFor(capability core.CanonicalID) []application.Pattern {
	var found []application.Pattern
	for i := range p.world.Applications {
		app := p.world.Applications[i]
		if app.ID != p.Application {
			continue
		}
		for _, pattern := range app.Patterns {
			if pattern.Capability == capability {
				found = append(found, pattern)
				continue
			}
			if pattern.Interaction != nil {
				for _, command := range pattern.Interaction.Commands {
					if command.Capability == capability {
						found = append(found, pattern)
						break
					}
				}
			}
		}
	}
	return found
}

// CapabilityStepRunner runs a plan's operations through the command boundary.
//
// It is the bridge that was missing between `RunPlanBound` (which takes a
// StepFunc) and the real execution path (`command.Invoker`). The runner says
// which operation to run next; this runner derives the command Request from the
// declarations and hands it to the boundary, which does the rest — typed input
// validation, the period check, authorization, the lifecycle record, and the
// unknown-effect marker.
//
// What this type does NOT decide: which application runs the plan (the caller
// names it), where the input values come from (the caller supplies them per
// operation), and which executor/authorizer/recorder serve the boundary (the
// caller configures the Invoker). Those are the three open points the design
// left to the owner, and they stay with the caller — the runner only carries
// them through.
type CapabilityStepRunner struct {
	// Commands resolves each operation to the boundary's Request.
	Commands PlanCommands
	// Invoker is the command boundary the step runs through.
	Invoker CommandInvoker
	// Values are the input values for the plan's operations, keyed by input
	// name. One map serves the whole plan: an operation that takes `order`
	// reads `order`, the same spelling the single-command path uses.
	Values map[string]string
	// Receipt, when configured, records each step's attempt in a durable
	// lifecycle, keyed by the run, the operation and the attempt. A later
	// lookup reads the same store, so a step that ended without saying whether
	// its effect landed leaves a record the next attempt can consult.
	Receipt LifecycleReceipt
	// InFlight, when set, answers which runs of this plan are still unfinished.
	// A plan declaring `concurrency singleton` needs it; without it the runner
	// refuses rather than starting a run it cannot check.
	InFlight RunRecords
}

// invoke runs one step through the command boundary, recording the attempt in
// the receipt store when one is configured.
//
// The receipt is written before the boundary runs, so an attempt that ends
// without a recorded outcome still has a dispatched record to explain it. The
// wording of the lifecycle stages is the boundary's, not a new set here: it
// records dispatched, then observed or unknown exactly as the single-command
// path does.
func (r CapabilityStepRunner) invoke(ctx context.Context, request command.Request) (command.Result, error) {
	if !r.Receipt.Configured() {
		return r.Invoker.Invoke(ctx, request)
	}
	tracked := command.LifecycleInvoker{Invoker: r.Invoker, Lifecycle: r.Receipt.Store}
	// Takeover stays false: this attempt's command id has not been dispatched
	// before, because the attempt number is part of the id. A plan attempt
	// that follows a clean rejection is a new command, not a takeover of
	// the rejected one.
	return tracked.Invoke(ctx, request, command.DispatchOptions{
		CommandID:  r.Receipt.CommandID(core.CanonicalID(request.Capability)),
		Owner:      r.Receipt.Owner,
		Generation: r.Receipt.Generation,
	})
}

// readsFor returns what the step read, for the inputs the capability declares.
//
// A declared input the caller supplied a value for is recorded with that
// value. A declared input the caller did not supply is recorded as unread:
// "not read" is a different statement from a value that was read as empty,
// and the design keeps the two apart. Inputs the capability does not declare
// are not reported here: they are the boundary's business, and the boundary
// already validates them.
func (r CapabilityStepRunner) readsFor(operation core.CanonicalID) []ReadValue {
	capability := r.Commands.capability(operation)
	if capability == nil {
		return nil
	}
	reads := make([]ReadValue, 0, len(capability.Inputs))
	for _, parameter := range capability.Inputs {
		// The declared type rides with the read: a debugger's variable pane
		// shows the type beside the value, and the record carries both.
		declaredType := string(parameter.Type)
		value, supplied := r.Values[string(parameter.Name)]
		if supplied {
			reads = append(reads, ReadValue{Name: string(parameter.Name), Type: declaredType, Value: value})
			continue
		}
		reads = append(reads, ReadValue{Name: string(parameter.Name), Type: declaredType, Unread: true})
	}
	return reads
}

// StepFunc returns the runner as a StepFunc for `RunPlanBound`.
//
// The result's Status is "resolved" when the boundary returned a business
// result, "rejected" when the boundary refused the call as a business outcome
// (a closed period, a declined authorization, an invalid input — each already
// recorded by the boundary), and "failed" otherwise. An execution error that
// may have applied its effect sets EffectUnknown, so the run records the
// operation as unresolved instead of repeating a write that may have landed.
func (r CapabilityStepRunner) StepFunc() StepFunc {
	return func(ctx context.Context, operation core.CanonicalID) StepResult {
		result := StepResult{Operation: string(operation)}
		// The reads are recorded whether or not the step runs: what the step
		// would have read, and what it read, are both facts about the attempt.
		// A step that fails at the request has read nothing, so its reads are
		// the declared inputs marked unread.
		result.Reads = r.readsFor(operation)
		request, err := r.Commands.Request(operation, r.Values)
		if err != nil {
			result.Status = "failed"
			result.Detail = err.Error()
			return result
		}
		invocation, err := r.invoke(ctx, request)
		if err != nil {
			var execErr *command.ExecutionError
			if asExecutionError(err, &execErr) && execErr.EffectUnknown {
				result.Status = "failed"
				result.Detail = err.Error()
				result.EffectUnknown = true
				return result
			}
			// A business refusal (unauthorized, closed period, invalid input)
			// is the boundary's answer, not a run failure: the operation did
			// not run, so it may be retried in a later attempt.
			result.Status = "rejected"
			result.Detail = err.Error()
			return result
		}
		result.Status = "resolved"
		if invocation.Outcome != nil {
			result.Detail = "outcome " + string(invocation.Outcome.Name)
		}
		// The decision contents ride with the answer: the effect the capability
		// declared and applied, and whether an independent observer confirmed
		// it landed. A debugger's call-stack pane shows the frame and what it
		// changed; this is that, per step.
		if invocation.Effect != nil {
			result.Decision = &DecisionContents{
				EffectKind: string(invocation.Effect.Kind),
				EffectData: string(invocation.Effect.Data),
			}
			if invocation.Persistence != "" {
				result.Decision.Persistence = string(invocation.Persistence)
			}
		}
		return result
	}
}

// asExecutionError is a local errors.As, so this file does not grow an import
// for one call.
func asExecutionError(err error, target **command.ExecutionError) bool {
	for err != nil {
		if e, ok := err.(*command.ExecutionError); ok {
			*target = e
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// PlanRunRequest is what an unattended firing needs: the plan, its key values,
// the caller's input values, and the boundary to run through.
type PlanRunRequest struct {
	Plan      semantic.RunPlan
	KeyValues []string
	Values    map[string]string
	Commands  PlanCommands
	Invoker   CommandInvoker
	// Binding is the declaration this run is bound to, checked against the
	// journal before anything runs.
	Binding runlog.Binding
	// Journal is read for the last record of this run key; Append is called
	// only when a step actually runs.
	Journal Journal
	// Preconditions is the unattended stop condition.
	Preconditions PreconditionFunc
	// Breakpoints are the design's "pause here" specification: the operations
	// the run must stop before. They apply to an attended run as well — that
	// is what makes them breakpoints rather than refusals — and they ride the
	// unattended stop hook there.
	Breakpoints Breakpoints
	// Resolve, when set, is asked about recorded-unresolved operations before
	// they would run again.
	Resolve StepResolver
	// World is the loaded declarations, read only to answer which capability
	// declarations the plan's steps would trip over.
	World ir.World
	// Supplied states what the configured execution environment provides for
	// the declared requirements. The zero value states nothing, and an
	// unattended run then stops before a step whose capability declares
	// receipt or detailGuard instead of reporting success without them.
	Supplied SuppliedRequirements
	// Receipt, when configured, records each step's attempt in a durable
	// lifecycle keyed by run, operation and attempt. The same store answers a
	// later lookup, so the record a retry consults is the record this run left.
	Receipt LifecycleReceipt
	// InFlight, when set, answers which runs of this plan are still unfinished.
	// A plan declaring `concurrency singleton` needs it; without it the runner
	// refuses rather than starting a run it cannot check.
	InFlight RunRecords
}

// PlanRunResult is what one executed run answered: the decision the journal
// rules reached and the step results the boundary reported. A run that never
// ran a step still answers — the decision says why nothing ran.
type PlanRunResult struct {
	// Decision is the run decision: start (the run began), resume (it
	// continued from its checkpoint), or refuse (it may not run now).
	Decision runlog.Decision `json:"decision"`
	// Steps are the results of the operations that ran, in the order the plan
	// declares them. An empty list with a refuse decision means the run was
	// stopped before its first operation; an empty list with a start decision
	// means the plan declares no operations, which is a declaration question
	// rather than a run result.
	Steps []StepResult `json:"steps,omitempty"`
	// Durability names where the declared effects were applied: "none" for the
	// in-memory reference the command boundary holds, "real-postgres" for a
	// store the caller named and confirmed. An empty value means the run never
	// reached a step, so there is nothing to name.
	Durability string `json:"durability,omitempty"`
}

// RunPlanThroughCommands executes the plan for real: it binds to the journal,
// resolves what a lookup resolves, and runs the operations the preflight leaves
// ready, through the command boundary.
//
// It returns the run's decision and step results. The run is recorded through
// the Journal the caller supplied; a run that never runs a step records
// nothing.
func RunPlanThroughCommands(req PlanRunRequest) (runlog.Decision, []StepResult, error) {
	// A plan that declares one run at a time is checked before any step, and
	// a run whose declaration cannot be checked refuses: starting would break
	// the promise the plan made. The same rule answers the preflight, so the
	// two cannot disagree about a conflict.
	runKey := runlog.RunKey(string(req.Plan.ID), req.KeyValues)
	concurrency, err := checkSingleton(req.Plan, runKey, req.InFlight)
	if err != nil {
		return runlog.Decision{}, nil, err
	}
	if concurrency.conflict != "" {
		return runlog.Decision{}, nil, fmt.Errorf("%s", concurrency.conflict)
	}
	if concurrency.notChecked != "" {
		// A run cannot honour a promise it cannot check, so it refuses here
		// instead of starting and breaking it.
		return runlog.Decision{}, nil, fmt.Errorf("%s", concurrency.notChecked)
	}
	step := CapabilityStepRunner{Commands: req.Commands, Invoker: req.Invoker, Values: req.Values, Receipt: req.Receipt}
	// The declared requirements ride the same stop hook as the caller's
	// preconditions and the breakpoints. One hook answers every stop in
	// order, so a run cannot be stopped by one mechanism and started by
	// another: combineStops keeps the caller's reason first.
	preconditions := combineStops(req.Preconditions, RequirementStops(req.World, req.Plan, req.Supplied))
	// When the caller supplied no resolver of its own, the receipts this run
	// writes are also the answers a later lookup reads, so the resolver is built
	// from the same store and the same key against the attempt that sent.
	resolve := req.Resolve
	if resolve == nil && req.Receipt.Configured() {
		var last runlog.Record
		found := false
		if req.Journal != nil {
			record, ok, err := req.Journal.Last(runKey)
			if err != nil {
				return runlog.Decision{}, nil, err
			}
			last, found = record, ok
		}
		resolve = ResolveFromReceipts(req.Receipt.Store, runKey, last, found)
	}
	return RunPlanWithBreakpoints(context.Background(), req.Plan, req.KeyValues, req.Journal, step.StepFunc(), preconditions, resolve, req.Binding, req.Breakpoints)
}
