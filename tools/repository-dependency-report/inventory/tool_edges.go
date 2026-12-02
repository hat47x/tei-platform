package main

import (
	"path"
	"sort"
	"strings"
)

type toolEdge struct {
	From            string `json:"from"`
	To              string `json:"to"`
	ProductionSites int    `json:"nonTestSites"`
	TestSites       int    `json:"testSites"`
	AmbiguousSites  int    `json:"ambiguousSites"`
}

// Outside tools, preserve the directory rather than collapsing all consumers
// into one node. Inside tools, use the existing top-level asset boundary.
func toolNode(name string) string {
	if strings.HasPrefix(name, "tools/") {
		parts := strings.SplitN(name, "/", 3)
		return parts[0] + "/" + parts[1]
	}
	return name
}

func aggregateToolEdges(sources []goSource, candidates []importCandidate) []toolEdge {
	tests := map[string]bool{}
	for _, s := range sources {
		tests[s.Path] = s.Test
	}
	type pair struct{ from, to string }
	edges := map[pair]toolEdge{}
	for _, c := range candidates {
		test, known := tests[c.Source]
		if !known {
			continue
		}
		from := toolNode(path.Dir(c.Source))
		// A single import site can name multiple directories in one asset.
		// Count it once per asset, retaining ambiguity.
		seen := map[string]bool{}
		for _, dir := range c.Directories {
			to := toolNode(dir)
			if from == to || seen[to] || (!strings.HasPrefix(from, "tools/") && !strings.HasPrefix(to, "tools/")) {
				continue
			}
			seen[to] = true
			k := pair{from, to}
			e := edges[k]
			e.From, e.To = from, to
			if test {
				e.TestSites++
			} else {
				e.ProductionSites++
			}
			if c.Status == "multiple-local-candidates" {
				e.AmbiguousSites++
			}
			edges[k] = e
		}
	}
	result := make([]toolEdge, 0, len(edges))
	for _, e := range edges {
		result = append(result, e)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].From != result[j].From {
			return result[i].From < result[j].From
		}
		return result[i].To < result[j].To
	})
	return result
}
