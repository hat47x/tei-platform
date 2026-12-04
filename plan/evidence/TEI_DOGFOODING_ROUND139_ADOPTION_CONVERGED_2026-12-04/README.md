# 同じ欠陥に main も独立に到達し、main の修正の方が強かった（2026-12-04、第139ラウンド）

- 関連: [#6814](https://github.com/hat47x/tei-platform/issues/6814)（close 済み）・[#6972](https://github.com/hat47x/tei-platform/pull/6972)（close 済み）
- 前段: [第136ラウンド](../TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)（第138ラウンドの証拠は PR #6972 上にあり main には未着）
- 状態: **main の `4a4285c0f` が #6814 を解消済み。私の同じ修正 PR は close した。**

## 1. 目的

前ラウンドで起票した #6814（`adoption-plan` が「unsupported command」を返す）を解消する PR #6972 を出した。**main を 351 コミット取り込むと conflict したので、まず「main が既に直していないか」を測った。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| main | `befd5b209` |
| 私の PR head | `4ada0f945`（main より 351 コミット後ろ） |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測: main は既に直っていた

```text
$ tei adoption-plan -workspace reference/workspace
  {"ok":false,"error":{"code":"INVALID_ARGUMENT",
                       "message":"adoption-plan requires -workspace and -observed"}}
```

**「unsupported command adoption-plan」は返らない。** `main.go:995` に専用 dispatch があり、共有 envelope 分岐（`578` 行）より前に置かれている。

修正は **`4a4285c0f`**:

> fix(adoption): adoption-plan を共有 result envelope ルータより前に分岐させ、実バイナリから到達可能にする
>
> `tei adoption-plan` は実バイナリから到達できなかった。adoption-plan は isResultEnvelopeCommand に含まれるため、共有ルータ resultCommandJSON が先に受け取り、その switch が adoption-plan を知らないので `unsupported command adoption-plan` を返していた。単体試験は adoptionPlanJSON を直接呼ぶので緑のままだった。

**commit message が私の診断とほぼ同じ内容だった。**

## 4. main の修正の方が強かった点

| | 私の PR #6972 | main `4a4285c0f` |
| --- | --- | --- |
| dispatch を前に移す | ✓ | ✓ |
| 実バイナリ起動の回帰試験 | ✓ 3件 | ✓ 3件（`cli_adoption_dispatch_test.go`） |
| **負の対照（修正を戻すと落ちる）** | 変異試験で確認 | **commit message に明記され実測** |
| **副産物** | — | **fixture の Workspace が不正（`PERSISTENCE_UNDECLARED_SEMANTIC_DEPENDENCY`）で、`workspace.Load` が検証しないため単体試験では見えなかった。2つの fixture を修正** |

**main の修正は、負の対照の記録と fixture 副産物の点で優れている。** 私は #6972 を close し、#6814 も close した（main の修正で解消済みのため）。

## 5. 私の側の学び（記録として残す）

1. **同じ欠陥に独立に到達した。** 32コマンドの総なめ（私）と、main 側の別経路。**診断が一致したことは、原因の理解が正しかったことの裏付け**である。
2. **私の最初の修正（`isResultEnvelopeCommand` から外す）は誤りだった。** `-json` が壊れることを既存の `TestEveryAdvertisedSchemaVersionIsTheEmittedOne` が捕まえた。**正しい修正（dispatch を前に移す）に辿り着くには、その失敗が必要だった。**
3. **「変異が当たらないとき」の切り分け。** 私の最初の変異は構文エラーで壊れていた。`git show HEAD:<file>` で出荷時そのままに戻すのが確実である。

## 6. 併せて確認した現状

| 項目 | 状態 |
| --- | --- |
| #6758（saveunit 28件未被覆） | **CLOSED**・main で uncovered 0 |
| #6804（テキスト検索の試験） | **CLOSED**（main は `postgres_codes_test.go` 等で**実際にコード経路を呼ぶ**試験を採用。`os.ReadFile` を使う試験は無い） |
| #6810（変異試験の証拠） | **MERGED** |
| #6805（赤いチェックの切り分け） | **MERGED** |
| #6814（本ラウンドの issue） | **CLOSED**（main `4a4285c0f` で解消） |

**main の saveunit 試験は `os.ReadFile` を使わず、実際に `validatePostgresMapping` 等を呼んでいる**（`postgres_codes_test.go` の SAVE_PG 出現18回・`os.ReadFile` 0回）。**第136ラウンドで指摘した「テキスト検索は到達可能性を保証しない」が、最終的に正しい方向へ落ちたことの確認**である。

## 7. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- main の `4a4285c0f` の負の対照の再現（commit message の記述を読んだのみ、私は再実行していない）。

## 8. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 9. 位置付け

**「自分の修正が不要になった」ことを、自分の側から実測して認めた回**である。conflict を解消する前に「main が既に直していないか」を測ったのが正解だった。**測らずに conflict を解消していたら、同じ修正を二重に積み、main の優れた負の対照と fixture 修正を壊す危険があった。**

**重複は失敗ではない。** 独立に同じ診断へ到達したこと自体が裏付けであり、**どちらが優れているかを比べて劣った方を引っ込める**のが正しい振る舞いである。
