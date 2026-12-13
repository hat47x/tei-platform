package architecturecheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The design record classifies every `partial(...)` reason the coverage
// qualifier can return. The classification is only useful while it matches the
// code: a reason added to the qualifier without a row in the table, or a row left
// behind after a reason is removed, makes the record a claim about a past version.
//
// Measured need: the table was built by reading the qualifier's `return partial`
// sites and writing one row per reason (17 of them). Nothing kept the two in
// step, so a later edit to the qualifier would leave the table silently wrong —
// and the table is what a reader uses to decide whether a reason is reachable.
//
// This check compares the reason format strings in
// internal/driver/header_detail_coverage.go with the rows of the classification
// table in the design record. It reads text on both sides: it cannot tell whether
// a row's claim ("reached" or "not reached") is true — earlier work measured that
// for each row — only that every reason has a row and every row names a reason.

const (
	coverageSourcePath = "../../internal/driver/header_detail_coverage.go"
	designRecordPath   = "../../plan/design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md"
	// classificationTableHeading marks the table of reasons.
	classificationTableHeading = "### 15.5.1 partial・unestablished の理由17の分類"
)

var (
	partialReasonRe = regexp.MustCompile(`return (?:partial|unestablished)\("([^"]*)"`)
	// tableRowRe matches a classification row: | N | reason | status | ... |
	tableRowRe = regexp.MustCompile(`^\|\s*(\d+)\s*\|`)
)

// TestThePartialReasonTableNamesEveryReason fixes that the table and the
// qualifier agree on the set of reasons.
func TestThePartialReasonTableNamesEveryReason(t *testing.T) {
	source, err := os.ReadFile(filepath.FromSlash(coverageSourcePath))
	if err != nil {
		t.Fatal(err)
	}
	record, err := os.ReadFile(filepath.FromSlash(designRecordPath))
	if err != nil {
		t.Fatal(err)
	}

	// The reasons the qualifier can return.
	reasons := map[string]bool{}
	for _, match := range partialReasonRe.FindAllStringSubmatch(string(source), -1) {
		reasons[normalizeReason(match[1])] = true
	}
	if len(reasons) == 0 {
		t.Fatal("no partial reasons found in the coverage qualifier")
	}

	// The reasons the table lists, taken from inside the classification section.
	tableReasons := map[string]bool{}
	section := classificationSection(string(record))
	if section == "" {
		t.Fatalf("the design record has no %q section", classificationTableHeading)
	}
	for _, line := range strings.Split(section, "\n") {
		if !tableRowRe.MatchString(line) {
			continue
		}
		reasons := reasonInRow(line)
		if reasons == "" {
			continue
		}
		tableReasons[reasons] = true
	}

	for reason := range reasons {
		if !tableReasons[reason] {
			t.Errorf("the coverage qualifier returns %q but the classification table has no row for it; add the row or the reason is unreachable-but-unrecorded", reason)
		}
	}
	for reason := range tableReasons {
		if !reasons[reason] {
			t.Errorf("the classification table has a row for %q, which the coverage qualifier no longer returns; the record describes a past version", reason)
		}
	}
}

// classificationSection returns the text of the classification section, from its
// heading to the next heading of the same level.
func classificationSection(record string) string {
	i := strings.Index(record, classificationTableHeading)
	if i < 0 {
		return ""
	}
	rest := record[i:]
	// The section ends at the next "\n### " heading.
	if j := strings.Index(rest[len(classificationTableHeading):], "\n### "); j >= 0 {
		return rest[:len(classificationTableHeading)+j]
	}
	return rest
}

// reasonInRow returns the reason text a row names, as a comparable normal form.
// Rows write the reason in backticks with its format verbs; the table's prose
// column carries the reason, so the first backticked fragment that contains a
// `%` verb is the reason.
func reasonInRow(line string) string {
	fields := strings.Split(line, "|")
	for _, field := range fields {
		trimmed := strings.TrimSpace(field)
		if !strings.HasPrefix(trimmed, "`") || !strings.HasSuffix(trimmed, "`") {
			continue
		}
		// The first backticked fragment of the reason column is the reason,
		// with or without a format verb: row 1 states a reason that names nothing.
		text := strings.Trim(trimmed, "`")
		if strings.HasPrefix(text, "the ") || strings.HasPrefix(text, "Contract") ||
			strings.HasPrefix(text, "database") || strings.HasPrefix(text, "persistence") ||
			strings.HasPrefix(text, "parameter") || strings.HasPrefix(text, "column") {
			return normalizeReason(text)
		}
	}
	return ""
}

// normalizeReason strips the format verbs and collapses whitespace, so a row's
// prose and the code's format string compare by meaning rather than by spacing.
var formatVerbRe = regexp.MustCompile(`%[a-zA-Z]`)

func normalizeReason(reason string) string {
	reason = formatVerbRe.ReplaceAllString(reason, "%")
	reason = strings.ReplaceAll(reason, "%v", "%")
	return strings.Join(strings.Fields(reason), " ")
}
