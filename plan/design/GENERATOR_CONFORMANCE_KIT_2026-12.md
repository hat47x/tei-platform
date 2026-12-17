# 生成器の適合試験キット（#5776）の設計とケース配置

- **状態**: 実装中（2026-12-13）。Owner 判断（#5776 コメント 2026-12-12）に従い、ケースは `conformance/<部品>/cases/<番号-名前>/` に置き、最初は `validationgen` に適用する。入口は `go test` から呼べる package とし、CLI `tei conformance run` は第二の生成器を適用するときに足す。
- **正本**: 検査の意味はこの文書とコード（`internal/codegen/conformance`）が持つ。ケースの期待値は生成器から逆算せず、人が書いた `expected/` と `examples.json` が持つ。
- **非目標**: 新しい生成器エンジン、第二の意味正本、生成AIの自動選抜、Owner 受理・適合の代行はしない。ここでの PASS は「このケースの期待と一致した」ことだけを述べる。

## 1. ケースの置き方

```
conformance/<部品>/cases/<番号-名前>/
  case.json          # 対象生成器・適用する検査・期待の在処（schema: tei.codegen.conformance-case/draft.1）
  design.json        # 生成器が読む型付き入力（validationgen では semantic.Validation と属性型）
  diagnostics.jsonl  # 期待する診断（JSON Lines）。検査を拒否しない場合も置く（空ファイルは「診断なし」）
  expected/          # 人が固定した期待出力。各ファイルは生成パスに `.golden` を足した名前（例 `result.go.golden`）
  examples.json      # 実行検査の入力と期待（schema: tei.codegen.conformance-examples/draft.1）
```

- 番号は同一部品内で一意。名前は ASCII の短い識別子。
- `case.json` の `checks` は適用する検査を列挙する。`incremental` は生成器が増分機構を持つ場合だけ列挙する。持たない生成器では `incremental` を**列挙しない**（未実行ではなく `not-applicable` として理由を報告する）。
- `expected/` の更新は人が行う。キットは生成器の出力で `expected/` を上書きしない（生成器の変更を期待の変更として黙って吸収しない）。期待ファイルの名前に `.golden` を付けるのは、期待ツリーが Go module の内側にあり、`.go` のままだと `go build ./...` がそれをコンパイルしてしまうため。\n- `output` 検査を列挙しないケース（拒否ケース）は `expected/` を持たなくてよい。`output` を列挙するケースで `expected/` が無いのはエラーである。

## 2. 検査の意味

| 検査 | 意味 | 失敗の条件 |
| --- | --- | --- |
| `diagnostics` | 生成器が返した診断が `diagnostics.jsonl` と一致する（code・message） | 件数・順序・内容の不一致。拒否を返したのに診断が空、またはその逆 |
| `output` | 生成物のパス集合と各ファイルのバイトが `expected/` と一致する | 欠落・余剰パス・バイト差（差分を人が読める形で報告） |
| `execution` | 生成物をビルドして実行し、`examples.json` の各行の答えが期待と一致する | ビルド失敗。行の期待と実回答の不一致。出せなかった行は `not-run` として失敗 |
| `determinism` | 同じ `design.json` で二回生成し、ファイルのパス・バイトと診断（code・message）が一致する | 一回目と二回目の差。ファイルの列挙順は不問、診断の順序は比較する |
| `formatting` | 生成した `.go` が整形済みで、整形を二回かけても同じになる | `gofmt` 相当の整形でバイトが変わる。二回整形の不一致 |
| `incremental` | 生成器の増分実行が、全面生成と同じファイル集合・バイトを返す（生成器が増分機構を持つ場合だけ） | 全面生成との差。増分機構を持たない場合は `not-applicable`（失敗ではない） |
| `isolation` | 最初の生成前と全 Adapter 呼出しの終了後で、`case.json`・指定の design・examples・diagnostics ファイルと expected ツリー内のファイルのパス・内容を比較する。`checks` 内の記載位置には依存しない | 観測対象ファイルの追加・削除・内容の差、または最終観測時の読取り失敗 |

- 各検査の状態は `pass`・`fail`・`not-applicable`（宣言済みで対象外）・`not-run`（実行できなかった）。`not-run` は PASS ではない。
- ケース全体の `pass` は、実際に `pass` となった検査が少なくとも一件あり、残る検査がすべて `pass` または `not-applicable` であること。全件が適用外の場合は成功の証拠がないため、個々の状態を変えずにケース全体の `pass` を false とする。`fail`・`not-run` が一件でもあれば全体は成功しない。

## 3. 入口

1. まず `go test ./internal/codegen/conformance` が `conformance/*/cases/*` を走査し、各部品のアダプタで全ケースを実行する。結果は JSON として書き出せる（`-report <path>` はテスト補助で、製品契約ではない）。
2. 第二の生成器を足すときに CLI `tei conformance run` を検討する。第一の生成器（validationgen）のケースで CLI の形を先に固定しない。

## 4. validationgen ケースの形

- `design.json` は `semantic.Validation` の JSON と、属性の型（`std.integer`・`std.decimal`・`std.money`）を持つ。Workspace の読み込みは行わない。これは生成器の入力契約を固定するための型付き入力であり、Source の受理ではない。
- `expected/` は validationgen（実体は goemit）が返すファイル一式（規則ファイル・`result.go`・`decimal.go` など）を固定する。
- `examples.json` は属性値と期待（`satisfied`・`not-satisfied`・`undecided`）を列で持つ。キットは生成物にアダプタが作る小さな `main` を足してビルド・実行する。
- `diagnostics` は、非対応の型・規則種別を拒否するケースで使う。拒否はエラー文字列ではなく診断（code と message）に写して比較する。

## 5. 実装の分担と現時点の限界

- `internal/codegen/conformance`: ケースの読み込み、検査の実行、レポート。生成器固有の解釈はアダプタ（`Adapter` interface）に閉じる。
- 生成器アダプタは、生成物一式・診断・実行用ハーネス・増分実行を返す。持たない能力は宣言で `not-applicable` にする。
- **未実装**: 第二の生成器（SQL）への適用、CLI 入口、ケースの並列実行、観測対象外（`conformance/` の外を含む）の書込み検出、外部ツールの書込みを完全に隔離する OS サンドボックス。
- 現在の隔離検査は指定した入力ファイルの前後の内容比較であり、途中で変更して元に戻した場合、空ディレクトリやファイル属性だけの変更、シンボリックリンクによる参照先の同一性、観測対象外への書込みは保証しない。出力先以外に書かないことの検証は引き続き課題とし、悪意ある生成器の完全隔離を主張しない。
