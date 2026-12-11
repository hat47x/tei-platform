package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	planningcpm "tei/tools/reference-planning-cpm"
)

// tei-planning-cpm computes the TA-02 planning demonstration: a critical-path
// schedule from declared tasks and dependencies, with WBS parents carried but
// never read as precedence, and one stated resource serialization scenario. It
// writes no Source and adopts no Core type.
func main() {
	inputPath := flag.String("input", "", "input JSON")
	expectedPath := flag.String("expected", "", "hand-written independent expected JSON")
	contractOnly := flag.Bool("contract", false, "print the contract self-description")
	pretty := flag.Bool("pretty", true, "indent the JSON report")
	flag.Parse()

	encoder := json.NewEncoder(os.Stdout)
	if *pretty {
		encoder.SetIndent("", "  ")
	}

	if *contractOnly {
		if err := encoder.Encode(planningcpm.ContractDescription()); err != nil {
			fail(err)
		}
		return
	}
	if *inputPath == "" {
		fail(fmt.Errorf("-input is required"))
	}
	input, err := planningcpm.LoadInput(*inputPath)
	if err != nil {
		fail(err)
	}
	report := planningcpm.Compute(input, planningcpm.Options{})
	if *expectedPath != "" {
		expected, err := planningcpm.LoadExpected(*expectedPath)
		if err != nil {
			fail(err)
		}
		comparison := planningcpm.Compare(report, expected)
		report.Comparison = &comparison
	}
	if err := encoder.Encode(report); err != nil {
		fail(err)
	}
	if report.Comparison != nil && report.Comparison.Status != "ok" {
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "tei-planning-cpm: %v\n", err)
	os.Exit(2)
}
