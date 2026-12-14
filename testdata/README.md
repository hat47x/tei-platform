# 試験入力と独立Expected

このディレクトリは、Go の試験が読む**入力（Workspace・Seed・観測断片）と、実装から独立に決めた期待値**をまとめた入口です。
`examples/` が「人が動かして確かめる例」なのに対し、ここは**試験が読む固定データ**で、製品の成果物ではありません。

- 期待値は**実装の出力を読み返して作らない**。契約（宣言した規則・制約・形）から手で導き、試験は結果と突き合わせる。
- 実PostgreSQLを要する入力は、DSN が無い環境では SKIP される。**SKIP を PASS として扱わない**（[ローカル実行手順](../docs/postgres-local-suites.md)）。

## 何があるか

| ディレクトリ | 何の入力か | 期待値の置き場所 | 実DB |
| --- | --- | --- | --- |
| `destination-order-change/` | 注文先の変更を前後で比べる Workspace（`*.tei`・`seed*.sql`） | 同ディレクトリの `expected-*.json` | 要（実DB試験10箇所） |
| `inspect-entry-parity/` | 入口の対応関係を検査する独立期待の候補 | `independent-expected.candidate.json` | 不要 |
| `model-test-cases/` | モデルの型・規則・宣言を並べた Workspace 群（`tei.workspace.yaml`・`*.tei`・`*.tei.md`） | Workspace 内の宣言 | 一部（実DB試験1箇所） |
| `okf-k1-v02/` | OKF の文書一式（`index.md`・`submit.md` 等） | **直下の** `okf-k1-v02.expected.json` と `okf-k1-reader.expected.json` | 不要 |
| `operations-manual/` | 運用マニュアルの文書（`*.ops.md`） | 手順書の宣言 | 不要 |
| `plugin-doc-reference/` | プラグイン文書の参照実装（`*.md`） | `independent-expected.candidate.json` | 不要 |
| `regulation-governance/` | 規程・統制の Seed と変更パケット | `README.md` 内の宣言と `decide` の表 | 一部（実DB試験1箇所） |
| `shop-catalog/` | 公開カタログの Seed（`seed*.sql`） | 同ディレクトリの `expected.json` | 要（実DB試験9箇所） |
| `stock-ledger/` | 在庫台帳の Seed（`seed.sql`） | 同ディレクトリの `expected.json` | 要（実DB試験4箇所） |
| `tei-md-graph/` | `.tei.md` のグラフ宣言と、意図的に壊した版（重複辺・逆向き辺 等） | 各文書の宣言と試験の独立期待 | 不要 |
| `tei-md-window/` | `.tei.md` の窓・派生ビューの宣言と、意図的にずらした版 | 各文書の宣言と試験の独立期待 | 不要 |
| `template-fill/` | テンプレート穴埋めの Workspace（`*.tei`・`*.xlsx`） | 宣言と試験の独立期待 | 不要 |
| `three-element/` | 三要素（Data・Rule・Action）のモデル | `expected.json` と各 `model.json` | 不要 |

6つのディレクトリ（`destination-order-change`・`plugin-doc-reference`・`regulation-governance`・
`stock-ledger`・`tei-md-graph`・`tei-md-window`）は、それぞれの `README.md` で入力を説明しています。

## 追加するとき

1. `testdata/<機能名>/` にまとめ、入力と期待値を**同じ場所**に置く（試験が両方を読む）。
2. 期待値は**実装を動かす前に**決める。実装の出力をコピーしない。
3. 実DBを要するものは、**DSN 無しで SKIP される経路**を必ず用意する（[ローカル実行手順](../docs/postgres-local-suites.md)）。
4. この表に1行足す（読む人が「何の入力か」を開かずに知れるようにする）。

置き場所全体の規則は [CONTRIBUTING.md](../CONTRIBUTING.md)、人が動かす例は [examples/README.md](../examples/README.md) を参照してください。
