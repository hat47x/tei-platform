package operations

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tei/internal/workspace"
)

// The decision table analysis is checked against tables written as a business
// reader writes them. The expected findings are written in this file before the
// analysis runs: which rows overlap, which record has no row, and whether the
// analysis says it cannot decide. Nothing below is read back from the analysis.

// decisionOperators declares the three operators the tables below use. A
// decision names an operator; the operator's inputs are the columns.
const decisionOperators = "```tei\n" + `namespace sales

operator rate:
  takes member_class: text
  takes purchase_amount: number

operator class_of_member:
  takes member_class: text

operator rate_for_amount:
  takes purchase_amount: number

operator rate_for_group:
  takes a: text
  takes b: text
  takes n: number
` + "```\n"

const decisionNativeSource = `namespace sales

data Order {
    attribute member_class type std.text
    attribute purchase_amount type std.decimal
}
`

// writeDecisionWorkspace writes a minimal Workspace: the Data in the native
// grammar, the operators and the decision table in a TEI Markdown source. The
// native source declares the shape of the records; the marked table states the
// decision.
func writeDecisionWorkspace(t *testing.T, markdown string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "semantic", "sales"), 0o755); err != nil {
		t.Fatalf("create semantic dir: %v", err)
	}
	manifest := `workspace: decision_table_test
formatVersion: 1
sources:
  - semantic
languages:
  - tei.authoring/v1
`
	if err := os.WriteFile(filepath.Join(root, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "order.tei"), []byte(decisionNativeSource), 0o644); err != nil {
		t.Fatalf("write native source: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "decisions.tei.md"), []byte(decisionOperators+markdown), 0o644); err != nil {
		t.Fatalf("write markdown source: %v", err)
	}
	return root
}

// A decision whose rows state every value they speak about has no finding that
// proves a defect. It reports nothing, which is not a claim that the answers
// are the business's answers.
func TestDecisionTableAnalysisReportsNothingForACoveredTable(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
| "standard" | 10000 .. | 5 |
| "premium" | 0 .. | 10 |
`
	root := writeDecisionWorkspace(t, markdown)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables) != 1 {
		t.Fatalf("decision tables = %d, want 1", len(loaded.DecisionTables))
	}
	for _, finding := range workspace.AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind != workspace.DecisionFindingUnproved {
			t.Fatalf("finding %+v was reported, want none that proves a defect", finding)
		}
	}
}

// Two rows that accept the same record under unique are an overlap, whatever
// their answers are. The expected pair is written here: row 3 covers [5000,
// 8000], which lies inside row 1's [0, 10000), and does not reach row 2.
func TestDecisionTableAnalysisProvesOverlapWithAConcreteRecord(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
| "standard" | 10000 .. | 5 |
| "standard" | 5000 .. 8000 | 3 |
`
	root := writeDecisionWorkspace(t, markdown)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var overlaps []workspace.DecisionFinding
	for _, finding := range workspace.AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind == workspace.DecisionFindingOverlap {
			overlaps = append(overlaps, finding)
		}
	}
	if len(overlaps) != 1 {
		t.Fatalf("overlaps = %d, want the one pair of rows 1 and 3", len(overlaps))
	}
	overlap := overlaps[0]
	if got, want := decisionRowKeys(overlap.Rows), "1,3"; got != want {
		t.Fatalf("overlap rows = %q, want %q", got, want)
	}
	if len(overlap.Witness) != 2 {
		t.Fatalf("witness = %v, want one value per input", overlap.Witness)
	}
	if got, want := overlap.Witness[0].Input, "member_class"; got != want {
		t.Fatalf("first witness input = %q, want %q", got, want)
	}
	if got, want := overlap.Witness[0].Value, `"standard"`; got != want {
		t.Fatalf("witness member class = %q, want %q", got, want)
	}
}

// A record the rows leave out is a gap. Narrowing the second standard row to
// [10000, 20000] leaves every record above 20000 without a row.
func TestDecisionTableAnalysisProvesAGapAboveTheWrittenRegion(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
| "standard" | 10000 .. 20000 | 5 |
`
	root := writeDecisionWorkspace(t, markdown)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var gaps []workspace.DecisionFinding
	for _, finding := range workspace.AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind == workspace.DecisionFindingGap {
			gaps = append(gaps, finding)
		}
	}
	if len(gaps) != 1 {
		t.Fatalf("gaps = %d, want one gap above 20000", len(gaps))
	}
	if got, want := gaps[0].Witness[1].Value, "20001"; got != want {
		t.Fatalf("witness amount = %q, want %q", got, want)
	}
}

// A hole between two rows is a gap, and the witness is a number inside the
// hole: [0, 10000) followed by [10001, +inf) leaves 10000 and everything
// strictly between 10000 and 10001 uncovered. The expected witness is the
// midpoint 10000.5, written the way `tei decide` reads a number.
func TestDecisionTableAnalysisProvesAHoleBetweenTwoRows(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.rate_for_amount unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |
| 10001 .. | 5 |
`
	root := writeDecisionWorkspace(t, markdown)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var gaps []workspace.DecisionFinding
	for _, finding := range workspace.AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind == workspace.DecisionFindingGap {
			gaps = append(gaps, finding)
		}
	}
	if len(gaps) != 1 {
		t.Fatalf("gaps = %d, want the one hole between 10000 and 10001", len(gaps))
	}
	if got, want := gaps[0].Witness[0].Value, "10000.5"; got != want {
		t.Fatalf("witness amount = %q, want the midpoint of the hole %q", got, want)
	}
}

// A row that ends where the next begins leaves no hole, even when each side
// writes a different open or closed writing of the shared number.
func TestDecisionTableAnalysisDoesNotReportAHoleWhenRowsMeet(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.rate_for_amount unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |
| 10000 ..< 20000 | 5 |
| 20000 .. | 10 |
`
	root := writeDecisionWorkspace(t, markdown)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, finding := range workspace.AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind == workspace.DecisionFindingGap {
			t.Fatalf("gap %+v was reported; row 1 ends at 10000 and row 2 starts there", finding)
		}
	}
}

// The same findings must reach `tei validate`, not just the analysis function:
// a finding nobody prints is not a finding the author sees.
func TestDecisionTableFindingsReachValidate(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 5000 | 0 |
| "standard" | 4000 ..< 10000 | 5 |
`
	root := writeDecisionWorkspace(t, markdown)
	result, err := ValidateWorkspace(root)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	var decisions []workspace.ProjectedDiagnostic
	for _, diagnostic := range result.Diagnostics {
		if strings.HasPrefix(diagnostic.Diagnostic.Code, "DECISION_") {
			decisions = append(decisions, diagnostic)
		}
	}
	if len(decisions) == 0 {
		t.Fatalf("validate reported no decision finding; the table has an overlap at 4000..<5000")
	}
	var sawOverlap bool
	for _, diagnostic := range decisions {
		if diagnostic.Diagnostic.Code != workspace.DecisionOverlapCode {
			continue
		}
		sawOverlap = true
		if diagnostic.Diagnostic.Subject == nil || diagnostic.Diagnostic.Subject.ID != "sales.rate" {
			t.Fatalf("subject = %+v, want the operator the decision is of", diagnostic.Diagnostic.Subject)
		}
		if len(diagnostic.Sources) == 0 {
			t.Fatalf("the overlap has no source range; a finding the author cannot open is not reported where they wrote it")
		}
	}
	if !sawOverlap {
		t.Fatalf("codes = %v, want an overlap", decisionCodesOf(decisions))
	}
}

// A table the analysis cannot decide is reported as unproved rather than as
// agreement, and the CLI reports the DECISION_UNPROVED code for it.
func TestDecisionTableAnalysisSaysWhenItCannotDecide(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.class_of_member unique -->
| member_class | answer |
| --- | --- |
| "standard" | 0 |
| "premium" | 5 |
`
	root := writeDecisionWorkspace(t, markdown)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	findings := workspace.AnalyzeDecisionTable(loaded.DecisionTables[0])
	if len(findings) != 1 || findings[0].Kind != workspace.DecisionFindingUnproved {
		t.Fatalf("findings = %+v, want one unproved finding (a text input states no value set)", findings)
	}
	// The same table reaches validate as DECISION_UNPROVED: the author is told
	// that the analysis could not decide, never that the table is correct.
	result, err := ValidateWorkspace(root)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	var sawUnproved bool
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Diagnostic.Code == workspace.DecisionUnprovedCode {
			sawUnproved = true
			if got, want := diagnostic.Diagnostic.Severity, "warning"; string(got) != want {
				t.Fatalf("severity = %q, want %q", got, want)
			}
		}
	}
	if !sawUnproved {
		t.Fatalf("validate did not report %s for a table it cannot decide", workspace.DecisionUnprovedCode)
	}
}

// An input the operator does not take is refused when the Workspace is read:
// the table would state a condition nobody declared. The expected message names
// the input.
func TestDecisionTableRefusesAColumnTheOperatorDoesNotTake(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.rate unique -->
| member_class | amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
`
	root := writeDecisionWorkspace(t, markdown)
	_, err := workspace.Load(root)
	if err == nil {
		t.Fatalf("load succeeded; the column amount is not an input of sales.rate")
	}
	if !strings.Contains(err.Error(), "declares no input named") {
		t.Fatalf("message = %q, want it to name the unknown input", err.Error())
	}
}

func decisionRowKeys(rows []int) string {
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		parts = append(parts, strconv.Itoa(row))
	}
	return strings.Join(parts, ",")
}

func decisionCodesOf(diagnostics []workspace.ProjectedDiagnostic) []string {
	out := make([]string, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		out = append(out, diagnostic.Diagnostic.Code)
	}
	return out
}

func TestDecisionTableGapKeepsDistinctTextTuples(t *testing.T) {
	markdown := `<!-- tei: decision of sales.rate_for_group unique -->
| a | b | n | answer |
| --- | --- | --- | --- |
| "x;b=y" | "z" | 0 ..< 10 | 0 |
| "x" | "y;b=z" | 10 ..< 20 | 1 |
| "x;b=y" | "z" | 20 .. | 2 |
`
	loaded, err := workspace.Load(writeDecisionWorkspace(t, markdown))
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.DecisionTables) != 1 {
		t.Fatalf("decision tables = %d, want one", len(loaded.DecisionTables))
	}
	var found bool
	for _, finding := range workspace.AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind == workspace.DecisionFindingOverlap {
			t.Fatalf("different groups cannot overlap: %+v", finding)
		}
		if finding.Kind != workspace.DecisionFindingGap || len(finding.Witness) != 3 ||
			finding.Witness[0].Value != `"x;b=y"` {
			continue
		}
		if found || finding.Witness[0].Input != "a" ||
			finding.Witness[1].Input != "b" || finding.Witness[1].Value != `"z"` ||
			finding.Witness[2].Input != "n" || finding.Witness[2].Value != "15" ||
			decisionRowKeys(finding.Rows) != "1,3" || len(finding.Ranges) != 2 {
			t.Fatalf("wrong witness or source rows for the gap: %+v", finding)
		}
		found = true
	}
	if !found {
		t.Fatal("rows 1 and 3 leave n=15 uncovered; row 2 belongs to another text tuple")
	}
}
