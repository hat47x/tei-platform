package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/validation"
	"tei/internal/workspace"
)

// runRuleConstraintPlanCommand prints a read-only plan for closing the gap between
// relation-unique rules and their physical enforcement. It does not change the
// World or the database, and it does not render executable DDL.
func runRuleConstraintPlanCommand(workspacePath, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("rule-constraint-plan requires -workspace")
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	plan := validation.PlanRulePhysicalEnforcement(loaded.World)
	if outPath == "" {
		writeJSON(plan)
		return nil
	}
	encoded, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}
