# CLIコマンド体系・共通操作基盤（P0-2）

- 状態: **実装（2026-12-14）**。台帳・補完・終了コード表を実装し、実バイナリで確認した。MCPの入力schema・説明・失敗符号とStudioのread-onlyコマンド面は台帳から導出し、bootstrapのコマンドパレットが表示する。4 shellすべてが静的表で答えられない位置を共有クエリまたは自前のファイル補完へ委ね、Studio/MCPへ名前空間の一行説明も投影する。平坦な語彙の改名、Workbenchの補完接続、`commands`既定v1切替は未実装（§5）。
- 関連: [#6920](https://github.com/hat47x/tei-platform/issues/6920)（CLIシェルとCLI単独の価値）、[#1158](https://github.com/hat47x/tei-platform/issues/1158)（共通アプリケーションAPI、[ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md)）、[#6961](https://github.com/hat47x/tei-platform/issues/6961)（出力の封筒・失敗コードと終了コード・一覧）。
- 実装: `cmd/tei/cli_command_system.go`、`cmd/tei/cli_command_system_test.go`、`cmd/tei/cli_commands.go`、`cmd/tei/main.go`、`cmd/tei/cli_result.go`。

## 1. 目的

TEIのCLIは100を超えるコマンド語を持つ。DSL Shell（#6920）・Studio・MCP Adapter（ADR-0048）・外部AIが同じ操作を呼ぶには、**語彙・入出力の型・失敗符号・終了コード・補完候補**が一つの台帳から読めなければならない。台帳を入口ごとに複製すると、`tei` が受け付けない語をシェルが補完し、MCPの失敗符号とCLIの終了コードが食い違う。

この設計は、既存の封筒（`tei.cli.*/v0`、`ok`/`result`/`error.code`）を**唯一の型付き契約**として維持し、その上に「どの語がどの名前空間・動詞に属し、どの終了コードで終わるか」を一つの導出台帳として置く。新しい第二のAPI・第二のPlugin Registry・第二のCLIを作らない。

## 2. 決めたこと

### 2.1 台帳は導出する（手書きしない）

`tei command-catalog`（`tei.cli.command-catalog/v0`、`scope: all-dispatched-commands`）が機械可読な台帳である。

| 台帳の欄 | 導出元 |
| --- | --- |
| `commands[].name` | `acceptedCommands`（dispatchが実際に受け付ける語） |
| `commands[].advertised` / `effect` / `jsonContract` / `schemaVersion` / flag名 | `commandCatalog()` の discovery 記録 |
| `commands[].subcommands`（`model`・`three-element`） | `commandCatalog()` の `model *` 記録と `threeElementSubcommands` |
| `commands[].namespace` / `object` / `verb` | `cliCommandPlacements`（この設計で宣言。網羅性は試験で固定） |
| `exitCodes[]` | `cliExitCodeRules`（唯一の終了コード表） |

語を足す実装者は `acceptedCommands` と dispatch を直せば台帳へ自動で載る。分類（名前空間・動詞）だけを宣言する。台帳が dispatch からずれたら `TestCommandSystemCoversTheDispatchSurface` と既存の `TestAcceptedCommandsMatchDispatch` が落ちる。

台帳の文書型・終了コード表・decode/lookup は `internal/cliops` が持つ。CLIは台帳を組み立てるだけで、二つ目の型定義や二つ目の終了コード表を置かない。MCP参照Adapterの一致試験は `cliops.Decode` と `cliops.LookupCommand` で台帳を読み、Studio/DSL Shellが将来同じ入口を使える。

台帳は受理する名前空間の綴りを `aliases`（`{"words":["plugin","lock"],"command":"plugin-lock"}`）として advertise する。DSL Shell・外部AIは placement から綴りを再導出しなくてよく、補完もこの表から作る。

台帳の問い合わせは `-namespace`・`-verb`・`-advertised`・`-command` で `commands[]` だけを絞れる。`-command` は canonical 名（`validate`・`model catalog`）と受理済みの名前空間綴り（`plugin lock`）のどちらも受け、入れ子の command は親entryの `subcommands` を一つに絞って返す。`namespaces`・`exitCodes`・`completion` は絞らず全体を残し、`filters` に絞った条件を返す。DSL Shell・外部AIが全件を読まずに名前空間だけ・command一件だけを引けるようにするためで、未知の名前空間・commandは exit 2 で閉じた集合を名指す。

### 2.2 名前空間と共通動詞

名前空間は16。コマンド語を**改名しない**。既存利用者のargvを壊さないため、名前空間は台帳上の分類であり、argvの階層化ではない（§5）。

| 名前空間 | 対象 |
| --- | --- |
| `application` | application-api/screen、release互換 |
| `adoption` | adoption-plan、rea-evidence |
| `build` | artifacts、target、self-build、release graph |
| `cli` | commands、command-catalog、completion、version |
| `database` | db-*、database-*、migration-*、schema、type-storage |
| `deployment` | deployment-*、settings/lifecycle status |
| `external` | external-candidates/contract/utilization |
| `governance` | grants、issue-grant、change-classification、consumer-impact |
| `knowledge` | knowledge-*、okf-bundle |
| `model` | model、inspect、trace、view、graph、recipes、messages、world |
| `operation` | operation-*、data-linkage、event-envelope、relation-query |
| `operations` | operations、operations-manual、operations-timeline |
| `plugin` | plugin-* |
| `rule` | validate、decide、scenario、test-cases、run-plan、requirements |
| `three-element` | three-element とその副コマンド |
| `workspace` | init、workspace-files、source-index、rename-plan |

共通動詞は `cliCommonVerbs` に列挙する（`list`・`show`・`status`・`plan`・`apply`・`run`・`build`・`validate`・`inspect`・`search`・`verify`・`resolve`・`export` など）。副コマンド名は最後の語が共通動詞なら「対象＋動詞」に分ける（`plugin-package-verify` は `plugin` / `package` / `verify`）。親コマンド（`model`・`three-element`）だけは動詞を持たず、副コマンドを持つ。

argvでは名前空間＋動詞の綴りも受け付ける（`tei plugin lock` は `tei plugin-lock`、`tei database introspect` は `tei db-introspect`）。別名は台帳の placement から導出し、正本の平坦名を台帳・help・補完・履歴の正本のまま残す。二つのコマンドが同じ綴りになる場合は別名を落として平坦名に戻す。名前空間だけの `tei plugin -h` は `tei help plugin` と同じ一覧を返し、別名の解決に失敗した診断は打った綴り全体（`unknown command "plugin no-such"`）を名指す。正本の平坦名を改名・削除しない。

### 2.3 型付き入出力

- 成功は `ok:true` と `result`、失敗は `ok:false` と `error.code`。封筒の版は `schemaVersion`。
- 台帳は discovery の `effect`・`jsonContract`・`schemaVersion`・`resultShape`・`modes`・`requiredFlags`・`optionalFlags`・`argumentValues`・`argumentType`・`argumentDefaults`・`argumentConstraints`・`repeatableFlags`・`writeFlags` を写す（`model`・`three-element` の副コマンドも同じ欄を持つ）。`argumentConstraints` は型付き境界（`type`・`minimum`・`maximum`）で、MCPの入力schema導出が使う（#3420）。**台帳専用の型・二つ目の封筒を作らない**（#6961 C2、ADR-0048 §2.3）。
- 未広告コマンドは `advertised:false` で載り、型付き契約を名乗らない。advertised の記録と台帳の記録は `TestCommandSystemTypedOutputMatchesDiscovery` が一致を要求する。

### 2.4 ヘルプ

- 入口: `tei help` は usage と「最初に読むもの」を出す。`command-catalog` と `completion` を名指す。
- 名前空間: `tei help <namespace>` が台帳の分類からその名前空間のコマンド語・動詞・広告状態・出力契約を一覧する。名前空間は論理分類であってargvの階層ではないので、一覧は平坦なコマンド名をそのまま出す。未知の名前空間は exit 2 で閉じた集合を名指す。
- 個別: `tei <command> -h`。人間向けの説明は従来どおり `-h` が持ち、台帳は機械向けの一覧を持つ。両者を同じ文へ混ぜない。
- 未広告コマンドの `-h` は、`tei commands` に載らないことを名指し、自前の FlagSet から flag を出す（既存の #5494/#6612 の規則を維持）。

### 2.5 補完

`tei completion bash|zsh|fish|powershell` は台帳から補完スクリプトを生成する。

- 第1語は `acceptedCommands`、`model`・`three-element` の第2語は台帳の `subcommands`。**補完候補はバイナリが受け付ける語と一致する**。名前空間の綴り（`plugin`・`database`・`rule` など）とその第2語も候補に出し、2語で解決する綴りは canonical の flag・値集合を引き継ぐ。
- flag名は、そのコマンドの advertisement 記録の `requiredFlags`・`optionalFlags` から生成する（別の一覧を持たない）。閉じた値集合（`argumentValues`）は、直前の語がそのflagのときだけそのコマンドの値として提案する。`-flag=value` の1語形では、`=` の後ろの値を同じ閉じた集合から提案する（4 shellとも共有クエリへ委ねる）。`model`・`three-element` の副コマンド配下も同じ規則で、第2語が副コマンドのときはその副コマンドのflag・値を提案する（親の第2語の補完と取り違えない）。ファイル引数は台帳が列挙しないため、カタログが答えない位置を各shell自身のファイル補完へ委ねる（bash `compgen -f`・zsh `_files`・fish の既定ファイル補完・PowerShell `CompleteFilename`）。複数値を一度に並べる形の補完は未実装。
- 生成は決定的（同じ入力から同じバイト列）。未知の shell は exit 2。
- bash は `complete -F`、zsh は `#compdef`、fish は `complete -c`、PowerShell は `Register-ArgumentCompleter -Native`。
- 生成したscriptは、インストールされているshellの構文検査（`bash -n`・`zsh -n`・`fish -n`）と、PowerShellの`Parser::ParseFile`に通す。無いshellはskipする。
- 同じ候補をプロセス内で返す `cliops.Complete(catalog, typed, current)` を持つ。静的scriptのデータとこの関数が同じ候補を返すことを試験で固定し、DSL Shell・Studioのコマンドパレットがshell scriptを解析せずに同じ補完を得られるようにする。深い名前空間綴りはこのAPIでは任意長を扱う（静的scriptは先頭2語を表で答え、それより深い位置は4 shellとも同じクエリへ委ねる）。
- プロセス境界しかないConsumerのために、`tei completion -complete <word> [-- <typed words...>]` が1行1候補で同じ答えを出す。`-complete` のみが絞り込み問い合わせで、引数なしの `tei completion <shell>` は従来どおり静的scriptを返す。
- bash scriptは、静的caseが答えない位置（名前空間綴りのflag位置や3語以上の深い綴り）を `tei completion -complete` の問い合わせへfallbackする。zsh・fish・PowerShellも同じ位置を同じクエリへ委ね、生成scriptは候補を静的に並べつつ、答えのない位置を空にしない。静的に答えられる位置の候補は変えない。

### 2.6 診断

- 検証診断は従来の `validate` の severity/source を維持する。台帳は診断の置き場所ではなく、失敗符号の名前を共有する。
- `error.code` はコマンドが書き換えない。終了コードだけを表で決める（#6961 C4）。

### 2.7 終了コード（Linuxの慣行）

`cliExitCodeRules` が唯一の表で、`envelopeExitCode` はこれを読む。新しい失敗符号は表へ一行足す。

| 終了コード | 意味 |
| --- | --- |
| 0 | 成功。結果を書いた |
| 1 | 実行でき、答えが否定（不成立・対象なし・曖昧・stale・検証エラー）または実行時失敗 |
| 2 | 呼出し側の argv・入力・workspace が使えない（引数、未知の環境、読込み失敗） |
| 3 | 定期検査が not current（`lifecycle-status -fail-on-stale`、three-element の gate） |

表にない符号は 2（呼出し側の問題）に落とす。表と `envelopeExitCode` の一致は `TestExitCodeTableIsTheSingleLinuxConventionalTable` が固定する。

**既知の呼出し側例外**（表の `note` に残す。第二の終了コード表ではない）:

- `STALE_SNAPSHOT` は現在、`inspect`・`model *`・`trace` が呼出し側で exit 2 を決めている。表も 2 と書き、#6961 C4 の exit 1 は版を上げた移行として未実施にする。
- `KNOWLEDGE_BUILD_FAILED` は、引数・構築の失敗と knowledge-review 系の指紋不一致を一つの符号で運んでいる。表は実測の多数（exit 1）を書き、残る 2 の call site は `note` に残す。
- `WORKSPACE_LOAD_FAILED` は 1 か所だけ exit 1 の call site が残り、`note` に残す。

2026-12-13 に、CLIが実際に emit する command-specific code を call site の数値引数から確認して表へ足した。`VIEW_FAILED`・`COMMAND_FAILED`・`DEPLOYMENT_STATUS_FAILED`・`RUN_PLAN_EXECUTE_FAILED`・`EXTERNAL_CANDIDATE_FAILED`・`OPERATION_LOG_WRITE_FAILED` などは exit 1、入力・読込み・構築の失敗（`ROWS_LOAD_FAILED`・`MERGE_LOAD_FAILED`・`CRUD_CELL_*` など）は exit 2。三要素分析の subcommand 群も同じ表を読む。`MIGRATION_SCOPE_REFUSED` と `PLUGIN_RUNTIME_PLAN_FAILED` は実測が 1 だったため 1 へ訂正した。

### 2.8 共通操作基盤

| 入口 | 台帳の使い方 | 現状 |
| --- | --- | --- |
| CLI | `command-catalog` / `completion` を直接出す | 実装済み |
| DSL Shell（#6920） | 補完候補・封筒・終了コードをCLIと同じにする | `tei shell` のbatch referenceを実装（script/stdinの各行を同一バイナリで実行、文脈defaultの補完と履歴出力、childの封筒・終了コードを変えない）。session server・キャッシュ失効（B4）・対話clientは未実装 |
| Studio | コマンドパレット/補完を台帳から導出する | cmd/tei-studio の `-command-catalog` で起動時検査（4つのread-only surfaceが台帳のcommandと一致）。`internal/studiohost.ReadOnlyCommandSurfaces` が広告済みread-only型付きcommandと副コマンドを台帳から導出し、名前空間IDと一行説明も投影する。`StudioBridge.CommandPalette` host APIが起動時に保持した台帳から返し、bootstrapの`assets/command-palette.mjs`が名前空間グループ・検索・表示を担う（Workbenchへの補完接続は未実装） |
| MCP Adapter | tool 名・入力・失敗符号を台帳の command 記録から導出し、同じ封筒へ寄せる | `-command-catalog` 指定時にtoolの説明・入力schema（properties/required/enum/min/max）・応答schemaVersion・名前空間の一行説明を台帳から導出し、静的定義との一致を試験で固定。usage errorはJSON-RPC errorの`data.failureCode`にCLIと同じ`INVALID_ARGUMENT`を載せる。tool名とCLI commandの対応だけを宣言として残す |
| 外部AI | `command-catalog` を読んで語彙と終了コードを得る | 読み取り可能 |

これはADR-0048の「発見と拡張」を、CLIの実装から始めたもの。MCPの入力schemaとStudioのread-only面は台帳から導出する実装が入り、残りはUI接続とtool名・description・responseSchemaのmappingの扱いである。

## 3. 実装（この変更で入ったもの）

- `tei commands -all`: 全dispatch語を `tei.cli.discovery/v1`（`scope: all-dispatched-commands`、`sourceScope: selected-read-only-commands`）で返す。advertised commandはv0 recordのoutput/requiredを保ち、未広告commandは「stable JSON contractではない・`-h`を見る」と明記する。既定の `tei commands` はv0のread-only subsetのまま（#6961 C3をversionedな移行として実装）。
- `tei command-catalog`: 名前空間・動詞・型付き出力・nested grammar・終了コード表・aliasesをJSONで出す。引数なし、`-h` は成功。`internal/cliops` の型と終了コード表を使い、decode/lookupを共有する。
- `internal/cliops`: 台帳の文書型・終了コード表・`Decode`/`LookupCommand`・`ResolveCommandName`・`Complete`。cmd/teiとMCP参照Adapterの一致試験が同じ入口を使う。
- `cliCommandDecl`: 台帳が公開する全126 dispatch語の単一宣言。`AcceptedFlags`・`SelfParsedRequiredFlags`/`SelfParsedOptionalFlags`・`EmptyStringGuards`・`RepeatableFlags` から、広告record・許可flag・空文字guard・重複拒否・self-parsed grammarの各表を導出する（C5）。
- MCP参照Adapterの `-command-catalog <path>`: 起動時に台帳をdecodeし、静的tool定義との不一致を拒否したうえで、入力schemaを台帳から導出して配信する（実装、`derived_tools.go`）。
- Studio の `-command-catalog <path>`: 起動時に台帳をdecodeし、読み取り専用surfaceがmirrorする4コマンドの一致を拒否条件にする（実装、`internal/studiohost.VerifyCommandCatalog`）。`ReadOnlyCommandSurfaces` は広告済みread-only型付きcommandと副コマンドを台帳から導出する。
- `tei shell`: #6920のbatch reference。`-script`／stdinの各行を `tei <canonical> ...` として同一バイナリで実行し、`-workspace`／`-application` を宣言が受理するコマンドにだけ補い、実行した行を `-history` へ再生可能なscriptとして書く。childの封筒・終了コードを再解釈しない。stdinは1行ずつ実行し、端末に接続されたときだけpromptを出す（行編集・readline・session cacheは未実装）。
- **P0-4/P0-6横断（並行セッション）**: `tei dsl`（P0-4 DSL Surface）を未広告commandとして `command-catalog`・`commands -all` に載せ、宣言したflagを補完へ返す。`tei dsl` のadapterはreference Shellの結果をP0-2規約へ写す（0=満足、1=否定、2=引数・入力・source error）。`target`・`target-readers`・`migration-apply` の完全grammarを宣言し、P0-6の `-verify`・`-verify-examples`・`-plan`・`-place`・`-require-closure` を台帳・補完へ露出する。`tei shell` はDSL `:` 行を解釈しない（境界試験）。
- `tei completion <shell>`: 4 shellの補完スクリプト。未知shellは exit 2、診断は stderr。`tei completion -complete <word> [-- <typed...>]` は共有 `cliops.Complete` の1行1候補の問い合わせ。4 shellすべてが静的表で答えられない位置をこの問い合わせへ委ねる。
- Studio/MCP: `CommandSurface` に `namespaceSummary`、MCP tool説明に `Namespace: <id> — <summary>` を台帳の `namespaces[]` から投影する（台帳に無い名前空間はIDだけ、Summaryは空のまま）。Studio bootstrapは `assets/command-palette.mjs` の純関数で名前空間グループ・検索・表示ラベルを作り、`main.js` が `CommandPalette` host APIの配列を描画する（`client.mjs` はbyte-pinnedのため通さない）。
- `cliExitCodeRules` / `failureExitCode`: 単一の終了コード表。`envelopeExitCode` を表へ委譲。
- 入口ヘルプに2コマンドを追記。
- 実装から独立した Expected: dispatch 表面・discovery 記録・副コマンド表・終了コード・補完の網羅と決定性・`bash -n`・実バイナリ境界。

## 4. 受入（試験）

| 試験 | 何を固定するか |
| --- | --- |
| `TestCommandSystemCoversTheDispatchSurface` | 全 dispatch 語が1回だけ載り、名前空間・動詞が宣言済みである |
| `TestEveryEntranceReadsTheSameCatalog`（cmd/tei） | `command-catalog` の文書を共有`cliops.Decode`で読み、Studio surface・補完・名前空間索引・aliasが同じ文書と一致する（入口共通の受入） |
| `TestCommandSystemTypedOutputMatchesDiscovery` | advertised 記録と台帳の型付き欄が一致する |
| `TestCommandSystemNestedGrammar` | `model`・`three-element` の副コマンド grammar が既存表と一致する |
| `TestExitCodeTableIsTheSingleLinuxConventionalTable` | 表の一意性・0/1/2/3 の範囲・代表符号と `envelopeExitCode` の一致 |
| `TestCompletionScriptsComeFromTheCatalogue` | 4 shell が全語・全副コマンドを含み、決定的で、未知shellを拒む |
| `TestBashCompletionFallsBackToTheSharedAPI`（cmd/tei） | 静的bash scriptが名前空間flag位置・深い綴りで `completion -complete` へfallbackする |
| `TestGeneratedCompletionScriptsConsultTheQueryAPI`（cmd/tei） | 4 shellすべての生成scriptが、入力されたプログラム名で `completion -complete` を呼び、深い綴りの候補を空にしない |
| `TestCompletionQueryAnswersDeepNamespaceSpellings`（cmd/tei） | `plugin package` の次語と `plugin package verify` のflagが共有`Complete`から導出される |
| `TestGeneratedCompletionScriptsSupportFileArguments`（cmd/tei） | 4 shellが、カタログの答えが無い位置を自身のファイル補完（bash `compgen -f`・zsh `_files`・fish既定・PowerShell `CompleteFilename`）へ委ねる |
| `TestCompleteEqualsFlagValue`（cliops） | `-format=j` が `-format=json` を返し、閉じた値の無いflag・未知flagは何も返さない |
| `TestGeneratedCompletionScriptsHandleEqualsFlagValues`（cmd/tei） | 4 shellのscriptが `-flag=value` を共有クエリへ委ね、実バイナリが `-format=j` で `-format=json` を返す |
| `TestNamespaceHelpSummaryLineIsReadable`（cmd/tei） | `tei help <namespace>` のsummary行がIDと台帳Summaryを可視の区切りで結び、U+2001・U+FFFD・制御文字を含まない |
| `command-palette.test.mjs`（cmd/tei-studio, node --test） | Studio bootstrapの純関数が名前空間グループ・summary伝播・command昇順・検索・表示ラベルの欠落欄を固定する（13件） |
| `TestCompletionQueryMode`（cmd/tei） | `tei completion -complete` がroot・第2語・深い綴り・flag・値・prefix絞り込みを1行1候補で返し、script modeと異常系を維持する |
| `TestCompletionScriptsSuggestFlagsFromTheCatalogue` | 4 shell が advertisement 記録の flag をそのコマンドの行で提案する（他コマンドの flag を混ぜない） |
| `TestCompletionScriptsSuggestClosedValues` | 4 shell が `argumentValues` の値を、そのコマンド・そのflagのときだけ提案する |
| `TestCommandSystemExposesAcceptedAliases` | 台帳の `aliases` が別名表と一致し、対象commandが掲載済みで、filterが別名も絞る |
| `TestNamespaceAliasTableIsUnambiguous` | 別名の語が一意で、第1語はdispatch済みコマンドと衝突しない |
| `TestNamespaceAliasResolution` | 別名→canonicalの解決（最長一致）と、平坦名を別名として扱わないこと |
| `TestNamespaceAliasAtTheProcessBoundary` | 実バイナリで別名と平坦名の help・exit が一致し、flagが通る。未知verbはexit 2で綴り全体を名指す |
| `TestNamespaceAliasAppearsInNamespaceHelp` | `tei help <namespace>` が受理する綴りを示す |
| `TestCompletionScriptsSuggestNamespaceAliases` | 4 shell が名前空間の綴りと第2語を候補に出し、2語の綴りはcanonicalのflagを引き継ぐ |
| `TestCompleteAtTheRoot` / `TestCompleteFollowsAliasesAndSubcommands` / `TestCompleteFlagsAndValues`（cliops） | プロセス内`Complete`がroot・別名/副コマンド・flag・閉じた値を返し、未知prefixを補完しない |
| `TestInProcessCompletionAgreesWithGeneratedScripts`（cmd/tei） | `cliops.Complete` と静的scriptの候補（root・parent・別名flag・値集合）が一致する |
| `TestShellSplit` / `TestShellResolveLine` / `TestShellContextFill` / `TestShellReplayLine`（cmd/tei） | 行のtoken化・別名解決・宣言が受理するflagだけの文脈補完・再生可能な履歴のquoted形 |
| `TestShellBatchFromScript` / `TestShellContextAndHistory` / `TestShellContinuesAfterFailureAndKeepsTheExitCode` / `TestShellErrorPaths`（cmd/tei） | 実バイナリでscript実行、child stdoutの一致、文脈補完と履歴、最初の非0終了コードの集約、引数error |
| `TestShellHistoryReplaysIdentically`（cmd/tei） | 書き出した履歴を `tei shell` で再生したstdoutが元セッションと一致する（#6920 B3） |
| `TestShellStdinRunsEachLine`（cmd/tei） | stdinの各行を1行ずつ実行し、child stdoutと直接実行が一致する（対話時の逐次実行） |
| `TestShellAcceptsAUTF8BOMFromScriptOrStdin`（cmd/tei） | Windowsで保存されたUTF-8 BOM付きscript/stdinの先頭命令を、BOMを語の一部にせず実行する |
| `TestUnadvertisedCommandGrammarIsExposed`（cmd/tei） | `tei dsl` と `target` の未広告grammarがcommand-catalog・commands -all・bash補完・cliops.Completeで一致する |
| `TestEveryEmittedErrorCodeHasAnExitRule`（cmd/tei） | CLIがemitする `Code:` literalがすべて `cliops.ExitRules` に分類される（D5-5） |
| `TestShellDoesNotInterpretDSLCommands`（cmd/tei） | `tei shell` がDSL `:` 行をunknown commandとして拒否し、CLI行を継続する |
| `TestDslExitMappingUsesTheP0TwoConvention`（cmd/tei） | reference Shellの結果が0/1/2へ写り、errorは2になる |
| `TestSelectedFlagsComeFromDeclarations`（cmd/tei） | shared parserの許可flagが宣言されたflag集合と一致する（C5の方向） |
| `TestEmptyStringGuardsAreDeclaredFlags`（cmd/tei） | 空文字guardが宣言された受理flagに属し、導出表が代表flagをguardする（C5の方向） |
| `TestCompletionScriptsSuggestSubcommandGrammar` | `model`/`three-element` の副コマンド配下で、その副コマンドのflag・値を提案する（親と取り違えない） |
| `TestGeneratedCompletionScriptsParse` | 実shellの構文検査（bash/zsh/fishは`-n`、PowerShellはParser）を通す（未インストールはskip） |
| `TestBashCompletionScriptParses` | 生成した bash script が `bash -n` を通る（bashがある環境） |
| `TestCommandSystemAtTheProcessBoundary` | 実バイナリで JSON・script・引数エラーの exit 0/2 と stdout/stderr の分離 |
| `TestAllCommandsCatalogCoversEveryDispatchWord`（cmd/tei） | `commands -all` が全dispatch語を一度ずつ載せ、namespace/verb/subcommandsを持ち、advertisedはv0のoutput/requiredを保つ |
| `TestCommandsAllAtTheProcessBoundary`（cmd/tei） | 実バイナリでv1の件数・scope、既定v0のbyte不変、`-all`の引数errorとhelp |
| `TestCommandCatalogFilters` | `-namespace`・`-verb`・`-advertised`・`-command` が `commands[]`/aliases だけを絞り、政策節を残し、filters を返す |
| `TestResolveCommandNameAcceptsCanonicalAndAliasSpellings`（cliops） | canonical名と別名の両方をcanonicalへ解決し、未知名を拒む |
| `TestCommandCatalogFiltersAtTheProcessBoundary` | 実バイナリで絞り込みのJSON・未知名前空間/未知flag/位置引数のexit 2・`-h` |
| `TestNamespaceHelpListsExactlyItsCommands` | `tei help <namespace>` がその名前空間の全語を出し、他の名前空間の語を混ぜない |
| `TestNamespaceHelpRejectsUnknownNames` | 未知の名前空間が exit 2 で閉じた集合を名指す |
| `TestNamespaceHelpAtTheProcessBoundary` | 実バイナリで `help plugin` の exit 0、`help nope` の exit 2、裸の `help` の非回帰 |
| `TestToolInputSchemasAgreeWithTheCommandCatalogue`（MCP参照Adapter側） | 6つのMCP toolの入力property・required・enumが `command-catalog` のflag名・requiredFlags・argumentValuesと一致する。文書は `internal/cliops` でdecodeする |
| `TestToolSchemaDriftIsDetected`（MCP参照Adapter側） | 台帳から必須flagを落とした負例で検査が拒否する（正例が空振りしない） |
| `TestAdapterRefusesADisagreeingCommandCatalog`（MCP参照Adapter側） | 実Adapterが `-command-catalog` の一致で起動し、drift・欠落文書はexit 2で起動拒否する |
| `TestStudioSurfaceAgreesWithTheCommandCatalogue`（studiohost） | 実台帳でStudioの4つのread-only surfaceがmirrorするcommandと一致する |
| `TestStudioSurfaceDriftIsDetected`（studiohost） | 台帳からadvertisedを外した負例を拒否する |
| `TestDerivedToolSchemasMatchTheStaticDeclarations`（MCP参照Adapter側） | 台帳から導出したtool入力schema（properties/required/enum/min/max）が静的定義と一致する（#3420） |
| `TestDerivedToolDescriptionsComeFromTheCatalogue`（MCP参照Adapter側） | toolの説明と応答schemaVersionが台帳から導出され、commandと版を名指す |
| `TestReadOnlyCommandSurfacesDeriveFromTheCatalogue`（studiohost） | 広告済みread-only型付きcommandと副コマンドが台帳から導出され、4つのStudio surface名が付く |
| `TestCommandPaletteDerivesFromTheLoadedCatalogue`（cmd/tei-studio） | StudioのCommandPaletteが起動時に保持した台帳からsurfaceを返し、台帳なしでは空を返す |
| `TestExitRulesAreTheSingleConventionalTable`（cliops） | 共有終了コード表の一意性・0/1/2/3・未分類の既定2、call site実測のcommand-specific code |
| `TestDecodeRoundTripsTheDocument`（cliops） | 台帳文書のround-tripと未知fieldの拒否 |
| `TestLookupCommandChecksTopLevelAndNestedNames`（cliops） | `validate` と `model catalog` の lookup、不在名の拒否 |

これらは合成の期待ではなく、`acceptedCommands`・`commandCatalog()`・`threeElementSubcommands`・実バイナリから導出した期待である。

## 5. 未実装・制約

1. **正本のargvは平坦なまま。** 既存語を改名・削除しない。名前空間＋動詞の綴り（`tei plugin lock`）は追加の受理形として実装し、正本の平坦名（`tei plugin-lock`）を台帳・help・補完・履歴の正本にする。3語以上の深い綴りの補完、平坦名の非推奨化と版付き移行は未実装。
2. **`tei commands` の既定は読取り専用の部分集合のまま。** 全dispatch語は `commands -all`（`tei.cli.discovery/v1`）と `command-catalog` の両方で読める。#6961 C3はversionedな移行として実装し、既定v0の出力はbyte単位で変えない。既定をv1へ切り替えるかは、既存consumerの移行後に判断する。
3. **補完は語・flag名・閉じた値集合・`-flag=value` 形・副コマンド配下・名前空間綴りまで。** プロセス内`Complete`は深い綴りも扱い、4 shellすべての生成scriptが答えのない位置をquery APIへfallbackする。ファイル引数は各shell自身のファイル補完へ委ねる（カタログは列挙しない）。複数値を一度に並べる引数は未実装。
4. **名前空間の索引は help と台帳。** `tei help <namespace>` で引け、Studioの`CommandSurface`とMCPのtool説明へ名前空間IDと一行説明を投影する。Studio bootstrapのコマンドパレットは名前空間ごとに表示する。Workbenchの補完接続と、MCPのtool一覧を名前空間で見せる機能は未実装。
5. **MCP/Studioは台帳から導出する。** MCP参照Adapterは `-command-catalog` 指定時にtoolの説明・入力schema（properties/required/enum/min/max）・応答schemaVersion・名前空間の一行説明を台帳から導出して配信し、静的定義との一致を試験で固定する。usage errorはJSON-RPC errorの`data.failureCode`にCLIと同じ`INVALID_ARGUMENT`を載せ、`error.code`を文字列解析せずに比較できる。Studioは `ReadOnlyCommandSurfaces` でread-only型付きcommandと副コマンド・名前空間説明を導出し、`StudioBridge.CommandPalette` が起動時に保持した台帳から返し、bootstrapのコマンドパレットが表示する。WorkbenchのUI補完接続は未実装。`command-catalog` を読めたことを「全入口が同じ操作を実装した」証拠にしない（ADR-0048 §5 のT13）。
6. **C5の進行。** 台帳が公開する126 dispatch語はすべて `cliCommandDecl` 宣言から record を導出し、`selfParsedFlagNames`・`selectedReadOnlyFlagAllowlist`・`repeatableFlags`・`emptyStringGuardedFlags`・`emptyStringFlagsNotAllowed`・`isResultEnvelopeCommand` は宣言の field から導出する。未広告command（target・target-readers・migration-apply・`tei dsl`・`collection-save`）も宣言を持ち、台帳・`commands -all`・補完へ投影する。mainが追加した `plugin-package-sign`・`plugin-trust-directory`・`plugin-revocation-list` は `AcceptedFlags`/`ResultEnvelope` を宣言に足して同じ導出へ載せた。残る作業は `argumentValueSets` の値源を各所有パッケージから宣言側へ寄せるかの検討。
7. **終了コード表は error.code をほぼ覆う。** CLIが `error.code` として emit する符号は実測で表に入れた（134行）。`collection-save` は失敗を `failCollectionSave(out, "CODE", ...)` で返すため、`TestEveryEmittedErrorCodeHasAnExitRule` は `Code:` literal だけでなく `fail*` helper の呼び出しも走査する。`UNVALIDATED_CANDIDATES` は診断候補の否定の答えとして exit 1 の規則に含める（`TestEveryEmittedErrorCodeHasAnExitRule` がcmd/teiのliteralをソース走査で照合）。`DUPLICATE_SEMANTIC_ELEMENT`・`VALIDATION_INCOMPLETE` は validate の診断語彙であって失敗符号ではないため表に載せない。表に無い符号は成功として扱わず既定 2 に落ちる。
8. **名前空間・動詞は分類であって権限ではない。** 作用・権限・再送条件は既存の封筒と各コマンドの契約が持つ。
9. **DSL Shellはbatch reference。** `tei shell` は各行を子プロセスで実行する参照実装で、#6920が求めるsession server（読込みキャッシュと指紋失効B4）、対話client、セッション出力とCLI出力のbyte一致は未実装。シェル固有の記法は追加していない（B1）。DSL `:` 行は `tei dsl`/`tei-dsl-shell` の領分であり、`tei shell` はunknown commandとして拒否する。
10. **`tei dsl` は未広告の観測路。** v0 `commands` には載せず、`command-catalog` と `commands -all` にflags付きで載る。出力はテキストで、`-json` 応答契約（`tei.cli.dsl/v0`）・envelope化・`.dsl` Sourceの製品入力化は未決（P0-4設計D1/D2）。CLIの終了コードはP0-2規約へadapterで写す。

## 6. 次の作業

1. #6961 C3/C5: `commands` 既定のv1切替（`commands -all` は実装済み）と、`cliCommandRecord` を唯一の文法宣言にする吸収（C5の宣言化は完了）。
2. 補完の複数値形（語・flag名・閉じた値集合・`-flag=value` 形・副コマンド配下・4 shellの深い綴りfallback・ファイル引数は実装済み）。
3. Workbenchの `CommandPalette` 補完接続とMCP tool一覧の名前空間投影（Studio bootstrapの表示・名前空間説明の導出は実装済み）。
4. MCP参照Adapterのtool名とCLI commandの対応（説明・入力schema・応答版・名前空間説明・失敗符号の導出は実装済み）。
5. DSL Shell（#6920 S2/S3）のsession server・読込みキャッシュ/指紋失効と、履歴再生の一致試験（履歴再生・BOM入力・stdin逐次実行は実装済み）。
6. 収束設計 `CROSS_SESSION_CLI_CONVERGENCE_2026-12-13.md` の統合worktreeで、最新main（merge時 `9d013fe4b9`）とP0-4のcommand/flagを反映する。P0-3 branch（`feat/p0-3-plugin-cli-matrix`）とのmerge-treeは衝突0で、同branchが名指す5 commandのplacementは本branchで宣言済み（2026-12-14実測）。
