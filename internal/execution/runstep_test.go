package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/execution"
	"tei/internal/semantic/capabilityinvoke"
)

// testInvoker is an invoker that answers what the test tells it to.
type testInvoker struct {
	invocation driver.CapabilityInvocation
	err        error
}

func (t *testInvoker) InvokeCapability(
	ctx context.Context,
	applicationID, capabilityID core.CanonicalID,
	adapters driver.BindingAdapterResolver,
	input any,
) (driver.CapabilityInvocation, error) {
	return t.invocation, t.err
}

// outcomeResult builds a BusinessResult the capability answers with.
func outcomeResult(capability core.CanonicalID, outcome string) capabilityinvoke.BusinessResult {
	return capabilityinvoke.BusinessResult{
		Capability: capability,
		Mode:       capabilityinvoke.ResultOutcome,
		Outcome:    core.LocalName(outcome),
	}
}

// TestRunStepCarriesTheCapabilityOutcomeAndTheReads checks the answer the run
// plan's StepFunc returns: the outcome the capability declared, what it said,
// and the reads the step carried in.
func TestRunStepCarriesTheCapabilityOutcomeAndTheReads(t *testing.T) {
	operation := core.CanonicalID("sales.order.create")
	invoker := &testInvoker{invocation: driver.CapabilityInvocation{
		Result: outcomeResult(operation, "created"),
	}}
	step, err := execution.RunStep(context.Background(), invoker, execution.RunStepInput{
		ApplicationID: "sales_app",
		Operation:     operation,
		Input:         map[string]any{"orderId": "A-100"},
		Reads: []execution.ReadValue{
			{Name: "orderId", Value: "A-100"},
			{Name: "coupon", Unread: true},
		},
	})
	if err != nil {
		t.Fatalf("run step: %v", err)
	}
	if step.Operation != "sales.order.create" {
		t.Fatalf("the step is about %s", step.Operation)
	}
	// The invocation completed, so the step is resolved; whether the business
	// outcome was an acceptance or a rejection is what the capability's own
	// outcome says, carried in the detail.
	if step.Status != "resolved" {
		t.Fatalf("the step answered %q", step.Status)
	}
	if step.Detail != "created" {
		t.Fatalf("the step's detail is %q, want the capability's outcome", step.Detail)
	}
	// The reads are carried through: a reader of the observation sees the
	// value each declared input had when the step read it.
	if len(step.Reads) != 2 {
		t.Fatalf("the step carried %d reads, want 2", len(step.Reads))
	}
	if step.Reads[0].Name != "orderId" || step.Reads[0].Value != "A-100" {
		t.Fatalf("the first read is wrong: %+v", step.Reads[0])
	}
	if !step.Reads[1].Unread || step.Reads[1].Value != "" {
		t.Fatalf("the unread input is wrong: %+v", step.Reads[1])
	}
}

// TestRunStepReturnsTheInvocationError checks that a failure of the invocation
// to complete is returned as an error: the run cannot say what the operation
// answered, and the journal must record it rather than a made-up answer.
func TestRunStepReturnsTheInvocationError(t *testing.T) {
	operation := core.CanonicalID("sales.order.create")
	invoker := &testInvoker{err: context.DeadlineExceeded}
	_, err := execution.RunStep(context.Background(), invoker, execution.RunStepInput{
		ApplicationID: "sales_app",
		Operation:     operation,
	})
	if err == nil {
		t.Fatal("an invocation error was swallowed")
	}
	if !strings.Contains(err.Error(), "sales.order.create") {
		t.Fatalf("the error does not name the operation: %v", err)
	}
}

// TestRunStepRequiresAnInvoker checks the nil invoker is an error: invoking
// nothing and answering "resolved" would state something the attempt did not.
func TestRunStepRequiresAnInvoker(t *testing.T) {
	_, err := execution.RunStep(context.Background(), nil, execution.RunStepInput{
		ApplicationID: "sales_app",
		Operation:     "sales.order.create",
	})
	if err == nil {
		t.Fatal("a nil invoker was accepted")
	}
}
