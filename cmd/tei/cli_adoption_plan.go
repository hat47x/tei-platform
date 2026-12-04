package main

import (
	"fmt"
	"io"

	"tei/internal/adoption"
	"tei/internal/database/physical"
	"tei/internal/workspace"
)

// adoptionAspect selects which half of the existing database the plan reports:
// the tables (Data coverage) or the foreign keys (Relation coverage). They are
// separate reports because they advance on different evidence: a table can be
// fully modelled while a foreign key it carries is only a physical constraint
// nobody has adopted as a business relation.
type adoptionAspect string

const (
	adoptionAspectTables    adoptionAspect = resultModeAdoptionTables
	adoptionAspectRelations adoptionAspect = resultModeAdoptionRelations
	adoptionAspectStages    adoptionAspect = resultModeAdoptionStages
	adoptionAspectProgress  adoptionAspect = resultModeAdoptionProgress
	adoptionAspectActions   adoptionAspect = resultModeAdoptionActions
	adoptionAspectOverview  adoptionAspect = resultModeAdoptionOverview
)

// adoptionAspects lists the accepted values in report order. `stages` projects
// the other two onto the release-plan phases this repository already uses, so a
// caller can see where each object sits in a migration instead of only whether
// it is adopted.
func adoptionAspects() []adoptionAspect {
	return []adoptionAspect{adoptionAspectTables, adoptionAspectRelations, adoptionAspectStages, adoptionAspectProgress, adoptionAspectActions, adoptionAspectOverview}
}

func parseAdoptionAspect(value string) (adoptionAspect, error) {
	if value == "" {
		return adoptionAspectTables, nil
	}
	for _, aspect := range adoptionAspects() {
		if string(aspect) == value {
			return aspect, nil
		}
	}
	return "", fmt.Errorf("adoption-plan: -aspect must be one of tables, relations, not %q", value)
}

// adoptionPlanJSON reports how much of one observed physical schema TEI holds
// in accepted form, per table or per foreign key, and which smallest increment
// would move the rest closer. It reads the Workspace and one saved schema
// snapshot; it never connects to a database, changes the World, writes a
// Source, or applies a migration.
//
// It is a result-envelope command like the other read-only projections, so a
// caller reads the same top-level keys and the same INVALID_ARGUMENT diagnostic
// as everywhere else.
func adoptionPlanJSON(
	out io.Writer,
	workspacePath string, observedPaths pathList, previousPath, aspectValue string,
	extraArgs int,
) (int, error) {
	if workspacePath == "" || len(observedPaths) == 0 {
		return resultInvalidArgument(out, "adoption-plan", "adoption-plan requires -workspace and -observed")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "adoption-plan", "adoption-plan does not accept positional arguments")
	}
	aspect, err := parseAdoptionAspect(aspectValue)
	if err != nil {
		return resultInvalidArgument(out, "adoption-plan", err.Error())
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return resultLoadFailure(out, "adoption-plan", err)
	}
	// The overview plans several databases at once, so it reads every -observed
	// snapshot. Every other aspect describes one database and uses the first.
	if aspect == adoptionAspectOverview {
		snapshots := make([]physical.SchemaSnapshot, 0, len(observedPaths))
		for _, path := range observedPaths {
			var snapshot physical.SchemaSnapshot
			if err := decodeJSONFile(path, &snapshot); err != nil {
				return resultInvalidArgument(out, "adoption-plan", fmt.Sprintf("adoption-plan: cannot read -observed %s: %v", path, err))
			}
			if snapshot.Database == "" {
				return resultInvalidArgument(out, "adoption-plan", fmt.Sprintf(
					"adoption-plan: -observed snapshot %s declares no database", path))
			}
			snapshots = append(snapshots, snapshot)
		}
		result := adoption.BuildOverview(loaded.World, snapshots)
		return emitResult(out, resultEnvelopeWithWorkspace("adoption-plan", string(aspect), result, workspaceIdentityPointer(loaded)), 0)
	}
	if len(observedPaths) > 1 {
		return resultInvalidArgument(out, "adoption-plan",
			"adoption-plan: -observed is repeatable only with -aspect overview; the other aspects describe one database")
	}
	observedPath := observedPaths[0]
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
	var result any
	switch aspect {
	case adoptionAspectRelations:
		result = adoption.BuildRelations(loaded.World, observed)
	case adoptionAspectStages:
		result = adoption.BuildStages(loaded.World, observed)
	case adoptionAspectActions:
		result = adoption.BuildNextActions(adoption.BuildStages(loaded.World, observed))
	case adoptionAspectProgress:
		// progress compares two observations, so it reads the earlier snapshot as
		// well. Without it there is nothing to compare and the caller gets an
		// argument error instead of a report that silently says nothing moved.
		if previousPath == "" {
			return resultInvalidArgument(out, "adoption-plan",
				"adoption-plan: -aspect progress requires -previous, the earlier observed schema snapshot")
		}
		var previous physical.SchemaSnapshot
		if err := decodeJSONFile(previousPath, &previous); err != nil {
			return resultInvalidArgument(out, "adoption-plan", fmt.Sprintf("adoption-plan: cannot read -previous: %v", err))
		}
		if previous.Database == "" {
			return resultInvalidArgument(out, "adoption-plan", "adoption-plan: -previous schema snapshot declares no database")
		}
		if previous.Database != observed.Database {
			return resultInvalidArgument(out, "adoption-plan", fmt.Sprintf(
				"adoption-plan: -previous observes database %s but -observed observes %s; a plan for one database cannot show progress of another",
				previous.Database, observed.Database))
		}
		result = adoption.BuildProgress(
			adoption.BuildStages(loaded.World, previous),
			adoption.BuildStages(loaded.World, observed),
		)
	default:
		result = adoption.Build(loaded.World, observed)
	}
	return emitResult(out, resultEnvelopeWithWorkspace("adoption-plan", string(aspect), result, workspaceIdentityPointer(loaded)), 0)
}
