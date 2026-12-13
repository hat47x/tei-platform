package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/codegen/buildclosure"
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
	// reader names the declared reader the application reads rows with.
	// Without it a generation that finds exactly one fitting reader uses it,
	// and one that finds several reads a record through its input instead.
	reader string
	// atomic replaces the published directory as a whole, so a reader sees the
	// atomic stages the whole generation. The destination can briefly be absent.
	atomic bool
	// noCheckout turns off the checkout observation. The record then names
	// no commit, which a caller outside a repository may want.
	noCheckout bool
	// language selects the target language: "go" (the default) lowers the
	// rules into a Go application, "c" lowers them into a C99 bundle.
	language        string
	sourceInventory bool
	generatorLock   string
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
	fs.BoolVar(&args.build, "build", false, "build the generated application and publish its module files and available dependency closure")
	fs.BoolVar(&args.replace, "replace", false, "replace a published generation whose files were changed after it was written")
	fs.StringVar(&args.reader, "reader", "", "declared Contract Query SQL realization the application reads rows with; omit when only one fits")
	fs.BoolVar(&args.atomic, "atomic", false, "replace the whole generated-only directory; unlisted files may be removed and the destination can briefly be absent")
	fs.BoolVar(&args.noCheckout, "no-checkout", false, "do not observe the checkout; the input record then names no commit")
	fs.StringVar(&args.language, "target", "go", "target language: go (default) or c")
	fs.BoolVar(&args.sourceInventory, "source-inventory", false, "include the managed Source inventory in a C publication (experimental)")
	fs.Func("generator-lock", "verify the running C generator executable against this Plugin Lock (experimental, Linux)", func(path string) error {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("generator-lock requires a file path")
		}
		args.generatorLock = path
		return nil
	})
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
	// SkippedRules lists the rules the default selection did not lower, with
	// the generator's reason. It is absent when -rule named every rule.
	SkippedRules []targetSkippedRule `json:"skippedRules,omitempty"`
	// Files lists what was written, with the digest of each.
	Files []record.ManifestFile `json:"files"`
	// InputRecordDigest names the input record written beside the output.
	InputRecordDigest string `json:"inputRecordDigest"`
	// ManifestDigest identifies a C publication with inventory or a generator lock.
	ManifestDigest string `json:"manifestDigest,omitempty"`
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
	// Reader names the declared reader this application reads rows with, when
	// one was chosen. It is empty when the application reads a record instead.
	Reader string `json:"reader,omitempty"`
	// A warning is not a refusal: the generation succeeded.
	Warnings []string `json:"warnings,omitempty"`
	Boundary string   `json:"boundary"`
}

// targetRuleResult is one lowered rule.
type targetRuleResult struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Attribute string `json:"attribute"`
	Type      string `json:"type"`
	File      string `json:"file"`
}

// targetSkippedRule is one rule the default selection did not lower.
type targetSkippedRule struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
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
	switch cli.language {
	case "", "go", "c":
	default:
		return resultInvalidArgument(out, targetCommand, fmt.Sprintf("-target %q is not go or c", cli.language))
	}
	if cli.sourceInventory && cli.language != "c" {
		return resultInvalidArgument(out, targetCommand, "-source-inventory requires -target c")
	}
	if cli.generatorLock != "" && cli.language != "c" {
		return resultInvalidArgument(out, targetCommand, "-generator-lock requires -target c")
	}
	language := cli.language
	if language == "" {
		language = "go"
	}
	executable, err := verifyWorkspaceGeneratorExecutable(cli.workspace, generatorPinTargets[language], cli.generatorLock != "")
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, resultCodeInvalidPluginLock, err), 2)
	}
	if executable != nil && cli.generatorLock != "" {
		return resultInvalidArgument(out, targetCommand, "Workspace generator pin and -generator-lock cannot be used together")
	}
	if cli.language == "c" {
		return runTargetCommandC(cli, out, executable)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:  cli.workspace,
		Rules: cli.rules,
		// The command observes the checkout itself: the input record it
		// writes names the commit and the changes that were not committed,
		// which is what makes a generation from a working tree distinguishable
		// from one from a committed revision.
		ObserveCheckout: !cli.noCheckout,
		ReaderID:        cli.reader,
	})
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, resultCodeWorkspaceLoadFailed, err), 2)
	}
	if executable != nil {
		app.Input.ExternalInputs = append(app.Input.ExternalInputs, *executable)
	}
	var closure *buildclosure.Closure
	var binaryDigest string
	var binary []byte
	var goMod, goSum []byte
	if cli.build {
		// The build happens beside the output directory, not inside it: the
		// published generation is the output directory, and a build area
		// inside it would make the directory hold files the manifest does
		// not describe.
		parent := filepath.Dir(filepath.Clean(cli.out))
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetBuildFailed, err), 1)
		}
		buildDir, err := os.MkdirTemp(parent, ".tei-target-build-")
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetBuildFailed, err), 1)
		}
		defer os.RemoveAll(buildDir)
		built, err := targetgen.Build(targetgen.BuildOptions{
			Generation: app,
			Dir:        buildDir,
			ModulePath: cli.module,
		})
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetBuildFailed, err), 1)
		}
		if app.Reader != nil && built.Closure.Schema == "" {
			app.Warnings = append(app.Warnings, "build closure not recorded for the generated reader; external module closure is not verified")
		} else {
			closure = &built.Closure
		}
		binaryDigest = built.BinaryDigest
		binary = built.Binary
		goMod, goSum = built.GoMod, built.GoSum
	}
	outcome, err := app.PublishWithOptions(cli.out, targetgen.PublicationOptions{
		Replace: cli.replace, Atomic: cli.atomic, Closure: closure, Binary: binary,
		GoMod: goMod, GoSum: goSum,
	})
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
		BinaryPath:   targetBinaryPath(len(binary) != 0),
		Reader:       targetReaderID(app.Reader),
		Warnings:     app.Warnings,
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
	for _, skipped := range app.Skipped {
		result.SkippedRules = append(result.SkippedRules, targetSkippedRule{
			ID:     skipped.ID,
			Reason: skipped.Reason,
		})
	}
	if len(result.SkippedRules) != 0 {
		// The default selection takes every rule the generator can realize and
		// reports the rest: a caller that omitted -rule can see which rules its
		// application does not carry instead of inferring it from the rule list.
		result.Warnings = append(result.Warnings, fmt.Sprintf(
			"%d rule(s) were not lowered because the Go application target does not lower them; see skippedRules",
			len(result.SkippedRules)))
	}
	return emitResult(out, resultEnvelope(targetCommand, "generate", result), 0)
}

// targetBinaryPath names the published executable, or nothing when -build was
// not given.
func targetBinaryPath(present bool) string {
	if !present {
		return ""
	}
	return targetgen.BinaryName
}

// targetReaderID names the reader a generation used, or nothing when the
// application reads a record through its input.
func targetReaderID(reader *targetgen.Reader) string {
	if reader == nil {
		return ""
	}
	return reader.ID
}
