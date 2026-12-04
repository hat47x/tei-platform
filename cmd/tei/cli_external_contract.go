package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/operations"
)

// runExternalContractCommand reads one external API document and prints what it
// declares, stating plainly what TEI did not map.
//
// The document is a file, not a URL: this command never fetches. Reading an
// external contract is the first step of using an external API, and it is
// deliberately separate from calling one — a document that parses cleanly is a
// candidate a human decides about, not Accepted Meaning and not permission to
// send a request.
func runExternalContractCommand(documentPath, outPath string) error {
	if documentPath == "" {
		return fmt.Errorf("external-contract requires -document")
	}
	document, err := os.ReadFile(documentPath)
	if err != nil {
		return fmt.Errorf("read the external contract: %w", err)
	}
	contract, err := operations.ReadExternalContract(document)
	if err != nil {
		return err
	}
	if outPath == "" {
		writeJSON(contract)
		return nil
	}
	encoded, err := json.MarshalIndent(contract, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}
