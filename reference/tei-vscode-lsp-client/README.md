# TEI read-only LSP client for VS Code（参照実装・E1）

TEIの読み取り専用Language Server（[`tools/reference-lsp-readonly-adapter/`](../../tools/reference-lsp-readonly-adapter/README.md)）へVS Codeから接続する、**最小の参照クライアント**です。段階E1（実IDEでの接続確認）の実装にあたります。設計は[既存開発環境への統合設計](../../plan/design/EDITOR_IDE_LANGUAGE_SERVICE_AND_LEGACY_PROJECT_ADOPTION_2026-12.md)の§2・§3を参照してください。

この拡張は**輸送路**です。VS Codeの言語クライアントとサーバの間をつなぐだけで、診断・索引・解釈を自前で持ちません。表示されるものはサーバが答えたものです。

## 動かす

### 1. サーバを用意する

```bash
go build -o /tmp/tei-lsp ./tools/reference-lsp-readonly-adapter
```

### 2. 拡張をビルドする

```bash
cd reference/tei-vscode-lsp-client
npm install
npx tsc -p .
```

`vscode-languageclient` は依存に含めています。`node_modules/` と `out/` は追跡しません。

### 3. 設定する

VS Codeの設定で次を指定します。

| 設定 | 意味 |
| --- | --- |
| `tei.lsp.workspace` | **必須**。TEI Workspaceの絶対パス。サーバはこのパスを起動時に固定し、外の文書は扱わない |
| `tei.lsp.serverPath` | `tei-lsp` 実行ファイルの絶対パス。設定するとこれを起動する（推奨） |
| `tei.lsp.sourceRoot` | `go run` で起動する場合のリポジトリのチェックアウト。`serverPath` を設定した場合は不要 |

`tei.lsp.workspace` が空のときは設定エラーとして報告します。空のWorkspaceで起動すると、サーバは何も読めずに全要求へ空を返し、**「モデルが空」と「設定していない」の区別がつかなくなる**ためです。

### 4. 拡張を読み込む

```bash
code --extensionDevelopmentPath=<このディレクトリ> <Workspace>/semantic/order.tei
```

`.tei` と `.tei.md` を開くと起動します。

## 実測した範囲（E1）

二つの検査を、実在の `code`（1.148.0）バイナリに対して実行します。

### その1：拡張がエディタ内で**起動する**（`e1_activation_check.py`）

隔離した user-data / extensions ディレクトリで実エディタを起動し、`.tei` ファイルを開き、**エディタ自身が書くログ**から起動を確認します。

```text
server built: tei-lsp.exe
log lines mentioning the extension: 1
    2026-12-04 01:59:09.141 [info] ExtensionService#_doActivateExtension hat47x.tei-readonly-lsp, startup: false, activationEvent: 'onLanguage:tei'
activation lines: 1
extension-host errors: 0
PASS: VS Code activated hat47x.tei-readonly-lsp on a .tei file
      (activationEvent: 'onLanguage:tei') with no extension-host error
```

`activationEvent: 'onLanguage:tei'` は、`.tei` を開いたことで拡張が実際に有効化されたという**エディタ側の記録**です。判定はこのログ行で行い、推測しません。`vscode-languageclient` が出す `url.parse()` の DeprecationWarning は、拡張の読み込み失敗ではないため除外しています（含めると毎回誤検知になる）。

### その2：拡張が解決するコマンドが**答える**（`e1_editor_check.py`）

```text
stage A: code --list-extensions exit: 0
stage A: launch exit: 0
stage B: resolved command: go ['run', './tools/reference-lsp-readonly-adapter'] ...
server exit: 0 | initialize answered: True | diagnostics: 1
    PARSE_ERROR {'end': {'line': 6, 'character': 8}, 'start': {'line': 6, 'character': 0}}
PASS
```

- **stage A**：実VS Codeが拡張パッケージを受け付け、起動できること。
- **stage B**：拡張が実際に解決する起動コマンド（`src/command.ts` の `resolveServerOptions` を同じTypeScriptからコンパイルしたもの）を**そのまま実行**し、`initialize` に答え、構文エラーのあるファイルに対して**位置付きの診断**を返すこと。診断0件で通らないよう、入力には意図的にパースエラーを入れてある（きれいなWorkspaceだと「診断の経路が壊れていても0件で通る」ため）。

### この検査が見つけて直したバグ

`go run ./tools/...` はカレントディレクトリからパッケージを解決するため、cwdにWorkspaceを渡すとサーバが起動しませんでした。チェックを入れる前は「コマンド文字列がそれらしい」だけで通っていました。修正後は `sourceRoot`（リポジトリ）をcwdにし、`command.ts` の試験でも `cwd != workspace` を固定しています。

## 確かめていないこと

- **画面に診断が描画されること**。拡張がエディタ内で起動したこと（エディタのログ）と、拡張が解決するコマンドが位置付きの診断を返すこと（stdio）は確かめた。**その診断がVS CodeのUIに実際に表示されることは、画面を見ていないため未確認**である。
- **段階E2（改名・Code Action・未保存バッファの診断）**。このクライアントは読み取り専用で、サーバも書込みを持ちません。
- **UTF-16でしか話せないクライアントとの整合**。サーバは `positionEncoding: "utf-8"` を宣言します。宣言を尊重しないクライアントでは非ASCII行で位置がずれ、その場合は未検証です。
- **Eclipse LSP4E等、VS Code以外のクライアント**。
- **製品採用**。これは入口の最小形を実測するための参照実装です。

## 試験

```bash
npx tsc -p .
node --test extension.test.mjs
python e1_editor_check.py       # stage A/B: 実エディタが受け付け、解決コマンドが答える
python e1_activation_check.py   # 実エディタ内で拡張が起動する（ログで判定）
```

`extension.test.mjs` は10件で、VS Codeを起動せずに次を固定します。

- 空のWorkspaceは設定エラーであり、既定値で補わないこと
- `serverPath` と `sourceRoot` のどちらも無ければ起動しないこと
- `go run` のcwdが**Workspaceではなくリポジトリ**であること（上で見つけたバグの回帰）
- 位置変換がASCII・マルチバイト・絵文字でUTF-8バイト数になること

## ファイル

| ファイル | 役割 |
| --- | --- |
| `src/command.ts` | 純粋関数（起動コマンドの解決、位置の単位変換）。VS Codeに依存しない |
| `src/extension.ts` | VS Codeへの配線。`vscode` を import するため単体試験の対象外 |
| `extension.test.mjs` | `src/command.ts` の試験 |
| `e1_editor_check.py` | 実 `code` バイナリが拡張を受け付けること、解決コマンドが診断を返すこと |
| `e1_activation_check.py` | 実エディタ内で拡張が起動したことをエディタのログで確認する |
