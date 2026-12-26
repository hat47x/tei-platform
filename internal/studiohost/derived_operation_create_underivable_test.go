package studiohost

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/workspace"
)

// underivableCreateWorkspace is validationWorkspace whose one writable mapping
// also stores an attribute the Data does not declare. The surface takes the
// create inputs from the mapping, so it still names the create; the contract
// cannot state that input's type, so no form derives. The negative does not
// depend on how several aliases or mappings are resolved.
func underivableCreateWorkspace(t *testing.T) string {
	t.Helper()
	root := validationWorkspace(t)
	path := filepath.Join(root, "databases", "sales-core", "persistence", "order.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	const key = "    primary-key sales.order.order_id\n"
	if strings.Count(text, key) != 1 {
		t.Fatalf("the fixture's order mapping no longer has the shape this test edits:\n%s", text)
	}
	text = strings.Replace(text, key, "    column sales.order.undeclared -> undeclared storage varchar optional\n\n"+key, 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestACreateTheSurfaceNamesButNoFormDerivesIsRefusedBeforeTheService: the
// surface names the create but no operation form/contract can be derived. The
// create entrance must not invoke a write whose inputs nobody could check; it
// refuses as a business rejection before the service runs. The two-writer
// fixture stops reaching this refusal once the surface no longer names its
// create (#9416); this one still does.
func TestACreateTheSurfaceNamesButNoFormDerivesIsRefusedBeforeTheService(t *testing.T) {
	root := underivableCreateWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	operation := core.CanonicalID("ledger.create.sales.order")
	named := false
	for _, shown := range operations.DeriveOperationSurface(loaded.World, "ledger").Operations {
		named = named || shown.ID == string(operation)
	}
	if !named {
		t.Fatal("the surface no longer names this create, so the refusal below would not be the form's")
	}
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
		map[string]any{"sales.order.order_id": "1", "sales.order.status": "open"})
	if r.OK || r.Value != nil || r.Failure == nil {
		t.Fatalf("a create without a derivable form was not refused: %+v", r)
	}
	if r.Failure.Code != "OPERATION_NOT_DERIVED" {
		t.Fatalf("code=%s (%s), want OPERATION_NOT_DERIVED", r.Failure.Code, r.Failure.Message)
	}
	if !strings.Contains(r.Failure.Message, "cannot be derived") {
		t.Fatalf("message=%q, want the derivation refusal named", r.Failure.Message)
	}
	if r.Failure.Kind != "business_rejection" || r.Failure.EffectUnknown {
		t.Fatalf("kind=%q effectUnknown=%v, want a known-empty business rejection", r.Failure.Kind, r.Failure.EffectUnknown)
	}
	if service.ran {
		t.Fatal("an uncheckable create reached the execution service")
	}
}
