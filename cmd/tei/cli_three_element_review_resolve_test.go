package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// The `review-resolve` subcommand is the CLI face of threeelement.ResolveReviews:
// the unanimously reviewed identities of one merge proposal, applied to a
// candidate model. These expectations write the merge response, the review
// documents and the two sides by hand, and state which declaration the resolved
// model must carry.

// writeResolveSide writes one side's model document.
func writeResolveSide(t *testing.T, dir, name, elementName string) string {
	t.Helper()
	model := threeelement.NewThreeElementModel("review-resolve-probe", "Review resolve probe")
	model.DataElements = []threeelement.DataElement{{ID: "order", Name: elementName}}
	model.Diagnostics = nil
	model.AuthorityLimits = nil
	raw, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		t.Fatalf("marshal model: %v", err)
	}
	path := filepath.Join(dir, name+".json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write model: %v", err)
	}
	return path
}

// writeResolveReview writes one reviewer's answer about the conflicted identity.
func writeResolveReview(t *testing.T, dir, reviewer, choice string) string {
	t.Helper()
	return writeAggregateReview(t, dir, reviewer, threeelement.MergeReview{
		Reviewer: reviewer,
		Decisions: []threeelement.ReviewDecision{{
			Category: threeelement.DiffCategoryData, ID: "order", Choice: choice,
		}},
	})
}

// runReviewResolve runs the subcommand and returns its full response.
func runReviewResolve(t *testing.T, args ...string) (string, bool, threeelement.ReviewResolution, *cliInspectionFailure) {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand(append([]string{"review-resolve"}, args...), &out)
	if err != nil {
		t.Fatalf("review-resolve %v: %v", args, err)
	}
	var envelope struct {
		SchemaVersion string                        `json:"schemaVersion"`
		OK            bool                          `json:"ok"`
		OKScope       string                        `json:"okScope"`
		Result        threeelement.ReviewResolution `json:"result"`
		Error         *cliInspectionFailure         `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("review-resolve %v produced invalid JSON: %v (%s)", args, err, out.String())
	}
	if exit != 0 {
		return out.String(), envelope.OK, envelope.Result, envelope.Error
	}
	return out.String(), envelope.OK, envelope.Result, envelope.Error
}

// A unanimous keep-ours closes the conflict, and the resolved model carries our
// side's declaration.
func TestReviewResolveCommandAppliesAUnanimousAnswer(t *testing.T) {
	dir := t.TempDir()
	mergePath := writeAggregateMerge(t, dir, []threeelement.MergeConflict{{
		Category: threeelement.DiffCategoryData, ID: "order",
		Kind: threeelement.MergeConflictModifyModify,
	}})
	oursPath := writeResolveSide(t, dir, "ours", "Order (ours)")
	theirsPath := writeResolveSide(t, dir, "theirs", "Order (theirs)")
	human := writeResolveReview(t, dir, "human", threeelement.ReviewChoiceKeepOurs)
	ai := writeResolveReview(t, dir, "ai", threeelement.ReviewChoiceKeepOurs)

	_, ok, resolution, failure := runReviewResolve(t,
		"-merge", mergePath, "-ours", oursPath, "-theirs", theirsPath,
		"-review", human, "-review", ai)
	if failure != nil {
		t.Fatalf("review-resolve refused: %+v", failure)
	}
	if !ok {
		t.Fatalf("ok = false")
	}
	if len(resolution.Applied) != 1 || resolution.Applied[0].Choice != threeelement.ReviewChoiceKeepOurs {
		t.Fatalf("applied = %+v, want one keep-ours", resolution.Applied)
	}
	if len(resolution.Unresolved) != 0 {
		t.Errorf("unresolved = %+v, want none", resolution.Unresolved)
	}
	if len(resolution.Resolved.DataElements) != 1 ||
		resolution.Resolved.DataElements[0].Name != "Order (ours)" {
		t.Errorf("the resolved model carries %+v, want our side's declaration", resolution.Resolved.DataElements)
	}
}

// A split leaves the identity open, and the resolved model does not contain it.
func TestReviewResolveCommandLeavesASplitOpen(t *testing.T) {
	dir := t.TempDir()
	mergePath := writeAggregateMerge(t, dir, []threeelement.MergeConflict{{
		Category: threeelement.DiffCategoryData, ID: "order",
		Kind: threeelement.MergeConflictModifyModify,
	}})
	oursPath := writeResolveSide(t, dir, "ours", "Order (ours)")
	theirsPath := writeResolveSide(t, dir, "theirs", "Order (theirs)")
	human := writeResolveReview(t, dir, "human", threeelement.ReviewChoiceKeepOurs)
	ai := writeResolveReview(t, dir, "ai", threeelement.ReviewChoiceKeepTheirs)

	_, ok, resolution, failure := runReviewResolve(t,
		"-merge", mergePath, "-ours", oursPath, "-theirs", theirsPath,
		"-review", human, "-review", ai)
	if failure != nil {
		t.Fatalf("review-resolve refused: %+v", failure)
	}
	if !ok {
		t.Fatalf("ok = false")
	}
	if len(resolution.Applied) != 0 {
		t.Errorf("applied = %+v, want none", resolution.Applied)
	}
	if len(resolution.Unresolved) != 1 ||
		resolution.Unresolved[0].Reason != threeelement.ReviewResolutionReasonSplit {
		t.Fatalf("unresolved = %+v, want one split identity", resolution.Unresolved)
	}
	if len(resolution.Resolved.DataElements) != 0 {
		t.Errorf("an open identity is present in the resolved model: %+v", resolution.Resolved.DataElements)
	}
}

// The command rejects a merge document it cannot read, and says which flag is
// missing.
func TestReviewResolveCommandRefusesMissingInputs(t *testing.T) {
	dir := t.TempDir()
	oursPath := writeResolveSide(t, dir, "ours", "Order")
	theirsPath := writeResolveSide(t, dir, "theirs", "Order (theirs)")

	_, ok, _, failure := runReviewResolve(t, "-ours", oursPath, "-theirs", theirsPath)
	if ok || failure == nil || failure.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -merge was not refused: ok=%v error=%+v", ok, failure)
	}

	_, ok, _, failure = runReviewResolve(t, "-merge", filepath.Join(dir, "absent.json"),
		"-ours", oursPath, "-theirs", theirsPath)
	if ok || failure == nil || failure.Code != "MERGE_LOAD_FAILED" {
		t.Fatalf("an unreadable merge was not refused: ok=%v error=%+v", ok, failure)
	}
}
