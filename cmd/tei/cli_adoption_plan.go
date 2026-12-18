package main

import (
	"fmt"
	"io"
	"strings"

	"tei/internal/adoption"
	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
	"tei/internal/validation"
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
	// adoptionAspectEvidence attaches the external structural candidates an
	// analyzer produced for the observed tables. It is a separate report
	// because the evidence lives outside the database: it says which tables
	// already have a candidate behind them, and never changes a coverage
	// state, satisfies a gate or becomes accepted meaning.
	adoptionAspectEvidence adoptionAspect = resultModeAdoptionEvidence
	// adoptionAspectModel reports the candidate model the projection derives
	// for each observed table, from the same snapshot the plan reads. It is
	// the plan's candidate half made concrete: what TEI WOULD declare for the
	// table, with the provenance the projection itself states, and nothing in
	// it accepted or written.
	adoptionAspectModel adoptionAspect = resultModeAdoptionModel
)

// adoptionAspects lists the accepted values in report order. `stages` projects
// the other two onto the release-plan phases this repository already uses, so a
// caller can see where each object sits in a migration instead of only whether
// it is adopted.
func adoptionAspects() []adoptionAspect {
	return []adoptionAspect{adoptionAspectTables, adoptionAspectRelations, adoptionAspectStages, adoptionAspectProgress, adoptionAspectActions, adoptionAspectOverview, adoptionAspectEvidence, adoptionAspectModel}
}

// adoptionAspectNames lists the accepted -aspect values as the caller types
// them. The refusal names every accepted value, because a refusal that lists
// two of seven sends the caller to the source to find the other five.
func adoptionAspectNames() []string {
	out := make([]string, 0, len(adoptionAspects()))
	for _, aspect := range adoptionAspects() {
		out = append(out, string(aspect))
	}
	return out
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
	return "", fmt.Errorf("adoption-plan: -aspect must be one of %s, not %q",
		strings.Join(adoptionAspectNames(), ", "), value)
}

// adoptionPlanJSON reports how much of one observed physical schema TEI holds
// in accepted form, per table or per foreign key, and which smallest increment
// would move the rest closer. It reads the Workspace and one saved schema
// snapshot; it never connects to a database, changes the World, writes a
// Source, or applies a migration.
//
// The external-evidence aspect reads one more file: the typed CandidateSet an
// analyzer produced for the same database. That attachment says which observed
// tables already have a structural candidate behind them. It changes no
// coverage state, satisfies no gate and accepts no meaning.
// adoptionPlanJSON is the JSON entry point: the report every machine reader
// already consumes. It is the same plan as `adoptionPlan` with -format json.
func adoptionPlanJSON(
	out io.Writer,
	workspacePath string, observedPaths pathList, previousPath, aspectValue, candidateSetPath string,
	extraArgs int,
) (int, error) {
	return adoptionPlan(out, workspacePath, observedPaths, previousPath, aspectValue, candidateSetPath, "json", extraArgs)
}

// adoptionPlan reports how much of one observed physical schema TEI holds in
// accepted form, in the format the caller asked for. Text states the same facts
// as the JSON for the aspects a person reads while adopting.
func adoptionPlan(
	out io.Writer,
	workspacePath string, observedPaths pathList, previousPath, aspectValue, candidateSetPath, format string,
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
	// The candidate set belongs to one aspect only. Requiring it there and
	// refusing it everywhere else keeps a caller from believing a file was
	// read when no aspect read it.
	if aspect == adoptionAspectEvidence {
		if strings.TrimSpace(candidateSetPath) == "" {
			return resultInvalidArgument(out, "adoption-plan",
				"adoption-plan: -aspect external-evidence requires -candidate-set, the typed REA CandidateSet/v0 JSON to attach")
		}
	} else if strings.TrimSpace(candidateSetPath) != "" {
		return resultInvalidArgument(out, "adoption-plan",
			"adoption-plan: -candidate-set is read by -aspect external-evidence only")
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return resultLoadFailure(out, "adoption-plan", err)
	}
	// The plan is computed from declarations, so it can only be as sound as
	// they are: a Mapping that points at undeclared Data, or two Mappings that
	// claim the same column of one table, is refused here with validation's own
	// diagnostic instead of being reported as a coverage state. Deciding
	// coverage over declarations the product would not stand behind would put a
	// plan's word on an invalid World.
	if diagnostics := validation.Validate(loaded.World); hasValidationError(diagnostics) {
		return resultValidationFailure(out, "adoption-plan", diagnostics)
	}
	// The overview plans several databases at once; its rows are a per-database
	// summary whose meaning is in the field names, so it answers JSON. Text
	// covers the three aspects a person reads while adopting.
	if aspect == adoptionAspectOverview && format != "" && format != "json" {
		return resultInvalidArgument(out, "adoption-plan",
			"adoption-plan: -aspect overview answers JSON only; -format text covers -aspect tables, relations and next-actions")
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
		return emitAdoptionPlanReport(out, string(aspect), result, workspaceIdentityPointer(loaded), format)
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
	case adoptionAspectEvidence:
		// The candidate set is read through the existing typed reader, so the one
		// candidate-set contract this repository has is the one that is checked:
		// schema version, effect, attempt provenance, content fingerprint,
		// authority limits and candidate identities. A second reader here would
		// be a second contract for the same bytes.
		set, err := readREAComparisonCandidateSet(candidateSetPath)
		if err != nil {
			return resultInvalidArgument(out, "adoption-plan", fmt.Sprintf(
				"adoption-plan: cannot read -candidate-set %s: %v", candidateSetPath, err))
		}
		result = adoption.AttachExternalEvidence(observed, set)
	case adoptionAspectModel:
		result = adoption.BuildModelCandidate(loaded.World, observed, schematosemantic.SavedSnapshotSource)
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
	return emitAdoptionPlanReport(out, string(aspect), result, workspaceIdentityPointer(loaded), format)
}

// hasValidationError reports whether any diagnostic is an error. Warnings are
// observations the plan can still be built on; errors are declarations the
// product would not stand behind, and building a plan over them would give the
// plan's word to an invalid World.
func hasValidationError(diagnostics []validation.Diagnostic) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == validation.Error {
			return true
		}
	}
	return false
}
