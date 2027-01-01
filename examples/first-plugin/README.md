# 最初のプラグインを手で足す

この例は、TEIの作業領域に**プラグインの宣言を一つ足し、環境から選び、固定情報（Plugin Lock）と実行計画へ届くまで**を、Goの開発環境だけで確かめるための最小の作業領域です。データベースも外部の実行ファイルも使いません。

プラグインは、TEIでは業務上の意味ではなく、**機能の実装を配布する単位**です。この例が足すのは、`postgres` を扱える database-provider の宣言だけです。実際のPostgreSQLへ接続しません。

## 作るもの

```text
examples/first-plugin/
  tei.workspace.yaml
  semantic/memo/memo.tei                          … 業務の意味（メモ）
  databases/memo-core/database.tei                … データベースの宣言
  databases/memo-core/persistence/memo.tei        … 意味と表の対応
  plugins/tei-memo-store/1.0.0/plugin.tei         … 足すプラグイン
  environments/development/environment.tei        … プラグインを選ぶ環境
```

意味とデータベースの宣言は、プラグインとは独立しています。環境がプラグインを名指すため、プラグインを消すと環境の解決で止まります（手順4で確かめます）。

## 1. まず検証する

リポジトリのルートから実行します。

```sh
go run ./cmd/tei validate -workspace examples/first-plugin
```

`ok` と終了コード0を期待します。

## 2. プラグインが解決されていることを見る

```sh
go run ./cmd/tei plugin-resolve -workspace examples/first-plugin -environment development
```

応答の要点は次のとおりです。

```json
{
  "environment": "development",
  "plugins": [{ "id": "tei.memo.store", "version": "1.0.0" }],
  "capabilities": [{
    "plugin": { "id": "tei.memo.store", "version": "1.0.0" },
    "capability": { "kind": "database-provider", "id": "database.memo",
                    "databaseProviders": ["postgres"] }
  }]
}
```

環境が `plugin tei.memo.store ^1` と書いているので、メジャー版1のうちで宣言済みの `1.0.0` が選ばれています。

## 3. 実装を固定し、実行計画を作る

`plugin-lock` は、環境が使うプラグインの版と記述の照合値を固定します。

```sh
go run ./cmd/tei plugin-lock -workspace examples/first-plugin -environment development > /tmp/tei-lock.json
go run ./cmd/tei plugin-runtime-plan -workspace examples/first-plugin -environment development -plugin-lock /tmp/tei-lock.json
```

実行計画の要点は次のとおりです。

```json
{
  "environment": "development",
  "plugins": [{
    "plugin": { "id": "tei.memo.store", "version": "1.0.0" },
    "boundary": "in-process",
    "trust": "host-trusted",
    "artifact": {}
  }],
  "capabilities": [{ "boundary": "in-process", "leasePolicy": {} }]
}
```

`boundary: "in-process"` は、このプラグインが別プロセスではなく、呼出し元と同じプロセスで動くことを示します。宣言が `runtime builtin` だからです。

**`plugin-lock` の出力をファイルへ書くとき、BOM（バイト順マーク）を付けないでください。** PowerShell 5.1 の `Out-File -Encoding utf8` は付けます。付くと `plugin-runtime-plan` は `INVALID_PLUGIN_LOCK` で拒否します（実測）。

```powershell
# BOMを付けない書き方（PowerShell 5.1）
$lock = & .\tei.exe plugin-lock -workspace examples/first-plugin -environment development | Out-String
[System.IO.File]::WriteAllText("$env:TEMP\tei-lock.json", $lock, (New-Object System.Text.UTF8Encoding($false)))
```

## 4. プラグインを外すと何が起きるか

環境の `plugin tei.memo.store ^1` の行を消すと、プラグインは宣言されているが環境から選ばれていない状態になります。

```text
error	DATABASE_PROVIDER_PLUGIN_MISSING	environment development instance memo_core.dev provider postgres has no resolved database-provider plugin
```

終了コードは1です。`postgres` を提供するプラグインを環境が選んでいないため、データベースの接続先を決められません。

次に、環境の行を戻し、`plugins/tei-memo-store/1.0.0/plugin.tei` の `plugin tei.memo.store` を `plugin tei.memo.other` に変えます。

```text
error	PLUGIN_RESOLUTION_FAILED	environment development: no plugin tei.memo.store compatible with major 1
```

終了コードは1です。環境が名指すプラグインが存在しないため、推測で別のプラグインを選びません。

どちらも、作業領域を一時ディレクトリへ複製してから試してください。正本を直接書き換えると、手順1〜3が通らなくなります。

## 5. 同じ機能を提供するプラグインを二つ置くとどうなるか

`plugins/` の下に、`tei.memo.store` と同じ `database-provider database.memo` を提供する別のプラグインを置き、環境で両方を選ぶと、検証は次で止まります。

```text
error	DATABASE_PROVIDER_PLUGIN_AMBIGUOUS	environment development instance memo_core.dev provider postgres is provided by 2 resolved plugins
```

**同じ機能の候補が複数あるときは、読み込み順で選びません。** これはプラグインを足すときに最も踏みやすい失敗です。

## 6. プラグインを置く場所

プラグインの宣言は `plugin.tei` という固定の名前で、`plugins/` の下に置きます。既存の例は `plugins/<プラグイン名>/<版>/plugin.tei` という形です。

**版のディレクトリは必須ではありません。** `plugins/<プラグイン名>/plugin.tei` に置いても読み込まれ、検証は `ok` になります（実測）。ただし、同じ機能を提供する複数の版を並べる場合は、版ごとにディレクトリを分けてください。一つの `plugin.tei` が一つの版を宣言します。

`plugins/` の下で `plugin.tei` 以外の名前の `.tei` は読み込まれません。`workspace-files` の `readByLoader` が `false` になり、`validate` は `WORKSPACE_SOURCE_ROOT` の警告でその場所を示します（実測：`plugin.tei` を `notes.tei` へ改名すると警告が出て、環境からの解決は `PLUGIN_RESOLUTION_FAILED` で止まります）。置いたつもりの宣言がモデルに入っていないときは、`workspace-files` で `readByLoader` を確かめてください。

## 7. プラグインを足したあとに確かめること

```sh
go run ./cmd/tei validate -workspace examples/first-plugin
go run ./cmd/tei plugin-inventory -workspace examples/first-plugin -environment development
```

`plugin-inventory` は、宣言・環境での選択・解決の結果を一つの表にします。`confirmed: false` と `reasonCodes` の `grant-unverified`・`runtime-unverified` は、まだ確かめていないことを示します。**`resolved: true` は、機能が実際に呼び出せることの証明ではありません。**


### 能力を要求すると、解決がどう応えるか

**この例の宣言に一行足して、能力要求（`requires capability`）を試せます。** **私はこの Workspace の複製で4つの場合を実測しました** （**例そのものは変更していません**）。

```text
plugin tei.memo.store v1.0.0 {
    runtime builtin

    requires capability database-provider database.memo

    provides database-provider database.memo {
        provider postgres
    }
}
```

| 足した行 | `plugin-resolve` | `plugins[]` |
| --- | --- | --- |
| （足さない） | **`ok: true`** | **`tei.memo.store` 1件** |
| `requires capability database-provider database.memo`（**自分が提供する能力を自分が要求**） | **`ok: true`** | **`tei.memo.store` 1件** |
| `requires capability editor-intelligence editor.absent`（**誰も提供しない**） | **`ok: false`・`WORKSPACE_VALIDATION_FAILED`**（中に `PLUGIN_RESOLUTION_FAILED`） | **空** |
| `requires capability optional editor-intelligence editor.absent`（**optional で誰も提供しない**） | **`ok: true`** | **`tei.memo.store` 1件** |

**`validate` も同じ答えです。** 誰も提供しない必須の要求だけを `PLUGIN_RESOLUTION_FAILED` で拒否し、ほかの3つは `ok` です。

**「自分が提供する能力を自分が要求する」場合、解決は続きます** — **要求を満たす実装は自分自身であり、`plugins[]` は1件のままです。** **そして誰も提供しない必須の要求は解決全体を止めますが、`optional` を付けると「それなしで動く」という宣言になり、解決は続きます。**
## 8. プラグインのパッケージを、自分の手で書き出して確かめる

**この例の `plugins/tei-memo-store/1.0.0/plugin.tei` を入力にして、SB-1パッケージを実際に書き出せます。** **私はこの例の入力で実行し、`verified:true`・`written:true` と、書き出したバイト列の指紋を実測しました。**

入力は二つです。**どちらもこの例のディレクトリに置いてあります。**

```text
examples/first-plugin/
  build-catalog.json   … 構築を提供する側（provider）の宣言
  build-intent.json    … 何を構築するか（この例のプラグイン宣言を指す）
```

```sh
go run ./cmd/tei plugin-package-materialize \
  -build-intent examples/first-plugin/build-intent.json \
  -build-catalog examples/first-plugin/build-catalog.json \
  -out /tmp/tei-memo-store-package.json \
  -write=false
```

`-write=false` は**検証だけの dry run** です。`-out` のパスに書かずに、導出したバイト列を組み立てて確かめます。
`-write=false` を外すと実際に書き、**書いたファイルを読み直して照合**します（`verified`）。

**私が実測した応答（`examples/first-plugin` の入力・2026-12-06）:**

| 欄 | 実測値 |
| --- | --- |
| `bytesDigest` | `sha256:a9e1d5ec5e91185ec65dd9a7243c7cdd9dbcc868b0005b7ea4d8de357a7ddb53`（**dry run と実書き込みで同じ**） |
| `bytesLength` | **452** |
| `planFingerprint` | `b3fe4d6b385e1aeee52db7af4e9c74dc6e4c982cf84914bed98e42edc1b9ba91` |
| `definitionFingerprint` | `4dd64a6e4f2c16967c93df1d82f2480a0d6e66403f61f40b8a970da52fe2d303` |
| `verified` / `written` | **`true` / `true`**（`-write=false` では `written:false`） |

**書き出したパッケージ（452バイト）は、`formatVersion`・`plugin`（`tei.memo.store` v1.0.0）・`buildPlanFingerprint`・`pluginDefinitionFingerprint`・`definition` の5欄を持つ JSON でした。**

**`build-catalog.json` の `artifactDigest` は `sha256:1111…` の形のプレースホルダです。** **この例は構築を提供する側の実体を持たないため、`materialize` が確かめるのは「宣言から正規のバイト列を導出し、書いたものを読み直して一致すること」までです。**
**構築の実行そのものは確かめていません。**

## 振る舞い仕様（README駆動BDD）

この節は、§2の解決と§7の棚卸が**何を返し、何を主張しないか**を、実行可能な例で固定する。方法と限界は[README駆動BDD](../../docs/readme-driven-bdd.md)を参照する。次のコマンドで検査する。

```bash
go run ./tools/readme-bdd -readme examples/first-plugin/README.md
```

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| F1 | `development` 環境の解決は、宣言したプラグイン1件と、それが提供する `database-provider database.memo`（`postgres`）を返す | §2と§7の表の「足さない」行（2026-12-16実測: `result.environment: development`・`plugins[]` 1件・`databaseProviders: ["postgres"]`） |
| F2 | 棚卸は、宣言・環境選択・解決の三つを一行にまとめ、`confirmed: false` と `grant-unverified`・`runtime-unverified` を残す | §7の記述（2026-12-16実測: `scanState: complete`・`confirmed: false`・`reasonCodes` 2件・`totals` の五欄） |
| F3 | 棚卸は、導入・有効化・実呼出し・実効果を**扱わない**ことを欄として明示する（`resolved: true` を呼出し可能性と読ませない） | §この例で確かめられないこと（3番目の項目）と `notModelled`（2026-12-16実測: install・enable・invocation・effect を含む8値） |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "F1-development-resolves-one-provider",
  "constraint": "F1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "plugin-resolve", "-workspace", "examples/first-plugin", "-environment", "development"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "ok": true,
      "result": {
        "environment": "development",
        "plugins": [{"id": "tei.memo.store", "version": "1.0.0"}],
        "capabilities": [
          {
            "plugin": {"id": "tei.memo.store", "version": "1.0.0"},
            "capability": {"kind": "database-provider", "id": "database.memo", "databaseProviders": ["postgres"]}
          }
        ]
      }
    }
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "F2-inventory-keeps-the-unverified-gaps",
  "constraint": "F2",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "plugin-inventory", "-workspace", "examples/first-plugin", "-environment", "development"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "ok": true,
      "result": {
        "environment": "development",
        "scanState": "complete",
        "confirmed": false,
        "totals": {
          "pluginsDeclared": 1,
          "pluginsSelected": 1,
          "pluginsResolved": 1,
          "pluginsWithGaps": 1,
          "pluginsTotal": 1
        }
      }
    },
    "stdoutJSONArrayContains": [
      {
        "path": "result.rows",
        "match": {
          "pluginId": "tei.memo.store",
          "version": "1.0.0",
          "declared": true,
          "envSelected": true,
          "resolved": true,
          "reasonCodes": ["grant-unverified", "runtime-unverified"]
        }
      }
    ]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "F3-inventory-does-not-claim-invocation",
  "constraint": "F3",
  "kind": "boundary",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "plugin-inventory", "-workspace", "examples/first-plugin", "-environment", "development"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "result": {
        "notModelled": ["install", "enable", "init-failure", "optional-dependency", "retained-data", "invocation", "effect", "settings-version"]
      }
    },
    "stdoutContains": [
      "installation and the enabled setting are not modelled; a row does not mean enabled",
      "real invocation, current grant and real effect are outside this inventory",
      "resolved does not mean conformance-observed or owner-accepted"
    ]
  }
}
```

`F3` の `authorityLimits` 3文は、**棚卸が自分の主張しないことを自分で述べている**箇所である。`resolved: true` が返ることは、機能が呼び出せること・適合が観測されたこと・Owner が受理したことを意味しない。

§4・§5の失敗（環境から外す・同名提供元を二つ置く）は、**作業領域の複製と編集**を要するため、この節の形では置けない（リポジトリ内へ書く例は健康確認の実行後検査と衝突する）。それらは既存の Go 試験が担う。

## この例で確かめられないこと

- PostgreSQLへ接続し、SQLを実行したこと。この例の `provider postgres` は宣言だけです。
- プラグインの実装（実行ファイル・Wasm・ライブラリ）を**構築し、呼び出した**こと。**`plugin-package-materialize` で確かめられるのは、宣言から導いたパッケージのバイト列を書き、読み直して一致するところまでです**（節8）。**構築を提供する側の実体を実行したこと・成果物が呼び出せることは、この例では確かめていません。** この例のプラグインは `runtime builtin` です。
- 署名、権限の付与、隔離、配備。`plugin-inventory` は `grant-unverified` と `runtime-unverified` を残します。
- 到達点（`plan/NOW.md`）の受注の一変更が通ること。この例は別の業務（メモ）を使った、プラグイン宣言だけの練習です。

実行ファイルとして動くプラグインの例は[外部プロセスとして動くプラグイン](../process-plugin/README.md)を、構築まで含む参照実装は[プラグインの管理領域](../../plugins/README.md)を参照してください。

## 関連する文書

- [プラグインと配布一式](../../docs/plugins.md)：識別子の分け方、実装の固定、機能の解決、自己構築
- [プラグインの管理領域](../../plugins/README.md)：サブプロジェクトとしてのプラグイン
- [実行できる例](../README.md)：ほかの例と、その順序
