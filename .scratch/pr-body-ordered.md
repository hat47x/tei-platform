Refs #988。第69節で順序の先の答えを一枚の記録へ渡し、第70節で記録の集まりへ渡し、第78節で束縛を表に書けるようにした。**どれも記録は呼出し側が書いたもの**で、実DBから読んだ行へは届いていなかった。届けた。

## 何を足したか

- **順序付き評価の本体を、共有の `decisiontable` パッケージへ出した**（`ApplyOrderedDecision`／`ApplyOrderedDecisionToRecords`）。評価は表の集合と記録を読むだけで Workspace を読まないので、`ApplyDecisionTable` を共有へ出したとき（第76節の経緯）と同じ理由である。`internal/workspace` の名前は残り、表を共有型へ写して呼ぶ薄い入れ子になった。
- 共有の表型に `After`（順序と、答えが入る入力 `Takes`）を足した。`AsDecisionTable` が意味として運ぶ。Source 位置は持たない（第65節の変換と同じ原則）。
- **`validationread.Detail.ApplyOrderedDecision` を足した。** 実DBの行を記録へ写すのは既存の `ApplyDecision` と同じであり、前段の決定の入力が行のどの項目かを、**前段の入力名ごとに**呼出し側が明示する（`predecessorItems`）。Detail は意味IDだけを持ち、作者が書いた記号を持たないため、対応は推測せず引数で受ける（第52節と同じ規則）。
- 前段の入力で明示が無いものは **not-fetched** として読む。答えを出す代わりに、後段は `undecided` で未読を名指す。
- 二重評価器のすり合わせ（第76節）のため、workspace↔shared の変換（record／inference）を明示的に書いた。フィールドは同じで名前空間が違うため、Go の型変換は一つずつ行う。

## 実走

既存の実DB決定試験と同じ経路（実SQLiteのファイル→製品のSQL Executor→実現→マッピング→`Detail`）で、二つの表を D1 の四行（allocation `1`、`0.5`、`0`、NULL）へ当てた。

前段 `rate` は allocation で band を答える（`1 → 1`、`[0,1) → 2`）。後段 `final_rate` は `after rate takes band` と書き、band で答える（`1 → 10`、`2 → 20`）。

| 行 | 前段の答え | 後段の答え |
| --- | --- | --- |
| allocation 1 | band 1（表の行1） | **10**（表の行1） |
| allocation 0.5 | band 2（表の行2） | **20**（表の行2） |
| allocation 0 | band 2（表の行2） | **20**（表の行2） |
| allocation NULL | `undecided` | `undecided`、答えを出さない |

各行の報告は、前段の演算子・この行についての行番号と答え・答えが入った入力（`band`）・`Offered` を名指す。**読者はこの行について前段がどの行から答えたかを検算できる。**

## 検証（実施したもの）

- `go build ./...` PASS
- `go vet ./internal/workspace ./internal/decisiontable ./cmd/tei ./internal/driver/validationread` PASS
- `gofmt -l internal/ cmd/` 空
- `go test -count=1 ./internal/driver/validationread/...` PASS
- `go test -count=1 ./internal/decisiontable/...` PASS
- `go test -count=1 ./internal/workspace/...` PASS
- `go test -count=1 ./cmd/tei/...` は **`TestDriveSelfBuildInKeepsTheChildAsTheRecordedBuilder` のみ FAIL**（launcher に `/bin/sh` を-hardcode、Windows に無い。origin/main でも同じ理由で FAIL することを実測済み）
- `go test ./tools/repository-plan-check/...` PASS
- **実走**：上記の表のとおり。原因が分からない `undecided` を解くために一時的な probe 試験で前段が `allocation` を not-fetched として読んでいたことを特定し、修正後に probe を消した。

独立Expected: `internal/driver/validationread/decision_ordered_real_db_test.go`（3試験）。期待値は表とseedから手で書き、実行結果を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| D1の三行（値がある） | `matched`、後段の答えは前段の band から出る（10／20／20） |
| 前段の報告 | 演算子・行番号・答え・`band`・`Offered` を名指す |
| allocation NULL の行 | `undecided`、前段は答えず `Offered` は偽 |
| 前段の入力が読めない行の集まり | 全行 `undecided`（allocation が not-fetched） |
| 呼出し側の束縛が表の `takes` と競合 | 拒否 |

## 設計文書

`BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md` に**第83節**を足した。main が並行して §79〜82 を進めていたため、番号の衝突を解消している（ページと一覧 §79、生成器 §80、拒否の言葉 §81、判定と生成器の一致 §82）。

## 主張しないこと

- **実PostgreSQL は使っていない。** 既存の実DB決定試験と同じ実SQLiteの経路である。PostgreSQLのCIスイートから流すことは、まだ確かめていない。
- `tei view` の行別表示（第65節）に順序の先の答えが載ることは、この実走では確かめていない。
- `takes` は生成Go（第72節）には下げていない。
- 前段の答えが業務として正しいことでも、決定を受理したことでもない。前段の答えがこの行について何であったかを、検算できる形で返すだけである。
