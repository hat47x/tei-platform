package dslsurface

import (
	"fmt"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

// A type's `Underlying` is a pointer to another type or empty. Every graph on n
// labelled vertices is reachable by choosing one of those n+1 targets per
// vertex, so the whole space of declarations is enumerable for small n. That
// enumeration is what makes the chain resolver's two properties testable
// without a proof assistant: termination and cycle detection, over every
// possible declaration, not over a chosen sample.

// buildTypes builds one graph. targets[i] is the underlying of type "t<i>",
// where an empty string means the type has none.
func buildTypes(n int, targets []string) []semantic.Type {
	types := make([]semantic.Type, 0, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("t%d", i)
		kind := semantic.TypeAlias
		if targets[i] == "" {
			kind = semantic.TypePrimitive
		}
		types = append(types, semantic.Type{ID: core.CanonicalID(id), Kind: kind, Underlying: core.CanonicalID(targets[i])})
	}
	return types
}

// independentChain computes the expected chain and cycle flag from the graph
// itself, without calling explainTypes: walk the pointer the source declares,
// remember where you have been, and stop when you revisit. This is the expected
// value, written out separately from the code under test.
func independentChain(targets []string, start int) ([]string, bool) {
	var chain []string
	seen := map[int]bool{}
	current := start
	for {
		if seen[current] {
			return chain, true
		}
		seen[current] = true
		next := targets[current]
		if next == "" {
			return chain, false
		}
		chain = append(chain, next)
		index, ok := indexOfVertex(next, len(targets))
		if !ok {
			// A target that is not one of the declared types: the resolver
			// stops there, and so does this walk.
			return chain, false
		}
		current = index
	}
}

// indexOfVertex maps a type id back to its index.
func indexOfVertex(id string, n int) (int, bool) {
	var index int
	if _, err := fmt.Sscanf(id, "t%d", &index); err != nil {
		return 0, false
	}
	if index < 0 || index >= n {
		return 0, false
	}
	return index, true
}

// enumerateGraphs yields every graph on n vertices in a deterministic order.
func enumerateGraphs(n int) [][]string {
	total := 1
	for i := 0; i < n; i++ {
		total *= (n + 1)
	}
	out := make([][]string, 0, total)
	index := make([]int, n)
	for counter := 0; counter < total; counter++ {
		targets := make([]string, n)
		for i := 0; i < n; i++ {
			if index[i] < n {
				targets[i] = fmt.Sprintf("t%d", index[i])
			}
		}
		out = append(out, targets)
		for i := 0; i < n; i++ {
			index[i]++
			if index[i] <= n {
				break
			}
			index[i] = 0
		}
	}
	return out
}

// TestTypeChainResolutionMatchesIndependentExpected enumerates every graph on
// four vertices (5^4 = 625 declarations) and requires the resolver's chain and
// cycle flag to equal what the pointer walk computes on its own.
//
// This is exhaustive enumeration of a finite space, which is a check, not a
// proof: it establishes the property for every declaration of this size, and
// says nothing about a five-vertex graph. The record keeps that boundary plain.
func TestTypeChainResolutionMatchesIndependentExpected(t *testing.T) {
	const vertices = 4
	graphs := enumerateGraphs(vertices)
	checked := 0
	for _, targets := range graphs {
		types := buildTypes(vertices, targets)
		explained := explainTypes(types)
		if len(explained) != vertices {
			t.Fatalf("types=%d want %d", len(explained), vertices)
		}
		for i := 0; i < vertices; i++ {
			wantChain, wantCycle := independentChain(targets, i)
			got := explained[i]
			if got.ID != fmt.Sprintf("t%d", i) {
				t.Fatalf("row %d names %q", i, got.ID)
			}
			if strings.Join(got.Chain, ",") != strings.Join(wantChain, ",") {
				t.Errorf("%s: chain %v want %v (targets %v)", got.ID, got.Chain, wantChain, targets)
			}
			if got.Cycle != wantCycle {
				t.Errorf("%s: cycle=%v want %v (targets %v chain %v)", got.ID, got.Cycle, wantCycle, targets, got.Chain)
			}
			checked++
		}
	}
	if checked != vertices*len(graphs) {
		t.Fatalf("checked %d rows want %d", checked, vertices*len(graphs))
	}
}

// TestTheChainResolverTerminatesOnEveryGraph is the termination property, stated
// separately so a failure names the cause rather than being buried in a
// comparison: the resolver cannot run longer than the number of types.
func TestTheChainResolverTerminatesOnEveryGraph(t *testing.T) {
	const vertices = 4
	for _, targets := range enumerateGraphs(vertices) {
		types := buildTypes(vertices, targets)
		for _, explained := range explainTypes(types) {
			if len(explained.Chain) > vertices {
				t.Fatalf("%s: chain %v is longer than the %d types it could visit",
					explained.ID, explained.Chain, vertices)
			}
		}
	}
}

// TestACycleNamesItsClosingType is what the enumeration exposed: a cycle is
// reported as a flag with no way to tell which type closes it, so a reviewer
// told "cycle" still has to find the edge by hand. The expected value is the
// closing type's id, which the pointer walk can name.
func TestACycleNamesItsClosingType(t *testing.T) {
	// a -> b -> a
	types := buildTypes(2, []string{"t1", "t0"})
	explained := explainTypes(types)
	for _, entry := range explained {
		if !entry.Cycle {
			t.Fatalf("%s: no cycle reported for a two-type cycle (chain %v)", entry.ID, entry.Chain)
		}
	}
	// The closing type is the one the chain ends on, and it must be named by
	// the chain itself so a reviewer can navigate to it.
	closing := explained[0].Chain[len(explained[0].Chain)-1]
	if closing != "t0" {
		t.Fatalf("chain %v ends on %q, which is not the type that closes the cycle", explained[0].Chain, closing)
	}
}
