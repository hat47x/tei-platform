package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"tei/internal/buildintent"
	"tei/internal/plugin"
)

// pluginPackageMaterializeReport is the author-side result: the bytes it wrote,
// the plan it derived them from, and the independent verification of what it
// wrote. The three are separate fields because each answers a different question
// — "what did I produce", "from what", and "does it re-read as canonical".
type pluginPackageMaterializeReport struct {
	SchemaVersion string `json:"schemaVersion"`
	// OutputPath and BytesDigest identify exactly what was written.
	OutputPath  string `json:"outputPath"`
	BytesDigest string `json:"bytesDigest"`
	BytesLength int    `json:"bytesLength"`
	// PlanFingerprint and DefinitionFingerprint are what a consumer needs to
	// check the package it receives. They are reported by the producer so the
	// consumer's expectation has something to compare against.
	PlanFingerprint       string `json:"planFingerprint"`
	DefinitionFingerprint string `json:"definitionFingerprint"`
	// Plan is the derived build plan, reported so the author can see which
	// sources and builder the bytes claim.
	Plan plugin.BuildPlan `json:"plan"`
	// Verification is the independent re-read of the bytes that were written.
	// It is not the same as having produced them: a producer that verified only
	// its in-memory value would not catch a write that truncated.
	Verification plugin.PackageVerification `json:"verification"`
	// Written reports whether the file was created. false with a clean
	// verification means -write=false (a dry run).
	Written bool `json:"written"`
	// NotEstablished is the fixed ceiling of this command.
	NotEstablished []string `json:"notEstablished"`
}

// materializeNotEstablished is reported with every result, including a clean one.
var materializeNotEstablished = []string{
	"build-execution",
	"source-to-build-binding",
	"publication-or-origin",
	"publisher-signature",
	"contract-conformance",
	"consumer-adoption",
	"runtime-authority",
	"install-or-enable",
}

// pluginPackageMaterializeJSON serves `plugin-package-materialize`.
//
// It is the author-side counterpart to `plugin-package-verify`. An author names a
// build intent and a build catalog; the command derives the exact BuildPlan
// through the existing resolver, materializes the canonical SB-1 bytes, writes
// them, and then re-reads the file it wrote to verify it.
//
// The re-read is the point. A command that materialized bytes and reported its
// own digest would be checking its own arithmetic; reading the file back checks
// the bytes that are actually on disk.
func pluginPackageMaterializeJSON(
	out io.Writer,
	intentPath, catalogPath, outputPath string,
	write bool,
	extraArgs int,
) (int, error) {
	if intentPath == "" || catalogPath == "" || outputPath == "" {
		return resultInvalidArgument(out, "plugin-package-materialize",
			"plugin-package-materialize requires -build-intent, -build-catalog and -out")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-package-materialize",
			"plugin-package-materialize does not accept positional arguments")
	}
	intentRaw, err := os.ReadFile(intentPath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-package-materialize", err)
	}
	catalogRaw, err := os.ReadFile(catalogPath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-package-materialize", err)
	}
	intent, err := buildintent.ParseIntent(intentRaw)
	if err != nil {
		return resultInvalidArgument(out, "plugin-package-materialize", "invalid -build-intent: "+err.Error())
	}
	catalog, err := buildintent.ParseBuildCatalog(catalogRaw)
	if err != nil {
		return resultInvalidArgument(out, "plugin-package-materialize", "invalid -build-catalog: "+err.Error())
	}
	// The source root is the directory holding the catalog, so every Source
	// locator in the intent is read relative to the author's own tree.
	context := buildintent.NewBuildContext(filepath.Dir(catalogPath), catalog)
	receipt, err := buildintent.Resolve(intent, context)
	if err != nil {
		return emitResult(out, resultFailure("plugin-package-materialize", resultCodeInvalidArgument, err), 2)
	}
	if receipt.Plan.OutputKind != plugin.BuildOutputPluginPackage {
		return resultInvalidArgument(out, "plugin-package-materialize",
			fmt.Sprintf("this command materializes %s output; the intent asks for %s",
				plugin.BuildOutputPluginPackage, receipt.Plan.OutputKind))
	}

	// The definition the plan fingerprints is carried on the receipt, so this
	// command uses the exact declaration the plan was derived from rather than
	// re-parsing the source file (which could have moved between the two reads).
	if receipt.Definition == nil {
		return emitResult(out, resultFailure("plugin-package-materialize", resultCodeInvalidArgument,
			fmt.Errorf("the resolved plan carries no parsed plugin definition, so there is nothing to package")), 2)
	}
	raw, err := plugin.MaterializePluginPackage(*receipt.Definition, receipt.Plan)
	if err != nil {
		return emitResult(out, resultFailure("plugin-package-materialize", resultCodeInvalidArgument, err), 2)
	}

	written := false
	if write {
		if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
			return resultLoadFailure(out, "plugin-package-materialize", err)
		}
		if err := writeFileNoClobber(outputPath, raw); err != nil {
			return resultLoadFailure(out, "plugin-package-materialize", err)
		}
		written = true
	}

	// Re-read what is actually on disk (or what would have been written) and
	// verify that, not the in-memory value.
	toVerify := raw
	if written {
		toVerify, err = os.ReadFile(outputPath)
		if err != nil {
			return resultLoadFailure(out, "plugin-package-materialize", err)
		}
	}
	planFingerprint, err := plugin.BuildPlanFingerprint(receipt.Plan)
	if err != nil {
		return resultLoadFailure(out, "plugin-package-materialize", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{
		Bytes:                   toVerify,
		ExpectedPlanFingerprint: planFingerprint,
	})
	report := pluginPackageMaterializeReport{
		SchemaVersion:         resultSchemaVersion("plugin-package-materialize"),
		OutputPath:            outputPath,
		BytesDigest:           verification.BytesDigest,
		BytesLength:           verification.BytesLength,
		PlanFingerprint:       planFingerprint,
		DefinitionFingerprint: verification.DefinitionFingerprint,
		Plan:                  receipt.Plan,
		Verification:          verification,
		Written:               written,
		NotEstablished:        append([]string(nil), materializeNotEstablished...),
	}
	return emitResult(out, resultEnvelope("plugin-package-materialize", "", report), 0)
}

// writeFileNoClobber writes raw to path, refusing to overwrite an existing file.
// A package is a distributable artifact: silently replacing one the author
// already published would change what a consumer's recorded digest refers to.
func writeFileNoClobber(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("refusing to write %s (remove it first to replace it): %w", path, err)
	}
	if _, err := file.Write(raw); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
