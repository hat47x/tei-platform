# 説明面の正規路一致・認知負担測定・語彙共通化（2026-12）

PR #8883（`tei dsl -explain` の説明面）を起点に、**製品の正規観測路と一致させ、
認知負担の測定手順を持ち、Notebook と語彙を共有する**ための計画である。

## 1. 起点と現状（実測）

| 事項 | 実測 |
| --- | --- |
| `tei source-index` | **main にある**（`cmd/tei/source_index.go`）。product の正規観測路 |
| `tei dsl` / `reference/tei-dsl-surface` | **main に無い**。branch `feat/dsl-comprehension-20261215`（本計画の作業 branch） |
| 説明面の引用 | `ExplainWorkspace` は `LoadWorkspace` が添付した `SourceIndex` を引用する（artifact パス・byte fingerprint・byte range・role） |
| 一致の既存試験 | Go 試験（`TestCitationAgreesWithTheCanonicalIndex`）は**同一 index** を読む。CLI 対 CLI の突き合わせは未実施 |
| provenance 照合 | Shell `:explain -verify` と CLI `-explain -verify -packet`（commit `0664453a10`） |
| Notebook の表操作 | `internal/notebook` の `filter/derive/summarize` は**独立実装**。DSL Surface の行スコープ・述語・集約とは別実装 |
| Lean 4 | 未着手 |

## 2. 何を達成するか

### G-1 正規観測路との end-to-end 一致（条件 1）

`tei dsl -explain -json` の各 citation と `tei source-index -subject-kind/-subject-id`
の応答が、同一 subject について同じ artifact・byte range・role を返すことを
**別プロセス**で確かめる。これが「説明面が第二の意味正本でない」ことの証明である。

差分が出たときは **説明面側ではなく引用側**（= SourceIndex の解釈や参照種別の対応）
を直す。説明面は正規路の利用者であって、正規路の定義者ではない。

### G-2 認知負担の測定手順（条件 2）

#2018 の測定手順書式（結果より先に指標を固定し、未測定を明記する形）に倣う。
指標は結果ではなく**手順**を書く:

- 誤り発見に要した参照回数（パケット内の参照／パケット外の参照を区別）
- パケット外の情報を必要とした回数と、その情報の種類
- 誤りを見逃した件数（注入した誤りのうち発見できなかった数）
- 誤った修正を指示した件数（指示が意味を変えてしまった数）

**測定結果はこの計画では主張しない。** 手順と未測定の範囲のみを書く。

### G-3 Notebook と DSL Surface の語彙共通化（条件 3）

`internal/notebook` の `filter/derive/summarize` を `reference/tei-dsl-surface` の
行スコープ・述語・集約実装へ lowering する。客観的な理由がある場合は lowering せず、
理由と相同の独立Expectedを設計記録に残す。同じ独立Expectedで両実装が一致する試験を持つ。

### G-4 Lean 4 による意味保存・型保存（条件 4）

型 chain 解決の停止性と cycle 検出など、現実的な小さな性質から選ぶ。
証明できた範囲と未実施の范围を明確に区別する。

## 3. 実行順

1. main の合流（`72374b0b5f`、完了）。
2. G-1: CLI 対 CLI の一致試験（内部/notebook の testdata と reference/workspace）。
3. G-2: 測定手順書。
4. G-3: Notebook の語彙 lowering（または客観的理由の記録）。
5. G-4: Lean 4 の着手。
6. commit・push・報告。

## 4. 検証コマンド

```bash
go build ./cmd/tei
go test ./reference/tei-dsl-surface -count=1
go test ./internal/notebook -count=1
go test ./cmd/tei -run 'TestDsl|TestNotebook' -count=1
go run ./cmd/tei ael check -root . -format text
go test ./tools/repository-plan-check -count=1
```

## 5. 非目標・境界

- Owner判断が必要な採用・製品入口への統合はこの計画の範囲外（#1251/#6105）。
- `tei dsl` の `-json` envelope 化（v1）は別 Issue。
- 他セッションの worktree は読み取り専用。
- 認知負担の**測定結果**は主張しない（手順のみ）。