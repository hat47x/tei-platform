package workspace

import (
	"fmt"
	"testing"
	"time"

	"tei/internal/core"
)

// canonicalIDOf names a decision the way the tables name it.
func canonicalIDOf(name string) core.CanonicalID {
	id, err := core.ParseCanonicalID(name)
	if err != nil {
		panic(err)
	}
	return id
}

// The cycle check walks the decisions that a cycle is reachable from. A
// Workspace whose decisions are in a row has many paths through it and no
// cycle, and the answer must not cost a path per decision.
//
// The expected answer is written from the edges: the decisions are numbered in
// order and each one waits for the two before it, so no decision reaches
// itself and there is no cycle.

func decisionEdgesOfRow(count int) []DecisionDependencyEdge {
	edges := make([]DecisionDependencyEdge, 0, count*2)
	for i := 0; i < count; i++ {
		current := DecisionDependencyEdge{From: canonicalIDOf(fmt.Sprintf("sales.d%d", i))}
		if i >= 1 {
			current.To = canonicalIDOf(fmt.Sprintf("sales.d%d", i-1))
			edges = append(edges, current)
		}
		if i >= 2 {
			second := DecisionDependencyEdge{From: current.From, To: canonicalIDOf(fmt.Sprintf("sales.d%d", i-2))}
			edges = append(edges, second)
		}
	}
	return edges
}

// A graph with no cycle is answered without walking its paths. The size is
// chosen so that walking every path would take longer than the test is willing
// to wait: the answer has to be found, not the paths.
func TestDecisionCyclesAnswerAGraphWithNoCycleWithoutWalkingItsPaths(t *testing.T) {
	edges := decisionEdgesOfRow(40)
	done := make(chan [][]core.CanonicalID, 1)
	go func() {
		done <- decisionCycles(edges)
	}()
	select {
	case cycles := <-done:
		if len(cycles) != 0 {
			t.Fatalf("cycles = %v, want none", cycles)
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("the cycle check did not answer a graph of %d decisions in 30 seconds", len(edges))
	}
}

// A cycle that is on the far end of a long row is still found, and the ring is
// the one the tables state.
func TestDecisionCyclesFindACycleBehindManyDecisions(t *testing.T) {
	edges := decisionEdgesOfRow(40)
	// The last decision waits for the one before it, and that one waits back:
	// the two wait for each other.
	edges = append(edges,
		DecisionDependencyEdge{From: canonicalIDOf("sales.d39"), To: canonicalIDOf("sales.d38")},
		DecisionDependencyEdge{From: canonicalIDOf("sales.d38"), To: canonicalIDOf("sales.d39")},
	)
	done := make(chan [][]core.CanonicalID, 1)
	go func() {
		done <- decisionCycles(edges)
	}()
	select {
	case cycles := <-done:
		if len(cycles) != 1 {
			t.Fatalf("cycles = %v, want the one ring", cycles)
		}
		if len(cycles[0]) != 2 {
			t.Fatalf("cycle = %v, want two decisions", cycles[0])
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("the cycle check did not answer a graph of %d decisions in 30 seconds", len(edges))
	}
}
