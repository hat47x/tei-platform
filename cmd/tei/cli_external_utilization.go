package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/operations"
)

// runExternalUtilizationCommand prints what consuming one imported external
// operation would require, and what is missing.
//
// It is the utilization counterpart of `tei external-contract`. The import says
// what a document declares; this says what a TEI call would need on top of that
// — a base URL, a credential, a timeout, a retry rule, an idempotency key — and
// reports each as not-derived rather than filling it with a default.
//
// Nothing is called. No request is built, no host is contacted and no credential
// is read.
func runExternalUtilizationCommand(documentPath, outPath string) error {
	if documentPath == "" {
		return fmt.Errorf("external-utilization requires -document")
	}
	body, err := os.ReadFile(documentPath)
	if err != nil {
		return fmt.Errorf("read the external contract: %w", err)
	}
	contract, err := operations.ReadExternalContract(body)
	if err != nil {
		return err
	}
	surface := operations.DeriveExternalUtilizationSurface(contract)
	if outPath == "" {
		writeJSON(surface)
		return nil
	}
	encoded, err := json.MarshalIndent(surface, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}
