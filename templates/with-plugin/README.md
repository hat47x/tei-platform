# with-plugin — 意味・表・プラグインを一つに

[minimal](../minimal/README.md) と [with-database](../with-database/README.md) に加えて、**プラグインの宣言と、それを選ぶ環境**を持ちます。`plugin-resolve`・`plugin-lock`・`plugin-runtime-plan` まで通せます。

## 含むもの

```text
with-plugin/
  tei.workspace.yaml                               sources: [semantic, databases, plugins, environments]
  semantic/note.tei                                namespace change_me / data Note（属性2つ）
  databases/note-core/database.tei                 database note_core
  databases/note-core/persistence/note.tei         persist note_core.note（表 public.notes）
  plugins/note-store/1.0.0/plugin.tei              plugin change_me.note.store（database-provider）
  environments/development/environment.tei         environment development（プラグインを選択）
```

## 使い方

```sh
go run ./cmd/tei validate -workspace templates/with-plugin
go run ./cmd/tei plugin-resolve -workspace templates/with-plugin -environment development
```

実装を固定して実行計画を作る場合。

```sh
go run ./cmd/tei plugin-lock -workspace templates/with-plugin -environment development > /tmp/tei-lock.json
go run ./cmd/tei plugin-runtime-plan -workspace templates/with-plugin -environment development -plugin-lock /tmp/tei-lock.json
```

## 確かめられること

- `tei validate` が `ok` を返す（実測：終了コード0）
- `plugin-resolve` が `change_me.note.store 1.0.0` を解決し、`database-provider database.note` を返す（実測：`plugins=1`）

## 確かめられないこと

- **プラグインの実装を構築・呼び出していません。** `runtime builtin` の宣言だけで、成果物を持ちません
- 実際のPostgreSQLへの接続。`provider postgres` は宣言だけです
- 署名、権限の付与、隔離、配備

## plugin-lock の出力をファイルへ書くときの注意

**BOMを付けないでください。** PowerShell 5.1 の `Out-File -Encoding utf8` は BOM を付け、`plugin-runtime-plan` が `INVALID_PLUGIN_LOCK` で拒否します。

```powershell
$lock = go run ./cmd/tei plugin-lock -workspace templates/with-plugin -environment development | Out-String
[System.IO.File]::WriteAllText("$env:TEMP\tei-lock.json", $lock, (New-Object System.Text.UTF8Encoding($false)))
```

## 次に進む

プラグインを宣言から書き足す流れは[最初のプラグインを手で足す](../../examples/first-plugin/README.md)に、仕組みの説明は[プラグインと配布一式](../../docs/plugins.md)にあります。