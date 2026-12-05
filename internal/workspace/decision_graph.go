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
//   - No rule edge. A rule and a decision may speak about the same record, but
//     neither declares the other. Whether they agree is a question for an
//     evaluation that reads data, not for the graph of the tables.
//
// A decision-to-decision edge is not one of these: the mark writes it
// (`after <operator>`), so the graph carries it as an edge and reports the
// chains that come back to their start as cycles.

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
	// Edges are the inputs each decision reads.
	Edges []DecisionEdge
	// DecisionEdges are the `after` declarations between decisions.
	DecisionEdges []DecisionDependencyEdge
	// Cycles are the chains of `after` declarations that come back to their
	// start. A decision in a cycle cannot be decided from the tables alone.
	Cycles [][]core.CanonicalID
}

// DecisionDependencyEdge is one decision applied after another.
type DecisionDependencyEdge struct {
	From core.CanonicalID
	To   core.CanonicalID
	At   sourceindex.Range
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
		for _, after := range table.After {
			graph.DecisionEdges = append(graph.DecisionEdges, DecisionDependencyEdge{
				From: table.Operator, To: after.Operator, At: after.At,
			})
		}
	}
	graph.Cycles = decisionCycles(graph.DecisionEdges)
	return graph
}

// decisionCycles finds the chains of `after` edges that come back to their
// start. A cycle is returned once, named from its smallest decision, so the
// same ring reported from three different starts is one finding.
func decisionCycles(edges []DecisionDependencyEdge) [][]core.CanonicalID {
	next := map[core.CanonicalID][]core.CanonicalID{}
	var decisions []core.CanonicalID
	seen := map[core.CanonicalID]bool{}
	for _, edge := range edges {
		next[edge.From] = append(next[edge.From], edge.To)
		if !seen[edge.From] {
			seen[edge.From] = true
			decisions = append(decisions, edge.From)
		}
	}
	sort.Slice(decisions, func(i, j int) bool { return decisions[i] < decisions[j] })

	var cycles [][]core.CanonicalID
	reported := map[string]bool{}
	for _, start := range decisions {
		var path []core.CanonicalID
		onPath := map[core.CanonicalID]bool{}
		var visit func(core.CanonicalID)
		visit = func(current core.CanonicalID) {
			if onPath[current] {
				from := 0
				for i, id := range path {
					if id == current {
						from = i
						break
					}
				}
				cycle := append([]core.CanonicalID(nil), path[from:]...)
				key := cycleKey(cycle)
				if len(cycle) >= 2 && !reported[key] {
					reported[key] = true
					cycles = append(cycles, cycle)
				}
				return
			}
			onPath[current] = true
			path = append(path, current)
			for _, following := range next[current] {
				visit(following)
			}
			path = path[:len(path)-1]
			delete(onPath, current)
		}
		visit(start)
	}
	return cycles
}

// cycleKey names a cycle the same way whichever decision it starts at: the
// smallest decision first, then the ring in its edge order.
func cycleKey(cycle []core.CanonicalID) string {
	if len(cycle) == 0 {
		return ""
	}
	start := 0
	for i, id := range cycle {
		if id < cycle[start] {
			start = i
		}
	}
	parts := make([]string, 0, len(cycle))
	for i := 0; i < len(cycle); i++ {
		parts = append(parts, string(cycle[(start+i)%len(cycle)]))
	}
	return strings.Join(parts, " -> ")
}

// DecisionGraphFindings states what the graph proves about the tables.
//
// One finding is proved today: two decisions read an input under the same name
// as two different kinds. A value read as a number by one decision and as a
// text by another is two different values under one name, and a reader that
// keeps the name alone would mix them.
func DecisionGraphFindings(graph DecisionGraph) []DecisionFinding {
	var findings []DecisionFinding
	// A cycle is a statement about the tables, not a failure to read them: the
	// tables are readable, and what they say is that the chain has no first
	// decision. It is reported as unproved, in the same place as the other
	// questions this analysis cannot answer.
	for _, cycle := range graph.Cycles {
		names := make([]string, 0, len(cycle))
		decisions := make([]core.CanonicalID, 0, len(cycle))
		for _, decision := range cycle {
			names = append(names, string(decision))
			decisions = append(decisions, decision)
		}
		findings = append(findings, DecisionFinding{
			Kind: DecisionFindingUnproved,
			Message: fmt.Sprintf(
				"the decisions wait for each other: %s; a decision in a cycle cannot be decided from the tables alone",
				strings.Join(names, " -> ")),
			Decisions: decisions,
		})
	}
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
		named := make([]core.CanonicalID, 0, len(entries))
		for _, entry := range entries {
			parts = append(parts, fmt.Sprintf("%s reads %s as %s", entry.node.Decision, name, entry.kind))
			ranges = append(ranges, entry.node.At)
			named = append(named, entry.node.Decision)
		}
		findings = append(findings, DecisionFinding{
			Kind:    DecisionFindingUnproved,
			Message: fmt.Sprintf("the decisions do not agree on the kind of input %q: %s; one name would carry two different values", name, strings.Join(parts, ", ")),
			Ranges:  ranges,
			// The decisions are named in the order the entries are sorted by,
			// so the first one is the same for two Loads of the same tables.
			Decisions: named,
		})
	}
	return findings
}
