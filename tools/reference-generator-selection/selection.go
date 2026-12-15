// Package generatorselection compares generator candidates for one accepted
// reference contract and records what each candidate actually produced. It
// selects by a fixed fixture; origin, self-report, and build success do not
// grant authority.
package generatorselection

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

//go:embed templates/wasi_node.js
var wasiRunner []byte

const (
	ContractSchema  = "tei.reference.generator-contract/v0"
	FixtureSchema   = "tei.reference.generator-fixture/v0"
	CandidateSchema = "tei.reference.generator-candidate/v0"
	ReceiptSchema   = "tei.reference.generator-selection-receipt/v0"
)

const (
	LanguageGo         = "go"
	LanguagePython     = "python"
	LanguageJavaScript = "javascript"
	LanguageJava       = "java"
	LanguageCSharp     = "csharp"
	LanguageWasm       = "wasm"
	LanguageWasi       = "wasi"
)

type InputSpec struct {
	Attribute string `json:"attribute"`
	Primitive string `json:"primitive"`
}

type TypeSpec struct {
	Primitive string `json:"primitive"`
}

type Rounding struct {
	Precision int    `json:"precision"`
	Scale     int    `json:"scale"`
	Mode      string `json:"mode"`
}

type Contract struct {
	Schema     string          `json:"schema"`
	ID         string          `json:"id"`
	Version    string          `json:"version"`
	Status     string          `json:"status"`
	Note       string          `json:"note,omitempty"`
	Inputs     []InputSpec     `json:"inputs"`
	Output     TypeSpec        `json:"output"`
	Rounding   Rounding        `json:"rounding"`
	Projection *ProjectionSpec `json:"projection,omitempty"`
	Validation *ValidationSpec `json:"validation,omitempty"`
}

// ValidationSpec marks a contract for one accepted Validation. The result state
// is satisfied, not-satisfied, or unevaluable (Code: missing, null,
// type-mismatch). Unevaluable mirrors validationeval.Evaluate returning an
// error rather than NotSatisfied. ID and Kind must match the accepted
// Validation in the Workspace; Input is the key the single contract input
// arrives under. Rounding and Projection must be absent, and Output only
// carries the state text.
type ValidationSpec struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Input string `json:"input"`
}

// ProjectionSpec marks a non-numeric reference contract. Identity keeps the
// input value; normalize trims surrounding whitespace; record projects several
// named fields. Rounding must be absent.
type ProjectionSpec struct {
	Kind   string            `json:"kind"`
	Fields []ProjectionField `json:"fields,omitempty"`
}

// ProjectionField maps one input key to one output field.
type ProjectionField struct {
	Name      string `json:"name"`
	Input     string `json:"input"`
	Attribute string `json:"attribute"`
	Primitive string `json:"primitive"`
	Many      bool   `json:"many,omitempty"`
	Optional  bool   `json:"optional,omitempty"`
}

type Case struct {
	ID    string          `json:"id"`
	Input json.RawMessage `json:"input"`
	Want  Result          `json:"want"`
}

type Fixture struct {
	Schema          string `json:"schema"`
	ContractID      string `json:"contractId"`
	ContractVersion string `json:"contractVersion"`
	Cases           []Case `json:"cases"`
}

type Result struct {
	State    string `json:"state"`
	Amount   string `json:"amount,omitempty"`
	Currency string `json:"currency,omitempty"`
	Code     string `json:"code,omitempty"`
	Text     string `json:"text,omitempty"`
}

type GenerationProvenance struct {
	Provider       string `json:"provider"`
	Model          string `json:"model"`
	ContractDigest string `json:"contractDigest"`
	PromptDigest   string `json:"promptDigest"`
	ContextDigest  string `json:"contextDigest"`
	OutputDigest   string `json:"outputDigest"`
	PromptPath     string `json:"promptPath,omitempty"`
	ContextPath    string `json:"contextPath,omitempty"`
}

type Lineage struct {
	Depth                 int    `json:"depth"`
	GeneratorSource       string `json:"generatorSource"`
	GeneratorSourceDigest string `json:"generatorSourceDigest"`
	GeneratorOrigin       string `json:"generatorOrigin,omitempty"`
}

type CandidateManifest struct {
	Schema       string                `json:"schema"`
	ID           string                `json:"id"`
	Version      string                `json:"version,omitempty"`
	Language     string                `json:"language,omitempty"`
	Origin       string                `json:"origin"`
	Source       string                `json:"source"`
	SourceDigest string                `json:"sourceDigest"`
	Note         string                `json:"note,omitempty"`
	Generator    *GeneratorProvenance  `json:"generator,omitempty"`
	Generation   *GenerationProvenance `json:"generation,omitempty"`
	Lineage      *Lineage              `json:"lineage,omitempty"`
}

// RuntimeEvidence records which interpreter or build tool ran the candidate.
// For Python there is no compiled artifact, so BinaryDigest is empty.
type RuntimeEvidence struct {
	Language  string `json:"language"`
	Command   string `json:"command"`
	Version   string `json:"version,omitempty"`
	Available bool   `json:"available"`
}

// ExecutionEvidence records what the harness observed around one case
// execution. It is a digest of stdout/stderr and the process exit state, not a
// copy of the content and not a claim about a real target.
type ExecutionEvidence struct {
	Measurement  *ProcessMeasurement `json:"measurement,omitempty"`
	ExitCode     int                 `json:"exitCode"`
	StdoutDigest string              `json:"stdoutDigest"`
	StderrDigest string              `json:"stderrDigest"`
	TimedOut     bool                `json:"timedOut,omitempty"`
	// SourceDigest is the digest of the execution snapshot handed to the
	// interpreter, read immediately before this case ran. The snapshot is
	// written from the bytes verified against the manifest digest. It is not an
	// OS-level observation of what the interpreter read. It is empty for
	// compiled candidates.
	SourceDigest string `json:"sourceDigest,omitempty"`
}

type CaseResult struct {
	CaseID    string             `json:"caseId"`
	Passed    bool               `json:"passed"`
	Got       Result             `json:"got"`
	Want      Result             `json:"want"`
	Execution *ExecutionEvidence `json:"execution,omitempty"`
}

// BuildEvidence records the source and toolchain inputs used to build a native
// candidate. It is not a signature or an attestation, and it does not claim
// that the binary is reproducible across environments.
type BuildEvidence struct {
	GoSourceFiles    []GoBuildSource `json:"goSourceFiles,omitempty"`
	Language         string          `json:"language"`
	Command          string          `json:"command"`
	Toolchain        string          `json:"toolchain,omitempty"`
	GOOS             string          `json:"goos,omitempty"`
	GOARCH           string          `json:"goarch,omitempty"`
	CGOEnabled       string          `json:"cgoEnabled,omitempty"`
	GOFLAGS          string          `json:"goflags,omitempty"`
	SourceDigest     string          `json:"sourceDigest"`
	BinaryDigest     string          `json:"binaryDigest,omitempty"`
	ReproducedDigest string          `json:"reproducedDigest,omitempty"`
	BuildInputDigest string          `json:"buildInputDigest"`
	Reproducibility  string          `json:"reproducibility"`
}

type GoBuildSource struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

type CandidateReceipt struct {
	ID            string                `json:"id"`
	Language      string                `json:"language"`
	Origin        string                `json:"origin"`
	SourceDigest  string                `json:"sourceDigest"`
	BinaryDigest  string                `json:"binaryDigest,omitempty"`
	Runtime       *RuntimeEvidence      `json:"runtime,omitempty"`
	BuildEvidence *BuildEvidence        `json:"buildEvidence,omitempty"`
	Generator     *GeneratorProvenance  `json:"generator,omitempty"`
	Generation    *GenerationProvenance `json:"generation,omitempty"`
	Lineage       *Lineage              `json:"lineage,omitempty"`
	Results       []CaseResult          `json:"results,omitempty"`
	Passed        bool                  `json:"passed"`
	RejectReason  string                `json:"rejectReason,omitempty"`
}

type Receipt struct {
	Execution              ExecutionOptions   `json:"execution,omitempty"`
	Schema                 string             `json:"schema"`
	ContractID             string             `json:"contractId"`
	ContractVersion        string             `json:"contractVersion"`
	ContractStatus         string             `json:"contractStatus"`
	WorkspaceRevision      string             `json:"workspaceRevision"`
	FixtureDigest          string             `json:"fixtureDigest"`
	SuiteVersion           string             `json:"suiteVersion"`
	Candidates             []CandidateReceipt `json:"candidates"`
	Qualified              []string           `json:"qualified"`
	Rejected               []string           `json:"rejected"`
	Passed                 bool               `json:"passed"`
	GrantsRuntimeAuthority bool               `json:"grantsRuntimeAuthority"`
	ProvesRealProvider     bool               `json:"provesRealProvider"`
	Notes                  []string           `json:"notes"`
}

func digest(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func validateGeneration(g *GenerationProvenance) error {
	if strings.TrimSpace(g.Provider) == "" || strings.TrimSpace(g.Model) == "" {
		return fmt.Errorf("generation provider and model are required")
	}
	for name, value := range map[string]string{
		"contractDigest": g.ContractDigest, "promptDigest": g.PromptDigest,
		"contextDigest": g.ContextDigest, "outputDigest": g.OutputDigest,
	} {
		if !digestPattern.MatchString(value) {
			return fmt.Errorf("generation %s is not a sha256 digest", name)
		}
	}
	return nil
}

func candidateRelativePath(value string) (string, error) {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	if value == "" || strings.HasPrefix(value, "/") || filepath.IsAbs(value) {
		return "", fmt.Errorf("path %q must be relative", value)
	}
	for _, part := range strings.Split(value, "/") {
		if part == ".." {
			return "", fmt.Errorf("path %q must not contain ..", value)
		}
	}
	clean := path.Clean(value)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("path %q escapes the candidate", value)
	}
	return clean, nil
}

// verifyGenerationFiles checks prompt/context content when the candidate
// carries their relative paths. A digest without the content is still
// recorded, but it is not an independent verification of what the model saw.
func verifyGenerationFiles(dir string, g *GenerationProvenance) error {
	checks := []struct{ name, path, want string }{
		{"prompt", g.PromptPath, g.PromptDigest},
		{"context", g.ContextPath, g.ContextDigest},
	}
	for _, check := range checks {
		if check.path == "" {
			continue
		}
		relative, err := candidateRelativePath(check.path)
		if err != nil {
			return fmt.Errorf("%s: %w", check.name, err)
		}
		full := filepath.Join(dir, filepath.FromSlash(relative))
		info, err := os.Lstat(full)
		if err != nil {
			return fmt.Errorf("%s: %w", check.name, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s %s is a symbolic link", check.name, relative)
		}
		content, err := os.ReadFile(full)
		if err != nil {
			return fmt.Errorf("%s: %w", check.name, err)
		}
		if actual := digest(content); actual != check.want {
			return fmt.Errorf("%s digest mismatch: declared %s, actual %s", check.name, check.want, actual)
		}
	}
	return nil
}

func verifyLineage(ctx context.Context, dir string, lineage *Lineage, contractRaw, source []byte) error {
	if lineage.Depth != 1 {
		return fmt.Errorf("generator lineage depth %d is not supported; only depth 1 is allowed", lineage.Depth)
	}
	relative, err := candidateRelativePath(lineage.GeneratorSource)
	if err != nil {
		return err
	}
	full := filepath.Join(dir, filepath.FromSlash(relative))
	info, err := os.Lstat(full)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("generator source %s is a symbolic link", relative)
	}
	generatorSource, err := os.ReadFile(full)
	if err != nil {
		return err
	}
	if actual := digest(generatorSource); actual != lineage.GeneratorSourceDigest {
		return fmt.Errorf("generator source digest mismatch: declared %s, actual %s", lineage.GeneratorSourceDigest, actual)
	}
	generated, err := runMetaGenerator(ctx, generatorSource, contractRaw, 2*time.Minute)
	if err != nil {
		return err
	}
	if !bytes.Equal(generated, source) {
		return fmt.Errorf("candidate source does not match the recorded generator output")
	}
	return nil
}

func readJSON(path string, into any) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(bytes.Trim(raw[decoder.InputOffset():], " \t\r\n")) != 0 {
		return nil, fmt.Errorf("%s: trailing content after JSON document", path)
	}
	return raw, nil
}

func validateContract(contract Contract) error {
	if contract.Schema != ContractSchema {
		return fmt.Errorf("contract schema %q is not %q", contract.Schema, ContractSchema)
	}
	if strings.TrimSpace(contract.ID) == "" || strings.TrimSpace(contract.Version) == "" {
		return fmt.Errorf("contract id and version are required")
	}
	if len(contract.Inputs) == 0 {
		return fmt.Errorf("contract inputs must not be empty")
	}
	for _, input := range contract.Inputs {
		if strings.TrimSpace(input.Attribute) == "" || strings.TrimSpace(input.Primitive) == "" {
			return fmt.Errorf("contract input attribute and primitive are required")
		}
	}
	if strings.TrimSpace(contract.Output.Primitive) == "" {
		return fmt.Errorf("contract output primitive is required")
	}
	if contract.Validation != nil {
		return validateValidationSpec(contract)
	}
	if contract.Projection != nil {
		switch contract.Projection.Kind {
		case "identity", "normalize":
			if len(contract.Projection.Fields) != 0 {
				return fmt.Errorf("a single-value projection must not declare fields")
			}
		case "record":
			if len(contract.Projection.Fields) == 0 {
				return fmt.Errorf("a record projection requires fields")
			}
			inputsByAttribute := map[string]InputSpec{}
			for _, input := range contract.Inputs {
				inputsByAttribute[input.Attribute] = input
			}
			seen := map[string]bool{}
			seenInputs := map[string]bool{}
			for _, field := range contract.Projection.Fields {
				if strings.TrimSpace(field.Name) == "" || strings.TrimSpace(field.Input) == "" ||
					strings.TrimSpace(field.Attribute) == "" || strings.TrimSpace(field.Primitive) == "" {
					return fmt.Errorf("record fields require name, input, attribute, and primitive")
				}
				if seen[field.Name] {
					return fmt.Errorf("record field %q is duplicated", field.Name)
				}
				seen[field.Name] = true
				// The runtime reads one map key per field, so two fields sharing
				// an input key would silently read the same value.
				if seenInputs[field.Input] {
					return fmt.Errorf("record field input %q is duplicated", field.Input)
				}
				seenInputs[field.Input] = true
				input, ok := inputsByAttribute[field.Attribute]
				if !ok {
					return fmt.Errorf("record field %q references undeclared contract input attribute %q", field.Name, field.Attribute)
				}
				if field.Primitive != input.Primitive {
					return fmt.Errorf("record field %q primitive %q does not match contract input %q primitive %q",
						field.Name, field.Primitive, field.Attribute, input.Primitive)
				}
				// The record template renders many fields as strings. Accepting a
				// many field with another primitive would pass validation and then
				// fail at runtime on the first element (#2585 PFC-06).
				if field.Many && field.Primitive != "std.text" && field.Primitive != "std.identifier" {
					return fmt.Errorf("record field %q: many is not supported for primitive %q in this Target profile",
						field.Name, field.Primitive)
				}
			}
		default:
			return fmt.Errorf("projection kind must be identity, normalize, or record")
		}
		if contract.Rounding != (Rounding{}) {
			return fmt.Errorf("projection contracts must not set rounding")
		}
		return nil
	}
	if contract.Rounding.Precision < 1 || contract.Rounding.Scale < 0 || contract.Rounding.Scale > contract.Rounding.Precision {
		return fmt.Errorf("contract rounding precision/scale is invalid")
	}
	if contract.Rounding.Mode != "half-up" && contract.Rounding.Mode != "half-even" {
		return fmt.Errorf("contract rounding mode must be half-up or half-even")
	}
	return nil
}

func typeIndex(world ir.World) map[string]semantic.Type {
	index := map[string]semantic.Type{}
	for _, ns := range world.Semantics {
		for _, typ := range ns.Types {
			index[string(typ.ID)] = typ
		}
	}
	return index
}

func primitiveOf(types map[string]semantic.Type, id string) (string, error) {
	visited := map[string]bool{}
	for {
		if visited[id] {
			return "", fmt.Errorf("cyclic type alias at %s", id)
		}
		visited[id] = true
		typ, ok := types[id]
		if !ok {
			return "", fmt.Errorf("unknown type %s", id)
		}
		switch typ.Kind {
		case semantic.TypePrimitive:
			return string(typ.ID), nil
		case semantic.TypeAlias:
			if typ.Underlying == "" {
				return "", fmt.Errorf("alias %s has no underlying type", id)
			}
			id = string(typ.Underlying)
		default:
			return "", fmt.Errorf("type %s is not a primitive or alias", id)
		}
	}
}

func findAttribute(world ir.World, id string) (semantic.Attribute, bool) {
	for _, ns := range world.Semantics {
		for _, data := range ns.Data {
			for _, attribute := range data.Attributes {
				if string(attribute.ID) == id {
					return attribute, true
				}
			}
		}
	}
	return semantic.Attribute{}, false
}

// CheckContract checks the generator contract and its bindings to an already loaded World.
// It does not select a generator or grant acceptance.
func CheckContract(contract Contract, world ir.World) error {
	if err := validateContract(contract); err != nil {
		return err
	}
	return validateAgainstWorkspace(contract, world)
}

func validateAgainstWorkspace(contract Contract, world ir.World) error {
	types := typeIndex(world)
	for _, input := range contract.Inputs {
		attribute, ok := findAttribute(world, input.Attribute)
		if !ok {
			return fmt.Errorf("accepted attribute %s was not found in the Workspace", input.Attribute)
		}
		primitive, err := primitiveOf(types, string(attribute.TypeRef))
		if err != nil {
			return fmt.Errorf("resolve %s: %w", input.Attribute, err)
		}
		if primitive != input.Primitive {
			return fmt.Errorf("%s resolves to %s, contract requires %s", input.Attribute, primitive, input.Primitive)
		}
	}
	if _, err := primitiveOf(types, contract.Output.Primitive); err != nil {
		return fmt.Errorf("output primitive %s: %w", contract.Output.Primitive, err)
	}
	if contract.Validation != nil {
		if err := validateValidationAgainstWorkspace(contract, world); err != nil {
			return err
		}
	}
	// #2585 PFC-08: validate the projection fields directly against the
	// Workspace, not only through the contract inputs. A field whose attribute
	// is absent or resolves to another primitive is a contract error even when
	// an unrelated input still resolves.
	if contract.Projection != nil && contract.Projection.Kind == "record" {
		for _, field := range contract.Projection.Fields {
			attribute, ok := findAttribute(world, field.Attribute)
			if !ok {
				return fmt.Errorf("projection field %q references attribute %s which was not found in the Workspace", field.Name, field.Attribute)
			}
			primitive, err := primitiveOf(types, string(attribute.TypeRef))
			if err != nil {
				return fmt.Errorf("resolve projection field %q attribute %s: %w", field.Name, field.Attribute, err)
			}
			if primitive != field.Primitive {
				return fmt.Errorf("projection field %q attribute %s resolves to %s, field requires %s",
					field.Name, field.Attribute, primitive, field.Primitive)
			}
		}
	}
	return nil
}

func validateFixture(fixture Fixture, contract Contract) error {
	if fixture.Schema != FixtureSchema {
		return fmt.Errorf("fixture schema %q is not %q", fixture.Schema, FixtureSchema)
	}
	if fixture.ContractID != contract.ID || fixture.ContractVersion != contract.Version {
		return fmt.Errorf("fixture targets %s/%s, contract is %s/%s",
			fixture.ContractID, fixture.ContractVersion, contract.ID, contract.Version)
	}
	if len(fixture.Cases) == 0 {
		return fmt.Errorf("fixture has no cases")
	}
	seen := map[string]bool{}
	for _, tc := range fixture.Cases {
		if tc.ID == "" {
			return fmt.Errorf("fixture case id is required")
		}
		if seen[tc.ID] {
			return fmt.Errorf("duplicate fixture case %s", tc.ID)
		}
		seen[tc.ID] = true
	}
	return nil
}

// Select loads one accepted Workspace, one reference contract, one fixed
// fixture, and every candidate directory under candidatesDir.
func Select(ctx context.Context, workspaceDir, contractPath, fixturePath, candidatesDir string) (Receipt, error) {
	return selectWithRegistry(ctx, workspaceDir, contractPath, fixturePath, candidatesDir, "")
}

// SelectWithRegistry additionally requires every candidate to be the active
// registered version for its id. A registry constrains selection; it does not
// grant authority.
func SelectWithRegistry(ctx context.Context, workspaceDir, contractPath, fixturePath, candidatesDir, registryPath string) (Receipt, error) {
	return selectWithRegistry(ctx, workspaceDir, contractPath, fixturePath, candidatesDir, registryPath)
}

// SelectForTarget restricts evaluation to the listed generator ids. Candidates
// outside the list are reported as rejected, so a profile cannot silently fall
// back to another generator.
func SelectForTarget(ctx context.Context, workspaceDir, contractPath, fixturePath, candidatesDir, registryPath string, allowedIDs []string) (Receipt, error) {
	return selectWithRegistryAndFilter(ctx, workspaceDir, contractPath, fixturePath, candidatesDir, registryPath, allowedIDs, ExecutionOptions{})
}

// SelectForTargetWithExecution applies a wrapper to every candidate fixture
// process. Lineage execution is rejected because it has a separate runner.
func SelectForTargetWithExecution(ctx context.Context, workspaceDir, contractPath, fixturePath, candidatesDir, registryPath string, allowedIDs []string, execution ExecutionOptions) (Receipt, error) {
	return selectWithRegistryAndFilter(ctx, workspaceDir, contractPath, fixturePath, candidatesDir, registryPath, allowedIDs, execution)
}

func selectWithRegistry(ctx context.Context, workspaceDir, contractPath, fixturePath, candidatesDir, registryPath string) (Receipt, error) {
	return selectWithRegistryAndFilter(ctx, workspaceDir, contractPath, fixturePath, candidatesDir, registryPath, nil, ExecutionOptions{})
}

func selectWithRegistryAndFilter(ctx context.Context, workspaceDir, contractPath, fixturePath, candidatesDir, registryPath string, allowedIDs []string, execution ExecutionOptions) (Receipt, error) {
	loaded, err := workspace.Load(workspaceDir)
	if err != nil {
		return Receipt{}, fmt.Errorf("load Workspace: %w", err)
	}
	index, err := workspace.BuildSourceIndex(workspaceDir, loaded)
	if err != nil {
		return Receipt{}, fmt.Errorf("build Source Index: %w", err)
	}
	var contract Contract
	contractRaw, err := readJSON(contractPath, &contract)
	if err != nil {
		return Receipt{}, err
	}
	if err := validateContract(contract); err != nil {
		return Receipt{}, err
	}
	if err := validateAgainstWorkspace(contract, loaded.World); err != nil {
		return Receipt{}, err
	}
	selection := selectionContract{path: contractPath, contract: contract, raw: contractRaw, digest: digest(contractRaw)}
	if contract.Validation != nil {
		selection.validation, _ = findValidation(loaded.World, contract.Validation.ID)
		selection.validationInput = contract.Validation.Input
	}
	var registry *Registry
	if registryPath != "" {
		loadedRegistry, err := loadRegistryForContract(registryPath, selection.path, selection.contract, selection.digest)
		if err != nil {
			return Receipt{}, err
		}
		registry = &loadedRegistry
	}
	var fixture Fixture
	fixtureRaw, err := readJSON(fixturePath, &fixture)
	if err != nil {
		return Receipt{}, err
	}
	if err := validateFixture(fixture, contract); err != nil {
		return Receipt{}, err
	}

	entries, err := os.ReadDir(candidatesDir)
	if err != nil {
		return Receipt{}, err
	}
	receipt := Receipt{
		Execution: execution,
		Schema:    ReceiptSchema, ContractID: contract.ID, ContractVersion: contract.Version,
		ContractStatus: contract.Status, WorkspaceRevision: sourceindex.ModelRevision(index),
		FixtureDigest: digest(fixtureRaw),
		SuiteVersion:  digest(append(append(append([]byte("v0\x00"), contractRaw...), 0), fixtureRaw...)),
		Qualified:     []string{}, Rejected: []string{},
		GrantsRuntimeAuthority: false, ProvesRealProvider: false,
		Notes: []string{
			"受理済みWorkspaceの属性・型と、参照用の複合契約を使った選抜です。",
			"候補のorigin・自己申告・build成功は、正しさや権限の根拠にしません。",
			"選抜は固定fixtureの範囲だけを示し、実Provider・実Target・本番を証明しません。",
		},
	}
	seen := map[string]bool{}
	allowed := map[string]bool{}
	for _, id := range allowedIDs {
		allowed[id] = true
	}
	var directories []string
	for _, entry := range entries {
		// A Transform writer stages next to its destination, which may be
		// inside this directory. Only the final directory enters selection.
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), transformStagingPrefix) {
			directories = append(directories, entry.Name())
		}
	}
	sort.Strings(directories)
	for _, name := range directories {
		candidate, err := evaluateCandidate(ctx, filepath.Join(candidatesDir, name), fixture, selection, registry, allowed, execution)
		if err != nil {
			return Receipt{}, err
		}
		if seen[candidate.ID] {
			return Receipt{}, fmt.Errorf("duplicate candidate id %q", candidate.ID)
		}
		seen[candidate.ID] = true
		receipt.Candidates = append(receipt.Candidates, candidate)
		if candidate.Passed {
			receipt.Qualified = append(receipt.Qualified, candidate.ID)
		} else {
			receipt.Rejected = append(receipt.Rejected, candidate.ID)
		}
	}
	receipt.Passed = len(receipt.Qualified) > 0
	return receipt, nil
}

type selectionContract struct {
	contract        Contract
	path            string
	digest          string
	raw             []byte
	validation      semantic.Validation
	validationInput string
}

func evaluateCandidate(ctx context.Context, dir string, fixture Fixture, selection selectionContract, registry *Registry, allowed map[string]bool, executionOptions ExecutionOptions) (CandidateReceipt, error) {
	var manifest CandidateManifest
	if _, err := readJSON(filepath.Join(dir, "candidate.json"), &manifest); err != nil {
		return CandidateReceipt{}, err
	}
	language := candidateLanguage(manifest)
	receipt := CandidateReceipt{
		ID: manifest.ID, Language: language, Origin: manifest.Origin, SourceDigest: manifest.SourceDigest,
		Generator: manifest.Generator, Generation: manifest.Generation, Lineage: manifest.Lineage,
	}
	reject := func(reason string) (CandidateReceipt, error) {
		receipt.Passed = false
		receipt.RejectReason = reason
		return receipt, nil
	}
	if manifest.Schema != CandidateSchema {
		return reject("candidate schema mismatch")
	}
	if manifest.ID == "" || manifest.Origin == "" || manifest.Source == "" || manifest.SourceDigest == "" {
		return reject("candidate identity is incomplete")
	}
	if language != LanguageGo && language != LanguagePython && language != LanguageJavaScript && language != LanguageJava && language != LanguageCSharp && language != LanguageWasm && language != LanguageWasi {
		return reject("unsupported candidate language: " + language)
	}
	expectedExtension := ".go"
	switch language {
	case LanguagePython:
		expectedExtension = ".py"
	case LanguageJavaScript:
		expectedExtension = ".js"
	case LanguageJava:
		expectedExtension = ".java"
	case LanguageCSharp:
		expectedExtension = ".cs"
	case LanguageWasm, LanguageWasi:
		expectedExtension = ".go"
	}
	if strings.ToLower(filepath.Ext(manifest.Source)) != expectedExtension {
		return reject("candidate source extension does not match language " + language)
	}
	if len(allowed) > 0 && !allowed[manifest.ID] {
		return reject("not selected by target profile")
	}
	var registeredGoSources []GoBuildSource
	if registry != nil {
		if versionEntry, ok := Entry(*registry, manifest.ID, candidateVersion(manifest)); ok {
			switch versionEntry.Status {
			case RegistryRevoked:
				return reject("registry: candidate version is revoked")
			case RegistrySuperseded:
				return reject("registry: candidate version is superseded")
			}
		}
		entry, err := ActiveEntry(*registry, manifest.ID)
		if err != nil {
			return reject("registry: " + err.Error())
		}
		if entry.Version != candidateVersion(manifest) {
			return reject("registry version mismatch: active " + entry.Version + ", candidate " + candidateVersion(manifest))
		}
		if entry.SourceDigest != manifest.SourceDigest {
			return reject("registry source digest mismatch")
		}
		if entry.Language != "" && entry.Language != language {
			return reject("registry language mismatch: active " + entry.Language + ", candidate " + language)
		}
		registeredGoSources = entry.GoSourceFiles
	}
	if manifest.Generator != nil {
		if manifest.Generator.ID == "" || manifest.Generator.Version == "" || manifest.Generator.Strategy == "" {
			return reject("generator provenance is incomplete")
		}
		if manifest.Generator.ContractDigest != selection.digest {
			return reject("generator contract digest mismatch")
		}
		if manifest.Generator.Language != "" && manifest.Generator.Language != language {
			return reject("generator language mismatch")
		}
	}
	if manifest.Origin == "generated-ai" && manifest.Generation == nil {
		return reject("generated-ai candidate has no generation provenance")
	}
	if manifest.Generation != nil {
		if err := validateGeneration(manifest.Generation); err != nil {
			return reject(err.Error())
		}
		if manifest.Generation.ContractDigest != selection.digest {
			return reject("generation contract digest mismatch")
		}
	}
	sourcePath, err := candidateSourcePath(dir, manifest.Source)
	if err != nil {
		return reject("candidate source is not contained: " + err.Error())
	}
	source, err := os.ReadFile(sourcePath)
	if err != nil {
		return reject("source is unreadable: " + err.Error())
	}
	actualDigest := digest(source)
	if actualDigest != manifest.SourceDigest {
		return reject("source digest mismatch: declared " + manifest.SourceDigest + ", actual " + actualDigest)
	}
	var goFiles []string
	if expectedExtension == ".go" {
		goFiles, err = goSourceFiles(dir)
		if err != nil {
			return reject("go source selection failed: " + err.Error())
		}
		declaredName := filepath.Clean(filepath.FromSlash(manifest.Source))
		bound := false
		for _, name := range goFiles {
			if name == declaredName {
				bound = true
				break
			}
		}
		if !bound {
			return reject("declared source " + manifest.Source + " is not among the files passed to go build: " + strings.Join(goFiles, ", "))
		}
	}
	if manifest.Generation != nil && manifest.Generation.OutputDigest != actualDigest {
		return reject("generation output digest does not match the candidate source")
	}
	if manifest.Origin == TransformOrigin {
		if err := verifyTransformEvaluation(dir, manifest, selection.validation, selection.validationInput, selection.digest, source); err != nil {
			return reject("transform verification failed: " + err.Error())
		}
	} else if manifest.Generation != nil {
		if err := verifyGenerationFiles(dir, manifest.Generation); err != nil {
			return reject("generation file verification failed: " + err.Error())
		}
	}
	if manifest.Lineage != nil {
		if len(executionOptions.CommandPrefix) > 0 {
			return reject("lineage execution is unsupported with a command wrapper")
		}
		if err := verifyLineage(ctx, dir, manifest.Lineage, selection.raw, source); err != nil {
			return reject("generator lineage verification failed: " + err.Error())
		}
	}
	if manifest.Generator != nil {
		declared := *manifest.Generator
		if declared.Language == "" {
			declared.Language = language
		}
		rendered, err := renderFixedCandidate(selection.contract, selection.digest, declared.Strategy, declared.Version)
		if err != nil {
			return reject("generator provenance cannot be reproduced: " + err.Error())
		}
		if !bytes.Equal(rendered.Source, source) {
			return reject("source does not match the declared generator and contract")
		}
		if rendered.Manifest.Generator == nil || *rendered.Manifest.Generator != declared {
			return reject("generator provenance does not match the current contract and template")
		}
	}
	// The bytes verified above are the only bytes of the declared source that
	// reach a build or an interpreter (#2595). The candidate directory is not
	// read again for it: a build runs from a selector-private staging directory
	// and a script runs from a selector-private execution snapshot.
	buildDir := dir
	var goInputs []GoBuildSource
	if expectedExtension == ".go" {
		staged, inputs, err := stageVerifiedGoSources(dir, manifest.Source, source, goFiles)
		if err != nil {
			return reject("verified source could not be staged for the build: " + err.Error())
		}
		defer os.RemoveAll(staged)
		if registeredGoSources != nil && !slices.Equal(registeredGoSources, inputs) {
			return reject("registry Go source files do not match the staged build inputs")
		}
		buildDir, goInputs = staged, inputs
	}
	var snapshotPath string
	var snapshot snapshotState
	var binaryPath, scriptPath, javaPath, javacPath, javaClassesDir, wasmPath, wasmExecPath, nodePath, wasiRunnerPath string
	var dotnetPath, csharpDllPath, csharpProjectDir string
	switch language {
	case LanguageGo:
		binaryDir, err := os.MkdirTemp("", "tei-generator-candidate-*")
		if err != nil {
			return CandidateReceipt{}, err
		}
		defer os.RemoveAll(binaryDir)
		binaryPath = candidateBinaryPath(filepath.Join(binaryDir, manifest.ID))
		toolchain := goRuntimeVersion()
		goos, goarch, cgo := goBuildEnvironment()
		goflags := os.Getenv("GOFLAGS")
		receipt.Runtime = &RuntimeEvidence{Language: LanguageGo, Command: buildCommand, Version: toolchain, Available: true}
		receipt.BuildEvidence = &BuildEvidence{
			Language: LanguageGo, Command: buildCommand, Toolchain: toolchain,
			GOOS: goos, GOARCH: goarch, CGOEnabled: cgo, GOFLAGS: goflags,
			SourceDigest:     manifest.SourceDigest,
			BuildInputDigest: withGoBuildSources(buildInputDigest(source, toolchain, goos, goarch, cgo, goflags), goInputs),
			GoSourceFiles:    goInputs,
			Reproducibility:  "not-tested",
		}
		buildCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		reproduced, err := buildCandidateTwice(buildCtx, buildDir, binaryPath)
		if err != nil {
			if errors.Is(err, errGoBuildDigestMismatch) {
				receipt.BuildEvidence.Reproducibility = "mismatch"
				return reject("build is not reproducible: " + err.Error())
			}
			return reject("build reproducibility check incomplete: " + err.Error())
		}
		receipt.BuildEvidence.ReproducedDigest = reproduced
		receipt.BuildEvidence.Reproducibility = "path-independent-twice"
		binary, err := os.ReadFile(binaryPath)
		if err != nil {
			return CandidateReceipt{}, err
		}
		receipt.BinaryDigest = digest(binary)
		receipt.BuildEvidence.BinaryDigest = receipt.BinaryDigest
	case LanguagePython, LanguageJavaScript:
		scriptPath, receipt.Runtime = ResolveScriptRuntime(language)
		if !receipt.Runtime.Available {
			return reject("runtime unavailable: " + language + " interpreter was not found")
		}
		snapshotDir, err := os.MkdirTemp("", "tei-script-snapshot-*")
		if err != nil {
			return CandidateReceipt{}, err
		}
		defer os.RemoveAll(snapshotDir)
		snapshotPath = filepath.Join(snapshotDir, filepath.Base(sourcePath))
		if err := os.WriteFile(snapshotPath, source, 0o600); err != nil {
			return CandidateReceipt{}, err
		}
		snapshot, err = readSnapshotState(snapshotPath)
		if err != nil {
			return CandidateReceipt{}, err
		}
		if snapshot.digest != actualDigest {
			return reject("execution snapshot does not match the verified source")
		}
	case LanguageJava:
		var version string
		var available bool
		javacPath, javaPath, version, available = findJava()
		command := "javac; java -cp <classes> Main"
		if javaPath != "" {
			command = "javac; " + javaPath + " -cp <classes> Main"
		}
		receipt.Runtime = &RuntimeEvidence{
			Language: LanguageJava, Command: command, Version: version, Available: available,
		}
		if !available {
			return reject("runtime unavailable: javac/java was not found")
		}
		javaClassesDir, err = os.MkdirTemp("", "tei-java-candidate-*")
		if err != nil {
			return CandidateReceipt{}, err
		}
		defer os.RemoveAll(javaClassesDir)
		// Compile the verified bytes, not a re-read of the candidate directory.
		javaBuildDir, javaInputs, err := stageVerifiedCompiledSources(dir, manifest.Source, source, ".java")
		if err != nil {
			return reject("verified java sources could not be staged for the build: " + err.Error())
		}
		defer os.RemoveAll(javaBuildDir)
		compileCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		reproduced, err := buildJavaTwice(compileCtx, javacPath, javaBuildDir, javaClassesDir)
		if err != nil {
			return reject("java compile is not reproducible: " + err.Error())
		}
		classBytes, err := os.ReadFile(filepath.Join(javaClassesDir, "Main.class"))
		if err != nil {
			return reject("compiled class is unreadable: " + err.Error())
		}
		receipt.BuildEvidence = &BuildEvidence{
			Language: LanguageJava, Command: "javac", Toolchain: version,
			SourceDigest: manifest.SourceDigest, BinaryDigest: digest(classBytes),
			ReproducedDigest: reproduced, BuildInputDigest: javaBuildInputDigest(source, version, javaInputs),
			Reproducibility: "path-independent-twice",
		}
		receipt.BinaryDigest = receipt.BuildEvidence.BinaryDigest
	case LanguageCSharp:
		var version string
		var available bool
		dotnetPath, version, available = findDotNet()
		receipt.Runtime = &RuntimeEvidence{
			Language: LanguageCSharp, Command: "csc -deterministic; dotnet exec <dll>", Version: version, Available: available,
		}
		if !available {
			return reject("runtime unavailable: dotnet was not found")
		}
		// The CLI being present is not the whole toolchain: the compile needs
		// the SDK's Roslyn and the reference pack too. Report those as a
		// runtime that is unavailable for this candidate rather than as a
		// build that is not reproducible, because the candidate was never
		// built.
		if _, err := locateCSharpToolchain(dotnetPath); err != nil {
			return reject("runtime unavailable: the dotnet SDK toolchain is incomplete: " + err.Error())
		}
		csharpProjectDir, err = os.MkdirTemp("", "tei-csharp-candidate-*")
		if err != nil {
			return CandidateReceipt{}, err
		}
		defer os.RemoveAll(csharpProjectDir)
		// Compile the verified bytes, not a re-read of the candidate directory.
		csharpBuildDir, csharpInputs, err := stageVerifiedCompiledSources(dir, manifest.Source, source, ".cs")
		if err != nil {
			return reject("verified csharp sources could not be staged for the build: " + err.Error())
		}
		defer os.RemoveAll(csharpBuildDir)
		buildCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
		defer cancel()
		csharpReproduced, csharpTfm, csharpRefPack, err := buildDotNetTwice(buildCtx, dotnetPath, csharpBuildDir, csharpProjectDir)
		if err != nil {
			return reject("csharp build is not reproducible: " + err.Error())
		}
		csharpDllPath = filepath.Join(csharpProjectDir, "Candidate.dll")
		assemblyBytes, err := os.ReadFile(csharpDllPath)
		if err != nil {
			return reject("compiled assembly is unreadable: " + err.Error())
		}
		receipt.BuildEvidence = &BuildEvidence{
			Language: LanguageCSharp, Command: "csc -deterministic", Toolchain: version,
			SourceDigest: manifest.SourceDigest, BinaryDigest: digest(assemblyBytes),
			ReproducedDigest: csharpReproduced, BuildInputDigest: csharpBuildInputDigest(source, version, csharpTfm, csharpRefPack, csharpInputs),
			Reproducibility: "path-independent-twice",
		}
		receipt.BinaryDigest = receipt.BuildEvidence.BinaryDigest
	case LanguageWasm:
		var version string
		var available bool
		nodePath, wasmExecPath, version, available = resolveWasmRuntime()
		receipt.Runtime = &RuntimeEvidence{
			Language: LanguageWasm, Command: "node wasm_exec_node.js <wasm>", Version: version, Available: available,
		}
		if !available {
			return reject("runtime unavailable: node or Go wasm_exec_node.js was not found")
		}
		wasmDir, err := os.MkdirTemp("", "tei-wasm-candidate-*")
		if err != nil {
			return CandidateReceipt{}, err
		}
		defer os.RemoveAll(wasmDir)
		wasmPath = filepath.Join(wasmDir, "candidate.wasm")
		buildCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		reproduced, err := buildWasmTwice(buildCtx, buildDir, wasmPath)
		if err != nil {
			return reject("wasm build is not reproducible: " + err.Error())
		}
		binary, err := os.ReadFile(wasmPath)
		if err != nil {
			return CandidateReceipt{}, err
		}
		toolchain := goRuntimeVersion()
		receipt.BuildEvidence = &BuildEvidence{
			Language: LanguageWasm, Command: "GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false",
			Toolchain: toolchain, GOOS: "js", GOARCH: "wasm", CGOEnabled: "0",
			SourceDigest: manifest.SourceDigest, BinaryDigest: digest(binary),
			ReproducedDigest: reproduced, BuildInputDigest: withGoBuildSources(wasmBuildInputDigest(source, toolchain), goInputs),
			GoSourceFiles:   goInputs,
			Reproducibility: "path-independent-twice",
		}
		receipt.BinaryDigest = receipt.BuildEvidence.BinaryDigest
	case LanguageWasi:
		var version string
		var available bool
		nodePath, version, available = resolveWasiRuntime()
		receipt.Runtime = &RuntimeEvidence{
			Language: LanguageWasi, Command: "node wasi_node.js <wasm>", Version: version, Available: available,
		}
		if !available {
			return reject("runtime unavailable: node was not found")
		}
		wasiDir, err := os.MkdirTemp("", "tei-wasi-candidate-*")
		if err != nil {
			return CandidateReceipt{}, err
		}
		defer os.RemoveAll(wasiDir)
		wasiRunnerPath = filepath.Join(wasiDir, "run.js")
		if err := os.WriteFile(wasiRunnerPath, wasiRunner, 0o644); err != nil {
			return CandidateReceipt{}, err
		}
		wasmPath = filepath.Join(wasiDir, "candidate.wasm")
		buildCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		reproduced, err := buildWasiTwice(buildCtx, buildDir, wasmPath)
		if err != nil {
			return reject("wasi build is not reproducible: " + err.Error())
		}
		binary, err := os.ReadFile(wasmPath)
		if err != nil {
			return CandidateReceipt{}, err
		}
		toolchain := goRuntimeVersion()
		receipt.BuildEvidence = &BuildEvidence{
			Language: LanguageWasi, Command: "GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false",
			Toolchain: toolchain, GOOS: "wasip1", GOARCH: "wasm", CGOEnabled: "0",
			SourceDigest: manifest.SourceDigest, BinaryDigest: digest(binary),
			ReproducedDigest: reproduced, BuildInputDigest: withGoBuildSources(wasiBuildInputDigest(source, toolchain), goInputs),
			GoSourceFiles:   goInputs,
			Reproducibility: "path-independent-twice",
		}
		receipt.BinaryDigest = receipt.BuildEvidence.BinaryDigest
	}

	for _, tc := range fixture.Cases {
		if language == LanguagePython || language == LanguageJavaScript {
			current, err := readSnapshotState(snapshotPath)
			if err != nil {
				return reject("source is unreadable during execution: " + err.Error())
			}
			if !current.same(snapshot) {
				receipt.Results = append(receipt.Results, CaseResult{CaseID: tc.ID, Passed: false})
				return reject("source changed during execution before case " + tc.ID)
			}
		}
		var got Result
		var execution *ExecutionEvidence
		var err error
		switch language {
		case LanguagePython, LanguageJavaScript:
			got, execution, err = runScriptCandidate(ctx, scriptPath, snapshotPath, tc.Input, executionOptions)
		case LanguageJava:
			got, execution, err = runProgram(ctx, javaPath, []string{"-cp", javaClassesDir, "Main"}, tc.Input, executionOptions)
		case LanguageCSharp:
			got, execution, err = runProgram(ctx, dotnetPath, []string{"exec", csharpDllPath}, tc.Input, executionOptions)
		case LanguageWasm:
			got, execution, err = runWasmProgram(ctx, nodePath, []string{wasmExecPath, wasmPath}, tc.Input, executionOptions)
		case LanguageWasi:
			got, execution, err = runWasmProgram(ctx, nodePath, []string{"--no-warnings", wasiRunnerPath, wasmPath}, tc.Input, executionOptions)
		default:
			got, execution, err = runCandidate(ctx, binaryPath, tc.Input, executionOptions)
		}
		if execution != nil && (language == LanguagePython || language == LanguageJavaScript) {
			execution.SourceDigest = actualDigest
		}
		result := CaseResult{CaseID: tc.ID, Want: tc.Want, Got: got, Execution: execution}
		if err != nil {
			result.Passed = false
			receipt.Results = append(receipt.Results, result)
			continue
		}
		result.Passed = reflect.DeepEqual(got, tc.Want)
		receipt.Results = append(receipt.Results, result)
		if language == LanguagePython || language == LanguageJavaScript {
			current, err := readSnapshotState(snapshotPath)
			if err != nil {
				return reject("source is unreadable after case " + tc.ID + ": " + err.Error())
			}
			if !current.same(snapshot) {
				return reject("source changed during execution after case " + tc.ID)
			}
		}
	}
	receipt.Passed = true
	for _, result := range receipt.Results {
		if !result.Passed {
			receipt.Passed = false
			if receipt.RejectReason == "" {
				receipt.RejectReason = "fixture mismatch: " + result.CaseID
			}
		}
	}
	return receipt, nil
}

func candidateLanguage(manifest CandidateManifest) string {
	if manifest.Language == "" {
		return LanguageGo
	}
	return manifest.Language
}

// candidateBinaryPath gives the built executable a platform-appropriate name.
// A Windows binary without .exe is not reliably executable through os/exec.
func candidateBinaryPath(path string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(path), ".exe") {
		return path + ".exe"
	}
	return path
}

const buildCommand = "go build -trimpath -buildvcs=false"

func buildCandidate(ctx context.Context, dir, binaryPath string) error {
	return buildCandidateForGoTarget(ctx, dir, binaryPath, nil)
}

func buildCandidateForGoTarget(ctx context.Context, dir, binaryPath string, env []string) error {
	files, err := goSourceFiles(dir)
	if err != nil {
		return err
	}
	return buildGoFiles(ctx, "go", env, dir, binaryPath, files)
}

func buildGoFiles(ctx context.Context, goCommand string, env []string, dir, binaryPath string, files []string) error {
	args := append([]string{"build", "-trimpath", "-buildvcs=false", "-o", binaryPath}, files...)
	build := exec.CommandContext(ctx, goCommand, args...)
	build.Dir = dir
	build.Env = env
	out, err := build.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}

func goSourceFiles(dir string) ([]string, error) {
	if _, err := os.Stat(filepath.Join(dir, "main.go")); err == nil {
		return []string{"main.go"}, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".go") {
			continue
		}
		files = append(files, entry.Name())
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no Go source files in %s", dir)
	}
	sort.Strings(files)
	return files, nil
}

var errGoBuildDigestMismatch = errors.New("Go build digest mismatch")

// buildCandidateTwice builds the same source twice with path-independent flags
// and returns the second digest. The second build uses a copy of the Go sources
// in a different directory, so a path-dependent build is rejected.
func buildCandidateTwice(ctx context.Context, dir, binaryPath string) (string, error) {
	return buildGoCandidateTwice(ctx, dir, binaryPath, buildCandidate)
}

func buildGoCandidateTwice(ctx context.Context, dir, binaryPath string, build func(context.Context, string, string) error) (string, error) {
	firstDir, err := os.MkdirTemp("", "tei-generator-repro-a-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(firstDir)
	secondDir, err := os.MkdirTemp("", "tei-generator-repro-b-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(secondDir)
	if err := copyGoSources(dir, firstDir); err != nil {
		return "", err
	}
	if err := copyGoSources(dir, secondDir); err != nil {
		return "", err
	}
	if err := build(ctx, firstDir, binaryPath); err != nil {
		return "", err
	}
	first, err := os.ReadFile(binaryPath)
	if err != nil {
		return "", err
	}
	secondPath := binaryPath + ".second"
	if err := build(ctx, secondDir, secondPath); err != nil {
		return "", err
	}
	second, err := os.ReadFile(secondPath)
	if err != nil {
		return "", err
	}
	firstDigest, secondDigest := digest(first), digest(second)
	if firstDigest != secondDigest {
		return secondDigest, fmt.Errorf("%w: path-dependent build: first %s, second %s", errGoBuildDigestMismatch, firstDigest, secondDigest)
	}
	return secondDigest, nil
}

func copyGoSources(srcDir, dstDir string) error {
	files, err := goSourceFiles(srcDir)
	if err != nil {
		return err
	}
	for _, name := range files {
		content, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dstDir, name), content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

var (
	goVersionOnce  sync.Once
	goVersionValue string
)

func goRuntimeVersion() string {
	goVersionOnce.Do(func() {
		out, err := exec.Command("go", "version").Output()
		if err == nil {
			goVersionValue = strings.TrimSpace(string(out))
		}
	})
	return goVersionValue
}

var (
	goEnvOnce   sync.Once
	goOSValue   string
	goArchValue string
	cgoValue    string
)

func goBuildEnvironment() (goos, goarch, cgoEnabled string) {
	goEnvOnce.Do(func() {
		out, err := exec.Command("go", "env", "GOOS", "GOARCH", "CGO_ENABLED").Output()
		if err != nil {
			return
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) > 0 {
			goOSValue = strings.TrimSpace(lines[0])
		}
		if len(lines) > 1 {
			goArchValue = strings.TrimSpace(lines[1])
		}
		if len(lines) > 2 {
			cgoValue = strings.TrimSpace(lines[2])
		}
	})
	return goOSValue, goArchValue, cgoValue
}

func buildInputDigest(source []byte, toolchain, goos, goarch, cgoEnabled, goflags string) string {
	return digest([]byte(strings.Join([]string{
		buildCommand, LanguageGo, digest(source), toolchain, goos, goarch, cgoEnabled, goflags,
	}, "\x00")))
}

// withGoBuildSources keeps the historical single-file digest. Multi-file
// builds add the ordered names and digests of the exact staged Go sources.
func withGoBuildSources(base string, files []GoBuildSource) string {
	if len(files) <= 1 {
		return base
	}
	fields := []string{"go-source-set/v1", base}
	for _, file := range files {
		fields = append(fields, file.Path, file.Digest)
	}
	return digest([]byte(strings.Join(fields, "\x00")))
}

func javaBuildInputDigest(source []byte, toolchain string, inputs []GoBuildSource) string {
	return digest([]byte(strings.Join([]string{
		"javac", LanguageJava, digest(source), toolchain, compiledInputsDigest(inputs),
	}, "\x00")))
}

func buildJavaTwice(ctx context.Context, javacPath, dir, classesDir string) (string, error) {
	firstDir, err := os.MkdirTemp("", "tei-java-repro-a-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(firstDir)
	secondDir, err := os.MkdirTemp("", "tei-java-repro-b-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(secondDir)
	if err := copyJavaSources(dir, firstDir); err != nil {
		return "", err
	}
	if err := copyJavaSources(dir, secondDir); err != nil {
		return "", err
	}
	if err := compileJavaCandidate(ctx, javacPath, firstDir, classesDir); err != nil {
		return "", err
	}
	secondClasses, err := os.MkdirTemp("", "tei-java-classes-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(secondClasses)
	if err := compileJavaCandidate(ctx, javacPath, secondDir, secondClasses); err != nil {
		return "", err
	}
	first, err := os.ReadFile(filepath.Join(classesDir, "Main.class"))
	if err != nil {
		return "", err
	}
	second, err := os.ReadFile(filepath.Join(secondClasses, "Main.class"))
	if err != nil {
		return "", err
	}
	firstDigest, secondDigest := digest(first), digest(second)
	if firstDigest != secondDigest {
		return secondDigest, fmt.Errorf("first %s, second %s", firstDigest, secondDigest)
	}
	return secondDigest, nil
}

func compileJavaCandidate(ctx context.Context, javacPath, dir, classesDir string) error {
	compile := exec.CommandContext(ctx, javacPath, "-d", classesDir, "Main.java")
	compile.Dir = dir
	if out, err := compile.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

func copyJavaSources(srcDir, dstDir string) error {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	copied := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".java") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(srcDir, entry.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dstDir, entry.Name()), content, 0o644); err != nil {
			return err
		}
		copied++
	}
	if copied == 0 {
		return fmt.Errorf("no Java sources in %s", srcDir)
	}
	return nil
}

// csharpRuntimeConfig is the host configuration the build writes beside the
// compiled assembly. The compiler itself produces no host config; `dotnet exec`
// reads this one to pick the installed runtime. The framework version is the
// reference pack's own version, so the run uses the same runtime generation
// the compile checked its references against.
const csharpRuntimeConfig = `{
  "runtimeOptions": {
    "tfm": "%s",
    "framework": {
      "name": "Microsoft.NETCore.App",
      "version": "%s"
    }
  }
}
`

// csharpToolchain is everything the compile needs from the installed SDK: the
// Roslyn compiler, the reference assemblies, and the runtime generation those
// references describe.
type csharpToolchain struct {
	cscPath        string
	referenceDir   string
	refPackVersion string
	tfm            string
}

// dotnetInstallRoot resolves the installation root the CLI belongs to.
//
// Linux packages commonly install /usr/bin/dotnet as a symlink into the real
// installation, so filepath.Dir on the resolved path is the root the SDK and
// the packs live under. Windows installs the real file at the root already,
// where resolving changes nothing.
func dotnetInstallRoot(dotnetPath string) string {
	if resolved, err := filepath.EvalSymlinks(dotnetPath); err == nil {
		return filepath.Dir(resolved)
	}
	return filepath.Dir(dotnetPath)
}

// locateCSharpToolchain resolves the toolchain from the dotnet installation.
// Every part is a fact of the installation, not a guess: the compiler ships
// inside an SDK directory, and the reference assemblies ship as the
// Microsoft.NETCore.App.Ref pack under the same root.
//
// The SDK directory and the reference pack are chosen by what exists on disk,
// not by `dotnet --version`. A machine can carry several SDKs beside one CLI
// (a Linux package does), and the CLI's own version need not name the
// directory holding the compiler. A missing part is an error, not a fallback —
// building against a different runtime generation than the references would
// make the digest evidence mean something else.
func locateCSharpToolchain(dotnetPath string) (csharpToolchain, error) {
	root := dotnetInstallRoot(dotnetPath)

	sdkEntries, err := os.ReadDir(filepath.Join(root, "sdk"))
	if err != nil {
		return csharpToolchain{}, fmt.Errorf("the SDK directory under %s is unreadable: %w", root, err)
	}
	var cscPath string
	for _, entry := range sdkEntries {
		if !entry.IsDir() {
			continue
		}
		candidate := filepath.Join(root, "sdk", entry.Name(), "Roslyn", "bincore", "csc.dll")
		if _, err := os.Stat(candidate); err != nil {
			continue
		}
		// Keep the highest SDK name that actually ships the compiler; the
		// names sort by version for the layouts dotnet uses.
		if cscPath == "" || entry.Name() > cscPath {
			cscPath = candidate
		}
	}
	if cscPath == "" {
		return csharpToolchain{}, fmt.Errorf("no SDK under %s ships the Roslyn compiler (sdk/*/Roslyn/bincore/csc.dll)", root)
	}

	packs := filepath.Join(root, "packs", "Microsoft.NETCore.App.Ref")
	packEntries, err := os.ReadDir(packs)
	if err != nil {
		return csharpToolchain{}, fmt.Errorf("the reference pack directory %s is unreadable: %w", packs, err)
	}
	var packVersion string
	for _, entry := range packEntries {
		if !entry.IsDir() {
			continue
		}
		if packVersion == "" || entry.Name() > packVersion {
			packVersion = entry.Name()
		}
	}
	if packVersion == "" {
		return csharpToolchain{}, fmt.Errorf("no Microsoft.NETCore.App.Ref pack is installed under %s", packs)
	}
	tfm, err := csharpTargetFramework(packVersion)
	if err != nil {
		return csharpToolchain{}, fmt.Errorf("the reference pack %s has no readable target framework: %w", packVersion, err)
	}
	referenceDir := filepath.Join(packs, packVersion, "ref", tfm)
	if _, err := os.Stat(referenceDir); err != nil {
		return csharpToolchain{}, fmt.Errorf("the reference pack %s does not carry %s: %w", packVersion, tfm, err)
	}
	return csharpToolchain{cscPath: cscPath, referenceDir: referenceDir, refPackVersion: packVersion, tfm: tfm}, nil
}

// buildDotNetTwice builds the candidate in two different directories with
// Roslyn's deterministic mode and compares the produced assemblies. The
// candidate's own source files are copied into each build directory, so the
// compiler sees the same inputs in both; if the two assemblies still differ,
// the candidate is not reproducible and the selection rejects it with both
// digests. The assembly the fixture cases run is a third compile in the
// candidate's own directory, so the run keeps the artifacts it needs. The
// target framework and reference pack version ride back so the build evidence
// records exactly what the compile checked its references against.
func buildDotNetTwice(ctx context.Context, dotnetPath, sourceDir, projectRoot string) (string, string, string, error) {
	toolchain, err := locateCSharpToolchain(dotnetPath)
	if err != nil {
		return "", "", "", err
	}
	tfm := toolchain.tfm
	buildOne := func(projectDir string) (string, error) {
		if err := copyCSharpSources(sourceDir, projectDir); err != nil {
			return "", err
		}
		if err := compileCSharpCandidate(ctx, dotnetPath, toolchain, projectDir); err != nil {
			return "", err
		}
		return filepath.Join(projectDir, "Candidate.dll"), nil
	}
	firstDir, err := os.MkdirTemp("", "tei-csharp-repro-a-*")
	if err != nil {
		return "", "", "", err
	}
	defer os.RemoveAll(firstDir)
	secondDir, err := os.MkdirTemp("", "tei-csharp-repro-b-*")
	if err != nil {
		return "", "", "", err
	}
	defer os.RemoveAll(secondDir)
	firstPath, err := buildOne(firstDir)
	if err != nil {
		return "", "", "", err
	}
	secondPath, err := buildOne(secondDir)
	if err != nil {
		return "", "", "", err
	}
	first, err := os.ReadFile(firstPath)
	if err != nil {
		return "", "", "", err
	}
	second, err := os.ReadFile(secondPath)
	if err != nil {
		return "", "", "", err
	}
	firstDigest, secondDigest := digest(first), digest(second)
	if firstDigest != secondDigest {
		return secondDigest, "", "", fmt.Errorf("first %s, second %s", firstDigest, secondDigest)
	}
	// The assembly the fixture cases run is a third compile in the directory
	// the caller owns, so the run keeps the artifacts it needs.
	if err := copyCSharpSources(sourceDir, projectRoot); err != nil {
		return secondDigest, tfm, toolchain.refPackVersion, err
	}
	if err := compileCSharpCandidate(ctx, dotnetPath, toolchain, projectRoot); err != nil {
		return secondDigest, tfm, toolchain.refPackVersion, err
	}
	if err := os.WriteFile(filepath.Join(projectRoot, "Candidate.runtimeconfig.json"),
		[]byte(fmt.Sprintf(csharpRuntimeConfig, tfm, toolchain.refPackVersion)), 0o644); err != nil {
		return secondDigest, tfm, toolchain.refPackVersion, err
	}
	return secondDigest, tfm, toolchain.refPackVersion, nil
}

// csharpBuildInputDigest is the build's own input identity: the compiler
// command, the language, the source, the toolchain version, and the reference
// generation the compile resolved against. Two builds that share this digest
// compiled the same bytes against the same contract of the runtime.
func csharpBuildInputDigest(source []byte, toolchainVersion, tfm, refPackVersion string, inputs []GoBuildSource) string {
	return digest([]byte(strings.Join([]string{
		"csc -deterministic", LanguageCSharp, digest(source), toolchainVersion, tfm, refPackVersion, compiledInputsDigest(inputs),
	}, "\x00")))
}

// compileCSharpCandidate compiles the candidate sources with Roslyn's own
// command line: -deterministic for the byte identity the reproducibility check
// proves, -nostdlib+ with the SDK's reference assemblies so the compiled
// contract is the checked-in one, and -target:exe with a .dll output name —
// the same shape `dotnet build` produces, which `dotnet exec` runs through the
// runtime config written beside it.
func compileCSharpCandidate(ctx context.Context, dotnetPath string, toolchain csharpToolchain, projectDir string) error {
	refs, err := filepath.Glob(filepath.Join(toolchain.referenceDir, "*.dll"))
	if err != nil || len(refs) == 0 {
		return fmt.Errorf("no reference assemblies in %s", toolchain.referenceDir)
	}
	args := []string{
		"exec", toolchain.cscPath,
		"-nologo", "-target:exe", "-out:Candidate.dll", "-deterministic",
		"-nostdlib+", "-noconfig", "-langversion:latest",
		"-define:TRACE", "-warn:1",
	}
	for _, ref := range refs {
		args = append(args, "-r:"+ref)
	}
	entries, err := os.ReadDir(projectDir)
	if err != nil {
		return err
	}
	sources := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".cs") {
			continue
		}
		args = append(args, entry.Name())
		sources++
	}
	if sources == 0 {
		return fmt.Errorf("no C# sources in %s", projectDir)
	}
	compile := exec.CommandContext(ctx, dotnetPath, args...)
	compile.Dir = projectDir
	if out, err := compile.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

// buildDotNetTwice builds the candidate in two different directories with
// Roslyn's deterministic mode and compares the produced assemblies. The
// candidate's own source files are copied into each build directory, so the
// compiler sees the same inputs in both; if the two assemblies still differ,
// the candidate is not reproducible and the selection rejects it with both
// digests. The assembly the fixture cases run is a third build in the
// candidate's own directory, so the run keeps the artifacts it needs.
// findDotNet locates the dotnet CLI and reports its version. The C# candidate
// runs through `dotnet build` and `dotnet exec`, both of which ride the same
// CLI, so one lookup covers the build and the run.
func findDotNet() (dotnetPath, version string, available bool) {
	dotnet, err := exec.LookPath("dotnet")
	if err != nil {
		return "", "", false
	}
	out, err := exec.Command(dotnet, "--version").CombinedOutput()
	if err != nil {
		return dotnet, "", false
	}
	return dotnet, strings.TrimSpace(string(out)), true
}

// csharpTargetFramework maps the CLI's version onto the target framework
// moniker the build uses. A version the mapping cannot read is an error, not a
// guess: building against the wrong TFM would fail later with a worse message.
func csharpTargetFramework(version string) (string, error) {
	major := strings.SplitN(version, ".", 2)[0]
	if major == "" {
		return "", fmt.Errorf("dotnet version %q has no major component", version)
	}
	for _, ch := range major {
		if ch < '0' || ch > '9' {
			return "", fmt.Errorf("dotnet version %q has a non-numeric major component", version)
		}
	}
	return "net" + major + ".0", nil
}

// buildDotNetTwice builds the candidate in two different directories and
// compares the produced assemblies. Roslyn's deterministic mode normalizes the
// paths that would otherwise leak the build directory into the bytes; if the
// two assemblies still differ, the candidate is not reproducible and the
// selection rejects it with both digests. The candidate's own source files are
// copied into each build directory, so the compiler sees the same inputs in
// both; the digests are only comparable when the inputs match.

func copyCSharpSources(srcDir, dstDir string) error {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	copied := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".cs") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(srcDir, entry.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dstDir, entry.Name()), content, 0o644); err != nil {
			return err
		}
		copied++
	}
	if copied == 0 {
		return fmt.Errorf("no C# sources in %s", srcDir)
	}
	return nil
}

func wasmBuildInputDigest(source []byte, toolchain string) string {
	return digest([]byte(strings.Join([]string{
		"GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false", LanguageWasm, digest(source), toolchain,
	}, "\x00")))
}

func buildWasmTwice(ctx context.Context, dir, wasmPath string) (string, error) {
	firstDir, err := os.MkdirTemp("", "tei-wasm-repro-a-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(firstDir)
	secondDir, err := os.MkdirTemp("", "tei-wasm-repro-b-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(secondDir)
	if err := copyGoSources(dir, firstDir); err != nil {
		return "", err
	}
	if err := copyGoSources(dir, secondDir); err != nil {
		return "", err
	}
	if err := buildWasmCandidate(ctx, firstDir, wasmPath); err != nil {
		return "", err
	}
	first, err := os.ReadFile(wasmPath)
	if err != nil {
		return "", err
	}
	secondPath := wasmPath + ".second"
	if err := buildWasmCandidate(ctx, secondDir, secondPath); err != nil {
		return "", err
	}
	second, err := os.ReadFile(secondPath)
	if err != nil {
		return "", err
	}
	firstDigest, secondDigest := digest(first), digest(second)
	if firstDigest != secondDigest {
		return secondDigest, fmt.Errorf("first %s, second %s", firstDigest, secondDigest)
	}
	return secondDigest, nil
}

func buildWasmCandidate(ctx context.Context, dir, outputPath string) error {
	env := append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	return buildCandidateForGoTarget(ctx, dir, outputPath, env)
}

func resolveWasmRuntime() (nodePath, wasmExecPath, version string, available bool) {
	node, err := exec.LookPath("node")
	if err != nil {
		return "", "", "", false
	}
	out, err := exec.Command(node, "--version").CombinedOutput()
	if err != nil {
		return "", "", "", false
	}
	gorootOut, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return "", "", "", false
	}
	wasmExec := filepath.Join(strings.TrimSpace(string(gorootOut)), "lib", "wasm", "wasm_exec_node.js")
	if _, err := os.Stat(wasmExec); err != nil {
		return "", "", "", false
	}
	return node, wasmExec, strings.TrimSpace(string(out)), true
}

func wasiBuildInputDigest(source []byte, toolchain string) string {
	return digest([]byte(strings.Join([]string{
		"GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false", LanguageWasi, digest(source), toolchain,
	}, "\x00")))
}

func buildWasiTwice(ctx context.Context, dir, wasmPath string) (string, error) {
	firstDir, err := os.MkdirTemp("", "tei-wasi-repro-a-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(firstDir)
	secondDir, err := os.MkdirTemp("", "tei-wasi-repro-b-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(secondDir)
	if err := copyGoSources(dir, firstDir); err != nil {
		return "", err
	}
	if err := copyGoSources(dir, secondDir); err != nil {
		return "", err
	}
	if err := buildWasiCandidate(ctx, firstDir, wasmPath); err != nil {
		return "", err
	}
	first, err := os.ReadFile(wasmPath)
	if err != nil {
		return "", err
	}
	secondPath := wasmPath + ".second"
	if err := buildWasiCandidate(ctx, secondDir, secondPath); err != nil {
		return "", err
	}
	second, err := os.ReadFile(secondPath)
	if err != nil {
		return "", err
	}
	firstDigest, secondDigest := digest(first), digest(second)
	if firstDigest != secondDigest {
		return secondDigest, fmt.Errorf("first %s, second %s", firstDigest, secondDigest)
	}
	return secondDigest, nil
}

func buildWasiCandidate(ctx context.Context, dir, outputPath string) error {
	env := append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
	return buildCandidateForGoTarget(ctx, dir, outputPath, env)
}

func resolveWasiRuntime() (nodePath, version string, available bool) {
	node, err := exec.LookPath("node")
	if err != nil {
		return "", "", false
	}
	out, err := exec.Command(node, "--version").CombinedOutput()
	if err != nil {
		return "", "", false
	}
	return node, strings.TrimSpace(string(out)), true
}

// ResolveWasiRuntime exposes the same Node discovery for target-profile probes.
func ResolveWasiRuntime() (nodePath, version string, available bool) {
	return resolveWasiRuntime()
}

// WasiRunnerSource returns the embedded Node WASI preview1 runner.
func WasiRunnerSource() []byte {
	return wasiRunner
}

// ResolveScriptRuntime uses the same interpreter discovery for selection and
// target-profile probes. Availability is evidence of a runnable interpreter,
// not permission to execute a candidate or a limit on its resource use.
func ResolveScriptRuntime(language string) (string, *RuntimeEvidence) {
	var executable, version string
	var available bool
	command := ""
	switch language {
	case LanguagePython:
		executable, version, available = findPython()
		command = "python <source>"
	case LanguageJavaScript:
		executable, version, available = findJavaScript()
		command = "node <source>"
	}
	if executable != "" {
		command = executable + " <source>"
	}
	return executable, &RuntimeEvidence{Language: language, Command: command, Version: version, Available: available}
}

func findPython() (path, version string, available bool) {
	for _, name := range []string{"python3", "python"} {
		found, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		// Windows may provide a python3.exe app-execution alias that is not a
		// working interpreter. Only accept a command that can report its version.
		out, err := exec.Command(found, "--version").CombinedOutput()
		if err != nil {
			continue
		}
		return found, strings.TrimSpace(string(out)), true
	}
	return "", "", false
}

func findJavaScript() (path, version string, available bool) {
	found, err := exec.LookPath("node")
	if err != nil {
		return "", "", false
	}
	out, err := exec.Command(found, "--version").CombinedOutput()
	if err != nil {
		return "", "", false
	}
	return found, strings.TrimSpace(string(out)), true
}

func findJava() (javacPath, javaPath, version string, available bool) {
	javac, err := exec.LookPath("javac")
	if err != nil {
		return "", "", "", false
	}
	java, err := exec.LookPath("java")
	if err != nil {
		return "", "", "", false
	}
	out, err := exec.Command(javac, "-version").CombinedOutput()
	if err != nil {
		return "", "", "", false
	}
	return javac, java, strings.TrimSpace(string(out)), true
}

// candidateSourcePath resolves the declared manifest source inside the
// candidate directory. It refuses an absolute path, a path with "..", and a
// symlink whose resolved target is outside the directory. The declaration is
// never allowed to read a file beside the candidate.
func candidateSourcePath(dir, declared string) (string, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	relative := filepath.FromSlash(declared)
	if filepath.IsAbs(relative) {
		return "", fmt.Errorf("source %q is absolute", declared)
	}
	cleaned := filepath.Clean(relative)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("source %q escapes the candidate directory", declared)
	}
	path := filepath.Join(root, cleaned)
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	resolvedPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	relativeToRoot, err := filepath.Rel(resolvedRoot, resolvedPath)
	if err != nil {
		return "", err
	}
	if relativeToRoot == ".." || strings.HasPrefix(relativeToRoot, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("source %q resolves outside the candidate directory", declared)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("source %q is not a regular file", declared)
	}
	return path, nil
}

// stageVerifiedGoSources copies the already selected Go source paths into a
// private directory and records the bytes written there. The declared source
// is staged from the bytes checked against the candidate manifest.
func stageVerifiedGoSources(dir, declared string, verified []byte, files []string) (string, []GoBuildSource, error) {
	staged, err := os.MkdirTemp("", "tei-generator-verified-*")
	if err != nil {
		return "", nil, err
	}
	name := filepath.Clean(filepath.FromSlash(declared))
	inputs := make([]GoBuildSource, 0, len(files))
	for _, file := range files {
		content := verified
		if file != name {
			content, err = readGoBuildSource(dir, file)
			if err != nil {
				os.RemoveAll(staged)
				return "", nil, err
			}
		}
		if err := os.WriteFile(filepath.Join(staged, file), content, 0o644); err != nil {
			os.RemoveAll(staged)
			return "", nil, err
		}
		inputs = append(inputs, GoBuildSource{Path: file, Digest: digest(content)})
	}
	return staged, inputs, nil
}

func readGoBuildSource(dir, file string) ([]byte, error) {
	path, err := candidateSourcePath(dir, file)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// stageVerifiedCompiledSources stages the compiled targets' sources the same
// way Go's staging does: the declared source comes from the bytes checked
// against the candidate manifest, and the remaining files of the same
// extension are copied from the candidate directory with their digests
// recorded. The compile then reads only this directory, so a write to the
// candidate directory between verification and build cannot reach the
// compiler (design section 12.5 rule 3: "a case whose Source changes during
// execution is refused").
//
// Java and C# both compile every *.java / *.cs file in the build directory,
// so the auxiliary files matter: omitting them would make the staging change
// the candidate's meaning, and copying them without a digest would make the
// build evidence claim less than it proves.
func stageVerifiedCompiledSources(dir, declared string, verified []byte, extension string) (string, []GoBuildSource, error) {
	staged, err := os.MkdirTemp("", "tei-generator-verified-*")
	if err != nil {
		return "", nil, err
	}
	name := filepath.Clean(filepath.FromSlash(declared))
	entries, err := os.ReadDir(dir)
	if err != nil {
		os.RemoveAll(staged)
		return "", nil, err
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), extension) {
			continue
		}
		files = append(files, entry.Name())
	}
	if len(files) == 0 {
		os.RemoveAll(staged)
		return "", nil, fmt.Errorf("no %s sources in %s", extension, dir)
	}
	declaredStaged := false
	inputs := make([]GoBuildSource, 0, len(files)+1)
	for _, file := range files {
		content := verified
		if file != name {
			path, err := candidateSourcePath(dir, file)
			if err != nil {
				os.RemoveAll(staged)
				return "", nil, err
			}
			content, err = os.ReadFile(path)
			if err != nil {
				os.RemoveAll(staged)
				return "", nil, err
			}
		} else {
			declaredStaged = true
		}
		if err := os.WriteFile(filepath.Join(staged, file), content, 0o644); err != nil {
			os.RemoveAll(staged)
			return "", nil, err
		}
		inputs = append(inputs, GoBuildSource{Path: file, Digest: digest(content)})
	}
	if !declaredStaged {
		// The declared source was not among the files the compiler would read.
		// Staging a build that never sees the declared source would report
		// evidence for a different candidate.
		os.RemoveAll(staged)
		return "", nil, fmt.Errorf("declared source %q is not among the %s sources in %s", declared, extension, dir)
	}
	return staged, inputs, nil
}

// compiledInputsDigest folds the staged source digests into the build input
// identity, so two builds that share this digest compiled the same files.
func compiledInputsDigest(inputs []GoBuildSource) string {
	fields := make([]string, 0, len(inputs))
	for _, input := range inputs {
		fields = append(fields, input.Path, input.Digest)
	}
	return digest([]byte(strings.Join(fields, "\x00")))
}

// snapshotState is what the selector can observe about the execution snapshot
// of a script without help from the operating system: its bytes and the
// identity, size and modification time of the file. A rewrite that restores
// the bytes (D1 -> D2 -> D1) leaves the digest unchanged but not the
// modification time, and a replaced file is a different file.
//
// This is detection, not isolation. A process with the same OS privileges that
// also restores the modification time is not detected, and nothing here
// observes the bytes the interpreter actually read, the modules it imported or
// its environment. Those belong to OS isolation (#2515), not to this check.
type snapshotState struct {
	digest string
	info   os.FileInfo
}

func readSnapshotState(path string) (snapshotState, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return snapshotState{}, err
	}
	if !before.Mode().IsRegular() {
		return snapshotState{}, fmt.Errorf("execution snapshot is not a regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return snapshotState{}, err
	}
	return snapshotState{digest: digest(raw), info: before}, nil
}

func (s snapshotState) same(other snapshotState) bool {
	return s.digest == other.digest &&
		os.SameFile(s.info, other.info) &&
		s.info.Size() == other.info.Size() &&
		s.info.ModTime().Equal(other.info.ModTime())
}

func runScriptCandidate(ctx context.Context, interpreter, sourcePath string, input json.RawMessage, options ExecutionOptions) (Result, *ExecutionEvidence, error) {
	absolute, err := filepath.Abs(sourcePath)
	if err != nil {
		return Result{}, nil, err
	}
	return runProgram(ctx, interpreter, []string{absolute}, input, options)
}

func runCandidate(ctx context.Context, binary string, input json.RawMessage, options ExecutionOptions) (Result, *ExecutionEvidence, error) {
	return runProgram(ctx, binary, nil, input, options)
}

// minimalWasmEnvironment returns the variables a wasm runtime needs on this
// host and nothing else. Everything else is dropped on purpose: the Go wasm
// runtime copies the environment into the instance, and a CI runner's block
// overflows that buffer (#3971).
func minimalWasmEnvironment() []string {
	names := []string{"SystemRoot", "TEMP", "TMP", "HOME", "PATH"}
	env := make([]string, 0, len(names))
	for _, name := range names {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}

// runWasmProgram runs a wasm candidate with a minimal environment. The Go wasm
// runtime copies the whole environment into the instance, and on a Windows
// runner the inherited block overflows that buffer ("total length of command
// line and environment variables exceeds limit"), which makes every case look
// like an empty result (#3971). A candidate is hermetic, so it gets the few
// variables the platform needs rather than the host's settings.
func runWasmProgram(ctx context.Context, name string, args []string, input json.RawMessage, options ExecutionOptions) (Result, *ExecutionEvidence, error) {
	result, evidence, err := runProgram(ctx, name, args, input, options.withMinimalEnvironment())
	return result, evidence, err
}
func runProgram(ctx context.Context, name string, args []string, input json.RawMessage, options ExecutionOptions) (Result, *ExecutionEvidence, error) {
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := options.Command(runCtx, name, args...)
	cmd.Stdin = bytes.NewReader(input)
	if options.MinimalEnvironment {
		cmd.Env = minimalWasmEnvironment()
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	started := time.Now()
	err := cmd.Run()
	elapsed := time.Since(started)
	evidence := &ExecutionEvidence{
		Measurement: MeasureProcess(cmd.ProcessState, elapsed),
		ExitCode:    0, StdoutDigest: digest(stdout.Bytes()), StderrDigest: digest(stderr.Bytes()),
	}
	// TEI_DEBUG_CANDIDATE_OUTPUT makes a run print what the candidate wrote.
	// It exists to explain a candidate that exits 0 and produces an empty
	// result, where the receipt only says that the fields were empty (#3971).
	if os.Getenv("TEI_DEBUG_CANDIDATE_OUTPUT") != "" {
		fmt.Fprintf(os.Stderr, "candidate %q %v: stdout=%q stderr=%q\n",
			name, args, truncateForLog(stdout.Bytes(), 2000), truncateForLog(stderr.Bytes(), 2000))
	}
	if err != nil {
		evidence.ExitCode = -1
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			evidence.ExitCode = exit.ExitCode()
		}
		if runCtx.Err() == context.DeadlineExceeded {
			evidence.TimedOut = true
		}
		return Result{}, evidence, fmt.Errorf("candidate exited %d: %s", evidence.ExitCode, stderr.String())
	}
	// TEI_DEBUG_CANDIDATE_OUTPUT makes a run print what the candidate wrote.
	// It exists to explain a candidate that exits 0 and produces an empty
	// result, where the receipt only says that the fields were empty (#3971).
	if os.Getenv("TEI_DEBUG_CANDIDATE_OUTPUT") != "" {
		fmt.Fprintf(os.Stderr, "candidate %q %v: stdout=%q stderr=%q\n",
			name, args, truncateForLog(stdout.Bytes(), 2000), truncateForLog(stderr.Bytes(), 2000))
	}
	var result Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return Result{}, evidence, fmt.Errorf("candidate output is not a result: %w: %q", err, stdout.Bytes())
	}
	return result, evidence, nil
}

// truncateForLog keeps a diagnostic line readable without dropping the start of
// the output, which is where a decoder error usually shows itself.
func truncateForLog(raw []byte, limit int) string {
	if len(raw) <= limit {
		return string(raw)
	}
	return string(raw[:limit]) + "...(truncated)"
}
