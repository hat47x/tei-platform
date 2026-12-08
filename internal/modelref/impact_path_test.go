package modelref_test

import (
	"testing"

	"tei/internal/modelref"
	"tei/internal/subject"
)

// The impact review reaches a consumer through a chain of references, one hop
// per reference, walking the references that point at the changed subject and
// then at each subject reached before it. The expectations below are written
// from that definition: the chain of subjects a candidate consumer is reached
// through, and how many references that chain contains. They are not read out
// of the traversal.

func pathOf(keys ...modelref.Key) []modelref.Key { return keys }

func findAffected(t *testing.T, affected []modelref.Affected, consumer modelref.Key) modelref.Affected {
	t.Helper()
	for _, item := range affected {
		if item.Consumer == consumer {
			return item
		}
	}
	t.Fatalf("no impact candidate for consumer %v; got %+v", consumer, affected)
	return modelref.Affected{}
}

// A direct reader is reached by one reference, and the witness names both ends
// of it.
func TestImpactPathOfADirectReader(t *testing.T) {
	graph := fixture()
	consumer := key("function", "submit-order")
	changed := key("data", "order-line")
	affected := modelref.Impact(graph, []modelref.Change{{Key: changed, Kind: "version-changed"}}, rules())
	item := findAffected(t, affected, consumer)
	if item.Hops != 1 {
		t.Fatalf("a direct reader is one reference away, got %d hops", item.Hops)
	}
	want := pathOf(changed, consumer)
	if !samePath(item.Path, want) {
		t.Fatalf("path = %v, want %v", item.Path, want)
	}
}

// An indirect consumer is reached through the intermediate subject, and the
// witness names it. Without the path the review cannot tell a direct reader
// from a distant one.
func TestImpactPathNamesTheIntermediateSubject(t *testing.T) {
	graph := fixture()
	// fixture: order-line <-reads- submit-order <-triggers- confirm-order
	changed := key("data", "order-line")
	affected := modelref.Impact(graph, []modelref.Change{{Key: changed, Kind: "version-changed"}}, rules())
	task := findAffected(t, affected, key("task", "confirm-order"))
	if task.Hops != 2 {
		t.Fatalf("the task is two references away, got %d hops", task.Hops)
	}
	want := pathOf(changed, key("function", "submit-order"), key("task", "confirm-order"))
	if !samePath(task.Path, want) {
		t.Fatalf("path = %v, want %v", task.Path, want)
	}
	// The form renders the function, so it is a second consumer at the same
	// distance, reached by a path of its own.
	form := findAffected(t, affected, key("form", "order-form"))
	if form.Hops != 2 {
		t.Fatalf("the form is two references away, got %d hops", form.Hops)
	}
	wantForm := pathOf(changed, key("function", "submit-order"), key("form", "order-form"))
	if !samePath(form.Path, wantForm) {
		t.Fatalf("path = %v, want %v", form.Path, wantForm)
	}
}

// Every candidate's path is a walk of real references: consecutive subjects are
// joined by an edge of the graph in the direction consumer -> changed. A path
// that is not backed by edges would be an invented witness.
func TestImpactPathIsBackedByEdges(t *testing.T) {
	graph := fixture()
	edges := make(map[[2]modelref.Key]bool, len(graph.Edges))
	for _, edge := range graph.Edges {
		from, issue := modelref.Resolve(graph.Nodes, modelref.Ref{Scope: edge.From.Scope, Subject: edge.From.Subject})
		if issue != "" {
			t.Fatalf("edge source did not resolve: %s", issue)
		}
		to, issue := modelref.Resolve(graph.Nodes, edge.To)
		if issue != "" {
			t.Fatalf("edge target did not resolve: %s", issue)
		}
		edges[[2]modelref.Key{from, to}] = true
	}
	changed := key("data", "order-line")
	for _, item := range modelref.Impact(graph, []modelref.Change{{Key: changed, Kind: "version-changed"}}, rules()) {
		if len(item.Path) < 2 {
			t.Fatalf("a candidate for %v carries no path", item.Consumer)
		}
		if item.Path[0] != changed {
			t.Fatalf("a path does not start at the changed subject: %v", item.Path)
		}
		if item.Path[len(item.Path)-1] != item.Consumer {
			t.Fatalf("a path does not end at its consumer: %v", item.Path)
		}
		if item.Hops != len(item.Path)-1 {
			t.Fatalf("hops=%d but the path holds %d references: %v", item.Hops, len(item.Path)-1, item.Path)
		}
		for i := 0; i+1 < len(item.Path); i++ {
			// The edges are declared consumer-first, so the path is walked
			// from the changed subject backwards.
			if !edges[[2]modelref.Key{item.Path[i+1], item.Path[i]}] {
				t.Fatalf("no reference from %v to %v, but the path claims one: %v",
					item.Path[i+1], item.Path[i], item.Path)
			}
		}
	}
}

// When a consumer is reachable by more than one chain, the witness is a
// shortest one. The graph below reaches the form directly and through the
// function; the direct reference is the shorter witness.
func TestImpactPathPrefersTheShorterChain(t *testing.T) {
	graph := fixture()
	changed := key("data", "order-line")
	function := key("function", "submit-order")
	form := key("form", "order-form")
	// Add a direct renders edge from the form to the changed data subject.
	graph.Edges = append(graph.Edges, modelref.Edge{
		From: form, To: ref(changed, "1"), Relation: "renders",
	})
	graphRules := append(rules(), modelref.Rule{Relation: "renders-data", FromKind: "form", ToKind: "data", DisplayAffects: true})
	graph.Edges[len(graph.Edges)-1].Relation = "renders-data"
	affected := modelref.Impact(graph, []modelref.Change{{Key: changed, Kind: "version-changed"}}, graphRules)
	item := findAffected(t, affected, form)
	if item.Hops != 1 {
		t.Fatalf("the direct reference is the shorter witness, got %d hops (path %v)", item.Hops, item.Path)
	}
	if !samePath(item.Path, pathOf(changed, form)) {
		t.Fatalf("path = %v, want %v", item.Path, pathOf(changed, form))
	}
	// The function is still two references away through nothing shorter.
	functionItem := findAffected(t, affected, function)
	if functionItem.Hops != 1 {
		t.Fatalf("the function reads the changed subject directly, got %d hops", functionItem.Hops)
	}
}

// The same graph read with the edges declared in a different order must give
// the same witnesses: the graph is a set of references, not a sequence.
func TestImpactPathsDoNotDependOnEdgeDeclarationOrder(t *testing.T) {
	changed := key("data", "order-line")
	change := []modelref.Change{{Key: changed, Kind: "version-changed"}}
	first := modelref.Impact(fixture(), change, rules())
	reordered := fixture()
	for i, j := 0, len(reordered.Edges)-1; i < j; i, j = i+1, j-1 {
		reordered.Edges[i], reordered.Edges[j] = reordered.Edges[j], reordered.Edges[i]
	}
	second := modelref.Impact(reordered, change, rules())
	if len(first) != len(second) {
		t.Fatalf("reordering the edges changed how many consumers were found: %d and %d", len(first), len(second))
	}
	for i := range first {
		if first[i].Consumer != second[i].Consumer ||
			first[i].Hops != second[i].Hops ||
			!samePath(first[i].Path, second[i].Path) {
			t.Fatalf("candidate %d differs after reordering: %+v and %+v", i, first[i], second[i])
		}
	}
}

// A cycle among references must not make the traversal loop. The changed
// subject is reached once by itself and its consumers once each, however the
// cycle winds.
func TestImpactPathEndsInACycle(t *testing.T) {
	a := key("data", "a")
	b := key("data", "b")
	c := key("data", "c")
	graph := modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes:  []modelref.Node{{Key: a}, {Key: b}, {Key: c}},
		Edges: []modelref.Edge{
			{From: b, To: ref(a, ""), Relation: "depends-on"},
			{From: c, To: ref(b, ""), Relation: "depends-on"},
			// The cycle: a depends on c as well, so the references wind back.
			{From: c, To: ref(a, ""), Relation: "depends-on"},
			{From: a, To: ref(c, ""), Relation: "depends-on"},
		},
	}
	cycleRules := []modelref.Rule{{Relation: "depends-on", FromKind: "data", ToKind: "data"}}
	affected := modelref.Impact(graph, []modelref.Change{{Key: a, Kind: "version-changed"}}, cycleRules)
	// a is reached by b and c; b is reached only through c; c is reached
	// directly from a. Nothing is reported twice.
	seen := make(map[modelref.Key]int, len(affected))
	for _, item := range affected {
		seen[item.Consumer]++
		if item.Hops < 1 {
			t.Fatalf("a consumer of a change is at least one reference away, got %d for %v", item.Hops, item.Consumer)
		}
		if !samePath(item.Path, append([]modelref.Key{a}, item.Path[1:]...)) {
			t.Fatalf("the path does not start at the changed subject: %v", item.Path)
		}
	}
	if seen[b] != 1 || seen[c] != 1 {
		t.Fatalf("a cycle produced duplicate or missing candidates: %+v", affected)
	}
	if seen[a] != 0 {
		t.Fatalf("the changed subject was reported as its own consumer: %+v", affected)
	}
}

// A label-only change is witnessed through edges that state display
// dependence at every hop. The witness therefore names the hops that made the
// chain count, and a hop that does not carry display dependence stops it
// (already fixed by TestDisplayRenameDoesNotLeakAcrossUnrelatedHop).
func TestImpactPathForALabelChangeStopsAtDisplayEdges(t *testing.T) {
	graph := fixture()
	changed := key("data", "order-line")
	affected := modelref.Impact(graph, []modelref.Change{{Key: changed, Kind: "display-renamed"}}, rules())
	for _, item := range affected {
		// The only display-carrying relation in the fixture is `renders`,
		// and it points at the function, not at the data subject, so no
		// chain reaches anything from the data subject.
		t.Fatalf("a label change on data reached %v through %v, but no edge states display dependence", item.Consumer, item.Path)
	}
}

// The one-snapshot review must expose the same witnesses as Impact, since it
// presents them to a reader.
func TestImpactReviewCarriesPaths(t *testing.T) {
	graph := fixture()
	review := modelref.ReviewImpactDiff(graph, graph, rules())
	if !review.GraphValid {
		t.Fatalf("the same snapshot twice is valid: %+v", review.Diagnostics)
	}
	if len(review.Affected) != 0 {
		t.Fatalf("an unchanged snapshot has no consumers to review: %+v", review.Affected)
	}

	// The two rename kinds traverse only when the edge states the matching
	// dependence, and the fixture's `reads` states neither. A removal is
	// traversed through every reference, so it produces the candidates to
	// walk.
	removed := modelref.Change{Key: key("data", "order-line"), Kind: "removed"}
	review = modelref.ReviewImpact(graph, []modelref.Change{removed}, rules())
	if !review.GraphValid || len(review.Affected) == 0 {
		t.Fatalf("a removal must produce review candidates: %+v", review)
	}
	for _, item := range review.Affected {
		if len(item.Path) < 2 {
			t.Fatalf("a review candidate carries no path: %+v", item)
		}
		if item.Path[0] != item.Changed || item.Path[len(item.Path)-1] != item.Consumer {
			t.Fatalf("a review candidate's path does not join its ends: %+v", item)
		}
		if item.Hops != len(item.Path)-1 {
			t.Fatalf("a review candidate's hops disagree with its path: %+v", item)
		}
	}
}

// The impact review is a candidate list, not proof of an effect. The path does
// not change that, and the limits are still reported.
func TestImpactPathsDoNotPromoteTheAuthorityLimits(t *testing.T) {
	graph := fixture()
	review := modelref.ReviewImpact(graph,
		[]modelref.Change{{Key: key("data", "order-line"), Kind: "removed"}}, rules())
	if len(review.AuthorityLimits) == 0 {
		t.Fatal("the review dropped its authority limits")
	}
	for _, limit := range review.AuthorityLimits {
		if limit == "" {
			t.Fatal("an empty authority limit was reported")
		}
	}
}

func samePath(got, want []modelref.Key) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// The subject package is imported by the fixture helpers in model_test.go; this
// file states that a path is made of the same typed identities the graph uses,
// not of joined strings.
var _ = subject.Subject{}
