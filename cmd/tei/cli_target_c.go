package main

import (
	"fmt"
	"io"
	"os"
	"runtime"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/plugin"
	"tei/internal/targetgen"
)

// runTargetCommandC lowers a Workspace into a C bundle and publishes it. It
// keeps the record discipline the Go path walks: an input record, a manifest,
// and a diff from the previously published generation.
//
// The C path has no -build: the bundle compiles with the target's own
// cross-compiler, which the caller owns. It has no -rule filter either; a
// Workspace with a rule no C path can lower is refused whole.
func runTargetCommandC(cli targetCLIArgs, out io.Writer, sharedExecutable *record.ExternalInput) (int, error) {
	var executable record.ExternalInput
	var lockDigest string
	if cli.generatorLock != "" {
		var err error
		lockDigest, executable, err = verifyCGeneratorExecutable(cli.generatorLock)
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeInvalidPluginLock, err), 2)
		}
	}
	app, err := targetgen.GenerateC(targetgen.Options{
		Root: cli.workspace,
		// The command observes the checkout itself: the input record it
		// writes names the commit and the changes that were not committed,
		// which is what makes a generation from a working tree
		// distinguishable from one from a committed revision.
		ObserveCheckout: !cli.noCheckout,
	})
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, resultCodeWorkspaceLoadFailed, err), 2)
	}
	if lockDigest != "" {
		app.Input.Lock = lockDigest
		app.Input.ExternalInputs = append(app.Input.ExternalInputs, executable)
	}
	if sharedExecutable != nil {
		app.Input.ExternalInputs = append(app.Input.ExternalInputs, *sharedExecutable)
	}
	options := targetgen.CPublishOptions{
		Replace: cli.replace, Atomic: cli.atomic, Place: cli.place, SourceInventory: cli.sourceInventory,
	}
	if cli.plan {
		// A C plan is the same read-only publication decision as the Go plan:
		// the bundle and its records are assembled, the change is computed, and
		// nothing is written. The C bundle has no build this command performs,
		// so the build and verification stages are named as not run.
		planned, err := app.PlanOptions(cli.out, options)
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, targetPlacementFailureCode(err),
				fmt.Errorf("%s: %w", targetPlanRefusalMessage(cli.place), err)), 1)
		}
		return emitCPlanResult(out, cli, app, planned)
	}
	outcome, err := app.PublishOptions(cli.out, options)
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, targetPlacementFailureCode(err), err), 1)
	}
	result := targetResult{
		Workspace:         cli.workspace,
		Rules:             make([]targetRuleResult, 0, len(app.Emitted.Trace)),
		Files:             outcome.Manifest.Files,
		InputRecordDigest: outcome.Manifest.Input,
		Diff: targetDiffResult{
			Added:   outcome.Diff.Added,
			Removed: outcome.Diff.Removed,
			Changed: outcome.Diff.Changed,
			Kept:    outcome.Diff.Kept,
		},
		ClosureStatus: "not-built",
		Boundary:      targetBoundaryC,
	}
	if cli.place {
		result.Boundary = targetPlacementBoundary
		result.Placement = &targetPlacementReport{
			HostAware: outcome.HostAware,
			Previous:  outcome.Previous,
			Boundary:  targetPlacementBoundary,
		}
	}
	if cli.sourceInventory || lockDigest != "" || sharedExecutable != nil || cli.place {
		result.ManifestDigest = outcome.ManifestDigest
	}
	for _, trace := range app.Emitted.Trace {
		if err := trace.Validate(); err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetPublishFailed, err), 1)
		}
		result.Rules = append(result.Rules, targetRuleResult{
			ID:   string(trace.Element),
			Kind: trace.Role,
			File: trace.File,
		})
	}
	return emitResult(out, resultEnvelope(targetCommand, "generate", result), 0)
}

// emitCPlanResult reports the plan of a C bundle: the same shape the Go plan
// reports, with the build and verification stages named as not run because the
// C bundle is built and run by the target's own toolchain.
func emitCPlanResult(out io.Writer, cli targetCLIArgs, app targetgen.CApplication, planned publish.Outcome) (int, error) {
	stages := []targetPlanStage{
		{Name: "workspace-read", Status: "done", Detail: cli.workspace},
		{Name: "rule-lowering", Status: "done", Detail: fmt.Sprintf("%d rules lowered into C", len(app.Emitted.Trace))},
		{Name: "record-and-manifest", Status: "done", Detail: fmt.Sprintf("%d members planned", len(planned.Manifest.Files))},
		{Name: "publication-diff", Status: "done", Detail: diffDetail(planned.Diff)},
		{Name: "placement", Status: placementStageStatus(cli.place), Detail: placementStageDetail(cli.place)},
		{Name: "build", Status: "not-run", Detail: "a C bundle is built by the target's own cross-compiler, which this command does not run"},
		{Name: "execution-verification", Status: "not-run", Detail: "a C bundle has no executable this command could ask"},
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
		Files:             planned.Manifest.Files,
		InputRecordDigest: planned.Manifest.Input,
		Diff: targetDiffResult{
			Added:   planned.Diff.Added,
			Removed: planned.Diff.Removed,
			Changed: planned.Diff.Changed,
			Kept:    planned.Diff.Kept,
		},
		ClosureStatus: "not-built",
		Plan:          &plan,
		Boundary:      targetPlanBoundaryFor(cli.place),
	}
	for _, trace := range app.Emitted.Trace {
		if err := trace.Validate(); err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetPublishFailed, err), 1)
		}
		result.Rules = append(result.Rules, targetRuleResult{
			ID:   string(trace.Element),
			Kind: trace.Role,
			File: trace.File,
		})
	}
	return emitResult(out, resultEnvelope(targetCommand, "plan", result), 0)
}
func verifyCGeneratorExecutable(path string) (string, record.ExternalInput, error) {
	if runtime.GOOS != "linux" {
		return "", record.ExternalInput{}, fmt.Errorf("generator executable verification requires Linux procfs")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", record.ExternalInput{}, fmt.Errorf("read generator lock: %w", err)
	}
	lock, err := decodePluginLockBytes(path, raw)
	if err != nil {
		return "", record.ExternalInput{}, err
	}
	if len(lock.Environments) != 0 || len(lock.Generators) != 0 || len(lock.GenerationInputs) > 1 {
		return "", record.ExternalInput{}, fmt.Errorf("C generator lock must be a dedicated file containing only its executable pin")
	}
	image, err := readRunningGeneratorImage()
	if err != nil {
		return "", record.ExternalInput{}, err
	}
	pin, err := plugin.ResolveLockedGenerationInput(lock, plugin.GenerationInputGeneratorExecutable,
		targetgen.CGeneration, targetgen.CGenerationVersion, image)
	if err != nil {
		return "", record.ExternalInput{}, err
	}
	return record.Fingerprint(raw), record.ExternalInput{
		ID:      string(pin.Kind) + ":" + pin.ID,
		Version: pin.Version,
		Digest:  pin.Digest,
	}, nil
}

func readRunningGeneratorImage() ([]byte, error) {
	// Read the image that started this process, including after its original
	// path is replaced.
	image, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		return nil, fmt.Errorf("read the running generator image: %w", err)
	}
	return image, nil
}

// targetBoundaryC states the limit of the C result: the generation lowered
// rules and wrote files, which is not acceptance, conformance or execution
// authority, and the bundle compiles with the target's own toolchain.
const targetBoundaryC = "the rules were lowered into C and the files were written; compiling them with the target's toolchain, running them and accepting them are the caller's steps, and this is not Owner acceptance or execution authority"
