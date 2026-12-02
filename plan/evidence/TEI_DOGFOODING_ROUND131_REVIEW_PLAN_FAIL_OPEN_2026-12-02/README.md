# knowledge-review-plan は、見つからないsubjectでも計画を返し、その欠落を明示する（2026-12-02、第131ラウンド）

- 判定: **欠陥は見つからなかった。** 存在しないsubjectにも ok:true を返すが、それは**欠落を名指しで明示する設計**だった
- 前段: [第130ラウンド](../TEI_DOGFOODING_ROUND130_PLUGIN_INVENTORY_STATES_2026-12-02/README.md)
- 状態: **12の停止規則と11段の確認手順を伴い、見つからないsubjectでは `unresolved` を名指しする。**

## 1. 目的

未使用の面 `knowledge-review-plan` を使い、**計画コマンドが何を拒否し、何を通すか**を検証した。「計画を作る」段階は、まだ何も変更しないので、**存在しない対象でも計画は立てられなければならない**という仮説を立てた。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `5c7f7a868`（`origin/main`） |
| CLI実行物 | `sha256:1909c6e989eed000e10901bdd8c588bb296d5a0155f59e467cca34f7c3fe2d86` |
| Workspace | `reference/workspace` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測

### 引数の拒否は名指し

| 入力 | exit | message |
| --- | --- | --- |
| 引数なし | 2 | `knowledge-review-plan requires -workspace and does not accept -world` |
| `-workspace` のみ | 2 | `knowledge-review-plan requires -subject-kind and -subject-id` |
| `-world` を渡す | 2 | `knowledge-review-plan does not accept -world` |

**「何を要求するか」と「何を受けけないか」を同じ文で言う。**

### 存在しないsubjectにも ok:true を返す — ただし欠落を明示する

| 入力 | ok | reviewSequence | unresolved |
| --- | --- | --- | --- |
| `-subject-kind frobnicate -subject-id sales.order` | **true** | 7段 | `["source-reference-unavailable"]` |
| `-subject-kind semantic-data -subject-id no.such.subject` | **true** | 7段 | `["semantic-element-not-found-in-derived-index", "source-reference-unavailable"]` |
| `-subject-kind semantic-data -subject-id sales.order`（実在） | true | **11段** | **null** |

**これは欠陥ではない。** 熟慮された設計である:

1. **計画は計画であり、変更ではない。** 存在しないsubjectでも計画は立てられる（対象が無いことを確かめるのも計画の一部）。
2. **`unresolved` が欠落を名指しする。** `semantic-element-not-found-in-derived-index` は「派生索引にその要素が無い」と明言する。**黙って空の計画を返していない。**
3. **`reviewSequence` が 11段 → 7段に短くなる。** 実在しないので確認できる段が減ったことが**長さで判る**。

### 12の停止規則

実在するsubjectの計画は12の `stopRules` を運ぶ:

```text
stop-when-required-evidence-or-authority-is-unresolved
do-not-treat-omitted-or-unavailable-knowledge-as-negative-evidence
do-not-promote-derived-candidate-or-guidance-to-accepted-meaning
do-not-copy-disclosed-knowledge-snapshot-into-proposal-meaning
do-not-treat-recommended-section-as-qualified-or-disclosed-knowledge
do-not-treat-context-unresolved-as-exhaustive-of-section-local-uncertainty
stop-semantic-use-when-selected-section-local-status-is-unresolved
do-not-infer-global-knowledge-absence-from-current-context-section-absence
do-not-treat-current-context-as-exhaustive-of-cross-view-constraints
stop-before-proposal-when-required-cross-view-conflict-evidence-is-unresolved
refresh-review-plan-before-reusing-cached-routing
stop-before-authoring-derived-data-design-candidate-while-business-evidence-or-first-class-authoring-contract-is-unresolved
```

**特に2番目 `do-not-treat-omitted-or-unavailable-knowledge-as-negative-evidence` が、上の「存在しないsubject」の扱いを正当化している。** 「無い」を「否定の証拠」にしない、と自分で規則に書いている。

### 11段の確認手順

```text
review-current-source-and-evidence
review-current-definition
review-data-design-and-its-review-protocol
review-data-design-candidates-by-stable-fingerprint-and-evidence-contract
review-dependencies-and-impact
review-cross-view-constraints-authority-and-known-conflicts
apply-required-knowledge-qualification-before-semantic-use
inspect-selected-section-local-resolution-and-evidence-status
inspect-unresolved-and-authority-limits
form-minimum-semantic-delta-proposal-without-inventing-missing-meaning
route-authoritative-change-through-shared-acceptance
```

**各段が「何を見るか」を名指しし、段10は `without-inventing-missing-meaning` を段名に含む。**

## 4. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- 12の停止規則が実際に発火する場面（`unresolved` を持つsubjectでの段0以降）。
- `-expected-review-plan-fingerprint` の照合（次ラウンドで扱える）。

## 5. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**（gpt-6.2-astra / gpt-6.2-sol）: 2タスク並列で依頼したが、usage limit で未取得。**委任結果は事実として使っていない。**

## 6. 位置付け

**「存在しない対象に ok:true を返すのは欠陥か」を実測した回**である。最初は欠陥と疑った。**実際は、`unresolved` で欠落を名指しし、段数を減らし、`do-not-treat-omitted-or-unavailable-knowledge-as-negative-evidence` という停止規則で裏付けられた、意図的な設計だった。**

**教訓は「ok:true は成功とは限らない。何を返しているかを読む」**である。`ok` だけを見て判定していたら、私は誤って起票していた。
