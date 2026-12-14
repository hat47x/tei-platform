# 出荷している全 Workspace の食い違いは 28 箇所、すべて declared-convention（2026-12-08）

- 日付: 2026-12-08（JST）
- 対象: `main` `ffd20e58fd`。作業領域は `origin/main` の worktree。
- 実環境: `tei type-storage -workspace <ws>`（読み取り専用）を、`reference/` と `examples/` の全 Workspace に走らせた。
- 目的: 前の記録（[参照 Workspace の4箇所](../REFERENCE_WORKSPACE_DISAGREES_WITH_THE_PROPOSAL_2026-12-08/README.md)）が**参照 Workspace 固有**なのか、**出荷物に共通の型**なのかを測る。**意味の受理や製品受入ではない。**

## 1. 測ったこと

`tei.workspace.yaml` を持つ Workspace を `reference/` と `examples/` から列挙し（**22件**）、
それぞれに `tei type-storage -workspace` を走らせた。

| Workspace | 属性数 | 食い違い |
| --- | --- | --- |
| `reference/model-driven-pattern/workspace` | 22 | **13** |
| `examples/stock-ledger` | 18 | **6** |
| `examples/shop-catalog` | 16 | **4** |
| `reference/workspace` | 22 | **4** |
| `reference/standard-crud/workspace` | 3 | **1** |
| 残り **17 件** | 0〜62 | 0 |

**食い違いがあるのは 5 件、合計 28 箇所。17 件は 0 箇所。**

（0 箇所の 17 件：`org-headless-workspace`・`org-staged-axis`・`org-staged-basic`・
`plugin-self-build/workspace`・`product-contracts`・`sui-adoption/workspace`・
`sui-adoption/workspace-m2`・`sui-reference/workspace`・`tei-rule-shape/definition`・
`tei-studio-workbench/definition`・`etl-first-slice/workspace`・`first-capability-effect`・
`first-integration`・`first-plugin`・`first-workspace`・`legacy-java-adoption/tei`・
`xtea-lowcode`。）

## 2. 28 箇所の内訳（実測）

| 種類 | 件数 |
| --- | --- |
| `int64` → `varchar`（識別子を整数で保存） | **22** |
| `varchar` → `text`（text を varchar で保存） | **6** |

| 意味の分類 | 件数 |
| --- | --- |
| `declared-convention` | **28** |
| `exact` | **0** |
| `lossy` | **0** |
| `unrepresented` | **0** |

**28 箇所すべてが `declared-convention` であり、`exact` は 1つも無い。**

## 3. これが意味すること

**食い違いは参照 Workspace 固有ではなく、出荷物に共通の型である。** そして**種類は2つしかない**——識別子を `int64` で保存する（22件）か、text を `varchar` で保存する（6件）か。

**28 箇所すべてが `declared-convention` であることが重要である。** これは「意味が保たれるか」の不一致ではない。表が「この保存の型は条件付きで意味を運ぶ」と言っている組を、著者が好んで選んでいるだけである。**`exact` の食い違いが 1つも無い**ということは、**表の `exact` の主張と出荷物の宣言が衝突していない**ことを意味する。

**だから何が言えるか**：TEI の出荷物は、表が第一候補として提案する保存の型（識別子は `varchar`、text は `text`）とは違う選択を、28 箇所でしている。**しかしその選択はすべて表が「条件付きで意味を運ぶ」と分類している組であり、表が「そのまま保つ」と言っている組ではない。** 表と出荷物は矛盾していない。

**前の記録との関係**：前の記録は `reference/workspace` だけを測り「4箇所」と書いた。**それは全体の一部だった。** 全 22 件を測ると 5 件・28 箇所である。

## 4. この記録が言うこと / 言わないこと

**言う**
- 出荷している 22 Workspace のうち 5 件に食い違いがあり、合計 28 箇所（実測）。
- 種類は `int64`→`varchar`（22）と `varchar`→`text`（6）の2つだけ（実測）。
- 28 箇所すべて `declared-convention` で、`exact` は 0（実測）。

**言わない（未確認）**
- **出荷物の宣言を提案に合わせるべきか**は決めていない。著者の選択であり Owner の判断である。
- **`reference/` と `examples/` の外**（`internal/*/testdata`・`plan/evidence/*/fixture` など）の Workspace は測っていない。**出荷物として読者に案内される範囲だけを測った。**
- `int64` の識別子が実際に運用で困るかは測っていない（前の記録が先頭ゼロと区切りの挙動を測っただけである）。
- 実際の TEI の書き込み経路で `007` や `A-42` を書いたときの挙動は測っていない。

## 5. 後始末

DB は使っていない（読み取り専用コマンドのみ）。作業用 worktree は削除した。
