package main

import (
	"encoding/json"
	"os/exec"
	"testing"

	"tei/internal/modelref"
	dsl "tei/reference/tei-dsl-surface"
)

// Pin the README review route without building a graph from the explanation.
func TestDslReviewFollowsCanonicalGraph(t *testing.T) {
	root := referenceWorkspaceRoot(t)
	binary := sharedCLIBinary(t)
	read := func(out any, args ...string) {
		t.Helper()
		raw, err := exec.Command(binary, args...).Output()
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, raw)
		}
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	const relation = "sales.order.lines"
	const rule = "sales.order.lines.line_number_unique"
	var graph struct {
		OK     bool `json:"ok"`
		Result struct {
			Result struct {
				Graph modelref.Graph `json:"graph"`
			} `json:"result"`
		} `json:"result"`
	}
	read(&graph, "graph", "-workspace", root, "-graph-op", "neighborhood", "-subject-kind", "semantic-relation", "-subject-id", relation, "-direction", "both", "-depth", "1")
	if !graph.OK {
		t.Fatal("graph did not return a neighborhood")
	}
	for _, want := range []struct{ fromKind, fromID, label, toKind, toID string }{
		{"semantic-validation", rule, "relation", "semantic-relation", relation},
		{"semantic-relation", relation, "targets", "semantic-data", "sales.order_line"},
	} {
		found := false
		for _, edge := range graph.Result.Result.Graph.Edges {
			if edge.From.Subject.Kind == want.fromKind && edge.From.Subject.ID == want.fromID &&
				string(edge.Relation) == want.label && edge.To.Subject.Kind == want.toKind && edge.To.Subject.ID == want.toID {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing directed edge %+v", want)
		}
	}
	var packet dsl.Explanation
	read(&packet, "dsl", "-workspace", root, "-namespace", "sales", "-explain", "-json")
	for _, row := range packet.Rules {
		if row.ID != rule {
			continue
		}
		if row.Attribute != "sales.order_line.line_number" || !row.Citation.Found || row.Citation.SubjectID != rule {
			t.Fatalf("review row does not connect the graph rule to its attribute and source: %+v", row)
		}
		if row.Kind != "relation-unique" || row.Operator != "" || row.Implementation != "" {
			t.Fatalf("expected a built-in relation-unique rule without operator selection: %+v", row)
		}
		if row.Relation != relation || row.ScopeRelation != "" {
			t.Fatalf("expected canonical relation without an authored per clause: %+v", row)
		}
		compareCitationWithCanonicalPath(t, row.Citation)
		refs := querySourceIndex(t, "semantic-relation", relation)
		for _, ref := range refs {
			if ref.Role == "definition" && ref.ArtifactPath == "semantic/sales/order.tei" && ref.Range.Start.Offset < ref.Range.End.Offset {
				return
			}
		}
		t.Fatalf("no original relation definition in Source Index: %+v", refs)
	}
	t.Fatalf("explanation did not contain %s", rule)
}
