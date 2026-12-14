package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// `review-resolve` builds a resolved model from a merge proposal plus reviewers'
// decisions. It takes three inputs (proposal, ours/theirs models, review documents),
// so like `merge-currentness` it cannot be run from the shared measured map: this
// file builds the inputs, measures the authorityLimits, and checks them against
// §34.7.

func TestAuthorityLimitsCoverReviewResolve(t *testing.T) {
	section := authorityInventorySection(t)

	bullet := regexp.MustCompile("\\*\\*`review-resolve`\\*\\*（(\\d+)件）: ([^\n]*)").FindStringSubmatch(section)
	if bullet == nil {
		t.Fatalf("§34.7 does not list review-resolve")
	}

	dir := t.TempDir()

	// 1. A merge proposal.
	proposal := runThreeElementRaw(t, "merge",
		"-base", selfModelPath, "-ours", selfModelPath, "-theirs", selfModelPath)
	proposalPath := filepath.Join(dir, "proposal.json")
	if err := os.WriteFile(proposalPath, proposal, 0o600); err != nil {
		t.Fatalf("write proposal: %v", err)
	}

	// 2. One reviewer's document: shape is {reviewer, decisions}.
	review, err := json.Marshal(map[string]any{
		"reviewer":  "probe",
		"decisions": []any{},
	})
	if err != nil {
		t.Fatalf("build review: %v", err)
	}
	reviewPath := filepath.Join(dir, "review.json")
	if err := os.WriteFile(reviewPath, review, 0o600); err != nil {
		t.Fatalf("write review: %v", err)
	}

	// 3. The resolution.
	result := decodeAuthorityResult(t, "review-resolve",
		"-merge", proposalPath,
		"-ours", selfModelPath, "-theirs", selfModelPath,
		"-review", reviewPath)
	limits, _ := result["authorityLimits"].([]any)
	if len(limits) == 0 {
		t.Fatalf("review-resolve emitted no authorityLimits")
	}

	declared := map[string]bool{}
	for _, match := range regexp.MustCompile("`([a-z][a-z0-9-]*)`").FindAllStringSubmatch(bullet[2], -1) {
		declared[match[1]] = true
	}
	var missing []string
	for _, raw := range limits {
		value, _ := raw.(string)
		if !declared[value] {
			missing = append(missing, value)
		}
	}
	if len(missing) > 0 {
		t.Errorf("§34.7 does not list review-resolve's authorityLimit(s): %v", missing)
	}
	if bullet[1] != itoa(len(limits)) {
		t.Errorf("§34.7 says review-resolve has %s limits; it emits %d", bullet[1], len(limits))
	}
}
