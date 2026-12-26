package main

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Structural errors in validate and refusals under -gate are different:
// validate can exit 0 with ok:false, while a gate can exit 3 with ok:true.
func TestGettingStartedSaysStructuralProblemsDoNotChangeTheExitCode(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))

	for _, need := range []string{
		"`three-element validate`", "終了コード0", "終了コード2", "終了コード3",
		"`dev-check -gate`", "`result.mergeBlocking`",
		"`obligation-regression -gate`", "`removed`",
		"`result.gateRefused`", "`ok:true`",
		"`dev-check -gate` の終了コード0は、行に問題がないという意味ではありません",
		"`result.clean` は `false`", "`result.rowViolations`",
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
