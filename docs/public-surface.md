# 外から使える入口

この文書は、TEIの外にいる開発者が、自分のプログラムや道具からTEIを使うときに**現在公開されている入口は何か**を一度に示します。将来のSDKを約束する文書ではありません。いま何が使えて、何が使えないかを、利用の判断に必要な範囲で書きます。

## 結論

**現時点で、外部のGoプログラムから import して使えるSDKはありません。**

`go.mod` のモジュール名は `tei` で、外部のモジュールから参照する名前になっていません。製品の中核の型は `internal/` の下にあります（`internal/operations`、`internal/plugin`、`internal/semantic`、`internal/workspace` など）。`core/` は `internal/` の外にありますが、これは「外部利用のための公開面」として切り出したものではなく、コアとプラグインのサブプロジェクト化（[ADR-0033](../plan/adr/0033-core-and-plugin-subprojects.md)）の途中の配置です。

公開されている入口は、次の三つです。

| 入口 | 何ができるか | 状態 |
| --- | --- | --- |
| `tei` コマンド | 読み取り専用の操作（`validate`・`model catalog`・`inspect`・`trace` など）と、一部の構築・配備操作 | 動く。`tei commands` が読み取り専用の30件を返す |
| MCP の参照アダプタ | MCP のクライアントから、同じ読み取り操作を呼ぶ | 参照実装（[`tools/reference-mcp-readonly-adapter`](../tools/reference-mcp-readonly-adapter/README.md)）。製品採用は未決定 |
| 生成される成果物 | TEIの宣言から作る実行ファイル・Web・プラグインのパッケージ | 一部が動く。TEI共通Hostを必要としない構成を目指す。外部でのビルド・保守の確認範囲は成果物によって異なる |

## `tei` コマンドを外部から使う

端末・CI・生成AIの道具から呼ぶ場合の入口です。JSON を返す操作は、結果の形と `schemaVersion` を持ちます（[CLI JSON出力の契約](../plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md)）。

```bash
go build -o tei ./cmd/tei
./tei version -json
./tei commands
./tei validate -workspace reference/workspace -json
```

`tei commands` は**すべてのコマンドの一覧ではありません**。`"scope": "selected-read-only-commands"` と表示され、読み取り専用として選んだ30件を返します。この30件は `model catalog` のようにサブコマンドを数えるため、最上位のコマンド名としては25種類です。`usage:` の行が並べる66件のうち、44件はこの一覧に現れません（`deployment-*`・`self-build`・`three-element`・`scenario` など）。

`-h` を付けたサブコマンドは usage を標準出力へ出して終了コード0を返します（例：`tei validate -h`）。ただし `tei -h` と `tei help` は**全体のヘルプを出さず**、`unknown command` で終了コード2になります（[#6612](https://github.com/hat47x/tei-platform/issues/6612)）。

## 自分のプログラムから使う

**Goのプログラムから `import` する方法は、いま提供されていません。** 次のいずれかを使います。

1. `tei` を子プロセスとして起動し、JSON を受け取る。もっとも安定した経路です。
2. MCP のクライアントから、参照アダプタを経由して呼ぶ。
3. 生成された成果物（実行ファイル・Web・プラグイン）を、自分のアプリケーションに組み込む。

1 の場合、結果の `schemaVersion` を確認し、`ok` と終了コードの両方を見てください。`ok:true` でも警告が残ることがあります。2 は参照実装であり、製品としての採用は決まっていません。3 は、TEI独自の共通Hostを必須としない構成を目指します（[ADR-0043](../plan/adr/0043-target-native-artifacts-without-tei-host.md)）。外部ビルド・保守の確認範囲は次節を参照してください。

## 生成物を外部の案件で使い続ける

TEIの共通Hostなしで実行できること、生成したソースを別の案件で通常の開発環境からビルドできること、TEIを使わずにそのソースを修正・検証できることは、それぞれ別の確認事項です。

正値を判定するGoの規則を生成する例では、TEIのリポジトリ外の新しいモジュールで、標準ライブラリだけを使ったビルド・試験・vetが確認されています（[#5787](https://github.com/hat47x/tei-platform/pull/5787)）。これは生成する規則のパッケージについての結果であり、WebやAPI全体の外部ビルドや保守を保証するものではありません。参照APIに残る内部パッケージへの依存は[#6963](https://github.com/hat47x/tei-platform/issues/6963)で解消を進めています。案件固有の変更を維持した再生成や、TEIを離れた後の修正・再導入についても、利用する成果物ごとに確認する必要があります。

## よくある誤解

- **「`core/` が公開パッケージだ」**: `core/` は `internal/` の外にありますが、外部向けの安定した API として設計されたものではありません。互換性の約束もありません。
- **「`tei commands` が全機能の一覧だ」**: 読み取り専用の30件です。書き込みを伴う操作や、製品到達点に無い操作は載りません。
- **「MCP アダプタが製品の入口だ」**: 参照実装です。`internal/operations` を CLI と同じ形で呼ぶ薄い層で、第二の解釈や権限モデルを作りません。
- **「生成物を使うにはTEIが必要だ」**: TEIの共通Hostを前提としないことが設計方針です。外部でのビルド・保守の確認範囲は上記のとおりです。

## 将来

外部のGoプログラムから使えるSDKを出すかは、**決まっていません**。決まっているのは、CLI・MCP・HTTP API・Web・Desktopで共通の操作契約を使うという方針（[ADR-0048](../plan/adr/0048-shared-application-api-and-transport-adapters.md)、[#3419](https://github.com/hat47x/tei-platform/issues/3419)）です。SDKはその一つの入口になり得ますが、この文書はその約束をしません。

## 関連する文書

- [実行できる例](../examples/README.md)：手を動かして確かめる例
- [はじめてTEIを知る方へ](for-readers.md)：TEIが何を目指すか
- [全体構成](architecture.md)：現在の実装の構造
- [プラグインと配布一式](plugins.md)：プラグインを配布する単位として扱う仕組み