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
// World or the database.
//
// -format sql renders the proposed constraints as statements for a database
// owner to read. TEI still does not apply them: the statements are a proposal,
// and a rendered statement is not evidence that a constraint was added.
func runRuleConstraintPlanCommand(workspacePath, format, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("rule-constraint-plan requires -workspace")
	}
	switch format {
	case "", "json", "sql":
	default:
		return fmt.Errorf("rule-constraint-plan -format supports json or sql, not %q", format)
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	plan := validation.PlanRulePhysicalEnforcement(loaded.World)
	var payload any = plan
	if format == "sql" {
		payload = validation.RenderRuleConstraintSQL(plan)
	}
	if outPath == "" {
		writeJSON(payload)
		return nil
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}
