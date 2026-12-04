package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/operations"
)

// runIntegrationSurfaceCommand prints the external connections an application's
// declared effect rules describe, and states plainly what they do not describe.
//
// It is the connection-side counterpart of runOperationAPICommand: the API
// documents say what an operation takes and answers, and this says which
// capability raises which effect around which step. Neither invents a route, a
// destination or a credential.
func runIntegrationSurfaceCommand(workspacePath, applicationID, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("integration-surface requires -workspace")
	}
	surface, err := operations.IntegrationSurfaceWorkspace(workspacePath, applicationID)
	if err != nil {
		return err
	}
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
