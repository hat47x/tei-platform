package generatorselection

import (
	"embed"
	"encoding/json"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"tei/internal/ir"
)

//go:embed templates/*.tmpl
var templateFiles embed.FS

const GeneratorSchema = "tei.reference.generator-build/v0"

type GeneratorProvenance struct {
	ID             string `json:"id"`
	Version        string `json:"version"`
	Strategy       string `json:"strategy"`
	Language       string `json:"language,omitempty"`
	ContractDigest string `json:"contractDigest"`
	TemplateDigest string `json:"templateDigest"`
}

type Generated struct {
	Path         string
	SourceDigest string
	Manifest     CandidateManifest
}

type generatorTemplate struct {
	file     string
	id       string
	origin   string
	strategy string
	language string
	source   string
	// projection marks a generator whose contract requires a projection block
	// instead of a rounding block. Tests that exercise rounding skip these.
	projection bool
}

var generatorTemplates = map[string]generatorTemplate{
	"template":                         {file: "templates/template.go.tmpl", id: "line-amount-template", origin: "template", strategy: "template", language: LanguageGo, source: "main.go"},
	"alternative":                      {file: "templates/alternative.go.tmpl", id: "line-amount-alternative", origin: "handwritten", strategy: "alternative", language: LanguageGo, source: "main.go"},
	"dangerous":                        {file: "templates/dangerous.go.tmpl", id: "line-amount-dangerous", origin: "generated-ai", strategy: "dangerous", language: LanguageGo, source: "main.go"},
	"python-template":                  {file: "templates/template.py.tmpl", id: "line-amount-python-template", origin: "template", strategy: "python-template", language: LanguagePython, source: "main.py"},
	"javascript-template":              {file: "templates/template.js.tmpl", id: "line-amount-javascript-template", origin: "template", strategy: "javascript-template", language: LanguageJavaScript, source: "main.js"},
	"long-running-template":            {file: "templates/template-long-running.go.tmpl", id: "line-amount-long-running-template", origin: "template", strategy: "long-running-template", language: LanguageGo, source: "main.go"},
	"java-template":                    {file: "templates/Main.java.tmpl", id: "line-amount-java-template", origin: "template", strategy: "java-template", language: LanguageJava, source: "Main.java"},
	"java-library-template":            {file: "templates/LineAmounts.java.tmpl", id: "line-amount-java-library-template", origin: "template", strategy: "java-library-template", language: LanguageJava, source: "LineAmounts.java"},
	"csharp-template":                  {file: "templates/LineAmounts.cs.tmpl", id: "line-amount-csharp-template", origin: "template", strategy: "csharp-template", language: LanguageCSharp, source: "Program.cs"},
	"csharp-long-running-template":     {file: "templates/Program-long-running.cs.tmpl", id: "line-amount-csharp-long-running-template", origin: "template", strategy: "csharp-long-running-template", language: LanguageCSharp, source: "Program.cs"},
	"python-long-running-template":     {file: "templates/template-long-running.py.tmpl", id: "line-amount-python-long-running-template", origin: "template", strategy: "python-long-running-template", language: LanguagePython, source: "main.py"},
	"javascript-long-running-template": {file: "templates/template-long-running.js.tmpl", id: "line-amount-javascript-long-running-template", origin: "template", strategy: "javascript-long-running-template", language: LanguageJavaScript, source: "main.js"},
	"wasm-template":                    {file: "templates/template.go.tmpl", id: "line-amount-wasm-template", origin: "template", strategy: "wasm-template", language: LanguageWasm, source: "main.go"},
	"java-long-running-template":       {file: "templates/Main-long-running.java.tmpl", id: "line-amount-java-long-running-template", origin: "template", strategy: "java-long-running-template", language: LanguageJava, source: "Main.java"},
	"wasm-long-running-template":       {file: "templates/template-long-running.go.tmpl", id: "line-amount-wasm-long-running-template", origin: "template", strategy: "wasm-long-running-template", language: LanguageWasm, source: "main.go"},
	"wasi-template":                    {file: "templates/template.go.tmpl", id: "line-amount-wasi-template", origin: "template", strategy: "wasi-template", language: LanguageWasi, source: "main.go"},
	"wasi-long-running-template":       {file: "templates/template-long-running.go.tmpl", id: "line-amount-wasi-long-running-template", origin: "template", strategy: "wasi-long-running-template", language: LanguageWasi, source: "main.go"},
	"text-template":                    {file: "templates/text-projection.go.tmpl", id: "text-projection-template", origin: "template", strategy: "text-template", language: LanguageGo, source: "main.go", projection: true},
	"text-record-template":             {file: "templates/text-record.go.tmpl", id: "text-record-projection-template", origin: "template", strategy: "text-record-template", language: LanguageGo, source: "main.go", projection: true},
}

type templateField struct {
	Name      string
	Input     string
	Many      bool
	Primitive string
	Optional  bool
}

type templateData struct {
	ContractID      string
	ContractVersion string
	ContractDigest  string
	GeneratorID     string
	Strategy        string
	Currency        string
	Precision       int
	Scale           int
	IntegerDigits   int
	ScalePow        int
	ProjectionKind  string
	Fields          []templateField
	PackageName     string
	ClassName       string
}

// renderCandidate reads a contract and renders one source and its provenance.
func renderCandidate(contractPath, strategy string) (renderedCandidate, error) {
	return renderCandidateVersion(contractPath, strategy, "1")
}

// renderCandidateVersion renders a candidate at an explicit generator version.
// The source is unchanged by the version; the manifest and provenance carry it.
func renderCandidateVersion(contractPath, strategy, version string) (renderedCandidate, error) {
	contractRaw, err := os.ReadFile(contractPath)
	if err != nil {
		return renderedCandidate{}, err
	}
	return renderCandidateBytes(contractRaw, strategy, version, nil)
}

// RenderForWorld reuses the fixed generator after resolving the reference
// contract's inputs against the caller's already-loaded World. It neither
// accepts the composite rule nor builds, selects, or executes the source.
func RenderForWorld(world ir.World, contractJSON []byte, strategy, version string) ([]byte, CandidateManifest, error) {
	candidate, err := renderCandidateBytes(contractJSON, strategy, version, &world)
	if err != nil {
		return nil, CandidateManifest{}, err
	}
	return candidate.Source, candidate.Manifest, nil
}

func renderCandidateBytes(contractRaw []byte, strategy, version string, world *ir.World) (renderedCandidate, error) {
	var contract Contract
	if err := json.Unmarshal(contractRaw, &contract); err != nil {
		return renderedCandidate{}, err
	}
	if err := validateContract(contract); err != nil {
		return renderedCandidate{}, err
	}
	if world != nil {
		if err := validateAgainstWorkspace(contract, *world); err != nil {
			return renderedCandidate{}, err
		}
	}
	return renderFixedCandidate(contract, digest(contractRaw), strategy, version)
}

// renderFixedCandidate uses the contract and digest already accepted by its caller.
func renderFixedCandidate(contract Contract, contractDigest, strategy, version string) (renderedCandidate, error) {
	tmpl, ok := generatorTemplates[strategy]
	if !ok {
		return renderedCandidate{}, fmt.Errorf("unknown generator strategy %q", strategy)
	}
	if strings.TrimSpace(version) == "" {
		return renderedCandidate{}, fmt.Errorf("generator version is required")
	}
	if contract.Projection != nil {
		expected := "text-template"
		if contract.Projection.Kind == "record" {
			expected = "text-record-template"
		}
		if strategy != expected {
			return renderedCandidate{}, fmt.Errorf("projection kind %q requires the %s strategy", contract.Projection.Kind, expected)
		}
	} else {
		if strategy == "text-template" || strategy == "text-record-template" {
			return renderedCandidate{}, fmt.Errorf("%s requires a projection contract", strategy)
		}
		if contract.Rounding.Mode != "half-up" {
			return renderedCandidate{}, fmt.Errorf("fixed generator strategy %q does not support rounding mode %q", strategy, contract.Rounding.Mode)
		}
	}

	templateRaw, err := templateFiles.ReadFile(tmpl.file)
	if err != nil {
		return renderedCandidate{}, err
	}
	parsed, err := template.New(tmpl.strategy).Parse(string(templateRaw))
	if err != nil {
		return renderedCandidate{}, err
	}
	integerDigits := contract.Rounding.Precision - contract.Rounding.Scale
	scalePow := 1
	for i := 0; i < contract.Rounding.Scale; i++ {
		scalePow *= 10
	}
	data := templateData{
		ContractID: contract.ID, ContractVersion: contract.Version,
		ContractDigest: contractDigest, GeneratorID: tmpl.id, Strategy: tmpl.strategy,
		Currency: "JPY", Precision: contract.Rounding.Precision, Scale: contract.Rounding.Scale,
		IntegerDigits: integerDigits, ScalePow: scalePow,
	}
	if tmpl.language == LanguageJava {
		data.PackageName = "tei.generated.lineamount"
		data.ClassName = "LineAmount"
		if tmpl.strategy == "java-library-template" {
			data.ClassName = "LineAmounts"
		}
	}
	if contract.Projection != nil {
		data.ProjectionKind = contract.Projection.Kind
		for _, field := range contract.Projection.Fields {
			data.Fields = append(data.Fields, templateField{Name: field.Name, Input: field.Input, Many: field.Many, Primitive: field.Primitive, Optional: field.Optional})
		}
	}
	var rendered strings.Builder
	if err := parsed.Execute(&rendered, data); err != nil {
		return renderedCandidate{}, err
	}
	formatted := []byte(rendered.String())
	if tmpl.language == LanguageGo || tmpl.language == LanguageWasm || tmpl.language == LanguageWasi {
		formatted, err = format.Source(formatted)
		if err != nil {
			return renderedCandidate{}, fmt.Errorf("generated source is not valid Go: %w", err)
		}
	}
	if tmpl.language == LanguageJava {
		formatted, err = withJavaFailureContract(data, formatted)
		if err != nil {
			return renderedCandidate{}, err
		}
	}
	if tmpl.language == LanguageCSharp {
		formatted, err = withCSharpFailureContract(data, formatted)
		if err != nil {
			return renderedCandidate{}, err
		}
	}
	manifest := CandidateManifest{
		Schema: CandidateSchema, ID: tmpl.strategy, Version: version, Origin: tmpl.origin,
		Language: tmpl.language, Source: tmpl.source, SourceDigest: digest(formatted),
		Generator: &GeneratorProvenance{
			ID: tmpl.id, Version: version, Strategy: tmpl.strategy, Language: tmpl.language,
			ContractDigest: data.ContractDigest, TemplateDigest: digest(templateRaw),
		},
	}
	return renderedCandidate{Source: formatted, Manifest: manifest}, nil
}

type renderedCandidate struct {
	Source   []byte
	Manifest CandidateManifest
}

// javaFailureContractFile is the shared TEI failure contract every Java target
// emits. It is the Java half of internal/failure: the same three axes and the
// same closed string sets, so a caller reading either side of the boundary
// branches on one set of names.
const javaFailureContractFile = "templates/TeiFailure.java.tmpl"

// withJavaFailureContract renders the shared contract and appends it to the
// candidate source, so every generated Java file declares TeiFailure beside the
// code that throws it.
//
// It is appended rather than prepended because a Java compilation unit allows
// import declarations only before the first type declaration. Prepending the
// contract would push the candidate's imports below a class declaration, which
// javac rejects with "class, interface, or enum expected" at the first import.
//
// The contract is package-private rather than public: a Java file may hold
// several top-level classes but only one public one, and the public name is the
// target's own entry point. A caller in the same package still catches
// TeiFailure directly, which is the only access a generated target needs.
func withJavaFailureContract(data templateData, candidate []byte) ([]byte, error) {
	raw, err := templateFiles.ReadFile(javaFailureContractFile)
	if err != nil {
		return nil, err
	}
	parsed, err := template.New("java-failure-contract").Parse(string(raw))
	if err != nil {
		return nil, err
	}
	var contract strings.Builder
	if err := parsed.Execute(&contract, data); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(candidate)+contract.Len()+1)
	out = append(out, candidate...)
	out = append(out, '\n')
	out = append(out, contract.String()...)
	return out, nil
}

// csharpFailureContractFile is the shared TEI failure contract every C# target
// emits. It is the C# half of internal/failure: the same three axes and the
// same closed string sets as the Go runtime and the Java TeiFailure.
const csharpFailureContractFile = "templates/TeiFailure.cs.tmpl"

// withCSharpFailureContract renders the shared contract and appends it to the
// candidate source, so every generated C# file declares the failure contract
// beside the code that throws it. C# allows several namespace declarations in
// one compilation unit, so the append order does not matter; the contract is
// namespaced separately from the program to keep the two apart.
//
// The contract is emitted as string constants rather than an enum, because the
// wire values are what a caller reading either side of the boundary branches
// on; a C# enum would need a mapping layer to produce the same strings.
func withCSharpFailureContract(data templateData, candidate []byte) ([]byte, error) {
	raw, err := templateFiles.ReadFile(csharpFailureContractFile)
	if err != nil {
		return nil, err
	}
	parsed, err := template.New("csharp-failure-contract").Parse(string(raw))
	if err != nil {
		return nil, err
	}
	var contract strings.Builder
	if err := parsed.Execute(&contract, data); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(candidate)+contract.Len()+1)
	out = append(out, candidate...)
	out = append(out, '\n')
	out = append(out, contract.String()...)
	return out, nil
}

// Generate renders one candidate source at version 1 from the contract and a
// fixed strategy.
func Generate(contractPath, strategy, outDir string) (Generated, error) {
	return GenerateVersion(contractPath, strategy, "1", outDir)
}

// GenerateVersion renders one candidate source from the contract and a fixed
// strategy. The generated source is gofmt'ed before it is written, and the
// candidate manifest records the contract, template, and generator version.
// The version is a declaration for lifecycle tracking; it does not grant
// acceptance or execution authority.
func GenerateVersion(contractPath, strategy, version, outDir string) (Generated, error) {
	rendered, err := renderCandidateVersion(contractPath, strategy, version)
	if err != nil {
		return Generated{}, err
	}
	if _, err := os.Lstat(outDir); err == nil {
		return Generated{}, fmt.Errorf("output directory already exists: %s", outDir)
	} else if !os.IsNotExist(err) {
		return Generated{}, err
	}
	if err := os.MkdirAll(filepath.Dir(outDir), 0o755); err != nil {
		return Generated{}, err
	}
	if err := os.Mkdir(outDir, 0o755); err != nil {
		return Generated{}, err
	}
	cleanup := func() { _ = os.RemoveAll(outDir) }
	sourcePath := filepath.Join(outDir, rendered.Manifest.Source)
	if err := os.WriteFile(sourcePath, rendered.Source, 0o644); err != nil {
		cleanup()
		return Generated{}, err
	}
	manifestRaw, err := json.MarshalIndent(rendered.Manifest, "", "  ")
	if err != nil {
		cleanup()
		return Generated{}, err
	}
	manifestRaw = append(manifestRaw, '\n')
	if err := os.WriteFile(filepath.Join(outDir, "candidate.json"), manifestRaw, 0o644); err != nil {
		cleanup()
		return Generated{}, err
	}
	return Generated{Path: outDir, SourceDigest: rendered.Manifest.SourceDigest, Manifest: rendered.Manifest}, nil
}

// GenerateAll renders the three fixed strategies under outRoot in a stable
// order.
func GenerateAll(contractPath, outRoot string) ([]Generated, error) {
	var results []Generated
	for _, strategy := range []string{"template", "alternative", "dangerous"} {
		generated, err := Generate(contractPath, strategy, filepath.Join(outRoot, strategy))
		if err != nil {
			return nil, err
		}
		results = append(results, generated)
	}
	return results, nil
}

// ContractDigest returns the digest a generated manifest records.
func ContractDigest(contractPath string) (string, error) {
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		return "", err
	}
	return digest(raw), nil
}
