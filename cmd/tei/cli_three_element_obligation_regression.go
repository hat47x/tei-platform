package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementObligationRegression answers the question an obligation list
// cannot: when the model changes, which verification obligations does the change
// add, remove, or change the status of?
//
// It is the 回帰試験 view of #4134. A model edit that silently drops a key
// attribute removes a check nobody will run again unless the removal is visible,
// so the changes are named per declaration rather than summarised into a count.
//
// The subcommand does not run a test, does not decide whether the test a change
// asks for already exists, and does not call the change safe.
func runThreeElementObligationRegression(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element obligation-regression", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	beforePath := fs.String("before", "", "path to the before model JSON")
	afterPath := fs.String("after", "", "path to the after model JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element obligation-regression")
			return 0, nil
		}
		return failThreeElement("INVALID_ARGUMENT", err.Error(), 2, out)
	}
	if strings.TrimSpace(*beforePath) == "" || strings.TrimSpace(*afterPath) == "" {
		return failThreeElement("INVALID_ARGUMENT",
			"three-element obligation-regression requires -before and -after", 2, out)
	}
	before, err := loadThreeElementModel(*beforePath)
	if err != nil {
		return failThreeElement("MODEL_LOAD_FAILED", err.Error(), 2, out)
	}
	after, err := loadThreeElementModel(*afterPath)
	if err != nil {
		return failThreeElement("MODEL_LOAD_FAILED", err.Error(), 2, out)
	}
	regression := threeelement.CompareObligations(before, after)

	// Each change also carries a one-line rendering, so a caller that prints the
	// answer does not have to build its own sentence from the fields.
	described := make([]string, 0, len(regression.Changes))
	for _, change := range regression.Changes {
		described = append(described, threeelement.DescribeObligationChange(change))
	}
	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.obligation-regression/v0",
		// The comparison was produced. It does not say the change is safe, that the
		// remaining obligations are sufficient, or that the tests exist.
		OK:      true,
		OKScope: threeelement.OKScopeComparisonProducedOnly,
		Result: struct {
			threeelement.ObligationRegression
			// Described is the same change list as one line per change.
			Described []string `json:"described"`
		}{
			ObligationRegression: regression,
			Described:            described,
		},
	}, 0)
}
