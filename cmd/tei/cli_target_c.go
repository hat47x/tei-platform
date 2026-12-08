package main

import (
	"io"

	"tei/internal/targetgen"
)

// runTargetCommandC lowers a Workspace into a C bundle and publishes it. It
// keeps the record discipline the Go path walks: an input record, a manifest,
// and a diff from the previously published generation.
//
// The C path has no -build: the bundle compiles with the target's own
// cross-compiler, which the caller owns. It has no -rule filter either; a
// Workspace with a rule no C path can lower is refused whole.
func runTargetCommandC(cli targetCLIArgs, out io.Writer) (int, error) {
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
	outcome, err := app.PublishOptions(cli.out, targetgen.CPublishOptions{
		Replace: cli.replace, Atomic: cli.atomic, SourceInventory: cli.sourceInventory,
	})
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, resultCodeTargetPublishFailed, err), 1)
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
		Boundary: targetBoundaryC,
	}
	if cli.sourceInventory {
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

// targetBoundaryC states the limit of the C result: the generation lowered
// rules and wrote files, which is not acceptance, conformance or execution
// authority, and the bundle compiles with the target's own toolchain.
const targetBoundaryC = "the rules were lowered into C and the files were written; compiling them with the target's toolchain, running them and accepting them are the caller's steps, and this is not Owner acceptance or execution authority"
