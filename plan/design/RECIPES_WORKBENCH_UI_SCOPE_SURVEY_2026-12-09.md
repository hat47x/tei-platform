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

## 4. この調査が示さないこと

- 画面の見た目・操作の設計（#6113、TEI_DESKTOP_PRODUCT_CONTRACT の担当）。
- Owner の意味受理（#3796）。
- 実Window/IPC の検証（Windows Stage2 の担当、#1824）。
