# CLI共通操作基盤の実測（2026-12-14）

- 位置づけ: P0-2（CLIコマンド体系・共通操作基盤）のうち、補完・自己記述・Studio/MCP投影・Shell入力の残課題を実装した記録。**未決事項は §6 に残す**。完了の主張ではない。
- branch: `feat/p0-2-convergence`（統合worktree `tei-wt-p0conv`）。merge時HEAD `e646962ed9`（`origin/main` `9d013fe4b9` をmerge、衝突0）。測定後のmain tipは `24a21aa89f`。
- 実装はworking treeにあり、**この記録の時点ではcommitしていない**。

## 1. 台帳の実測（実バイナリ）

`go build ./cmd/tei` のバイナリで、各入口の件数を数えた。

| 入口 | schemaVersion | scope | 件数 |
| --- | --- | --- | --- |
| `tei command-catalog` | `tei.cli.command-catalog/v0` | `all-dispatched-commands` | commands **126**、namespaces **17**、aliases **110**、exitCodes **134** |
| `tei commands -all` | `tei.cli.discovery/v1` | `all-dispatched-commands` | **126**（`acceptedCommands`と一致） |
| `tei commands` | `tei.cli.discovery/v0` | `selected-read-only-commands` | **62**（既定v0はbyte不変の試験あり） |

- 名前空間・動詞の分類が欠けたcommandは **0件**。台帳に無い名前空間を名乗るcommandも **0件**。
- 名前空間は17（`application`・`adoption`・`build`・`cli`・`database`・`deployment`・`dsl`・`external`・`governance`・`knowledge`・`model`・`operation`・`operations`・`plugin`・`rule`・`three-element`・`workspace`）。各IDに一行Summaryがある。

## 2. 自己記述と診断の実測

- `tei help model` のsummary行は `namespace: model — model reads: catalog, inspect, trace, view, graph`。修正前は区切りが `U+2001` と `E` の文字化けだった（`TestNamespaceHelpSummaryLineIsReadable` で固定）。
- `tei completion -complete 's' -- plugin package` は `sign` と `switch` を返す。`tei completion -complete '-' -- plugin package verify` は `plugin-package-verify` の受理flag（`-key`・`-out`・`-package`・`-publisher`・`-signed-at` など）を返す。`tei completion -complete '-format=j' -- view` は `-format=json` を返す（`-flag=value` の1語形）。
- 4 shellの生成scriptは、静的表で答えられない位置を、入力されたプログラム名（`${COMP_WORDS[0]}`／`${words[1]}`／`$program`）で `completion -complete` へ委ねる。`-flag=value` 形も同じクエリへ委ねる。
- `tei shell -script <UTF-8 BOM付き>` は先頭の `version -json` を実行し、BOMを未知の語として拒否しない（`TestShellAcceptsAUTF8BOMFromScriptOrStdin`）。`:` 行は従来どおりunknown command（exit 2）として拒否する（`TestShellDoesNotInterpretDSLCommands`）。

## 3. Studio/MCPへの投影

- Studio `internal/studiohost.CommandSurface` に `namespaceSummary`（`json:"namespaceSummary,omitempty"`）を追加。`catalog.Namespaces` のID一致でSummaryを引く。台帳に無いID・Summary空は空のまま。既存の `namespace`・surface名・schemaVersion・flagsは不変。
- MCP参照Adapterの `deriveToolDescription` に `Namespace: <id> — <summary>.` を追加。Summary空はIDだけ、namespace空は節を出さない。既存のresponse schemaVersion・required/optionalの文言は維持。
- usage errorはJSON-RPC errorの `data.failureCode` にCLIと同じ `INVALID_ARGUMENT` を載せる（既存 `TestArgumentErrorCarriesTheCLIFailureCode`）。
- Studio bootstrapのコマンドパレット: `assets/command-palette.mjs` のDOM非依存純関数（`groupSurfaces`・`filterSurfaces`・`surfaceAriaLabel`）が名前空間グループ・検索・表示ラベルを作り、`main.js` が `Call.ByName("main.StudioBridge.CommandPalette")` の配列を描画する。検索はcommand・surface・namespace・namespaceSummary・object・verbを大文字小文字無視で照合する。失敗時は `PALETTE_UNAVAILABLE` とだけ表示し、例外文を画面へ出さない。`client.mjs` はbyte-pinnedのため通さない。
- Workbenchの補完接続は未実装。`CommandPalette` はGo host APIのまま、`client.mjs` はbyte-pinnedのため `bridge_parity_test.go` の go-facing-only 分類に理由付きで載せた。READMEのメソッド数は30へ追従した。

## 4. 実行した試験（この環境）

| コマンド | 結果 |
| --- | --- |
| `go test ./internal/cliops ./cmd/tei -run '<P0-2の台帳・補完・shell・終了コード・名前空間>' -count=1` | **PASS**（cliops 2.2s、cmd/tei 108.8s。main merge後の最新） |
| `go test ./cmd/tei -run 'TestGeneratedCompletionScripts\|TestCompletionQueryAnswers\|TestInProcessCompletionAgrees' -count=1 -v` | **PASS**。zsh・fishは未インストールで **SKIP**（構文検査のみskip）、bash・PowerShellはPASS |
| `go test ./cmd/tei -run 'TestGeneratedCompletionScriptsSupportFileArguments\|TestCompletion\|TestInProcessCompletion' -count=1` | **PASS**（11.3s。4 shellのファイル補完fallbackを含む） |
| `go test ./internal/cliops -run 'TestComplete' -count=1` | **PASS**（1.5s。`TestCompleteEqualsFlagValue` を含む） |
| `go test ./cmd/tei -run 'TestGeneratedCompletionScripts\|TestCompletion\|TestInProcessCompletion' -count=1` | **PASS**（85.0s。`-flag=value` の4 shell fallbackと実バイナリを含む） |
| `go test ./cmd/tei -run 'TestEveryEntranceReadsTheSameCatalog' -count=1` | **PASS**（0.02s。`command-catalog`文書→Studio surface→補完→名前空間索引→aliasの一致） |
| `node --test "cmd/tei-studio/test/*.test.mjs"` | **PASS**（122 tests / 0 fail。新規palette 13件を含む） |
| `cd cmd/tei-studio; go test ./... -count=1` | **PASS**（18.3s。CommandPalette分類・README件数・palette UIの埋込みを含む） |
| `go test ./internal/studiohost -run 'TestReadOnlyCommandSurfaces\|TestStudioSurface' -count=1 -v` | **PASS**（13.8s、負例含む） |
| `go test ./tools/reference-mcp-readonly-adapter -run 'TestDerivedTool\|TestArgumentError\|TestAdapterRefuses\|TestToolListAgrees' -count=1` | **PASS**（68.3s） |
| `go test ./tools/reference-mcp-readonly-adapter -count=1 -timeout 30m` | **PASS**（238.0s。既定10分timeoutでは高負荷時に `TestToolListAgreesWithTheCLICatalog` 実行中に切れたため、30分で再実行して完走） |
| `go test ./tools/repository-plan-check -count=1` | **PASS**（main merge後 117.7s。最終文書のうちリンク・置換文字・非日本語形は下記の個別検査でも再確認） |
| `go test ./tools/repository-plan-check -run 'TestNoMarkdown\|TestMarkdownEncoding\|TestNoJapanese\|TestInternalAnchors\|TestReadmeLinks' -count=1` | **PASS**（8.5s、最終文書） |
| `go build ./cmd/tei` / `cd cmd/tei-studio; go build ./...` | **成功** |
| `gofmt -l`（cmd/tei・internal/cliops・internal/studiohost・MCP adapter） | 差分なし |

MCPの全packageは既定10分timeoutでは高負荷時に切れたが、30分timeoutで全件完走した。timeoutを成功として数えず、完走した再実行の結果だけをPASSとして記録する。

## 5. 他セッションとの連携

- `origin/main`（`13339156f6`）を統合branchへmerge（衝突0、merge commit `442f3789b9`）。新しい参照ツールを含め、P0-2焦点試験と台帳のdispatch被覆を再実行した。
- `origin/main`（`240c38d10b`）を統合branchへmerge（衝突0、merge commit `fd78cb0123`）。追加された`cmd/tei`試験を含め、P0-2焦点試験と台帳のdispatch被覆を再実行した。
- `origin/main`（`19052a3067`）を統合branchへmerge（衝突0、merge commit `d53f86ae6a`）。`command-catalog`文書を共有`cliops.Decode`で読み、Studio surface・補完・名前空間索引・aliasの一致を固定する `TestEveryEntranceReadsTheSameCatalog` を追加した。
- `feat/p0-3-plugin-cli-matrix`（tip `9c3a93865f`、Draft PR #8784）との `git merge-tree --write-tree` は **衝突0**。同branchが「P0-2統合時に必要」と名指した5 command（`collection-save`・`plugin-plan-recheck`・`plugin-package-sign`・`plugin-trust-directory`・`plugin-revocation-list`）は、本branchでplacementと宣言を持つ。同branchのworktreeは変更していない。
- `feat/p0-4-dsl-surface` は統合branchへmerge済み。`tei dsl` は未広告commandとして台帳・`commands -all`・補完に載り、終了コードはP0-2規約へ写す。

## 6. 委任の記録（能力評価と差し替え）

- 要求: `provider=crowllm`、`model=gpt-oss-120b-uncensored`、`reasoning_effort=high` の並列委任。
- 実測: このSessionで `list_subagent_models` は `crowllm` を **"LLM provider is not allowed for this Session"** と拒否した。プロファイルの `allowedModels` は新規Session向けで、開始済みSessionの許可リストには反映されない。したがって要求モデルは**利用できなかった**。
- 差し替え: 利用可能な `open-design-4/deepseek-v4.1-flash-eco`（reasoning high）へ3件を並列委任した（要求ロール＝独立実装・一次試験は維持）。
  - `comp-shell`: 4 shellの補完fallback。**途中で失敗し閉会メッセージなし**。残した変更をleadが引き取り、構文エラー修正・未追跡probe削除・試験追加・検証を実施した。
  - `namespace-proj`: Studio/MCPの名前空間投影。完了報告あり。leadが差分と試験を再確認し、Studioの赤2件を追加で修正した。
  - `studio-palette-ui`: Studio bootstrapのコマンドパレットと純関数・JS試験。完了報告あり。leadが差分を確認し、検索対象へ`object`を追加、Go/JS試験・ビルドを再実行した。実ブラウザー表示は未実施。
- 子は再委任していない。変更ファイル・実試験・未達は各報告とこの記録に残した。`crowllm` の要求モデルはこのSessionで利用できなかったため、次回も同一Sessionでは同じ制約が残る（新規Sessionではプロファイルの`allowedModels`が適用される）。
- 追加（2026-12-14、subagent_oss）: `claims-audit` と `completion-review` を並列委任した。`claims-audit` は「helpが105件」「`tei shell -c` が動く」と報告したが、leadの再実測では help usage は**126名**、`tei commands` は**62件**、`tei shell` に `-c` は無い（報告は不正確）。`completion-review` は**閉会メッセージなしで失敗**。leadが引き取り、生成scriptのadversarial確認で `-flag=value` の値補完欠落を発見し、共有`Complete`・4 shell・試験を追加した。
- 追加（同日、subagent_oss `equals-verify`）: `-format=j`→`-format=json`等の値補完は実測で一致。一方「bash scriptがCRLFで`bash -n`に失敗」「zsh/fishは生成されない」との報告は**leadの再実測で否定**した（生成scriptにCRは無く、zsh/fishも非空。失敗はWindowsの`bash`がWSLでWindowsパスを開けない既知の検査条件）。生成器の欠陥ではないため、修正せず検査条件の誤りとして記録する。

## 7. 未達・未確認（この記録で閉じない）

1. **WorkbenchのUI補完接続**: Studio bootstrapのコマンドパレットは実装・JS試験済み。Workbench（生成bundle）への補完接続と実ブラウザー/Wails webviewでの表示確認は未実施。
2. **補完の複数値形**: 語・flag・閉じた値・深い綴り・ファイル引数は4 shellで実装済み。複数値を一度に並べる形は未実装。
3. **`commands` 既定のv1切替**: `commands -all` はあるが、既定v0のbyte不変を維持している。consumer移行後に判断する。
4. **平坦名の版付き移行・非推奨化**: 未実装。名前空間綴りは追加の受理形。
5. **DSL Shellのsession server・読込みキャッシュ/指紋失効**: `tei shell` はbatch referenceのまま（#6920 B4）。
6. **P0-3/P0-4のbranch統合**: 本branchは読み取り専用の互換確認まで。他セッションbranchのpush/rebase/mergeはしていない。

## 8. 目的への対応（P0-2の受入）

| 目的の要素 | 実装・実測 |
| --- | --- |
| CLI体系 | `command-catalog` 126 command・17 namespaces・110 aliases・134 exit rules。`commands -all` 126、v0 62はbyte不変 |
| 論理名前空間・共通動詞 | `cliCommandPlacements`・`cliCommonVerbs`・別名解決。欠落0、重複綴りなし（試験） |
| 型付き入出力 | discovery record・`argumentValues`/`argumentType`/`argumentConstraints`・required/optional・schemaVersionを台帳から導出。MCP入力schemaとStudio surfaceが一致 |
| 自己記述 | `command-catalog`・`help <namespace>`・`commands -all`。summary行の文字化けを修正し回帰試験を追加 |
| 補完 | 4 shellの語・flag・閉じた値・副コマンド・深い名前空間綴り・ファイル引数。共有`cliops.Complete`とquery mode |
| 診断 | `cliExitCodeRules`（134行）と`TestEveryEmittedErrorCodeHasAnExitRule`。MCP `data.failureCode`。namespace helpの可読性試験 |
| Shell | `tei shell` のbatch実行・文脈default・履歴・BOM・stdin逐次・DSL `:` 境界 |
| Studio | `CommandSurface`（namespaceSummary含む）と`CommandPalette` host API、bootstrapのコマンドパレットUI・検索 |
| MCP | tool説明・入力schema・応答版・名前空間説明の台帳導出、usage errorの`failureCode` |
| 外部AI | `command-catalog` を読むだけで語彙・型・旗・終了コード・aliasが得られる |
| 入口共通 | `TestEveryEntranceReadsTheSameCatalog` が同じ文書からStudio surface・補完・名前空間索引・aliasの一致を固定 |
| 他セッション連携 | mainを3回merge（衝突0）、P0-4をmerge、P0-3 branchとmerge-tree衝突0 |
| 委任 | `crowllm`/gpt-ossはSession制約で不可。利用可能モデルへ3件を委任し、失敗分はleadが引き取った（§6） |

**結論**: 目的に列挙された能力（CLI体系・名前空間・共通動詞・型付き入出力・自己記述・補完・診断、Shell/Studio/MCP/外部AIの共通基盤）は、実装と実測で揃った。§7の1〜6はP0-2の外側にある拡張（Workbench、既定v1切替、版付き移行、DSL Shellのsession server、他branchの統合判断）であり、P0-2の受入を止める未達ではない。

