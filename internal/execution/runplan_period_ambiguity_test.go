package execution_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/operations"
)

// periodBinding builds one write operation bound to a capability and a period,
// the shape the surface derivation produces. A write over a period declares
// that the closed period rejects it, which is what makes the guard applicable
// at all (CheckPeriods skips an operation that declares no rejection).
func periodBinding(capability, period string) operations.Operation {
	return operations.Operation{
		ID:            "app.update." + capability,
		Kind:          "update",
		Binding:       capability,
		Period:        period,
		PeriodRejects: []string{"update"},
		Autonomy:      "attended",
	}
}

// TestAmbiguousPeriodBindingIsRefusedNotGuessed pins the case the guard used to
// answer wrongly: two applications bind the same capability to different
// periods. GuardCapability returns whichever binding it meets first, so an
// answer here would be an ordering accident. An unattended run must stop, not
// pick one.
func TestAmbiguousPeriodBindingIsRefusedNotGuessed(t *testing.T) {
	surface := operations.OperationSurface{Operations: []operations.Operation{
		periodBinding("sales.close", "sales.month"),
		periodBinding("sales.close", "sales.year"),
	}}
	// The states say both periods are open, so neither period itself refuses
	// the operation. Only the ambiguity may stop it.
	states := map[string]operations.PeriodState{
		"sales.month": operations.PeriodOpen,
		"sales.year":  operations.PeriodOpen,
	}
	reason := execution.PeriodPreconditions(surface, states)(core.CanonicalID("sales.close"))
	if reason == "" {
		t.Fatal("an ambiguous binding was accepted; the run would use whichever period came first")
	}
	for _, period := range []string{"sales.month", "sales.year"} {
		if !strings.Contains(reason, period) {
			t.Fatalf("the reason does not name %q: %q", period, reason)
		}
	}
}

// TestOnePeriodBindingStillAnswers keeps the narrow case working: one period
// per capability is the normal shape, and the guard reports it.
func TestOnePeriodBindingStillAnswers(t *testing.T) {
	surface := operations.OperationSurface{Operations: []operations.Operation{
		periodBinding("sales.close", "sales.month"),
	}}
	states := map[string]operations.PeriodState{"sales.month": operations.PeriodClosed}
	reason := execution.PeriodPreconditions(surface, states)(core.CanonicalID("sales.close"))
	if reason == "" {
		t.Fatal("a closed period did not stop the capability")
	}
	if !strings.Contains(reason, "closed") {
		t.Fatalf("reason=%q does not say the period is closed", reason)
	}
}

// TestSamePeriodFromSeveralOperationsIsNotAmbiguous is the negative control for
// the check: an application surely derives several operations over one period
// for the same capability (list, read, update). Those must not read as a
// conflict, or every ordinary workspace would stop.
func TestSamePeriodFromSeveralOperationsIsNotAmbiguous(t *testing.T) {
	surface := operations.OperationSurface{Operations: []operations.Operation{
		periodBinding("sales.close", "sales.month"),
		{ID: "app.list.sales.order", Kind: "list", Binding: "sales.close", Period: "sales.month", Autonomy: "unattended"},
		{ID: "app.read.sales.order", Kind: "read", Binding: "sales.close", Period: "sales.month", Autonomy: "unattended"},
	}}
	states := map[string]operations.PeriodState{"sales.month": operations.PeriodOpen}
	if reason := execution.PeriodPreconditions(surface, states)(core.CanonicalID("sales.close")); reason != "" {
		t.Fatalf("one period repeated by several operations read as ambiguous: %q", reason)
	}
}

// TestCapabilityWithoutAPeriodIsNotGuarded keeps the existing rule: a
// capability the surface binds to no period has no period rule to enforce.
func TestCapabilityWithoutAPeriodIsNotGuarded(t *testing.T) {
	surface := operations.OperationSurface{Operations: []operations.Operation{
		{ID: "app.update.sales.order", Kind: "update", Binding: "sales.close", Autonomy: "attended"},
	}}
	if reason := execution.PeriodPreconditions(surface, map[string]operations.PeriodState{"sales.month": operations.PeriodClosed})(core.CanonicalID("sales.close")); reason != "" {
		t.Fatalf("a capability with no period was refused: %q", reason)
	}
}
