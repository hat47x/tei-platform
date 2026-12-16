package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/externalcall"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// runPlanResolve is the lookup the plan runner consults for an unresolved step.
//
// Two existing resolvers are composed here, at the entry layer:
//
//   - an operation whose capability declares a remote binding (`bind http-api`)
//     is looked up through the external call boundary's own three outcomes
//     (execution.ResolveFromExternalLookup);
//   - every other operation keeps the command-lifecycle lookup the command
//     already had (execution.ResolveFromLifecycle).
//
// A run that has neither configured keeps the older behaviour: unresolved steps
// stay blocked and the answer says a lookup is needed. This function invents no
// third rule; it only decides which existing resolver is asked about which
// operation.
func runPlanResolve(world ir.World, plan semantic.RunPlan, inputs runPlanInputs, keyValues []string, journal execution.Journal) execution.StepResolver {
	// Sampled steps are answered by the external lookup; every other operation is
	// answered from the run's durable receipts, which the preflight and the
	// runner build from the same store and key (ResolveFromReceipts). Returning
	// nil when no external lookup applies therefore leaves the lifecycle lookup
	// to them instead of installing a second, operation-name-only mapping.
	lifecycle := runPlanResolver(inputs, plan, keyValues, journal)
	external := runPlanExternalResolver(world, plan, inputs, keyValues)
	switch {
	case external == nil:
		return nil
	case lifecycle == nil:
		return external
	default:
		return func(ctx context.Context, operation core.CanonicalID) (execution.Resolution, error) {
			if runPlanOperationIsDelegated(world, operation) {
				return external(ctx, operation)
			}
			return lifecycle(ctx, operation)
		}
	}
}

// runPlanExternalResolver builds the external lookup resolver when the caller
// supplied a binding and a published document. A partial configuration is an
// error at construction time, reported through the resolver so the preflight's
// per-operation detail names the cause.
func runPlanExternalResolver(world ir.World, _ semantic.RunPlan, inputs runPlanInputs, keyValues []string) execution.StepResolver {
	if strings.TrimSpace(inputs.LookupBindingPath) == "" && strings.TrimSpace(inputs.LookupDocumentPath) == "" {
		return nil
	}
	if strings.TrimSpace(inputs.LookupBindingPath) == "" {
		return failingExternalLookup("run-plan: -lookup-binding is required when -lookup-document is set")
	}
	if strings.TrimSpace(inputs.LookupDocumentPath) == "" {
		return failingExternalLookup("run-plan: -lookup-document is required when -lookup-binding is set")
	}
	bindingBody, err := os.ReadFile(inputs.LookupBindingPath)
	if err != nil {
		return failingExternalLookup(fmt.Sprintf("run-plan: read -lookup-binding: %v", err))
	}
	binding, err := externalcall.ReadBinding(bindingBody)
	if err != nil {
		return failingExternalLookup(fmt.Sprintf("run-plan: -lookup-binding: %v", err))
	}
	documentBody, err := os.ReadFile(inputs.LookupDocumentPath)
	if err != nil {
		return failingExternalLookup(fmt.Sprintf("run-plan: read -lookup-document: %v", err))
	}
	contract, err := operations.ReadExternalContract(documentBody)
	if err != nil {
		return failingExternalLookup(fmt.Sprintf("run-plan: -lookup-document: %v", err))
	}
	if binding.Lookup == nil {
		return failingExternalLookup("run-plan: -lookup-binding declares no lookup request; a plan lookup needs one")
	}
	selector, err := runPlanLookupSelector(contract, inputs.LookupOperation)
	if err != nil {
		return failingExternalLookup(err.Error())
	}
	secret := ""
	if binding.Credential != nil && binding.Credential.Scheme != "none" {
		secret = os.Getenv(binding.Credential.Env)
	}
	keyFor := runPlanLookupKeyFor(inputs, world, keyValues)
	lookup := externalLookup{binding: binding, contract: contract, selector: selector, secret: secret}
	decide := runPlanObservedDecision(inputs.LookupObservedMeans)
	return execution.ResolveFromExternalLookup(lookup, keyFor, decide)
}

// runPlanObservation means values are the caller's own statement about what an
// observed inquiry answer means for the earlier attempt's effect. The projection
// (execution.DelegationLookup) deliberately leaves this undecided, so the CLI
// requires the caller to say it and defaults to leaving the step blocked.
const (
	runPlanObservedBlocked    = "blocked"
	runPlanObservedApplied    = "applied"
	runPlanObservedNotApplied = "not-applied"
)

func runPlanObservedDecision(means string) execution.ExternalEffectDecision {
	switch strings.TrimSpace(means) {
	case runPlanObservedApplied:
		return func(context.Context, core.CanonicalID, execution.ExternalLookupAnswer) (execution.Resolution, error) {
			return execution.ResolutionApplied, nil
		}
	case runPlanObservedNotApplied:
		return func(context.Context, core.CanonicalID, execution.ExternalLookupAnswer) (execution.Resolution, error) {
			return execution.ResolutionNotApplied, nil
		}
	default:
		// "blocked": the caller has not decided, so the resolver reports the
		// undecided question instead of reading the observation as applied.
		return nil
	}
}

// runPlanLookupSelector names the imported operation whose result inquiry the
// binding's lookup request addresses. A document with exactly one operation
// needs no flag; several operations need -lookup-operation so the lookup is not
// silently attached to the wrong one.
func runPlanLookupSelector(contract operations.ExternalContract, requested string) (string, error) {
	if selector := strings.TrimSpace(requested); selector != "" {
		return selector, nil
	}
	if len(contract.Operations) == 1 {
		operation := contract.Operations[0]
		if operation.OperationID != "" {
			return operation.OperationID, nil
		}
		return strings.ToUpper(operation.Method) + ":" + operation.Path, nil
	}
	return "", fmt.Errorf("run-plan: -lookup-document declares %d operations; name the one the lookup addresses with -lookup-operation", len(contract.Operations))
}

// runPlanLookupKeyFor maps an operation to the identity its earlier attempt sent
// under. Only an operation whose capability declares a remote binding is asked
// about: asking the external boundary about a step that ran here would answer
// "not found" for work that was never sent to it, and that answer would release
// a step on the strength of a question that was never about it.
func runPlanLookupKeyFor(inputs runPlanInputs, world ir.World, keyValues []string) execution.ExternalLookupKeyFor {
	template := strings.TrimSpace(inputs.LookupKeyTemplate)
	if template == "" {
		template = "{operation}"
	}
	runKey := ""
	return func(operation core.CanonicalID) string {
		if !runPlanOperationIsDelegated(world, operation) {
			return ""
		}
		key := strings.ReplaceAll(template, "{operation}", string(operation))
		if strings.Contains(key, "{runKey}") {
			if runKey == "" {
				runKey = runlog.RunKey(inputs.Plan, keyValues)
			}
			key = strings.ReplaceAll(key, "{runKey}", runKey)
		}
		return key
	}
}

// externalLookup is the execution.ExternalLookup seam over the merged external
// call boundary. It performs one bounded result inquiry per operation and maps
// the boundary's outcome word as it is, without reading the answer body's
// business meaning.
type externalLookup struct {
	binding  externalcall.Binding
	contract operations.ExternalContract
	selector string
	secret   string
}

func (l externalLookup) Lookup(ctx context.Context, key string) (execution.ExternalLookupAnswer, error) {
	answer := execution.ExternalLookupAnswer{Key: key}
	plan, err := externalcall.BuildLookupPlan(l.contract, l.binding, l.selector, key)
	if err != nil {
		return answer, fmt.Errorf("build the result inquiry for %s: %w", key, err)
	}
	result, err := externalcall.PerformLookup(ctx, l.contract, l.binding, plan, l.secret, nil)
	if err != nil {
		return answer, fmt.Errorf("inquire about %s: %w", key, err)
	}
	answer.Outcome = result.Outcome
	switch result.Outcome {
	case externalcall.OutcomeLookupError:
		if result.TransportError != "" {
			answer.Detail = result.TransportError
		} else if result.Lookup != nil {
			answer.Detail = fmt.Sprintf("the receiver answered %d, which the boundary records as %s",
				result.Lookup.Status, result.Lookup.Outcome)
		}
	case externalcall.OutcomeLookupObserved:
		// The observation is not the business answer: the state, digest and
		// conformance are recorded here, and the caller's decision turns them
		// into one of the plan's two answers.
		if result.Lookup != nil {
			answer.Detail = fmt.Sprintf("observed status %d, schema %q, conformance %q",
				result.Lookup.Status, result.Lookup.Schema, result.Lookup.Conformance.Status)
		}
	}
	return answer, nil
}

// failingExternalLookup returns a resolver that reports one cause instead of
// answering. Every unresolved operation then blocks with that cause named.
func failingExternalLookup(reason string) execution.StepResolver {
	return func(context.Context, core.CanonicalID) (execution.Resolution, error) {
		return "", fmt.Errorf("%s", reason)
	}
}

// runPlanOperationIsDelegated reports whether the capability declares a remote
// binding, read from the same delegation projection the preflight publishes.
func runPlanOperationIsDelegated(world ir.World, operation core.CanonicalID) bool {
	profile, ok := operations.ExecutionProfileForCapability(world, operation)
	return ok && strings.TrimSpace(profile.Delegation.Entry) != ""
}
