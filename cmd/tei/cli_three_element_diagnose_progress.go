package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementDiagnoseProgress answers what two diagnosis reports leave unsaid:
// which findings did the edit fix, which did it leave, and which did it introduce.
//
// DiagnoseModel alone answers "what is wrong now". A developer who edited the model
// to fix a finding needs the three sets, because an edit can remove one finding and
// create another, and a count that stayed the same would look like no change.
//
// The subcommand does not call the later model better for having fewer findings,
// and it does not claim to know what the edit was meant to achieve.
func runThreeElementDiagnoseProgress(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element diagnose-progress", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	beforePath := fs.String("before", "", "path to the before model JSON")
	afterPath := fs.String("after", "", "path to the after model JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element diagnose-progress")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(*beforePath) == "" || strings.TrimSpace(*afterPath) == "" {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element diagnose-progress requires -before and -after", 2, out)
	}
	before, err := loadThreeElementModel(*beforePath)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	after, err := loadThreeElementModel(*afterPath)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	comparison := threeelement.CompareDiagnoses(before, after)

	described := make([]string, 0, len(comparison.Progress))
	for _, progress := range comparison.Progress {
		described = append(described, describeDiagnosisProgress(progress))
	}
	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.diagnose-progress/v0",
		// The comparison was produced. It does not say the later model is better and
		// it does not judge what the edit meant to achieve.
		OK:      true,
		OKScope: threeelement.OKScopeComparisonProducedOnly,
		Result: struct {
			threeelement.DiagnosisComparison
			// Described is the same progress as one line each.
			Described []string `json:"described"`
		}{
			DiagnosisComparison: comparison,
			Described:           described,
		},
	}, 0)
}

// describeDiagnosisProgress renders one progress entry, so a caller printing the
// answer does not build its own wording for the same fact.
func describeDiagnosisProgress(progress threeelement.DiagnosisProgress) string {
	subjects := ""
	for _, subject := range progress.Subjects {
		if subject.Kind == "" {
			subjects += " " + subject.ID + "(undeclared)"
			continue
		}
		subjects += " " + subject.Kind + ":" + subject.ID
	}
	switch progress.Kind {
	case threeelement.DiagnosisProgressFixed:
		return "fixed " + progress.Code + subjects
	case threeelement.DiagnosisProgressRemaining:
		return "remaining " + progress.Code + subjects
	case threeelement.DiagnosisProgressIntroduced:
		return "introduced " + progress.Code + subjects
	}
	return progress.Kind + " " + progress.Code + subjects
}
