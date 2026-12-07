package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The diagram is a picture of the model, so the order the marks state is part
// of the model and is drawn too. The expected shape below is written from the
// tables: `final_rate` is applied after `rate`, so the diagram draws an edge
// from `final_rate` to `rate`, and the two read edges are still there.

const orderDiagramOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator final_rate:\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

func orderDiagramWorkspace(t *testing.T, markdown string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              diagramManifest,
		"semantic/sales/order.tei":        diagramNative,
		"semantic/sales/operators.tei.md": orderDiagramOperators,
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

// mermaidIDOf finds the generated id Mermaid uses for a labelled box, so the
// expected edge can be written against the names the reader sees rather than
// against the generated ids.
func mermaidIDOf(diagram, label string) string {
	for _, line := range strings.Split(diagram, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "d") {
			continue
		}
		open := strings.Index(trimmed, `(["`)
		if open < 0 {
			continue
		}
		close := strings.LastIndex(trimmed, `"])`)
		if close < 0 || close < open {
			continue
		}
		if trimmed[open+3:close] != label {
			continue
		}
		return trimmed[:open]
	}
	return ""
}

// The order the mark states is drawn as an edge from the decision that is
// applied after to the decision it waits for, and the read edges stay.
func TestDecisionDiagramDrawsTheOrderTheMarkStates(t *testing.T) {
	markdown := "# one order\n\n" +
		`<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 10 |

<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
	loaded, err := Load(orderDiagramWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	diagram := RenderDecisionDiagram(BuildDecisionGraph(loaded))
	if diagram.Orders != 1 {
		t.Fatalf("orders = %d, want 1", diagram.Orders)
	}
	if diagram.Decisions != 2 {
		t.Fatalf("decisions = %d, want 2", diagram.Decisions)
	}
	from := mermaidIDOf(diagram.Mermaid, "sales.final_rate")
	to := mermaidIDOf(diagram.Mermaid, "sales.rate")
	if from == "" || to == "" {
		t.Fatalf("the diagram does not draw both decisions:\n%s", diagram.Mermaid)
	}
	want := from + " -.-> " + to
	if !strings.Contains(diagram.Mermaid, want) {
		t.Fatalf("the diagram does not draw %q:\n%s", want, diagram.Mermaid)
	}
	// The read edges are still there: the order does not replace what a
	// decision reads.
	if !strings.Contains(diagram.Mermaid, from+" --> i") {
		t.Fatalf("the diagram does not draw the read edge of %s:\n%s", from, diagram.Mermaid)
	}
}

// A Workspace that states no order draws no order edge: the dotted edge is
// there only where a mark states an order.
func TestDecisionDiagramDrawsNoOrderWithoutAnAfterMark(t *testing.T) {
	markdown := "# two decisions\n\n" + `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |

<!-- tei: decision of sales.final_rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 10 |
`
	loaded, err := Load(orderDiagramWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	diagram := RenderDecisionDiagram(BuildDecisionGraph(loaded))
	if diagram.Orders != 0 {
		t.Fatalf("orders = %d, want none", diagram.Orders)
	}
	if strings.Contains(diagram.Mermaid, "-.->") {
		t.Fatalf("the diagram draws an order edge that no mark states:\n%s", diagram.Mermaid)
	}
}

// The page says what the dotted edge means, so a reader who finds the diagram
// alone does not read an order as a read.
func TestDecisionDiagramPageExplainsTheOrderEdge(t *testing.T) {
	markdown := "# one order\n\n" +
		`<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 10 |

<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
	loaded, err := Load(orderDiagramWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	page := RenderDecisionDiagramMarkdown(BuildDecisionGraph(loaded))
	for _, want := range []string{"点線矢印", "順序の宣言"} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page does not explain the order edge %q:\n%s", want, page)
		}
	}
}
