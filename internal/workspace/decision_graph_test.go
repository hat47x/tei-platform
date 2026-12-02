package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
)

// The decision graph is checked against tables written as a business reader
// writes them. The expected nodes and edges are written here from the tables.

const graphOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes member_class: text\n" +
	"  takes purchase_amount: number\n\n" +
	"operator class_of_amount:\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

const graphNative = `namespace sales

data Order {
    attribute member_class type std.text
    attribute purchase_amount type std.decimal
}
`

func graphWorkspace(t *testing.T, markdown string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              "workspace: decision_graph\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
		"semantic/sales/order.tei":        graphNative,
		"semantic/sales/operators.tei.md": graphOperators,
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

// A decision graph has one node per decision and one per input, and one edge per
// input the decision reads.
func TestDecisionGraphHasANodePerDecisionAndInput(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
| "premium" | 0 .. | 10 |
`
	loaded, err := Load(graphWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	graph := BuildDecisionGraph(loaded)
	// Expected: one decision node and two input nodes; two edges.
	var decisionNodes, inputNodes int
	for _, node := range graph.Nodes {
		switch node.Kind {
		case DecisionGraphNodeDecision:
			decisionNodes++
			if got, want := node.ID, "sales.rate"; got != want {
				t.Fatalf("decision node = %q, want %q", got, want)
			}
		case DecisionGraphNodeInput:
			inputNodes++
		}
	}
	if decisionNodes != 1 || inputNodes != 2 {
		t.Fatalf("nodes = %d decisions, %d inputs, want 1 and 2", decisionNodes, inputNodes)
	}
	if len(graph.Edges) != 2 {
		t.Fatalf("edges = %d, want 2", len(graph.Edges))
	}
	// Every edge starts at the decision and names one of its inputs.
	wantInputs := map[string]bool{"member_class": true, "purchase_amount": true}
	for _, edge := range graph.Edges {
		if got, want := string(edge.From), "sales.rate"; got != want {
			t.Fatalf("edge from = %q, want %q", got, want)
		}
		if !wantInputs[edge.To] {
			t.Fatalf("edge to = %q, want one of the declared inputs", edge.To)
		}
		delete(wantInputs, edge.To)
	}
	if len(wantInputs) != 0 {
		t.Fatalf("inputs without an edge: %v", wantInputs)
	}
}

// Two decisions that read an input under one name as two different kinds are
// reported: one name would carry two different values.
func TestDecisionGraphReportsAnInputWithTwoKinds(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
`
	// A second operator reads purchase_amount as a text.
	const secondOperators = "```tei\nnamespace sales\n\n" +
		"operator amount_text:\n" +
		"  takes purchase_amount: text\n" +
		"```\n"
	root := graphWorkspace(t, markdown)
	// Add a second source that declares the operator and a decision over it.
	second := "# second\n\n" + secondOperators + "\n" + `<!-- tei: decision of sales.amount_text unique -->
| purchase_amount | answer |
| --- | --- |
| "0" | "zero" |
`
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "second.tei.md"), []byte(second), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	graph := BuildDecisionGraph(loaded)
	findings := DecisionGraphFindings(graph)
	if len(findings) != 1 {
		t.Fatalf("findings = %d (%+v), want the one input read as two kinds", len(findings), findings)
	}
	finding := findings[0]
	if !strings.Contains(finding.Message, `"purchase_amount"`) {
		t.Fatalf("message = %q, want it to name the input", finding.Message)
	}
	if !strings.Contains(finding.Message, "sales.rate") || !strings.Contains(finding.Message, "sales.amount_text") {
		t.Fatalf("message = %q, want it to name both decisions", finding.Message)
	}
	if len(finding.Ranges) != 2 {
		t.Fatalf("ranges = %d, want the two column headers", len(finding.Ranges))
	}
	for _, at := range finding.Ranges {
		if at.End.Offset <= at.Start.Offset {
			t.Fatalf("range %+v is not a cell", at)
		}
	}
}

// One decision reading the same input once is not a conflict with itself.
func TestDecisionGraphDoesNotReportOneDecisionAsAConflict(t *testing.T) {
	markdown := "# discount decision\n\n" + `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
`
	loaded, err := Load(graphWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if findings := DecisionGraphFindings(BuildDecisionGraph(loaded)); len(findings) != 0 {
		t.Fatalf("findings = %+v, want none", findings)
	}
}

// A range is a range: the graph keeps the cell where the input is written, so a
// reader can open it. The expected offset is found by the bytes the author
// wrote in the document the test builds.
func TestDecisionGraphKeepsTheColumnBytes(t *testing.T) {
	const markdown = `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
`
	root := graphWorkspace(t, markdown)
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	source, err := os.ReadFile(filepath.Join(root, "semantic", "sales", "decisions.tei.md"))
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	// The document the test writes is the one the decision was read from: the
	// operators live in their own source, so the decision document is the
	// table alone.
	if got := string(source); got != markdown {
		t.Fatalf("decision source = %q, want the table document", got)
	}
	want := strings.Index(markdown, "| member_class | purchase_amount")
	if want < 0 {
		t.Fatalf("the document does not contain the header row")
	}
	want += len("| member_class | ")
	if got := string(source[want : want+len("purchase_amount")]); got != "purchase_amount" {
		t.Fatalf("bytes at %d are %q, want the purchase_amount column", want, got)
	}
	graph := BuildDecisionGraph(loaded)
	for _, node := range graph.Nodes {
		if node.Kind != DecisionGraphNodeInput || node.ID != "purchase_amount" {
			continue
		}
		if got := node.At.Start.Offset; got != want {
			t.Fatalf("column starts at %d, want %d", got, want)
		}
		if got := node.Type; got != semantic.OperatorInputNumber {
			t.Fatalf("column type = %q, want number", got)
		}
		return
	}
	t.Fatalf("no input node for purchase_amount")
}
