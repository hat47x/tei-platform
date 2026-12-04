package main

import (
	"regexp"
	"strings"
	"testing"
)

// The guide's subcommand table has a "返すもの" (returns) column. For `validate` it
// listed four items as if they were the response, while validate emits sixteen
// fields; a reader could believe the report was only diagnostics plus three lists.
//
// A summary is legitimate, but it must SAY it is a summary and point at the
// authoritative list, otherwise the cell reads as complete.

// The validate row labels itself a summary and names the full field count.
func TestGettingStartedValidateRowIsMarkedAsASummary(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))

	row := regexp.MustCompile("\\| `validate` \\| `-model` \\| ([^|]*) \\|").FindStringSubmatch(section)
	if row == nil {
		t.Fatalf("the guide has no validate row in its subcommand table")
	}
	cell := row[1]

	for _, need := range []struct {
		text string
		why  string
	}{
		{"主なもの", "the cell must say it lists the main ones, not all of them"},
		{"全欄は CLI 契約表が正本", "the cell must point at the authoritative full list"},
		{"欄", "the cell must state how many fields the response has"},
	} {
		if !strings.Contains(cell, need.text) {
			t.Errorf("the validate row does not contain %q (%s): %s", need.text, need.why, cell)
		}
	}
}

// The stated field count equals what validate actually emits, read from the
// self-model fixture's validationReport element (the emitted shape).
func TestGettingStartedValidateRowFieldCountMatchesTheFixture(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))

	row := regexp.MustCompile("\\| `validate` \\| `-model` \\| ([^|]*) \\|").FindStringSubmatch(section)
	if row == nil {
		t.Fatalf("the guide has no validate row in its subcommand table")
	}
	claim := regexp.MustCompile("([0-9]+)欄").FindStringSubmatch(row[1])
	if claim == nil {
		t.Fatalf("the validate row does not state a field count")
	}

	want := len(validateReportFields(t))
	if claim[1] != itoa(want) {
		t.Fatalf("the guide says %s欄; the fixture declares %d fields", claim[1], want)
	}
}
