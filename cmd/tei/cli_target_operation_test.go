package main

import (
	"path/filepath"
	"testing"
)

// -operation derives its route from a declaration and serves it beside the
// reader, so it is refused without a reader and for the C target.
func TestTargetOperationNeedsAReaderAndTheGoTarget(t *testing.T) {
	workspaceRoot := referenceWorkspaceForPlacement(t)
	for name, extra := range map[string][]string{
		"no reader": {},
		"c target":  {"-target", "c", "-reader", "x"},
	} {
		args := append([]string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "app"), "-plan", "-no-checkout", "-operation", "order_entry.update.sales.order_line"}, extra...)
		code, envelope := runTarget(t, args...)
		if code == 0 || envelope.OK {
			t.Fatalf("%s: the plan was accepted: code=%d", name, code)
		}
	}
}
