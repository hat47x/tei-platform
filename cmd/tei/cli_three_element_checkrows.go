package main

import (
	"errors"
	"flag"
	"io"
	"strconv"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementCheckRows closes the #4134 loop: it judges a row set against the
// obligations a row can settle.
//
// Without this, the generator and the obligation list were two facts that never
// met: a developer had rows and a list of things to check, and nothing said whether
// the rows satisfied the parts of the list a row can decide.
//
// Two ways to supply the set:
//   - `-rows n` generates n candidate rows per Data element and checks them,
//   - `-rows-file path` checks a document the developer wrote or read elsewhere.
//
// The second form is the one that yields evidence. A uniqueness verdict on the
// generator's own output is vacuous, because the generator made the keys distinct;
// the report says so, and it says which form was used.
func runThreeElementCheckRows(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element check-rows", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	modelPath := fs.String("model", "", "path to three-element model JSON")
	rows := fs.String("rows", "3", "how many candidate rows per Data element to generate and check")
	rowsFile := fs.String("rows-file", "", "path to a row set JSON to check instead of generating one")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element check-rows")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(*modelPath) == "" {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element check-rows requires -model", 2, out)
	}
	// Supplying both is ambiguous, so it is refused rather than silently preferring
	// one: a caller who passes both does not know which was checked.
	if strings.TrimSpace(*rowsFile) != "" && *rows != "3" {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element check-rows accepts -rows or -rows-file, not both", 2, out)
	}
	model, err := loadThreeElementModel(*modelPath)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}

	var dataset threeelement.GeneratedDataset
	if strings.TrimSpace(*rowsFile) != "" {
		dataset, err = threeelement.DecodeRowSetFile(*rowsFile, model)
		if err != nil {
			return failThreeElement(threeElementCodeRowsLoadFailed, err.Error(), 2, out)
		}
	} else {
		rowCount, convErr := strconv.Atoi(strings.TrimSpace(*rows))
		if convErr != nil {
			return failThreeElement(resultCodeInvalidArgument,
				"three-element check-rows -rows must be an integer", 2, out)
		}
		dataset, err = threeelement.GenerateTestData(model, rowCount)
		if err != nil {
			return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
		}
	}

	report := threeelement.CheckRows(model, dataset)

	// The described lines are what a caller prints. They covered only the key findings,
	// so the other four kinds — a type mismatch, an undeclared attribute cell, a null in a
	// non-nullable column, a row for an undeclared Data element — were in the payload and
	// invisible in the output. A finding a caller cannot see is a finding they will not act
	// on.
	described := make([]string, 0, len(report.Findings)+
		len(report.TypeMismatches)+len(report.UndeclaredAttributes)+
		len(report.NullsInNonNullable)+len(report.UndeclaredData))
	for _, finding := range report.Findings {
		described = append(described, threeelement.DescribeRowFinding(finding))
	}
	for _, mismatch := range report.TypeMismatches {
		described = append(described, "type mismatch: "+mismatch)
	}
	for _, cell := range report.UndeclaredAttributes {
		described = append(described, "undeclared attribute: "+cell+" (the model does not declare it)")
	}
	for _, null := range report.NullsInNonNullable {
		described = append(described, "null in a non-nullable column: "+null)
	}
	for _, id := range report.UndeclaredData {
		described = append(described, "undeclared data: "+id+" (the model declares no such Data element)")
	}
	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.check-rows/v0",
		// The judgement was produced. It says nothing about whether the rows mean
		// what the business means, and a satisfied uniqueness verdict on the
		// generator's own output is vacuous.
		OK:      true,
		OKScope: threeelement.OKScopeComparisonProducedOnly,
		Result: struct {
			threeelement.RowCheckReport
			// Described is the same findings as one line each.
			Described []string `json:"described"`
			// RowSetSource says who produced the set, so a reader learns the
			// provenance from the answer rather than from the invocation.
			RowSetSource string `json:"rowSetSource"`
		}{
			RowCheckReport: report,
			Described:      described,
			RowSetSource:   threeelement.DescribeRowSetSource(dataset),
		},
	}, 0)
}
