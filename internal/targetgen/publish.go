package targetgen

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"tei/internal/codegen/buildclosure"
	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
)

// Publish verifies the Target-specific correspondence between the selected
// Rules, their input record and the application before writing any file.
func (app Application) Publish(dir string, replace bool) (publish.Outcome, error) {
	return app.PublishWithOptions(dir, PublicationOptions{Replace: replace})
}

// PublicationOptions selects how the verified application is published.
// Closure is the optional record returned by building the same application.
// Binary is the executable that build produced, when the caller built one.
type PublicationOptions struct {
	Replace bool
	Atomic  bool
	// Place writes into a Host directory that may already hold files the
	// generation does not manage. Only the member paths are considered; an
	// unrelated Host file is left alone. It cannot be combined with Atomic:
	// replacing the whole Host directory would throw away the Host.
	Place   bool
	Closure *buildclosure.Closure
	// Binary is the built executable. When it is not nil it is published
	// beside the sources, so a caller that built the application receives a
	// program it can run instead of a digest of bytes the build discarded.
	Binary []byte
	// Optional module files returned by Build. Source-only publication does
	// not add a module to a receiving project.
	GoMod []byte
	GoSum []byte
}

// BinaryName is the name the built executable is published under. It carries
// no platform extension: the generation names one file, and a caller that needs
// ".exe" adds it when copying the file out.
const BinaryName = "target-app"

// PublishWithOptions checks the complete Target output before either write path.
func (app Application) PublishWithOptions(dir string, opts PublicationOptions) (publish.Outcome, error) {
	gen, err := app.publication(dir, opts)
	if err != nil {
		return publish.Outcome{}, err
	}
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

// PlanWithOptions reports the publication PublishWithOptions would write,
// without writing anything.
//
// The caller uses it to see the members and the change from the generation
// already published before deciding to place a new one. The refusals are the
// same: a published generation whose files a person changed is refused unless
// the options replace it, and a directory that holds no manifest is not
// adopted.
func (app Application) PlanWithOptions(dir string, opts PublicationOptions) (publish.Outcome, error) {
	gen, err := app.publication(dir, opts)
	if err != nil {
		return publish.Outcome{}, err
	}
	if opts.Place {
		return publish.PlanPlace(dir, gen)
	}
	return publish.Plan(dir, gen)
}

// publication checks the complete Target output and returns the generation a
// publish would write. It writes nothing, so a plan and a publish cannot
// disagree about what the generation is.
func (app Application) publication(dir string, opts PublicationOptions) (publish.Generation, error) {
	var readerID string
	if app.Reader != nil {
		readerID = app.Reader.ID
	}
	if app.Input.Target.Reader != readerID {
		return publish.Generation{}, fmt.Errorf("input record reader %q does not match the selected reader %q", app.Input.Target.Reader, readerID)
	}
	if _, err := app.Emitted.ManifestFor(app.Input, Generation); err != nil {
		return publish.Generation{}, fmt.Errorf("validate generated Rules before publishing: %w", err)
	}
	pins := app.Input.Rules
	if app.Input.Schema == record.InputRecordSchema {
		pins = []record.SourcePin{app.Input.Rule}
	}
	if len(app.Rules) != len(pins) {
		return publish.Generation{}, fmt.Errorf("selected %d Rules, but the input record names %d", len(app.Rules), len(pins))
	}
	for i, pin := range pins {
		if pin.Subject.Kind != "semantic-validation" || pin.Subject.ID != app.Rules[i].ID {
			return publish.Generation{}, fmt.Errorf("input record does not name the selected Rule %s: %s %s",
				app.Rules[i].ID, pin.Subject.Kind, pin.Subject.ID)
		}
	}

	operations := app.Operations
	if len(operations) == 0 && app.Operation != nil {
		operations = []Operation{*app.Operation}
	}
	caller, err := callerSource(app.Emitted, app.Rules, app.Reader, app.DetailReader, app.DetailBindings, operations)
	if err != nil {
		return publish.Generation{}, err
	}
	expected := make(map[string][]byte, len(app.Emitted.Files)+3)
	expected["app.go"] = caller
	if app.Reader != nil {
		// The reader is a second generated file. It is part of the set a
		// publish checks, so a caller cannot hand over a generation whose
		// reader.go was dropped or replaced.
		readerText, err := readerSource(*app.Reader, app.Rules)
		if err != nil {
			return publish.Generation{}, err
		}
		expected["reader.go"] = readerText
	}
	if app.DetailReader != nil {
		detailText, err := detailReaderSource(*app.DetailReader, nil)
		if err != nil {
			return publish.Generation{}, err
		}
		expected["detail_reader.go"] = detailText
		if app.DetailReader.Guard != nil {
			digestText, err := detailDigestSource()
			if err != nil {
				return publish.Generation{}, err
			}
			expected["detail_digest.go"] = digestText
		}
	}
	switch {
	case len(app.Operations) > 1:
		for i, operation := range app.Operations {
			name := "operation.go"
			content := operationSource(operation)
			if i > 0 {
				suffix := fmt.Sprintf("_%d", i+1)
				name = fmt.Sprintf("operation_%d.go", i+1)
				content = suffixOperationSource(string(content), suffix)
			}
			expected[name] = content
		}
	case len(app.Operations) == 1:
		expected["operation.go"] = operationSource(app.Operations[0])
	case app.Operation != nil:
		expected["operation.go"] = operationSource(*app.Operation)
	}
	for _, file := range app.Emitted.Files {
		if _, exists := expected[file.Path]; exists {
			return publish.Generation{}, fmt.Errorf("generated file path %s is repeated or reserved", file.Path)
		}
		expected[file.Path] = file.Content
	}
	if len(app.Files) != len(expected) {
		return publish.Generation{}, fmt.Errorf("the application file set does not match its generated Rules and caller")
	}
	if opts.Closure != nil {
		if opts.Closure.Target != app.Input.Target || len(opts.Closure.Sources) != len(expected) {
			return publish.Generation{}, fmt.Errorf("the build closure does not match the application target and file set")
		}
		if len(opts.Binary) != 0 {
			if opts.Closure.Binary == "" {
				return publish.Generation{}, fmt.Errorf("build closure does not identify the published executable")
			}
			if opts.Closure.Binary != record.Fingerprint(opts.Binary) {
				return publish.Generation{}, fmt.Errorf("published executable does not match the build closure")
			}
		}
		for _, source := range opts.Closure.Sources {
			content, ok := expected[source.Path]
			if !ok || source.SHA256 != record.DigestHex(content) {
				return publish.Generation{}, fmt.Errorf("build closure source %s does not match the application", source.Path)
			}
		}
	}
	for _, file := range app.Files {
		content, ok := expected[file.Path]
		if !ok || !bytes.Equal(content, file.Content) {
			return publish.Generation{}, fmt.Errorf("application file %s does not match the generated file set", file.Path)
		}
		delete(expected, file.Path)
	}
	files := app.Files
	if len(opts.GoSum) != 0 && len(opts.GoMod) == 0 {
		return publish.Generation{}, fmt.Errorf("cannot publish module checksums without go.mod")
	}
	if len(opts.GoMod) != 0 || opts.Atomic {
		// Older generations did not manage module files. Never take over a
		// receiving project's module, or remove its unmanaged module files
		// during atomic replacement, even for source-only generation or -replace.
		previous, _, _, err := publish.ReadPrevious(dir)
		if err != nil {
			// A Host directory this generation has not placed into before
			// holds no generation manifest, which is the normal state for a
			// first placement. Any other refusal stands.
			if !opts.Place || !errors.Is(err, publish.ErrUnowned) {
				return publish.Generation{}, err
			}
			previous = record.Manifest{}
		}
		for _, name := range []string{"go.mod", "go.sum"} {
			owned := slices.ContainsFunc(previous.Files, func(file record.ManifestFile) bool {
				return file.Path == name
			})
			if owned {
				continue
			}
			if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
				return publish.Generation{}, fmt.Errorf("destination contains an unmanaged %s; a placement does not take over a Host's module files", name)
			} else if !os.IsNotExist(err) {
				return publish.Generation{}, err
			}
		}
	}
	if len(opts.GoMod) != 0 {
		if opts.Closure != nil && opts.Closure.Module.Digest != record.Fingerprint(opts.GoMod) {
			return publish.Generation{}, fmt.Errorf("published go.mod does not match the build closure")
		}
		files = append(slices.Clone(files), record.FileContent{Path: "go.mod", Content: opts.GoMod})
		if len(opts.GoSum) != 0 {
			files = append(files, record.FileContent{Path: "go.sum", Content: opts.GoSum})
		}
	}
	if opts.Closure != nil {
		raw, err := opts.Closure.Bytes()
		if err != nil {
			return publish.Generation{}, fmt.Errorf("serialize the build closure: %w", err)
		}
		files = append(slices.Clone(files), record.FileContent{Path: "build-closure.json", Content: append(raw, '\n')})
	}
	if len(opts.Binary) != 0 {
		// The executable is a member of the generation, not a side effect: the
		// manifest names it, so a later publish verifies it instead of
		// treating it as a file the generation did not write. It is published
		// executable because it is run from the generation directory.
		files = append(files, record.FileContent{Path: BinaryName, Content: opts.Binary, Executable: true})
	}
	return publish.Generation{Files: files, Input: app.Input, Writer: Generation, Replace: opts.Replace}, nil
}
