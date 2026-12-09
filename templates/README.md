# 案件を始めるためのテンプレート

このディレクトリは、TEIで新しい案件を始めるときに**複製して使い、そのまま `tei validate` が通る**作業領域のひな形です。文書の雛形（[仕様書テンプレート](../docs/spec-templates/README.md)）とは別で、こちらは`tei.workspace.yaml`と`*.tei`の実ファイルです。

## 三つのテンプレート

| テンプレート | 含むもの | 向いている用途 |
| --- | --- | --- |
| [minimal](minimal/README.md) | `tei.workspace.yaml` と意味定義1ファイル | まず `tei` の動きを確かめる。意味の追加と検証だけを試す |
| [with-database](with-database/README.md) | 意味・データベース・永続化・アプリケーション | 実テーブルへつなぐ前段。`desired-schema` でDDLを出す |
| [with-plugin](with-plugin/README.md) | 上に加えてプラグイン宣言と環境 | プラグインを選び、`plugin-lock`・`plugin-runtime-plan` まで通す |

どれも**外部の実行ファイル・データベース接続・認証情報を必要としません**。`go run ./cmd/tei validate` だけで検証できます。

## 使い方

**`tei init` が複製を兼ねます。** テンプレート名と作り先を渡すと、そのテンプレートのファイル一式を新しいディレクトリへ書き出します。書き出したまま `tei validate` が通ることは、`cmd/tei` の試験が確かめています。

```sh
tei init -template with-database -out /tmp/my-workspace
tei validate -workspace /tmp/my-workspace
```

```powershell
tei init -template with-database -out "$env:TEMP/my-workspace"
tei validate -workspace "$env:TEMP/my-workspace"
```

リポジトリの `templates/<名前>/` を直接複製しても同じものが得られます。この三つのディレクトリは [`embed.go`](embed.go) がGoの実行ファイルへ埋め込み、`tei init` はその埋め込みを書きます。**書き出したファイルが `templates/<名前>/` と同じバイト列であることを `cmd/tei` の試験が両方向で検査します**（`tei init` が古いひな形を書く、または`templates/` にだけ新しいファイルがある、というずれを防ぐため）。README.md はテンプレートの説明であり、作業領域へは書きません。

テンプレートを複製したら、`change-me` を自分の名前へ置き換えます。

置き換えるのは次の三つです。**すべてを一括で置換せず、一つずつ確かめてください。**

| 置き換えるもの | 場所 | 規則 |
| --- | --- | --- |
| `workspace: change-me` | `tei.workspace.yaml` | 任意の名前。パスから作られない |
| `namespace change_me` | `semantic/*.tei` の先頭 | 小文字と `_` のみ。`-` は使えない |
| `change_me.*` | 永続化・環境・プラグインの参照 | 名前空間を変えたら、参照側もすべて合わせる |

名前空間を変えたあとに `validate` が通らない場合は、`change_me` の残りを探してください。

```sh
grep -rn 'change_me' .
```

```powershell
Select-String -Path .\**\*.tei,.\**\*.yaml -Pattern 'change_me'
```

**置き換えの全体は実際に試してあります**（2026-12-03、Windows 11 / go1.27.0）。`with-database` を複製し、`change_me` と `change-me` を `acme` へ置換してから `tei validate` を実行し、`ok`（終了コード0）を確認しました。`README.md` は複製先に要りません。

## 検証する

リポジトリのルートから、テンプレートそのものを検証できます。**三つとも `ok` になることを、テンプレートを直すたびに確かめてください。**

```sh
go run ./cmd/tei validate -workspace templates/minimal
go run ./cmd/tei validate -workspace templates/with-database
go run ./cmd/tei validate -workspace templates/with-plugin
```

この三つの検証は `tools/repository-plan-check` の試験が固定しています（`templates_validate_test.go`）。テンプレートが壊れると、複製して使う人より先にCIが気づきます。

## テンプレートを増やすとき

- ディレクトリには必ず `README.md` を置き、この一覧の表にも一行足してください。一覧と実体のずれは試験が検査します。
- **`tei validate` が `ok` になることを確かめてから置いてください。** 検証できないひな形は、複製した人に最初の失敗を押し付けます。
- 外部の接続・認証情報を要求しないでください。接続が要る例は`examples/`へ置きます。

## 関連する文書

- [実行できる例](../examples/README.md)：動かして確かめる例
- [TEIを動かす](../docs/getting-started.md)：取得から動作確認までの手順
- [外から使える入口](../docs/public-surface.md)：CLI・MCP・生成物の関係
- [仕様書テンプレート](../docs/spec-templates/README.md)：文書のひな形