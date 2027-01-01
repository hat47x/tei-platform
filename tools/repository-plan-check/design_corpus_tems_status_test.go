package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Issue #6113 lists eight discrepancies (TE-MS-01..08) between the three-element
// specification and the implementation. The design doc's findings table named only
// one of them, so a reader could not tell which were still open. §35.1b records the
// measured position of all eight, including those that remain Owner decisions.
//
// These expectations keep that status table complete and keep the "no broken
// implementation" claim from being written without the counts that support it.

// designCorpusSection returns the part of the design doc from §33 onward.
func designCorpusSection(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repositoryRoot(t), "plan", "design", "THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md"))
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	doc := string(raw)
	start := strings.Index(doc, "### 33.")
	if start < 0 {
		t.Fatalf("the design doc has no §33")
	}
	return doc[start:]
}

// Every TE-MS item appears as a ROW of the status table, not merely as a mention
// elsewhere in the section: a dropped row must not be masked by the label appearing
// in the "these are still open" sentence.
func TestDesignDocRecordsEveryTEMSItem(t *testing.T) {
	section := designCorpusSection(t)

	for item := 1; item <= 8; item++ {
		label := "TE-MS-0" + string(rune('0'+item))
		found := false
		for _, line := range strings.Split(section, "\n") {
			trimmed := strings.TrimSpace(line)
			// The status table's rows begin with a bolded label.
			if strings.HasPrefix(trimmed, "| **"+label+"**") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("the status table has no row for %s; a mention elsewhere does not record its measured position", label)
		}
	}
}

// The table states which items remain open, so a reader does not have to infer it.
func TestDesignDocStatesTheOpenTEMSItems(t *testing.T) {
	section := designCorpusSection(t)

	for _, need := range []struct {
		text string
		why  string
	}{
		{"未決は1項目", "the count of Owner decisions must be stated"},
		{"TE-MS-02 の呼び名", "the naming decision must be named as open"},
		// The section must say what remains broken. It may state "nothing is broken"
		// or record a specific defect that was found and fixed; both are honest,
		// and a blanket "nothing is broken" was no longer true once
		// MANUAL_ACTIVITY_NAMES_FUNCTIONS closed a silent contradiction.
		{"実装の穴は1件見つかり、直した", "the one defect found in implementation must be recorded as found and fixed"},
	} {
		if !strings.Contains(section, need.text) {
			t.Errorf("the status section is missing %q (%s)", need.text, need.why)
		}
	}
}

// The measured evidence for the satisfied items is recorded, not just the verdict.
func TestDesignDocRecordsTEMSMeasuredEvidence(t *testing.T) {
	section := designCorpusSection(t)

	for _, need := range []struct {
		text string
		why  string
	}{
		{"UNKNOWN_RELATION_KIND", "TE-MS-01 is shown by the emitted code"},
		{"MODEL_LOAD_FAILED", "TE-MS-06 is shown by the refusal"},
		{"relationId", "TE-MS-04 is shown by the declared attribute"},
		{"unknown field", "TE-MS-03 is shown by the rejection message"},
	} {
		if !strings.Contains(section, need.text) {
			t.Errorf("the status section does not show the evidence %q (%s)", need.text, need.why)
		}
	}
}
