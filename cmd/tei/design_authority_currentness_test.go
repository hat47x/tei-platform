package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// `merge-currentness` compares a saved merge proposal against the current ancestors.
// Like every projection it states authorityLimits, and §34.7 is the inventory that
// test ties to the runtime. It takes a saved proposal as input, so it cannot be run
// from the shared measured map: this file builds the proposal, measures the limits,
// and checks them against §34.7.

func TestAuthorityLimitsCoverMergeCurrentness(t *testing.T) {
	section := authorityInventorySection(t)

	bullet := regexp.MustCompile("\\*\\*`merge-currentness`\\*\\*（(\\d+)件）: ([^\n]*)").FindStringSubmatch(section)
	if bullet == nil {
		t.Fatalf("§34.7 does not list merge-currentness")
	}

	// The subcommand needs a saved merge proposal; produce one from the fixture.
	proposalRaw := runThreeElementRaw(t, "merge",
		"-base", selfModelPath, "-ours", selfModelPath, "-theirs", selfModelPath)
	proposalPath := filepath.Join(t.TempDir(), "proposal.json")
	if err := os.WriteFile(proposalPath, proposalRaw, 0o600); err != nil {
		t.Fatalf("write proposal: %v", err)
	}

	result := decodeAuthorityResult(t, "merge-currentness",
		"-base", selfModelPath, "-ours", selfModelPath, "-theirs", selfModelPath,
		"-proposal", proposalPath)
	limits, _ := result["authorityLimits"].([]any)
	if len(limits) == 0 {
		t.Fatalf("merge-currentness emitted no authorityLimits")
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
		t.Errorf("§34.7 does not list merge-currentness's authorityLimit(s): %v", missing)
	}
	if bullet[1] != itoa(len(limits)) {
		t.Errorf("§34.7 says merge-currentness has %s limits; it emits %d", bullet[1], len(limits))
	}
}
