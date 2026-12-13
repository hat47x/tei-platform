package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestTheCLISurfacesShareTheDeclaredOnlyRefusal fixes the Consumer side of
// #8563 with the shipped command functions: `tei operation-contract`,
// `tei operation-form` and `tei operation-api` must refuse a declared-only
// operation with the SAME reason (the contract is derived only for operations
// the derivation carries), and must keep answering for an overridden operation.
func TestTheCLISurfacesShareTheDeclaredOnlyRefusal(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	outDir := t.TempDir()
	const application = "order_entry"
	// customer.customer has no reachable persistence mapping, so its reference
	// declaration stays origin=declared (it replaced no derived read).
	const declaredOperation = "order_entry.read.customer.customer"
	const overriddenOperation = "order_entry.list.sales.order"

	refusals := []struct {
		name string
		run  func(path string) error
	}{
		{"operation-contract", func(path string) error {
			return runOperationContractCommand(root, application, declaredOperation, path)
		}},
		{"operation-form", func(path string) error {
			return runOperationFormCommand(root, application, declaredOperation, "json", path)
		}},
		{"operation-api", func(path string) error {
			return runOperationAPICommand(root, application, declaredOperation, path)
		}},
	}
	for _, refusal := range refusals {
		path := filepath.Join(outDir, refusal.name+".json")
		err := refusal.run(path)
		if err == nil {
			t.Fatalf("%s answered for a declared-only operation", refusal.name)
		}
		for _, want := range []string{declaredOperation, "origin", "design intent"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("%s refusal must name %q: %v", refusal.name, want, err)
			}
		}
	}

	// The overridden operation is carried, so the same three commands still
	// answer for it. A replacement is not a removal of the contract.
	for _, answer := range refusals {
		path := filepath.Join(outDir, answer.name+"-overridden.json")
		var err error
		switch answer.name {
		case "operation-contract":
			err = runOperationContractCommand(root, application, overriddenOperation, path)
		case "operation-form":
			err = runOperationFormCommand(root, application, overriddenOperation, "json", path)
		case "operation-api":
			err = runOperationAPICommand(root, application, overriddenOperation, path)
		}
		if err != nil {
			t.Fatalf("%s refused an overridden operation: %v", answer.name, err)
		}
	}
}
