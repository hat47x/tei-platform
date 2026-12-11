package sourceedit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// Issue #4533の16ケース移植の残部分。P2（別Scopeの同名）とG*（判定がGraphを
// 書き換えない）を、判定層の正式な試験として固定する。P1/N1〜N5/G2/G3/G5/G6/G7
// は typed_edit_test.go と graph_tree_test.go に既に在る。

// twoScopeFixtureは、別Scopeの同名属性を2つ持つ索引を用意する。P2の対象である。
func twoScopeFixture(t *testing.T) (string, sourceindex.Index) {
	t.Helper()
	dir := t.TempDir()
	content := "// two scopes\n\nnamespace intake {\n  data request {\n    attribute status type code\n  }\n  data ticket {\n    attribute status type code\n  }\n}\n"
	path := filepath.Join(dir, "semantic", "intake", "two.tei")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	fingerprint := sourceindex.Fingerprint([]byte(content))
	refFor := func(id string) sourceindex.Reference {
		needle := "attribute status"
		// P2: 別Scopeの同名は、別のSubject ID（intake.request.status と
		// intake.ticket.status）として索引に載る。spanは各宣言の位置から取る。
		start := strings.Index(content[viewOffset(content, id):], needle) + viewOffset(content, id) + len(needle) + len(" type ")
		end := start + len("code")
		rng, err := sourceindex.RangeFromOffsets([]byte(content), start, end)
		if err != nil {
			t.Fatal(err)
		}
		return sourceindex.Reference{
			Subject:      sourceindex.Subject{Kind: "semantic-attribute-type", ID: id},
			ArtifactPath: "semantic/intake/two.tei",
			Range:        rng,
			Role:         sourceindex.RoleDefinition,
		}
	}
	index := sourceindex.Index{
		Artifacts: []sourceindex.Artifact{{Path: "semantic/intake/two.tei", Fingerprint: fingerprint}},
		References: []sourceindex.Reference{
			refFor("intake.request.status"),
			refFor("intake.ticket.status"),
		},
	}
	return dir, index
}

// viewOffsetは、Subject IDが指す宣言の行位置を返す。合成Sourceの中で
// `data request`と`data ticket`の順に並んでいることを利用する。
func viewOffset(content, id string) int {
	if strings.Contains(id, "ticket") {
		return strings.Index(content, "data ticket")
	}
	return strings.Index(content, "data request")
}

// P2: 別Scopeの同名 intake.ticket.status への編集は、intake.request.status の
// spanに触れない。完全なSubject IDで区別できることが、この試験で固定される。
func TestTypedEditInASeparateScopeLeavesTheSameNamedSubjectAlone(t *testing.T) {
	root, index := twoScopeFixture(t)

	// ticket側のspan値を確認（索引が2つの同名を区別して載せていることの下地）。
	ticket := index.ReferencesFor(sourceindex.Subject{Kind: "semantic-attribute-type", ID: "intake.ticket.status"})
	if len(ticket) != 1 {
		t.Fatalf("ticket refs=%d; 別Scopeの同名は別Subjectとして1件ずつ解決するはず", len(ticket))
	}
	request := index.ReferencesFor(sourceindex.Subject{Kind: "semantic-attribute-type", ID: "intake.request.status"})
	if len(request) != 1 {
		t.Fatalf("request refs=%d", len(request))
	}
	requestBytesBefore := string(fileBytes(t, root, "semantic/intake/two.tei")[request[0].Range.Start.Offset:request[0].Range.End.Offset])
	if requestBytesBefore != "code" {
		t.Fatalf("request span holds %q", requestBytesBefore)
	}

	// ticket側を編集する。
	plan := TypedEditPlan{
		Subject:           sourceindex.Subject{Kind: "semantic-attribute-type", ID: "intake.ticket.status"},
		ReviewFingerprint: index.Artifacts[0].Fingerprint,
		ProjectedValue:    "code",
		NewValue:          "text",
	}
	validate := func(string) error { return nil }
	result, err := JudgeAndApplyTypedEdit(index, root, plan, validate)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != EditStateApplied {
		t.Fatalf("state=%q; ticket側の編集はAPPLIED: %+v", result.State, result)
	}

	// request側のspan値は不変である。
	after := fileBytes(t, root, "semantic/intake/two.tei")
	requestBytesAfter := string(after[request[0].Range.Start.Offset:request[0].Range.End.Offset])
	if requestBytesAfter != "code" {
		t.Fatalf("request span changed to %q; 別Scopeの同名は触れない（P2）", requestBytesAfter)
	}
	// ticket側だけが変わっている。
	ticketBytesAfter := string(after[ticket[0].Range.Start.Offset:ticket[0].Range.End.Offset])
	if ticketBytesAfter != "text" {
		t.Fatalf("ticket span is %q; the edit did not land", ticketBytesAfter)
	}
}

// G*: 判定はGraphを書き換えない。JudgeGraphTreeStructuralは分類だけを行い、
// どの状態であってもSourceのbyteに触れない。
func TestGraphTreeJudgmentNeverWritesTheSource(t *testing.T) {
	dir, index := graphFixture(t)
	node := sourceindex.Subject{Kind: "semantic-data", ID: "intake.node"}
	artifact := index.Artifacts[0].Path
	before := append([]byte(nil), fileBytes(t, dir, artifact)...)

	for _, operation := range []string{
		GraphOperationMove, GraphOperationDelete, GraphOperationEditEdgeAttribute,
		GraphOperationNavigate, GraphOperationEditNodeAttribute, GraphOperationReParent,
	} {
		for _, edgeID := range []string{"", "edge-1"} {
			judgment := JudgeGraphTreeStructural(index, node, operation, edgeID)
			_ = judgment
			after := fileBytes(t, dir, artifact)
			if string(after) != string(before) {
				t.Fatalf("%s (edgeID=%q): the judgment changed the Source bytes", operation, edgeID)
			}
		}
	}
}
