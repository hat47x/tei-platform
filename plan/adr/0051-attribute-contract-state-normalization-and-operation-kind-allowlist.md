# ADR-0051: 属性操作契約のfacet状態を「宣言の有無」に揃え、操作種別は閉集合で扱う

- 状態: 採用（オーナー承認・2026-12-12 改訂）。判断の正本は [#8132](https://github.com/hat47x/tei-platform/issues/8132)（[7642128401](https://github.com/hat47x/tei-platform/issues/8132#issuecomment-7642128401) と [7645391154](https://github.com/hat47x/tei-platform/issues/8132#issuecomment-7645391154)）。当初の提案のうち §2.3・§2.4 の追加欄は**却下**し、改名と `state` の除去で解く。
- 判断主体: TEI Owner。開発エージェントは起草と実装を行い、意味の採否を決めない。
- 実施の親Issue: [#8132](https://github.com/hat47x/tei-platform/issues/8132)（導出・更新時ポリシーの宣言先）、[#8165](https://github.com/hat47x/tei-platform/issues/8165)（独立レビューのB1/B2/Q1）。
- 実装: [#8534](https://github.com/hat47x/tei-platform/issues/8534)（PR1。語彙と本ADRの改訂）。
- 関連: [属性操作契約の設計](../design/ATTRIBUTE_OPERATION_CONTRACT_2026-12.md)、[ADR-0020](0020-capability-business-outcome-boundary.md)（業務結果と実行エラーの分離）、[ADR-0022](0022-ai-proposal-canonical-acceptance-boundary.md)、[設定の表との語彙分離](../design/SETTINGS_TABLE_AND_OPERATION_DELEGATION_2026-12.md)、[閉包試験](../../internal/semantic/derivation_and_update_policy_absence_test.go)。

## 1. 背景

属性操作契約（`tei.operations.attribute-contract/v0`）は、各属性のfacetに `state`（`declared`／`explicit-empty`／`not-declared`）を持つ。独立レビュー（[#8165 B1/B2](https://github.com/hat47x/tei-platform/issues/8165#issuecomment-7563012810)、再レビュー [#7586017213](https://github.com/hat47x/tei-platform/issues/8165#issuecomment-7586017213)）で、`state` の意味がfacetごとに揺れていることが指摘された。

実測（base `71f935d2da`、実装側の一時診断で確認）:

| facet | 実際の挙動 | 問題 |
| --- | --- | --- |
| `requiredFacet` | 根拠0件でも `state="declared"`、`required=false`、`reasonCode="no-requirement-declaration"` | 「宣言の有無」を表す `state` に、導出判断の結果が混在する |
| `editableFacet` | read・scope未導出でも `state="declared"`（理由コードで区別） | 同じ混在。未知kindでは `editable=true` になる（fail-open） |
| `relatedUpdatesFacet` | 関係が1つでも on-delete を宣言すれば `state="declared"`。別の関係が on-delete なしでも facet全体は declared のまま | facetの `state` だけを読むと「更新時ポリシーまで宣言済み」と誤読する。名前も宣言内容（削除時の振る舞い）より広い |

B1（関連更新）は削除policy（`OnDelete`）と更新時ポリシー（宣言なし）が同じfacetに混在している。B2（required/editable）は「宣言の有無」と「導出判断の結果」が同じ `state` に載っている。Q1（操作種別）は未知kindに対して編集可を既定値としている（fail-open）。

現行のv0契約は既にmainへ統合されており、この改訂は**body JSONを変える**（`relatedUpdates` → `onDelete`、`required`／`editable` から `state` を除く）。Workspaceの宣言は変えないので、既存Workspaceはそのまま `tei validate` と各導出を通る。

## 2. 決定

### 2.1 状態の三つの語は変えない

`declared`／`explicit-empty`／`not-declared` の意味は維持する。`not-declared` は「宣言が無い」であり、「禁止」「該当なし」ではない（設計§3）。ただし、この三状態を**持つfacetを限定する**（§2.2・§2.4）。

### 2.2 `state` を持つfacetを「宣言を読むfacet」に揃える

| facet | `state` の意味 | 備考 |
| --- | --- | --- |
| `initialValue` | 宣言の有無（`Attribute.Value` の三状態をそのまま写す） | 現状どおり |
| `derivation` | 宣言の有無（現行は常に `not-declared`） | 現状どおり |
| `selectionRange` | 宣言の有無（値集合または max-length のいずれかが宣言されていれば declared） | 現状どおり |
| `checks` | 宣言の有無（操作の前提規則が属性を名指すか） | 現状どおり |
| `onDelete`（旧 `relatedUpdates`） | **削除policyの宣言の有無**（関係が1つでも on-delete を宣言していれば declared）。更新時ポリシーは含まない | 改名で意味が名前に一致する |
| `required`・`editable` | **`state` を持たない**。答えは bool、出所・拒否の理由は `sources`／`reasonCodes` が述べる | §2.4 |

### 2.3 更新時ポリシー: facetの名前を直し、追加欄を作らない（B1）

`relatedUpdates` facet を **`onDelete`** に改名する。中身（属性を source key に使う関係の on-delete 状態）は変えない。`relatedUpdates` の名前は**操作レベル**の `relatedUpdateEffects` に当てる（EffectRuleの宣言。実装済み）。

`updatePolicyState`・`updatePolicyReasonCodes` のような「常に同じ値を返す状態の欄」は**足さない**（却下）。属性ごとの更新時ポリシーは現行の語彙で宣言できないため、宣言が足されるまでこの契約はその不存在を述べない（`onDelete` から読み替えない）。

### 2.4 宣言の有無: `required`／`editable` から `state` を外す（B2）

`required`・`editable` の `state` を**削除**する。`declarationState` のような独立欄は足さない（却下）。拒否の理由は `reasonCodes`（および `required` の `sources`／`reasonCode`）が持つ。Consumerは bool とコードで分岐し、散文 `reason` で分岐しない。

### 2.5 操作種別は閉集合で扱い、未知は許可と読まない（Q1）

- 既知の種別: `list`・`read`・`create`・`update`・`save_collection`・`command`（surface が発行する集合）。`retire` はgapの種別であって操作ではない。
- 種別ごとの**書込み根拠**を明示する: `list`／`read` は保存不可（識別キーは入力であり編集ではない）。`create` は操作の入力集合。`update` は導出済み scope（キーは書かない）。`save_collection` はヘッダの入力が業務キーと明細集合だけなのでヘッダ属性を書かない。
- 未知の種別は `editable=false`、理由コード **`unsupported-operation-kind`**（閉集合15→16）。
- `tei validate` でも種別を閉じた集合として検査する（`UNKNOWN_OPERATION_KIND`）。検査は許可の側へ倒さない。
- 未知の理由コードの扱いはN1: Consumerは**表示にだけ使い**、分岐には使わない（JSONの値を書き換えない）。

### 2.6 閉包試験を意図的に落とす手順

語彙（理由コード・モデル欄）を追加する変更は、既存の閉包試験（`internal/semantic/derivation_and_update_policy_absence_test.go`）を**意図的に失敗させる**:

1. モデル欄を足す変更が `semantic.Attribute`／`Relation`／`EffectRule` の欄数の期待を崩すことを試験で確認する（意図した変更である証拠）。
2. 同じ変更で、閉包試験・理由コード集合の独立Expected・設計§3／§8.2・`AuthorityLimits`・Consumerの独立Expected（混合関係・根拠0件・read・scope未導出・未知kind・save_collection・list・未知コードの表示）を更新する。
3. mainに赤い試験を残さない。1と2は同じPRで行う。

## 3. 影響

- **互換性**: 属性契約JSONの欄名と `state` が変わる（`schemaVersion` は `attribute-contract/v0` のまま、値の語彙の改訂として扱う）。同じWorldから導出するCLI・API・対話・Studioの各投影は同じ変更で追随する。Workspaceの宣言は変えないので、既存Workspaceはそのまま通る。
- **理由コード集合**: 15→16（`unsupported-operation-kind` を追加）。正本は Go の 1 表（コード・意味・群）にし、設計§3.1はその表を指す1行に置き換える。集合を文書と実装で比較する試験は消す（N1）。
- **Consumer**: `relatedUpdates` を読む箇所（Studio表示計画・Go Form・API拡張 `x-tei-related-updates` → `x-tei-on-delete`・対話スロット）を `onDelete` に対応させる。`required`／`editable` の `state` を読むConsumerは、bool とコードに切り替える。
- **試験**: 種別ごとの書込み根拠（list/read・create・update・save_collection・未知kind）、`state` 除去、改名、追加欄を持たないことを独立Expectedで固定する。追加欄の試験は**消す**。
- **主張しないこと**: 実行権限・DB強制・意味の受理はこのADRの主張ではない（`AuthorityLimits` を維持）。物理DDLへの運搬は対象外（[#1129](https://github.com/hat47x/tei-platform/issues/1129)）。`save_collection` のヘッダ属性編集の意味は、現行の入力（キー＋明細集合）から決まる範囲に限られる。

## 4. 反証条件

- 未知kindが本番経路で実際に発生する実測がある場合は、閉集合の見直しを検討する。
- 混合関係で facet の `onDelete` が declared のまま運ぶ運用が誤読を招く実測がある場合は、関係ごとの状態だけで足りるかを再検討する。
- 改名・`state` 除去で旧形式のConsumerが壊れる実測がある場合は、版付き移行を再検討する。
- `save_collection` のヘッダ属性書込みについて、現行の入力以外の根拠が必要になる実測がある場合は `save_collection` の受入を別に定める。

## 5. 実装の分割と順

1. **PR1（[#8534](https://github.com/hat47x/tei-platform/issues/8534)）**: 語彙（`onDelete` 改名、`required`／`editable` の `state` 除去、理由コードの1表、`unsupported-operation-kind`、validateの閉集合検査）と本ADRの改訂。
2. **PR2**: `Value` の妥当性検査を `tei validate` で一回だけ行う。
3. **PR3**: Studio の初期値の表示（宣言なし・明示空・適用対象外の区別）。
4. **PR4**: 文書の追随。
5. **PR5 → PR6**: Rule Attachment の設計と、導出の初回（[#8132](https://github.com/hat47x/tei-platform/issues/8132) の判断のとおり）。PR5が入るまで属性の操作契約は `not-declared` と理由コードを運び続ける。

PR1〜PR4は互いに独立なので並べて進めてよい。PR5とPR6はこの順で進める。

## 6. 未決

- `Value` の意味型・有効値域の検査（PR2）。
- Studio の初期値表示の三状態（PR3）。
- 理由コードの**改名**（既存コードの互換性に影響するため、本ADRでは追加のみ）。
