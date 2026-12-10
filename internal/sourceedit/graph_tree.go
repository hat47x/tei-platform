package sourceedit

// Graph→Treeの構造操作の判定（#4533のS5）。損失Treeは第二の親・並行Edge・
// Edge Identityを表示しない。表示行がEdge IDを持たない限り、その操作に必要な
// 構造は判定できないので、候補と非表示Edgeを返して拒否する。navigateは書込みを
// 伴わないため常に残る。
//
// 操作が値span編集に帰結する場合（Node所有属性の編集、Edge IDつきの付替えによる
// 関係先の変更）は、判定結果が ReduceToValueEdit を示し、呼び手は
// JudgeAndApplyTypedEdit で既存の適用順に進める。

import (
	"fmt"
	"sort"

	"tei/internal/sourceindex"
)

// Graph→Treeの操作の種類（#4533の操作別テーブルの列）。
const (
	GraphOperationEditNodeAttribute = "edit-node-attribute"
	GraphOperationReParent          = "re-parent"
	GraphOperationMove              = "move"
	GraphOperationDelete            = "delete"
	GraphOperationEditEdgeAttribute = "edit-edge-attribute"
	GraphOperationNavigate          = "navigate"
)

// GraphTreeJudgmentは、Graph→Treeの構造操作1件の判定である。
type GraphTreeJudgment struct {
	// Stateは6状態の語彙の1つ。navigateは編集ではないので空のまま、
	// NavigateAllowedだけを返す。
	State string `json:"state,omitempty"`
	// Detailは読み手が次に取れる行動の言葉で理由を述べる。
	Detail string `json:"detail,omitempty"`
	// Candidatesは、AMBIGUOUSのときに読み手に見せる代替の解決先。
	Candidates []sourceindex.Reference `json:"candidates,omitempty"`
	// HiddenEdgesは、Treeが表示しなかったedge（usage参照）。移動や付替えが
	// 触れる可能性のある並行Edgeを、読み手が見えるようにする。
	HiddenEdges []sourceindex.Reference `json:"hiddenEdges,omitempty"`
	// NavigateAllowedは、この操作がnavigateのとき常にtrueである。書込みはない。
	NavigateAllowed bool `json:"navigateAllowed,omitempty"`
	// ReduceToValueEditは、この操作が値span編集に帰結することを示す。trueの
	// 場合、呼び手はJudgeAndApplyTypedEditで既存の適用順に進める。
	ReduceToValueEdit bool `json:"reduceToValueEdit,omitempty"`
}

// JudgeGraphTreeStructuralは、Graph→Treeの構造操作1件を判定する。
//
// Node所有属性の編集は値span編集に帰結するので ReduceToValueEdit を返す。
// Edge IDつきの付替えと移動は、関係先（semantic-relation-target）の値span編集に
// 帰結するので同様である。削除は値span編集として表せないため、常にUNSUPPORTED
// である（G6の実測どおり）。Edge IDを持たない移動・削除・Edge属性編集は、
// 操作に必要な構造がTreeで失われているためAMBIGUOUSで拒否し、候補と非表示Edge
// を返す。navigateは常に残る。
func JudgeGraphTreeStructural(index sourceindex.Index, node sourceindex.Subject, operation, edgeID string) GraphTreeJudgment {
	switch operation {
	case GraphOperationNavigate:
		return GraphTreeJudgment{
			NavigateAllowed: true,
			Detail:          "navigate writes nothing and is always available; the hidden edges are listed for the caller",
			HiddenEdges:     hiddenEdgesFor(index, node),
		}
	case GraphOperationEditNodeAttribute:
		// Node所有属性の編集は、その属性の値span編集に帰結する。Edgeは要らない
		// （#4533の操作別テーブル: Node所有属性の変更は安全な操作）。
		return GraphTreeJudgment{
			ReduceToValueEdit: true,
			Detail:            "the node attribute edit writes an owned value span; judge it as a value-span edit",
			HiddenEdges:       hiddenEdgesFor(index, node),
		}
	case GraphOperationDelete:
		// 削除は値span編集として表せない（G6の実測: UNSUPPORTED）。Edge IDが
		// あっても、削除はnodeとその全edgeの構造を変えるので、この判定の対象外。
		return GraphTreeJudgment{
			State:       EditStateUnsupported,
			Detail:      "deletion is not a value-span edit; the structural change is outside this judgment",
			HiddenEdges: hiddenEdgesFor(index, node),
		}
	case GraphOperationMove, GraphOperationReParent, GraphOperationEditEdgeAttribute:
		if edgeID == "" {
			// Edge Identityが無いと、どのedgeを指すか決められない。Treeは第二の
			// 親と並行Edgeを表示しないので、候補と非表示Edgeを返して拒否する。
			refs := index.ReferencesFor(node)
			candidates := append([]sourceindex.Reference(nil), refs...)
			sort.Slice(candidates, func(i, j int) bool {
				return candidates[i].Range.Start.Offset < candidates[j].Range.Start.Offset
			})
			return GraphTreeJudgment{
				State: EditStateAmbiguous,
				Detail: fmt.Sprintf("%s without an edge identity: the tree hides %d edge(s) that carry the structure; carry the edge id or navigate first",
					operation, len(hiddenEdgesFor(index, node))),
				Candidates:  candidates,
				HiddenEdges: hiddenEdgesFor(index, node),
			}
		}
		switch operation {
		case GraphOperationMove, GraphOperationReParent:
			// 付替えは関係先の値span編集に帰結する。呼び手は、関係先のSubjectを
			// 指してJudgeAndApplyTypedEditを呼ぶ。
			return GraphTreeJudgment{
				ReduceToValueEdit: true,
				Detail:            "the re-parent writes the relation target; judge it as a value-span edit on the semantic-relation-target subject",
			}
		default:
			// Edge IDつきのEdge属性編集は、edgeが所有する属性の値span編集に
			// 帰結する。
			return GraphTreeJudgment{
				ReduceToValueEdit: true,
				Detail:            "the edge attribute edit writes an owned value span; judge it as a value-span edit",
			}
		}
	default:
		return GraphTreeJudgment{
			State:  EditStateUnsupported,
			Detail: fmt.Sprintf("unknown Graph→Tree operation %q", operation),
		}
	}
}

// hiddenEdgesForは、nodeの宣言と同じSource file内にあるusage参照（宣言以外の
// 参照）を、Treeが表示しないedgeとして返す。semanticの1fileは1つの宣言体であり、
// その中のusageはこのnodeが関係するedgeである（renameが宣言と使用の両方を
// 必要とするのと同じ参照の形）。
func hiddenEdgesFor(index sourceindex.Index, node sourceindex.Subject) []sourceindex.Reference {
	var definition *sourceindex.Reference
	refs := index.ReferencesFor(node)
	for i, ref := range refs {
		if ref.Role == sourceindex.RoleDefinition {
			definition = &refs[i]
			break
		}
	}
	if definition == nil {
		return nil
	}
	var out []sourceindex.Reference
	for _, ref := range index.References {
		if ref.Role != sourceindex.RoleUsage {
			continue
		}
		if ref.ArtifactPath != definition.ArtifactPath {
			continue
		}
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Range.Start.Offset < out[j].Range.Start.Offset
	})
	return out
}
