package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/plugin"
)

func closureNodeFor(closure plugin.DependencyClosure, id string) (plugin.ClosureNode, bool) {
	for _, node := range closure.Nodes {
		if node.Plugin == id {
			return node, true
		}
	}
	return plugin.ClosureNode{}, false
}

// A package whose whole closure resolves is complete, and the walk records the
// path that reached each requirement.
func TestDependencyClosureResolvesTheWholeChain(t *testing.T) {
	leaf := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.leaf"), Version: "1.2.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	middle := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.middle"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: leaf.ID, CompatibleMajor: 1},
		},
	}
	root := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: middle.ID, CompatibleMajor: 1},
		},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{leaf, middle}}
	closure := plugin.ResolveDependencyClosure(root, catalog)
	if !closure.Complete {
		t.Fatalf("complete closure refused: %+v", closure.Nodes)
	}
	if closure.Direct != 1 || closure.Transitive != 1 {
		t.Fatalf("direct=%d transitive=%d", closure.Direct, closure.Transitive)
	}
	middleNode, _ := closureNodeFor(closure, "tei.runtime.middle")
	if middleNode.State != plugin.ClosureSatisfied || middleNode.Version != "1.0.0" {
		t.Fatalf("middle node = %+v", middleNode)
	}
	leafNode, ok := closureNodeFor(closure, "tei.runtime.leaf")
	if !ok {
		t.Fatal("the transitive requirement is missing from the walk")
	}
	if leafNode.Depth != 2 || leafNode.RequiredBy != "tei.runtime.middle" {
		t.Fatalf("leaf node = %+v; the path that reached it must be recorded", leafNode)
	}
	if len(closure.NotEstablished) == 0 {
		t.Fatal("a complete closure must still name what it does not claim")
	}
}

// A missing dependency is named, and the walk keeps going so a caller sees every
// gap at once instead of one per run.
func TestDependencyClosureReportsEveryMissingRequirement(t *testing.T) {
	root := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: core.MustCanonicalID("tei.runtime.absent.one"), CompatibleMajor: 1},
			{Plugin: core.MustCanonicalID("tei.runtime.absent.two"), CompatibleMajor: 1},
		},
	}
	closure := plugin.ResolveDependencyClosure(root, plugin.Catalog{})
	if closure.Complete {
		t.Fatal("a closure with missing entries must not be complete")
	}
	if len(closure.Missing) != 2 {
		t.Fatalf("missing = %v, want both", closure.Missing)
	}
	for _, id := range []string{"tei.runtime.absent.one", "tei.runtime.absent.two"} {
		node, ok := closureNodeFor(closure, id)
		if !ok {
			t.Fatalf("%s missing from the walk", id)
		}
		if node.State != plugin.ClosureMissing {
			t.Fatalf("%s state = %s", id, node.State)
		}
		if node.ResolverCode != plugin.DiagnosticNoCompatiblePlugin {
			t.Fatalf("%s resolverCode = %q", id, node.ResolverCode)
		}
	}
}

// A cycle is reported as a cycle rather than as an infinite walk.
func TestDependencyClosureReportsCycle(t *testing.T) {
	a := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.a"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: core.MustCanonicalID("tei.runtime.b"), CompatibleMajor: 1},
		},
	}
	b := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.b"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: core.MustCanonicalID("tei.runtime.a"), CompatibleMajor: 1},
		},
	}
	root := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: a.ID, CompatibleMajor: 1},
		},
	}
	closure := plugin.ResolveDependencyClosure(root, plugin.Catalog{Plugins: []plugin.Definition{a, b}})
	if closure.Complete {
		t.Fatal("a cyclic closure must not be complete")
	}
	found := false
	for _, node := range closure.Nodes {
		if node.State == plugin.ClosureCycle {
			found = true
			if node.ResolverCode != plugin.DiagnosticDependencyCycle {
				t.Fatalf("cycle node resolverCode=%q", node.ResolverCode)
			}
		}
	}
	if !found {
		t.Fatalf("no cycle reported: %+v", closure.Nodes)
	}
	// The walk terminates: the cycle is a node, not an infinite loop.
	if len(closure.Nodes) > 10 {
		t.Fatalf("cycle produced %d nodes; the walk did not terminate", len(closure.Nodes))
	}
}

// Two catalog entries declaring the same id and version are ambiguous, and the
// choice is not made silently.
func TestDependencyClosureReportsAmbiguousVersion(t *testing.T) {
	first := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.dup"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	second := first
	second.Provides = []plugin.Capability{{
		Kind: plugin.CapabilityObservationProvider,
		ID:   core.MustCanonicalID("runtime.dup.observer"),
	}}
	root := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: first.ID, CompatibleMajor: 1},
		},
	}
	closure := plugin.ResolveDependencyClosure(root, plugin.Catalog{Plugins: []plugin.Definition{first, second}})
	node, ok := closureNodeFor(closure, "tei.runtime.dup")
	if !ok {
		t.Fatal("the ambiguous requirement is missing from the walk")
	}
	if node.State != plugin.ClosureAmbiguous {
		t.Fatalf("state = %s, want %s", node.State, plugin.ClosureAmbiguous)
	}
	if node.ResolverCode != plugin.DiagnosticDuplicatePluginVersion {
		t.Fatalf("resolverCode = %q", node.ResolverCode)
	}
}

// A second path that demands a different major is incompatible, and the node
// names the version that was already fixed.
func TestDependencyClosureReportsIncompatibleTransitive(t *testing.T) {
	shared := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.shared"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	wantsOne := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.wants.one"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: shared.ID, CompatibleMajor: 1},
		},
	}
	wantsTwo := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.wants.two"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: shared.ID, CompatibleMajor: 2},
		},
	}
	root := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: wantsOne.ID, CompatibleMajor: 1},
			{Plugin: wantsTwo.ID, CompatibleMajor: 1},
		},
	}
	closure := plugin.ResolveDependencyClosure(root,
		plugin.Catalog{Plugins: []plugin.Definition{shared, wantsOne, wantsTwo}})
	if closure.Complete {
		t.Fatal("a conflicting closure must not be complete")
	}
	incompatible := 0
	for _, node := range closure.Nodes {
		if node.Plugin == "tei.runtime.shared" && node.State == plugin.ClosureIncompatible {
			incompatible++
			if node.ResolverCode != plugin.DiagnosticIncompatibleTransitive {
				t.Fatalf("resolverCode = %q", node.ResolverCode)
			}
			if !strings.Contains(node.Message, "1.0.0") {
				t.Fatalf("message does not name the fixed version: %q", node.Message)
			}
		}
	}
	if incompatible == 0 {
		t.Fatalf("no incompatible node: %+v", closure.Nodes)
	}
}

// The closure never mutates the catalog and the same inputs yield the same order.
func TestDependencyClosureIsDeterministicAndReadOnly(t *testing.T) {
	leaf := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.leaf"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	root := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: leaf.ID, CompatibleMajor: 1},
			{Plugin: core.MustCanonicalID("tei.runtime.absent"), CompatibleMajor: 1},
		},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{leaf}}
	before := len(catalog.Plugins)
	first := plugin.ResolveDependencyClosure(root, catalog)
	second := plugin.ResolveDependencyClosure(root, catalog)
	if len(catalog.Plugins) != before {
		t.Fatalf("catalog grew to %d entries", len(catalog.Plugins))
	}
	if len(first.Nodes) != len(second.Nodes) {
		t.Fatalf("unstable node count")
	}
	for i := range first.Nodes {
		if first.Nodes[i].Plugin != second.Nodes[i].Plugin ||
			first.Nodes[i].State != second.Nodes[i].State {
			t.Fatalf("unstable node %d: %+v vs %+v", i, first.Nodes[i], second.Nodes[i])
		}
	}
}

// Every state must be reachable, so the vocabulary is testable rather than
// decorative.
func TestEveryClosureStateHasAProducer(t *testing.T) {
	leaf := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.leaf"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	shared := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.shared"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	dupA := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.dup"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	dupB := dupA
	dupB.Provides = []plugin.Capability{{
		Kind: plugin.CapabilityObservationProvider,
		ID:   core.MustCanonicalID("runtime.dup.observer"),
	}}
	cycleA := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.cycle.a"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: core.MustCanonicalID("tei.runtime.cycle.b"), CompatibleMajor: 1},
		},
	}
	cycleB := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.cycle.b"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: cycleA.ID, CompatibleMajor: 1},
		},
	}
	wantsOne := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.wants.one"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: shared.ID, CompatibleMajor: 1},
		},
	}
	wantsTwo := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.wants.two"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: shared.ID, CompatibleMajor: 2},
		},
	}

	produced := map[string]bool{}
	record := func(closure plugin.DependencyClosure) {
		for _, node := range closure.Nodes {
			produced[node.State] = true
		}
	}
	// satisfied + missing
	record(plugin.ResolveDependencyClosure(plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: leaf.ID, CompatibleMajor: 1},
			{Plugin: core.MustCanonicalID("tei.runtime.absent"), CompatibleMajor: 1},
		},
	}, plugin.Catalog{Plugins: []plugin.Definition{leaf}}))
	// ambiguous
	record(plugin.ResolveDependencyClosure(plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: dupA.ID, CompatibleMajor: 1},
		},
	}, plugin.Catalog{Plugins: []plugin.Definition{dupA, dupB}}))
	// cycle
	record(plugin.ResolveDependencyClosure(plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: cycleA.ID, CompatibleMajor: 1},
		},
	}, plugin.Catalog{Plugins: []plugin.Definition{cycleA, cycleB}}))
	// incompatible
	record(plugin.ResolveDependencyClosure(plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: wantsOne.ID, CompatibleMajor: 1},
			{Plugin: wantsTwo.ID, CompatibleMajor: 1},
		},
	}, plugin.Catalog{Plugins: []plugin.Definition{shared, wantsOne, wantsTwo}}))
	// invalid
	record(plugin.ResolveDependencyClosure(plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.root"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: core.MustCanonicalID("tei.runtime.seed"), CompatibleMajor: 0},
		},
	}, plugin.Catalog{}))

	// The invalid state is named directly too, so the vocabulary has a test that
	// names it rather than reaching it only as a side effect.
	if plugin.ClosureInvalid != "invalid" {
		t.Fatalf("ClosureInvalid = %q", plugin.ClosureInvalid)
	}

	var missing []string
	for _, state := range plugin.ClosureStates {
		if !produced[state] {
			missing = append(missing, state)
		}
	}
	if len(missing) != 0 {
		t.Fatalf("closure states with no producer: %v", missing)
	}
}

func TestDependencyClosureVocabularyIsStable(t *testing.T) {
	if plugin.DependencyClosureSchemaVersion != "tei.plugin-dependency-closure/v0" {
		t.Fatalf("DependencyClosureSchemaVersion = %q; changing it changes the external contract",
			plugin.DependencyClosureSchemaVersion)
	}
	want := []string{
		"satisfied", "missing", "ambiguous", "incompatible", "cycle", "invalid",
	}
	if strings.Join(plugin.ClosureStates, ",") != strings.Join(want, ",") {
		t.Fatalf("ClosureStates = %v, want %v", plugin.ClosureStates, want)
	}
	// The report carries its own schema version at run time too.
	got := plugin.ResolveDependencyClosure(plugin.Definition{}, plugin.Catalog{})
	if got.SchemaVersion != "tei.plugin-dependency-closure/v0" {
		t.Fatalf("result schemaVersion = %q", got.SchemaVersion)
	}
	// An empty root yields an empty, complete closure: nothing was required, so
	// nothing is missing.
	if !got.Complete || len(got.Nodes) != 0 {
		t.Fatalf("empty root = %+v", got)
	}
}
