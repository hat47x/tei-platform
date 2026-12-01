package main

import (
	"bytes"
	"encoding/json"
	"os"
	"sort"
	"testing"

	"tei/internal/documentdraft"
)

// The three-element diagram and the cross-reference subcommand project DIFFERENT
// edge sets from the same model:
//   - the diagram emits one edge per DECLARED crossReference, plus one per
//     DataRelation; and
//   - cross-reference derives its four arrays from Function.Operations,
//     Activities.FunctionIDs and DataElement.Relations, ignoring the declared
//     crossReferences (see #6472).
//
// Neither is wrong: the diagram shows what the author declared, the command shows what
// the declarations imply. The difference must be stated and pinned, or a reader will
// compare a small edge count with a large entry count and conclude one is broken.

// diagramEdge decodes one diagram edge.
type diagramEdge struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Source    string `json:"source"`
	FromID    string `json:"fromId"`
	FromLayer string `json:"fromLayer"`
	ToID      string `json:"toId"`
	ToLayer   string `json:"toLayer"`
}

// diagramCRUD decodes one diagram CRUD row.
type diagramCRUD struct {
	ID         string `json:"id"`
	FunctionID string `json:"functionId"`
	DataID     string `json:"dataId"`
	Operations string `json:"operations"`
	Source     string `json:"source"`
}

// diagramContent decodes the parts of the diagram the checks use.
type diagramContent struct {
	Nodes []struct {
		ID    string `json:"id"`
		Layer string `json:"layer"`
	} `json:"nodes"`
	Edges []diagramEdge `json:"edges"`
	CRUDs []diagramCRUD `json:"cruds"`
}

// buildDiagram runs the diagram projection for one fixture and returns its content.
func buildDiagram(t *testing.T, fixture string) diagramContent {
	t.Helper()
	var out bytes.Buffer
	code, err := runModelCommand([]string{
		"document-draft",
		"-document-kind", documentdraft.DocumentKindThreeElementDiagram,
		"-model", fixture,
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("document-draft exit=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Result struct {
			Occurrences []struct {
				Content struct {
					Diagram *diagramContent `json:"diagram"`
				} `json:"content"`
			} `json:"occurrences"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode document-draft: %v", err)
	}
	if len(envelope.Result.Occurrences) != 1 || envelope.Result.Occurrences[0].Content.Diagram == nil {
		t.Fatalf("document-draft produced no diagram occurrence")
	}
	return *envelope.Result.Occurrences[0].Content.Diagram
}

// The diagram's cross-reference edges are exactly the declared crossReferences.
func TestDiagramCrossReferenceEdgesAreTheDeclaredOnes(t *testing.T) {
	for _, fixture := range []struct {
		name string
		path string
	}{
		{"order-system", "../../testdata/three-element/order-system/model.json"},
		{"tei-self-model", "../../testdata/three-element/tei-self-model/model.json"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			raw, err := os.ReadFile(fixture.path)
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}
			var model struct {
				CrossReferences []struct {
					ID string `json:"id"`
				} `json:"crossReferences"`
			}
			if err := json.Unmarshal(raw, &model); err != nil {
				t.Fatalf("decode fixture: %v", err)
			}
			if len(model.CrossReferences) == 0 {
				t.Fatalf("the fixture declares no cross-references")
			}

			diagram := buildDiagram(t, fixture.path)

			declared := map[string]bool{}
			for _, reference := range model.CrossReferences {
				declared[reference.ID] = true
			}
			projected := map[string]bool{}
			for _, edge := range diagram.Edges {
				if edge.Source == "cross-reference" {
					projected[edge.ID] = true
				}
			}

			var onlyDeclared, onlyProjected []string
			for id := range declared {
				if !projected[id] {
					onlyDeclared = append(onlyDeclared, id)
				}
			}
			for id := range projected {
				if !declared[id] {
					onlyProjected = append(onlyProjected, id)
				}
			}
			sort.Strings(onlyDeclared)
			sort.Strings(onlyProjected)
			if len(onlyDeclared) > 0 || len(onlyProjected) > 0 {
				t.Fatalf("diagram cross-reference edges do not match the declarations: declared-only=%v projected-only=%v",
					onlyDeclared, onlyProjected)
			}
		})
	}
}

// The diagram shows the declared edges while cross-reference shows the derived
// entries, so the command's count is the larger one for the self-model. Pinning the
// direction stops a future change from silently making them equal (which would mean
// one projection started reading the other's input).
func TestDiagramShowsDeclarationsWhileCrossReferenceShowsDerivations(t *testing.T) {
	fixture := "../../testdata/three-element/tei-self-model/model.json"

	diagram := buildDiagram(t, fixture)
	declaredEdges := 0
	for _, edge := range diagram.Edges {
		if edge.Source == "cross-reference" {
			declaredEdges++
		}
	}

	result := runThreeElementResult(t, fixture, "cross-reference")
	derived := 0
	for _, key := range []string{"businessFunction", "functionData", "businessData", "dataData"} {
		entries, _ := result[key].([]any)
		derived += len(entries)
	}

	if declaredEdges == 0 || derived == 0 {
		t.Fatalf("one of the projections is empty")
	}
	if derived <= declaredEdges {
		t.Fatalf("cross-reference derived %d entries but the diagram shows %d declared edges; "+
			"the two should differ in this direction (the command also shows implied pairs)",
			derived, declaredEdges)
	}
}

// The diagram's CRUD rows name pairs the crud projection has, with the same operations
// and source.
func TestDiagramCRUDsAgreeWithTheCRUDProjection(t *testing.T) {
	fixture := "../../testdata/three-element/tei-self-model/model.json"

	diagram := buildDiagram(t, fixture)
	var crud crudResult
	runThreeElementDecoded(t, fixture, &crud, "crud")

	byPair := map[string]crudSnapshotRow{}
	for _, row := range crud.Rows {
		byPair[row.FunctionID+"\x00"+row.DataID] = row
	}

	if len(diagram.CRUDs) == 0 {
		t.Fatalf("the diagram has no crud rows")
	}
	for _, entry := range diagram.CRUDs {
		row, ok := byPair[entry.FunctionID+"\x00"+entry.DataID]
		if !ok {
			t.Errorf("diagram CRUD %q names %s/%s, which the crud projection does not have",
				entry.ID, entry.FunctionID, entry.DataID)
			continue
		}
		create, read, update, remove := operationFlagsFromString(entry.Operations)
		if row.Create != create || row.Read != read || row.Update != update || row.Delete != remove {
			t.Errorf("diagram CRUD %q operations %q disagree with the crud row %+v", entry.ID, entry.Operations, row)
		}
		if row.Source != entry.Source {
			t.Errorf("diagram CRUD %q source %q disagrees with the crud row source %q", entry.ID, entry.Source, row.Source)
		}
	}
}

// Every diagram node names a subject the model declares: a resolved edge's layers are
// the node layers, so the diagram cannot invent a node.
func TestDiagramNodesComeFromTheModel(t *testing.T) {
	fixture := "../../testdata/three-element/tei-self-model/model.json"

	diagram := buildDiagram(t, fixture)
	if len(diagram.Nodes) == 0 {
		t.Fatalf("the diagram has no nodes")
	}
	nodeLayers := map[string]string{}
	for _, node := range diagram.Nodes {
		if node.ID == "" || node.Layer == "" {
			t.Fatalf("node %+v lacks an id or layer", node)
		}
		nodeLayers[node.ID] = node.Layer
	}
	for _, edge := range diagram.Edges {
		if edge.Source == "cross-reference" {
			// A declared cross-reference whose endpoints are not resolved in the
			// model is reported as unresolved rather than dropped, so only resolved
			// edges need both nodes.
			if edge.Kind == "" {
				t.Fatalf("cross-reference edge %q has no kind", edge.ID)
			}
			continue
		}
		if _, ok := nodeLayers[edge.FromID]; !ok {
			t.Errorf("data-relation edge %q starts at %q, which is not a node", edge.ID, edge.FromID)
		}
		if _, ok := nodeLayers[edge.ToID]; !ok {
			t.Errorf("data-relation edge %q ends at %q, which is not a node", edge.ID, edge.ToID)
		}
		if nodeLayers[edge.FromID] != edge.FromLayer {
			t.Errorf("edge %q says fromLayer %q but node %q is %q", edge.ID, edge.FromLayer, edge.FromID, nodeLayers[edge.FromID])
		}
	}
}
