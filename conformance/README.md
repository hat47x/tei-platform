# 適合試験キットのケース

このディレクトリは、**生成器の提供者が共通に使う適合試験（conformance）のケース**を置きます。
1つの部品につき `conformance/<部品>/cases/<番号-名前>/` を持ちます。部品は Go の Target（`validationgen`）、C の Target（`cemit`）、そして**顧客が所有する別moduleの生成器**（`customer-generator`）の三つです。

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
| `001-positive-decimal` | 正値規則の生成が決定的で、診断を出さず、ケース入力を変えない。**生成したCをハーネスと一緒にコンパイルして実行し**、6行の読み（値4・0・-1・2.5・null・未取得）への三値の答えを期待と照合する |
| `002-refused-operator-rule` | この適応器の契約外の規則種別を、期待した診断で拒否する（成功しない） |
| `003-non-negative` | 非負規則（0は成立）を実実行で判定する。0=satisfied・4=satisfied・-1=not-satisfied・2.5=satisfied・null/未取得=undecided の6行を期待と照合 |
| `004-within` | 範囲規則（low≦値≦high）を実実行で判定する。low境界・high境界・上限外・下限外・高値null(absent as zero)・高値未取得・値null の8行を期待と照合 |
| `005-required-if` | 条件付き必須を実実行で判定する。トリガーが値を持つときだけ規則が語り、必須属性が無値ならnot-satisfied、トリガーがnullならsatisfied、トリガー未取得で必須属性が無値ならundecided の7行を期待と照合 |
| `006-not-after` | 2つの日付を実実行で判定する。開始<終了と同日はsatisfied、開始>終了はnot-satisfied、終了がnullなら（if-present）satisfied、開始がnullならundecided、開始未取得+終了nullはsatisfied、終了未取得はundecided の8行を期待と照合 |

`conformance/customer-generator/cases/` の2ケース（顧客が所有する別moduleの生成器を、キットが**import せずプロセスとして駆動**する）:

| ケース | 何を確かめるか |
| --- | --- |
| `001-line-amount` | 顧客の生成器が設計文書から決定的にファイルを書き、診断を出さず、ケース入力を変えない（出力はケースの期待と一致） |
| `002-refused-design-schema` | 契約外の設計文書を、期待した診断で拒否する（成功しない） |

顧客生成器の契約は、そのmoduleが同梱する `generator.json`（`tei.codegen.generator-manifest/draft.1`）が名指す ID と、`tei.codegen.generator-process/draft.1` の呼出し（`-design` と `-output` を受け取り、receipt を標準出力へ出す）です。適応器は設計のコピーを渡すので、生成器が入力のコピーを書き換えてもケースのファイルには届きません。receiptが名指さないファイルを出力ディレクトリに置いた生成器は、適応器が失敗として名指します。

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
- `internal/codegen/conformance/cemitadapter/adapter_test.go` が `conformance/cemit/cases` を読み、同じキットを C の Target に実行する。C の実行検査は、生成した `.c` と適応器のハーネスをそのマシンの C コンパイラでビルドし、行ごとの読（present／null／未取得）に対する三値の答えを実実行から取る。**この適応器が下げる規則（正値・非負・within・required-if・not-after）を走らせ**、同じ値0が「正値では不成立・非負では成立」になること、withinが2属性（値と高値）と定数下限を読み高値nullを`absent as zero`として扱うこと、required-ifがpresence readerで2属性を読み**トリガー未取得はundecided**になること、not-afterが**date readerで2つの日付**を比較し開始>終了はnot-satisfied・終了nullは（if-present）satisfied・開始nullはundecidedになることを含めて照合する。契約外の種別やコンパイラの無いマシンは行ごとの理由付き `not-run` にして偽の合格を出さない。
- `internal/codegen/conformance/procgenerator/adapter_test.go` が `conformance/customer-generator/cases` を読み、**repository のmoduleではない**顧客生成器をビルドしてキットで判定する。顧客生成器のmoduleは一時ディレクトリに作られ、その依存に `tei` を含まないことを試験が確かめる。プロセス契約は実行検査のハーネスを定めていないため、実行検査を宣言したケースは `not-run` と理由を返す。
- 説明の正本は [生成器の適合試験キットの設計](../plan/design/GENERATOR_CONFORMANCE_KIT_2026-12.md) と
  [実装状況](../docs/status.md) の「生成器の適合試験キット」の行。ここには役割と構成だけを置き、設計の説明を複製しない。

## ケースを足すとき

1. `conformance/<部品>/cases/<3桁の番号>-<短い名前>/` を作る。
2. `case.json`・`design.json`・`diagnostics.jsonl`・`examples.json`・`expected/` を、**実装を動かす前に**決める
   （実装の出力をコピーした期待値は、適合試験の意味を失う）。
3. 設計文書と [実装状況](../docs/status.md) のケース数を更新する（数の食い違いは試験で検出できない）。

置き場所全体の規則は [CONTRIBUTING.md](../CONTRIBUTING.md) と [作業ガイドの配置表](../docs/agent-development-guide.md) を参照してください。
