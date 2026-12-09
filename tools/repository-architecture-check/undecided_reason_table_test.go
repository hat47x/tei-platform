package architecturecheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The design record classifies every `undecided` reason the evaluator can
// report. The classification is only useful while it matches the code: a reason
// added without a row, or a row left behind after a reason is removed, makes the
// record a claim about a past version.
//
// Measured need: the six reasons were read out of `reading.go` and written as
// one row each, and nothing kept the two in step. The `partial` side has the same
// check (`TestThePartialReasonTableNamesEveryReason`); this is its counterpart
// for the reasons a rule stops at instead of answering.
//
// This check compares the constants in
// internal/semantic/validationeval/reading.go with the rows of §15.5.2. It reads
// text on both sides: it cannot tell whether a row's claim ("reached" or "not
// reached") is true — the tests named in the rows measured that — only that every
// reason has a row and every row names a reason.

const (
	undecidedSourcePath = "../../internal/semantic/validationeval/reading.go"
	undecidedSection    = "### 15.5.2 undecided の理由6の分類"
)

// undecidedReasonRe finds `Name UndecidedReason = "wire-string"`.
var undecidedReasonRe = regexp.MustCompile(`Undecided[A-Za-z]+\s+UndecidedReason\s*=\s*"([^"]+)"`)

// TestTheUndecidedReasonTableNamesEveryReason fixes that the record's §15.5.2
// and the evaluator agree on the set of reasons.
func TestTheUndecidedReasonTableNamesEveryReason(t *testing.T) {
	source, err := os.ReadFile(filepath.FromSlash(undecidedSourcePath))
	if err != nil {
		t.Fatal(err)
	}
	record, err := os.ReadFile(filepath.FromSlash(designRecordPath))
	if err != nil {
		t.Fatal(err)
	}

	reasons := map[string]bool{}
	for _, match := range undecidedReasonRe.FindAllStringSubmatch(string(source), -1) {
		reasons[match[1]] = true
	}
	if len(reasons) == 0 {
		t.Fatal("no undecided reasons found in reading.go")
	}

	section := sectionOf(string(record), undecidedSection)
	if section == "" {
		t.Fatalf("the design record has no %q section", undecidedSection)
	}
	tableReasons := map[string]bool{}
	for _, line := range strings.Split(section, "\n") {
		if !tableRowRe.MatchString(line) {
			continue
		}
		reason := firstBackticked(line)
		if reason == "" {
			continue
		}
		tableReasons[reason] = true
	}

	for reason := range reasons {
		if !tableReasons[reason] {
			t.Errorf("the evaluator reports %q but §15.5.2 has no row for it; add the row or the reason is unreached-but-unrecorded", reason)
		}
	}
	for reason := range tableReasons {
		if !reasons[reason] {
			t.Errorf("§15.5.2 has a row for %q, which the evaluator no longer reports; the record describes a past version", reason)
		}
	}
}

// sectionOf returns the text from heading up to the next level-3 heading.
func sectionOf(record, heading string) string {
	i := strings.Index(record, heading)
	if i < 0 {
		return ""
	}
	rest := record[i+len(heading):]
	if j := strings.Index(rest, "\n### "); j >= 0 {
		return record[i : i+len(heading)+j]
	}
	return record[i:]
}

// firstBackticked returns the contents of the first backticked fragment on the
// line, which is the reason a classification row names.
func firstBackticked(line string) string {
	open := strings.Index(line, "`")
	if open < 0 {
		return ""
	}
	close := strings.Index(line[open+1:], "`")
	if close < 0 {
		return ""
	}
	return line[open+1 : open+1+close]
}
