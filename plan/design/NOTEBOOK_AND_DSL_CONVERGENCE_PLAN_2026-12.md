# Notebook と CLI/DSL Surface の収束計画（2026-12）

## 1. 目的と位置づけ

`tei notebook` は単独の試行面として完成したが、並行セッションの P0-2（CLI コマンド体系）、
P0-4（DSL Surface）、P0-3（plugin CLI）、P0-6（target 実行検証）、Report media（PDF/帳票）、
authz・観測の各面とは同じ台帳・同じ意味・同じ権限境界を共有していない。本計画は、
それらを**単一契約へ収束**させる作業の順序と受入を固定する。

正本は次の既存文書であり、この計画はそれらを置き換えない。

- CLI 台帳・補完・終了コード・shell 境界: `CROSS_SESSION_CLI_CONVERGENCE_2026-12-13.md`
- コマンド体系: `CLI_COMMAND_SYSTEM_2026-12.md`
- DSL Surface: `reference/tei-dsl-surface/README.md`（P0-4 worktree）と P0-4 の受入境界文書
- notebook 実装: `NOTEBOOK_INTERACTIVE_DATA_PROCESSING_2026-12.md`
- 現在の優先順位: `plan/NOW.md`

## 2. 実測した出発点（2026-12-14）

| 項目 | 実測 |
| --- | --- |
| notebook branch | `feat/notebook-tei-analysis-20261214` tip `00d7634f66`、base `4e516405c3`（旧 P0-2） |
| P0-2 統合 branch | `feat/p0-2-convergence` tip `2a37bc39f8`（P0-4・P0-6・plugin 宣言を含む） |
| 統合 worktree | `tei-wt-nbconv`（branch `feat/notebook-convergence-20261214`）を新規作成 |
| 合流結果 | notebook branch の merge は**自動で衝突なし**。notebook の 7 commit は未ancestorだが、P0-2 側が旧 P0-2 を取り込んでいるため共有ファイルの差分が重ならない |
| 未検証 | 合流後の `go build ./cmd/tei` と、catalog・completion・Studio・MCP・DSL の全入口試験 |

`feat/p0-2-convergence` の未決（同設計 §6）:

- `tei dsl` の `-json` 応答契約（`tei.cli.dsl/v0`）と envelope 化
- `.dsl` Source の製品入力化（Owner 判断）
- reference Shell の数値 exit（CLI adapter で写像する現状）
- session server / cache（#6920 B4）
- `commands` 既定 v1 切替、平坦名の版付き移行、Studio UI の補完接続

## 3. ギャップと作業

### G-N1 台帳・発見可能性・全入口

- notebook は `acceptedCommands`・`cliCommandPlacements`・`shared_flag_names_test` に載るが、
  合流後の `command-catalog`/`commands -all`/4 shell 補完/Studio command palette/MCP tool で
  同じ台帳から見えることを実測していない。
- **作業**: 合流 branch で `go test ./cmd/tei -run 'TestCommandSystem|TestCommandsAll|TestCompletion|TestEveryEntranceReadsTheSameCatalog'`、
  Studio/MCP 側の派生試験を実行。notebook の namespace/verb（`analysis`/`run`）と
  `advertised:false` の扱いを決める。新しい plugin コマンドが増えても `cli()` の
  許可表が自動で追随することを試験で固定する。
- **受入**: catalog の command 数と dispatch 数が一致し、notebook が全入口に現れ、
  未知コマンド拒否と補完が一致する。

### G-N2 DSL Surface の意味への lowering

- notebook の `filter`/`derive`/`summarize` は行スコープ・集約・null の意味を
  `reference/tei-dsl-surface` に合わせた独立実装である。語彙の正本が二つになり得る。
- **作業**: 行述語と集約の評価を `reference/tei-dsl-surface` の `TypedValue`/`Row`/`RowSet`・
  reference 演算子実装へ委譲する adapter を作り、notebook の表を一時 RowSet として渡す。
  参照実装が公開していない関数は、まず参照実装側の公開 API を設計（P0-4 worktree は
  読み取り専用で、変更は統合 branch の adapter のみ）。
- **受入**: 同一の型付き行・同じ述語・同じ集約を notebook と DSL Surface の双方で評価し、
  独立 Expected（手書きの期待値）が一致する。null・absent・unread の区別を notebook 側でも
  失わない（現在の notebook は absent/unread を持たないため、少なくとも「未読を null と
  同一視しない」境界を明文化する）。
`n**実測（2026-12-14）**: `reference/tei-dsl-surface` に `EvaluateBuiltin(id, args)` を公開し、
notebook の `internal/notebook/dsl_reference.go` が次の比較を同じ実装へloweringした。
`<=`/`<`/`>=`/`>`（数値）、`truth == false`（およびその否定形）、`text == ""`/`!= ""`。
`<=` は `tei.number.every-at-most(value,limit)`、`<`/`>` はその引数入替または否定、
真偽は `tei.truth.is-false`、空文字は `tei.text.non-empty` で表す。null・NaN・Inf・
数値の等値・空文字以外の文字列等値は lowering せず notebook の native 比較に残す。
lowering した結果と native 比較が全境界値で一致する試験、手書き Expected の filter 行集合、
null 比較が false に化けない境界試験を追加し、`go test ./internal/notebook` と
`go test ./reference/tei-dsl-surface` が PASS。derive()/summarize() は reference に
行集合集約 API が無いため未loweringで、集約の null/group 方針は共有 Expected で照合する
残課題として §3 G-N2 に残す。

**依存境界の修正（2026-12-15）**: 上記は旧候補の実測であり、本体から reference への直接依存は健全性検査により拒否された（run 49358033935）。現在の候補は `internal/semantic/scalar_comparison.go` に既読の float64 順序・真偽・空文字の値演算だけを置き、Notebook と DSL Surface の双方から呼ぶ。今後の行集合・集約の共通化も、本体が reference を import する形ではなく、意味の Owner を定めて双方が利用する形とする。型・未読/欠損・非有限値・宣言の受理、Provider の選択、精密十進数の評価はこの変更の対象外。新候補の正規 Go/CI は未検収。

### G-N3 shell / dsl / notebook / ipynb の境界とセッション契約

- P0-2 は `tei shell` を CLI 実行器、`tei dsl -script` を DSL 解釈器と定めた。notebook は
  三つ目の行文法（セル）を持つ。境界と終了コード・状態の寿命を文書と実バイナリ試験で固定する。
- **作業**: `tei shell` から `tei notebook` を実行できること、`:commands` を shell が解釈
  しないこと、notebook が `tei dsl` の行を解釈しないことを試験で対比する。`-repl`/
  `-record`/`-promote` のセッション寿命（プロセス内のみ、再開は文書）を仕様化する。
- **受入**: 3 入口の境界試験、終了コード表との一致、`tei dsl -json` の決定案。

### G-N4 `tei dsl -json` と session server/cache の決定案

- **作業**: `tei.cli.dsl/v0` の envelope（ok/schemaVersion/result/error）を設計し、notebook の
  `-json`（`tei.notebook/v1`）と項目を揃える。session server は #6920 B4 の範囲を
  notebook の `-repl` と重複しない形で切り分ける。決定案を設計記録へ出し、実装は
  Owner 判断後。
- **受入**: 設計記録に契約案・移行・未決があり、既存 `tei dsl` のテキスト出力を壊さない。

### G-N5 authz / grant と read-only 境界

- `cli()` は現在、CLI の read-only 宣言と宣言旗で許可する。authz/grant の文脈は子プロセスへ
  渡していない。`sql()` は DSN と読み取り専用モードで守る。
- **作業**: CLI が grant/authz を要求するコマンドを `cli()` から呼んだ場合の権限伝播を設計。
  子プロセスに環境変数で grant を渡すのか、notebook 側で拒否するのかを決め、read-only
  allowlist と二重の境界にする。新しい plugin コマンドの read-only 宣言も追随させる。
- **受入**: 権限なし・許可あり・書き込み旗の 3 ケースを実バイナリで固定する。

### G-N6 Report media（PDF/帳票）と XLSX template

- notebook は HTML/XLSX/CSV/ipynb/app を出すが、PDF・帳票・XLSX template は出さない。
  Report media と real-book（フォント）のセッション成果を再利用する。
- **作業**: `-pdf <path>` と `-xlsx-template <asset>` を reportmedia の Document へ下ろす。
  帳票の発行記録・版・フォントの制約は reportmedia の既存契約に従い、notebook 側で
  再実装しない。非対応の組み合わせは拒否する。
- **受入**: 生成 PDF/XLSX を独立した閲覧器/ライブラリで読み、文字・桁・改ページ・
  テンプレートのセル位置を確認する。実 Excel/LibreOffice の表示・印刷は別受領として
  未確認を明記する。
`n**実測（2026-12-15）**: `-pdf`（`-pdf-book`・`-pdf-landscape`・`-pdf-font`）を追加し、
`reportmedia.PDFWithOptions` へ下ろした。ASCII の表は `%PDF-` で始まる決定的な
バイトを生成し、既存パスは上書きしない。日本語を組み込み書体だけで出そうとすると
reportmedia の契約どおり拒否され、ファイルを残さない。図は PDF 文書に含まれない。
`-xlsx-template`（`right`/`below`）を reportmedia の `XLSXIntoTemplate` へ下ろし、
openpyxl で作ったテンプレートへ 1 表を流し込んだ生成物を実 Excel COM で開き、
`orders` の題名行・列見出し・5 行の値が保たれることを確認した。実 LibreOffice・
`below` 配置・複雑なテンプレートの受領は未確認。

### G-N7 実 Consumer 受領

- **作業**: 実 Excel/LibreOffice で XLSX を開き、実 PostgreSQL で `sql()` を実行し、
  実ブラウザで `-app` の JS を操作する。結果は `plan/evidence/` に記録する。
- **受入**: 成功・失敗・未確認を分けて記録し、成功としない範囲を明記する。
`n**実測（2026-12-15）**: [Consumer Acceptance](../evidence/NOTEBOOK_CONSUMER_ACCEPTANCE_2026-12-15/README.md)。
実 Excel COM で 4 シートと `by_region!B7=165` を読み、実 Edge headless で
`app.html` の JS が 3 option・5 行・2 図を描く DOM を確認し、隔離した実
PostgreSQL 17 で `sql()` の SELECT・`sum`・`expect` を通した。実 Excel/LibreOffice
の印刷、実 PDF 閲覧器、ブラウザの人手操作、`-xlsx-template` は未確認である。

### G-N8 main 統合と証拠

- **作業**: 最新 `origin/main` を合流 branch へ merge し、CI・plan-check・対象試験を通す。
  他セッション worktree は変更しない。PR を作れる場合は Draft で作成し、作れない場合は
  branch/commit/試験結果を報告する。
- **受入**: 統合 branch が build 可能、対象試験 PASS、未確認一覧、他セッションとの
  互換確認（`git merge-tree`）が残る。

## 4. 実行順

1. 合流 branch の build と全入口試験（G-N1）。
2. notebook の DSL Surface adapter と独立 Expected（G-N2）。
3. 3 入口境界・`tei dsl -json` 決定案（G-N3/G-N4）。
4. authz/read-only 試験（G-N5）。
5. PDF/帳票・template（G-N6）。
6. 実 Consumer 受領（G-N7）。
7. main 統合・証拠（G-N8）。

## 5. 検証コマンド（各フェーズで実行する）

```bash
go build ./cmd/tei
go test ./cmd/tei -run 'TestNotebook|TestCommandSystem|TestCommandsAll|TestCompletion|TestSharedFlag|TestAcceptedCommands|TestShell|TestDSL' -count=1
go test ./internal/notebook ./internal/reportmedia -count=1
go vet ./cmd/tei ./internal/notebook ./internal/reportmedia
go run ./cmd/tei notebook -file examples/notebook/orders.md
go run ./cmd/tei notebook -file examples/notebook/orders.md -promote .scratch/nb-conv-promote
```

## 6. 非目標・境界

- 他セッションの worktree/branch を書き換えない。合流は読み取り専用 ref として行う。
- notebook に第二の Workspace 書き込み権限を与えない。正式アプリは TEI の宣言・
  `tei target` 経由とする。
- `tei dsl` の既存テキスト出力と reference Shell の数値 exit を壊さない。
- 実 Excel/LibreOffice・実 PostgreSQL・実ブラウザの受領を、ライブラリでの読取りや
  構造試験で代用したことにしない。
