package plancheck

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// nowDocumentPath is the priority source of truth. Its own first rule is that it
// stays within one hundred lines, so a growth past that is a self-declared
// breach rather than a style preference.
const nowDocumentPath = "../../plan/NOW.md"

// nowLineLimit is the number NOW.md promises in its own 決まり line.
const nowLineLimit = 100

// TestNowStaysUnderOneHundredLines keeps plan/NOW.md inside the limit its own
// 決まり line declares. The limit was prose only: nothing in
// tools/repository-plan-check or tools/repository-health-check.sh read it, so a
// document could grow past the limit and the CI stayed green.
//
// The expectation is the limit itself, not today's line count, so adding lines
// up to the limit stays green and the document can still be reorganised.
func TestNowStaysUnderOneHundredLines(t *testing.T) {
	raw, err := os.ReadFile(nowDocumentPath)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	lines := strings.Split(body, "\n")
	// A trailing newline yields a final empty element that is not a line of the
	// document, so the counted lines are the non-empty tail plus every other
	// line.
	counted := len(lines)
	if strings.HasSuffix(body, "\n") {
		counted = len(lines) - 1
	}
	if counted > nowLineLimit {
		t.Fatalf("plan/NOW.md has %d lines, over the %d its own 決まり line declares:\n  %s",
			counted, nowLineLimit, nowDocumentPath)
	}
	if !strings.Contains(body, "100行以内に保つ") {
		t.Fatalf("plan/NOW.md no longer declares its own line limit, so the rule this test keeps has lost its statement")
	}
	// The limit is only meaningful if the document still names what to do when it
	// is reached: remove what has finished.
	if !strings.Contains(body, "終わったものを消す") {
		t.Fatalf("plan/NOW.md no longer says to remove what has finished when adding, so growth has no stated remedy")
	}
}

// TestNowLineLimitConstantMatchesTheDocument guards the constant against drift:
// if the document's own 決まり line changes the number, the test must be changed
// with it rather than silently keeping the old bound.
func TestNowLineLimitConstantMatchesTheDocument(t *testing.T) {
	raw, err := os.ReadFile(nowDocumentPath)
	if err != nil {
		t.Fatal(err)
	}
	declared := ""
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.Contains(line, "行以内に保つ") {
			continue
		}
		// The number is written inside a Japanese sentence, so a digit run is
		// the bound rather than a whitespace-separated field.
		for _, run := range strings.FieldsFunc(line, func(r rune) bool {
			return r < '0' || r > '9'
		}) {
			if run != "" {
				declared = run
				break
			}
		}
		if declared != "" {
			break
		}
	}
	if declared == "" {
		t.Fatalf("plan/NOW.md declares no line limit, so nothing keeps it inside one")
	}
	if declared != strconv.Itoa(nowLineLimit) {
		t.Fatalf("plan/NOW.md declares %s lines but this test keeps %d; change the constant with the rule",
			declared, nowLineLimit)
	}
}
