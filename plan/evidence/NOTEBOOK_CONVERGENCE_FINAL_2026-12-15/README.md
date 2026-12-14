# Notebook 収束の実施記録 — 2026-12-15

## 1. ブランチと位置

- worktree: `D:\GIT\hat47x\tei-wt-nbconv`
- branch: `feat/notebook-convergence-20261214`
- base: `feat/p0-2-convergence` tip `2a37bc39f8`
- 合流元: `feat/notebook-tei-analysis-20261214`（notebook の 7 commit）
- 最新 main: `e92b3f59c9`（2026-12-15 fetch 時点）を merge

## 2. 主な commit

| commit | 内容 |
| --- | --- |
| `101d3d1f6d` | notebook を P0-2/P0-4 統合 branch へ merge し、収束計画を追加 |
| `36e0c16629` | 比較述語を DSL Surface の builtin へ lowering |
| `b8ca77965e` | reportmedia 経由の PDF 出力 |
| `b244e8b283` | shell/dsl/notebook 境界試験と `tei dsl -json`・session 契約の決定案 |
| `6f25d92996` | `cli()`/`sql()` 権限境界の決定と親 command 拒否試験 |
| `0c4c7f332c` | PostgreSQL NUMERIC 修正と実 Excel/Edge/PostgreSQL 受領記録 |
| `d277ec3d85` | 最新 main の merge（project-index 宣言・台帳配置の統合） |
| `081ba9c71d` | wire schema / Kind 語彙の literal 固定（plan-check 被覆） |
| `25a9cf1891` | XLSX template 出力と実 Excel 受領 |

## 3. 検証（実測）

- `go build ./cmd/tei` — 成功
- `go test ./internal/notebook ./internal/reportmedia -count=1` — PASS
- `go test ./cmd/tei -run 'TestNotebook|TestDSL|TestShell|TestEnvelope|TestCommandSystem|TestCommandsAll|TestCompletion|TestProjectIndex'` — PASS
- `go test ./cmd/tei-studio -run TestCommandPalette` — PASS
- `go test ./tools/reference-mcp-readonly-adapter -run 'TestDerivedTool|TestAdapterRefusesADisagreeingCommandCatalog'` — PASS
- `go test ./tools/repository-plan-check -count=1` — 結果は §4
- 実 consumer 受領: [NOTEBOOK_CONSUMER_ACCEPTANCE_2026-12-15](../NOTEBOOK_CONSUMER_ACCEPTANCE_2026-12-15/README.md)
  - 実 Excel COM: `data.xlsx` の 4 シート、`by_region!B7=165`、template 出力の題名・見出し・5 行
  - 実 Edge headless: `app.html` の JS が 3 option・5 行・2 図を DOM に描画
  - 隔離実 PostgreSQL 17: `sql()` の SELECT・`sum=35`・`expect` true、`DELETE` 拒否
  - PDF: `%PDF-` bytes 生成、日本語なし。実 PDF 閲覧器・印刷は未確認

## 4. plan-check の結果

`go test ./tools/repository-plan-check -count=1` は PASS（exit 0）。

隣接する証拠: `plan/evidence/NOTEBOOK_CONSUMER_ACCEPTANCE_2026-12-15/README.md`。

## 5. 未達・未確認

- **G-N2 の集約 lowering**: `filter`/比較述語は reference builtin へ lowering したが、
  `derive`/`summarize` は reference に table row-set aggregate API が無いため lowering して
  いない。集約の null skip・group 順は notebook の独立 Expected で固定し、境界を
  `NOTEBOOK_AND_DSL_CONVERGENCE_PLAN` G-N2 に明記した。
- `tei dsl -json` の envelope 化（v1）と `-project*` の JSON 表現は決定案のみ。
- session server/cache は未実装（notebook の `-repl` はプロセス内のみ）。
- 実 LibreOffice、実 PDF 閲覧器・印刷、Excel の印刷・改ページ・書式、ブラウザの
  人手操作は未確認。
- plugin catalog の read-only 宣言と実装の一致は catalog 側の既存試験に依存。
- `cli()` から grant を要求する read-only command は現存しない。将来の扱いは決定案のみ。

## 6. PR

Draft PR: https://github.com/hat47x/tei-platform/pull/8833

branch `feat/notebook-convergence-20261214`。最新 main `9290a71011` を再合流し（merge commit `4609b8e680`）、`external-call` の台帳配置を統合した。push 後の PR は `MERGEABLE`（`mergeStateStatus: UNSTABLE` は CI 実行中を表す）。
