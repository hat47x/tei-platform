package targetgen

import (
	"context"
	"fmt"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/checkout"
	"tei/internal/codegen/inputrecord"
	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/codegen/workspaceinput"
	"tei/internal/workspace"
)

// CGeneration is the identity of the C target's built-in path. The input
// record names it, so a receipt of a C generation is distinguishable from one
// of the Go target.
const CGeneration = "tei/target-generator-c"

// CApplication is one generated C bundle, before anything writes it. It
// carries the same record discipline as the Go application: what the
// generation read (Input) and what it wrote (Files).
type CApplication struct {
	// Files are the generated C header and source.
	Files []record.FileContent
	// Input is what the generation read.
	Input record.InputRecord
	// Emitted is the cemit output the generated files came from.
	Emitted cemit.Output
}

// GenerateC lowers a Workspace's rules into one C bundle. It is the C
// counterpart of Generate: the same Load, the same input-record discipline,
// a different emitter.
//
// The prefix and scale are the C bundle's own knobs (the C prefix defaults to
// "tei"); the Workspace manifest's limits section decides the relation rules'
// memory limits, as it does for every C path.
func GenerateC(opts Options) (CApplication, error) {
	if opts.Root == "" {
		return CApplication{}, fmt.Errorf("C target generation needs a Workspace root")
	}
	if opts.ObserveCheckout {
		observation, err := checkout.Observe(context.Background(), opts.Root)
		if err != nil {
			return CApplication{}, fmt.Errorf("observe the checkout: %w", err)
		}
		opts.Checkout = Checkout{Commit: observation.Commit, Changes: observation.Changes}
	}
	loaded, err := workspace.Load(opts.Root)
	if err != nil {
		return CApplication{}, fmt.Errorf("load the Workspace: %w", err)
	}
	input, err := workspaceinput.PrepareC(loaded, "", 0)
	if err != nil {
		return CApplication{}, fmt.Errorf("prepare the Workspace's rules: %w", err)
	}
	emitted := cemit.Emit(input)
	if err := emitted.Err(); err != nil {
		return CApplication{}, fmt.Errorf("lower the Workspace's rules: %w", err)
	}

	recordOptions := inputrecord.Options{
		Root:      opts.Root,
		Generator: record.GeneratorPin{ID: CGeneration, Version: "1.0.0"},
		Target:    record.TargetPin{Language: "c", Package: input.Prefix},
		Commit:    opts.Checkout.Commit,
		Changes:   opts.Checkout.Changes,
	}
	recordOptions.Rules = make([]string, 0, len(input.Rules))
	for _, rule := range input.Rules {
		recordOptions.Rules = append(recordOptions.Rules, string(rule.Validation.ID))
	}
	inputRecord, err := inputrecord.FromLoad(loaded, recordOptions)
	if err != nil {
		return CApplication{}, fmt.Errorf("record the inputs of this generation: %w", err)
	}
	files := make([]record.FileContent, 0, len(emitted.Files)+1)
	for _, file := range emitted.Files {
		files = append(files, record.FileContent{Path: file.Path, Content: file.Content})
	}
	return CApplication{Files: files, Input: inputRecord, Emitted: emitted}, nil
}

// CPublishOptions selects how the verified C bundle is published.
type CPublishOptions struct {
	Replace bool
	Atomic  bool
}

// PublishOptions keeps the C path on the record discipline the Go path walks.
func (app CApplication) PublishOptions(dir string, opts CPublishOptions) (publish.Outcome, error) {
	gen := publish.Generation{Files: app.Files, Input: app.Input, Writer: CGeneration, Replace: opts.Replace}
	if opts.Atomic {
		return publish.PublishAtomically(dir, gen)
	}
	return publish.Publish(dir, gen)
}
