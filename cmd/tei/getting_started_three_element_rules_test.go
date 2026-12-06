package main

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The three-element CLI exits 0 when it produced a response and 2 when the
// arguments or the input failed. A structural problem (ok:false with diagnostics)
// still exits 0, which is easy to misread as success through the exit code alone.
// The guide states the rule; the contract states the same. These expectations keep
// both in place and keep them consistent with each other.

// The guide says ok:false does not change the exit code and tells the reader what
// to check instead.
func TestGettingStartedSaysStructuralProblemsDoNotChangeTheExitCode(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))

	for _, need := range []string{
		"終了コードは **0（応答を返した）か 2（引数・読込みの失敗）だけ**",
		"`ok:false` を終了コードで判定しないでください",
		"`severity:\"error\"`",
	} {
		if !strings.Contains(section, need) {
			t.Errorf("the guide does not teach %q", need)
		}
	}
}

// The guide's heading count matches the number of numbered rules, so a rule added
// without updating the heading is caught.
func TestGettingStartedRuleCountMatchesTheHeading(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))

	heading := "### 読み方で取り違えやすい"
	start := strings.Index(section, heading)
	if start < 0 {
		t.Fatalf("the guide has no reading-rules heading")
	}
	headingText := section[start+len(heading):]
	if end := strings.Index(headingText, "\n"); end >= 0 {
		headingText = headingText[:end]
	}
	declared := strings.TrimSuffix(strings.TrimSpace(headingText), "点")
	if declared == "" {
		t.Fatalf("the heading does not state a count: %q", headingText)
	}

	rest := section[start:]
	numbered := 0
	for _, line := range strings.Split(rest, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		if regexp.MustCompile(`^[1-9][0-9]*\. `).MatchString(trimmed) {
			// Only top-level numbers count; nested bullets are indented and have no
			// number.
			numbered++
		}
	}
	// The declared count is parsed rather than listed: a switch listing the accepted
	// numbers only moved the hard-coded list from the heading into this test, and it
	// had to be edited every time a rule was added (which is the same drift the
	// heading count is meant to catch).
	want, err := strconv.Atoi(declared)
	if err != nil {
		t.Fatalf("the heading states %q, which is not a number", declared)
	}
	if numbered != want {
		t.Fatalf("the heading says %d rules; the section has %d numbered lines", want, numbered)
	}
}
