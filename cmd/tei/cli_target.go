package main

import (
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/codegen/buildclosure"
	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/targetgen"
)

// targetCommand is the name this CLI dispatches the Target Generator under.
const targetCommand = "target"

// targetCLIArgs are the flags the command accepts.
type targetCLIArgs struct {
	workspace string
	out       string
	module    string
	rules     stringList
	build     bool
	replace   bool
	// atomic replaces the published directory as a whole, so a reader sees the
	// previous generation or the new one rather than a mix.
	atomic bool
	// noCheckout turns off the checkout observation. The record then names
	// no commit, which a caller outside a repository may want.
	noCheckout bool
}

// stringList collects a repeatable flag.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

// targetFlagSet returns the FlagSet the command parses, so the help text and
// the parser cannot drift apart.
func targetFlagSet(args *targetCLIArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(targetCommand, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.workspace, "workspace", "", "TEI workspace directory")
	fs.StringVar(&args.out, "out", "", "directory the generated application and its records are written to")
	fs.StringVar(&args.module, "module", "", "module path the generated application is built as")
	fs.Var(&args.rules, "rule", "rule to lower; repeatable; default is every rule the target can realize")
	fs.BoolVar(&args.build, "build", false, "build the generated application and record its dependency closure")
	fs.BoolVar(&args.replace, "replace", false, "replace a published generation whose files were changed after it was written")
	fs.BoolVar(&args.atomic, "atomic", false, "prepare the whole generation, then replace the published directory instead of writing members one at a time")
	fs.BoolVar(&args.noCheckout, "no-checkout", false, "do not observe the checkout; the input record then names no commit")
	return fs
}

// targetResult is what the command reports. It states what was generated and
// what was written; it does not claim the application is correct, accepted or
// allowed to run.
type targetResult struct {
	// Workspace is the Workspace the generation read.
	Workspace string `json:"workspace"`
	// Rules lists the rules that were lowered.
	Rules []targetRuleResult `json:"rules"`
	// Files lists what was written, with the digest of each.
	Files []record.ManifestFile `json:"files"`
	// InputRecordDigest names the input record written beside the output.
	InputRecordDigest string `json:"inputRecordDigest"`
	// Diff is the change from the previously published generation.
	Diff targetDiffResult `json:"diff"`
	// Closure is the build closure, when -build was given.
	Closure *buildclosure.Closure `json:"closure,omitempty"`
	// BinaryDigest is the built executable's digest, when -build was given.
	BinaryDigest string `json:"binaryDigest,omitempty"`
	// BinaryPath is the executable's name inside the output directory, when
	// -build was given. It is a name, not a host path: the generation is the
	// output directory, so a caller joins it to whatever it passed to -out.
	BinaryPath string `json:"binaryPath,omitempty"`
	// Boundary states what this result does not claim.
	Boundary string `json:"boundary"`
}

// targetRuleResult is one lowered rule.
type targetRuleResult struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Attribute string `json:"attribute"`
	Type      string `json:"type"`
	File      string `json:"file"`
}

// targetDiffResult is the change from the previously published generation.
type targetDiffResult struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
	Kept    []string `json:"kept"`
}

// targetBoundary states the limit of the result: the generation lowered rules
// and wrote files, which is not acceptance, conformance or execution
// authority.
const targetBoundary = "the rules were lowered and the files were written; this is not Owner acceptance, conformance, execution authority or a deployed application"

// runTargetCommand generates a target application from a Workspace and writes
// it with its input record and manifest.
//
// The command is one turn of the generator: read the Workspace, lower the
// rules, write the generation, and report what changed. It does not accept
// meaning, grant permission to run anything, or replace a published
// generation whose files a person changed unless -replace says so.
func runTargetCommand(args []string, out io.Writer) (int, error) {
	var cli targetCLIArgs
	fs := targetFlagSet(&cli)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, targetCommand)
			return 0, nil
		}
		return resultInvalidArgument(out, targetCommand, err.Error())
	}
	if fs.NArg() != 0 {
		return resultInvalidArgument(out, targetCommand, "target does not accept positional arguments")
	}
	if strings.TrimSpace(cli.workspace) == "" {
		return resultInvalidArgument(out, targetCommand, "-workspace is required")
	}
	if strings.TrimSpace(cli.out) == "" {
		return resultInvalidArgument(out, targetCommand, "-out is required")
	}
	if cli.build && strings.TrimSpace(cli.module) == "" {
		return resultInvalidArgument(out, targetCommand, "-module is required with -build")
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:  cli.workspace,
		Rules: cli.rules,
		// The command observes the checkout itself: the input record it
		// writes names the commit and the changes that were not committed,
		// which is what makes a generation from a working tree distinguishable
		// from one from a committed revision.
		ObserveCheckout: !cli.noCheckout,
	})
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, resultCodeWorkspaceLoadFailed, err), 2)
	}
	files := app.Files
	var closure *buildclosure.Closure
	var binaryDigest string
	hasBinary := false
	if cli.build {
		// The build happens beside the output directory, not inside it: the
		// published generation is the output directory, and a build area
		// inside it would make the directory hold files the manifest does
		// not describe.
		buildDir := filepath.Join(filepath.Dir(filepath.Clean(cli.out)), ".tei-target-build")
		if err := os.RemoveAll(buildDir); err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetBuildFailed, err), 1)
		}
		built, err := targetgen.Build(targetgen.BuildOptions{
			Generation: app,
			Dir:        buildDir,
			ModulePath: cli.module,
		})
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetBuildFailed, err), 1)
		}
		defer os.RemoveAll(buildDir)
		closure = &built.Closure
		binaryDigest = built.BinaryDigest
		closureRaw, err := built.Closure.Bytes()
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetBuildFailed, err), 1)
		}
		files = append(files, record.FileContent{Path: "build-closure.json", Content: append(closureRaw, '\n')})
		// The built executable is published beside the sources, so -build
		// produces something the caller can run. Without it the command
		// reports a digest of bytes it threw away, and the caller has to
		// build again to get an application.
		files = append(files, record.FileContent{Path: targetBinaryName(), Content: built.Binary})
		hasBinary = true
	}
	outcome, err := func() (publish.Outcome, error) {
		gen := publish.Generation{
			Files:   files,
			Input:   app.Input,
			Writer:  targetgen.Generation,
			Replace: cli.replace,
		}
		if cli.atomic {
			// An atomic publish prepares every member before replacing the
			// published directory, so a reader sees the previous generation
			// or the new one rather than a mix.
			return publish.PublishAtomically(cli.out, gen)
		}
		return publish.Publish(cli.out, gen)
	}()
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, resultCodeTargetPublishFailed, err), 1)
	}
	result := targetResult{
		Workspace:         cli.workspace,
		Rules:             make([]targetRuleResult, 0, len(app.Rules)),
		Files:             outcome.Manifest.Files,
		InputRecordDigest: outcome.Manifest.Input,
		Diff: targetDiffResult{
			Added:   outcome.Diff.Added,
			Removed: outcome.Diff.Removed,
			Changed: outcome.Diff.Changed,
			Kept:    outcome.Diff.Kept,
		},
		Closure:      closure,
		BinaryDigest: binaryDigest,
		BinaryPath:   binaryPathIfPresent(hasBinary),
		Boundary:     targetBoundary,
	}
	for _, rule := range app.Rules {
		result.Rules = append(result.Rules, targetRuleResult{
			ID:        rule.ID,
			Kind:      string(rule.Kind),
			Attribute: rule.Attribute,
			Type:      rule.AttributeType,
			File:      rule.File,
		})
	}
	return emitResult(out, resultEnvelope(targetCommand, "generate", result), 0)
}

// targetBinaryName is the name the built executable is published under. It has
// no extension the platform adds: the manifest names one file, and a caller
// that needs ".exe" says so when it copies the file.
func targetBinaryName() string {
	return "target-app"
}

// binaryPathIfPresent names the published executable, or nothing when -build
// was not given.
func binaryPathIfPresent(present bool) string {
	if !present {
		return ""
	}
	return targetBinaryName()
}
