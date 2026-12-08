# review-plan の照合値と unresolved が、モデルの validate 失敗を映さない（2026-12-02、第132ラウンド）

- 起票: [#6713](https://github.com/hat47x/tei-platform/issues/6713)
- 前段: [第131ラウンド](../TEI_DOGFOODING_ROUND131_REVIEW_PLAN_FAIL_OPEN_2026-12-02/README.md)
- 状態: **照合値ピンは動く（不一致を返す）が、モデルの破損を内容に含まない。**

## 1. 目的

前ラウンドの NOT RUN だった **`-expected-review-plan-fingerprint` の照合**を検証した。あわせて「照合値は何を証明するか」を測った。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `0339df8c5`（`origin/main`） |
| CLI実行物 | `sha256:7ed1c16d7be2ae970473892046cb51c122745df54e654fac0edda8877445dba8` |
| Workspace | `reference/workspace` の複製 |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 先に確認した「成立していた」こと

### 照合値ピンは両方向に動く

| ケース | 結果 |
| --- | --- |
| 一致するピン | exit 0・計画を返す |
| `sha256:00`（不一致） | exit 1・`Builder Review Plan fingerprint mismatch: expected=sha256:00 current=sha256:36d7178b...` |

**expected と current の両方を名指しする。** 形式としては正しい。

## 4. 見つけた欠陥

### モデルを壊しても、計画の照合値が動かない

`semantic/sales/order.tei` から attribute を1行削ると、**`tei validate` は5件の error を出す**（`UNKNOWN_QUERY_RESULT_ATTRIBUTE`・`UNKNOWN_PERSISTENCE_ATTRIBUTE` など）。その状態で review-plan を打つと:

```text
before (healthy):  fp=sha256:36d7178b0bf180e84140f7f52d5ef0475f1a2824eaeab3a5250b619a2f46b440
                   unresolved=null
after  (5 errors): fp=sha256:36d7178b0bf180e84140f7f52d5ef0475f1a2824eaeab3a5250b619a2f46b440
                   unresolved=null
                   recommendedSections=[source, definition, data-design, dependencies]
```

**同じ照合値・`unresolved` は null・同じ区画。**

### 一方、Data ごと消すと検出される

`data Order` 宣言そのものを消すと:

```text
ok=true  unresolved=["semantic-element-not-found-in-derived-index", "source-reference-unavailable"]
         seq=8  fp=sha256:78e97cc4...
```

**「subject が無い」は検出される。「subject はあるが中身が壊れている」は検出されない。** ここが欠陥の境界である。

## 5. 原因（コードから）

`internal/knowledgecontext/builder_review.go:33` の `BuildBuilderReviewPlan` は `Context` から次だけを読む:

- `availableDisclosureSections(ctx)`（区画の有無）
- `ctx.DataDesign` の候補の有無（`reviewSequence` の1段を足すか）
- `ctx.Unresolved`（そのまま `unresolved` へ）
- `ctx.Subject`

**`Context` に validation 結果が入っていない。** `knowledge-context` の出力にも `validation` に相当する欄が無い。したがって **plan は「モデルが validate を通るか」を原理的に知り得ない。**

なお `stopRules` は `refresh-review-plan-before-reusing-cached-routing` を持ち、**計画を再利用する前に更新せよと自ら言っている。** ただし更新しても validate の失敗は計画に載らないので、更新では直らない。

## 6. 影響

1. **照合値ピンが freshness の証明にならない。** `-expected-review-plan-fingerprint` を通した呼び手は「計画が古くない」と受け取るが、**モデルの破損はその照合値に現れない。**
2. **`unresolved: null` を「未解決が無い」と読むと誤る。** 実際には5件の error がある。
3. **`stopRules` の `stop-when-required-evidence-or-authority-is-unresolved` は発火しない。** `unresolved` が空だから。

## 7. 起票

[#6713](https://github.com/hat47x/tei-platform/issues/6713) に、実測・原因・提案（`knowledge-context` に validation 要約を載せて `unresolved` へ畳む／照合値に World と Source Index の fingerprint を含める）・覆す条件を書いた。

## 8. NOT RUN

- 修正と正負試験（本ラウンドは起票のみ）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 9. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 10. 位置付け

**前ラウンドの NOT RUN を埋めたら、その先に欠陥が出た回**である。「照合値が両方向に動く」ことは確認できたが、**「照合値が何を証明するか」は別の問いだった。** 形式が正しいことと、内容が意図を満たすことは違う。

**前ラウンドで「ok:true は成功とは限らない」を学んだ直後に、「照合値が一致することは新鮮とは限らない」を学んだ。** 同じ形の誤りである。
