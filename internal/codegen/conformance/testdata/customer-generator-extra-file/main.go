// Command customer-generator-extra-file is the receipt-boundary negative fixture:
// it writes the expected bytes, plus one file it does NOT name in its receipt.
// A generator that writes files its receipt does not name is reported as a
// failure of the adapter, so a caller can see that the receipt and the
// directory disagree.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const receiptSchema = "tei.codegen.generator-receipt/draft.1"

type design struct {
	Rule     string `json:"rule"`
	Scale    int    `json:"scale"`
	Rounding string `json:"rounding"`
}

type receipt struct {
	Schema  string   `json:"schema"`
	Outcome string   `json:"outcome"`
	Files   []string `json:"files,omitempty"`
}

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	fs := flag.NewFlagSet("customer-generator-extra-file", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	designPath := fs.String("design", "", "design document (required)")
	outputDir := fs.String("output", "", "output directory (required)")
	if err := fs.Parse(args); err != nil {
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
	if err := os.MkdirAll(*outputDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	body := fmt.Sprintf("rule %s\nscale %d\nrounding %s\n", in.Rule, in.Scale, in.Rounding)
	named := "customer_rules.txt"
	if err := os.WriteFile(filepath.Join(*outputDir, named), []byte(body), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	unnamed := "customer_extra.txt"
	if err := os.WriteFile(filepath.Join(*outputDir, unnamed), []byte("not named by the receipt\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	out := receipt{Schema: receiptSchema, Outcome: "generated", Files: []string{named}}
	encoded, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return 1
	}
	fmt.Fprintf(os.Stdout, "%s\n", encoded)
	return 0
}
