package generatorselection

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"tei/internal/codegen/record"
	"tei/internal/plugin"
	"tei/internal/plugin/transform"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// LockedTransformGenerator selects one pinned Generator Source in the
// reference path using the generation pins in a Plugin Lock.
type LockedTransformGenerator struct {
	Identity plugin.Identity
	LockPath string
}

const transformInputSchema = "tei.reference.transform-input/v2"

type transformInputRecord struct {
	Schema         string                             `json:"schema"`
	Generator      plugin.LockedGenerator             `json:"generator"`
	LockDigest     string                             `json:"lockDigest"`
	TargetContract plugin.LockedGenerationInput       `json:"targetContract"`
	Authoring      workspace.AuthoringLanguageBinding `json:"authoring"`
	AuthoringPin   plugin.LockedGenerationInput       `json:"authoringPin"`
	InputDigest    string                             `json:"inputDigest"`
	Workspace      workspace.ManifestIdentity         `json:"workspace"`
	SourceRevision string                             `json:"sourceRevision"`
	Rule           sourceindex.Reference              `json:"rule"`
	RuleDigest     string                             `json:"ruleDigest"`
	Profile        string                             `json:"profile"`
}

func resolveTransformGenerator(opts TransformGeneratorOptions, loaded workspace.Result, contract Contract, contractRaw, source []byte) (transformInputRecord, error) {
	selection := opts.LockedGenerator
	if selection.LockPath == "" || strings.TrimSpace(string(selection.Identity.ID)) == "" ||
		strings.TrimSpace(selection.Identity.Version) == "" {
		return transformInputRecord{}, fmt.Errorf("locked generation requires a lock path, generator ID, and version")
	}
	lock, lockDigest, err := readGenerationLock(selection.LockPath)
	if err != nil {
		return transformInputRecord{}, err
	}
	pin, err := plugin.ResolveLockedGenerator(lock, selection.Identity, source)
	if err != nil {
		return transformInputRecord{}, err
	}
	target, err := plugin.ResolveLockedGenerationInput(lock, plugin.GenerationInputTargetContract,
		contract.ID, contract.Version, contractRaw)
	if err != nil {
		return transformInputRecord{}, err
	}
	in := transformInputRecord{
		Schema: transformInputSchema, Generator: pin,
		LockDigest: lockDigest, Profile: transform.ProfileV1, TargetContract: target,
	}
	if err := in.bindRule(opts.WorkspaceDir, loaded, lock, contract.Validation.ID); err != nil {
		return transformInputRecord{}, err
	}
	return in, nil
}

// readGenerationLock decodes a Plugin Lock the same way as `tei -plugin-lock`
// (bare or in the plugin-lock envelope) and returns its canonical digest, so
// the recorded lock does not depend on how the file was wrapped or formatted.
func readGenerationLock(path string) (plugin.Lock, string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return plugin.Lock{}, "", fmt.Errorf("read Generator Source lock: %w", err)
	}
	lock, err := plugin.DecodeLock(raw)
	if err != nil {
		return plugin.Lock{}, "", fmt.Errorf("read Generator Source lock: %w", err)
	}
	sum, err := plugin.LockSHA256(lock)
	if err != nil {
		return plugin.Lock{}, "", fmt.Errorf("read Generator Source lock: %w", err)
	}
	return lock, "sha256:" + sum, nil
}

// bindRule uses the same Load as the Validation passed to the evaluator.
func (in *transformInputRecord) bindRule(root string, loaded workspace.Result, lock plugin.Lock, id string) error {
	if len(loaded.Imports) != 0 {
		return fmt.Errorf("locked generation does not record imported Workspace inputs")
	}
	index, read, err := workspace.IndexedLoadedSnapshot(root, loaded)
	if err != nil {
		return fmt.Errorf("index Workspace for locked generation: %w", err)
	}
	refs := index.ReferencesFor(sourceindex.Subject{Kind: "semantic-validation", ID: id})
	if len(refs) != 1 || refs[0].Role != sourceindex.RoleDefinition {
		return fmt.Errorf("locked generation requires one Source definition for %s", id)
	}
	ref := refs[0]
	raw, err := read(ref.ArtifactPath)
	if err != nil {
		return err
	}
	start, end := ref.Range.Start.Offset, ref.Range.End.Offset
	if start < 0 || end > len(raw) || start >= end || string(raw[start:end]) != id {
		return fmt.Errorf("indexed Source range does not identify rule %s", id)
	}
	var authoring workspace.AuthoringLanguageBinding
	for _, read := range loaded.AuthoringSources {
		if read.Path == ref.ArtifactPath {
			authoring = read.Language
			break
		}
	}
	if authoring.ImplementationID == "" {
		return fmt.Errorf("locked generation has no authoring binding for %s", ref.ArtifactPath)
	}
	binding, err := json.Marshal(authoring)
	if err != nil {
		return err
	}
	authoringPin, err := plugin.ResolveLockedGenerationInput(lock, plugin.GenerationInputAuthoring,
		authoring.LanguageID, authoring.ContractVersion, binding)
	if err != nil {
		return err
	}
	in.Authoring, in.AuthoringPin = authoring, authoringPin
	in.Workspace = loaded.ManifestIdentity()
	in.SourceRevision = sourceindex.ModelRevision(index)
	in.Rule, in.RuleDigest = ref, digest(raw)
	return nil
}

func (in transformInputRecord) records(input, target []byte) (inputJSON, manifestJSON []byte, err error) {
	in.InputDigest = digest(input)
	inputJSON, err = json.Marshal(in)
	if err != nil {
		return nil, nil, err
	}
	inputJSON = append(inputJSON, '\n')
	writer := string(in.Generator.ID) + "@" + in.Generator.Version
	manifest := record.NewManifest(strings.TrimPrefix(digest(inputJSON), "sha256:"),
		[]record.FileContent{{Path: "main.go", Content: target}}, writer, "")
	manifestJSON, err = json.Marshal(manifest)
	if err != nil {
		return nil, nil, err
	}
	return inputJSON, append(manifestJSON, '\n'), nil
}
