package operations

import (
	"path/filepath"
	"reflect"
	"testing"

	"tei/internal/index"
	"tei/internal/modelref"
	"tei/internal/modelref/derivedbridge"
	"tei/internal/subject"
	"tei/internal/workspace"
)

// The decision tables are not part of ir.World, so the Derived Index cannot
// carry what they declare with `derives`; trace adds it (#2482).
func TestTraceShowsWhatADecisionTableDerives(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "regulation-governance")
	for _, probe := range []struct {
		kind, id string
		want     int
	}{
		{"semantic-operator", "governance.exception_coverage", 12},
		{"semantic-operator", "governance.regulation_applies", 0},
		{"semantic-validation", "governance.exception.approved_on_is_stated", 1},
		{"semantic-validation", "governance.exception.valid_to_is_stated", 0},
		{"semantic-validation", "governance.exception.valid_from_not_after_valid_to", 0},
		{"semantic-validation", "governance.regulation.effective_from_not_after_effective_to", 0},
	} {
		key := modelref.Key{Scope: "semantic", Subject: subject.Subject{Kind: probe.kind, ID: probe.id}}
		out, err := TraceWorkspace(root, key, modelref.TraceOptions{Direction: "both", Mode: "full"})
		if err != nil {
			t.Fatalf("%s %s: %v", probe.kind, probe.id, err)
		}
		got := 0
		for _, row := range out.Trace.Rows {
			if row.Edge.Relation == "derives-from" && row.Status == "resolved" {
				got++
			}
		}
		if got != probe.want {
			t.Errorf("%s %s: %d derives-from edges, want %d", probe.kind, probe.id, got, probe.want)
		}
	}
}

func TestDecisionDerivationsLeaveOtherReadsAlone(t *testing.T) {
	load := func(example string) workspace.Result {
		loaded, err := workspace.Load(filepath.Join("..", "..", "examples", example))
		if err != nil {
			t.Fatal(err)
		}
		return loaded
	}
	derivesFrom := func(graph modelref.Graph) (edges, operators int) {
		for _, edge := range graph.Edges {
			if edge.Relation == "derives-from" {
				edges++
			}
		}
		for _, node := range graph.Nodes {
			if node.Key.Subject.Kind == "semantic-operator" {
				operators++
			}
		}
		return edges, operators
	}

	// A Workspace that derives nothing keeps the Derived Index it had.
	plain := load("shop-catalog")
	if got := addDecisionDerivations(index.Build(plain.World), plain, ""); !reflect.DeepEqual(got, index.Build(plain.World)) {
		t.Errorf("a Workspace without derives changed the Derived Index")
	}

	// The graph read (tei graph, Studio) carries neither the edges nor the operators.
	graph, err := WorkspaceGraph(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatal(err)
	}
	if edges, operators := derivesFrom(graph); edges != 0 || operators != 0 {
		t.Errorf("graph: %d derives-from edges and %d operators, want none", edges, operators)
	}

	// A rule that two inputs derive from is one edge.
	loaded := load("regulation-governance")
	for i := range loaded.DecisionTables {
		table := &loaded.DecisionTables[i]
		if len(table.Derivations) == 0 {
			continue
		}
		again := table.Derivations[0]
		again.Input = "another_input"
		table.Derivations = append(table.Derivations, again)
	}
	projection := derivedbridge.FromIndex(addDecisionDerivations(index.Build(loaded.World), loaded, ""), "semantic")
	if edges, operators := derivesFrom(projection.Graph); edges != 12 || operators != 1 {
		t.Errorf("repeated rules: %d derives-from edges and %d operators, want 12 and 1", edges, operators)
	}
}
