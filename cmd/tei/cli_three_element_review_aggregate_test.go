package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// The `review-aggregate` subcommand is the CLI face of
// threeelement.AggregateReviews. These expectations write the merge response and
// the review documents by hand, and state the expected consensus.

// writeAggregateMerge writes a merge response with the given conflicts.
func writeAggregateMerge(t *testing.T, dir string, conflicts []threeelement.MergeConflict) string {
	t.Helper()
	merge := threeelement.MergeResult{
		SchemaVersion: "tei.three-element.merge/v0",
		Status:        threeelement.MergeStatusConflicted,
		Conflicts:     conflicts,
	}
	envelope := map[string]any{
		"schemaVersion": "tei.cli.three-element.merge/v0",
		"ok":            true,
		"okScope":       threeelement.OKScopeMergeProposedOnly,
		"result":        merge,
	}
	raw, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		t.Fatalf("marshal merge: %v", err)
	}
	path := filepath.Join(dir, "merge.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write merge: %v", err)
	}
	return path
}

// writeAggregateReview writes one reviewer's document.
func writeAggregateReview(t *testing.T, dir, name string, review threeelement.MergeReview) string {
	t.Helper()
	raw, err := json.MarshalIndent(review, "", "  ")
	if err != nil {
		t.Fatalf("marshal review: %v", err)
	}
	path := filepath.Join(dir, name+".json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write review: %v", err)
	}
	return path
}

// runAggregate runs the subcommand and decodes its result.
func runAggregate(t *testing.T, args ...string) threeelement.ReviewAggregation {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand(append([]string{"review-aggregate"}, args...), &out)
	if err != nil {
		t.Fatalf("review-aggregate %v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("review-aggregate %v exited %d: %s", args, exit, out.String())
	}
	var envelope struct {
		SchemaVersion string                         `json:"schemaVersion"`
		OK            bool                           `json:"ok"`
		OKScope       string                         `json:"okScope"`
		Result        threeelement.ReviewAggregation `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("review-aggregate %v produced invalid JSON: %v", args, err)
	}
	if envelope.SchemaVersion != "tei.cli.three-element.review-aggregate/v0" {
		t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
	}
	if !envelope.OK || envelope.OKScope != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("ok/okScope = %v/%q", envelope.OK, envelope.OKScope)
	}
	return envelope.Result
}

// Two reviewers agreeing is reported as a proposal, and the CLI says so.
func TestReviewAggregateCommandReportsUnanimity(t *testing.T) {
	dir := t.TempDir()
	merge := writeAggregateMerge(t, dir, []threeelement.MergeConflict{{
		Category: threeelement.DiffCategoryData, ID: "order",
		Kind: threeelement.MergeConflictModifyModify,
	}})
	first := writeAggregateReview(t, dir, "human", threeelement.MergeReview{
		Reviewer:  "human-a",
		Role:      "reviewer",
		Decisions: []threeelement.ReviewDecision{{Category: threeelement.DiffCategoryData, ID: "order", Choice: threeelement.ReviewChoiceKeepOurs}},
	})
	second := writeAggregateReview(t, dir, "ai", threeelement.MergeReview{
		Reviewer:  "ai-b",
		Role:      "independent-reviewer",
		Decisions: []threeelement.ReviewDecision{{Category: threeelement.DiffCategoryData, ID: "order", Choice: threeelement.ReviewChoiceKeepOurs}},
	})

	aggregation := runAggregate(t, "-merge", merge, "-review", first, "-review", second)
	if len(aggregation.Identities) != 1 {
		t.Fatalf("identities = %+v, want one", aggregation.Identities)
	}
	identity := aggregation.Identities[0]
	if identity.Consensus != threeelement.ReviewConsensusKeepOurs {
		t.Fatalf("consensus = %q, want %q", identity.Consensus, threeelement.ReviewConsensusKeepOurs)
	}
	if identity.Chosen != threeelement.ReviewChoiceKeepOurs {
		t.Fatalf("chosen = %q", identity.Chosen)
	}
	if len(aggregation.Reviewers) != 2 {
		t.Fatalf("reviewers = %v, want two", aggregation.Reviewers)
	}
}

// A split is reported as a split with no chosen value, and an unanswered
// conflict stays unreviewed.
func TestReviewAggregateCommandKeepsDisagreement(t *testing.T) {
	dir := t.TempDir()
	merge := writeAggregateMerge(t, dir, []threeelement.MergeConflict{
		{Category: threeelement.DiffCategoryData, ID: "order", Kind: threeelement.MergeConflictModifyModify},
		{Category: threeelement.DiffCategoryFunction, ID: "submit", Kind: threeelement.MergeConflictDeleteModify},
	})
	first := writeAggregateReview(t, dir, "human", threeelement.MergeReview{
		Reviewer:  "human-a",
		Decisions: []threeelement.ReviewDecision{{Category: threeelement.DiffCategoryData, ID: "order", Choice: threeelement.ReviewChoiceKeepOurs}},
	})
	second := writeAggregateReview(t, dir, "ai", threeelement.MergeReview{
		Reviewer:  "ai-b",
		Decisions: []threeelement.ReviewDecision{{Category: threeelement.DiffCategoryData, ID: "order", Choice: threeelement.ReviewChoiceKeepTheirs}},
	})

	aggregation := runAggregate(t, "-merge", merge, "-review", first, "-review", second)
	byID := map[string]threeelement.IdentityReview{}
	for _, identity := range aggregation.Identities {
		byID[identity.ID] = identity
	}
	if got := byID["order"].Consensus; got != threeelement.ReviewConsensusSplit {
		t.Fatalf("order consensus = %q, want split", got)
	}
	if byID["order"].Chosen != "" {
		t.Fatalf("a split named a chosen value %q", byID["order"].Chosen)
	}
	if got := byID["submit"].Consensus; got != threeelement.ReviewConsensusUnreviewed {
		t.Fatalf("submit consensus = %q, want unreviewed", got)
	}
}

// Omitting -merge is an argument failure, not an empty aggregation.
func TestReviewAggregateCommandRequiresAMerge(t *testing.T) {
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"review-aggregate"}, &out)
	if err != nil {
		t.Fatalf("review-aggregate: %v", err)
	}
	if exit != 2 {
		t.Fatalf("review-aggregate without -merge exited %d, want 2", exit)
	}
	if !bytes.Contains(out.Bytes(), []byte("INVALID_ARGUMENT")) {
		t.Fatalf("review-aggregate without -merge did not name INVALID_ARGUMENT: %s", out.String())
	}
}
