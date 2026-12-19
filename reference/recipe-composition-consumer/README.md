# recipe-composition-consumer

`tei recipes` の応答を、**Go の外から**読む独立した参照実装です。標準構成の状態投影（[設計](../../plan/design/STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md)）が、CLI の JSON 契約として実際に消費できるかを確かめます。

このディレクトリは**製品パッケージではありません**。ここでの PASS は、実DB・実Provider・実画面・Owner の意味受理の証明ではありません。

## なぜ置くか

`tei recipes` の契約は Go の試験（`internal/operations/recipe_test.go`・`cmd/tei/cli_recipes_test.go`）で固定してきました。しかしそれは「Go の内側で契約どおりに書けている」ことしか示しません。**契約が外から読めるか**は別の性質です。

既存の [`reference/tei-three-element-method`](../tei-three-element-method/README.md) と同じ形（実 Go CLI → 独立 Node Consumer、`node --test`）を採ります。新しい Runner や実行基盤は設けません。

## 何をするか

| ファイル | 役割 |
| --- | --- |
| `recipes.mjs` | `tei recipes` の封筒を読み、契約を独立に言い直して検査する投影。合わない応答は既定値で埋めずに拒否する。**報告が名乗る範囲（`application` と `summary.applications`）も投影し、範囲の欄を隠した応答は拒否する**（1 Application の絞った読みと Workspace 全体の読みを混同しないため） |
| `recipes.test.mjs` | 合成の封筒だけで、Consumer の受理・拒否を固定する（範囲の欄を含む） |
| `real-cli.test.mjs` | 実 Go CLI を起動して参照Workspaceを読み、同じ契約で読めることを確かめる |

`recipes.mjs` は**再導出しません**。CLI の答えの形を検査するだけで、あるべき答えを計算しません。二つ目の正本を作らないためです。

## Consumer が拒否するもの

契約を言い直すということは、**契約に無いものを拒否する**ということです。

| 拒否する応答 | 理由 |
| --- | --- |
| `compositions`・`unreached`・`proposals` のいずれかが欠落、`null`、または配列以外 | 現行の報告では、該当項目がない場合も `[]` を返す。情報の欠落を正常な0件と読み替えない |
| `authorityLimits` に `composition-status-is-not-execution-authority` が無い | `usable` を実行許可と読み違えさせないため |
| `usable` なのに `list` と `read` が揃っていない | `usable` の定義と矛盾する |
| `blocked` なのに操作を報告している | 同上 |
| `operations` と `operationIds` の件数が違う | 読者が `operation-contract` へ渡すのは ID であり、両者が同じ操作を指す必要がある |
| 未知の `state`・`via`・`reason`・`next.kind` | 閉じた語彙であることが契約の一部 |
| **`missing-semantics` / `unsupported-kind` に付いた `next`** | 規則が対象を決めていない理由に提案を付けるのは、投影が持たない主張 |
| **従える理由（`no-persistence` 等）に無い `next`** | 診断だけ返して次の一手を落とすのは、v3 が約束したことの取りこぼし |

## 実行

```sh
# 合成の封筒だけを使う契約試験
node --test reference/recipe-composition-consumer/recipes.test.mjs

# 実 CLI を使う試験（exact head の clean binary を渡す）
go build -o /tmp/tei-real-cli ./cmd/tei
TEI_CLI_BINARY=/tmp/tei-real-cli \
TEI_EXPECTED_HEAD="$(git rev-parse HEAD)" \
TEI_REFERENCE_WORKSPACE="$PWD/reference/workspace" \
  node --test reference/recipe-composition-consumer/real-cli.test.mjs
```

CI は [`.github/workflows/tei-recipes-real-cli-node-ci.yml`](../../.github/workflows/tei-recipes-real-cli-node-ci.yml) が、Go 側の契約試験と Node 側の契約試験を**同じ実行で**回します。`TEI_EXPECTED_HEAD` と `TEI_CLI_BINARY` を渡すので、古い binary では通りません。

## 実 CLI で確かめていること

期待値は**参照Workspaceの宣言から**書いており、実行出力から逆算していません。

| 期待 | 由来 |
| --- | --- |
| `sales.order` が `usable` で `list,read,create,update` | browse/record の宣言と persistence mapping |
| `sales.order` の宣言が `recent_orders=data`・`order_record=data` | browse/record は Data を直接名指す |
| `sales.order_line` の宣言が 2 件とも `relation` 経由 | header-detail は Relation の target を名指す |
| `submit_order` が `capability-without-effect` | Capability が効果を宣言していない |
| `customer_reference` が `no-persistence`、提案は `persistence`/`customer.customer` | 宣言が名指した Data に mapping が無い |
| `repair_intake` は composition 0 件でも `next.where = master_data` | `master_data` が既に customer を名乗る |
| 未知の Application は空の投影 | 絞るだけで広げない |
| 2 回の実行が同じバイト | 決定性 |
| **Workspace の木の digest が実行前後で不変** | 読み取り専用であること |
| **提案どおりに宣言を一つ書くと composition が 1 件増える** | 提案のループが閉じること（複製上で実行し、複製を消す） |

## この参照が示さないこと

- **実行できること。** `usable` は「`list` と `read` が導出された」以上の意味を持ちません。
- **実DB・実Provider・実画面。** ここは CLI の JSON を読むだけで、Wails/WebView2 も DB も通りません。
- **Owner の意味受理。**
- **Studio の実 Consumer 接続。** これは Studio の代わりではなく、Studio が読む前に契約が外から読めることを確かめる参照です。
- **提案の適用。** 試験は複製の上で手で一つ書くだけで、自動適用の機能はありません（#5862）。
