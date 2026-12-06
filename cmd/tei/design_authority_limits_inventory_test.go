package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// `authorityLimits` tells a Consumer what NOT to conclude from a response. The
// strings are shown to users, so a limit that the implementation no longer states —
// or one it newly states — silently changes what a reader is warned about. §34.7 is
// the inventory; this file ties it to the responses actually emitted.

// decodeAuthorityResult decodes the result of one subcommand. The raw-run helper
// already exists in the package; this only adds the decode.
func decodeAuthorityResult(t *testing.T, args ...string) map[string]any {
	t.Helper()
	raw := runThreeElementRaw(t, args...)
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decode %v: %v", args, err)
	}
	if envelope.Result == nil {
		t.Fatalf("run %v wrote no result", args)
	}
	return envelope.Result
}

// authorityInventorySection returns §34.7.
func authorityInventorySection(t *testing.T) string {
	t.Helper()
	text := readFileOrFail(t, designDocPath)
	start := strings.Index(text, "### 34.7 ")
	if start < 0 {
		t.Fatalf("the design doc has no §34.7")
	}
	end := strings.Index(text[start:], "### 34.6 ")
	if end < 0 {
		t.Fatalf("§34.7 has no end marker")
	}
	return text[start : start+end]
}

// The inventory names every authorityLimit each measured projection emits, and
// attributes it to that projection.
func TestAuthorityLimitsInventoryMatchesTheRuntime(t *testing.T) {
	section := authorityInventorySection(t)

	// Each bullet is "- **`subcommand`**（N件）: `a`・`b`…"; the design doc writes it
	// without the leading "- " in some renderings, so match the bolded name.
	bullies := regexp.MustCompile("\\*\\*`([a-z][a-z-]*)`\\*\\*（(\\d+)件）: ([^\\n]*)")
	blocks := bullies.FindAllStringSubmatch(section, -1)
	if len(blocks) == 0 {
		t.Fatalf("§34.7 has no per-projection bullets")
	}

	measured := map[string][]string{
		"validate":    {"-model", selfModelPath},
		"crud-gaps":   {"-model", selfModelPath},
		"obligations": {"-model", selfModelPath},
		"impact":      {"-model", selfModelPath, "-subject-kind", "data", "-subject-id", "validationReport"},
		"diff":        {"-before", selfModelPath, "-after", selfModelPath},
		"merge":       {"-base", selfModelPath, "-ours", selfModelPath, "-theirs", selfModelPath},
		"history":     {"-model", selfModelPath},
	}

	for _, block := range blocks {
		name := block[1]
		declared := map[string]bool{}
		for _, match := range regexp.MustCompile("`([a-z][a-z0-9-]*)`").FindAllStringSubmatch(block[3], -1) {
			declared[match[1]] = true
		}

		args, ok := measured[name]
		if !ok {
			// merge-currentness and review-resolve need saved proposal/review files,
			// so they are measured by their own tests. Any OTHER unknown name means
			// §34.7 grew a projection this test cannot measure, which IS a gap.
			if name != "merge-currentness" && name != "review-resolve" {
				t.Errorf("§34.7 names %q, which this test does not know how to measure; add it", name)
			}
			continue
		}
		args = append([]string{name}, args...)
		result := decodeAuthorityResult(t, args...)
		limits, _ := result["authorityLimits"].([]any)
		if len(limits) == 0 {
			t.Errorf("%s emitted no authorityLimits", name)
			continue
		}

		var missing []string
		for _, raw := range limits {
			value, _ := raw.(string)
			if !declared[value] {
				missing = append(missing, value)
			}
		}
		if len(missing) > 0 {
			t.Errorf("§34.7 does not list %s's authorityLimit(s): %v", name, missing)
		}

		// And the stated per-projection count is right.
		if block[2] != itoa(len(limits)) {
			t.Errorf("§34.7 says %s has %s limits; it emits %d", name, block[2], len(limits))
		}
	}
}

// The section states the total it covers.
func TestAuthorityLimitsInventoryStatesTheTotal(t *testing.T) {
	section := authorityInventorySection(t)
	m := regexp.MustCompile(`合計(\d+)件`).FindStringSubmatch(section)
	if m == nil {
		t.Fatalf("§34.7 does not state a total")
	}
	// Sum the per-projection counts the section itself claims.
	sum := 0
	for _, b := range regexp.MustCompile("\\*\\*`[a-z][a-z-]*`\\*\\*（(\\d+)件）").FindAllStringSubmatch(section, -1) {
		n := 0
		for _, c := range b[1] {
			n = n*10 + int(c-'0')
		}
		sum += n
	}
	if m[1] != itoa(sum) {
		t.Fatalf("§34.7 says 合計%s件; its own bullets sum to %d", m[1], sum)
	}
}
