package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A table that states an order cannot become a Go function (§80), and the page
// has to say so where the table is described (§81). This file fixes the verdict
// and the page's words.
//
// The expected words are written here from the limit, not read back from the
// renderer.

const codegenVerdictManifest = "workspace: decision_codegen_verdict_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const codegenVerdictNative = `namespace sales

data Order {
    attribute purchase_amount type std.decimal
}
`

const codegenVerdictOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator final_rate:\n" +
	"  takes purchase_amount: number\n" +
	"  takes band: number\n" +
	"```\n"

// An ordered table: it reads the earlier answer, so no Go function can be made
// from it.
const codegenOrderedTable = `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |

<!-- tei: decision of sales.final_rate unique after sales.rate takes band -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 ..< 10000 | 1 | 10 |
`

// A table with no order: it can be lowered.
const codegenPlainTable = `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |
`

func codegenVerdictWorkspace(t *testing.T, tables string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"tei.workspace.yaml":              codegenVerdictManifest,
		"semantic/sales/order.tei":        codegenVerdictNative,
		"semantic/sales/operators.tei.md": codegenVerdictOperators,
		"semantic/sales/decisions.tei.md": tables,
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

// An ordered table is not lowerable, and the reason names the decision it waits
// for and says why a generated function cannot decide it.
func TestCodegenVerdictRefusesAnOrderedTable(t *testing.T) {
	loaded, err := Load(codegenVerdictWorkspace(t, codegenOrderedTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	verdict := DecisionCodegenVerdictFor(loaded.DecisionTables[1])
	if verdict.Lowerable {
		t.Fatalf("an ordered table was reported lowerable")
	}
	for _, want := range []string{"`sales.rate`", "Go の関数へは下げられない", "Workspace を持たない"} {
		if !strings.Contains(verdict.Reason, want) {
			t.Fatalf("reason = %q, want it to contain %q", verdict.Reason, want)
		}
	}
}

// A table with no order is lowerable, and states no reason.
func TestCodegenVerdictAcceptsATableWithNoOrder(t *testing.T) {
	loaded, err := Load(codegenVerdictWorkspace(t, codegenPlainTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	verdict := DecisionCodegenVerdictFor(loaded.DecisionTables[0])
	if !verdict.Lowerable {
		t.Fatalf("a table with no order was reported not lowerable: %q", verdict.Reason)
	}
	if verdict.Reason != "" {
		t.Fatalf("reason = %q, want none for a lowerable table", verdict.Reason)
	}
}

// The page of an ordered table says it cannot become code, and says why.
func TestReportStatesWhyTheTableCannotBecomeCode(t *testing.T) {
	loaded, err := Load(codegenVerdictWorkspace(t, codegenOrderedTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	report := RenderDecisionReport(loaded.DecisionTables[1], nil)
	for _, want := range []string{"- 生成Go: 下げられない", "`sales.rate`", "Workspace を持たない"} {
		if !strings.Contains(report.Markdown, want) {
			t.Fatalf("the page does not contain %q:\n%s", want, report.Markdown)
		}
	}
}

// A lowerable table's page stays quiet about code generation: the page states
// a limit, not a promise, so a table with no limit says nothing.
func TestReportStaysQuietWhenTheTableCanBecomeCode(t *testing.T) {
	loaded, err := Load(codegenVerdictWorkspace(t, codegenPlainTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	report := RenderDecisionReport(loaded.DecisionTables[0], nil)
	if strings.Contains(report.Markdown, "- 生成Go:") {
		t.Fatalf("the page states a code-generation limit the table does not have:\n%s", report.Markdown)
	}
}
