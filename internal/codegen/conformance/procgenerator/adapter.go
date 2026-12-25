// Package procgenerator holds the conformance kit's adapter for a generator the
// customer owns: a separate executable in its own module, driven as a process
// over one small JSON protocol (#5776, #4544).
//
// The kit judges the generator without importing it. The adapter writes the
// case's design bytes to a file, runs the generator with that file and an output
// directory, and reads back a receipt. It keeps the generator-specific parts —
// the manifest, the receipt shape, the output-directory boundary — and
// everything about cases, checks and reports stays in the kit.
//
// What a pass means is the kit's meaning: the case's stated expectations held
// for this run. It is not an acceptance of the generator or a conformance claim
// for every design.
package procgenerator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tei/internal/codegen/conformance"
)

// ManifestSchema names the file a generator ships beside its binary.
const ManifestSchema = "tei.codegen.generator-manifest/draft.1"

// ProtocolProcess names the invocation protocol this adapter speaks.
const ProtocolProcess = "tei.codegen.generator-process/draft.1"

// ReceiptSchema names the JSON the generator prints on standard output.
const ReceiptSchema = "tei.codegen.generator-receipt/draft.1"

// Manifest is the generator's self-description. It is read from the directory
// that holds the binary, so a caller never has to guess which generator a
// binary is.
type Manifest struct {
	Schema      string `json:"schema"`
	ID          string `json:"id"`
	Protocol    string `json:"protocol"`
	Description string `json:"description,omitempty"`
}

// ReadManifest reads and checks the manifest beside a generator binary.
func ReadManifest(binary string) (Manifest, error) {
	path := filepath.Join(filepath.Dir(binary), "generator.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("read the generator manifest %s: %w", path, err)
	}
	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode the generator manifest %s: %w", path, err)
	}
	if manifest.Schema != ManifestSchema {
		return Manifest{}, fmt.Errorf("the generator manifest schema is %q, want %q", manifest.Schema, ManifestSchema)
	}
	if manifest.ID == "" {
		return Manifest{}, fmt.Errorf("the generator manifest names no ID")
	}
	if manifest.Protocol != ProtocolProcess {
		return Manifest{}, fmt.Errorf("the generator speaks protocol %q, this adapter speaks %q", manifest.Protocol, ProtocolProcess)
	}
	return manifest, nil
}

// Adapter runs one customer-owned generator for the kit.
type Adapter struct {
	// Binary is the generator executable. It belongs to the customer's module,
	// not to this repository's.
	Binary string
	// Generator is the ID the case files must state.
	Generator string
}

// New pairs a binary with the ID its manifest states. The caller reads the
// manifest first; this constructor refuses to invent an ID.
func New(binary string, manifest Manifest) (Adapter, error) {
	if binary == "" {
		return Adapter{}, fmt.Errorf("the generator adapter needs a binary")
	}
	if manifest.ID == "" || manifest.Protocol != ProtocolProcess {
		return Adapter{}, fmt.Errorf("the generator manifest is not usable by this adapter")
	}
	return Adapter{Binary: binary, Generator: manifest.ID}, nil
}

// ID names the generator a case must declare.
func (a Adapter) ID() string { return a.Generator }

// receipt is the JSON the generator prints.
type receipt struct {
	Schema      string                   `json:"schema"`
	Outcome     string                   `json:"outcome"`
	Files       []string                 `json:"files,omitempty"`
	Diagnostics []conformance.Diagnostic `json:"diagnostics,omitempty"`
}

// Generate runs the generator once and reads what it said.
//
// The design is handed over as a file, the generated files are read back from
// the output directory, and the receipt must name exactly the files the
// directory holds. A generator that writes a file its receipt does not name, or
// writes outside the output directory, is a failure of this adapter rather than
// a silent acceptance.
func (a Adapter) Generate(design []byte) (conformance.Output, error) {
	if a.Binary == "" || a.Generator == "" {
		return conformance.Output{}, fmt.Errorf("the generator adapter is not configured")
	}
	base, err := os.MkdirTemp("", "tei-procgenerator-")
	if err != nil {
		return conformance.Output{}, err
	}
	defer os.RemoveAll(base)
	designPath := filepath.Join(base, "design.json")
	if err := os.WriteFile(designPath, design, 0o644); err != nil {
		return conformance.Output{}, err
	}
	outDir := filepath.Join(base, "output")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return conformance.Output{}, err
	}
	command := exec.Command(a.Binary, "-design", designPath, "-output", outDir)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return conformance.Output{}, fmt.Errorf("the generator %s failed: %w\n%s", a.Generator, err, stderr.String())
	}
	var got receipt
	decoder := json.NewDecoder(bytes.NewReader(stdout.Bytes()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&got); err != nil {
		return conformance.Output{}, fmt.Errorf("the generator %s printed no receipt: %w\n%s", a.Generator, err, stdout.String())
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != nil && err.Error() != "EOF" {
		return conformance.Output{}, fmt.Errorf("the generator %s printed trailing output after its receipt", a.Generator)
	}
	if got.Schema != ReceiptSchema {
		return conformance.Output{}, fmt.Errorf("the generator receipt schema is %q, want %q", got.Schema, ReceiptSchema)
	}
	output := conformance.Output{Diagnostics: got.Diagnostics}
	switch got.Outcome {
	case "refused":
		if len(got.Files) != 0 {
			return conformance.Output{}, fmt.Errorf("a refused generation names %d file(s)", len(got.Files))
		}
		return output, nil
	case "generated":
		if len(got.Diagnostics) != 0 {
			return conformance.Output{}, fmt.Errorf("a generated outcome carries diagnostics")
		}
	default:
		return conformance.Output{}, fmt.Errorf("the generator outcome %q is not generated or refused", got.Outcome)
	}
	listed := map[string]bool{}
	for _, name := range got.Files {
		if err := inside(outDir, name); err != nil {
			return conformance.Output{}, fmt.Errorf("the receipt names %q: %w", name, err)
		}
		if listed[name] {
			return conformance.Output{}, fmt.Errorf("the receipt names %q twice", name)
		}
		listed[name] = true
		raw, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(name)))
		if err != nil {
			return conformance.Output{}, fmt.Errorf("the receipt names %q, which the generator did not write: %w", name, err)
		}
		output.Files = append(output.Files, conformance.File{Path: name, Content: raw})
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return conformance.Output{}, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return conformance.Output{}, fmt.Errorf("the generator wrote a directory %q into its output", entry.Name())
		}
		if !listed[entry.Name()] {
			return conformance.Output{}, fmt.Errorf("the generator wrote %q, which its receipt does not name", entry.Name())
		}
	}
	return output, nil
}

// Execute is the execution check. The generator-process protocol states no
// execution harness yet, so this adapter reports each row as a stated failure
// instead of inventing an answer. A case that declares execution is reported
// not-run; a case that does not is unaffected.
func (a Adapter) Execute(_ []byte, _ conformance.Output, examples conformance.Examples) ([]conformance.ExampleAnswers, error) {
	answers := make([]conformance.ExampleAnswers, 0, len(examples.Rows))
	for _, row := range examples.Rows {
		answers = append(answers, conformance.ExampleAnswers{
			Name:    row.Name,
			Failure: "the generator-process protocol states no execution harness",
		})
	}
	return answers, nil
}

// inside refuses a receipt path that is absolute or escapes the output
// directory. The check is lexical: it refuses the paths a receipt is allowed to
// name, and it does not claim to sandbox the process.
func inside(dir, name string) error {
	if name == "" {
		return fmt.Errorf("the path is empty")
	}
	if filepath.IsAbs(name) || strings.HasPrefix(filepath.ToSlash(name), "/") {
		return fmt.Errorf("the path is absolute")
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("the path escapes the output directory")
	}
	if clean != filepath.FromSlash(name) {
		return fmt.Errorf("the path is not in normal form")
	}
	if filepath.Dir(filepath.Join(dir, clean)) != dir {
		return fmt.Errorf("the path is outside the output directory")
	}
	return nil
}
