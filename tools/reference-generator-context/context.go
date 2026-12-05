// Package generatorcontext builds a bounded, digest-bound context for an
// external generator model. It selects only the accepted contract, fixed
// fixtures, and workspace revision; it does not call a model.
package generatorcontext

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
	generatorselection "tei/tools/reference-generator-selection"
)

const Schema = "tei.reference.generator-context/v0"

type Input = generatorselection.InputSpec

type Rounding = generatorselection.Rounding

type ContractInfo struct {
	ID              string                             `json:"id"`
	Version         string                             `json:"version"`
	Status          string                             `json:"status"`
	Digest          string                             `json:"digest"`
	Inputs          []Input                            `json:"inputs"`
	OutputPrimitive string                             `json:"outputPrimitive"`
	Rounding        Rounding                           `json:"rounding"`
	Validation      *generatorselection.ValidationSpec `json:"validation,omitempty"`
}

type FixtureInfo struct {
	ContractID      string            `json:"contractId"`
	ContractVersion string            `json:"contractVersion"`
	Digest          string            `json:"digest"`
	Cases           []json.RawMessage `json:"cases"`
}

type WorkspaceInfo struct {
	Revision string `json:"revision"`
}

type Context struct {
	Schema      string        `json:"schema"`
	Contract    ContractInfo  `json:"contract"`
	Fixtures    FixtureInfo   `json:"fixtures"`
	Workspace   WorkspaceInfo `json:"workspace"`
	Constraints []string      `json:"constraints"`
	MaxBytes    int           `json:"maxBytes"`
	ActualBytes int           `json:"actualBytes"`
}

type fixtureFile struct {
	Schema          string            `json:"schema"`
	ContractID      string            `json:"contractId"`
	ContractVersion string            `json:"contractVersion"`
	Cases           []json.RawMessage `json:"cases"`
}

func digestBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func Build(workspaceDir, contractPath, fixturePath string, maxBytes int) (Context, []byte, error) {
	if maxBytes <= 0 {
		maxBytes = 32768
	}
	contractRaw, err := os.ReadFile(contractPath)
	if err != nil {
		return Context{}, nil, err
	}
	var contract generatorselection.Contract
	if err := json.Unmarshal(contractRaw, &contract); err != nil {
		return Context{}, nil, fmt.Errorf("%s: %w", contractPath, err)
	}
	if strings.TrimSpace(contract.ID) == "" || strings.TrimSpace(contract.Version) == "" {
		return Context{}, nil, fmt.Errorf("contract id and version are required")
	}
	if len(contract.Inputs) == 0 || strings.TrimSpace(contract.Output.Primitive) == "" {
		return Context{}, nil, fmt.Errorf("contract inputs and output are required")
	}
	fixtureRaw, err := os.ReadFile(fixturePath)
	if err != nil {
		return Context{}, nil, err
	}
	var fixtures fixtureFile
	if err := json.Unmarshal(fixtureRaw, &fixtures); err != nil {
		return Context{}, nil, fmt.Errorf("%s: %w", fixturePath, err)
	}
	if fixtures.ContractID != contract.ID || fixtures.ContractVersion != contract.Version {
		return Context{}, nil, fmt.Errorf("fixtures target %s@%s, contract is %s@%s",
			fixtures.ContractID, fixtures.ContractVersion, contract.ID, contract.Version)
	}
	loaded, err := workspace.Load(workspaceDir)
	if err != nil {
		return Context{}, nil, fmt.Errorf("load Workspace: %w", err)
	}
	if contract.Validation != nil {
		if err := generatorselection.CheckContract(contract, loaded.World); err != nil {
			return Context{}, nil, fmt.Errorf("validate the generator contract: %w", err)
		}
	}
	index, err := workspace.BuildSourceIndex(workspaceDir, loaded)
	if err != nil {
		return Context{}, nil, fmt.Errorf("build Source Index: %w", err)
	}
	context := Context{
		Schema: Schema,
		Contract: ContractInfo{
			ID: contract.ID, Version: contract.Version, Status: contract.Status,
			Digest: digestBytes(contractRaw), Inputs: contract.Inputs,
			OutputPrimitive: contract.Output.Primitive, Rounding: contract.Rounding,
			Validation: contract.Validation,
		},
		Fixtures: FixtureInfo{
			ContractID: fixtures.ContractID, ContractVersion: fixtures.ContractVersion,
			Digest: digestBytes(fixtureRaw), Cases: fixtures.Cases,
		},
		Workspace: WorkspaceInfo{Revision: sourceindex.ModelRevision(index)},
		Constraints: []string{
			"Use only the listed accepted attributes and primitives.",
			"Do not invent attributes, operations, or output fields.",
			"Match every fixed fixture case exactly.",
			"Do not include secrets or customer data.",
			"Return source for the external generator adapter; acceptance and deployment remain outside this context.",
		},
		MaxBytes: maxBytes,
	}
	if contract.Validation != nil {
		context.Constraints = append(context.Constraints, "Use the named Validation and its declared input key.")
	}
	var raw []byte
	for {
		raw, err = json.Marshal(context)
		if err != nil {
			return Context{}, nil, err
		}
		if context.ActualBytes == len(raw) {
			break
		}
		context.ActualBytes = len(raw)
	}
	if len(raw) > maxBytes {
		return Context{}, nil, fmt.Errorf("context is %d bytes, exceeding maxBytes %d", len(raw), maxBytes)
	}
	return context, raw, nil
}
