package documentdraft

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// #6262: the diagram projected only top-level CrossReferences, so a model that
// declared its relations inside Data elements saw them vanish from the diagram
// while `tei three-element cross-reference` reported them. These expectations are
// written from the declaration shapes, not from the projection's output.

// writeRelationModel writes a model with two data relations and one
// cross-reference, plus one relation whose target is not declared.
func writeRelationModel(t *testing.T) string {
	t.Helper()
	path := t.TempDir() + "/relations.json"
	model := threeelement.NewThreeElementModel("relations", "Relations")
	model.DataElements = []threeelement.DataElement{
		{ID: "order", Name: "Order", Relations: []threeelement.DataRelation{
			{ID: "belongs", Name: "belongs to", TargetID: "customer", Kind: "many-to-one", Directed: true},
			{ID: "missing", Name: "points nowhere", TargetID: "absent", Kind: "one-to-many"},
		}},
		{ID: "customer", Name: "Customer"},
	}
	model.CrossReferences = []threeelement.CrossReference{
		{ID: "xref", Kind: "data-to-data", FromKind: "data", FromID: "order", ToKind: "data", ToID: "customer", Directed: true},
	}
	raw, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

// A declared data relation becomes an edge, and it is distinguishable from a
// cross-reference edge: both use the kind field, but the vocabularies differ, so
// the source names which one it is.
func TestDiagramProjectsDataRelationsAsEdges(t *testing.T) {
	draft, err := Build(Request{DocumentKind: DocumentKindThreeElementDiagram,
		ModelPath: writeRelationModel(t)})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	diagram := draft.Occurrences[0].Content.Diagram

	var relations, references int
	for _, edge := range diagram.Edges {
		switch edge.Source {
		case DiagramEdgeSourceDataRelation:
			relations++
			if edge.ID != "order.belongs" && edge.ID != "order.missing" {
				t.Fatalf("data relation edge id = %q, want owner-qualified id", edge.ID)
			}
			if edge.Kind != "many-to-one" && edge.Kind != "one-to-many" {
				t.Fatalf("data relation edge kind = %q", edge.Kind)
			}
			if edge.FromID != "order" {
				t.Fatalf("data relation edge from = %q, want the declaring data element", edge.FromID)
			}
		case DiagramEdgeSourceCrossReference:
			references++
			if edge.ID != "xref" {
				t.Fatalf("cross-reference edge id = %q", edge.ID)
			}
		default:
			t.Fatalf("edge %q has no source: %q", edge.ID, edge.Source)
		}
	}
	if relations != 2 {
		t.Fatalf("data relation edges = %d, want 2 (the diagram dropped a declared relation)", relations)
	}
	if references != 1 {
		t.Fatalf("cross-reference edges = %d, want 1", references)
	}
}

// A relation whose target the model does not declare is kept and named, exactly
// as an unresolved cross-reference is. Dropping it would present a
// complete-looking diagram of an incomplete model.
func TestDiagramKeepsAnUnresolvedDataRelation(t *testing.T) {
	draft, err := Build(Request{DocumentKind: DocumentKindThreeElementDiagram,
		ModelPath: writeRelationModel(t)})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	diagram := draft.Occurrences[0].Content.Diagram

	unresolved := false
	for _, edge := range diagram.Edges {
		if edge.ID == "order.missing" {
			unresolved = edge.Resolution == ResolutionUnresolved
			if edge.ToLayer != "" {
				t.Fatalf("an unresolved relation guessed a layer: %q", edge.ToLayer)
			}
		}
	}
	if !unresolved {
		t.Fatalf("the unresolved data relation was dropped or resolved-by-guess: %+v", diagram.Edges)
	}
	if len(diagram.UnresolvedEdges) != 1 || diagram.UnresolvedEdges[0] != "order.missing" {
		t.Fatalf("unresolvedEdges = %v", diagram.UnresolvedEdges)
	}
}

// Two data elements may each declare a relation with the same id: the relation
// id is nested inside its owner, so the edge ids must stay distinct.
func TestDiagramQualifiesDataRelationIDsWithTheOwner(t *testing.T) {
	path := t.TempDir() + "/same-id.json"
	model := threeelement.NewThreeElementModel("same", "Same")
	model.DataElements = []threeelement.DataElement{
		{ID: "left", Name: "Left", Relations: []threeelement.DataRelation{
			{ID: "peer", TargetID: "right", Kind: "many-to-one"}}},
		{ID: "right", Name: "Right", Relations: []threeelement.DataRelation{
			{ID: "peer", TargetID: "left", Kind: "many-to-one"}}},
	}
	raw, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	draft, err := Build(Request{DocumentKind: DocumentKindThreeElementDiagram, ModelPath: path})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	diagram := draft.Occurrences[0].Content.Diagram

	ids := map[string]bool{}
	for _, edge := range diagram.Edges {
		if ids[edge.ID] {
			t.Fatalf("edge id %q is not unique; the nested relation id was not qualified", edge.ID)
		}
		ids[edge.ID] = true
	}
	if len(diagram.Edges) != 2 {
		t.Fatalf("edges = %d, want 2", len(diagram.Edges))
	}
	for _, want := range []string{"left.peer", "right.peer"} {
		if !ids[want] {
			t.Fatalf("missing owner-qualified edge %q: %v", want, ids)
		}
	}
}

// The shipped fixtures keep projecting: the order-system model's two declared
// relations and the self-description's relations must all reach the diagram.
func TestShippedModelsProjectTheirDataRelations(t *testing.T) {
	for _, tc := range []struct {
		name      string
		path      string
		wantEdges int
	}{
		{"order-system", "../../testdata/three-element/order-system/model.json", 5},
		{"self-model", "../../testdata/three-element/tei-self-model/model.json", 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			draft, err := Build(Request{DocumentKind: DocumentKindThreeElementDiagram, ModelPath: tc.path})
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			diagram := draft.Occurrences[0].Content.Diagram
			if len(diagram.Edges) != tc.wantEdges {
				t.Fatalf("edges = %d, want %d", len(diagram.Edges), tc.wantEdges)
			}
			relations := 0
			for _, edge := range diagram.Edges {
				if edge.Source == DiagramEdgeSourceDataRelation {
					relations++
					if strings.TrimSpace(edge.Kind) == "" {
						t.Fatalf("relation edge %q has no kind", edge.ID)
					}
				}
			}
			if relations == 0 {
				t.Fatalf("no data relation reached the diagram")
			}
		})
	}
}
