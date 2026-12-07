Refs #988。第71節で `first` を推論へ通し、第72節で生成Goへ下げ、第75節で共有の評価器に揃えたが、**どれもDBを用意していなかった**。実DBから読んだ行へ `first` の表を当てた。

## 実走の経路

既存の実DB決定試験と同じ経路である。実SQLiteのファイルを作り、製品のSQL ExecutorがContract Queryを実行し、製品のマッピングが列を行へ写し、`validationread.Detail.ApplyDecision` が決定表を各行へ当てる。**途中の段取りは試験用の代役ではない**（第52節の経路のまま）。

## 一軸差分：同じ行、同じ重なり、方針だけが違う

seedのD2は、allocation が `1` と `1` の二行を持つ。二行とも当たる表（行1は `[1,1]` ちょうど、行2は `[0,1]` を書く）を、**`unique` と `first` の二つの一致方針で**同じ行へ当てた。

| 方針 | 実走の結果 | 期待（表とseedから手で書いた） |
| --- | --- | --- |
| `unique` | `conflict`、当たった二行を名指す | 表は「ちょうど一つ」を主張するので、二行当たることは主張と矛盾 |
| `first` | `matched`、**行1**、答え `exact` | 表の順序が優先順位なので、先の行が答える |

`first` は後の行も `Rows` に残す。**答えが順序に依存したことを読者が見えるようにするため**である（第71.3節の区別）。

## 検証（実施したもの）

- `go build ./...` PASS
- `go vet ./internal/driver/validationread` PASS
- `gofmt -l internal/ cmd/` 空
- `go test -count=1 ./internal/driver/validationread/...` PASS
- `go test -count=1 ./internal/workspace/...` PASS
- `go test ./tools/repository-plan-check/...` PASS
- **実走**：実SQLiteのファイル→製品のSQL Executor→製品のマッピング→`Detail.ApplyDecision` で、`unique` は `conflict`（二行を名指す）、`first` は `matched`（行1、答え `exact`）になった。

独立Expected: `internal/driver/validationread/decision_real_db_test.go` の `TestDecisionFirstPolicyTakesTheTablesOrderOnRowsFromARealDatabase`。期待値は表とseedから手で書き、実行結果を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| D2の二行へ `unique` の重なり表 | 全行 `conflict`、二行を名指す |
| D2の二行へ `first` の同じ表 | 全行 `matched`、行1、答え `exact` |
| `first` の報告 | 後に当たる行も `Rows` に残る |
| 既存の `unique` の実DB試験 | 変わらず通る |

## 設計文書

`BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md` に第76節を足し、**§71.6・§72.5・§75.6 の「実PostgreSQL の行に対して first を通すことは確かめていない」を更新**した（実走済みへ）。

## 主張しないこと

- **実PostgreSQL は使っていない。** 既存の実DB決定試験と同じ実SQLiteの経路である。PostgreSQLのCIスイートから `first` の表を流すことは、まだ確かめていない。
- `tei view` の行別表示（第65節）に `first` の答えが出ることは、この実走では確かめていない。
- `first` の表の重なりが解析で指摘され続けることは変わらない（第71.3節）。実DBで答えが出ることは、表に問題が無いことを意味しない。
- `first` が重なりを許すことは、その表が業務として正しいことでも、Ownerが受理したことでもない。
