package main

import (
	"errors"
	"flag"
	"io"

	"tei/internal/threeelement"
)

// runThreeElementHistory records the change history of an ordered sequence of
// model snapshots.
//
// The order of -model flags is the order of the snapshots; it is not sorted or
// guessed. A history is per element identity, so a document that returns to an
// earlier fingerprint still reports the changes in between.
func runThreeElementHistory(args []string, out io.Writer) (int, error) {
	if requestedHelp(args) {
		var models repeatedStrings
		printHelp(out, threeElementHistoryFlagSet(&models), "three-element history")
		return 0, nil
	}
	var models repeatedStrings
	fs := threeElementHistoryFlagSet(&models)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element history")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if len(models) == 0 {
		return failThreeElement(resultCodeInvalidArgument, "three-element history requires at least one -model, in snapshot order", 2, out)
	}

	snapshots := make([]threeelement.ThreeElementModel, 0, len(models))
	for _, path := range models {
		model, err := loadThreeElementModel(path)
		if err != nil {
			return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
		}
		snapshots = append(snapshots, model)
	}
	history, err := threeelement.BuildHistory(snapshots)
	if err != nil {
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.history/v0",
		OK:            true,
		OKScope:       threeelement.OKScopeProjectionProducedOnly,
		Result:        history,
	}
	return writeThreeElementResponse(out, response, 0)
}
