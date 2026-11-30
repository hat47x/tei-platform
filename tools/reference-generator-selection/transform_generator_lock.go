package generatorselection

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"tei/internal/codegen/record"
	"tei/internal/plugin"
	"tei/internal/plugin/transform"
)

// LockedTransformGenerator selects one pinned Generator Source in the
// reference path. It uses a reference lock, separate from Runtime Plugin Lock.
type LockedTransformGenerator struct {
	Identity plugin.Identity
	LockPath string
}

type transformGeneratorPin struct {
	plugin.Identity
	SourceDigest string `json:"sourceDigest"`
}

type transformGeneratorLock struct {
	FormatVersion int                   `json:"formatVersion"`
	Generator     transformGeneratorPin `json:"generator"`
}

type transformInputRecord struct {
	Schema         string                `json:"schema"`
	Generator      transformGeneratorPin `json:"generator"`
	LockDigest     string                `json:"lockDigest"`
	ContractDigest string                `json:"contractDigest"`
	InputDigest    string                `json:"inputDigest"`
	Profile        string                `json:"profile"`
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
	var lock transformGeneratorLock
	if err := json.Unmarshal(raw, &lock); err != nil {
		return transformInputRecord{}, fmt.Errorf("read Generator Source lock: %w", err)
	}
	if lock.FormatVersion != 1 || !digestPattern.MatchString(lock.Generator.SourceDigest) {
		return transformInputRecord{}, fmt.Errorf("invalid Generator Source lock format or digest")
	}
	if lock.Generator.Identity != selection.Identity {
		return transformInputRecord{}, fmt.Errorf("generator %s@%s is not in the lock", selection.Identity.ID, selection.Identity.Version)
	}
	if digest(source) != lock.Generator.SourceDigest {
		return transformInputRecord{}, fmt.Errorf("Generator Source digest differs from the lock for %s@%s", selection.Identity.ID, selection.Identity.Version)
	}
	return transformInputRecord{
		Schema: "tei.reference.transform-input/v1", Generator: lock.Generator,
		LockDigest: digest(raw), Profile: transform.ProfileV1,
	}, nil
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
