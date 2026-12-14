package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The shared page is the one a business reader keeps (§56). A decision that is
// applied after another, and that reads that answer as an input, has to show
// both on the page: the reader cannot verify an answer whose source is not
// written. This file pins what the page says for the order and the feed (§61,
// §78).
//
// The expected words are written here from the marks, not read back from the
// renderer.

const reportOrderManifest = "workspace: decision_report_order_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const reportOrderNative = `namespace sales

data Order {
    attribute purchase_amount type std.decimal
}
`

const reportOrderOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator final_rate:\n" +
	"  takes purchase_amount: number\n" +
	"  takes band: number\n" +
	"```\n"

const reportOrderTables = `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |

<!-- tei: decision of sales.final_rate unique after sales.rate takes band -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 ..< 10000 | 1 | 10 |
`

func reportOrderWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"tei.workspace.yaml":              reportOrderManifest,
		"semantic/sales/order.tei":        reportOrderNative,
		"semantic/sales/operators.tei.md": reportOrderOperators,
		"semantic/sales/decisions.tei.md": reportOrderTables,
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

// A page for a decision that is applied after another, and reads its answer,
// states both: the order and the input the answer reaches.
func TestReportStatesTheOrderAndTheFeed(t *testing.T) {
	loaded, err := Load(reportOrderWorkspace(t))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables) != 2 {
		t.Fatalf("decision tables = %d, want 2", len(loaded.DecisionTables))
	}
	report := RenderDecisionReport(loaded.DecisionTables[1], nil)
	// The page names the earlier decision, and says its answer reaches band.
	for _, want := range []string{
		"- 順序:",
		"`sales.rate` の後に当て",
		"`band` に入れる",
	} {
		if !strings.Contains(report.Markdown, want) {
			t.Fatalf("the page does not contain %q:\n%s", want, report.Markdown)
		}
	}
}

// A decision applied after another with no feed says the order alone, and says
// the answer is not passed: a reader must not assume an answer arrives.
func TestReportStatesAnOrderWithoutAFeed(t *testing.T) {
	tables := strings.Replace(reportOrderTables, " after sales.rate takes band", " after sales.rate", 1)
	root := reportOrderWorkspace(t)
	path := filepath.Join(root, "semantic", "sales", "decisions.tei.md")
	if err := os.WriteFile(path, []byte(tables), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	report := RenderDecisionReport(loaded.DecisionTables[1], nil)
	for _, want := range []string{"- 順序:", "`sales.rate` の後に当てる", "答えは渡さない"} {
		if !strings.Contains(report.Markdown, want) {
			t.Fatalf("the page does not contain %q:\n%s", want, report.Markdown)
		}
	}
}

// A page for a decision with no order says nothing about one: the section is
// not written when the table states no dependency.
func TestReportStaysQuietWhenTheTableStatesNoOrder(t *testing.T) {
	loaded, err := Load(reportOrderWorkspace(t))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	report := RenderDecisionReport(loaded.DecisionTables[0], nil)
	if strings.Contains(report.Markdown, "- 順序:") {
		t.Fatalf("the page states an order the table does not have:\n%s", report.Markdown)
	}
}
