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

type transformInputRecord struct {
	Schema         string                     `json:"schema"`
	Generator      plugin.LockedGenerator     `json:"generator"`
	LockDigest     string                     `json:"lockDigest"`
	ContractDigest string                     `json:"contractDigest"`
	InputDigest    string                     `json:"inputDigest"`
	Workspace      workspace.ManifestIdentity `json:"workspace"`
	SourceRevision string                     `json:"sourceRevision"`
	Rule           sourceindex.Reference      `json:"rule"`
	RuleDigest     string                     `json:"ruleDigest"`
	Profile        string                     `json:"profile"`
}

func resolveTransformGenerator(selection LockedTransformGenerator, source []byte) (transformInputRecord, error) {
	if selection.LockPath == "" || strings.TrimSpace(string(selection.Identity.ID)) == "" ||
		strings.TrimSpace(selection.Identity.Version) == "" {
		return transformInputRecord{}, fmt.Errorf("locked generation requires a lock path, generator ID, and version")
	}
	raw, err := os.ReadFile(selection.LockPath)
	if err != nil {
		return transformInputRecord{}, fmt.Errorf("read Generator Source lock: %w", err)
	}
	var lock plugin.Lock
	if err := json.Unmarshal(raw, &lock); err != nil {
		return transformInputRecord{}, fmt.Errorf("read Generator Source lock: %w", err)
	}
	pin, err := plugin.ResolveLockedGenerator(lock, selection.Identity, source)
	if err != nil {
		return transformInputRecord{}, err
	}
	return transformInputRecord{
		Schema: "tei.reference.transform-input/v1", Generator: pin,
		LockDigest: digest(raw), Profile: transform.ProfileV1,
	}, nil
}

// bindRule uses the same Load as the Validation passed to the evaluator.
func (in *transformInputRecord) bindRule(root string, loaded workspace.Result, id string) error {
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
	in.Workspace = loaded.ManifestIdentity()
	in.SourceRevision = sourceindex.ModelRevision(index)
	in.Rule, in.RuleDigest = ref, digest(raw)
	return nil
}

func (in transformInputRecord) records(contract, input, target []byte) (inputJSON, manifestJSON []byte, err error) {
	in.ContractDigest, in.InputDigest = digest(contract), digest(input)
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
