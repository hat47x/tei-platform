package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The diagram is checked against the graph the model states. The expected shape
// below is written from the tables, not read back from the renderer: a diagram
// that echoed its input would check nothing.

const diagramManifest = "workspace: decision_diagram_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const diagramNative = `namespace sales

data Order {
    attribute member_class type std.text
    attribute purchase_amount type std.decimal
}
`

const diagramOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes member_class: text\n" +
	"  takes purchase_amount: number\n\n" +
	"operator band:\n" +
	"  takes member_class: text\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

func diagramWorkspace(t *testing.T, markdown string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              diagramManifest,
		"semantic/sales/order.tei":        diagramNative,
		"semantic/sales/operators.tei.md": diagramOperators,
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

// The diagram draws one box per decision and one per input, and an edge for
// every input a decision reads.
func TestDecisionDiagramDrawsTheDecisionsAndTheirInputs(t *testing.T) {
	markdown := "# two decisions\n\n" + `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |

<!-- tei: decision of sales.band unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "premium" | 0 ..< 10000 | 5 |
`
	loaded, err := Load(diagramWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	diagram := RenderDecisionDiagram(BuildDecisionGraph(loaded))
	if got, want := diagram.Decisions, 2; got != want {
		t.Fatalf("decisions = %d, want %d", got, want)
	}
	if got, want := diagram.Inputs, 4; got != want {
		t.Fatalf("inputs = %d, want %d (two inputs each for two decisions)", got, want)
	}
	// A Mermaid flowchart in a fenced block, with both decision names visible.
	for _, want := range []string{
		"```mermaid",
		"flowchart LR",
		"sales.rate",
		"sales.band",
		"member_class",
		"purchase_amount",
		"-->",
		"```",
	} {
		if !strings.Contains(diagram.Mermaid, want) {
			t.Fatalf("the diagram does not contain %q:\n%s", want, diagram.Mermaid)
		}
	}
}

// The page around the diagram says what it is, so a reader who finds the page
// alone does not take it for the decision.
func TestDecisionDiagramMarkdownSaysWhatItIs(t *testing.T) {
	markdown := "# one decision\n\n" + `<!-- tei: decision of sales.band unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "premium" | 0 ..< 10000 | 5 |
`
	loaded, err := Load(diagramWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	page := RenderDecisionDiagramMarkdown(BuildDecisionGraph(loaded))
	for _, want := range []string{
		"## 決定グラフ",
		"この図は表が述べた構造の写しです",
		"行・答え・検査結果は含みません",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page does not contain %q:\n%s", want, page)
		}
	}
}

// The diagram depends only on the structure: two Workspaces that state the same
// decisions and inputs produce the same diagram, whatever order the documents
// were read in.
func TestDecisionDiagramDependsOnlyOnTheStructure(t *testing.T) {
	first := `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 .. | 0 |

<!-- tei: decision of sales.band unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "premium" | 1 .. | 5 |
`
	second := `<!-- tei: decision of sales.band unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 2 .. | 9 |

<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "premium" | 3 .. | 10 |
`
	var diagrams []string
	for _, markdown := range []string{first, second} {
		loaded, err := Load(diagramWorkspace(t, markdown))
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		diagrams = append(diagrams, RenderDecisionDiagram(BuildDecisionGraph(loaded)).Mermaid)
	}
	if diagrams[0] != diagrams[1] {
		t.Fatalf("the same structure drew two diagrams:\n%s\n---\n%s", diagrams[0], diagrams[1])
	}
	// The values in the cells are not part of the structure, so the diagram
	// does not name them.
	for _, notWant := range []string{"standard", "premium", "0 ..", "2 .."} {
		if strings.Contains(diagrams[0], notWant) {
			t.Fatalf("the diagram names a cell value %q:\n%s", notWant, diagrams[0])
		}
	}
}

// A Workspace with no decision draws nothing: the diagram is made from
// decisions the Workspace states.
func TestDecisionDiagramOfNoDecisionsIsEmpty(t *testing.T) {
	root := t.TempDir()
	for _, file := range []struct{ path, content string }{
		{"tei.workspace.yaml", diagramManifest},
		{"semantic/sales/order.tei", diagramNative},
		{"semantic/sales/operators.tei.md", diagramOperators},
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
	diagram := RenderDecisionDiagram(BuildDecisionGraph(loaded))
	if diagram.Decisions != 0 || diagram.Inputs != 0 {
		t.Fatalf("diagram = %+v, want no nodes", diagram)
	}
	if !strings.Contains(diagram.Mermaid, "flowchart LR") {
		t.Fatalf("the empty diagram is not a flowchart:\n%s", diagram.Mermaid)
	}
}
