package plancheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A section's subsections carry the section's own number: `## 77.` is followed
// by `### 77.1`, not by `### 76.1`. When a later change appends a section by
// copying a neighbour, the copied subsection numbers stay behind, and the
// document then shows `## 77.` above `### 76.1`. A business reader cannot tell
// which of the two is stale.
//
// plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md carried thirteen
// such subsections before this check existed (#988): §74 kept 71.x and §77 kept
// 76.x. The headings themselves were numbered in order, so the existing heading
// checks all passed — nothing compared a subsection with the section above it.
//
// The rule is held to the one document this workstream maintains. Other plan
// documents number their subsections to a list that crosses sections (a design
// obligation list continues across `## 13` and `## 14`), so a repository-wide
// rule would report history rather than drift. The narrow scope is stated so the
// next reader does not mistake this for a whole-plan guarantee.

const subsectionNumberDocument = "plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md"

var (
	planSectionHeadingRe    = regexp.MustCompile(`^## (\d+)\. `)
	planSubsectionHeadingRe = regexp.MustCompile(`^### (\d+)\.(\d+) `)
)

// subsectionNumberDrift returns the places in one document where a subsection's
// first number is not the number of the section it sits in.
//
// Fenced code blocks are skipped: an evidence record quotes the broken shape it
// reports, and that quotation is not a heading.
func subsectionNumberDrift(body string) []string {
	var out []string
	inFence := false
	section := -1
	sectionLine := ""
	for i, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := planSectionHeadingRe.FindStringSubmatch(line); m != nil {
			section = headingNumber(m[1])
			sectionLine = line
			continue
		}
		m := planSubsectionHeadingRe.FindStringSubmatch(line)
		if m == nil || section < 0 {
			continue
		}
		if headingNumber(m[1]) != section {
			out = append(out, "line "+decimal(i+1)+": "+strings.TrimSpace(line)+
				" sits under "+strings.TrimSpace(sectionLine))
		}
	}
	return out
}

// headingNumber parses the digits of a heading number, or -1 when they are not
// digits.
func headingNumber(text string) int {
	value := 0
	for _, r := range text {
		if r < '0' || r > '9' {
			return -1
		}
		value = value*10 + int(r-'0')
	}
	return value
}

// decimal writes a non-negative integer without a formatting import.
func decimal(value int) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

// The maintained design record states each subsection under its own section.
func TestDecisionDesignRecordSubsectionsCarryTheirSectionNumber(t *testing.T) {
	path := filepath.Join("..", "..", filepath.FromSlash(subsectionNumberDocument))
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", subsectionNumberDocument, err)
	}
	drift := subsectionNumberDrift(string(body))
	if len(drift) != 0 {
		t.Fatalf("%d subsections in %s do not carry their section's number:\n%s",
			len(drift), subsectionNumberDocument, strings.Join(drift, "\n"))
	}
}

// The check itself catches drift: a document whose subsection names a different
// section is reported. Guarding the guard is what keeps the next reader from
// trusting a check that quietly passes.
func TestSubsectionNumberDriftIsReported(t *testing.T) {
	body := strings.Join([]string{
		"## 76. a section",
		"### 76.1 its own subsection",
		"## 77. the next section",
		"### 76.1 a subsection left behind",
	}, "\n")
	drift := subsectionNumberDrift(body)
	if len(drift) != 1 {
		t.Fatalf("drift = %v, want the one left-behind subsection", drift)
	}
	if !strings.Contains(drift[0], "76.1") || !strings.Contains(drift[0], "77") {
		t.Fatalf("drift = %q, want it to name the subsection and the section", drift[0])
	}
}

// A subsection inside a fenced block is quoted evidence, not a heading.
func TestSubsectionNumberDriftSkipsFences(t *testing.T) {
	body := strings.Join([]string{
		"## 77. a section",
		"```",
		"### 76.1 quoted from the broken shape",
		"```",
		"### 77.1 the real subsection",
	}, "\n")
	if drift := subsectionNumberDrift(body); len(drift) != 0 {
		t.Fatalf("drift = %v, want none: the quoted shape is not a heading", drift)
	}
}
