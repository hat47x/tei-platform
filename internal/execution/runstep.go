package execution

import (
	"context"
	"fmt"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/semantic/capabilityinvoke"
)

// The outcome a completed invocation answers with. The invocation completed,
// so the capability answered: whether that answer is a business acceptance or
// a business rejection is the capability's own outcome, which the runner
// reports rather than re-interpreting.
const stepOutcomeFromInvocation = "resolved"

// StepInvoker invokes one capability through a resolved Binding.
//
// It is the same boundary the effect runner uses (Invoker in effects.go), so a
// run step and an effect rule go through one invocation path rather than two.
type StepInvoker interface {
	InvokeCapability(
		ctx context.Context,
		applicationID, capabilityID core.CanonicalID,
		adapters driver.BindingAdapterResolver,
		input any,
	) (driver.CapabilityInvocation, error)
}

// RunStepInput is what one step of a run plan needs to invoke its capability.
type RunStepInput struct {
	// ApplicationID is the application the capability belongs to. A capability
	// is invoked through its application's bindings, not on its own.
	ApplicationID core.CanonicalID
	// Operation is the capability the step runs.
	Operation core.CanonicalID
	// Adapters resolve the resolved Binding to an implementation. A nil value
	// means no implementation was supplied, which is an error: running the
	// capability without one would be an invocation nobody implemented.
	Adapters driver.BindingAdapterResolver
	// Input is the invocation input. It is passed to the capability as-is;
	// this helper does not shape it.
	Input any
	// Reads are the declared inputs the step read, and the value each had when
	// it was read. They are carried into the answer so the observation can
	// report them: an unread input is reported as unread, which is a different
	// statement from a value that was read as empty.
	Reads []ReadValue
}

// RunStep invokes one capability, and answers with the result the run plan's
// StepFunc returns: the outcome the runner reports, what it said about it, and
// the reads carried through.
//
// The classification follows the capability's own contract:
//
//   - An invocation error is returned as an error. It is a technical failure of
//     the invocation to complete (Binding resolution, Adapter resolution,
//     Adapter fault, a Canonical contract breach), and the run cannot say what
//     the operation answered. The caller records it as it records a step that
//     failed; whether the effect landed is what the unresolved list is for.
//   - A business result the capability returned is answered with the outcome
//     the capability declared. The capability's outcome is its own answer to
//     whether the business step happened, so it is carried through rather than
//     re-interpreted here: a capability that answers a rejection is reporting a
//     business fact, and renaming it would lose that.
//
// The step's Detail is the invocation's outcome, so the observation carries
// what the capability said rather than an interpretation of it.
func RunStep(ctx context.Context, invoker StepInvoker, input RunStepInput) (StepResult, error) {
	if invoker == nil {
		return StepResult{}, fmt.Errorf("operation %s: capability invokerが指定されていません", input.Operation)
	}
	invocation, err := invoker.InvokeCapability(ctx, input.ApplicationID, input.Operation, input.Adapters, input.Input)
	if err != nil {
		return StepResult{}, fmt.Errorf("operation %s: %w", input.Operation, err)
	}
	step := StepResult{
		Operation: string(input.Operation),
		Status:    stepOutcomeFromInvocation,
		Detail:    string(invocation.Result.Outcome),
	}
	for _, read := range input.Reads {
		step.Reads = append(step.Reads, ReadValue{
			Name:   read.Name,
			Value:  read.Value,
			Unread: read.Unread,
		})
	}
	return step, nil
}

// capabilityInvokeMode is the invocation's own mode, kept here so the comment
// above and the code agree about what the invocation returns: the capability's
// answer is a Business result, which this helper maps onto the runner's
// three-valued outcome as "resolved", because the invocation completed.
var _ = capabilityinvoke.ResultOutput
