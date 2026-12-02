package main

import (
	"fmt"
	"io"

	"tei/internal/adoption"
	"tei/internal/database/physical"
	"tei/internal/workspace"
)

// adoptionPlanJSON reports, for one observed physical schema, which observed
// tables an accepted TEI mapping already covers and which smallest increment
// would move the rest closer. It reads the Workspace and one saved schema
// snapshot; it never connects to a database, changes the World, writes a
// Source, or applies a migration.
//
// It is a result-envelope command like the other read-only projections, so a
// caller reads the same top-level keys and the same INVALID_ARGUMENT diagnostic
// as everywhere else.
func adoptionPlanJSON(
	out io.Writer,
	workspacePath, observedPath string,
	extraArgs int,
) (int, error) {
	if workspacePath == "" || observedPath == "" {
		return resultInvalidArgument(out, "adoption-plan", "adoption-plan requires -workspace and -observed")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "adoption-plan", "adoption-plan does not accept positional arguments")
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return resultLoadFailure(out, "adoption-plan", err)
	}
	var observed physical.SchemaSnapshot
	if err := decodeJSONFile(observedPath, &observed); err != nil {
		return resultInvalidArgument(out, "adoption-plan", fmt.Sprintf("adoption-plan: cannot read -observed: %v", err))
	}
	if observed.Database == "" {
		return resultInvalidArgument(out, "adoption-plan", "adoption-plan: -observed schema snapshot declares no database")
	}
	if _, ok := findDatabase(loaded.World, observed.Database); !ok {
		return resultInvalidArgument(out, "adoption-plan", fmt.Sprintf(
			"adoption-plan: observed database %s is not declared in the workspace", observed.Database))
	}
	plan := adoption.Build(loaded.World, observed)
	return emitResult(out, resultEnvelopeWithWorkspace("adoption-plan", "", plan, workspaceIdentityPointer(loaded)), 0)
}
