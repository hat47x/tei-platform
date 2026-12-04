package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/operations"
)

// runApplicationAPICommand prints the API-shaped projection of one application:
// every operation the standard derivation carries for it, in one document.
//
// It is the whole-application view of runOperationAPICommand and shares its
// rule: schemas are derived from the contracts, and no route is invented. The
// document is read-only and grants no execution authority.
func runApplicationAPICommand(workspacePath, applicationID, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("application-api requires -workspace")
	}
	if applicationID == "" {
		return fmt.Errorf("application-api requires -application")
	}
	document, err := operations.ApplicationAPIWorkspace(workspacePath, applicationID)
	if err != nil {
		return err
	}
	if outPath == "" {
		writeJSON(document)
		return nil
	}
	encoded, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}
