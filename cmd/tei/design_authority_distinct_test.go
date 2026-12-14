package main

import (
	"regexp"
	"strings"
	"testing"
)

// §34.7 states three figures: the total (合計N件), the per-projection counts, and the
// number of DISTINCT values after removing duplicates. The last one was stale — it
// said 23 while the bullets already carried 36 distinct values, left behind when the
// inventory grew from 6 projections to 8. Nothing checked it.
//
// This test derives the distinct count from the section's own bullets, so adding a
// projection cannot leave the figure behind.

func TestAuthorityLimitsInventoryStatesTheDistinctCount(t *testing.T) {
	section := authorityInventorySection(t)

	m := regexp.MustCompile(`重複を除いた異なり値は(\d+)件`).FindStringSubmatch(section)
	if m == nil {
		t.Fatalf("§34.7 does not state the distinct-value count")
	}

	seen := map[string]bool{}
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "- **`") {
			continue
		}
		colon := strings.Index(line, ": ")
		if colon < 0 {
			continue
		}
		for _, value := range regexp.MustCompile("`([a-z][a-z0-9-]*)`").FindAllStringSubmatch(line[colon:], -1) {
			seen[value[1]] = true
		}
	}
	if len(seen) == 0 {
		t.Fatalf("§34.7 lists no values to count")
	}
	if m[1] != itoa(len(seen)) {
		t.Fatalf("§34.7 says %s distinct values; its bullets list %d", m[1], len(seen))
	}
}
