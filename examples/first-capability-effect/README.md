# 最初の機能の効果を宣言する例

この例は、機能（Capability）が「どの業務データをどう変えるつもりか」を宣言し、その意図がアプリケーションの操作へ届くところまでを、Goの開発環境だけで確かめるための最小の作業領域です。

[最初の意味変更を試す](../first-workspace/README.md)が意味の追加だけを扱うのに対して、この例は**操作の効果の宣言**を扱います。ただし、宣言を読めることと、実際にデータが変わることは別です。

## 何を確かめられるか

`capability intake.request.create { effect create intake.request }` という一行が、正本の意味定義にあります。この `effect create intake.request` は、依頼者が書いた**業務上の意図**です。データベースの表へ行を追加したことの証拠ではありません。

この例で確かめられるのは次の二つです。

1. `go run ./cmd/tei validate -workspace examples/first-capability-effect` が `ok` を返す。構文と意味の参照が通っている。
2. 参照ツールが、宣言された効果を `dataOperation: "create"` と `declaredData: "intake.request"` として読み取り、解決できた参照と未検証の項目を分けて返す。

## 構成

| ファイル | 内容 |
| --- | --- |
| `tei.workspace.yaml` | 管理するソースの起点 |
| `semantic/intake/request.tei` | `intake.request` の属性と、効果 `create` を宣言する `intake.request.create` |
| `applications/request-log/application.tei` | アプリケーション `request_log` と、利用する意味 `intake` |
| `applications/request-log/patterns/create-request.tei` | 機能を呼ぶ `command` の Pattern |
| `applications/request-log/realizations/create-request.tei` | Pattern を機能へ結ぶ実装の宣言 |

## 実行する

リポジトリのルートから実行します。

```sh
go run ./cmd/tei validate -workspace examples/first-capability-effect
```

期待する結果は `ok` と終了コード0です。警告は出ません。

次に、宣言した効果が読み取られることを確かめます。

```sh
go run ./tools/reference-standard-function-candidates \
  -workspace examples/first-capability-effect \
  -application request_log -pattern request_log.create_request
```

期待する結果の要点は次のとおりです。

```json
{
  "declaredData": "intake.request",
  "capability": "intake.request.create",
  "dataOperation": "create",
  "resolved": [
    "capability",
    "application-scoped-binding",
    "data-operation-link"
  ],
  "unverified": [
    "persistence",
    "provider-session",
    "current-authority",
    "target-command",
    "independent-database-read"
  ],
  "executable": false
}
```

`resolved` は参照が解決した項目、`unverified` は実行までに別に証明が要る項目です。**`executable` は常に `false`** です。この参照ツールは画面生成器でも、登録・更新を実行する基盤でも、権限の判定器でもありません。

## 変更して、効果の宣言が効くことを見る

作業領域を一時ディレクトリへ複製してから試してください。正本の例を直接書き換えると、次の確認が通らなくなります。

```sh
cp -R examples/first-capability-effect "$env:TEMP/tei-fce"   # PowerShellの場合
```

`semantic/intake/request.tei` の `effect create intake.request` を、存在しないデータを指す `effect create intake.unknown_request` に変えて、`validate` を実行します。

```text
semantic/intake/request.tei:8:12	error	UNKNOWN_SEMANTIC_CAPABILITY_EFFECT_DATA	capability intake.request.create has data effect for unknown semantic data intake.unknown_request
```

終了コードは1です。宣言した効果も、ほかの意味と同じく参照先の実在を要求されます。

次に、`effect` の行自体を消して `validate` と上の参照ツールを実行すると、検証は `ok` で通り、参照ツールの応答から `declaredData` と `dataOperation` が消え、`data-operation-link` が `unverified` へ移ります。**効果を宣言しないことと、効果が無いことは同じではありません。** 宣言が無ければ、TEIはその関係について何も述べません。

## この例で確かめられないこと

- データベースの表・列が作られたこと、行が追加されたこと
- 保存先のデータベースと接続先が決まったこと
- 現在の利用者に書込みの権限があること
- 画面が生成されたこと
- 保存したあとに別の経路で読み直したこと

これらは `unverified` に残ります。宣言した効果からこれらを確かめる作業は[#1127](https://github.com/hat47x/tei-platform/issues/1127)と[#1163](https://github.com/hat47x/tei-platform/issues/1163)の範囲です。

## 確認

```sh
go test ./tools/reference-standard-function-candidates -count=1
```
