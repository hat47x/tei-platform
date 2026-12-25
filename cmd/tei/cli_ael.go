package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"tei/internal/ael"
)

// aelCheckArgs is the grammar of `tei ael check`.
type aelCheckArgs struct {
	root        string
	declaration string
	format      string
	failOn      string
}

func aelCheckFlagSet(args *aelCheckArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("ael-check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.root, "root", ".", "repository root to check")
	fs.StringVar(&args.declaration, "declaration", "", "AEL declaration path; defaults to <root>/ael/tei.ael.json")
	fs.StringVar(&args.format, "format", "json", "json or text")
	fs.StringVar(&args.failOn, "fail-on", "error", "error or warning: lowest severity that makes the command exit 1")
	return fs
}

// aelVerifyArgs is the grammar of `tei ael verify`.
type aelVerifyArgs struct {
	root        string
	declaration string
	format      string
	only        string
}

func aelVerifyFlagSet(args *aelVerifyArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("ael-verify", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.root, "root", ".", "repository root to verify")
	fs.StringVar(&args.declaration, "declaration", "", "AEL declaration path; defaults to <root>/ael/tei.ael.json")
	fs.StringVar(&args.format, "format", "json", "json or text")
	fs.StringVar(&args.only, "only", "", "run exactly this verification ID; the others are reported as not-run")
	return fs
}

// aelArgumentRefusal is the machine-readable refusal for an unusable ael
// invocation. The discovery catalogue advertises a plain JSON contract, so the
// refusal is one JSON document on stdout and stderr stays empty; a caller that
// scripts the command does not have to parse a human sentence.
type aelArgumentRefusal struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Error         struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeAELArgumentRefusal(out io.Writer, message string) (int, error) {
	refusal := aelArgumentRefusal{SchemaVersion: "tei.cli.ael/v0", OK: false}
	refusal.Error.Code = "INVALID_ARGUMENT"
	refusal.Error.Message = message
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(refusal); err != nil {
		return 2, err
	}
	return 2, nil
}

// runAELCommand dispatches the AEL subcommands: check (static) and verify
// (runs the declared verification conditions).
func runAELCommand(args []string, out io.Writer) (int, error) {
	if requestedHelp(args) {
		if len(args) > 0 && args[0] == "verify" {
			printHelp(out, aelVerifyFlagSet(&aelVerifyArgs{}), "ael")
		} else {
			printHelp(out, aelCheckFlagSet(&aelCheckArgs{}), "ael")
		}
		return 0, nil
	}
	if len(args) == 0 {
		return writeAELArgumentRefusal(out, "ael requires a subcommand: check, verify")
	}
	if strings.HasPrefix(args[0], "-") {
		return writeAELArgumentRefusal(out, fmt.Sprintf("ael does not accept %q before a subcommand", args[0]))
	}
	switch args[0] {
	case "check":
		return runAELCheckCommand(args[1:], out)
	case "verify":
		return runAELVerifyCommand(args[1:], out)
	default:
		return writeAELArgumentRefusal(out, fmt.Sprintf("unknown ael subcommand %q; the subcommands are check, verify", args[0]))
	}
}

// runAELCheckCommand checks one repository against its Architecture &
// Engineering Language declaration and answers the disagreements. It is
// read-only: it parses declarations and Go source, and it never builds, runs
// tests or edits a file.
func runAELCheckCommand(args []string, out io.Writer) (int, error) {
	var values aelCheckArgs
	fs := aelCheckFlagSet(&values)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "ael")
			return 0, nil
		}
		return 2, fmt.Errorf("INVALID_ARGUMENT: %w", err)
	}
	if fs.NArg() != 0 {
		return 2, fmt.Errorf("INVALID_ARGUMENT: ael check does not take positional arguments: %s", strings.Join(fs.Args(), " "))
	}
	if values.format != "json" && values.format != "text" {
		return 2, fmt.Errorf("INVALID_ARGUMENT: -format must be json or text, not %q", values.format)
	}
	if values.failOn != "error" && values.failOn != "warning" {
		return 2, fmt.Errorf("INVALID_ARGUMENT: -fail-on must be error or warning, not %q", values.failOn)
	}

	declarationFile := values.declaration
	if declarationFile == "" {
		declarationFile = filepath.Join(values.root, "ael", "tei.ael.json")
	}
	document, raw, err := ael.Load(declarationFile)
	if err != nil {
		return 2, err
	}
	digest := sha256.Sum256(raw)
	graph, err := ael.Scan(values.root, document)
	if err != nil {
		return 2, err
	}
	report := ael.Check(document, declarationDisplayPath(values.root, declarationFile), "sha256:"+hex.EncodeToString(digest[:]), graph)

	switch values.format {
	case "json":
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return 2, err
		}
	case "text":
		writeAELCheckText(out, report)
	}

	if values.failOn == "warning" && report.Summary.Warnings > 0 {
		return 1, nil
	}
	if report.Summary.Errors > 0 {
		return 1, nil
	}
	return 0, nil
}

// runAELVerifyCommand runs the verification conditions the declaration names.
// It is explicit: it runs commands the repository declared, in the repository
// root, without a shell.
func runAELVerifyCommand(args []string, out io.Writer) (int, error) {
	var values aelVerifyArgs
	fs := aelVerifyFlagSet(&values)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "ael")
			return 0, nil
		}
		return 2, fmt.Errorf("INVALID_ARGUMENT: %w", err)
	}
	if fs.NArg() != 0 {
		return 2, fmt.Errorf("INVALID_ARGUMENT: ael verify does not take positional arguments: %s", strings.Join(fs.Args(), " "))
	}
	if values.format != "json" && values.format != "text" {
		return 2, fmt.Errorf("INVALID_ARGUMENT: -format must be json or text, not %q", values.format)
	}
	declarationFile := values.declaration
	if declarationFile == "" {
		declarationFile = filepath.Join(values.root, "ael", "tei.ael.json")
	}
	document, raw, err := ael.Load(declarationFile)
	if err != nil {
		return 2, err
	}
	digest := sha256.Sum256(raw)
	report, err := ael.Verify(document, declarationDisplayPath(values.root, declarationFile), "sha256:"+hex.EncodeToString(digest[:]), values.root, values.only)
	if err != nil {
		return 2, err
	}

	switch values.format {
	case "json":
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return 2, err
		}
	case "text":
		writeAELVerifyText(out, report)
	}
	if report.Status == ael.VerifyFailed {
		return 1, nil
	}
	return 0, nil
}

func writeAELVerifyText(out io.Writer, report ael.VerifyReport) {
	fmt.Fprintf(out, "ael verify: root=%s declaration=%s\n", report.Root, report.Declaration.Path)
	fmt.Fprintf(out, "module=%s\n", report.Module)
	fmt.Fprintf(out, "scope: roots=%s files=%d build-tagged-skipped=%d nested-modules=%d excluded-directories=%d\n",
		strings.Join(report.Scope.Roots, ","), report.Scope.Files,
		report.Scope.FilesExcludedByBuild, len(report.Scope.NestedModules), report.Scope.ExcludedDirectories)
	if len(report.Scope.NestedModules) > 0 {
		fmt.Fprintf(out, "nested-modules-not-scanned: %s\n", strings.Join(report.Scope.NestedModules, ", "))
	}
	if len(report.Scope.ReadNestedModules) > 0 {
		fmt.Fprintf(out, "nested-modules-read: %s\n", strings.Join(report.Scope.ReadNestedModules, ", "))
	}
	fmt.Fprintf(out, "verifications=%d passed=%d failed=%d not-run=%d\n",
		report.Summary.Total, report.Summary.Passed, report.Summary.Failed, report.Summary.NotRun)
	fmt.Fprintf(out, "status: %s\n", report.Status)
	for _, run := range report.Results {
		fmt.Fprintf(out, "[%s] %s (%dms)", run.Status, run.ID, run.DurationMs)
		if run.Command != "" {
			fmt.Fprintf(out, " %s", run.Command)
		}
		fmt.Fprintf(out, "\n")
		if run.Detail != "" {
			fmt.Fprintf(out, "    %s\n", run.Detail)
		}
		for _, line := range strings.Split(strings.TrimSpace(run.Output), "\n") {
			if line == "" {
				continue
			}
			fmt.Fprintf(out, "    | %s\n", line)
		}
	}
}

// declarationDisplayPath names the declaration as the report should show it:
// relative to the checked root when it sits below it, so a report is the same
// text on every machine.
func declarationDisplayPath(root, declarationPath string) string {
	relative, err := filepath.Rel(root, declarationPath)
	if err != nil || strings.HasPrefix(relative, "..") {
		return filepath.ToSlash(declarationPath)
	}
	return filepath.ToSlash(relative)
}

func writeAELCheckText(out io.Writer, report ael.Report) {
	fmt.Fprintf(out, "ael check: root=%s declaration=%s\n", report.Root, report.Declaration.Path)
	fmt.Fprintf(out, "module=%s\n", report.Module)
	fmt.Fprintf(out, "packages=%d components=%d rules=%d findings=%d errors=%d warnings=%d\n",
		report.Summary.Packages, report.Summary.Components, report.Summary.Rules,
		report.Summary.Findings, report.Summary.Errors, report.Summary.Warnings)
	fmt.Fprintf(out, "scope: roots=%s files=%d build-tagged-skipped=%d nested-modules=%d excluded-directories=%d\n",
		strings.Join(report.Scope.Roots, ","), report.Scope.Files,
		report.Scope.FilesExcludedByBuild, len(report.Scope.NestedModules), report.Scope.ExcludedDirectories)
	// A count alone hides which trees were skipped. A declaration can own a
	// path that contains another module, so naming those directories is what
	// lets a reader tell "clean" from "read".
	if len(report.Scope.NestedModules) > 0 {
		fmt.Fprintf(out, "nested-modules-not-scanned: %s\n", strings.Join(report.Scope.NestedModules, ", "))
	}
	// The same applies to the other side: which nested modules the declaration
	// opted into reading is part of what the result covers.
	if len(report.Scope.ReadNestedModules) > 0 {
		fmt.Fprintf(out, "nested-modules-read: %s\n", strings.Join(report.Scope.ReadNestedModules, ", "))
	}
	fmt.Fprintf(out, "status: %s\n", report.Status)
	for _, finding := range report.Findings {
		location := finding.File
		if finding.Line > 0 {
			location = fmt.Sprintf("%s:%d", finding.File, finding.Line)
		}
		if location == "" {
			location = "-"
		}
		rule := ""
		if finding.Rule != "" {
			rule = " [" + finding.Rule + "]"
		}
		fmt.Fprintf(out, "%s: %s %s%s %s\n", location, finding.Severity, finding.Code, rule, finding.Message)
	}
}
