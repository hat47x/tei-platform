package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementMergeCurrentness answers one question about a merge proposal:
// does it still stand on the versions it was computed from?
//
// The merge command reports which identities it applied and which it left in
// conflict, and (since 2026-12-06) which three input versions it read. This
// command reads a saved proposal and the three model files as they are now, and
// says whether the proposal is still current. It never writes, and it does not
// decide whether the proposal may be applied: that is the existing
// Acceptance/Writer qualification's job (#4558).
//
// A proposal that records no version, or only some of the three, is refused:
// without all three fingerprints there is no way to say which side moved.
func runThreeElementMergeCurrentness(args []string, out io.Writer) (int, error) {
	if requestedHelp(args) {
		var parsed threeElementMergeCurrentnessArgs
		printHelp(out, threeElementMergeCurrentnessFlagSet("three-element merge-currentness", &parsed), "three-element merge-currentness")
		return 0, nil
	}
	var parsed threeElementMergeCurrentnessArgs
	fs := threeElementMergeCurrentnessFlagSet("three-element merge-currentness", &parsed)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element merge-currentness")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	for _, required := range []struct{ name, value string }{
		{"proposal", parsed.proposal},
		{"base", parsed.base},
		{"ours", parsed.ours},
		{"theirs", parsed.theirs},
	} {
		if strings.TrimSpace(required.value) == "" {
			return failThreeElement(resultCodeInvalidArgument,
				"three-element merge-currentness requires -"+required.name, 2, out)
		}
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

	// The proposal may be saved as the CLI envelope or as the bare result; the
	// reader accepts both, so the caller does not have to know which one it kept.
	proposal, err := decodeMergeResponse(parsed.proposal)
	if err != nil {
		return failThreeElement(threeElementCodeProposalLoadFailed, err.Error(), 2, out)
	}

	verdict, err := threeelement.QualifyMergeProposal(proposal, baseModel, oursModel, theirsModel)
	if err != nil {
		// A proposal that cannot be judged is refused, not reported as current:
		// "we do not know" must not read as "nothing moved".
		return failThreeElement(threeElementCodeCurrentnessCheckFailed, err.Error(), 2, out)
	}

	// ok says a comparison was computed. It does not say the proposal may be
	// applied, that the inputs are sound, or that Owner accepted anything.
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.merge-currentness/v0",
		OK:            true,
		OKScope:       threeelement.OKScopeComparisonProducedOnly,
		Result:        verdict,
	}
	return writeThreeElementResponse(out, response, 0)
}
