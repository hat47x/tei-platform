package main

import (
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
		if strings.HasPrefix(trimmed, "1. ") || strings.HasPrefix(trimmed, "2. ") ||
			strings.HasPrefix(trimmed, "3. ") || strings.HasPrefix(trimmed, "4. ") ||
			strings.HasPrefix(trimmed, "5. ") || strings.HasPrefix(trimmed, "6. ") ||
			strings.HasPrefix(trimmed, "7. ") || strings.HasPrefix(trimmed, "8. ") ||
			strings.HasPrefix(trimmed, "9. ") {
			// Only top-level numbers count; nested bullets are indented and have no
			// number.
			numbered++
		}
	}
	var want int
	switch declared {
	case "5":
		want = 5
	case "6":
		want = 6
	case "7":
		want = 7
	case "8":
		want = 8
	default:
		t.Fatalf("the heading states %q, which this test does not know", declared)
	}
	if numbered != want {
		t.Fatalf("the heading says %d rules; the section has %d numbered lines", want, numbered)
	}
}
