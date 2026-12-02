package main

import (
	"errors"
	"flag"
	"io"
	"strings"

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
		return failThreeElement("INVALID_ARGUMENT", err.Error(), 2, out)
	}
	if len(models) == 0 {
		return failThreeElement("INVALID_ARGUMENT", "three-element history requires at least one -model, in snapshot order", 2, out)
	}

	snapshots := make([]threeelement.ThreeElementModel, 0, len(models))
	for _, path := range models {
		model, err := loadThreeElementModel(path)
		if err != nil {
			return failThreeElement("MODEL_LOAD_FAILED", err.Error(), 2, out)
		}
		snapshots = append(snapshots, model)
	}
	history, err := threeelement.BuildHistory(snapshots)
	if err != nil {
		return failThreeElement("INVALID_ARGUMENT", err.Error(), 2, out)
	}
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.history/v0",
		OK:            true,
		OKScope:       threeelement.OKScopeProjectionProducedOnly,
		Result:        history,
	}
	return writeThreeElementResponse(out, response, 0)
}

// repeatedStrings collects a flag given more than once, preserving the order the
// caller wrote it in. Order is the input here, so a map or a set would lose the
// only thing the command needs.
type repeatedStrings []string

func (r *repeatedStrings) String() string { return strings.Join(*r, ",") }

func (r *repeatedStrings) Set(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("an empty -model path is not a snapshot")
	}
	*r = append(*r, value)
	return nil
}

// threeElementHistoryFlagSet binds the ordered snapshots a history reads. The
// flag is repeatable because a history is a sequence, and a single -model with a
// separator inside it would make the caller encode the order in a string.
func threeElementHistoryFlagSet(models *repeatedStrings) *flag.FlagSet {
	fs := flag.NewFlagSet("three-element history", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(models, "model", "path to a model snapshot JSON; repeat in snapshot order")
	return fs
}
