package main

import (
	"errors"
	"flag"
	"io"
	"strconv"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementTestData produces candidate rows for each Data element from the
// declared attribute types only.
//
// It is #4134's テストデータ生成 as far as a model can support it: the model
// declares a type and a key, so the generator fills from the type and keeps keys
// distinct. It declares no value range, enumeration, format or cross-field rule,
// and those limits travel in the answer.
//
// The subcommand writes no file. A generated set is not a fixed fixture and
// carries no independent Expected; a developer copies the rows into their own
// fixture and judges them.
func runThreeElementTestData(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element test-data", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	modelPath := fs.String("model", "", "path to three-element model JSON")
	rows := fs.String("rows", "3", "how many candidate rows per Data element")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element test-data")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(*modelPath) == "" {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element test-data requires -model", 2, out)
	}
	rowCount, err := strconv.Atoi(strings.TrimSpace(*rows))
	if err != nil {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element test-data -rows must be an integer", 2, out)
	}
	model, err := loadThreeElementModel(*modelPath)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	dataset, err := threeelement.GenerateTestData(model, rowCount)
	if err != nil {
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.test-data/v0",
		// The candidate set was produced. It is not accepted business data and it
		// carries no independent Expected.
		OK:      true,
		OKScope: threeelement.OKScopeProjectionProducedOnly,
		Result:  dataset,
	}, 0)
}
