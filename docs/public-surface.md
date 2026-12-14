# 外から使える入口

この文書は、TEIの外にいる開発者が、自分のプログラムや道具からTEIを使うときに**現在公開されている入口は何か**を一度に示します。将来のSDKを約束する文書ではありません。いま何が使えて、何が使えないかを、利用の判断に必要な範囲で書きます。

## 結論

**現時点で、外部のGoプログラムから import して使えるSDKはありません。**

`go.mod` のモジュール名は `tei` で、外部のモジュールから参照する名前になっていません。製品の中核の型は `internal/` の下にあります（`internal/operations`、`internal/plugin`、`internal/semantic`、`internal/workspace` など）。`core/` は `internal/` の外にありますが、これは「外部利用のための公開面」として切り出したものではなく、コアとプラグインのサブプロジェクト化（[ADR-0033](../plan/adr/0033-core-and-plugin-subprojects.md)）の途中の配置です。

公開されている入口は、次の三つです。

| 入口 | 何ができるか | 状態 |
| --- | --- | --- |
| `tei` コマンド | 読み取り専用の操作（`validate`・`model catalog`・`inspect`・`trace` など）と、一部の構築・配備操作 | 動く。`tei commands` で公開している読み取り操作と引数を確認できる |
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

`tei commands` は**すべてのコマンドの一覧ではありません**。既定の `scope` が `selected-read-only-commands` の場合は、読み取り専用として公開している操作の一覧です。全dispatch語は `tei commands -all`（`tei.cli.discovery/v1`）と `tei command-catalog`（`tei.cli.command-catalog/v0`、名前空間・動詞・型付き出力・終了コード表）で読めます。各コマンドの引数は `tei <command> -h`、名前空間ごとの語の一覧は `tei help <namespace>`（例: `tei help plugin`）で確認してください。

補完は `tei completion bash|zsh|fish|powershell` が `tei command-catalog` から生成します。コマンド語・flag名・広告された閉じた値集合（`argumentValues`）を提案し、バイナリが受け付けない語は提案しません。`-flag=value` の1語形では `=` の後ろの値を同じ集合から提案します。先頭2語より深い名前空間綴り（`plugin package verify` など）の語・flag位置は、4 shellすべてが同じクエリAPIへ委ねます。ファイル引数は台帳が列挙しないため、クエリに答えが無い位置を各shell自身のファイル補完へ委ねます。プロセス境界しかない道具は `tei completion -complete <word> [-- <typed...>]` で同じ候補を1行1件で得られます。MCP参照Adapterは `-command-catalog` を渡すとtoolの説明・入力schema（`argumentConstraints` の型・最小・最大を含む）・応答schemaVersion・名前空間の一行説明を、Studioは `CommandPalette` でread-onlyコマンド面と名前空間説明を台帳から導出してbootstrapのコマンドパレットに表示します（#3420。Workbenchの補完接続は未実装）。MCPのusage errorはJSON-RPC errorの`data.failureCode`にCLIと同じ`INVALID_ARGUMENT`を載せます。

台帳の名前空間＋動詞の綴りもargvで受け付けます。`tei plugin lock` は `tei plugin-lock`、`tei database introspect` は `tei db-introspect` と同じコマンドです。台帳・help・補完・履歴の正本は平坦な名前のままで、名前空間だけを打って `-h` を付けると（`tei plugin -h`）その名前空間の一覧になります。

`tei shell -script <file>` は、`tei` のコマンドを並べた各行を同じバイナリで実行し、`-workspace`／`-application` を宣言が受理するコマンドへ補った上で、実行した行を `-history` に再生可能なscriptとして書き出します（#6920のbatch reference。UTF-8 BOM付きのscript/stdinも受け付けます。session server・読込みキャッシュ・対話clientは未実装）。

mainが追加した `plugin-package-sign`・`plugin-trust-directory`・`plugin-revocation-list` は、読み取り専用の正準文書作成・署名の入口として `tei commands`（v0 discovery）と台帳に載ります。`collection-save` は業務データを書く入口なので既定の discovery には載せず、`tei command-catalog` と `tei commands -all` に未広告command（effect: write）としてflags付きで載ります。

`tei dsl` はDSL Surfaceのread-only観測路です（P0-4、reference `tei-dsl-surface`）。`tei shell` はDSLの `:commands` を解釈しません。`tei dsl` は既定の `tei commands`（JSON契約）には載らず、`tei command-catalog` と `tei commands -all` に未広告commandとしてflags付きで載ります。`tei dsl` のCLI終了コードは上記の終了コード規約（0=満足、1=否定、2=引数・入力・source error）に従います。

終了コードはLinuxの慣行に合わせます。0は成功、1は実行できたが答えが否定（不成立・対象なし・staleなど）または実行時失敗、2は呼出し側のargv・入力・workspaceが使えない、3は定期検査がnot currentです。失敗時の `error.code` と終了コードの対応は `tei command-catalog` の `exitCodes` に一覧があります。

`tei -h` と `tei help` は全体のヘルプを標準出力へ出して終了コード0を返します（[#6612](https://github.com/hat47x/tei-platform/issues/6612)）。新しい作業領域を作る場合は `tei init -h` を参照してください。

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
- **「`tei commands` が全機能の一覧だ」**: 読み取り専用として公開している操作の一覧です。`effect: "read-only"` は正本の意味を変更しないことを示しますが、ファイルを一切書かないという意味ではありません。ファイルへの書き込みを避けるには `writeFlags` も確認してください。読み取り専用であることは、外部への情報開示が許可されていることを意味しません。
- **「MCP アダプタが製品の入口だ」**: 参照実装です。`internal/operations` を CLI と同じ形で呼ぶ薄い層で、第二の解釈や権限モデルを作りません。
- **「生成物を使うにはTEIが必要だ」**: TEIの共通Hostを前提としないことが設計方針です。外部でのビルド・保守の確認範囲は上記のとおりです。

## 将来

外部のGoプログラムから使えるSDKを出すかは、**決まっていません**。決まっているのは、CLI・MCP・HTTP API・Web・Desktopで共通の操作契約を使うという方針（[ADR-0048](../plan/adr/0048-shared-application-api-and-transport-adapters.md)、[#3419](https://github.com/hat47x/tei-platform/issues/3419)）です。SDKはその一つの入口になり得ますが、この文書はその約束をしません。

## 関連する文書

- [実行できる例](../examples/README.md)：手を動かして確かめる例
- [はじめてTEIを知る方へ](for-readers.md)：TEIが何を目指すか
- [全体構成](architecture.md)：現在の実装の構造
- [プラグインと配布一式](plugins.md)：プラグインを配布する単位として扱う仕組み