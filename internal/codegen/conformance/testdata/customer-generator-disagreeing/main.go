// Command customer-generator-disagreeing is the negative fixture: a generator
// in the customer's own module that answers the same design with DIFFERENT
// bytes and a matching receipt. The kit must refuse it through the output
// check, so a generator that drifts from the case's stated expectation is named
// rather than accepted.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const (
	receiptSchema  = "tei.codegen.generator-receipt/draft.1"
	designSchema   = "customer.line-amount/draft.1"
	unsupportedErr = "UNSUPPORTED_DESIGN_SCHEMA"
	missingRuleErr = "DESIGN_RULE_MISSING"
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
	fs := flag.NewFlagSet("customer-generator-disagreeing", flag.ContinueOnError)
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
	var out receipt
	switch {
	case in.Schema != designSchema:
		out = receipt{Schema: receiptSchema, Outcome: "refused",
			Diagnostics: []diagnostic{{Code: unsupportedErr, Message: fmt.Sprintf("this generator interprets %s; the design states %q", designSchema, in.Schema)}}}
	case in.Rule == "":
		out = receipt{Schema: receiptSchema, Outcome: "refused",
			Diagnostics: []diagnostic{{Code: missingRuleErr, Message: "the design names no rule"}}}
	default:
		if err := os.MkdirAll(*outputDir, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		// The drift: the scale this generator writes is not the design's.
		body := fmt.Sprintf("rule %s\nscale 0\nrounding %s\n", in.Rule, in.Rounding)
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
