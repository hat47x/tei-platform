package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementMerge produces a three-way merge proposal from a common
// ancestor and the two edits made against it.
//
// It never writes: the merged model is a proposal in the response, and
// result.status says whether every identity was applied. A conflicted identity
// is absent from the proposal rather than guessed, and result.conflicts names
// both sides' values so a person can decide.
func runThreeElementMerge(args []string, out io.Writer) (int, error) {
	if requestedHelp(args) {
		var args threeElementMergeArgs
		printHelp(out, threeElementMergeFlagSet("three-element merge", &args), "three-element merge")
		return 0, nil
	}
	var parsed threeElementMergeArgs
	fs := threeElementMergeFlagSet("three-element merge", &parsed)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element merge")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}

	// A caller names the three files, or a directory that holds them under the
	// fixed names. Naming both is refused: which file wins would be a guess the
	// caller did not ask for.
	if strings.TrimSpace(parsed.inputs) != "" {
		if strings.TrimSpace(parsed.base) != "" || strings.TrimSpace(parsed.ours) != "" ||
			strings.TrimSpace(parsed.theirs) != "" {
			return failThreeElement(resultCodeInvalidArgument,
				"three-element merge takes either -inputs or -base/-ours/-theirs, not both", 2, out)
		}
		resolved, err := threeelement.ResolveMergeInputs(parsed.inputs)
		if err != nil {
			return failThreeElement(threeElementCodeInputResolutionFailed, err.Error(), 2, out)
		}
		parsed.base = resolved.Base
		parsed.ours = resolved.Ours
		parsed.theirs = resolved.Theirs
	}
	if strings.TrimSpace(parsed.base) == "" || strings.TrimSpace(parsed.ours) == "" || strings.TrimSpace(parsed.theirs) == "" {
		return failThreeElement(resultCodeInvalidArgument, "three-element merge requires -base, -ours and -theirs, or -inputs", 2, out)
	}

	baseModel, err := loadThreeElementModel(parsed.base)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	oursModel, err := loadThreeElementModel(parsed.ours)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	theirsModel, err := loadThreeElementModel(parsed.theirs)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}

	merge, err := threeelement.MergeModelsWithExpectedBase(
		baseModel, oursModel, theirsModel, strings.TrimSpace(parsed.expectedBaseFingerprint))
	if err != nil {
		// A moved base is refused, not merged against the wrong history. The
		// caller stated which version it read; refusing is the only answer that
		// keeps the proposal tied to that version.
		if errors.Is(err, threeelement.ErrStaleMergeBase) {
			return failThreeElement(threeElementCodeStaleBase, err.Error(), 2, out)
		}
		return failThreeElement(threeElementCodeMergeFailed, err.Error(), 2, out)
	}
	// The incomplete proposal of a conflicted merge can temporarily lack
	// references. Keep its diagnostics, but defer the structural gate until
	// conflicts are resolved. A zero exit here is not a conflict-free verdict.
	gateRefused := false
	if parsed.gate && len(merge.Conflicts) == 0 {
		for _, problem := range merge.InputProblems {
			if problem.Side == "merged" {
				gateRefused = true
				break
			}
		}
	}
	// ok says the proposal was produced, not that the sides agreed or the
	// model passed validation.
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.merge/v0",
		OK:            true,
		OKScope:       threeelement.OKScopeMergeProposedOnly,
		Result: struct {
			threeelement.MergeResult
			GateRefused bool `json:"gateRefused"`
		}{
			MergeResult: merge,
			GateRefused: gateRefused,
		},
	}
	if gateRefused {
		return writeThreeElementResponse(out, response, 3)
	}
	return writeThreeElementResponse(out, response, 0)
}
