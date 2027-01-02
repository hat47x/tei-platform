package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Issue #6113 lists eight discrepancies (TE-MS-01..08) between the three-element
// specification and the implementation. §35.1b records the measured position
// of all eight, including those that remain Owner decisions.
func readDesignCorpus(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repositoryRoot(t), "plan", "design", "THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md"))
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	return string(raw)
}

// temsStatusSection bounds the evidence to the specific section, not any
// later mention of a label or diagnostic.
func temsStatusSection(doc string) string {
	doc = strings.ReplaceAll(doc, "\r\n", "\n")
	_, section, ok := strings.Cut(doc, "\n### 35.1b ")
	if !ok {
		return ""
	}
	section, _, _ = strings.Cut(section, "\n### ")
	return section
}

// temsRows reads the existing three-column table, stopping when it ends.
// The optional final pipe is not part of the evidence cell.
func temsRows(section string) map[string][]string {
	_, table, ok := strings.Cut(section, "\n| 項目 | 現在地 | 実測 |\n")
	rows := map[string][]string{}
	if !ok {
		return rows
	}
	for _, line := range strings.Split(table, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := strings.SplitN(line, "|", 5)
		if len(cells) < 4 {
			continue
		}
		label := strings.TrimSpace(cells[1])
		if !strings.HasPrefix(label, "**TE-MS-") {
			continue
		}
		id, _, ok := strings.Cut(strings.TrimPrefix(label, "**"), "**")
		if ok {
			rows[id] = append(rows[id], cells[3])
		}
	}
	return rows
}

func hasTEMSMeasuredEvidence(rows map[string][]string, item, evidence string) bool {
	return len(rows[item]) == 1 && strings.Contains(rows[item][0], evidence)
}

// The eight findings enumerated by #6113 must be the complete TE-MS ID set.
func temsRowSetExact(rows map[string][]string) bool {
	if len(rows) != 8 {
		return false
	}
	for item := 1; item <= 8; item++ {
		label := "TE-MS-0" + string(rune('0'+item))
		if len(rows[label]) != 1 {
			return false
		}
	}
	return true
}

// Every TE-MS item appears exactly once as a row of the actual status table,
// and no undocumented ninth item can be mistaken for an existing finding.
func TestDesignDocRecordsEveryTEMSItem(t *testing.T) {
	rows := temsRows(temsStatusSection(readDesignCorpus(t)))
	if !temsRowSetExact(rows) {
		t.Errorf("the status table must have exactly one row for each TE-MS-01..08 and no other TE-MS IDs; got %v", rows)
	}

	const prefix = "\n### 35.1b status\n\n| 項目 | 現在地 | 実測 |\n| --- | --- | --- |\n"
	const other = "| **TE-MS-03** another item | status | relationId |\n"
	const row = "| **TE-MS-04** parallel relation | status | relationId |\n"
	const next = "\n### 35.2 next\n"
	var complete strings.Builder
	for item := 1; item <= 8; item++ {
		complete.WriteString("| **TE-MS-0" + string(rune('0'+item)) + "** finding | status | evidence |\n")
	}
	const extra = "| **TE-MS-09** unknown | status | evidence |\n"
	const first = "| **TE-MS-01** finding | status | evidence |\n"
	for _, tc := range []struct {
		name, body string
		exact      bool
	}{
		{"exact eight", complete.String(), true},
		{"extra ninth", complete.String() + extra, false},
		{"unknown replaces known", strings.Replace(complete.String(), first, extra, 1), false},
		{"missing", strings.Replace(complete.String(), first, "", 1), false},
		{"duplicate ID", complete.String() + first, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := temsRows(temsStatusSection(prefix + tc.body + next))
			if got := temsRowSetExact(rows); got != tc.exact {
				t.Fatalf("exact ID set = %t, want %t; rows=%v", got, tc.exact, rows)
			}
		})
	}
	for _, tc := range []struct {
		name, doc string
		rowCount  int
		evidence  bool
	}{
		{"normal", prefix + other + row + next, 1, true},
		{"optional final pipe", prefix + other + strings.TrimSuffix(row, "|\n") + "\n" + next, 1, true},
		{"deleted", prefix + other + next, 0, false},
		{"moved outside section", prefix + other + next + row, 0, false},
		{"moved outside table", prefix + other + "\nparagraph\n" + row + next, 0, false},
		{"wrong row evidence", prefix + other + strings.Replace(row, "relationId", "wrongEvidence", 1) + next, 1, false},
		{"duplicate", prefix + other + row + row + next, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := temsRows(temsStatusSection(tc.doc))
			if len(rows["TE-MS-04"]) != tc.rowCount || hasTEMSMeasuredEvidence(rows, "TE-MS-04", "relationId") != tc.evidence {
				t.Fatalf("rows=%v, want TE-MS-04 count=%d evidence=%t", rows, tc.rowCount, tc.evidence)
			}
		})
	}
}

// The same section states which items remain open.
func TestDesignDocStatesTheOpenTEMSItems(t *testing.T) {
	section := temsStatusSection(readDesignCorpus(t))

	for _, need := range []struct {
		text string
		why  string
	}{
		{"未決は1項目", "the count of Owner decisions must be stated"},
		{"TE-MS-02 の呼び名", "the naming decision must be named as open"},
		{"実装の穴は1件見つかり、直した", "the one defect found in implementation must be recorded as found and fixed"},
	} {
		if !strings.Contains(section, need.text) {
			t.Errorf("the status section is missing %q (%s)", need.text, need.why)
		}
	}
}

// Evidence belongs to the measured cell of the corresponding item, not to an
// unrelated row or another section.
func TestDesignDocRecordsTEMSMeasuredEvidence(t *testing.T) {
	rows := temsRows(temsStatusSection(readDesignCorpus(t)))
	for _, need := range []struct {
		item, text string
	}{
		{"TE-MS-01", "UNKNOWN_RELATION_KIND"},
		{"TE-MS-06", "MODEL_LOAD_FAILED"},
		{"TE-MS-04", "relationId"},
		{"TE-MS-03", "unknown field"},
	} {
		if !hasTEMSMeasuredEvidence(rows, need.item, need.text) {
			t.Errorf("%s is missing the evidence %q in its measured cell", need.item, need.text)
		}
	}
}
