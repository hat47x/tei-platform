package artifact

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"tei/internal/operations"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// EvidenceSchemaVersion is the version of the evidence bundle schema.
const EvidenceSchemaVersion = "tei.artifact.evidence/v0"

// CLIBuildIdentity describes the executable that produced the artifacts.
type CLIBuildIdentity struct {
	SchemaVersion    string   `json:"schemaVersion"`
	GoVersion        string   `json:"goVersion"`
	GOOS             string   `json:"goos"`
	GOARCH           string   `json:"goarch"`
	VCSRevision      string   `json:"vcsRevision,omitempty"`
	VCSModified      bool     `json:"vcsModified,omitempty"`
	BuildSettings    []string `json:"buildSettings,omitempty"`
	DeclaredRevision string   `json:"declaredRevision,omitempty"`
	Source           string   `json:"source"`
}

// EvidenceBundle records the inputs, toolchain, generation, and verification
// for one derived artifact set. It is written beside the artifact files so a
// reader can trace every output back to the source and tool state that created
// it.
type EvidenceBundle struct {
	SchemaVersion string `json:"schemaVersion"`
	GeneratedAt   string `json:"generatedAt"`

	Workspace              string `json:"workspace"`
	ApplicationID          string `json:"applicationId"`
	WorldFingerprint       string `json:"worldFingerprint"`
	SourceIndexFingerprint string `json:"sourceIndexFingerprint"`
	ModelRevision          string `json:"modelRevision"`

	Toolchain ToolchainEvidence `json:"toolchain"`
	Render    RenderEvidence    `json:"render"`
	Verify    VerifyEvidence    `json:"verify"`
	Output    *OutputEvidence   `json:"output,omitempty"`
}

// ToolchainEvidence records the generator and CLI identity that produced the set.
type ToolchainEvidence struct {
	Generator string            `json:"generator"`
	CLI       *CLIBuildIdentity `json:"cli,omitempty"`
}

// RenderEvidence records what the render phase produced.
type RenderEvidence struct {
	ArtifactCount  int              `json:"artifactCount"`
	Complete       bool             `json:"complete"`
	ManifestDigest string           `json:"manifestDigest"`
	Artifacts      []ArtifactDigest `json:"artifacts"`
}

// ArtifactDigest pairs an artifact kind with its digest.
type ArtifactDigest struct {
	Kind   string `json:"kind"`
	Digest string `json:"digest"`
}

// VerifyEvidence records the consistency check result.
type VerifyEvidence struct {
	FindingsCount int      `json:"findingsCount"`
	FindingCodes  []string `json:"findingCodes,omitempty"`
	Verified      bool     `json:"verified"`
}

// OutputEvidence records where the files were written.
type OutputEvidence struct {
	Directory      string       `json:"directory"`
	Files          []OutputFile `json:"files"`
	EvidenceFile   string       `json:"evidenceFile,omitempty"`
	EvidenceDigest string       `json:"evidenceDigest,omitempty"`
}

// OutputFile is one written artifact file.
type OutputFile struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

// NewEvidenceBundle builds an evidence bundle bound to the exact source and
// artifact state passed in. The outDir may be empty when the bundle is built
// before files are written.
func NewEvidenceBundle(root, applicationID string, loaded workspace.Result, index sourceindex.Index, set WorkspaceSet, cliIdentity *CLIBuildIdentity, generator string, outDir string) (EvidenceBundle, error) {
	worldFP, sourceFP, err := operations.WorkspaceProjectionFingerprints(loaded.World, index)
	if err != nil {
		return EvidenceBundle{}, err
	}

	modelRevision := sourceindex.ModelRevision(index)

	findingCodes := make([]string, 0, len(set.Findings))
	for _, f := range set.Findings {
		findingCodes = append(findingCodes, f.Code)
	}
	sort.Strings(findingCodes)

	verified := true
	for _, a := range set.Artifacts {
		if err := a.Verify(); err != nil {
			return EvidenceBundle{}, fmt.Errorf("artifact %s does not verify: %w", a.Kind, err)
		}
	}
	if set.Manifest.Digest != "" {
		if err := set.Manifest.Verify(); err != nil {
			return EvidenceBundle{}, fmt.Errorf("manifest does not verify: %w", err)
		}
	}

	artifactDigests := make([]ArtifactDigest, 0, len(set.Artifacts))
	for _, a := range set.Artifacts {
		artifactDigests = append(artifactDigests, ArtifactDigest{Kind: a.Kind, Digest: a.Digest})
	}
	sort.Slice(artifactDigests, func(i, j int) bool {
		if artifactDigests[i].Kind != artifactDigests[j].Kind {
			return artifactDigests[i].Kind < artifactDigests[j].Kind
		}
		return artifactDigests[i].Digest < artifactDigests[j].Digest
	})

	bundle := EvidenceBundle{
		SchemaVersion:          EvidenceSchemaVersion,
		GeneratedAt:            time.Now().UTC().Format(time.RFC3339),
		Workspace:              root,
		ApplicationID:          applicationID,
		WorldFingerprint:       worldFP,
		SourceIndexFingerprint: sourceFP,
		ModelRevision:          modelRevision,
		Toolchain: ToolchainEvidence{
			Generator: generator,
			CLI:       cliIdentity,
		},
		Render: RenderEvidence{
			ArtifactCount:  len(set.Artifacts),
			Complete:       set.Manifest.Complete,
			ManifestDigest: set.Manifest.Digest,
			Artifacts:      artifactDigests,
		},
		Verify: VerifyEvidence{
			FindingsCount: len(set.Findings),
			FindingCodes:  findingCodes,
			Verified:      verified && len(set.Findings) == 0,
		},
	}

	if outDir != "" {
		// The next publication reads this list to know which files are its own
		// to remove.
		output := OutputEvidence{Directory: outDir}
		for _, a := range set.Artifacts {
			name, body := ArtifactFileName(a)
			output.Files = append(output.Files, OutputFile{Path: name, Digest: sourceindex.Fingerprint([]byte(body))})
		}
		bundle.Output = &output
	}

	return bundle, nil
}

// WriteEvidenceBundle writes the bundle as evidence.json in outDir and returns
// the updated bundle with its file digest. A directory the bundle already names
// is kept, so evidence written to a staging area names the published path.
func WriteEvidenceBundle(outDir string, bundle EvidenceBundle) (EvidenceBundle, error) {
	if outDir == "" {
		return bundle, nil
	}

	output := OutputEvidence{Directory: outDir}
	if bundle.Output != nil && bundle.Output.Directory != "" {
		output.Directory = bundle.Output.Directory
		output.Files = bundle.Output.Files
	}
	bundle.Output = &output

	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return bundle, err
	}
	raw = append(raw, '\n')

	path := filepath.Join(outDir, "evidence.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return bundle, err
	}

	digest, err := fileDigest(path)
	if err != nil {
		return bundle, err
	}

	bundle.Output.EvidenceFile = "evidence.json"
	bundle.Output.EvidenceDigest = digest
	return bundle, nil
}

// StageArtifacts writes artifact files and manifest to a temporary directory
// inside outDir, verifies the staged set, and returns the temp directory path.
// The caller is responsible for removing the temp directory after publishing.
func StageArtifacts(outDir string, set WorkspaceSet) (string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}

	tmpDir, err := os.MkdirTemp(outDir, ".tei-artifacts-")
	if err != nil {
		return "", err
	}

	names := map[string]string{}
	for _, item := range set.Artifacts {
		name, body := ArtifactFileName(item)
		if previous, duplicated := names[name]; duplicated && previous != item.Digest {
			os.RemoveAll(tmpDir)
			return "", fmt.Errorf("two artifacts want the same file name %s; refusing to overwrite", name)
		}
		names[name] = item.Digest
		if err := os.WriteFile(filepath.Join(tmpDir, name), []byte(body), 0o644); err != nil {
			os.RemoveAll(tmpDir)
			return "", err
		}
	}

	manifest, err := json.MarshalIndent(struct {
		Manifest Manifest  `json:"manifest"`
		Findings []Finding `json:"findings"`
	}{Manifest: set.Manifest, Findings: set.Findings}, "", "  ")
	if err != nil {
		os.RemoveAll(tmpDir)
		return "", err
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "manifest.json"), append(manifest, '\n'), 0o644); err != nil {
		os.RemoveAll(tmpDir)
		return "", err
	}

	if err := VerifyStagedSet(tmpDir, set); err != nil {
		os.RemoveAll(tmpDir)
		return "", err
	}

	return tmpDir, nil
}

// renameFile is os.Rename; tests replace it to fail a publication midway.
var renameFile = os.Rename

// PublishStage replaces the published set in outDir with the staged one. It
// only replaces or removes what an earlier publication wrote and nobody has
// changed since: an artifact the previous evidence.json lists with the same
// digest, an evidence.json of this schema, and a manifest.json that verifies.
// A file under a name to be published that is none of these, and does not
// already hold the new bytes, refuses the publication before anything moves.
// A failed move puts the previous files back. manifest.json leaves first and
// arrives last, but this is not atomic: a reader must check every member against
// the manifest and refuse a mismatch.
func PublishStage(stageDir, outDir string) error {
	staged, err := os.ReadDir(stageDir)
	if err != nil {
		return err
	}
	isManifest := func(name string) bool { return name == "manifest.json" }
	sort.SliceStable(staged, func(i, j int) bool { return !isManifest(staged[i].Name()) && isManifest(staged[j].Name()) })

	previous := previousFiles(outDir)
	produced := map[string]bool{}
	var aside []string
	// The target is looked up by path, so that a file system which ignores case
	// cannot replace a differently cased file unnoticed.
	for _, entry := range staged {
		name := entry.Name()
		produced[name] = true
		target := filepath.Join(outDir, name)
		info, err := os.Lstat(target)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if info.IsDir() {
			return fmt.Errorf("publication refused, nothing was changed: %s is a directory where a file is to be published", target)
		}
		if !publishedByUs(target, name, previous) && !sameContent(target, filepath.Join(stageDir, name)) {
			return fmt.Errorf("publication refused, nothing was changed: %s is not a file an earlier publication wrote, or it was changed since; move it away or publish to another directory", target)
		}
		aside = append(aside, name)
	}
	for name := range previous {
		if !produced[name] && name == filepath.Base(name) && publishedByUs(filepath.Join(outDir, name), name, previous) {
			aside = append(aside, name)
		}
	}
	sort.Slice(aside, func(i, j int) bool {
		if isManifest(aside[i]) != isManifest(aside[j]) {
			return isManifest(aside[i])
		}
		return aside[i] < aside[j]
	})

	backup, err := os.MkdirTemp(outDir, ".tei-artifacts-previous-")
	if err != nil {
		return err
	}
	var moved [][2]string
	move := func(from, to string) error {
		if err := renameFile(from, to); err != nil {
			return err
		}
		moved = append(moved, [2]string{from, to})
		return nil
	}
	restore := func(cause error) error {
		for i := len(moved) - 1; i >= 0; i-- {
			if err := renameFile(moved[i][1], moved[i][0]); err != nil {
				return fmt.Errorf("publication failed (%w) and the previous set could not be restored (%v); its files are in %s", cause, err, backup)
			}
		}
		os.Remove(backup)
		return fmt.Errorf("publication failed, the previous set is unchanged: %w", cause)
	}

	for _, name := range aside {
		if err := move(filepath.Join(outDir, name), filepath.Join(backup, name)); err != nil {
			return restore(err)
		}
	}
	for _, entry := range staged {
		if err := move(filepath.Join(stageDir, entry.Name()), filepath.Join(outDir, entry.Name())); err != nil {
			return restore(err)
		}
	}
	if err := os.RemoveAll(backup); err != nil {
		return fmt.Errorf("the new set is published, but removing the previous files in %s failed: %w", backup, err)
	}
	return nil
}

// previousFiles maps the artifact files of the last publication into outDir to
// the digests its evidence.json recorded for them.
func previousFiles(outDir string) map[string]string {
	files := map[string]string{}
	bundle, ok := readEvidence(filepath.Join(outDir, "evidence.json"))
	if !ok || bundle.Output == nil {
		return files
	}
	for _, file := range bundle.Output.Files {
		files[file.Path] = file.Digest
	}
	return files
}

func readEvidence(path string) (EvidenceBundle, bool) {
	var bundle EvidenceBundle
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &bundle) != nil {
		return bundle, false
	}
	return bundle, bundle.SchemaVersion == EvidenceSchemaVersion
}

// publishedByUs reports whether the file at path is one a publication wrote and
// that still holds what it wrote.
func publishedByUs(path, name string, previous map[string]string) bool {
	switch name {
	case "evidence.json":
		_, ok := readEvidence(path)
		return ok
	case "manifest.json":
		manifest, _, err := ReadPublishedManifest(filepath.Dir(path))
		return err == nil && manifest.Verify() == nil
	}
	digest, err := fileDigest(path)
	return err == nil && previous[name] != "" && digest == previous[name]
}

func sameContent(a, b string) bool {
	x, errX := fileDigest(a)
	y, errY := fileDigest(b)
	return errX == nil && errY == nil && x == y
}

// VerifyStagedSet checks that the files in dir are the given set, and that the
// evidence beside them, if present, names the same manifest.
func VerifyStagedSet(dir string, set WorkspaceSet) error {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return err
	}
	var envelope struct {
		Manifest Manifest  `json:"manifest"`
		Findings []Finding `json:"findings"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("staged manifest is not valid JSON: %w", err)
	}
	if envelope.Manifest.Digest != set.Manifest.Digest {
		return fmt.Errorf("staged manifest digest mismatch: have %s want %s", envelope.Manifest.Digest, set.Manifest.Digest)
	}
	if envelope.Manifest.Digest != "" {
		if err := envelope.Manifest.Verify(); err != nil {
			return fmt.Errorf("staged manifest does not verify: %w", err)
		}
	}

	for _, artifact := range set.Artifacts {
		name, _ := ArtifactFileName(artifact)
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if string(raw) != artifact.Content {
			return fmt.Errorf("staged artifact %s content mismatch", name)
		}
		if err := artifact.Verify(); err != nil {
			return err
		}
	}

	// Verify evidence.json if present.
	evidencePath := filepath.Join(dir, "evidence.json")
	if _, err := os.Stat(evidencePath); err == nil {
		raw, err := os.ReadFile(evidencePath)
		if err != nil {
			return err
		}
		var bundle EvidenceBundle
		if err := json.Unmarshal(raw, &bundle); err != nil {
			return fmt.Errorf("staged evidence is not valid JSON: %w", err)
		}
		if bundle.SchemaVersion != EvidenceSchemaVersion {
			return fmt.Errorf("staged evidence has unexpected schema %q", bundle.SchemaVersion)
		}
		if bundle.Render.ManifestDigest != set.Manifest.Digest {
			return fmt.Errorf("staged evidence manifest digest mismatch")
		}
	}

	return nil
}

// fileDigest is a small helper that matches sourceindex.Fingerprint.
func fileDigest(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return sourceindex.Fingerprint(content), nil
}
