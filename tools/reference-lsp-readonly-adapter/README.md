# TEI read-only Language Server Adapter（参照実装）

TEI の既存の読み取り専用操作を、LSP（Language Server Protocol）クライアントから使えるようにする**最小の参照 Adapter** です。CLI と同じ `internal/operations` / `internal/workspace` を呼び、**第二の Parser・Validator・Source Index・Canonical 解釈を作りません**。既存操作の呼出しと LSP 表現への変換だけを行います（[全体構成](../../docs/architecture.md)、[#3400](https://github.com/hat47x/tei-platform/issues/3400)）。製品採用を決めたものではありません。

## 動かす

```bash
go build -o /tmp/tei-lsp ./tools/reference-lsp-readonly-adapter
/tmp/tei-lsp -workspace reference/workspace
```

標準入出力で LSP を話します。base protocol は `Content-Length: N\r\n\r\n` に続く JSON-RPC 2.0 の本文です。`-workspace` は**必須**で、起動時に固定します。クライアントから任意の解析パスを受け取ることはありません。

要求の例（各メッセージは `Content-Length` で枠取りします）:

```text
initialize                     -> capabilities・serverInfo・positionEncoding: "utf-8"
initialized                    -> 通知。何もしない
textDocument/didOpen           -> version と本文をメモリに保持し、publishDiagnostics を送る
textDocument/didChange         -> より新しい version だけ受理し、publishDiagnostics を送り直す
textDocument/didClose          -> メモリから破棄する
textDocument/definition        -> 位置を含む Reference のうち role=="definition" を Location で返す
textDocument/references        -> 同じ Subject の全出現を Location 配列で返す（includeDeclaration を尊重）
textDocument/documentSymbol    -> ファイルが宣言する Subject ごとに DocumentSymbol を返す（使っているだけの名前は含めない）
textDocument/hover             -> 位置の Subject の InspectSubject 結果を markdown のコードブロックで返す
textDocument/completion        -> 直前の識別子を接頭辞として、宣言済み Subject ID を前方一致で返す（上限100件）
shutdown                       -> result: null
exit                           -> 終了コード 0
```

## 呼ぶ既存操作

| 用途 | 呼ぶ操作 |
| --- | --- |
| 診断（保存済み Workspace。構文エラーを含む） | `operations.ValidateWorkspace` → `operations.WorkspaceValidationReportFrom` の `Diagnostics[].Sources[]`。構文エラーは `LoadForValidation` の `*workspace.SourceErrors` が `ValidateWorkspace` 内で `PARSE_ERROR` として同 report に投影されたもので、Adapter は追加の構文解析をしない |
| definition / references / documentSymbol | `workspace.Load` + `workspace.BuildSourceIndex` の `References` |
| hover | `operations.InspectSubject` |
| 補完 | `operations.CatalogWorkspace` の `Entries[].Subject`（宣言済み ID の一覧。自前の記号表を作らない） |
| ファイル本文（位置→Subject の対応） | `workspace.ReadSource` |

診断は `ArtifactPath` が該当ファイルのものだけを publish します。該当ファイルに何も無ければ**空配列**の publishDiagnostics を送り、クライアントが古い診断を消せるようにします。

## 位置の扱い（重要）

**この実装は LSP 3.17 に従い `positionEncoding: "utf-8"` を宣言します。** `capabilities.positionEncodingProvider: true` と `InitializeResult.positionEncoding: "utf-8"` を返すため、宣言を尊重するクライアントは位置を **utf-8（バイト）基準**として扱い、非 ASCII を含む行でも正しく整列します。有効な UTF-8 ではバイト列のオフセットがそのまま utf-8 の符号単位になります。

- `sourceindex.Position` は 1 始まりで、`Column` は**直前の LF の次のバイトを 1 とするバイト数**です。Adapter はこれを LSP の 0 始まりへ単純に 1 引いて変換します（`rangeToLSP`）。
- クライアントから来る `position.character` は**行頭からのバイト数**として解釈します（`byteOffsetAt`）。行末を超える `character` はその行末へ丸めます。
- 宣言を無視して UTF-16 のコード単位で位置をやり取りするクライアントでは、非 ASCII（日本語・絵文字など）を含む行で**位置がずれます**。この Adapter は UTF-16 への変換を行わないためです。この「宣言を無視するクライアント」の場合の整合は検証していません。

## 入力の扱い

- URI は `file://` 形式です。Windows のドライブレター（`file:///D:/...`）も扱います。
- **Workspace 外の URI は無視**します（didOpen ではメモリに保持せず診断も送らず、definition/references 等では空を返す）。
- didOpen / didChange の `version` は**単調増加のみ受理**します。保存済み version 以下の didChange は捨て、テキストも状態も変えず、診断を再送しません（古い要求で文書が巻き戻らないようにするため）。
- 広告する同期は `textDocumentSync: 1`（Full）です。範囲付き（インクリメンタル）の変更は適用せず、最後の全文を保ちます。位置ベースの合成を自前で解釈しないためです。
- **`initialize` より前の要求は `-32002`（ServerNotInitialized）で拒否**します。LSPが定めた順序規則です。設定を読む前に答えを返すと、クライアントが「サーバが設定を見た」と誤解するためです。
- **未知のメソッドは `-32601`（MethodNotFound）で答え**、プロセスを落としません。
- **未知の通知（`workspace/didChangeConfiguration`、`$/cancelRequest` など）は応答せず無視**します。通知に応答を返すとプロトコル違反になるためです。

## 境界（主張しないこと）

- **未保存バッファの意味解析はしません。** 診断・definition・references・documentSymbol・hover は、すべて**保存済み Workspace の読み取り**に基づきます。didOpen/didChange の本文は version 管理と、補完の接頭辞を切り出すためだけにメモリに保持し、意味の解析には使いません。編集中の未保存内容に対する意味の答えは返しません。
- **補完は「宣言済み Subject ID の接頭辞一致」だけです。** 位置の直前の識別子（ASCII 英数字・`_`・`.`・`-`）を接頭辞として、`operations.CatalogWorkspace` が返す宣言済み ID を前方一致で絞ります。空の接頭辞では何も返しません。上限は 100 件です。`kind` は `documentSymbol` と同じ写像（`symbolKindFor`）を使うため、同じ Subject 種別について二つの答えが食い違うことはありません。**意味・型に基づく補完、文脈を絞った候補の順位付け、候補の自動適用は実装していません。**
- **Code Action・Workspaceへの書込み・自動適用は実装しません。** `textDocument/rename` は改名の**計画**を返すだけで、WorkspaceEdit は返しません。書いてよいかは、Workspace の外の一時コピーで CLI と同じ検証をして `applicable` と `refusal` で答えます。開いている本文が保存済みと違う間と、対象が BOM 付きの場合は、計画を返さずエラーにします。
- **DAP（Debug Adapter Protocol）は扱いません。**
- **製品採用を示しません。** これは入口の最小形を実測するための参照実装です。
- **Java/C# などの実クライアント統合は検証していません。** 検証したのは本リポジトリのテストと、stdio で直接駆動した実バイナリだけです。
- **位置符号化は `utf-8` のみを宣言します。** LSP 3.17 の `positionEncodingProvider` と `positionEncoding: "utf-8"` で宣言し、バイト基準の位置（= 有効な UTF-8 では utf-8 の符号単位）をそのまま返します。UTF-16 への変換は行いません。宣言を無視して UTF-16 位置を送るクライアントとの整合は検証していません。

## テスト

`*_test.go` が次を検査します。

- **フレーミング**（`framing_test.go`）: 1 バイトずつの分割読み、複数メッセージの連続、`Content-Length` のヘッダ大小文字、`Content-Length` 欠落・非数値の拒否、不正フレームの後に処理を続けること、shutdown→exit で `result: null` と終了、バッチ・`id: null` の拒否。
- **version 単調性**（`version_test.go`）: 古い version の didChange が診断を再送せず、文書を巻き戻さないこと。未 open の文書への didChange を無視すること。
- **位置変換**（`position_test.go`）: マルチバイト日本語・絵文字・CRLF・LF でバイト基準のオフセットになること。1 始まり→0 始まりの変換。
- **initialize の位置符号化宣言**（`serve_integration_test.go` の `TestInitializeDeclaration`）: `capabilities.positionEncodingProvider == true` と `positionEncoding == "utf-8"` を返すこと。
- **実 Workspace 結合**（`serve_integration_test.go`）: `../../reference/workspace` を使い、initialize→didOpen(`semantic/sales/order.tei`)→definition→references→documentSymbol→hover を流す。期待値は `workspace.Load` + `workspace.BuildSourceIndex` を直接呼んで作る（CLI 子プロセスは使わない）。Workspace 外 URI の無視と、`file://` のドライブレター・パーセント符号化も含む。
- **診断**（`diagnostics_test.go`）: `semantic/sales/validation.tei` の warning が位置付きで出ること。きれいなファイルでは空配列を送ること。
- **補完**（`completion_test.go`）: 接頭辞一致で候補を絞ること、空の接頭辞で 0 件になること、上限 100 件を超えないこと、`../../reference/workspace` に対して `sales.order` が候補に含まれること。

```bash
go test ./tools/reference-lsp-readonly-adapter/ -count=1
```

## 実測した範囲

- `gofmt -l`・`go vet`・`go test` が通ること。
- 実バイナリをビルドし、`initialize`→`didOpen`（UTF-8 バイト列）→`definition`→`shutdown`→`exit` を stdio で流し、`publishDiagnostics` が返ることを確認した（[下記](#実測記録)）。
- 確認したのは**このリポジトリのテストとローカル実行**だけです。実 Host・認可・開示範囲・UTF-16 クライアントとの整合は検証していません。

## 実測記録

`reference/workspace` に対し、実バイナリで次を観測しました（2026-12-02、ローカル Windows）。

- `initialize` は `positionEncoding: "utf-8"` と `capabilities.positionEncodingProvider: true` を返し、あわせて `textDocumentSync: 1`・`definitionProvider`・`referencesProvider`・`documentSymbolProvider`・`hoverProvider`（および `general.positionEncodings: ["utf-8"]`）を返す。
- 保存済み `semantic/sales/validation.tei` を didOpen すると、`RULE_PHYSICAL_ENFORCEMENT_UNDECLARED` の warning（severity 2）が **7:12–7:48（1 始まり）/ 6:11–6:47（LSP 0 始まり）** の範囲で publish された。
- `semantic/sales/order.tei` の `sales.order`（7 行目の `Order` 識別子）で `textDocument/definition` を呼ぶと、その宣言位置（6:5–6:10、0 始まり）が返った。

これらは**この参照実装に対するローカル実行の結果**であり、製品の正式な LSP 契約、実 Host、認可、外部送出を示しません。
