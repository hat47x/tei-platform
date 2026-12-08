package workspaceinput

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"tei/internal/buildintent"
	"tei/internal/codegen/record"
	"tei/internal/plugin"
)

const (
	// WithinInputMember contains the resolved Workspace input record.
	WithinInputMember = "within-input.json"
	// WithinManifestMember describes the generated package members.
	WithinManifestMember = "codegen-manifest.json"
)

// VerifyBuiltArtifact checks the current within input, generated package and
// observed executable against a self-build Plan and independently supplied
// BuildArtifactLock entry. It grants no permission to run the executable.
func (i WithinInput) VerifyBuiltArtifact(root string, plan plugin.BuildPlan, locked plugin.LockedBuild, executable []byte) error {
	if plan.OutputKind != plugin.BuildOutputRuntimeArtifact || plan.Recipe.Kind != "go-command" || len(executable) == 0 {
		return fmt.Errorf("within artifact verification requires a built Go command")
	}
	observed, err := plugin.LockBuildOutput(plan, plugin.BuildOutputDigest(executable))
	if err != nil {
		return err
	}
	if observed.ArtifactDigest != locked.ArtifactDigest {
		return fmt.Errorf("within executable digest differs from the locked build")
	}
	if observed != locked {
		return fmt.Errorf("within locked build does not match the selected plan")
	}

	entry := strings.TrimPrefix(plan.Recipe.Entrypoint, "./")
	var planned plugin.BuildSource
	for _, source := range plan.Sources {
		if source.Kind == "go-package" && source.Locator == entry {
			if planned.ID != "" {
				return fmt.Errorf("within entry package is ambiguous in the selected build plan")
			}
			planned = source
		}
	}
	if planned.ID == "" {
		return fmt.Errorf("within entry package is missing from the selected build plan")
	}
	packageSource, err := (buildintent.DirSourceResolver{Root: root}).Resolve(buildintent.IntentSource{
		Kind: planned.Kind, ID: planned.ID, Ref: planned.Locator,
	})
	if err != nil {
		return fmt.Errorf("read the within entry package: %w", err)
	}
	if packageSource.Source != planned {
		return fmt.Errorf("within entry package bytes differ from the selected build plan")
	}

	var manifest record.Manifest
	if err := json.Unmarshal(packageSource.Files[WithinManifestMember], &manifest); err != nil {
		return fmt.Errorf("read the within generation manifest from the built package: %w", err)
	}
	if err := i.MatchManifestInput(manifest); err != nil {
		return err
	}
	if !bytes.Equal(packageSource.Files[WithinInputMember], i.recordBytes) {
		return fmt.Errorf("within input record bytes differ from the resolved Workspace input")
	}
	output, expected, err := i.Generate()
	if err != nil {
		return err
	}
	if !slices.Equal(manifest.Files, expected.Files) {
		return fmt.Errorf("within generation manifest differs from the expected Go files")
	}
	for _, file := range output.Files {
		if !bytes.Equal(packageSource.Files[file.Path], file.Content) {
			return fmt.Errorf("within generated file %s differs from the expected Go bytes", file.Path)
		}
	}
	return nil
}
