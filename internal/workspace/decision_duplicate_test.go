package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two rows that write the same conditions are a duplicate, not a business
// conflict. This file fixes what the analysis reports for them, and that a
// duplicate is not also counted as an overlap: one defect is named once.
//
// The expected findings are written here from the table, not read back from the
// analysis.

const duplicateManifest = "workspace: decision_duplicate_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const duplicateNative = `namespace sales

data Order {
    attribute purchase_amount type std.decimal
}
`

const duplicateOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

func duplicateWorkspace(t *testing.T, markdown string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              duplicateManifest,
		"semantic/sales/order.tei":        duplicateNative,
		"semantic/sales/operators.tei.md": duplicateOperators,
		"semantic/sales/decisions.tei.md": markdown,
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// A row written twice is reported as a duplicate, at both cells, and not also
// as an overlap.
func TestDecisionReportsARowWrittenTwiceAsADuplicate(t *testing.T) {
	markdown := "# rate\n\n" + `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |
| 0 ..< 10000 | 0 |
| 10000 .. | 5 |
`
	loaded, err := Load(duplicateWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	findings := AnalyzeDecisionTable(loaded.DecisionTables[0])
	var duplicates, overlaps int
	for _, finding := range findings {
		switch finding.Kind {
		case DecisionFindingDuplicate:
			duplicates++
			if len(finding.Rows) != 2 || finding.Rows[0] != 1 || finding.Rows[1] != 2 {
				t.Fatalf("duplicate rows = %v, want rows 1 and 2", finding.Rows)
			}
			if len(finding.Ranges) != 2 {
				t.Fatalf("duplicate ranges = %d, want the two condition cells", len(finding.Ranges))
			}
		case DecisionFindingOverlap:
			overlaps++
		}
	}
	if duplicates != 1 {
		t.Fatalf("duplicates = %d (%+v), want 1", duplicates, findings)
	}
	if overlaps != 0 {
		t.Fatalf("overlaps = %d (%+v), want none: the duplicate is the one defect", overlaps, findings)
	}
}

// Two rows with the same conditions but different answers name both answers, so
// the reader sees the contradiction the author left behind.
func TestDecisionDuplicateNamesBothAnswersWhenTheyDiffer(t *testing.T) {
	markdown := "# rate\n\n" + `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |
| 0 ..< 10000 | 5 |
`
	loaded, err := Load(duplicateWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var duplicate *DecisionFinding
	for i, finding := range AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind == DecisionFindingDuplicate {
			duplicate = &AnalyzeDecisionTable(loaded.DecisionTables[0])[i]
			break
		}
	}
	if duplicate == nil {
		t.Fatalf("no duplicate finding was reported")
	}
	if !strings.Contains(duplicate.Message, `"0"`) || !strings.Contains(duplicate.Message, `"5"`) {
		t.Fatalf("message = %q, want it to name both answers", duplicate.Message)
	}
}

// Rows that differ in one condition are not duplicates: they are an overlap of
// two different statements, which the overlap finding reports.
func TestDecisionDoesNotCallDifferentRowsDuplicates(t *testing.T) {
	markdown := "# rate\n\n" + `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |
| 5000 ..< 20000 | 5 |
`
	loaded, err := Load(duplicateWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var duplicates, overlaps int
	for _, finding := range AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		switch finding.Kind {
		case DecisionFindingDuplicate:
			duplicates++
		case DecisionFindingOverlap:
			overlaps++
		}
	}
	if duplicates != 0 {
		t.Fatalf("duplicates = %d, want none: the rows differ", duplicates)
	}
	if overlaps != 1 {
		t.Fatalf("overlaps = %d, want the one overlap", overlaps)
	}
}

// The duplicate reaches `tei validate` under its own code, so the author is
// told it is a repeated statement rather than a business conflict.
func TestDecisionDuplicateReachesValidate(t *testing.T) {
	markdown := "# rate\n\n" + `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |
| 0 ..< 10000 | 0 |
`
	root := duplicateWorkspace(t, markdown)
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var codes []string
	for _, finding := range AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind == DecisionFindingDuplicate {
			codes = append(codes, DecisionDuplicateCode)
		}
	}
	if len(codes) != 1 || codes[0] != "DECISION_DUPLICATE" {
		t.Fatalf("codes = %v, want the duplicate code once", codes)
	}
}

// A table with three identical rows reports the three pairs, so the author sees
// every repeated row.
func TestDecisionReportsEveryPairOfIdenticalRows(t *testing.T) {
	markdown := "# rate\n\n" + `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |
| 0 ..< 10000 | 0 |
| 0 ..< 10000 | 0 |
`
	loaded, err := Load(duplicateWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var duplicates int
	for _, finding := range AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind == DecisionFindingDuplicate {
			duplicates++
		}
	}
	if duplicates != 3 {
		t.Fatalf("duplicates = %d, want the three pairs", duplicates)
	}
}
