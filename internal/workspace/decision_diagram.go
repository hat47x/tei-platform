package workspace

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
)

// A business reader checks a decision by looking at it. The graph the analysis
// already builds is a structure of nodes and edges; this file renders it as a
// diagram the reader can open in any Markdown viewer.
//
// The diagram is a projection, not a second statement: it carries the decisions
// and the inputs they read, and nothing the tables do not state. It draws no
// answer, no finding and no judgement. A reader who wants the rows reads the
// table or the report; a reader who wants the shape of the model looks at the
// diagram.
//
// Mermaid is used because the repository already renders it in Markdown, and
// because the text form keeps the diagram reviewable in a diff: a layout change
// is a text change, and a meaning change is a node or an edge change.
//
// The diagram is deterministic: the same structure draws the same text,
// whatever order the documents were read in. That is what lets a reviewer see a
// real change in a diff instead of a reshuffle.

// DecisionDiagram is one rendered diagram of a decision graph.
type DecisionDiagram struct {
	// Mermaid is the diagram in Mermaid flowchart form, fenced for Markdown.
	Mermaid string
	// Decisions is how many decision nodes the diagram draws.
	Decisions int
	// Inputs is how many input nodes the diagram draws.
	Inputs int
	// Orders is how many decision-to-decision edges the diagram draws: the
	// orders the marks state with `after`.
	Orders int
}

// decisionPoolNode is one row drawn in the diagram: a decision or one of its
// inputs. Both are ordered by the same key so the diagram is stable.
type decisionPoolNode struct {
	decision string
	input    string
}

// RenderDecisionDiagram draws one decision graph as a Mermaid flowchart.
//
// The shape is:
//
//	a rounded box per decision, a stadium box per input
//	an edge from a decision to an input means "this decision reads it"
//	a dotted edge from a decision to a decision means "this decision is
//	applied after that one"
//
// The identifiers Mermaid uses are not the canonical ids: an id contains dots,
// which a Mermaid node id cannot. The reader sees the business name in the
// label; the generated id is derived from the sorted position, so the diagram
// does not depend on a naming rule the model does not state.
func RenderDecisionDiagram(graph DecisionGraph) DecisionDiagram {
	// The structure is the set of (decision, input) pairs. Ordered by the
	// decision name and then the input name, it is the same for two Loads that
	// state the same tables.
	var pool []decisionPoolNode
	seen := map[string]bool{}
	for _, node := range graph.Nodes {
		switch node.Kind {
		case DecisionGraphNodeDecision:
			name := string(node.Decision)
			key := "d\x00" + name
			if seen[key] {
				continue
			}
			seen[key] = true
			pool = append(pool, decisionPoolNode{decision: name})
		case DecisionGraphNodeInput:
			name := node.ID
			decision := string(node.Decision)
			key := "i\x00" + decision + "\x00" + name
			if seen[key] {
				continue
			}
			seen[key] = true
			pool = append(pool, decisionPoolNode{decision: decision, input: name})
		}
	}
	sort.SliceStable(pool, func(i, j int) bool {
		if pool[i].decision != pool[j].decision {
			return pool[i].decision < pool[j].decision
		}
		if (pool[i].input == "") != (pool[j].input == "") {
			return pool[i].input == ""
		}
		return pool[i].input < pool[j].input
	})

	// A decision the graph orders but does not list as a node is still a
	// decision the diagram draws: an edge to a box that is not there would not
	// be a picture of the model.
	for _, edge := range graph.DecisionEdges {
		for _, decision := range []core.CanonicalID{edge.From, edge.To} {
			key := "d\x00" + string(decision)
			if seen[key] {
				continue
			}
			seen[key] = true
			pool = append(pool, decisionPoolNode{decision: string(decision)})
		}
	}
	sort.SliceStable(pool, func(i, j int) bool {
		if pool[i].decision != pool[j].decision {
			return pool[i].decision < pool[j].decision
		}
		if (pool[i].input == "") != (pool[j].input == "") {
			return pool[i].input == ""
		}
		return pool[i].input < pool[j].input
	})

	decisionID := map[string]string{}
	inputID := map[string]string{}
	decisionCount, inputCount := 0, 0
	for _, row := range pool {
		if row.input == "" {
			decisionID[row.decision] = fmt.Sprintf("d%d", decisionCount)
			decisionCount++
			continue
		}
		inputID[row.decision+"\x00"+row.input] = fmt.Sprintf("i%d", inputCount)
		inputCount++
	}

	var mermaid strings.Builder
	mermaid.WriteString("```mermaid\nflowchart LR\n")
	for _, row := range pool {
		if row.input == "" {
			fmt.Fprintf(&mermaid, "  %s([\"%s\"])\n", decisionID[row.decision], row.decision)
		}
	}
	for _, row := range pool {
		if row.input == "" {
			continue
		}
		fmt.Fprintf(&mermaid, "  %s([\"%s\"])\n", inputID[row.decision+"\x00"+row.input], row.input)
	}
	for _, row := range pool {
		if row.input == "" {
			continue
		}
		fmt.Fprintf(&mermaid, "  %s --> %s\n",
			decisionID[row.decision], inputID[row.decision+"\x00"+row.input])
	}
	// The orders the marks state. They are drawn after the reads and with a
	// dotted edge, so a reader does not read an order as a read.
	orders := make([]DecisionDependencyEdge, 0, len(graph.DecisionEdges))
	seenOrder := map[string]bool{}
	for _, edge := range graph.DecisionEdges {
		key := string(edge.From) + "\x00" + string(edge.To)
		if seenOrder[key] {
			continue
		}
		seenOrder[key] = true
		orders = append(orders, edge)
	}
	sort.SliceStable(orders, func(i, j int) bool {
		if orders[i].From != orders[j].From {
			return orders[i].From < orders[j].From
		}
		return orders[i].To < orders[j].To
	})
	for _, edge := range orders {
		fmt.Fprintf(&mermaid, "  %s -.-> %s\n",
			decisionID[string(edge.From)], decisionID[string(edge.To)])
	}
	mermaid.WriteString("```\n")
	return DecisionDiagram{
		Mermaid:   mermaid.String(),
		Decisions: decisionCount,
		Inputs:    inputCount,
		Orders:    len(orders),
	}
}

// RenderDecisionDiagramMarkdown writes the diagram with a short paragraph that
// says what it is and what it is not, so a reader who finds the page alone is
// not left thinking the diagram is the decision.
func RenderDecisionDiagramMarkdown(graph DecisionGraph) string {
	diagram := RenderDecisionDiagram(graph)
	var page strings.Builder
	page.WriteString("## 決定グラフ\n\n")
	page.WriteString("決定と、それが読む入力の関係を図で示します。\n")
	page.WriteString("角の丸い箱が決定、上下の丸い箱が入力です。実線矢印は「この決定がその入力を読む」を表します。\n")
	page.WriteString("点線矢印は「この決定はあの決定の後に当てる」という順序の宣言を表します。\n\n")
	page.WriteString(diagram.Mermaid)
	page.WriteString("\n")
	page.WriteString("この図は表が述べた構造の写しです。行・答え・検査結果は含みません。\n")
	page.WriteString("図の配置は意味ではなく、箱や矢印を足すことが意味の変更です。\n")
	return page.String()
}
