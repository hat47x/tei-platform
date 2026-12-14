package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementReviewAggregate combines several reviews of one merge proposal.
//
// It reads the merge response `tei three-element merge` writes and one or more
// review documents, and reports what the reviewers said about each conflicted
// identity. It does not resolve the conflicts and does not accept meaning: a
// unanimous answer is a proposal, and an unreviewed conflict stays unreviewed.
func runThreeElementReviewAggregate(args []string, out io.Writer) (int, error) {
	if requestedHelp(args) {
		var mergePath string
		var reviewPaths repeatedStrings
		printHelp(out, threeElementReviewAggregateFlagSet(&mergePath, &reviewPaths), "three-element review-aggregate")
		return 0, nil
	}
	var mergePath string
	var reviewPaths repeatedStrings
	fs := threeElementReviewAggregateFlagSet(&mergePath, &reviewPaths)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element review-aggregate")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(mergePath) == "" {
		return failThreeElement(resultCodeInvalidArgument, "three-element review-aggregate requires -merge", 2, out)
	}

	merge, err := decodeMergeResponse(mergePath)
	if err != nil {
		return failThreeElement(threeElementCodeMergeLoadFailed, err.Error(), 2, out)
	}
	reviews := make([]threeelement.MergeReview, 0, len(reviewPaths))
	for _, path := range reviewPaths {
		review, err := decodeMergeReview(path)
		if err != nil {
			return failThreeElement(threeElementCodeReviewLoadFailed, err.Error(), 2, out)
		}
		reviews = append(reviews, review)
	}

	aggregation, err := threeelement.AggregateReviews(merge, reviews)
	if err != nil {
		return failThreeElement(threeElementCodeReviewAggregationFailed, err.Error(), 2, out)
	}
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.review-aggregate/v0",
		OK:            true,
		OKScope:       threeelement.OKScopeProjectionProducedOnly,
		Result:        aggregation,
	}
	return writeThreeElementResponse(out, response, 0)
}

// decodeMergeResponse reads a merge document. It accepts both the CLI envelope
// (`result`) and the bare result, because a caller may have saved either; the
// choice is reported by what is found, not guessed.
func decodeMergeResponse(path string) (threeelement.MergeResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return threeelement.MergeResult{}, err
	}
	var envelope struct {
		Result *threeelement.MergeResult `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Result != nil &&
		envelope.Result.SchemaVersion != "" {
		return *envelope.Result, nil
	}
	var bare threeelement.MergeResult
	if err := json.Unmarshal(raw, &bare); err != nil {
		return threeelement.MergeResult{}, err
	}
	if bare.SchemaVersion == "" {
		return threeelement.MergeResult{}, fmt.Errorf("%s is neither a merge response nor a merge result", path)
	}
	return bare, nil
}

// decodeMergeReview reads one reviewer's document.
func decodeMergeReview(path string) (threeelement.MergeReview, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return threeelement.MergeReview{}, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	var review threeelement.MergeReview
	if err := decoder.Decode(&review); err != nil {
		return threeelement.MergeReview{}, fmt.Errorf("%s: %w", path, err)
	}
	return review, nil
}

// threeElementReviewAggregateFlagSet binds the merge and the reviews it reads.
func threeElementReviewAggregateFlagSet(mergePath *string, reviewPaths *repeatedStrings) *flag.FlagSet {
	fs := flag.NewFlagSet("three-element review-aggregate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(mergePath, "merge", "", "path to a merge response or merge result JSON")
	fs.Var(reviewPaths, "review", "path to one reviewer's decisions JSON; repeat for each reviewer")
	return fs
}
