package main

import (
	"reflect"
	"testing"
)

func TestAggregateToolEdges(t *testing.T) {
	sources := []goSource{
		{Path: "cmd/studio/a.go"},
		{Path: "tools/a/a.go"},
		{Path: "tools/a/a_test.go", Test: true},
	}
	candidates := []importCandidate{
		{Source: "cmd/studio/a.go", Directories: []string{"tools/a/sub", "tools/a/other"}, Status: "multiple-local-candidates"},
		{Source: "tools/a/a.go", Directories: []string{"tools/b", "tools/a/sub", "internal/core"}, Status: "multiple-local-candidates"},
		{Source: "tools/a/a_test.go", Directories: []string{"tools/b"}, Status: "single-local-candidate"},
		{Source: "cmd/studio/a.go", Directories: []string{"internal/core"}, Status: "single-local-candidate"},
	}
	want := []toolEdge{
		{From: "cmd/studio", To: "tools/a", ProductionSites: 1, AmbiguousSites: 1},
		{From: "tools/a", To: "internal/core", ProductionSites: 1, AmbiguousSites: 1},
		{From: "tools/a", To: "tools/b", ProductionSites: 1, TestSites: 1, AmbiguousSites: 1},
	}
	if got := aggregateToolEdges(sources, candidates); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
