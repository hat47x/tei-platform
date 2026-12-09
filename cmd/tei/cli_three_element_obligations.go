package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementObligations exposes the package's obligation discovery (#4134
// P0-A) as a read-only projection: which verification obligations does one
// accepted three-element model state?
//
// The subcommand does not write test cases and does not choose an implementation.
// It reports, per declaration, what a test would have to establish, where the
// claim was read from, and whether the model alone can settle it. The limits
// travel with the answer, so a consumer that reads only the list still learns
// what was not derived.
func runThreeElementObligations(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element obligations", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	modelPath := fs.String("model", "", "path to three-element model JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element obligations")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(*modelPath) == "" {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element obligations requires -model", 2, out)
	}
	model, err := loadThreeElementModel(*modelPath)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	report := threeelement.DiscoverObligations(model)
	structural := threeelement.ValidateModel(model)
	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.obligations/v0",
		// The list was produced. It does not say the model is complete, that the
		// obligations are sufficient, or that anyone accepted them.
		OK:      true,
		OKScope: threeelement.OKScopeProjectionProducedOnly,
		Result: struct {
			threeelement.ObligationReport
			StructuralOK bool `json:"structuralOk"`
		}{
			ObligationReport: report,
			StructuralOK:     structural.OK,
		},
	}, 0)
}
