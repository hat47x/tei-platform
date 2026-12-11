# 調査記録: Workbench 画面と `tei recipes` の接続範囲（2026-12-09）

- 対象: 標準Recipeの構成状態投影（[設計](STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md)）を Studio の Workbench 画面に表示するための、**次の増分の範囲の確定**
- 位置づけ: **実装済みコードの静的調査**。UI要素の実装はこの記録では行わない。
- 実行HEAD: 最新 main（`2bf2f3bf2`、`ViewRecipes` を含む）の worktree で `reference/tei-studio-workbench` のソースを静的読取り

## 1. 確認したこと

`reference/tei-studio-workbench` の実コードが、`StudioBridge` のどのメソッドを実際に呼んでいるかを、ソースの静的読取りで確定した。

| 層 | 状態 |
| --- | --- |
| Go Host（`internal/studiohost`） | **`ViewRecipes` 実装済み**（#7800）。既存の `ViewOperationSurface` と同じホスト境界（allowlist解決、一つの導出の読み取り） |
| Go Bridge（`cmd/tei-studio/main.go`） | **`ViewRecipes` 登録済み**（read-onlyの6つ目）。exposure分類も `"read projection"` で登録済み |
| JS port（`assets/client.mjs`） | **`viewRecipes` 名前付き**（17操作の1つ）。bridge_parity の検査対象 |
| Workbench UI（`main.ts` ほか） | **未接続**。次の4操作だけを呼んでいる: `observeXead`・`inspectSubject`・`validateWorkspace`・`catalogWorkspace` |

実測方法: `reference/tei-studio-workbench/*.ts` の `client!.` 呼び出しを全列挙（`observeXead`, `inspectSubject`, `validateWorkspace`, `catalogWorkspace` の4つのみが出現）。`viewApplication`・`viewPattern`・`viewPackage`・`settingsProjection`・`viewRecipes` の**投影系の呼び出しは Workbench に一つも存在しない**。

## 2. この調査が示すこと

- **ホスト経路は整備済みで、画面の接続は別の作業**である。`ViewRecipes` を足した #7800 は Go↔JS port の契約までで、Workbench のUI要素は含んでいない。
- **投影系のUI要素は、`recipes` に限らずまだ一つも存在しない**。`ViewOperationSurface`・`ViewApplicationScreen` といった既存の投影も `assets/main.js`（`OPERATION_CALLS` 経由）から呼ばれるもので、Workbench の `main.ts` からではない。したがって「recipes を画面に出す」は、**投影系UI要素の最初の実装**として他の投影と共通の形を選ぶ判断を含む。
- **境界は契約に既に書かれている。** `rank` は被覆順であって業務優先でも実行許可でもないこと、絞った報告の順位はフィルタの範囲内の数であることは、ホスト経路の試験（#7800）で固定済み。UI要素はこれを**表示の仕方**で保つ必要がある。

## 3. 次の増分の範囲（確定）

1. **投影系UI要素の共通形を先に決める**（`ViewRecipes` 単独で先に実装しない）。既存の `OPERATION_CALLS` 経由（`main.js`）と、Workbench `main.ts` からの直接呼出しのどちらの形に揃えるか。
2. **`ViewRecipes` の表示要素**: Dataごとの `state`・`unreached` の理由・`proposals` の被覆順（`rank` と `basis` の範囲語を画面にも出す）。
3. **表示の境界**: `usable` を実行許可として読ませない文言、`rank` を業務優先と読ませない文言を、画面にも載せる。
4. **実Windowでの受入**は Windows Stage2 の担当範囲（#1824）で、本増分では実ブラウザーのsmokeまで。

## 3.5 範囲の実行状況（2026-12-09追記）

確定した範囲のうち、次までが実装・検収済みである。

| 範囲 | 状態 | 根拠 |
| --- | --- | --- |
| 1. 投影系UI要素の共通形 | **済** — `cmd/tei-studio/assets/recipes-display.mjs`（`RECIPES_CALL` + 純関数 `planRecipes`）。`operation-form.mjs` と同じ形（ホストメソッド名と読み解く純関数）を選び、Workbench `main.ts` からは読み解く純関数を使う形に揃えた | #7887、独立Expected 16件 |
| 2. `ViewRecipes` のホスト経路 | **済** — `internal/studiohost/recipe_view.go`（`ViewRecipes`、read-onlyの6つ目）。exposure分類 `"read projection"`。CLI と同じ規則の投影を返す | #7800、実CLIとの同一読みを実DB Workspace（stock-ledger・shop-catalog）でも固定（#7955・#8005） |
| 3. 表示の境界 | **済（ソースと試験の範囲）** — セクションの冒頭に `usable` は実行許可ではない / `rank` は被覆順で業務優先ではない / 順位の数は範囲内の数 を載せ、`readRecipesReport` が規則の封筒を検査する | Workbench セクション（`index.html`・`presentation.ts` の `readRecipesReport`） |
| 4. 実ブラウザーのsmoke | **済** — Workbench セクションを static composition の閉包に載せ（settings-design-view と同じ new-pin flow、section前fixtures で古いpinを自分の bytes で修飾）、CI の browser smoke（`generated-current-workbench-browser`・`server-build`）が green で受入 | #7909（20/20 checks） |
| 実Windowでの受入 | **未実施** — Windows Stage2 の担当範囲（#1824） |  |
| 実DB受入 | **済（読み取り専用投影の範囲）** — 実PostgreSQL 17.12 の使い捨てDBで、実Workspace（stock-ledger・shop-catalog）に対して実DB受入試験が PASS、同じ実Workspaceで `tei recipes` の読みと決定性を実測 | `plan/evidence/RECIPES_REALDB_ACCEPTANCE_2026-12-09/`（#7929/#7938） |

次に残る範囲は、**実Windowでの受入（#1824）**と**Owner の意味受理（#3796/#5862）**である。

## 3.6 依存解消の実測（2026-12-10追記）

確定した範囲の実装中に、main-level の依存破損を根因から解消した。W3（操作面の規則が宣言 `command` と `human-gated` を返すようになった）に対して Studio 画面側の語彙が追随しておらず、`planOperationSurface` が未知の語を検出してパネルが「導出結果」に到達できないため、browser smoke 2検査が落ちていた。実応答の実測で根因を確定し、`operation-form.mjs` の語彙に `command`・`human-gated` を追随させ（`WRITE_KINDS` は変えない — command の効果は未解決）、交差検査の静的盲点（宣言操作IDは `candidate.kind` 変数で組み立てられリテラル読み取りに見えない）を塞いだ。#8098、独立Expected 追加4件。

## 4. この調査が示さないこと

- 画面の見た目・操作の設計（#6113、TEI_DESKTOP_PRODUCT_CONTRACT の担当）。
- Owner の意味受理（#3796）。
- 実Window/IPC の検証（Windows Stage2 の担当、#1824）。
