# 外部プロセスとして動くプラグインの参照例

この例は、TEIの配備実行役（Deployment Executor）へ、OS上の子プロセスとして動くプラグインを接続し、標準入出力で一往復する最小の例です。Goの開発環境だけで動きます。データベースも外部サービスも使いません。

## 何を確かめられるか

1. プラグインを子プロセスとして起動し、配備の意図を標準入出力で渡せる。
2. 子プロセスが受け付けたことを `outcome` で返す。
3. 実行の境界が `boundary: "process"` になる。
4. 空白を含む一つの引数要素が、区切りで分割されずに子プロセスへ届く。

4 は重要です。`--tei-reference-marker=argv value preserved` という引数は空白を含むため、単純な文字列連結でコマンドを組み立てると `argv` と `value` に割れます。この例はそれが起きないことを確かめます。

## 何を確かめられないか

`outcome: "accepted"` は、実行役が受け付けたという通知です。外部の状態が期待どおりに整ったことの証明ではありません。この例は次のことを確かめません。

- 起動したプロセスを実行環境の再起動後や別の環境から再接続できること（プロセスIDを実行状態の識別情報として永続化していません）
- データベースやファイルなどの外部状態が変わったこと
- プラグインの成果物が署名され、検証されたこと

## 実行する

リポジトリのルートから実行します。補助プログラムを先にビルドし、そのパスを渡します。

```sh
go build -o "$env:TEMP/tei-reference-process-plugin.exe" ./tools/reference-process-plugin
go run ./examples/process-plugin -plugin "$env:TEMP/tei-reference-process-plugin.exe"
```

Unix系のシェルでは出力先を `/tmp/tei-reference-process-plugin` にしてください。拡張子は不要です。

期待する結果の要点は次のとおりです。

```json
{
  "outcome": "accepted",
  "message": "reference process accepted deployment intent; argv=--tei-reference-marker=argv value preserved",
  "pluginInvocation": {
    "pluginId": "tei.process.reference",
    "boundary": "process",
    "sandboxed": false
  }
}
```

`message` に空白を含む引数がそのまま現れていれば、引数の境界が保たれています。

## 読み方

| 項目 | 意味 |
| --- | --- |
| `executorId` | 実行役の識別子 |
| `attemptId`・`idempotencyKey` | 同じ依頼を二度実行しないための識別 |
| `outcome` | 実行役の判定。`accepted` は受け付けたことを示す |
| `externalRef` | 子プロセス側が返した参照。実行の完了を示すものではない |
| `pluginInvocation` | 実際に使われたプラグインの識別と、境界・隔離の指定 |

`pluginInvocation` の指紋（`descriptorFingerprint`・`pluginLockFingerprint`・`runtimePolicyFingerprint`）は、この例が固定文字列として持っている値です。プラグインの固定情報（Plugin Lock）から実際に解決した値ではありません。

## 関連する文書

- [M0.24 実プロセス 準拠確認](../../docs/conformance/process-runtime-m0.24.md)
- [M0.25 準拠確認（実行ファイルと引数）](../../docs/conformance/process-command-argv-m0.25.md)
- [実行中の処理を別の環境から引き継ぐ例](../runtime-reattach/README.md)
