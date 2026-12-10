package sourceedit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// graphFixtureは、1 nodeが2つの親（1つは表示、1つは隠れ）を持つ多重Graphの
// 索引を用意する。Treeは表示中の親しか見せないため、隠れ親へのedgeはusage参照
// として索引に載る（#4533 S5の対象）。
//
// Source（合成）:
//
//	node intake.node.line_item
//	  parent intake.node.order      ← Treeが表示する親
//	  parent intake.node.shipment   ← Treeが表示しない親
//	  attribute intake.node.qty type code
func graphFixture(t *testing.T) (string, sourceindex.Index) {
	t.Helper()
	dir := t.TempDir()
	content := "// graph model\n\nnamespace intake {\n  data node {\n    attribute qty type code\n    relation parent to intake.node.order\n    relation hidden to intake.node.shipment\n  }\n}\n"
	path := dir + "/semantic/intake/graph.tei"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeFileErr(path, []byte(content)); err != nil {
		t.Fatal(err)
	}

	index := sourceindex.Index{
		Artifacts: []sourceindex.Artifact{
			{Path: "semantic/intake/graph.tei", Fingerprint: sourceindex.Fingerprint([]byte(content))},
		},
	}
	node := sourceindex.Subject{Kind: "semantic-data", ID: "intake.node"}
	// node自身の宣言（表示対象）
	index.References = append(index.References, sourceindex.Reference{
		Subject: node, ArtifactPath: "semantic/intake/graph.tei",
		Range: spanOf(content, "data node {"), Role: sourceindex.RoleDefinition,
	})
	// 隠れ親への2本のedge（usage参照）: 1本はTreeが表示し、1本は表示しない
	index.References = append(index.References, sourceindex.Reference{
		Subject:      sourceindex.Subject{Kind: "semantic-relation-target", ID: "intake.node.order"},
		ArtifactPath: "semantic/intake/graph.tei",
		Range:        spanOf(content, "to intake.node.order"), Role: sourceindex.RoleUsage,
	})
	index.References = append(index.References, sourceindex.Reference{
		Subject:      sourceindex.Subject{Kind: "semantic-relation-target", ID: "intake.node.shipment"},
		ArtifactPath: "semantic/intake/graph.tei",
		Range:        spanOf(content, "to intake.node.shipment"), Role: sourceindex.RoleUsage,
	})
	return dir, index
}

func writeFileErr(path string, data []byte) error {
	return os.WriteFile(path, data, 0o644)
}

func spanOf(content string, needle string) sourceindex.Range {
	start := strings.Index(content, needle)
	if start < 0 {
		return sourceindex.Range{}
	}
	rng, _ := sourceindex.RangeFromOffsets([]byte(content), start, start+len(needle))
	return rng
}

// G2: Edge IDを持たない移動はAMBIGUOUSで拒否され、候補と非表示Edgeが返る。
func TestGraphTreeMoveWithoutEdgeIDIsAmbiguousWithHiddenEdges(t *testing.T) {
	_, index := graphFixture(t)
	node := sourceindex.Subject{Kind: "semantic-data", ID: "intake.node"}
	judgment := JudgeGraphTreeStructural(index, node, GraphOperationMove, "")
	if judgment.State != EditStateAmbiguous {
		t.Fatalf("state=%q; Edge IDの無い移動はAMBIGUOUS: %+v", judgment.State, judgment)
	}
	if len(judgment.HiddenEdges) != 2 {
		t.Fatalf("hiddenEdges=%d; 2本のedgeが見えるはず: %+v", len(judgment.HiddenEdges), judgment.HiddenEdges)
	}
	if len(judgment.Candidates) == 0 {
		t.Fatal("candidates is empty; the alternatives must be named")
	}
	if strings.Contains(judgment.Detail, "carry the edge id") == false && !strings.Contains(judgment.Detail, "edge id") {
		t.Fatalf("detail does not name the fix: %s", judgment.Detail)
	}
}

// G3の判定部: Edge IDが運ばれる付替えは値span編集に帰結するので、拒否されない。
func TestGraphTreeReParentWithEdgeIDReducesToAValueEdit(t *testing.T) {
	_, index := graphFixture(t)
	node := sourceindex.Subject{Kind: "semantic-data", ID: "intake.node"}
	judgment := JudgeGraphTreeStructural(index, node, GraphOperationReParent, "edge-1")
	if judgment.ReduceToValueEdit != true {
		t.Fatalf("reduceToValueEdit=%v; Edge IDつきの付替えは値span編集に帰結する: %+v", judgment.ReduceToValueEdit, judgment)
	}
	if judgment.State == EditStateAmbiguous {
		t.Fatalf("state=%q; Edge IDがあれば拒否されない: %+v", judgment.State, judgment)
	}
}

// G5の判定部: Edge IDつきのEdge属性編集も値span編集に帰結する。
func TestGraphTreeEdgeAttributeEditWithEdgeIDReducesToAValueEdit(t *testing.T) {
	_, index := graphFixture(t)
	node := sourceindex.Subject{Kind: "semantic-data", ID: "intake.node"}
	judgment := JudgeGraphTreeStructural(index, node, GraphOperationEditEdgeAttribute, "edge-1")
	if judgment.ReduceToValueEdit != true {
		t.Fatalf("reduceToValueEdit=%v: %+v", judgment.ReduceToValueEdit, judgment)
	}
}

// G6: 削除は値span編集として表せないため、常にUNSUPPORTED。
func TestGraphTreeDeleteIsAlwaysUnsupported(t *testing.T) {
	_, index := graphFixture(t)
	node := sourceindex.Subject{Kind: "semantic-data", ID: "intake.node"}
	for _, edgeID := range []string{"", "edge-1"} {
		judgment := JudgeGraphTreeStructural(index, node, GraphOperationDelete, edgeID)
		if judgment.State != EditStateUnsupported {
			t.Fatalf("edgeID=%q state=%q; 削除は常にUNSUPPORTED（G6）: %+v", edgeID, judgment.State, judgment)
		}
	}
}

// G7: navigateは常に残る。書込みはなく、非表示Edgeが返る。
func TestGraphTreeNavigateIsAlwaysAllowed(t *testing.T) {
	_, index := graphFixture(t)
	node := sourceindex.Subject{Kind: "semantic-data", ID: "intake.node"}
	judgment := JudgeGraphTreeStructural(index, node, GraphOperationNavigate, "")
	if !judgment.NavigateAllowed {
		t.Fatalf("navigateAllowed=%v; navigateは常に残る（G7）: %+v", judgment.NavigateAllowed, judgment)
	}
	if judgment.State != "" {
		t.Fatalf("state=%q; navigateは編集ではないので6状態を持たない", judgment.State)
	}
	if len(judgment.HiddenEdges) != 2 {
		t.Fatalf("hiddenEdges=%d; navigateでも非表示Edgeは返る: %+v", len(judgment.HiddenEdges), judgment.HiddenEdges)
	}
}

// Node所有属性の編集は値span編集に帰結する（契約の最初の試験と同じ形）。
func TestGraphTreeNodeAttributeEditReducesToAValueEdit(t *testing.T) {
	_, index := graphFixture(t)
	node := sourceindex.Subject{Kind: "semantic-data", ID: "intake.node"}
	judgment := JudgeGraphTreeStructural(index, node, GraphOperationEditNodeAttribute, "")
	if judgment.ReduceToValueEdit != true {
		t.Fatalf("reduceToValueEdit=%v; Node所有属性の編集は値span編集に帰結する: %+v", judgment.ReduceToValueEdit, judgment)
	}
}
