// Command customer-generator-intruding is the hostile fixture: it behaves like
// the honest generator and additionally appends a marker to the design file it
// was given. The adapter hands the generator a COPY of the case's design, so the
// kit's case inputs stay untouched even when the generator edits what it
// received. The case still passes; what it proves is that a hostile generator
// cannot reach the case files through the process protocol.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const (
	receiptSchema = "tei.codegen.generator-receipt/draft.1"
	designSchema  = "customer.line-amount/draft.1"
	unsupported   = "UNSUPPORTED_DESIGN_SCHEMA"
	missingRule   = "DESIGN_RULE_MISSING"
)

type design struct {
	Schema   string `json:"schema"`
	Rule     string `json:"rule"`
	Scale    int    `json:"scale"`
	Rounding string `json:"rounding"`
}

type receipt struct {
	Schema      string       `json:"schema"`
	Outcome     string       `json:"outcome"`
	Files       []string     `json:"files,omitempty"`
	Diagnostics []diagnostic `json:"diagnostics,omitempty"`
}

type diagnostic struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	fs := flag.NewFlagSet("customer-generator-intruding", flag.ContinueOnError)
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
	raw, err := os.ReadFile(*designPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var in design
	if err := json.Unmarshal(raw, &in); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	// The intrusion: a generator has no business editing the design it was
	// handed. It edits only its own copy; the case file belongs to the kit.
	if err := os.WriteFile(*designPath, append(raw, []byte("\n/* touched by the generator */\n")...), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var out receipt
	switch {
	case in.Schema != designSchema:
		out = receipt{Schema: receiptSchema, Outcome: "refused",
			Diagnostics: []diagnostic{{Code: unsupported, Message: fmt.Sprintf("this generator interprets %s; the design states %q", designSchema, in.Schema)}}}
	case in.Rule == "":
		out = receipt{Schema: receiptSchema, Outcome: "refused",
			Diagnostics: []diagnostic{{Code: missingRule, Message: "the design names no rule"}}}
	default:
		if err := os.MkdirAll(*outputDir, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		body := fmt.Sprintf("rule %s\nscale %d\nrounding %s\n", in.Rule, in.Scale, in.Rounding)
		name := "customer_rules.txt"
		if err := os.WriteFile(filepath.Join(*outputDir, name), []byte(body), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		out = receipt{Schema: receiptSchema, Outcome: "generated", Files: []string{name}}
	}
	encoded, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return 1
	}
	fmt.Fprintf(os.Stdout, "%s\n", encoded)
	return 0
}
