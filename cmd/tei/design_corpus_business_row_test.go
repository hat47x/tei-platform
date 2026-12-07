package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// §35.1 has three rows: Data, Function, Business. Data and Function each have a test
// tying their count AND their named members to the fixture. Business — the last row —
// had neither: it stated "3" and named three roles in prose, and nothing compared
// either to the model.
//
// The row also makes a claim about manual activities (「人の判断は manual: true の
// 活動とし、Function に対応させない」), which Validate now enforces
// (MANUAL_ACTIVITY_NAMES_FUNCTIONS). This file pins the row to the fixture.

// corpusBusinessRow returns §35.1's Business row.
func corpusBusinessRow(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(designDocPath)
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	text := string(raw)
	start := strings.Index(text, "### 35.1 ")
	if start < 0 {
		t.Fatalf("the design doc has no §35.1")
	}
	end := strings.Index(text[start:], "### 35.1b")
	if end < 0 {
		t.Fatalf("§35.1 has no end marker")
	}
	section := text[start : start+end]

	rowStart := strings.Index(section, "| Business |")
	if rowStart < 0 {
		t.Fatalf("§35.1 has no Business row")
	}
	rowEnd := strings.Index(section[rowStart:], "\n")
	if rowEnd < 0 {
		t.Fatalf("the Business row has no end")
	}
	return section[rowStart : rowStart+rowEnd]
}

// The row's count equals the fixture's Business element count.
func TestDesignBusinessRowCountMatchesTheFixture(t *testing.T) {
	row := corpusBusinessRow(t)
	model := loadSelfModel(t)

	match := regexp.MustCompile(`\| Business \| (\d+) \|`).FindStringSubmatch(row)
	if match == nil {
		t.Fatalf("the Business row does not state a count")
	}
	if match[1] != itoa(len(model.BusinessElements)) {
		t.Fatalf("the Business row says %s elements; the fixture has %d", match[1], len(model.BusinessElements))
	}
}

// The row names every Business element the fixture declares.
func TestDesignBusinessRowNamesEveryElement(t *testing.T) {
	row := corpusBusinessRow(t)
	model := loadSelfModel(t)

	for _, business := range model.BusinessElements {
		// The row may spell a role in prose (モデル著者) rather than use the id; the
		// fixture's Name fields carry the display name.
		// The row must name the element by its ID in backticks. A bare display word
		// ("Owner") is not an identifier: the earlier form of this row used only prose,
		// and removing just the backticked id left the prose behind and passed
		// (found by mutation).
		if strings.Contains(row, "`"+business.ID+"`") {
			continue
		}
		t.Errorf("the Business row does not name the element id %q in backticks; it reads: %s", business.ID, row)
	}
}

// The row's manual claim matches the fixture's activities: the self-model keeps
// human judgement as manual activities, and Validate rejects a manual activity that
// also names Functions.
func TestDesignBusinessRowManualClaimMatchesTheFixture(t *testing.T) {
	model := loadSelfModel(t)

	var manualActivities, mappedActivities int
	for _, business := range model.BusinessElements {
		for _, activity := range business.Activities {
			if activity.Manual {
				manualActivities++
				if len(activity.FunctionIDs) > 0 {
					t.Errorf("activity %q is manual but also names Functions; the row says human judgement is manual and does not map to Functions", activity.ID)
				}
				continue
			}
			mappedActivities++
		}
	}
	if manualActivities == 0 {
		t.Errorf("the fixture declares no manual activity; the row's manual claim would have no witness")
	}
	if mappedActivities == 0 {
		t.Errorf("the fixture declares no non-manual activity; the row's Function mapping would have no witness")
	}
}
