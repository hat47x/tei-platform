package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"tei/tools/reference-application-binary/internal/appgen"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}
}

func run() error {
	workspace := flag.String("workspace", "", "TEI workspace root")
	application := flag.String("application", "", "Application ID")
	out := flag.String("out", "", "Output directory for generated sources")
	binary := flag.String("binary", "", "Output binary path")
	platform := flag.String("platform", "", "GOOS/GOARCH for cross compilation (legacy mode)")
	validations := flag.Bool("validations", false, "generate the Validation rule gate of -application (no effect, no database)")
	function := flag.String("function", "", "browse Function (Pattern ID) to generate from the Source; selects the Source-bound mode")
	target := flag.String("target", "postgres", "Target dialect for -function mode")
	flag.Parse()

	if *workspace == "" || *application == "" {
		return fmt.Errorf("-workspace and -application are required")
	}

	if *validations {
		return runValidationGate(*workspace, *application, *out, *binary)
	}
	if *function != "" {
		return runBrowse(*workspace, *application, *function, *target, *out, *binary)
	}

	ctx, err := appgen.ExtractModel(*workspace, *application)
	if err != nil {
		return fmt.Errorf("extract model: %w", err)
	}
	if ctx.ModelNotCompared != "" {
		fmt.Fprintf(os.Stderr, "warning: whether the versions make the tables the model states was not checked: %s\n", ctx.ModelNotCompared)
	}
	for _, item := range ctx.ModelUnstated {
		fmt.Fprintf(os.Stderr, "warning: the versions make what the model does not state: %s\n", item)
	}

	generatedAt := time.Now().UTC().Format(time.RFC3339)
	if ctx.BuildArtifactDigest == "" || ctx.BuildArtifactDigest == "sha256:PLACEHOLDER" {
		ctx.BuildArtifactDigest = ""
	}

	sourceDir := *out
	if sourceDir == "" {
		sourceDir, err = os.MkdirTemp("", "tei-app-*")
		if err != nil {
			return fmt.Errorf("temp source dir: %w", err)
		}
		defer os.RemoveAll(sourceDir)
	}
	files, err := appgen.Generate(ctx, sourceDir)
	if err != nil {
		return fmt.Errorf("generate: %w", err)
	}

	binaryPath := *binary
	if binaryPath == "" {
		binaryPath = filepath.Join(sourceDir, "bin", "tei-app-"+*application)
		if filepath.Ext(binaryPath) == "" && runtime.GOOS == "windows" {
			binaryPath += ".exe"
		}
	}

	built, err := appgen.Build(*workspace, *application, sourceDir, binaryPath, *platform)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}

	receipt := map[string]any{
		"schemaVersion":  "tei.application-binary.receipt/v0",
		"applicationId":  *application,
		"sourceRevision": ctx.SourceRevision,
		"modelRevision":  ctx.ModelRevision,
		"toolchain":      ctx.Toolchain,
		"generator":      ctx.GeneratorID + "/" + ctx.GeneratorVersion,
		"artifactDigest": built.Digest,
		"generatedAt":    generatedAt,
		"sourceDir":      sourceDir,
		"binaryPath":     binaryPath,
		"generatedFiles": files,
	}
	if ctx.ModelNotCompared != "" {
		receipt["modelNotCompared"] = ctx.ModelNotCompared
	}
	b, _ := json.MarshalIndent(receipt, "", "  ")
	fmt.Println(string(b))
	return nil
}
