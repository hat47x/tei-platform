package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// runOperationContractCommand prints the contract of one derived operation. It is
// a read-only projection of the same World the surface uses: no acceptance, no
// execution authority, and no new canonical element.
//
// The operation ID is required. Without it a caller would receive an empty
// answer that reads like "this operation declares nothing", which is exactly the
// gap this command exists to name.
func runOperationContractCommand(workspacePath, applicationID, operationID, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("operation-contract requires -workspace")
	}
	if operationID == "" {
		return fmt.Errorf("operation-contract requires -operation")
	}
	if applicationID == "" {
		return fmt.Errorf("operation-contract requires -application")
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	contract, err := operations.BuildOperationContract(
		loaded.World,
		core.MustCanonicalID(applicationID),
		core.MustCanonicalID(operationID),
	)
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
