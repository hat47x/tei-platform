package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementReviewResolve turns the reviews of one merge proposal into a
// candidate model.
//
// The merge command proposes; the review-aggregate command reports what the
// reviewers said; this command applies the answers the reviewers agreed on. It
// never writes, and the result is a proposal: the identities nobody settled stay
// out of it, and applying it to a real Source still goes through the existing
// Acceptance/Writer qualification.
func runThreeElementReviewResolve(args []string, out io.Writer) (int, error) {
	if requestedHelp(args) {
		var parsed threeElementReviewResolveArgs
		printHelp(out, threeElementReviewResolveFlagSet("three-element review-resolve", &parsed), "three-element review-resolve")
		return 0, nil
	}
	var parsed threeElementReviewResolveArgs
	fs := threeElementReviewResolveFlagSet("three-element review-resolve", &parsed)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element review-resolve")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	for _, required := range []struct{ name, value string }{
		{"merge", parsed.merge},
		{"ours", parsed.ours},
		{"theirs", parsed.theirs},
	} {
		if strings.TrimSpace(required.value) == "" {
			return failThreeElement(resultCodeInvalidArgument,
				"three-element review-resolve requires -"+required.name, 2, out)
		}
	}

	merge, err := decodeMergeResponse(parsed.merge)
	if err != nil {
		return failThreeElement(threeElementCodeMergeLoadFailed, err.Error(), 2, out)
	}
	oursModel, err := loadThreeElementModel(parsed.ours)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	theirsModel, err := loadThreeElementModel(parsed.theirs)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	reviews := make([]threeelement.MergeReview, 0, len(parsed.reviews))
	for _, path := range parsed.reviews {
		review, err := decodeMergeReview(path)
		if err != nil {
			return failThreeElement(threeElementCodeReviewLoadFailed, err.Error(), 2, out)
		}
		reviews = append(reviews, review)
	}

	// The aggregation and the resolution are the package's, so the command and
	// the library cannot disagree about what a review settles.
	aggregation, err := threeelement.AggregateReviews(merge, reviews)
	if err != nil {
		return failThreeElement(threeElementCodeReviewAggregationFailed, err.Error(), 2, out)
	}
	resolution, err := threeelement.ResolveReviews(merge, oursModel, theirsModel, aggregation)
	if err != nil {
		return failThreeElement(threeElementCodeReviewResolutionFailed, err.Error(), 2, out)
	}

	// ok says a proposal with the unanimously reviewed identities applied was
	// built. It does not say every conflict was settled, that the sides agreed,
	// or that Owner accepted anything.
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.review-resolve/v0",
		OK:            true,
		OKScope:       threeelement.OKScopeReviewResolvedOnly,
		Result:        resolution,
	}
	return writeThreeElementResponse(out, response, 0)
}
