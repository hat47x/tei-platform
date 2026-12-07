package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The shared page is the one a business reader keeps (§56). Its words must
// describe the policy the table states, so this file pins what the page says
// for each policy. The expected words are written here from the policy's
// meaning, not read back from the renderer.

const reportPolicyManifest = "workspace: decision_report_policy_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const reportPolicyNative = `namespace sales

data Order {
    attribute purchase_amount type std.decimal
}
`

const reportPolicyOperators = "```tei\nnamespace sales\n\n" +
	"operator sales.rate:\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

func reportPolicyTable(policy string) string {
	return "<!-- tei: decision of sales.rate " + policy + " -->\n" +
		"| purchase_amount | answer |\n" +
		"| --- | --- |\n" +
		"| 0 ..< 10000 | 1 |\n" +
		"| 5000 .. | 2 |\n"
}

func reportPolicyWorkspace(t *testing.T, policy string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"tei.workspace.yaml":              reportPolicyManifest,
		"semantic/sales/order.tei":        reportPolicyNative,
		"semantic/sales/operators.tei.md": reportPolicyOperators,
		"semantic/sales/decisions.tei.md": reportPolicyTable(policy),
	} {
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

// A unique table's page says exactly one row applies, because that is what
// unique claims.
func TestReportSaysExactlyOneUnderUnique(t *testing.T) {
	loaded, err := Load(reportPolicyWorkspace(t, "unique"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	report := RenderDecisionReport(loaded.DecisionTables[0], nil)
	if !strings.Contains(report.Markdown, "一つの記録に当たる行はちょうど一つ") {
		t.Fatalf("the page does not say exactly one row under unique:\n%s", report.Markdown)
	}
	// The older page claimed the same thing for every policy; under first that
	// claim would be false, so the words must differ.
	if !strings.Contains(report.Markdown, "`unique`") {
		t.Fatalf("the page does not name the policy it describes:\n%s", report.Markdown)
	}
}

// A first table's page must not say exactly one row applies: under first the
// order is a priority and more than one row may apply.
func TestReportDoesNotClaimOneRowUnderFirst(t *testing.T) {
	loaded, err := Load(reportPolicyWorkspace(t, "first"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	report := RenderDecisionReport(loaded.DecisionTables[0], nil)
	if strings.Contains(report.Markdown, "一つの記録に当たる行はちょうど一つ") {
		t.Fatalf("the page claims exactly one row under first, which is false:\n%s", report.Markdown)
	}
	// The page states the priority in the reader's words.
	for _, want := range []string{"`first`", "表の順序が優先順位", "最初に当たった行が答え"} {
		if !strings.Contains(report.Markdown, want) {
			t.Fatalf("the page does not contain %q:\n%s", want, report.Markdown)
		}
	}
}

// The overlap finding stays on the page under first: the answer depends on the
// order, and a reader must be told which rows compete.
func TestReportKeepsTheOverlapUnderFirst(t *testing.T) {
	loaded, err := Load(reportPolicyWorkspace(t, "first"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	findings := AnalyzeDecisionTable(loaded.DecisionTables[0])
	report := RenderDecisionReport(loaded.DecisionTables[0], findings)
	// The page carries the finding in the policy's own words: under first the
	// overlap is reported because the answer depends on the order, not because
	// the table claimed exactly one row.
	if !strings.Contains(report.Markdown, "（重複）") {
		t.Fatalf("the page does not report the overlap under first:\n%s", report.Markdown)
	}
	if !strings.Contains(report.Markdown, "the answer depends on the table's order") {
		t.Fatalf("the overlap is not reported in first's own words:\n%s", report.Markdown)
	}
	if strings.Contains(report.Markdown, "hit policy unique needs exactly one row") {
		t.Fatalf("the page reports the overlap with unique's words under first:\n%s", report.Markdown)
	}
}
