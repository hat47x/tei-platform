package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/operations"
)

// runDataLinkageCommand prints how an application's data is linked to the
// databases that hold it: which alias reaches which Data, under which contract,
// and what the declaration says about writing it.
//
// It is a declaration-level answer. It does not select a Provider, name a host,
// open a connection or read a row — the Provider that is currently selected and
// whether the database is reachable are different questions.
func runDataLinkageCommand(workspacePath, applicationID, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("data-linkage requires -workspace")
	}
	surface, err := operations.DataLinkageWorkspace(workspacePath, applicationID)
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
