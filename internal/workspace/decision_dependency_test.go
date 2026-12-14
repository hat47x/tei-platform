package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A decision may state that it is applied after another:
//
//	<!-- tei: decision of sales.final_rate unique after sales.rate -->
//
// This file fixes what that statement means for the graph: an edge, a refusal
// when the named decision does not exist, and a refusal when a chain comes back
// to its own start.
//
// The expected findings are written here from the tables, not read back from the
// analysis.

const dependencyManifest = "workspace: decision_dependency_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const dependencyNative = `namespace sales

data Order {
    attribute purchase_amount type std.decimal
    attribute member_class type std.text
}
`

const dependencyOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator final_rate:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator audit:\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

func dependencyWorkspace(t *testing.T, markdown string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              dependencyManifest,
		"semantic/sales/order.tei":        dependencyNative,
		"semantic/sales/operators.tei.md": dependencyOperators,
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

const plainRateTable = `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`

// The `after` declaration becomes an edge between two decisions, and the graph
// keeps both decisions and the edge.
func TestDecisionRecordsThatItIsAppliedAfterAnother(t *testing.T) {
	markdown := "# two decisions\n\n" + plainRateTable + `
<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 10 |
`
	loaded, err := Load(dependencyWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	graph := BuildDecisionGraph(loaded)
	if len(graph.DecisionEdges) != 1 {
		t.Fatalf("decision edges = %d, want 1", len(graph.DecisionEdges))
	}
	edge := graph.DecisionEdges[0]
	if got, want := string(edge.From), "sales.final_rate"; got != want {
		t.Fatalf("edge from = %q, want %q", got, want)
	}
	if got, want := string(edge.To), "sales.rate"; got != want {
		t.Fatalf("edge to = %q, want %q", got, want)
	}
	if len(graph.Cycles) != 0 {
		t.Fatalf("cycles = %v, want none", graph.Cycles)
	}
}

// Two decisions that wait for each other are a cycle, and the graph says so
// with both decisions in the chain.
func TestDecisionGraphReportsACycleBetweenTwoDecisions(t *testing.T) {
	markdown := "# two decisions waiting for each other\n\n" +
		`<!-- tei: decision of sales.rate unique after sales.final_rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |

<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 10 |
`
	loaded, err := Load(dependencyWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	graph := BuildDecisionGraph(loaded)
	if len(graph.Cycles) != 1 {
		t.Fatalf("cycles = %v, want one cycle", graph.Cycles)
	}
	if len(graph.Cycles[0]) != 2 {
		t.Fatalf("cycle = %v, want two decisions", graph.Cycles[0])
	}
	// The finding names both decisions, so a reader can find them.
	var cycleFinding bool
	for _, finding := range DecisionGraphFindings(graph) {
		if !strings.Contains(finding.Message, "wait for each other") {
			continue
		}
		cycleFinding = true
		if !strings.Contains(finding.Message, "sales.rate") || !strings.Contains(finding.Message, "sales.final_rate") {
			t.Fatalf("message = %q, want it to name both decisions", finding.Message)
		}
	}
	if !cycleFinding {
		t.Fatalf("no finding about the cycle was reported")
	}
}

// A chain of three that comes back to its start is one cycle, not three.
func TestDecisionGraphReportsALongCycleOnce(t *testing.T) {
	markdown := "# three decisions in a ring\n\n" +
		`<!-- tei: decision of sales.rate unique after sales.audit -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |

<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 10 |

<!-- tei: decision of sales.audit unique after sales.final_rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 20 |
`
	loaded, err := Load(dependencyWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	graph := BuildDecisionGraph(loaded)
	if len(graph.Cycles) != 1 {
		t.Fatalf("cycles = %v, want the one ring", graph.Cycles)
	}
	if len(graph.Cycles[0]) != 3 {
		t.Fatalf("cycle = %v, want three decisions", graph.Cycles[0])
	}
}

// A dependency on a decision the Workspace does not state is refused at the
// words the author wrote.
func TestDecisionRefusesAnAfterThatNamesNoDecision(t *testing.T) {
	markdown := "# one decision\n\n" +
		`<!-- tei: decision of sales.rate unique after sales.unknown -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
	_, err := Load(dependencyWorkspace(t, markdown))
	if err == nil {
		t.Fatalf("the dependency on sales.unknown was accepted")
	}
	if !strings.Contains(err.Error(), "sales.unknown") {
		t.Fatalf("message = %q, want it to name the missing decision", err.Error())
	}
}

// A decision applied after itself is refused: it would wait for its own answer.
func TestDecisionRefusesAnAfterThatNamesItself(t *testing.T) {
	markdown := "# one decision\n\n" +
		`<!-- tei: decision of sales.rate unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
	_, err := Load(dependencyWorkspace(t, markdown))
	if err == nil {
		t.Fatalf("the self dependency was accepted")
	}
	if !strings.Contains(err.Error(), "after itself") {
		t.Fatalf("message = %q, want it to say the decision is after itself", err.Error())
	}
}

// A dependency written before the decision it names is still a dependency: the
// declared set is built from the whole Load, not from the tables read so far.
func TestDecisionAcceptsAnAfterThatPointsForward(t *testing.T) {
	markdown := "# forward dependency\n\n" +
		`<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 10 |

<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
	loaded, err := Load(dependencyWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := len(BuildDecisionGraph(loaded).DecisionEdges); got != 1 {
		t.Fatalf("decision edges = %d, want 1", got)
	}
}

// The same decision named twice in `after` is refused: one order is stated once.
func TestDecisionRefusesTheSameDependencyTwice(t *testing.T) {
	markdown := "# one decision\n\n" +
		`<!-- tei: decision of sales.final_rate unique after sales.rate after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 10 |

<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
	_, err := Load(dependencyWorkspace(t, markdown))
	if err == nil {
		t.Fatalf("the repeated dependency was accepted")
	}
	if !strings.Contains(err.Error(), "more than once") {
		t.Fatalf("message = %q, want it to say the dependency is stated twice", err.Error())
	}
}
