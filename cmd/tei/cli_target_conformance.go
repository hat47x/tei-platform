package main

import (
	"bytes"
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/codegen/buildclosure"
	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/targetgen"
	"tei/internal/workspace"
)

// targetConformanceSchema identifies the conformance report.
const targetConformanceSchema = "tei.cli.target-conformance/draft.1"

// targetConformanceBoundary states what a passing conformance run claims.
//
// It claims that the generation, its build, its examples and its publication
// answered the checks in this run. It does not claim Owner acceptance,
// conformance for every Workspace, execution authority or that a published
// artifact runs on a Host.
const targetConformanceBoundary = "the checks in this run passed for this Workspace's generation; this is not Owner acceptance, conformance for every Workspace or execution authority, and a passed run does not prove the artifact runs on a Host"

// A failed run can include checks that could not be performed.
const targetConformanceFailedBoundary = "this run did not pass; the checks distinguish failure from not-run; this is not Owner acceptance or execution authority and does not prove the artifact runs on a Host"

// targetConformanceCheck is one check's outcome.
type targetConformanceCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// targetConformanceReport is the report the command returns.
type targetConformanceReport struct {
	Schema   string                   `json:"schema"`
	Checks   []targetConformanceCheck `json:"checks"`
	Pass     bool                     `json:"pass"`
	Boundary string                   `json:"boundary"`
}

// The checks one conformance run performs, in order.
const (
	conformanceDeterminism     = "determinism"
	conformanceReproducibility = "reproducibility"
	conformanceFormatting      = "formatting"
	conformanceExamples        = "examples"
	conformanceIncremental     = "incremental"
	conformanceIsolation       = "isolation"
)

const (
	conformancePass   = "pass"
	conformanceFail   = "fail"
	conformanceNotRun = "not-run"
)

// runTargetConformanceCommand performs the generator checks for the shipped
// Go Target Generator in one run and reports each check (#5776, #2600).
//
// It reuses the existing pieces: generation comes from targetgen, the examples
// check is the one `-verify-examples` performs, and publication comes from the
// same publish path `-build` uses. The run writes only temporary directories
// beside the caller's output directory; the output directory itself is not
// written.
func runTargetConformanceCommand(cli targetCLIArgs, app targetgen.Application, out io.Writer) (int, error) {
	report := targetConformanceReport{Schema: targetConformanceSchema}
	failed := false
	record := func(name, status, detail string) {
		if status != conformancePass {
			failed = true
		}
		report.Checks = append(report.Checks, targetConformanceCheck{Name: name, Status: status, Detail: detail})
	}
	finish := func() (int, error) {
		report.Pass = !failed && len(report.Checks) == 6
		report.Boundary = targetConformanceFailedBoundary
		if report.Pass {
			report.Boundary = targetConformanceBoundary
		}
		result := targetResult{
			Workspace:   cli.workspace,
			Rules:       targetRuleResults(app.Rules),
			Reader:      targetReaderID(app.Reader),
			Warnings:    app.Warnings,
			Conformance: &report,
			Boundary:    report.Boundary,
		}
		envelope := cliResultEnvelope{
			SchemaVersion: resultSchemaVersion(targetCommand),
			OK:            report.Pass,
			Mode:          "conformance",
			Result:        result,
		}
		if !report.Pass {
			envelope.Error = &cliFailure{
				Code:    resultCodeTargetConformanceFailed,
				Message: fmt.Sprintf("the conformance run did not pass: %s", failedChecks(report)),
			}
			return emitResult(out, envelope, 1)
		}
		return emitResult(out, envelope, 0)
	}

	// Determinism is about the generation the checks run on, so it is asked
	// before anything is built and whether or not the later steps succeed.
	second, _, err := generateGoTarget(cli)
	if err != nil {
		record(conformanceDeterminism, conformanceFail, "the second generation failed: "+err.Error())
	} else if detail := generationDiff(app, second); detail != "" {
		record(conformanceDeterminism, conformanceFail, detail)
	} else {
		record(conformanceDeterminism, conformancePass, "")
	}

	// Formatting is a property of the first generation's files, so it does not
	// need the later steps either.
	if detail := formattingDiff(app.Files); detail != "" {
		record(conformanceFormatting, conformanceFail, detail)
	} else {
		record(conformanceFormatting, conformancePass, "")
	}

	// Everything below asks the executable the build produces.
	parent := filepath.Dir(filepath.Clean(cli.out))
	if err := os.MkdirAll(parent, 0o755); err != nil {
		record(conformanceExamples, conformanceNotRun, "make the run directory: "+err.Error())
		record(conformanceIncremental, conformanceNotRun, "the executable was not built")
		record(conformanceIsolation, conformanceNotRun, "the executable was not built")
		return finish()
	}
	built, err := buildGoTargetInScratch(cli, parent, app)
	if err != nil {
		record(conformanceReproducibility, conformanceNotRun, "the executable was not built")
		record(conformanceExamples, conformanceNotRun, "build the generated application: "+err.Error())
		record(conformanceIncremental, conformanceNotRun, "the build step did not complete")
		record(conformanceIsolation, conformanceNotRun, "the build step did not complete")
		return finish()
	}

	// Determinism above is about the generation: two generations of the same
	// Workspace produce the same files. This is about the artifact: two builds
	// of the same generation produce the same executable bytes. A caller that
	// keeps the digest to reproduce the artifact needs both, and the digest of
	// a build that varies would make every later comparison meaningless.
	if detail := reproducibilityDiff(cli, parent, app, built); detail != "" {
		record(conformanceReproducibility, conformanceFail, detail)
	} else {
		record(conformanceReproducibility, conformancePass, "")
	}

	// The example check is the same question -verify-examples asks: does the
	// built application print the answers the Workspace's own tables expect?
	loaded, err := workspace.Load(cli.workspace)
	if err != nil {
		record(conformanceExamples, conformanceFail, "load the Workspace examples: "+err.Error())
	} else {
		verified, notChecked, err := verifyExamplesWithBuiltApplication(cli, built.Binary, loaded, app)
		switch {
		case err != nil:
			record(conformanceExamples, conformanceFail, err.Error())
		case verified.NotAgreeing != 0:
			record(conformanceExamples, conformanceFail, fmt.Sprintf("%d of %d example rows did not agree", verified.NotAgreeing, len(verified.Cases)))
		default:
			record(conformanceExamples, conformancePass, fmt.Sprintf("%d example rows agreed; %d expectation(s) were not checked", verified.Agreeing, len(notChecked)))
		}
	}

	// Incremental: a fresh publication and an update of an already published
	// generation must be the same manifest bytes.
	// A publication creates its directory and refuses one that already exists
	// without a manifest, so the unique names are made and removed first.
	freshDir, freshErr := conformanceScratch(parent, ".tei-conformance-fresh-")
	updateDir, updateErr := conformanceScratch(parent, ".tei-conformance-update-")
	if freshErr != nil || updateErr != nil {
		detail := "make the publication directories"
		if freshErr != nil {
			detail += ": " + freshErr.Error()
		}
		if updateErr != nil {
			detail += ": " + updateErr.Error()
		}
		record(conformanceIncremental, conformanceNotRun, detail)
	} else {
		deferred := []string{freshDir, updateDir}
		defer func() {
			for _, dir := range deferred {
				_ = os.RemoveAll(dir)
			}
		}()
		fresh, err := publishConformance(freshDir, app, built)
		switch {
		case err != nil:
			record(conformanceIncremental, conformanceFail, "publish a fresh generation: "+err.Error())
		default:
			if _, err := publishConformance(updateDir, app, built); err != nil {
				record(conformanceIncremental, conformanceFail, "publish the first generation into the update directory: "+err.Error())
				break
			}
			updated, err := publishConformance(updateDir, app, built)
			switch {
			case err != nil:
				record(conformanceIncremental, conformanceFail, "update the published generation: "+err.Error())
			case updated.ManifestDigest != fresh.ManifestDigest:
				record(conformanceIncremental, conformanceFail, fmt.Sprintf("the updated publication's manifest %s differs from the fresh one %s", updated.ManifestDigest, fresh.ManifestDigest))
			case len(updated.Diff.Added) != 0 || len(updated.Diff.Removed) != 0 || len(updated.Diff.Changed) != 0:
				record(conformanceIncremental, conformanceFail, fmt.Sprintf("updating the same generation reported a change: added=%v removed=%v changed=%v", updated.Diff.Added, updated.Diff.Removed, updated.Diff.Changed))
			default:
				record(conformanceIncremental, conformancePass, "the updated publication's manifest equals the fresh publication's")
			}
		}
	}

	// Isolation: a published generation whose member a person edited is not
	// replaced without consent, and the edit survives the refusal.
	isolatedDir, err := conformanceScratch(parent, ".tei-conformance-isolated-")
	if err != nil {
		record(conformanceIsolation, conformanceNotRun, "make the isolated publication directory: "+err.Error())
		return finish()
	}
	defer os.RemoveAll(isolatedDir)
	isolated, err := publishConformance(isolatedDir, app, built)
	if err != nil {
		record(conformanceIsolation, conformanceFail, "publish the isolated generation: "+err.Error())
		return finish()
	}
	if len(isolated.Manifest.Files) == 0 {
		record(conformanceIsolation, conformanceFail, "the isolated publication has no member to edit")
		return finish()
	}
	editedName := isolated.Manifest.Files[0].Path
	editedPath := filepath.Join(isolatedDir, filepath.FromSlash(editedName))
	edited := append(cloneBytes(conformanceFile(app, editedName).Content), []byte("\n// a person edited this file\n")...)
	if err := os.WriteFile(editedPath, edited, 0o600); err != nil {
		record(conformanceIsolation, conformanceFail, "edit the published member: "+err.Error())
		return finish()
	}
	if _, err := publishConformance(isolatedDir, app, built); err == nil {
		record(conformanceIsolation, conformanceFail, "an edited published member was replaced without the caller's consent")
		return finish()
	}
	after, readErr := os.ReadFile(editedPath)
	if readErr != nil || !bytes.Equal(after, edited) {
		record(conformanceIsolation, conformanceFail, "the refused publication changed the edited member")
		return finish()
	}
	record(conformanceIsolation, conformancePass, "an edited published member was refused and stayed as written")
	return finish()
}

// reproducibilityDiff builds the same generation a second time in a fresh
// directory and compares the executable bytes. It returns an empty string when
// the digests agree, and a sentence naming both digests when they do not.
//
// The second build happens beside the caller's output directory, like the
// first, and is removed afterwards: a conformance run writes only temporary
// directories and never the output directory.
func reproducibilityDiff(cli targetCLIArgs, parent string, app targetgen.Application, first targetgen.Built) string {
	second, err := buildGoTargetInScratch(cli, parent, app)
	if err != nil {
		return "the second build failed: " + err.Error()
	}
	if first.BinaryDigest != second.BinaryDigest {
		return fmt.Sprintf("the second build of the same generation produced %s, the first produced %s",
			first.BinaryDigest, second.BinaryDigest)
	}
	return ""
}

// publishConformance publishes the built generation with the same options the
// build path publishes with.
func publishConformance(dir string, app targetgen.Application, built targetgen.Built) (publish.Outcome, error) {
	var closure *buildclosure.Closure
	if built.Closure.Schema != "" {
		closure = &built.Closure
	}
	return app.PublishWithOptions(dir, targetgen.PublicationOptions{
		Closure: closure,
		Binary:  built.Binary,
		GoMod:   built.GoMod,
		GoSum:   built.GoSum,
	})
}

// generationDiff states the first difference between two generations' files or
// input records, or the empty string when they are the same.
func generationDiff(left, right targetgen.Application) string {
	a := sortedConformanceFiles(left.Files)
	b := sortedConformanceFiles(right.Files)
	if len(a) != len(b) {
		return fmt.Sprintf("the two generations produced %d and %d files", len(a), len(b))
	}
	for i := range a {
		if a[i].Path != b[i].Path {
			return fmt.Sprintf("file %d is %q in the first generation and %q in the second", i+1, a[i].Path, b[i].Path)
		}
		if !bytes.Equal(a[i].Content, b[i].Content) {
			return fmt.Sprintf("%s differs between the two generations", a[i].Path)
		}
	}
	leftInput, err := left.Input.Bytes()
	if err != nil {
		return "read the first input record: " + err.Error()
	}
	rightInput, err := right.Input.Bytes()
	if err != nil {
		return "read the second input record: " + err.Error()
	}
	if !bytes.Equal(leftInput, rightInput) {
		return "the two generations recorded different inputs"
	}
	return ""
}

// formattingDiff states the first generated .go file that is not gofmt output
// or that changes when formatted a second time.
func formattingDiff(files []record.FileContent) string {
	for _, file := range sortedConformanceFiles(files) {
		if !strings.HasSuffix(file.Path, ".go") {
			continue
		}
		formatted, err := format.Source(file.Content)
		if err != nil {
			return file.Path + " does not parse as Go: " + err.Error()
		}
		if !bytes.Equal(formatted, file.Content) {
			return file.Path + " is not gofmt output"
		}
		again, err := format.Source(formatted)
		if err != nil || !bytes.Equal(again, formatted) {
			return file.Path + " changes when formatted a second time"
		}
	}
	return ""
}

// sortedConformanceFiles returns the files sorted by path.
func sortedConformanceFiles(files []record.FileContent) []record.FileContent {
	out := append([]record.FileContent(nil), files...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// conformanceFile returns the generated file with the path, or a zero file.
func conformanceFile(app targetgen.Application, path string) record.FileContent {
	file := sortedConformanceFiles(app.Files)
	for _, one := range file {
		if one.Path == path {
			return one
		}
	}
	return record.FileContent{}
}

// cloneBytes copies one generated file's bytes before a check edits a copy.
func cloneBytes(raw []byte) []byte {
	if raw == nil {
		return nil
	}
	out := make([]byte, len(raw))
	copy(out, raw)
	return out
}

// failedChecks names the checks that did not pass.
func failedChecks(report targetConformanceReport) string {
	var failed []string
	for _, check := range report.Checks {
		if check.Status != conformancePass {
			failed = append(failed, check.Name)
		}
	}
	if len(failed) == 0 {
		return "a check did not run"
	}
	return strings.Join(failed, ", ")
}

// conformanceScratch names a temporary directory beside the output directory
// and removes it, so a publication can create it as its own destination.
func conformanceScratch(parent, pattern string) (string, error) {
	dir, err := os.MkdirTemp(parent, pattern)
	if err != nil {
		return "", err
	}
	if err := os.Remove(dir); err != nil {
		return "", err
	}
	return dir, nil
}
