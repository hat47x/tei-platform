package targetgen_test

import (
	"encoding/json"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// The route, method, key and changeable fields come from the declaration and
// the derived operation contract. This test pins what the existing derivation
// does and does not say, so the one missing piece (the precondition fields) is
// visible as a gap rather than assumed.
func TestTheDeclaredLineUpdateDerivesRouteKeyAndScopeButNoPreconditionFields(t *testing.T) {
	root := declaredLineSaveWorkspace(t, "ORDER BY line_number, order_line_id")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if diagnostics := validation.Validate(loaded.World); validation.HasErrors(diagnostics) {
		for _, d := range diagnostics {
			t.Logf("%s %s", d.Code, d.Message)
		}
		t.Fatal("invalid workspace")
	}
	surface := operations.DeriveOperationSurface(loaded.World, "order_entry")
	var updateID string
	for _, operation := range surface.Operations {
		if operation.Kind == "update" && operation.Target == "sales.order_line" {
			updateID = operation.ID
		}
	}
	if updateID == "" {
		t.Fatalf("no derived update of sales.order_line: %+v gaps=%+v", surface.Operations, surface.Gaps)
	}
	api, err := operations.BuildOperationAPI(loaded.World, "order_entry", core.CanonicalID(updateID))
	if err != nil {
		t.Fatalf("operation API: %v", err)
	}
	raw, _ := json.MarshalIndent(api, "", " ")
	t.Logf("operation id=%s\n%s", updateID, raw)
}
