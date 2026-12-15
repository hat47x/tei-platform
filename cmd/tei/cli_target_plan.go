package main

import (
	"fmt"
	"io"

	"tei/internal/codegen/record"
	"tei/internal/targetgen"
)

// targetPlanBoundary states the limit of a plan: it reports what the generation
// would write and how the published generation would change. Nothing was
// written, built or run, and the plan grants no acceptance or authority.
const targetPlanBoundary = "the plan reports what this generation would write and how the published generation would change; nothing was written, built or run, and this is not Owner acceptance, conformance or execution authority"

// targetPlanResult is the read-only plan part of a target result.
type targetPlanResult struct {
	// ReadOnly is true for every plan: the command wrote nothing.
	ReadOnly bool `json:"readOnly"`
	// Previous is true when the output directory already holds a published
	// generation, so a caller can tell a first publication from a change.
	Previous bool `json:"previous"`
	// Replace, Atomic and Place state the publication options the plan
	// describes.
	Replace bool `json:"replace"`
	Atomic  bool `json:"atomic"`
	Place   bool `json:"place"`
	// Stages names what this command did, and what it did not do. A stage that
	// was not run says so rather than being omitted, so a caller does not read
	// the plan as a completed generation.
	Stages []targetPlanStage `json:"stages"`
}

// targetPlanStage is one stage of the plan: what ran and what did not.
type targetPlanStage struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// runTargetPlanCommand reports what the generation would publish, without
// writing anything.
//
// The publication decision is the same one Publish makes: an edited published
// generation is refused unless -replace says otherwise, and a directory that
// holds no manifest is not adopted. The plan reports those refusals as a
// failure, so a caller learns before writing that the publish would stop.
func runTargetPlanCommand(cli targetCLIArgs, app targetgen.Application, out io.Writer) (int, error) {
	planned, err := app.PlanWithOptions(cli.out, targetgen.PublicationOptions{
		Replace: cli.replace,
		Atomic:  cli.atomic,
		Place:   cli.place,
	})
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, targetPlacementFailureCode(err),
			fmt.Errorf("%s: %w", targetPlanRefusalMessage(cli.place), err)), 1)
	}
	// The stage list states the generation's own order: the rules were read and
	// lowered, the publication was planned, and the two steps a plan does not
	// run are named rather than dropped.
	stages := []targetPlanStage{
		{Name: "workspace-read", Status: "done", Detail: cli.workspace},
		{Name: "rule-lowering", Status: "done", Detail: fmt.Sprintf("%d rules lowered", len(app.Rules))},
		{Name: "record-and-manifest", Status: "done", Detail: fmt.Sprintf("%d members planned", len(planned.Manifest.Files))},
		{Name: "publication-diff", Status: "done", Detail: diffDetail(planned.Diff)},
		{Name: "placement", Status: placementStageStatus(cli.place), Detail: placementStageDetail(cli.place)},
		{Name: "build", Status: "not-run", Detail: "a plan does not build; -build produces the executable"},
		{Name: "execution-verification", Status: "not-run", Detail: "a plan does not ask the application; -verify does"},
	}
	plan := targetPlanResult{
		ReadOnly: true,
		Previous: planned.Previous,
		Replace:  cli.replace,
		Atomic:   cli.atomic,
		Place:    cli.place,
		Stages:   stages,
	}
	result := targetResult{
		Workspace:         cli.workspace,
		Rules:             targetRuleResults(app.Rules),
		Files:             planned.Manifest.Files,
		InputRecordDigest: planned.Manifest.Input,
		Diff: targetDiffResult{
			Added:   planned.Diff.Added,
			Removed: planned.Diff.Removed,
			Changed: planned.Diff.Changed,
			Kept:    planned.Diff.Kept,
		},
		Reader:        targetReaderID(app.Reader),
		Warnings:      app.Warnings,
		ClosureStatus: "not-built",
		Plan:          &plan,
		Boundary:      targetPlanBoundaryFor(cli.place),
	}
	reportTargetSkippedRules(&result, app)
	return emitResult(out, resultEnvelope(targetCommand, "plan", result), 0)
}

// diffDetail states the change in one phrase, so a stage says what the plan
// found without the caller reading the groups.
func diffDetail(diff record.Diff) string {
	switch {
	case diff.Added == nil && diff.Removed == nil && diff.Changed == nil && diff.Kept == nil:
		return "no previous generation to compare; every member is a first publication"
	default:
		return fmt.Sprintf("%d added, %d removed, %d changed, %d kept",
			len(diff.Added), len(diff.Removed), len(diff.Changed), len(diff.Kept))
	}
}
