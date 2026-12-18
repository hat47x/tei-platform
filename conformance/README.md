# 適合試験キットのケース

このディレクトリは、**生成器の提供者が共通に使う適合試験（conformance）のケース**を置きます。
1つの部品につき `conformance/<部品>/cases/<番号-名前>/` を持ちます。部品は Go の Target（`validationgen`）と C の Target（`cemit`）の二つです。

**このケースの PASS は「期待に一致した」ことだけを述べます。受理・適合の認定ではありません**（[実装状況](../docs/status.md)の該当行）。

## 何があるか

`conformance/validationgen/cases/` の3ケース:

| ケース | 何を確かめるか |
| --- | --- |
| `001-positive-decimal` | 正値規則の出力が期待の golden と一致する |
| `002-refused-nonpositive` | 非正値を拒否する（成功しない） |
| `003-refused-text-attribute` | 数値属性に text を与えると拒否する |

`conformance/cemit/cases/` の2ケース（C の Target）:

| ケース | 何を確かめるか |
| --- | --- |
| `001-positive-decimal` | 正値規則の生成が決定的で、診断を出さず、ケース入力を変えない |
| `002-refused-operator-rule` | この適応器の契約外の規則種別を、期待した診断で拒否する（成功しない） |

**`formatting` は Go の `gofmt` だけを見ます。** 出力に `.go` が1つも無いケースでは `not-applicable` と理由を返し、`pass` にはしません（C などの Target に、見ていない整形の合格証を出さない）。`.go` と他の拡張子が混在する場合は `.go` を検査し、見ていないファイル数を報告に書きます。

各ケースの構成:

| ファイル | 意味 | 置くケース |
| --- | --- | --- |
| `case.json` | ケースの宣言（部品・規則・入力の要約と、適用する検査） | 全ケース |
| `design.json` | ケースの設計（何を入力し何を期待するかの正本） | 全ケース |
| `diagnostics.jsonl` | 期待する診断（1行1件） | 全ケース |
| `examples.json` | 期待する実行例 | 全ケース |
| `expected/*.golden` | 生成物の期待（ファイル内容そのもの） | **出力を期待するケースだけ**（いまは validationgen の `001-positive-decimal`）。拒否ケースは出力が無いので `expected/` を持たない |

## 誰が読むか

- `internal/codegen/conformance/validationgenadapter/adapter_test.go` が `conformance/validationgen/cases` を読み、適合試験を実行する。
- `internal/codegen/conformance/cemitadapter/adapter_test.go` が `conformance/cemit/cases` を読み、同じキットを C の Target に実行する。C の実行検査は適応器に走査器（ハーネス）がまだ無いため `not-run` と理由を返す（偽の合格を出さない）。
- 説明の正本は [生成器の適合試験キットの設計](../plan/design/GENERATOR_CONFORMANCE_KIT_2026-12.md) と
  [実装状況](../docs/status.md) の「生成器の適合試験キット」の行。ここには役割と構成だけを置き、設計の説明を複製しない。

## ケースを足すとき

1. `conformance/<部品>/cases/<3桁の番号>-<短い名前>/` を作る。
2. `case.json`・`design.json`・`diagnostics.jsonl`・`examples.json`・`expected/` を、**実装を動かす前に**決める
   （実装の出力をコピーした期待値は、適合試験の意味を失う）。
3. 設計文書と [実装状況](../docs/status.md) のケース数を更新する（数の食い違いは試験で検出できない）。

置き場所全体の規則は [CONTRIBUTING.md](../CONTRIBUTING.md) と [作業ガイドの配置表](../docs/agent-development-guide.md) を参照してください。
