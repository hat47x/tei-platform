package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementDiagnose turns a validation report into something a developer
// can act on: each finding paired with the declarations it is about and the field
// to look at next.
//
// Validate already answers "is the model structurally sound"; this answers "which
// declaration is the problem and where do I look". It does not fix anything, and
// the next action is where to look, not a proof that the edit makes the model
// valid.
func runThreeElementDiagnose(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element diagnose", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	modelPath := fs.String("model", "", "path to three-element model JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element diagnose")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(*modelPath) == "" {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element diagnose requires -model", 2, out)
	}
	model, err := loadThreeElementModel(*modelPath)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	report := threeelement.DiagnoseModel(model)
	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.diagnose/v0",
		// The diagnosis was produced. It does not say the model is accepted, and
		// it does not claim the named field is the fix.
		OK:      true,
		OKScope: threeelement.OKScopeProjectionProducedOnly,
		Result:  report,
	}, 0)
}
