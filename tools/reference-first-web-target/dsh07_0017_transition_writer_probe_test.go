package main

import (
	"testing"

	"tei/internal/operations"
	"tei/internal/workspace"
)

// Quick feasibility probe: can the input-less approval transition select an
// explicit writer in the public reference workspace?
func TestDSH070017TransitionWriterSelectionProbe(t *testing.T) {
	root := normalStartTransitionWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, writer := range []string{
		"development/sales/sales_core.order",
		"development/sales/sales_core.order_line",
		"development/sales/sales_core",
	} {
		selected, err := operations.SelectUpdateWriter(loaded.World, "order_entry", normalStartTransitionOperation, writer)
		if err != nil {
			t.Logf("writer %q: refused: %v", writer, err)
			continue
		}
		update, err := operations.DeriveDeclaredUpdate(selected, "order_entry", normalStartTransitionOperation)
		if err != nil {
			t.Logf("writer %q: selected but derive failed: %v", writer, err)
			continue
		}
		t.Logf("writer %q: selected; update=%+v", writer, update)
	}
}
