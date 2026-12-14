package studiohost

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Studio shows the decisions a Workspace states as a read-only document.
// This file fixes what that document carries on a Workspace built for the test:
// the table, its rows and its findings, and the page a reader can share.
//
// The projection is not an acceptance: showing a table does not accept it, and
// the tests state that apart.

const studioDecisionManifest = "workspace: studio_decision_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const studioDecisionNative = `namespace sales

data OrderLine {
    attribute quantity type std.decimal
}
`

const studioDecisionOperators = "```tei\nnamespace sales\n\n" +
	"operator sales.quantity_band:\n" +
	"  takes quantity: number\n" +
	"```\n"

const studioDecisionTable = `<!-- tei: decision of sales.quantity_band unique -->
| quantity | answer |
| --- | --- |
| 0 ..< 10 | "small" |
| 10 .. | "large" |
`

// studioDecisionWorkspace writes a Workspace whose decision the Studio can show.
func studioDecisionWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeStudioFiles(t, root, map[string]string{
		"tei.workspace.yaml":              studioDecisionManifest,
		"semantic/sales/order-line.tei":   studioDecisionNative,
		"semantic/sales/operators.tei.md": studioDecisionOperators,
		"semantic/sales/decisions.tei.md": studioDecisionTable,
	})
	return root
}

func writeStudioFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// The document carries the table the Workspace states, its rows as written, and
// the page the same reader can share.
func TestStudioDecisionProjectionShowsTheTable(t *testing.T) {
	root := studioDecisionWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	response := host.InspectDecisions("workspace-1")
	if !response.OK || response.Value == nil || response.Failure != nil {
		t.Fatalf("inspection: %+v", response)
	}
	document := response.Value
	if len(document.Decisions) != 1 {
		t.Fatalf("decisions = %d, want 1", len(document.Decisions))
	}
	decision := document.Decisions[0]
	if got, want := decision.Operator, "sales.quantity_band"; got != want {
		t.Fatalf("operator = %q, want %q", got, want)
	}
	if got, want := decision.HitPolicy, "unique"; got != want {
		t.Fatalf("hit policy = %q, want %q", got, want)
	}
	if len(decision.Inputs) != 1 || decision.Inputs[0].Name != "quantity" {
		t.Fatalf("inputs = %+v, want one input named quantity", decision.Inputs)
	}
	if len(decision.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(decision.Rows))
	}
	// The rows are numbered from 1, as a business reader counts them.
	if decision.Rows[0].Row != 1 || decision.Rows[1].Row != 2 {
		t.Fatalf("row numbers = %d and %d, want 1 and 2", decision.Rows[0].Row, decision.Rows[1].Row)
	}
	// The answer is shown as the table writes it, quotes included for a text.
	if got, want := decision.Rows[0].Answer, `"small"`; got != want {
		t.Fatalf("first answer = %q, want %q", got, want)
	}
	// The page is the same page the CLI prints, so a reader sees one statement.
	if !strings.Contains(decision.Page, "# sales.quantity_band") {
		t.Fatalf("the page does not name the decision:\n%s", decision.Page)
	}
}

// A table the analysis can fault is shown with the finding and the record it is
// about, so the Studio does not show a table as clean when it is not.
func TestStudioDecisionProjectionShowsAFinding(t *testing.T) {
	root := t.TempDir()
	writeStudioFiles(t, root, map[string]string{
		"tei.workspace.yaml":              studioDecisionManifest,
		"semantic/sales/order-line.tei":   studioDecisionNative,
		"semantic/sales/operators.tei.md": studioDecisionOperators,
		"semantic/sales/decisions.tei.md": "<!-- tei: decision of sales.quantity_band unique -->\n" +
			"| quantity | answer |\n| --- | --- |\n| 0 ..< 10000 | \"small\" |\n| 5000 .. | \"large\" |\n",
	})
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	response := host.InspectDecisions("workspace-1")
	if !response.OK || response.Value == nil || response.Failure != nil {
		t.Fatalf("inspection: %+v", response)
	}
	document := response.Value
	if len(document.Decisions) != 1 {
		t.Fatalf("decisions = %d, want 1", len(document.Decisions))
	}
	findings := document.Decisions[0].Findings
	if len(findings) == 0 {
		t.Fatalf("no finding was projected for a table with an overlap")
	}
	var overlap bool
	for _, finding := range findings {
		if finding.Kind != "overlap" {
			continue
		}
		overlap = true
		if !strings.Contains(finding.Message, "row 1 and row 2") {
			t.Fatalf("message = %q, want it to name both rows", finding.Message)
		}
		if finding.Witness == "" {
			t.Fatalf("the overlap carries no witness record")
		}
	}
	if !overlap {
		t.Fatalf("findings = %+v, want an overlap", findings)
	}
}

// The document draws the same graph the CLI draws, so the Studio and the CLI do
// not show two different shapes of the same model.
func TestStudioDecisionProjectionDrawsTheGraph(t *testing.T) {
	root := studioDecisionWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	response := host.InspectDecisions("workspace-1")
	if !response.OK || response.Value == nil || response.Failure != nil {
		t.Fatalf("inspection: %+v", response)
	}
	document := response.Value
	for _, want := range []string{
		"mermaid",
		"flowchart LR",
		"sales.quantity_band",
		"quantity",
	} {
		if !strings.Contains(document.Graph, want) {
			t.Fatalf("the graph does not contain %q:\n%s", want, document.Graph)
		}
	}
}

// A Workspace the host does not allow answers with nothing, rather than with a
// made-up document.
func TestStudioDecisionProjectionRefusesAnUnknownWorkspace(t *testing.T) {
	root := studioDecisionWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	response := host.InspectDecisions("no_such_workspace")
	if response.OK || response.Value != nil || response.Failure == nil || response.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
		t.Fatalf("expected denial without value: %+v", response)
	}
}

func TestStudioDecisionProjectionFailures(t *testing.T) {
	t.Run("load", func(t *testing.T) {
		root := studioDecisionWorkspace(t)
		host, err := NewReadOnly([]string{root})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(root, "tei.workspace.yaml")); err != nil {
			t.Fatal(err)
		}
		got := host.InspectDecisions("workspace-1")
		if got.OK || got.Value != nil || got.Failure == nil || got.Failure.Code != "WORKSPACE_LOAD_FAILED" {
			t.Fatalf("load failure: %+v", got)
		}
	})
	t.Run("root replaced", func(t *testing.T) {
		parent := t.TempDir()
		root := filepath.Join(parent, "workspace")
		if err := os.Mkdir(root, 0755); err != nil {
			t.Fatal(err)
		}
		host, err := NewReadOnly([]string{root})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(root, filepath.Join(parent, "old")); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(root, 0755); err != nil {
			t.Fatal(err)
		}
		got := host.InspectDecisions("workspace-1")
		if got.OK || got.Value != nil || got.Failure == nil || got.Failure.Code != "WORKSPACE_ROOT_CHANGED" {
			t.Fatalf("root failure: %+v", got)
		}
	})
}
