# AELを自分のGoリポジトリへ適用する

AELは、Goリポジトリの構成・依存関係・実装規約・設計制約を一つのJSON宣言に書き、機械で照合する仕組みである。この文書は、TEIの外にある自社のGo資産やPluginモジュールに適用するための最小手順を、TEI自身の宣言と混ぜずに示す。宣言の項目の意味は[AELによる構成の宣言と検査](ael.md)を正とする。

## 前提

- 対象は単一のGoモジュール（`go.mod`が1つ）です。自前の`go.mod`を持つ下位の樹は、後述の`nestedModules`で個別に列挙します。
- 検査器はTEIのcheckoutから`go build`して使います。対象リポジトリにTEIの依存を足す必要はありません。

```sh
git clone <tei-platform> tei-platform
(cd tei-platform && go build -o /tmp/tei ./cmd/tei)
```

## 1. 最小の宣言を書く

対象リポジトリの`ael/architecture.ael.json`（ファイル名は任意）に、まず所有と層だけを書きます。`module`は必須ではありませんが、**書くと別リポジトリを誤って検査したときに拒否**されます。

```json
{
  "version": "tei.ael/v0",
  "name": "acme-orders",
  "module": "example.com/acme-orders",
  "roots": ["."],
  "components": [
    {"id": "app", "layer": "entry", "paths": ["cmd", "app"], "description": "実行入口と画面"},
    {"id": "core", "layer": "core", "paths": ["core"], "description": "共有される型と識別子"},
    {"id": "domain", "layer": "domain", "paths": ["internal"], "description": "業務の実装"}
  ],
  "dependencies": {
    "layers": [
      {"id": "entry", "mayDependOn": ["core", "domain"]},
      {"id": "domain", "mayDependOn": ["core"]},
      {"id": "core", "mayDependOn": []}
    ]
  }
}
```

- 全パッケージが**ちょうど一つの**`components[].paths`に属する必要があります。すべての`.go`を含むディレクトリをどれか一つが覆うように書きます。
- 層に書かない向きのimportは`AEL_FORBIDDEN_DEPENDENCY`になります。層で表せない一対だけを`dependencies.allowedEdges`に`from`・`to`・`reason`付きで書きます。
- 依存が許されるのは、層の`mayDependOn`にある層名か、`allowedEdges`の対だけです。同じ構成単位の内側は常に許されます。

## 2. 実行して読む

```sh
/tmp/tei ael check -root . -declaration ael/architecture.ael.json -format text
```

text出力は、判定したモジュール・パッケージ数・規則数を出し、`scope`で実際に読んだ範囲を示します。

```
ael check: root=. declaration=ael/architecture.ael.json
module=example.com/acme-orders
packages=42 components=3 rules=6 findings=0 errors=0 warnings=0
scope: roots=. files=180 build-tagged-skipped=2 nested-modules=1 excluded-directories=0
nested-modules-not-scanned: tools/probe
status: clean
```

**`clean`は「宣言した規則に、走査した範囲で反する指摘がない」という意味**であり、範囲の外を合格と言っていません。`scope`の`nested-modules-not-scanned`、`filesExcludedByBuildConstraints`、`scope.excluded`を見て、判定から外れたものは既存のテスト・CI・別の検査へ引き継ぎます。

## 3. 必要な規則だけ足す

| やりたいこと | 宣言 |
| --- | --- |
| 特定のimportを禁止する | `constraints`の`forbidden-import`（`importPrefix`、`includeTests`、`includeGenerated`） |
| 特定の記号（`os.Exit`など）を禁止する | `constraints`の`forbidden-symbol` |
| パッケージコメントやテストファイルの有無を求める | `conventions`（`package-documentation`、`test-file-presence`） |
| 名指したテスト/コマンドを検証条件にする | `verifications`（`test-presence`、`command`） |
| 自前`go.mod`を持つ下位の樹を検査対象にする | `nestedModules`にディレクトリを列挙する |

構成単位のパスの内側に未列挙の入れ子モジュールがあると、宣言が所有を主張しているのに読んでいない樹として警告 `AEL_NESTED_MODULE_NOT_SCANNED` が出ます。`nestedModules`へ追加するか、その樹を構成単位の`exclude`へ入れてください。

`verifications`の`command`は、`verify`でのみ実行されます。`verify`は宣言したargvを`-root`で実行するため、信頼できる宣言だけを使ってください。`check`はビルドもテストも実行しません。

## 4. CIへ組み込む

`check`は終了コードで判定できます。0が違反なし（警告のみを含む）、1が`-fail-on`以上の指摘、2が引数・宣言・読み取りの失敗です。

```yaml
- name: AEL check
  run: |
    /tmp/tei ael check -root . -declaration ael/architecture.ael.json -format text
```

宣言を変更せずに規則を変える手段はありません。規則を緩める編集は、その理由を宣言の`reason`かレビュー記録に残してください。

## 5. 段階的に広げる

一度にTEIの宣言を写さないでください。まず`components`と`layers`だけで`clean`にし、次に実際に守りたい禁止を`constraints`へ足し、最後に`verifications`を足します。規則を足すたびに、現在のソースがなぜその規則を満たすのかを説明できることを確認します。説明できない規則は、負債を隠す規則になります。

## 適用できない範囲

- Markdown、ワークフロー、JSON、SQL、CSSなどの非Go資産は検査しません。文書・CI・データの規約は既存のそれぞれの検査が持ちます。
- 既定のビルド条件に含まれるファイルだけを読みます。ビルド制約で除外されたファイルのimportと記号は検査しません。
- 入れ子モジュールは`nestedModules`に列挙したものだけを読みます。列挙しない樹は`scope.nestedModules`に残ります。
- `clean`は、生成物が実際に動くこと、テストが通ること、依存が配布物に同梱されることを意味しません。それらは既存のテスト・CI・成果物検査が持ちます。