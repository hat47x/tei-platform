package targetgen

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/checkout"
	"tei/internal/codegen/inputrecord"
	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/codegen/workspaceinput"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// CGeneration is the identity of the C target's built-in path. The input
// record names it, so a receipt of a C generation is distinguishable from one
// of the Go target.
const CGeneration = "tei/target-generator-c"

// CGenerationVersion identifies the built-in C generator in input records.
const CGenerationVersion = "1.0.0"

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

	sourceObservation inputrecord.WorkspaceObservation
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
	loaded, err := workspace.LoadForGeneration(opts.Root)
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
		Generator: record.GeneratorPin{ID: CGeneration, Version: CGenerationVersion},
		Target:    record.TargetPin{Language: "c", Package: input.Prefix},
		Commit:    opts.Checkout.Commit,
		Changes:   opts.Checkout.Changes,
	}
	recordOptions.Rules = make([]string, 0, len(input.Rules))
	for _, rule := range input.Rules {
		recordOptions.Rules = append(recordOptions.Rules, string(rule.Validation.ID))
	}
	inputRecord, observation, err := inputrecord.FromLoadWithObservation(loaded, recordOptions)
	if err != nil {
		return CApplication{}, fmt.Errorf("record the inputs of this generation: %w", err)
	}
	files := make([]record.FileContent, 0, len(emitted.Files)+1)
	for _, file := range emitted.Files {
		files = append(files, record.FileContent{Path: file.Path, Content: file.Content})
	}
	return CApplication{Files: files, Input: inputRecord, Emitted: emitted, sourceObservation: observation}, nil
}

// CPublishOptions selects how the verified C bundle is published.
type CPublishOptions struct {
	Replace bool
	Atomic  bool
	// Place writes the bundle into a Host directory that may already hold files
	// the bundle does not manage. It cannot be combined with Atomic: replacing
	// the whole Host directory would throw the Host away.
	Place bool
	// SourceInventory emits a separate, versioned inventory in the publication.
	SourceInventory bool
}

// PublishOptions keeps the C path on the record discipline the Go path walks.
func (app CApplication) PublishOptions(dir string, opts CPublishOptions) (publish.Outcome, error) {
	files, err := app.cFiles(opts)
	if err != nil {
		return publish.Outcome{}, err
	}
	gen := app.cGeneration(opts, files)
	if opts.Atomic {
		if opts.Place {
			return publish.Outcome{}, fmt.Errorf("a placement cannot replace the whole Host directory")
		}
		return publish.PublishAtomically(dir, gen)
	}
	if opts.Place {
		return publish.Place(dir, gen)
	}
	return publish.Publish(dir, gen)
}

// PlanOptions reports what PublishOptions would write, without writing anything.
// It is the read-only half of the C path: the same bundle, the same records and
// the same publication decision, with no file written and no build performed.
func (app CApplication) PlanOptions(dir string, opts CPublishOptions) (publish.Outcome, error) {
	files, err := app.cFiles(opts)
	if err != nil {
		return publish.Outcome{}, err
	}
	gen := app.cGeneration(opts, files)
	if opts.Place {
		return publish.PlanPlace(dir, gen)
	}
	return publish.Plan(dir, gen)
}

// cFiles assembles the bundle's members and the records the options ask for.
func (app CApplication) cFiles(opts CPublishOptions) ([]record.FileContent, error) {
	files := app.Files
	if app.Input.Lock != "" || opts.SourceInventory {
		files = slices.Clone(files)
	}
	if app.Input.Lock != "" {
		// Record effective settings for replay at new paths. Replace is a
		// decision about an existing destination, not a replay setting.
		settings := struct {
			Schema          string `json:"schema"`
			Target          string `json:"target"`
			ObserveCheckout bool   `json:"observeCheckout"`
			SourceInventory bool   `json:"sourceInventory"`
			Atomic          bool   `json:"atomic"`
		}{
			Schema:          "tei.codegen.c-replay-settings/draft.1",
			Target:          app.Input.Target.Language,
			ObserveCheckout: app.Input.Commit != "",
			SourceInventory: opts.SourceInventory,
			Atomic:          opts.Atomic,
		}
		raw, err := json.Marshal(settings)
		if err != nil {
			return nil, fmt.Errorf("encode C replay settings: %w", err)
		}
		files = append(files, record.FileContent{Path: "c-replay-settings.json", Content: append(raw, '\n')})
	}
	if opts.SourceInventory {
		origin := app.sourceObservation
		if len(origin.SourceArtifacts) == 0 || origin.SourceRevision != app.Input.SourceRevision || origin.Workspace != app.Input.Workspace {
			return nil, fmt.Errorf("C Source inventory does not match the generation input record")
		}
		inventory := struct {
			Schema          string                 `json:"schema"`
			SourceRevision  string                 `json:"sourceRevision"`
			SourceArtifacts []sourceindex.Artifact `json:"sourceArtifacts"`
		}{"tei.codegen.source-inventory/draft.1", origin.SourceRevision, origin.SourceArtifacts}
		raw, err := json.Marshal(inventory)
		if err != nil {
			return nil, fmt.Errorf("encode C Source inventory: %w", err)
		}
		files = append(files, record.FileContent{Path: "source-inventory.json", Content: append(raw, '\n')})
	}
	return files, nil
}

// cGeneration assembles the publication from the bundle's files and its records.
func (app CApplication) cGeneration(opts CPublishOptions, files []record.FileContent) publish.Generation {
	return publish.Generation{Files: files, Input: app.Input, Writer: CGeneration, Replace: opts.Replace}
}
