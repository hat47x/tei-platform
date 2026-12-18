// Command customer-generator is a generator a customer owns: it lives in its
// own Go module, imports nothing from TEI, and receives one design document as
// an input file. It writes the generated files into an output directory and
// prints a receipt the caller reads.
//
// It is the fixture for the plugin contract of the conformance kit (#5776,
// #4544): a generator outside the product's module can be held to the same
// cases as the built-in ones, and the kit judges it without importing it.
//
//	customer-generator -design DESIGN.json -output DIR
//
// Exit 0 means the design was evaluated, whether the generator produced files
// (outcome "generated") or refused it with diagnostics (outcome "refused").
// Exit 1 means it could not evaluate the design at all.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ManifestSchema names the generator manifest this generator ships beside its
// binary. The kit's adapter reads it; the generator itself never needs it.
const ManifestSchema = "tei.codegen.generator-manifest/draft.1"

// ReceiptSchema names the receipt printed on standard output.
const ReceiptSchema = "tei.codegen.generator-receipt/draft.1"

// DesignSchema names the design document this generator interprets.
const DesignSchema = "customer.line-amount/draft.1"

// Diagnostics this generator states.
const (
	CodeUnsupportedSchema = "UNSUPPORTED_DESIGN_SCHEMA"
	CodeMissingRule       = "DESIGN_RULE_MISSING"
)

// Design is this generator's own input contract. It is deliberately smaller
// than a TEI Workspace: a generator states only the part it interprets.
type Design struct {
	Schema string `json:"schema"`
	Rule   string `json:"rule"`
	Scale  int    `json:"scale"`
	// Rounding is carried through so the generated text states it; the
	// generator does not decide rounding policies its contract does not name.
	Rounding string `json:"rounding"`
}

// Receipt is what the caller reads from standard output.
type Receipt struct {
	Schema      string       `json:"schema"`
	Outcome     string       `json:"outcome"`
	Files       []string     `json:"files,omitempty"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

// Diagnostic is one refusal.
type Diagnostic struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("customer-generator", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	designPath := fs.String("design", "", "design document (required)")
	outputDir := fs.String("output", "", "output directory (required)")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if *designPath == "" || *outputDir == "" {
		fmt.Fprintln(os.Stderr, "-design and -output are required")
		return 1
	}
	receipt, err := generate(*designPath, *outputDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	encoded, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return 1
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s\n", encoded); err != nil {
		return 1
	}
	return 0
}

// generate evaluates one design. A refusal is a receipt with diagnostics, not
// an error: only "could not evaluate" is an error.
func generate(designPath, outputDir string) (Receipt, error) {
	raw, err := os.ReadFile(designPath)
	if err != nil {
		return Receipt{}, err
	}
	var design Design
	if err := json.Unmarshal(raw, &design); err != nil {
		return Receipt{}, err
	}
	if design.Schema != DesignSchema {
		return refused(CodeUnsupportedSchema,
			fmt.Sprintf("this generator interprets %s; the design states %q", DesignSchema, design.Schema)), nil
	}
	if design.Rule == "" {
		return refused(CodeMissingRule, "the design names no rule"), nil
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return Receipt{}, err
	}
	body := fmt.Sprintf("rule %s\nscale %d\nrounding %s\n", design.Rule, design.Scale, design.Rounding)
	name := "customer_rules.txt"
	if err := os.WriteFile(filepath.Join(outputDir, name), []byte(body), 0o644); err != nil {
		return Receipt{}, err
	}
	return Receipt{Schema: ReceiptSchema, Outcome: "generated", Files: []string{name}}, nil
}

func refused(code, message string) Receipt {
	return Receipt{
		Schema:      ReceiptSchema,
		Outcome:     "refused",
		Diagnostics: []Diagnostic{{Code: code, Message: message}},
	}
}

// ensure the writer above is used; io is imported for the interface used by
// the receipt when a caller replaces standard output.
var _ io.Writer = os.Stdout
