package main

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"tei/internal/graphview"
	"tei/internal/operations"
)

// This is a census, not an acceptance: it records which loss codes the reference
// Workspace actually produces in each figure × layout, so a change is visible and
// a person looks at it. The expectation below was read off the current output and
// written down by hand; when a layout grows a new loss the diff names the pair
// rather than silently changing what a picture is missing.
//
// What the census says is worth knowing on its own: the reference Workspace
// produces exactly ONE of the twelve declared codes (edge-not-drawable, the
// figure × layout mismatch). The other eleven are reachable only from fixtures —
// malformed relations, truncation limits, undeclared positions — which the
// reference Workspace does not contain. So "the loss vocabulary exists" is
// established by fixtures, and "which of it real data reaches" is this census.
//
// The faithful pair of each figure is the one with no loss; network and table
// carry no mismatch penalty, so every layout is faithful for them.

// lossCensus is the recorded output: "figure/layout" -> loss codes, sorted.
func lossCensus() map[string][]string {
	return map[string][]string{
		// network and table draw faithfully in every layout.
		"network/grid": {}, "network/layered": {}, "network/radial": {},
		"network/sequence": {}, "network/geo": {}, "network/timeline": {},
		"table/grid": {}, "table/layered": {}, "table/radial": {},
		"table/sequence": {}, "table/geo": {}, "table/timeline": {},
		// hierarchy: faithful only in layered.
		"hierarchy/grid":     {"edge-not-drawable"},
		"hierarchy/layered":  {},
		"hierarchy/radial":   {"edge-not-drawable"},
		"hierarchy/sequence": {"edge-not-drawable"},
		"hierarchy/geo":      {"edge-not-drawable"},
		"hierarchy/timeline": {"edge-not-drawable"},
		// matrix: faithful only in grid.
		"matrix/grid":     {},
		"matrix/layered":  {"edge-not-drawable"},
		"matrix/radial":   {"edge-not-drawable"},
		"matrix/sequence": {"edge-not-drawable"},
		"matrix/geo":      {"edge-not-drawable"},
		"matrix/timeline": {"edge-not-drawable"},
		// sequence: faithful only in sequence.
		"sequence/grid":     {"edge-not-drawable"},
		"sequence/layered":  {"edge-not-drawable"},
		"sequence/radial":   {"edge-not-drawable"},
		"sequence/sequence": {},
		"sequence/geo":      {"edge-not-drawable"},
		"sequence/timeline": {"edge-not-drawable"},
		// flow: faithful only in sequence.
		"flow/grid":     {"edge-not-drawable"},
		"flow/layered":  {"edge-not-drawable"},
		"flow/radial":   {"edge-not-drawable"},
		"flow/sequence": {},
		"flow/geo":      {"edge-not-drawable"},
		"flow/timeline": {"edge-not-drawable"},
		// state: faithful only in layered.
		"state/grid":     {"edge-not-drawable"},
		"state/layered":  {},
		"state/radial":   {"edge-not-drawable"},
		"state/sequence": {"edge-not-drawable"},
		"state/geo":      {"edge-not-drawable"},
		"state/timeline": {"edge-not-drawable"},
		// map: faithful only in geo (all other five report the mismatch).
		"map/grid":     {"edge-not-drawable"},
		"map/layered":  {"edge-not-drawable"},
		"map/radial":   {"edge-not-drawable"},
		"map/sequence": {"edge-not-drawable"},
		"map/geo":      {},
		"map/timeline": {"edge-not-drawable"},
		// time-series: faithful only in timeline.
		"time-series/grid":     {"edge-not-drawable"},
		"time-series/layered":  {"edge-not-drawable"},
		"time-series/radial":   {"edge-not-drawable"},
		"time-series/sequence": {"edge-not-drawable"},
		"time-series/geo":      {"edge-not-drawable"},
		"time-series/timeline": {},
	}
}

// lossCodesNotReachedByTheRealWorkspace is the other half of the census: the
// declared codes this Workspace never produces. Each is exercised by a fixture
// instead (the comment names where), so the vocabulary is not untested — it is
// untested *by real data*, which is a different statement.
func lossCodesNotReachedByTheRealWorkspace() map[graphview.LossCode]string {
	return map[graphview.LossCode]string{
		graphview.LossSecondParent:           "a node with two parents (hierarchy fixture)",
		graphview.LossRelationNotInMatrix:    "a relation with no matrix cell (matrix fixture)",
		graphview.LossSelfEdge:               "an edge from a subject to itself (relation fixture)",
		graphview.LossParallelEdge:           "two edges between one pair (relation fixture)",
		graphview.LossUnresolvableEdge:       "an edge whose endpoint is not in the projection",
		graphview.LossTruncated:              "a neighbourhood cut by depth",
		graphview.LossNodeLimit:              "a neighbourhood cut by a node limit",
		graphview.LossBackEdge:               "a cycle met while walking (state fixture)",
		graphview.LossTransitionWithoutEvent: "a transition with no event (state fixture)",
		graphview.LossPositionMissing:        "a geo layout with an undeclared subject",
		graphview.LossTimeMissing:            "a timeline layout with an undelcared instant",
	}
}

// TestTheLossCensusOverTheRealWorkspace is the census check. It names the pair
// that changed, never just a count.
func TestTheLossCensusOverTheRealWorkspace(t *testing.T) {
	expected := lossCensus()
	if len(expected) != len(graphview.Figures)*len(graphview.Layouts) {
		t.Fatalf("the census records %d pairs, want %d figures × %d layouts = %d",
			len(expected), len(graphview.Figures), len(graphview.Layouts),
			len(graphview.Figures)*len(graphview.Layouts))
	}
	seenCodes := map[graphview.LossCode]bool{}
	for _, figure := range graphview.Figures {
		projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, figure, "default")
		if err != nil {
			t.Fatalf("%s: project the real workspace: %v", figure, err)
		}
		for _, layout := range graphview.Layouts {
			key := string(figure) + "/" + layout
			placement, err := graphview.Lay(combinationRequest(t, figure, layout, projection))
			if err != nil {
				t.Fatalf("%s: lay: %v", key, err)
			}
			actual := map[string]bool{}
			for _, loss := range placement.Losses {
				actual[string(loss.Code)] = true
				seenCodes[loss.Code] = true
			}
			var observed []string
			for code := range actual {
				observed = append(observed, code)
			}
			sort.Strings(observed)
			want, recorded := expected[key]
			if !recorded {
				t.Fatalf("%s: the census records no such pair", key)
			}
			if strings.Join(observed, ",") != strings.Join(want, ",") {
				t.Fatalf("%s: the census records %v, this run produced %v; if a layout changed what it can draw, update the census and say why",
					key, want, observed)
			}
		}
	}

	// The other half: the codes real data does not reach. A code that starts
	// appearing here is a change worth reading, and a code that disappears from
	// the declared set would be caught by the invariant test.
	notReached := lossCodesNotReachedByTheRealWorkspace()
	for code, where := range notReached {
		if seenCodes[code] {
			t.Fatalf("loss %q now appears in the reference Workspace (%s); the census must be updated to say where", code, where)
		}
	}
	// Every declared code is accounted for: reached here, or named as not
	// reached with the fixture that exercises it.
	reachable := map[graphview.LossCode]bool{}
	for code := range seenCodes {
		reachable[code] = true
	}
	for code := range notReached {
		reachable[code] = true
	}
	if len(reachable) != 12 {
		t.Fatalf("the census accounts for %d codes, want the 12 declared ones: %v", len(reachable), keys(reachable))
	}
}

func keys(set map[graphview.LossCode]bool) []string {
	var list []string
	for code := range set {
		list = append(list, string(code))
	}
	sort.Strings(list)
	return list
}

// TestTheNotReachedCodesNameWhereTheyAreExercised keeps the second half honest:
// each "not reached by real data" entry must say where it is exercised instead,
// so the entry cannot degrade into a bare list of ignored codes.
func TestTheNotReachedCodesNameWhereTheyAreExercised(t *testing.T) {
	for code, where := range lossCodesNotReachedByTheRealWorkspace() {
		if strings.TrimSpace(where) == "" {
			t.Fatalf("loss %q is recorded as not reached but names no fixture", code)
		}
	}
	if fmt.Sprint(len(lossCodesNotReachedByTheRealWorkspace())) != "11" {
		t.Fatalf("the census records %d not-reached codes, want 11 (the twelfth is the mismatch penalty)",
			len(lossCodesNotReachedByTheRealWorkspace()))
	}
}
