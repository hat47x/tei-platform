# ADR-0051: 属性操作契約のfacet状態を「宣言の有無」と「導出判断」に分け、操作種別は閉集合で扱う

- 状態: 提案中（2026-12-10ドラフト）。Owner承認待ち。実装は承認後に別Issueで行う。
- 判断主体: TEI Ownerの契約設計方針に基づく判断案。開発エージェントが起草し、Owner承認前に実装・merge・closeは行わない。
- 実施の親Issue: [#8132](https://github.com/hat47x/tei-platform/issues/8132)（導出・更新時ポリシーの宣言先）、[#8165](https://github.com/hat47x/tei-platform/issues/8165)（独立レビューのB1/B2/Q1）。
- 関連: [属性操作契約の設計](../design/ATTRIBUTE_OPERATION_CONTRACT_2026-12.md)、[ADR-0020](0020-capability-business-outcome-boundary.md)（業務結果と実行エラーの分離）、[ADR-0022](0022-ai-proposal-canonical-acceptance-boundary.md)、[設定の表との語彙分離](../design/SETTINGS_TABLE_AND_OPERATION_DELEGATION_2026-12.md)、[閉包試験](../../internal/semantic/derivation_and_update_policy_absence_test.go)。

## 1. 背景

属性操作契約（`tei.operations.attribute-contract/v0`）は、各属性のfacetに `state`（`declared`／`explicit-empty`／`not-declared`）を持つ。独立レビュー（[#8165 B1/B2](https://github.com/hat47x/tei-platform/issues/8165#issuecomment-7563012810)、再レビュー [#7586017213](https://github.com/hat47x/tei-platform/issues/8165#issuecomment-7586017213)）で、`state` の意味がfacetごとに揺れていることが指摘された。

実測（base `71f935d2da`、実装側の一時診断で確認）:

| facet | 実際の挙動 | 問題 |
| --- | --- | --- |
| `requiredFacet` | 根拠0件でも `state="declared"`、`required=false`、`reasonCode="no-requirement-declaration"` | 「宣言の有無」という `state` の説明と、導出判断の結果が混在する |
| `editableFacet` | read・scope未導出でも `state="declared"`（理由コードで区別） | 同上。未知kindでは `editable=true` になる（fail-open） |
| `relatedUpdatesFacet` | 関係が1つでも on-delete を宣言すれば `state="declared"`。別の関係が on-delete なしでも facet全体は declared のまま | facetの `state` だけを読むと「更新時ポリシーまで宣言済み」と誤読する |

B1（関連更新）は削除policy（`OnDelete`）と更新時ポリシー（宣言なし）が同じfacetに混在している。B2（required/editable）は「宣言の有無」と「導出判断の結果」が同じ `state` に載っている。Q1（操作種別）は未知kindに対して編集可を既定値としている（fail-open）。

現行のv0契約は既にmainへ統合されており、**既存の `state` の意味を反転すると全Consumerが壊れる**。

## 2. 決定（提案）

### 2.1 既存の `state` は反転しない

`declared`／`explicit-empty`／`not-declared` の三状態の意味は現状のまま維持する。`not-declared` は「宣言が無い」であり、「禁止」「該当なし」ではない（設計§3.1）。

### 2.2 facetごとの `state` の意味を設計に規範化する

| facet | `state` の意味 | 備考 |
| --- | --- | --- |
| `initialValue` | 宣言の有無（`Attribute.Value` の三状態をそのまま写す） | 現状どおり |
| `derivation` | 宣言の有無（現行は常に `not-declared`） | 現状どおり |
| `required` | **導出判断の結果**（requiredの真偽とは独立）。宣言の有無は `sources` で表す | 現状の挙動を明文化 |
| `editable` | **導出判断の結果**（この操作が保存値を書けるか）。宣言の有無は `reasons`/`reasonCodes` で表す | 現状の挙動を明文化 |
| `selectionRange` | 宣言の有無（値集合またはmax-lengthのいずれかが宣言されていれば declared） | 現状どおり |
| `checks` | 宣言の有無（操作の前提規則が属性を名指すか） | 現状どおり |
| `relatedUpdates` | **削除policyの宣言の有無**（関係が1つでも on-delete を宣言していれば declared）。更新時ポリシーは含まない | 現状の挙動を明文化（B1の曖昧さを設計側で解消） |

### 2.3 更新時ポリシーの不存在を独立に読める欄を追加する（B1）

facetに次の欄を追加する（v0互換。既存欄のJSONは変えない）:

- `updatePolicyState`: `"not-declared"`（将来 `"declared"` へ拡張）。属性レベルの更新時ポリシーは現行の語彙では宣言できないため、初期値は常に `"not-declared"`。
- `updatePolicyReasonCodes`: `["no-update-policy-declaration"]`。
- 個別関係の `relations[].onDeleteState` は現状どおり保持する（混合関係では declared と not-declared が同居する）。

これにより、facetの `state`（削除policy）と `updatePolicyState`（更新policy）が別に読める。既存の `state` を消費するConsumerは壊れない。

### 2.4 宣言の有無を独立に示す欄を追加する（B2）

`requiredFacet`・`editableFacet` に `declarationState` を追加する:

- `required`: 常に `"declared"`（`Attribute.Required` の宣言そのものは必ず在る）。
- `editable`: `"declared"`（宣言は無いが、導出規則が操作種別から決定する）。将来、属性が編集可否を直接宣言する語彙が採用されたら `"declared"` に加えて計算元を示す。

facetごとの `state` の意味（§2.2の表）と `declarationState` の両方を設計に記載し、Consumerがどちらを読むべきかを明示する。

### 2.5 操作種別は閉集合で扱う（Q1）

`editableFacet` は既知の操作種別のみを扱う:

- 既知種別: `list`・`read`・`create`・`update`・`save_collection`（surface が発行する集合と同じ）。
- 未知の種別は `editable=false`、理由コード `unknown-operation-kind`（理由コード集合に追加）。
- `retire` と `command` は契約を作らないため facet も存在しない（現状どおり）。
- `save_collection` のヘッダ属性編集の意味は、別受入で確認してから確定する（現在は `editable=true` のまま。NEEDS-EVIDENCE）。

### 2.6 閉包試験を意図的に落とす手順

語彙（理由コード・モデル欄）を追加する変更は、既存の閉包試験（`internal/semantic/derivation_and_update_policy_absence_test.go`）を**意図的に失敗させる**:

1. モデル欄を足す変更が `semantic.Attribute`／`Relation`／`EffectRule` の欄数の期待を崩すことを試験で確認する（意図した変更である証拠）。
2. 同じ変更で、閉包試験・理由コード集合の独立Expected・設計§3.1／§8.2・`AuthorityLimits`・Consumerの独立Expected（混合関係・根拠0件・read・scope未導出・未知kind・save_collection）を更新する。
3. mainに赤い試験を残さない。1と2は同じPRで行う。

## 3. 影響

- **後方互換**: 既存のJSON欄は追加のみ。v0のschemaVersionは据え置き。
- **Consumer**: CLI（`operation-form`/`operation-contract`/`operation-api`）・Studioホスト・描画計画・対話チャネルは、追加欄を読むかどうかを各自決める。**既存欄の読み方は変わらない**。
- **試験**: 理由コード集合（15→16）、混合関係の対照、未知kind、根拠0件のrequired、read・scope未導出のeditable、の独立Expectedを追加する。
- **主張しないこと**: このADRは実行権限・DB強制・意味の受理を主張しない（既存の `AuthorityLimits` を維持）。物理DDLへの運搬は対象外（[#1129](https://github.com/hat47x/tei-platform/issues/1129)）。

## 4. 反証条件

- 混合関係で facet `state=declared` のまま運ぶ運用が、`updatePolicyState` を追加しても誤読を防げない実測がある場合は、facetを削除/更新に分ける更大きな変更を再検討する。
- 未知kindが本番経路で実際に発生する実測がある場合は、allowlistの集合を見直す。
- `declarationState` の追加で既存Consumerの互換が壊れた場合は、追加欄の設計を再検討する。

## 5. 実装の分割案（Owner承認後）

1. `updatePolicyState`・`declarationState` の追加と設計§2・§3.1の規範化（B1/B2）。
2. 操作種別のallowlistと `unknown-operation-kind`（Q1）。
3. Consumerの独立Expected追加（CLI・Studio・対話の混合関係・根拠0件・read・scope未導出・未知kind・save_collection対照）。

## 6. 未決

- `save_collection` のヘッダ属性編集の意味（NEEDS-EVIDENCE）。
- `declarationState` をrequired以外（editable等）に広げるかどうか（実装コストと利得の実測後）。
- 理由コードの改名（既存コードの互換性に影響するため、本ADRでは追加のみ）。
