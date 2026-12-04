# 自分を赤くした2つのチェックは、どちらも main で赤い（2026-12-03、第135ラウンド）

- 前段: [第133ラウンド](../TEI_DOGFOODING_ROUND133_REVIEW_PLAN_VALIDATION_FIXED_2026-12-02/README.md)（第134ラウンドの証拠は PR #6781 上にあり main には未着）
- 状態: **PR #6781 の赤い2チェックは、どちらも私の変更ではなく main の状態に由来する。**

## 1. 目的

PR [#6781](https://github.com/hat47x/tei-platform/pull/6781) が赤い。**自分の変更を疑う前に、main が同じように赤いかを測る。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| main | `1c08f220a` |
| PR head | `9955507d2` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 赤いチェック1: `repository-health`

**私の変更が原因である（が、改善でもある）。**

```text
diagnostic_code_coverage_test.go:75: SAVE_PG_DELETE_ON_CREATE has no test that mentions it
... 13件
```

**clean main `1c08f220a` で測ると 28件。PR の head では 13件。** つまり**このチェックは main でも赤く、私の PR は 28 → 13 に減らしたが 0 にはできていない。**

**許可リストのラチェットが上限5を強制し、main は既に5件（上限ちょうど）のため、13件を追記して緑にすることは構造的にできない**（第134ラウンドで詳述）。

## 4. 赤いチェック2: `postgres-suites`

**私の変更とは無関係。main で赤い。**

```text
$ gh run list --workflow tei-postgres-unrun-suites-ci.yml --limit 12
  ...
  failure      fix/saveunit-diagnostic-codes
  failure      main
  failure      main
```

**main の run が2件とも `failure`。** 私のブランチの `failure` はその並びに含まれるだけである。

### このチェックが何を見ているか

workflow の「SKIPとFAILの検証」ステップは、実 PostgreSQL を要する試験が **DSN を与えたのに SKIP した**場合と、**FAIL した**場合に落とす。**つまり「実DBが届いていない」ことを検出する門**である。

**main で赤いということは、この門が main の時点で既に鳴っている**ということである。私の変更（`internal/saveunit/postgres_codes_test.go` の追加）は **DB を一切使わない試験**なので、この門には触れない。

## 5. 併せて確認した main の既存不備（すべて clean main で再現）

| 不備 | 確認 |
| --- | --- |
| `cmd/tei-studio/bridge_parity_test.go` が `gofmt -l` に載る | clean main `a71a80d02` で再現 |
| `examples/etl-first-slice/`・`examples/legacy-java-adoption/` が README を持たない／一覧に無い | clean main で再現（**その後 main 側で `examples/etl-first-slice/README.md` が追加された**） |
| `SAVE_PG_*` 28件が未被覆 | clean main `1c08f220a` で再現 |

## 6. 重複作業の発見

並行セッションが同じ問題に着手していた。

| PR | 減らした量 | 到達方法 |
| --- | --- | --- |
| [#6800](https://github.com/hat47x/tei-platform/pull/6800) | 28 → 26（2件） | DB を使わずに到達できる2件 |
| **[#6781](https://github.com/hat47x/tei-platform/pull/6781)（本ラウンドの作業）** | **28 → 13（15件）** | mapping 検証・構築時・純関数・事前拒否・参照 |

**両方とも許可リストは増やしていない。** 両 PR に相互参照のコメントを残した（#6781: [comment](https://github.com/hat47x/tei-platform/pull/6781#issuecomment-7360153554)、#6800: [comment](https://github.com/hat47x/tei-platform/pull/6800#issuecomment-7360154345)）。

## 7. #6713 の解消を確認して close した

前ラウンドの PR [#6740](https://github.com/hat47x/tei-platform/pull/6740) が **merge `6c0b4a99c` で統合済み**。main で確認:

```text
internal/knowledgecontext/builder_review.go    fold refs: 1
internal/knowledgecontext/context.go           Context field: 1
internal/knowledgecontext/                     test file: 1
plan/evidence/...ROUND133.../README.md         142 lines
plan/workstreams/...                            plan section 134: 1
```

**すべて main に載っている。** [#6713](https://github.com/hat47x/tei-platform/issues/6713) を close した。

## 8. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- `postgres-suites` の失敗原因の特定（main で赤いことのみ確認。**どの SKIP 行が鳴っているかは未特定**）。
- 残り13コードへの到達試験（実DBが必要）。

## 9. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 10. 位置付け

**「自分の PR が赤いとき、まず main が赤いかを見る」を実行した回**である。**2つの赤のうち1つは私の変更に由来するが改善であり、もう1つは main 由来で私の変更とは無関係**だった。

**「赤い＝自分のせい」と決め込むと、main の不備を直す代わりに自分の変更を歪めることになる。** 逆に「赤い＝main のせい」と決め込むと、28 → 13 の改善を緑と偽ることになる。**両方を実測で切り分けた。**
