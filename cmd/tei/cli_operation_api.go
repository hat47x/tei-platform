package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/operations"
)

// runOperationAPICommand prints the OpenAPI-shaped projection derived from one
// operation contract. It is a read-only projection of the same World the surface
// uses: no acceptance, no execution authority, and no invented HTTP route.
//
// The operation, application and workspace are all required. Without the
// operation a caller would receive a document that reads like "this application
// exposes one operation that takes nothing".
func runOperationAPICommand(workspacePath, applicationID, operationID, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("operation-api requires -workspace")
	}
	if applicationID == "" {
		return fmt.Errorf("operation-api requires -application")
	}
	if operationID == "" {
		return fmt.Errorf("operation-api requires -operation")
	}
	document, err := operations.OperationAPIWorkspace(workspacePath, applicationID, operationID)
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
