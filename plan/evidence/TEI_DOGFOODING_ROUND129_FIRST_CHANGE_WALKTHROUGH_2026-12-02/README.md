# docs/first-change.md の公開手順を、そのままの形でCLIから試した（2026-12-02、第129ラウンド）

- 判定: **欠陥は見つからなかった。** 手順0〜4はそのまま動き、DB要求も明示されていた
- 前段: [第128ラウンド](../TEI_DOGFOODING_ROUND128_ENTRY_HELP_2026-12-02/README.md)
- 状態: **前ラウンドで実装した入口ヘルプが `tei validate -h` を例に挙げていることは、この手順と矛盾しない。**

## 1. 目的

未使用の面 **「最初の一変更」の公開手順**を、ドキュメントのコマンドを**そのまま**打って検証した。手順書が実CLIと食い違っていないかを見るためである。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `d00f97bb9`（`origin/main`） |
| CLI実行物 | `sha256:43fc6b97f71fd4fdf58f5a5ed4f8cfbaf95c0dd5cbae0284a457b4af01f783e6` |
| Workspace | `reference/workspace` の複製（`TEI_FIRST_WORKSPACE`） |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測

### 手順0: DDLの生成

```bash
./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql
```

**exit 0・1428 bytes・stderr 空。** ドキュメントの行をそのまま実行できた。

### 手順2: 明細の読み（DBが必要）

```bash
./tei view -workspace "$TEI_FIRST_WORKSPACE" -application order_entry \
  -pattern order_entry.order_lines -environment development \
  -input order_id=1001 -format json
```

`TEI_VIEW_PG_DSN` を設定せずに打つと:

```json
{"schemaVersion":"tei.cli.view/v0","ok":false,
 "error":{"code":"VIEW_EXECUTION_FAILED",
          "message":"TEI_VIEW_PG_DSN must be set outside the Workspace"}}
```

**これは欠陥ではない。** ドキュメントの「用意するもの」（`:9`）が PostgreSQL と `psql` を必須と明記し、`:13` で `export TEI_VIEW_PG_DSN=...` を手順0の先頭に置いている。**DB要求が事前に宣言されており、黙って合成の行へ落ちない。**

### 手順1: 規則の追加

ドキュメントの指示どおり、`unit-price.tei.md` を `semantic/sales/` へ複製。

### 手順4: 検証

```bash
./tei validate -workspace "$TEI_FIRST_WORKSPACE"
```

**exit 0・error 0件**（warning は継続中の contract についての既知の3件）。**追加した規則が載った作業領域が valid である。**

### 追加した規則が Workspace に見えているか

`workspace-files` の出力に `unit-price` が1件現れる。

## 4. 前ラウンドの入口ヘルプとの整合

前ラウンドの入口ヘルプは例として `tei validate -h` を挙げている。`validate` はこの手順の**手順4**で使うコマンドであり、**矛盾しない。**

## 5. NOT RUN

- 手順2 の `view`（`TEI_VIEW_PG_DSN` 未設定のため）。**DB要求自体は検証した。**
- 手順5 の第一Web（実Chromeと`go run`を要する）。
- 実PostgreSQL、実Chrome。

## 6. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**（gpt-6.2-astra）: usage limit で未取得（`try again at 6:45 PM`）。**委任結果は事実として使っていない。**

## 7. 位置付け

**「ドキュメントの手順を、そのままの形でCLIから試した」回**である。手順0・1・4はそのまま動き、**DBを要する手順2はDB要求を事前に宣言していた。** 初回利用者が黙って合成の行へ落ちる口は無かった。

**一方で「`workspace-files` のファイル件数が0」という形の違い**は、出力形を読み解く必要があり、**前ラウンドで学んだ「JSONの形を数える前に確かめる」教訓がここでも効いた**（件数の取り方が `files` ではなく別名だったため、`unit-price` の直接言及で確認した）。
