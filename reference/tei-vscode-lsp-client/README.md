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

三つの検査を、実在のエディタに対して実行します。

### その1：エディタが持つ診断と、定義への移動を、エディタ自身に聞く（`run-in-editor.mjs`）

`@vscode/test-electron` で**本物のVS Codeを起動し、拡張ホストの中で試験を走らせ**、エディタのAPIで**実際に保持しているもの**を読みます。E1の中心です。

```text
E1-EDITOR-INFO extensionFound=true active=true folders=...\editor languageId=tei serverPath=...\tei-lsp.exe
E1-EDITOR-PASS diagnostics=1 code=RULE_PHYSICAL_ENFORCEMENT_UNDECLARED range=6:11-6:47
E1-EDITOR-PASS definition=...\reference\workspace\semantic\sales\order.tei:6:5-6:10
E1-EDITOR-PASS: the editor holds the diagnostic the TEI server published, and navigation through the editor reaches the declaration
```

二つの経路を、**別々**に確かめています。

- **診断**：`vscode.languages.getDiagnostics` が返す配列を読む。TEIサーバが返した診断が**実エディタの診断コレクションに入っている**ことを意味する。「サーバが答えた」（stdio）でも「拡張が起動した」（ログ）でもなく、エディタが保持している。
- **定義への移動**：`vscode.commands.executeCommand("vscode.executeDefinitionProvider", uri, position)` を呼ぶ。これは利用者が「定義へ移動」を押した時と同じ道を通る。返ってきた `Location` が `sales.order` の宣言位置を指すことを確かめる。

対象はリポジトリ自身の `reference/workspace`（読み取り専用。**この検査はそこに何も書かない**）。診断は `RULE_PHYSICAL_ENFORCEMENT_UNDECLARED`（既知のwarning）、定義は `semantic/sales/order.tei` の `sales.order` 宣言。

### その2：拡張がエディタ内で**起動する**（`e1_activation_check.py`）

隔離した user-data で実エディタを起動し、`.tei` を開き、**エディタが自分で書くログ**から起動を読む。

```text
ExtensionService#_doActivateExtension hat47x.tei-readonly-lsp, startup: false, activationEvent: 'onLanguage:tei'
activation lines: 1 / extension-host errors: 0
```

### その3：拡張が解決するコマンドが**答える**（`e1_editor_check.py`）

```text
stage B: resolved command: go ['run', './tools/reference-lsp-readonly-adapter'] ...
server exit: 0 | initialize answered: True | diagnostics: 1
    PARSE_ERROR {'end': {'line': 6, 'character': 8}, 'start': {'line': 6, 'character': 0}}
```

### これらの検査が見つけて直したもの

検査を実際に動かしたことで、**動かない原因が4つ**見つかりました。いずれも「コマンド文字列がそれらしい」「拡張が受け付けられた」だけでは見えなかったものです。

| 見つかったこと | 直した内容 |
| --- | --- |
| `go run ./tools/...` はカレントディレクトリからパッケージを解決するため、cwdにWorkspaceを渡すと起動しない | `sourceRoot` をcwdにし、`cwd != workspace` を試験で固定 |
| テスト用エディタで `ELECTRON_RUN_AS_NODE=1` が継承され、VS Codeが素のNodeとして起動して全フラグを拒否する | ランチャーでこの環境変数を消す（エージェント環境が設定している場合がある） |
| `@vscode/test-electron` は自前の user-data を使うため、そこへ書いた `settings.json` が読まれず設定が空になる | 開くフォルダ内の `.vscode/settings.json` に書く |
| `vscode-languageclient` v12 は VS Code ^1.91.0 を要求するが、試験が 1.90.0 を固定していた | 試験の版と `engines.vscode` を 1.91.0 に揃える |

## 確かめていないこと

- **references・documentSymbol・補完を実エディタで読むこと**。定義への移動は実エディタ経由で確認済みだが、残る三つの能力はサーバ単体の試験までである。
- **人間の目にどう見えるか（下線の色・余白・折返し）**。診断がエディタの診断コレクションに入ったことはエディタのAPIで確かめたが、**スクリーンショットで描画を確認したわけではない**。描画の良し悪しは別の受入である。
- **段階E2（改名・Code Action・未保存バッファの診断）**。このクライアントは読み取り専用で、サーバも書込みを持ちません。
- **UTF-16でしか話せないクライアントとの整合**。サーバは `positionEncoding: "utf-8"` を宣言します。宣言を尊重しないクライアントでは非ASCII行で位置がずれ、その場合は未検証です。
- **Eclipse LSP4E等、VS Code以外のクライアント**。
- **製品採用**。これは入口の最小形を実測するための参照実装です。

## 試験

```bash
npm run compile
node --test extension.test.mjs   # 10件。VS Codeを起動しない
npm run test:editor              # 実VS Codeの拡張ホストで、エディタが診断を持つことを確認（約2分）
python e1_editor_check.py        # 実エディタが受け付け、解決コマンドが答える
python e1_activation_check.py    # 実エディタ内で拡張が起動する（ログで判定）
```

`test:editor` は初回に約130MBのVS Codeを `.vscode-test/` へ取得します（`.gitignore` 済み）。`ELECTRON_RUN_AS_NODE` が設定された環境でも動くよう、ランチャーがこれを消してから起動します。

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
| `src/e1-editor.test.ts` | 拡張ホスト内で走る試験。`vscode.languages.getDiagnostics` でエディタの保持する診断を読む |
| `run-in-editor.mjs` | `@vscode/test-electron` で実VS Codeを起動し、上の試験を走らせる |
| `extension.test.mjs` | `src/command.ts` の試験 |
| `e1_editor_check.py` | 実 `code` バイナリが拡張を受け付けること、解決コマンドが診断を返すこと |
| `e1_activation_check.py` | 実エディタ内で拡張が起動したことをエディタのログで確認する |
