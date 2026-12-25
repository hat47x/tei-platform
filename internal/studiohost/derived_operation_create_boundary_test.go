package studiohost

import (
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/workspace"
)

// TestADerivedCreateWhoseFormCannotBeDerivedIsRefusedBeforeTheService: the
// standard-crud fixture is a negative fixture. It has two competing mappings,
// so no operation form/contract can be derived, whether or not the surface
// still names the create. The create entrance must not invoke a write whose inputs nobody
// could check; it refuses as a business rejection before the service runs.
func TestADerivedCreateWhoseFormCannotBeDerivedIsRefusedBeforeTheService(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "standard-crud", "workspace")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	operation := core.CanonicalID("ledger.create.sales.order")
	if _, formErr := operations.BuildOperationForm(loaded.World, "ledger", operation); formErr == nil {
		t.Fatal("the negative fixture now derives a form; this test and the positive fixtures need review")
	}
	service := &recordingExecution{result: capabilityinvoke.BusinessResult{
		Capability: "sales.order.register", Mode: capabilityinvoke.ResultOutcome, Outcome: "created",
	}}
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	host.Execution = service
	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.order",
		map[string]any{"sales.order.order_id": "1"})
	if r.OK || r.Value != nil || r.Failure == nil {
		t.Fatalf("a create without a derivable form was not refused: %+v", r)
	}
	if r.Failure.Code != "OPERATION_NOT_DERIVED" {
		t.Fatalf("code=%s (%s), want OPERATION_NOT_DERIVED", r.Failure.Code, r.Failure.Message)
	}
	if !strings.Contains(r.Failure.Message, "derived") {
		t.Fatalf("message=%q, want the derivation refusal named", r.Failure.Message)
	}
	if r.Failure.Kind != "business_rejection" || r.Failure.EffectUnknown {
		t.Fatalf("kind=%q effectUnknown=%v, want a known-empty business rejection", r.Failure.Kind, r.Failure.EffectUnknown)
	}
	if service.ran {
		t.Fatal("an uncheckable create reached the execution service")
	}
}
