# 計画文書の §146 の重複を除き、main の plan-check を緑へ戻した（2026-12-05、第155ラウンド）

- 解消: [#7072](https://github.com/hat47x/tei-platform/issues/7072)（PR [#7074](https://github.com/hat47x/tei-platform/pull/7074)）
- 前段: [第154ラウンド](../TEI_DOGFOODING_ROUND154_CI_FANOUT_BLOCKS_RECORDS_2026-12-05/README.md)
- 状態: **自分が作った重複を自分で見つけて直した。main の plan-check が緑になった。**

## 1. 目的

第154ラウンドで CI の構成を測った。その過程で `go test ./tools/repository-plan-check` を単独で走らせたところ、**`TestPlanDocumentsHaveNoDuplicateSectionNumbers` が落ちた。** 自分の記録が原因だったので直した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `9650409db`（`origin/main`） |
| 環境 | WSL2 Ubuntu 22.05.5、Go `1.26.11 linux/amd64` |

## 3. 実測: 何が重複していたか

```text
--- FAIL: TestPlanDocumentsHaveNoDuplicateSectionNumbers (0.05s)
    plan_headings_test.go:128: 1 duplicated section number(s):
      plan/workstreams/TEI_DOGFOODING_CLI_SELF_DESIGN_2026-11.md: §146 twice
```

| 見出しの位置 | 本文の行数 |
| --- | --- |
| 5445行目 | **61行** |
| 5506行目 | **26行** |

**見出しは同じで、本文は別物。短い方は長い方の部分的な写しである。**

## 4. 原因

**私が過去のラウンドで、計画ファイルへ自分の記録を載せ直すときに作った。** 複数のブランチからセクションを集めて追記する手順（第148〜150ラウンドで作ったもの）で、**同じラウンドのセクションを2回追記した。**

## 5. 修正

**長い方（61行）を残し、短い方（26行）を削除した。**

```text
headings at lines: [5445, 5506]
first body lines: 61 / second body lines: 26
keeping the first; deleting lines 5506 to 5531
duplicates now: none
```

```text
修正後: ok  tei/tools/repository-plan-check  85.905s
```

## 6. なぜ気づかなかったか（重要）

**私は docs を書いた後に、リンク検査・索引検査・到達性検査を実行していた。** しかし **`TestPlanDocumentsHaveNoDuplicateSectionNumbers` は実行していなかった。**

**検査は既にあった。必要なのは実行することだけだった。**

第150ラウンドで「番号の衝突は書き込む前に検出し、無ければ書く」という手順を作ったが、**それは「新しく書く番号」の衝突しか見ていない。作業ブランチ側に既に重複があった場合、振り直しでは直らない。**

## 7. 併せて実装したもの（push できず）

同じブランチで **#7070（CI の docs 分離）も実装した**:

- 重い `tei-repository-health-ci.yml` に `paths-ignore`（`plan/**`・`docs/**`・`**/*.md`）
- 軽い `tei-plan-docs-ci.yml` を新設（`go test ./tools/repository-plan-check` を timeout 10m）

**しかし push が拒否された:**

```text
! [remote rejected] ... (refusing to allow an OAuth App to create or update workflow
  `.github/workflows/tei-plan-docs-ci.yml` without `workflow` scope)
```

**このセッションの GitHub トークンが `workflow` スコープを持たない。** したがって **`.github/workflows/` を変更する PR は、このセッションからは出せない。**

**実装内容は #7070 のコメントとして残す**（実装済みの差分と実測を書く）。

## 8. 別の失敗: ブランチ名の取り違え

`git reset --hard` と `git checkout -b` を組み合わせた際、**コミットは作れたが push 先のブランチ名が違っていた**（`fix/docs-only-ci-split` に載っていた）。`git push origin <sha>:refs/heads/plan/dedup-section-146` で正しいブランチへ送り直した。

**`git branch` の現在地を確認せずに push したのが原因である。**

## 9. 検査

| 対象 | 結果 |
| --- | --- |
| `./tools/repository-plan-check`（全テスト） | **ok（85.905秒）** |
| 見出し番号の重複 | **none** |
| PR #7074 の head の `## 146.` の数 | **1** |

## 10. NOT RUN

- 他の計画文書の重複（**この1件のみ検出・修正**）。
- **#7070 の CI 修正の PR 化**（トークンの `workflow` スコープ不足で不可）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 11. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 12. 位置付け

**「自分が作った欠陥を、自分で見つけて直した回**である。**#7072 の重複は私の追記手順が生んだ。**

**そして、検査は既にあったのに実行していなかった。** **「検査を足す」より「検査を実行する」が抜けていた** —— 第148〜154ラウンドで何度もリンク検査に助けられたのに、同じ package にある別の検査を回していなかった。

**さらに、権限で不可能なことを実測で切り分けた。** **push の拒否理由（`workflow` スコープ）を読んで、CI 修正は PR にできないと判断した。** **「できない」を「やらなかった」と混同しないよう、実装内容は issue に残す。**
