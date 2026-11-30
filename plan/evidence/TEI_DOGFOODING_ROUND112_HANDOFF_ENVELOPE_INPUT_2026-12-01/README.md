# `knowledge-review-handoff` の stdout を `knowledge-review-disclose` がそのまま読めるようになった（2026-12-01、第112ラウンド）

- 解消: [#6392](https://github.com/hat47x/tei-platform/issues/6392) を**実装して解消**（同ラウンドで起票）
- 前段: [第111ラウンド](../TEI_DOGFOODING_ROUND111_OPERATOR_PRESENCE_CELL_2026-12-01/README.md)
- 状態: **producer の envelope と consumer の入力形状が一致した。**

## 1. 目的

未使用の面 `knowledge-qualify` / `knowledge-review-*` を使い、**適用条件の確認から開示までのCLI経路**を検証した。`knowledge-review-handoff` の出力を保存して `knowledge-review-disclose` へ渡す、という中心的な経路で欠陥を見つけた。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `76734652f`（`origin/main`） |
| CLI実行物（修正前） | `sha256:41444f5a98275c3583be050bb714e7c45df8500855bda5ac46e5c9ee6b6d8d08` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 再現

```text
$ tei knowledge-review-handoff ... > handoff.json
# ok:true, mode:handoff, result:{...}

$ tei knowledge-review-disclose ... -review-handoff handoff.json
INVALID_ARGUMENT: -review-handoff is not the expected JSON document:
json: unknown field "schemaVersion"
```

**producer は envelope を出し、consumer は inner `BuilderReviewHandoff` だけを strict decode していた。** 既存テストは `json.Marshal(handoff)` した inner JSON を渡すため、実CLIの組合せを捕捉できていなかった。

## 4. 修正

`decodeBuilderReviewHandoffFile` を足し、次の2形を受理する:

1. 従来の bare `BuilderReviewHandoff`（後方互換）
2. 成功した `knowledge-review-handoff` envelope:
   - `schemaVersion == tei.cli.knowledge-review-handoff/v0`
   - `ok == true`
   - `mode == handoff`
   - `error` が無い
   - `result` が存在し、strict に `BuilderReviewHandoff` へ decode できる

** envelope のメタデータは authority にならない。** inner handoff は従来どおり `BuildBuilderReviewDisclosure` が subject・fingerprint・status を検証する。

strict decoder は bytes ベースの共通関数に切り出し、**未知欄・trailing JSON の拒否を弱めていない。**

## 5. 実測

| ケース | 結果 |
| --- | --- |
| bare handoff | 従来どおり成功 |
| **handoff コマンドの raw stdout をそのまま disclose へ** | **成功** |
| wrong schema / failed envelope / wrong mode | `INVALID_ARGUMENT` |
| missing/null result / error present | `INVALID_ARGUMENT` |
| envelope の未知欄 / inner の未知欄 / trailing JSON | `INVALID_ARGUMENT` |

## 6. 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | envelope 分岐を無効化し、常に bare として読む | **FAIL** `unknown field "schemaVersion"` |
| M2 | `ok == true` と `error == nil` の検査を無効化 | **FAIL** failed envelope / error present を受理 |

**M1 は最初 `enveloped` が未使用になって build failed にした。** 壊れた変異は証拠にならないため、`enveloped || !enveloped` として常に bare 経路へ落ちる**動く変異**に作り直した。

## 7. 委任

- **Step 3.7 Flash** に `knowledge-qualify` の形状・診断・最小fixtureを調査させ、実装とテストの所在を確認した。
- **Step 5 Preview** に envelope 受理案の独立レビューを依頼。**「producer の envelope を受理する方向が正しい」「metadata は authority ではない」「raw stdout を渡す回帰テストが必要」** などの指摘を得て、テストとhelp/docsに反映した。

## 8. 回帰確認

| 対象 | 結果 |
| --- | --- |
| `go build ./...` / `go vet ./cmd/tei ./internal/knowledgecontext` | clean |
| `./internal/knowledgecontext` | ok |
| `./cmd/tei`（full） | ok（254.644秒） |
| CI gate（`--fast`） | 6ステージ PASS |

## 9. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- `knowledge-review-disclose` の実知識本文の意味的妥当性（この回は入力形状の組合せが対象）。

## 10. 位置付け

**「コマンド単体ではなく、コマンドの出力を次のコマンドへ渡す経路」を測った回**である。既存テストは inner 型を直接 marshal していたため、**producer の実際の stdout を consumer が読めない**という欠陥を見落としていた。**CLIの組合せ試験をraw stdoutで行う**ことが、この種の欠陥を防ぐ。
