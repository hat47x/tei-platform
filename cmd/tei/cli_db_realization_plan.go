package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/operations"
)

// runDBRealizationPlanCommand prints, for each declared Contract Query and
// provider, which realization forms exist and which one a caller must select.
//
// It is a declaration-level answer. It does not open a connection, call a
// procedure or function, execute SQL, or measure performance. A plan that
// selects a realization says which declared candidate is the only executable
// one; it does not say that the database object or the SQL bytes are correct.
// Measurement records are observations declared elsewhere and are attached by
// identity, never produced or averaged here.
func runDBRealizationPlanCommand(workspacePath, databaseFilter, queryFilter, providerFilter string, measurementPaths []string, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("db-realization-plan requires -workspace")
	}
	surface, err := operations.DBRealizationWorkspace(workspacePath, databaseFilter, queryFilter, providerFilter, measurementPaths)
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
