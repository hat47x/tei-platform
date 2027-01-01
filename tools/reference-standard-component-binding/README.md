# 標準業務部品の意味的バインディング 参照CLI

状態: #2507 / #1127 / #2506 に関連する設計用の参照実装。製品のDSL・loader・Plugin選択・実行許可を確定しない。同じ解決は製品CLI `tei standard-bindings` からも呼べる（[`cmd/tei/cli_standard_bindings.go`](../../cmd/tei/cli_standard_bindings.go)）。この参照CLIはfixtureと独立Expectedを保つために残す。

## 確かめること

プラグインが宣言した標準業務部品（ログイン・組織・ワークフロー・ジョブ）を、案件の Application が持つ Semantic Data の属性へ結び、項目群・Context・標準機能の注入が宣言だけで解決できるかを読み取ります。実装は [`internal/standardcomponent`](../../internal/standardcomponent/README.md) にあります。

このCLIは:

- Workspace を読み、`standardcomponent.Resolve` を一度呼ぶ。
- 部品カタログと Application の結合宣言を JSON で入力する。
- レポートを JSON で返し、`unresolved` の Application が無く診断0件なら終了コード 0、それ以外は 1 を返す。`partial`（optional項目だけ未結合）は必須項目とContextが揃っているため0側である。
- 引数・読込みの失敗は 2 で、レポートを出さない。

プラグインの選択・導入・実行、Semantic の受理、DB 接続、Effect の確認は行いません。`injected` は設計上の項目・Context の解決であり、実行許可ではありません。

## 実行

ルートから:

```sh
go run ./tools/reference-standard-component-binding \
  -workspace tools/reference-standard-component-binding/testdata/workspace \
  -components tools/reference-standard-component-binding/testdata/components.json \
  -bindings tools/reference-standard-component-binding/testdata/bindings.json
```

`-pretty=false` で1行のJSONにできます。

## fixture

`testdata/workspace` は4つの semantic namespace（`auth`、`org`、`workflow`、`job`）と Application `case_workbench` を持ちます。`testdata/components.json` は4つの標準業務部品、`testdata/bindings.json` はそれらを同じ Application に結ぶ宣言です。すべての required 項目を実在の属性へ結び、login と job は `database-alias` と `clock`、workflow は `principal` を宣言します。organization の `semantic-scope` は Application の `SemanticUses` から解決されます。

fixture の期待値は宣言から独立に書いています（4 ApplicationBinding、8 standard function、診断0件）。実装を変えて期待と合わなくなった場合は、実装ではなく根拠を確認します。

## 試験

```sh
go test ./tools/reference-standard-component-binding
go vet ./tools/reference-standard-component-binding
```

fixture の正常系、login の項目・Context の実体、存在しない bindings ファイルの usage error、未知フラグを固定します。

## 未実装

- Plugin 定義・Environment の選択結果と部品カタログの実行時照合
- 部品の版を Plugin Lock とは別の意味契約として固定する手段
- 実 Provider の値・実 Effect・実行権限の確認

Workspaceの `standard-components`/`standard-bindings` source rootと、製品CLI `tei standard-bindings` の既定経路は実装済みです。この参照CLIはJSON入力と独立Expectedを保つために残しています。
