package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The report is checked against what the table states and what the analysis
// proves. The expected text below is written from the table, not read back from
// the renderer: a page that copies the input would check nothing.

const reportManifest = "workspace: decision_report_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const reportNative = `namespace sales

data Order {
    attribute member_class type std.text
    attribute purchase_amount type std.decimal
}
`

const reportOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes member_class: text\n" +
	"  takes purchase_amount: number\n\n" +
	"operator band:\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

// reportNumberTable is a decision over one number input. The analysis decides
// coverage for a table whose only input is a number, so this is the table that
// can have no finding at all.
const reportNumberTable = `<!-- tei: decision of sales.band unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |
| 10000 .. | 5 |
`

const reportTable = `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
| "standard" | 10000 .. | 5 |
| "premium" | 0 .. | 10 |
`

func reportWorkspace(t *testing.T, tables string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              reportManifest,
		"semantic/sales/order.tei":        reportNative,
		"semantic/sales/operators.tei.md": reportOperators,
		"semantic/sales/decisions.tei.md": tables,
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

// The page names the decision, its source, its inputs and every row, so a
// business reader sees the whole statement on one page.
func TestDecisionReportStatesTheTable(t *testing.T) {
	loaded, err := Load(reportWorkspace(t, reportTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	reports := RenderDecisionReports(loaded)
	if len(reports) != 1 {
		t.Fatalf("reports = %d, want 1", len(reports))
	}
	report := reports[0]
	if got, want := report.Operator, "sales.rate"; got != want {
		t.Fatalf("operator = %q, want %q", got, want)
	}
	if got, want := report.File, "semantic/sales/decisions.tei.md"; got != want {
		t.Fatalf("file = %q, want %q", got, want)
	}
	for _, want := range []string{
		"# sales.rate",
		"`semantic/sales/decisions.tei.md`",
		"`unique`",
		"## 読む値",
		"| member_class | text |",
		"| purchase_amount | number |",
		"## 判定表",
		"| 1 |",
		"| 2 |",
		"| 3 |",
		"| 0 |",
		"| 5 |",
		"| 10 |",
	} {
		if !strings.Contains(report.Markdown, want) {
			t.Fatalf("the page does not contain %q:\n%s", want, report.Markdown)
		}
	}
}

// A table the analysis can fault shows the finding, its witness and the rows it
// is about, so a reader can check the proof on the page.
func TestDecisionReportShowsTheFindingAndItsWitness(t *testing.T) {
	const overlap = `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 5000 | 0 |
| "standard" | 4000 ..< 10000 | 5 |
`
	loaded, err := Load(reportWorkspace(t, overlap))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	report := RenderDecisionReports(loaded)[0]
	for _, want := range []string{
		"## 検査結果",
		"同じ記録に二つの行が当たる（重複）",
		"row 1 and row 2",
		"反例の記録:",
		"関係する行:",
	} {
		if !strings.Contains(report.Markdown, want) {
			t.Fatalf("the page does not contain %q:\n%s", want, report.Markdown)
		}
	}
	// The witness is written with the input names of the table.
	if !strings.Contains(report.Markdown, "member_class = ") {
		t.Fatalf("the witness does not name the input:\n%s", report.Markdown)
	}
}

// A table with nothing to prove says so, and says what that is worth: the
// absence of a finding is not the table being right.
func TestDecisionReportSaysWhatNoFindingMeans(t *testing.T) {
	loaded, err := Load(reportWorkspace(t, reportNumberTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	page := RenderDecisionReports(loaded)[0].Markdown
	for _, want := range []string{
		"## 検査結果",
		"証明できた重複も漏れもありません",
		"**これは表が正しいという意味ではありません。**",
		"実DBの行",
		"Ownerの受理は別の資格です",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page does not contain %q:\n%s", want, page)
		}
	}
}

// A table the analysis cannot decide says so on the page, in the same place a
// finding would appear. A reader must not read silence as agreement.
func TestDecisionReportSaysWhenTheAnalysisCannotDecide(t *testing.T) {
	loaded, err := Load(reportWorkspace(t, reportTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	page := RenderDecisionReports(loaded)[0].Markdown
	if !strings.Contains(page, "この解析では決められない") {
		t.Fatalf("the page does not say the analysis could not decide:\n%s", page)
	}
}

// The page is a projection: it does not change the table it renders, and the
// table's own bytes are untouched.
func TestDecisionReportDoesNotChangeTheSource(t *testing.T) {
	root := reportWorkspace(t, reportTable)
	path := filepath.Join(root, "semantic", "sales", "decisions.tei.md")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	_ = RenderDecisionReports(loaded)
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("rendering the report changed the decision source")
	}
}

// A decision that states the range it answers for shows that range on the page,
// so a reader sees the scope the analysis proved against.
func TestDecisionReportShowsTheStatedDomain(t *testing.T) {
	markdown := "# discount\n\n" + `<!-- tei: decision of sales.rate unique within purchase_amount 0 .. -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
	root := t.TempDir()
	for _, file := range []struct{ path, content string }{
		{"tei.workspace.yaml", domainManifest},
		{"semantic/sales/order.tei", domainNative},
		{"semantic/sales/operators.tei.md", domainOperators},
		{"semantic/sales/decisions.tei.md", markdown},
	} {
		full := filepath.Join(root, filepath.FromSlash(file.path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(file.content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	page := RenderDecisionReports(loaded)[0].Markdown
	if !strings.Contains(page, "答える範囲") {
		t.Fatalf("the page does not show the stated domain:\n%s", page)
	}
	if !strings.Contains(page, "`purchase_amount 0 ..`") {
		t.Fatalf("the page does not write the domain as the table writes it:\n%s", page)
	}
}

// Every decision of a Load gets a page, in the order the Load read them.
func TestDecisionReportsRenderEveryTable(t *testing.T) {
	const twoTables = reportTable + `
<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "gold" | 0 .. | 20 |
`
	loaded, err := Load(reportWorkspace(t, twoTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	reports := RenderDecisionReports(loaded)
	if len(reports) != 2 {
		t.Fatalf("reports = %d, want 2", len(reports))
	}
	if reports[0].Operator != "sales.rate" || reports[1].Operator != "sales.rate" {
		t.Fatalf("report operators = %q and %q", reports[0].Operator, reports[1].Operator)
	}
}
