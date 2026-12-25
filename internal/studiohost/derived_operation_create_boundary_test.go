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
// so the surface still names the create but no operation form/contract can be
// derived. The create entrance must not invoke a write whose inputs nobody
// could check; it refuses as a business rejection before the service runs.
func TestADerivedCreateWhoseFormCannotBeDerivedIsRefusedBeforeTheService(t *testing.T) {
	// This test uses the fixture source directly, not the helper that some
	// branches rewrite into a single-writer positive. The source keeps both
	// writer aliases, so the create stays underivable after the directional
	// route derivation (#9416) too.
	root, pathErr := filepath.Abs(filepath.Join("..", "..", "reference", "standard-crud", "workspace"))
	if pathErr != nil {
		t.Fatal(pathErr)
	}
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
	// Before the directional route split the surface still names the create
	// while its form cannot be derived; after it the same negative fixture has
	// no create operation at all. Both are the same pre-service refusal.
	if !strings.Contains(r.Failure.Message, "cannot be derived") &&
		!strings.Contains(r.Failure.Message, "is not derived for this application") {
		t.Fatalf("message=%q, want the derivation refusal named", r.Failure.Message)
	}
	if r.Failure.Kind != "business_rejection" || r.Failure.EffectUnknown {
		t.Fatalf("kind=%q effectUnknown=%v, want a known-empty business rejection", r.Failure.Kind, r.Failure.EffectUnknown)
	}
	if service.ran {
		t.Fatal("an uncheckable create reached the execution service")
	}
}
