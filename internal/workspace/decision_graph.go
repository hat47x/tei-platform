package workspace

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
)

// A decision does not stand alone: it reads values, and a reader wants to see
// what it reads and where. This file states that structure as a graph.
//
// The graph has two kinds of node and one kind of edge:
//
//	decision   one table, named by the operator it is of
//	input      one value a decision reads
//	edge       a decision reads an input
//
// The graph is what the tables state, not what a database holds. An edge means
// "this decision cannot be decided without that value", not "this value was
// read".
//
// What the graph does NOT contain today, and why:
//
//   - No decision-to-decision edge. A decision table's condition columns name
//     inputs of its operator; neither the operator signature nor the mark names
//     another decision. A cycle claim would need a way to write that reference,
//     and inventing one here would be a second meaning surface. The analysis
//     therefore reports no cycle, and says so: no cycle is a consequence of the
//     syntax, not a proof that no decision depends on another.
//   - No rule edge. A rule and a decision may speak about the same record, but
//     neither declares the other. Whether they agree is a question for an
//     evaluation that reads data, not for the graph of the tables.

// DecisionGraphNodeKind is what one node of the decision graph is.
type DecisionGraphNodeKind string

const (
	// DecisionGraphNodeDecision is one decision table.
	DecisionGraphNodeDecision DecisionGraphNodeKind = "decision"
	// DecisionGraphNodeInput is one input a decision reads.
	DecisionGraphNodeInput DecisionGraphNodeKind = "input"
)

// DecisionGraphNode is one node of the decision graph.
type DecisionGraphNode struct {
	Kind DecisionGraphNodeKind
	// ID is the operator of a decision, or the input name within its decision.
	ID string
	// Decision is the operator whose table this node belongs to.
	Decision core.CanonicalID
	// Type is the kind an input is read as. It is empty for a decision node.
	Type semantic.OperatorInput
	// At is where the node is written: the table's mark for a decision, the
	// column header for an input.
	At sourceindex.Range
}

// DecisionEdge is one dependency a table states: the decision reads the input.
type DecisionEdge struct {
	From core.CanonicalID
	To   string
	// Type is the kind the input is read as, at the column that states it.
	Type semantic.OperatorInput
	At   sourceindex.Range
}

// DecisionGraph is every decision table of one Load and the edges between them.
type DecisionGraph struct {
	Nodes []DecisionGraphNode
	Edges []DecisionEdge
}

// BuildDecisionGraph reads the decisions and inputs one Load holds.
func BuildDecisionGraph(loaded Result) DecisionGraph {
	graph := DecisionGraph{}
	for _, table := range loaded.DecisionTables {
		graph.Nodes = append(graph.Nodes, DecisionGraphNode{
			Kind: DecisionGraphNodeDecision, ID: string(table.Operator), Decision: table.Operator, At: table.OperatorRange,
		})
		for _, input := range table.Inputs {
			graph.Nodes = append(graph.Nodes, DecisionGraphNode{
				Kind: DecisionGraphNodeInput, ID: input.Name, Decision: table.Operator,
				Type: input.Input.Type, At: input.HeaderRange,
			})
			graph.Edges = append(graph.Edges, DecisionEdge{
				From: table.Operator, To: input.Name, Type: input.Input.Type, At: input.HeaderRange,
			})
		}
	}
	return graph
}

// DecisionGraphFindings states what the graph proves about the tables.
//
// One finding is proved today: two decisions read an input under the same name
// as two different kinds. A value read as a number by one decision and as a
// text by another is two different values under one name, and a reader that
// keeps the name alone would mix them.
func DecisionGraphFindings(graph DecisionGraph) []DecisionFinding {
	kinds := map[string]map[semantic.OperatorInput][]DecisionGraphNode{}
	var names []string
	for _, node := range graph.Nodes {
		if node.Kind != DecisionGraphNodeInput {
			continue
		}
		if _, known := kinds[node.ID]; !known {
			kinds[node.ID] = map[semantic.OperatorInput][]DecisionGraphNode{}
			names = append(names, node.ID)
		}
		kinds[node.ID][node.Type] = append(kinds[node.ID][node.Type], node)
	}
	sort.Strings(names)

	var findings []DecisionFinding
	for _, name := range names {
		byKind := kinds[name]
		if len(byKind) < 2 {
			continue
		}
		type kindAt struct {
			kind semantic.OperatorInput
			node DecisionGraphNode
		}
		entries := make([]kindAt, 0, len(byKind))
		for kind, nodes := range byKind {
			for _, node := range nodes {
				entries = append(entries, kindAt{kind: kind, node: node})
			}
		}
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].node.Decision != entries[j].node.Decision {
				return entries[i].node.Decision < entries[j].node.Decision
			}
			return entries[i].kind < entries[j].kind
		})
		parts := make([]string, 0, len(entries))
		var ranges []sourceindex.Range
		var decisions []string
		for _, entry := range entries {
			parts = append(parts, fmt.Sprintf("%s reads %s as %s", entry.node.Decision, name, entry.kind))
			ranges = append(ranges, entry.node.At)
			decisions = append(decisions, string(entry.node.Decision))
		}
		findings = append(findings, DecisionFinding{
			Kind:    DecisionFindingUnproved,
			Message: fmt.Sprintf("the decisions do not agree on the kind of input %q: %s; one name would carry two different values", name, strings.Join(parts, ", ")),
			Ranges:  ranges,
		})
	}
	return findings
}
