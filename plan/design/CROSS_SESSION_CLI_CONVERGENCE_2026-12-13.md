# P0-2後続：並行セッションCLI面の横断統合と収束手順（2026-12-13）

- 位置づけ: **決定記録＋統合手順**。P0-2（CLIコマンド体系・共通操作基盤）完了後の残課題を、並行セッションが進めるP0-4（DSL Surface）・P0-6（Target実行検証）のCLI面と突き合わせ、単一台帳・補完・終了コード・シェル境界へ収束させる。他セッションのブランチ/worktreeを書き換えない。
- 関連: [#6920](https://github.com/hat47x/tei-platform/issues/6920)（DSLシェル）、[#1158](https://github.com/hat47x/tei-platform/issues/1158)（共通アプリケーションAPI）、[#6961](https://github.com/hat47x/tei-platform/issues/6961)（一覧・終了コード）。P0-4のDSL Surface受入境界文書 `DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md`（P0-4ブランチ）、P0-6のtarget検証（PR #8663、`feat/target-execution-verification`）。
- 測定時点（2026-12-13）: `origin/main` = `95b271ec94`。P0-2ブランチ = `0d8d6b2ae9`（main比 ahead 31 / behind 31）。P0-4 = `feat/p0-4-dsl-surface` tip `910af911bb`（main比 ahead 58 / behind 0、worktreeに未コミット変更あり）。P0-6 = `feat/target-execution-verification` tip `56705820e5`（main比 ahead 20 / behind 2、PR #8663）。

## 1. 横断ギャップ（実測）

| # | ギャップ | 根拠 |
| --- | --- | --- |
| G1 | `tei dsl` がP0-2の単一宣言・台帳に未接続 | P0-4は `acceptedCommands`・dispatch・手書きusage textのみ追加。`cliCommandPlacements`・`cliCommandDecl`・`command-catalog`・`commands -all`・補完に載らない |
| G2 | `tei dsl` の終了コードがP0-2のLinux慣行と不一致 | P0-4は 0 satisfied / 1 not-satisfied・mismatch / 2 undecided・load error / 3 refused。P0-2は 2=引数・入力、3=not current、否定は1 |
| G3 | シェルが二つある | P0-2の `tei shell` はCLIコマンド実行器（batch reference）、P0-4は `tei dsl -script` と `tei-dsl-shell` で `:commands` を解釈。境界が文書・試験で固定されていない |
| G4 | 未広告コマンドのgrammarが台帳に無い | `target`・`target-readers`・`migration-apply` はenvelope宣言だけで、flagsを `command-catalog`/補完が返さない。P0-6は `target` に `-verify`・`-verify-examples`・`-plan`・`-place`・`-require-closure` を追加する |
| G5 | 並行セッションのflag/失敗符号を検出するゲートが無い | 新command・新flag・新 `error.code` を統合時にどう直すかが一箇所に書かれていない |

## 2. 決定

### D1 `tei dsl` の発見可能性（P0-4設計D1への回答）

- **既定 `tei commands`（v0 discovery）には載せない。** v0はJSON契約（enveloped/plain）を約束する台帳であり、`tei dsl` の出力は現時点でテキストである（P0-4設計D1の選択肢Aを維持）。
- **`tei command-catalog`（`tei.cli.command-catalog/v0`）には載せる。** 未広告commandとして `advertised:false`、namespace/verb、受理flag、`output` が「stable JSON contractではない・`-h` を見る」ことを返す。**`tei commands -all`（discovery/v1）にも載る**（P0-2 C3の全dispatch語投影）。
- これにより、P0-4設計D1の「機械可読に発見できる」要求は、v0 JSON契約を汚さずに満たす。`-json` envelope・`tei.cli.dsl/v0` の追加（D1選択肢B）は、`tei dsl` の出力形式を固定する別Issueで扱う。

### D2 `tei dsl` の終了コード（P0-2規約への接続）

`cmd/tei dsl` のadapterで、reference Shellの内部状態をP0-2の終了コードへ写す。

| 状態 | exit |
| --- | --- |
| satisfied・all matched・project成功 | 0 |
| not-satisfied・mismatch・undecided・refused | 1（否定の答え。成功した実行が「否」と答えた） |
| 引数不正・source/rows読込み失敗・usage | 2 |

reference package内の `Shell` の数値は変えない（参照実装の試験はそのまま）。写像はP0-4ブランチの `tei dsl` adapter一箇所に置き、`cliExitCodeRules` と同じ表から引く（新しい終了コード表を作らない）。P0-4側の受入表には「`tei dsl` のCLI exitはP0-2規約」と明記する。

### D3 シェル境界

- `tei shell`: **CLIコマンドの実行器**。行は `tei` のコマンド語（canonical/名前空間綴り）だけで、`:commands` は解釈しない。`:` で始まる行は unknown command（exit 2）として拒否する。
- `tei dsl -script` / `tei-dsl-shell`: **DSL Surfaceの解釈器**。`:show`・`:rows` などのDSL語彙を持つ。
- 二つの解釈器を混ぜない。`tei shell` からDSLを実行したい場合は行として `tei dsl ...` を書く（CLI commandとして子プロセス実行される）。文書相互リンクと境界試験で固定する。

### D4 未広告コマンドのgrammar宣言

`target`・`target-readers`・`migration-apply` を `cliCommandDecl` に移し、`AcceptedFlags`/`SelfParsed*`/`RepeatableFlags`/`EmptyStringGuards`/`ResultEnvelope` を宣言する。`commandSystemCatalog` は未広告commandでも宣言のflagを `command-catalog` と `cliops.Complete` に返す。P0-6の新flagは統合時に同じ宣言へ足す。

### D5 統合ゲート

1. `acceptedCommands` の全語が `cliCommandPlacements` に載る（既存試験の強化）。
2. 宣言されたflag集合と、そのcommandの受理flagが一致する（shared parserとself-parserの両方）。
3. `commands -all` の語数 = `acceptedCommands`、v0のbyte不変。
4. `cliops.Complete` が未広告command（少なくとも `target`）のflagを返す。
5. `cmd/tei` がemitする `error.code` は `cliops.ExitRules` にある（例外はnote付き一覧）。
6. シェル境界: `tei shell` は `:` 行を拒否し、既定 `commands` は `dsl` を載せないが `commands -all` は載せる。

## 3. 統合手順（他セッションを書き換えない）

1. `feat/cli-command-system-p0-2` から統合用worktree `tei-wt-p0conv`（branch `feat/p0-2-convergence`）を作る。各セッションのworktreeはそのまま。
2. `origin/main` をmergeし、P0-2の試験を通す（CLI宣言・台帳・補完・終了コード・shell）。
3. `feat/p0-4-dsl-surface` と `feat/target-execution-verification` を**読み取り専用のrefとして**mergeし、衝突は統合branchでのみ解く。
4. G4/D2/D3を実装し、D5ゲートと組み合わせ試験を通す。
5. 統合branchの差分・試験結果・未決（P0-4側の `-json` 契約など）を証拠として残す。他セッションのbranchへpush/rebaseしない。

## 4. 受入（この文書の範囲）

- `tei shell` の `:` 拒否試験（実バイナリ）。
- `target`・`target-readers`・`migration-apply` の宣言と、`command-catalog`/`Complete` がflagを返す試験。
- 統合worktreeで latest main＋P0-4＋P0-6 の `go build ./cmd/tei` と、D5の1〜6を通す。
- P0-4/P0-6のbranch tip・worktree状態・衝突解消の記録。

## 5. 実施結果（2026-12-13、統合worktree `tei-wt-p0conv` / branch `feat/p0-2-convergence`）

- 合流: `origin/main`（測定開始時 `95b271ec94`、その後更新）をmergeし、P0-4 `feat/p0-4-dsl-surface`（tip `910af911bb`）をmergeした。P0-6のtarget検証はPR #8663としてmainに入り、統合branchに含まれる。他セッションのbranch/worktreeは変更していない。
- D1: `tei dsl` をv0 `commands` に載せず、`command-catalog`（`advertised:false`、namespace `dsl`/verb `surface`、flags）と `commands -all` に載せた。`commands` のv0出力はbyte不変。
- D2: `tei dsl` adapterに `dslExit` を足し、0=満足、1=否定（not-satisfied/undecided/refused）、2=引数・入力・source errorへ写した。reference Shellの数値は変えていない。
- D3: `tei shell` の `:` 行拒否を実バイナリ試験で固定した（`TestShellDoesNotInterpretDSLCommands`）。
- D4: `target`（P0-6の `-verify`/`-verify-examples`/`-plan`/`-place`/`-require-closure` ほか）、`target-readers`、`migration-apply`、`dsl` のgrammarを宣言し、`command-catalog`/`commands -all`/`cliops.Complete`/bash補完が未広告commandのflagを返す（`TestUnadvertisedCommandGrammarIsExposed`）。
- D5: 1〜4と6を既存/追加試験で固定。5は `TestEveryEmittedErrorCodeHasAnExitRule`（cmd/teiの `Code:` literal と `cliops.ExitRules` の一致）を追加し、未分類だった `UNVALIDATED_CANDIDATES` をexit 1の規則へ足した。あわせて `dsl` namespaceを alias除外（`model`等と同じ、名前空間語がdispatch済みcommandと衝突）へ追加した。
- 文書: P0-4のreference READMEへ節の索引を足し、`reference/`・`plan/evidence/`・`plan/design/` の索引と相対リンクを直した。`repository-plan-check` は統合branchでPASS。

- 追加合流（同日2巡目）: P0-4の最新tip `1957324e4b` と `feat/plugin-package-sign`（PR #8712、tip `f3f458eba3`）、および更新後の `origin/main` を読み取り専用refとしてmergeした。add/add衝突はP0-4側のファイルを採用し、P0-2側の終了コード写像・節索引・リンク修正を再適用した。
- `plugin-package-sign` を `plugin`/`package`/`sign` のplacementと単一宣言へ載せ、`AcceptedFlags`・`ResultEnvelope` を宣言に足した。`commands -all`・`command-catalog`・補完・終了コードゲートが新commandを扱う。
- MCP参照Adapter: `command-catalog` に `argumentConstraints`（type/minimum/maximum）を足し、`-command-catalog` 指定時にtoolの説明・入力schema・応答schemaVersionを台帳から導出する（`derived_tools.go`）。静的定義との一致を `TestDerivedToolSchemasMatchTheStaticDeclarations` と `TestDerivedToolDescriptionsComeFromTheCatalogue` で固定。
- Studio: `internal/studiohost.ReadOnlyCommandSurfaces` が広告済みread-only型付きcommandと副コマンドを台帳から導出し、4つのStudio surface名を付ける。`StudioBridge.CommandPalette` が起動時に保持した `command-catalog` からsurfaceを返す。`TestCommandPaletteDerivesFromTheLoadedCatalogue` で固定。
- 追加合流（同日3巡目）: 最新 `origin/main`（#8720 target read coverageを含む）とP0-4最新tip `727e0e7329` をmergeした。P0-4のrebaseに伴うadd/add衝突はP0-4側を採用し、P0-2側の終了コード写像・節索引・リンク修正を再適用した。

- 追加合流（同日4巡目）: 最新 `origin/main`（`6557b4af03`、本branchは309コミット遅れ）とP0-4最新tip（`d745acb32d`）をmergeした。mainは `collection-save`・`plugin-trust-directory`・`plugin-revocation-list` を追加し、MCP参照Adapterの試験群を再編している。
- `collection-save`（mainでは未宣言のliteralなし・acceptedCommandsのみ）を未広告commandの宣言として`cliCommandDecl` へ移し、placement（application/collection/save）・`command-catalog`・`commands -all`・補完・`commands -all` の封筒判定へ載せた。`plugin-trust-directory`・`plugin-revocation-list` の宣言には`AcceptedFlags` と `ResultEnvelope` を足し、`declaredCommandDecls()` の登録へ加えた。
- 終了コード表: `collection-save` が返す8符号（`POSTGRES_STORE_UNCONFIGURED`・`COLLECTION_*` 等）を`cliops.ExitRules` に足し、`TestEveryEmittedErrorCodeHasAnExitRule` を `fail*` helper の呼び出しまで広げた（134行、全emit符号を被覆）。
- 統合後にplan-checkの2件（P0-4継続設計の索引欠落・statusの重複領域行）を直した。
- 追加合流（同日5巡目、2026-12-14）: `origin/main`（merge時 `9d013fe4b9`、その後のmain tipは `24a21aa89f`）をmerge（衝突0、merge commit `e646962ed9`）。続けて、4 shellすべての補完fallbackとファイル引数fallback、Studio bootstrapのコマンドパレット、Studio `CommandSurface.namespaceSummary` とMCP tool説明への名前空間投影、`tei help <namespace>` のsummary行の文字化け修正、`tei shell` のUTF-8 BOM入力を受け入れる修正、Studio bridgeのCommandPalette分類とREADME件数の追従を入れた。
- 追加合流（同日8巡目、2026-12-14）: `origin/main`（`13339156f6`）をmerge（衝突0、merge commit `442f3789b9`）。新しい`tools/reference-job-workflow`・`reference-org-access`を含め、P0-2焦点試験を再実行して台帳のdispatch被覆を確認した。
- 追加合流（同日7巡目、2026-12-14）: `origin/main`（`240c38d10b`）をmerge（衝突0、merge commit `fd78cb0123`）。`cmd/tei`の新規試験（target authoring binding/diff）を含めてP0-2焦点試験を再実行し、台帳のdispatch被覆が崩れていないことを確認した。
- 追加合流（同日6巡目、2026-12-14）: `origin/main`（`19052a3067`）をmerge（衝突0、merge commit `d53f86ae6a`）。`command-catalog`文書を共有`cliops.Decode`で読む入口横断試験 `TestEveryEntranceReadsTheSameCatalog` を追加し、P0-2焦点試験を再実行した。
- 他セッションとの互換確認: `feat/p0-3-plugin-cli-matrix`（tip `9c3a93865f`、Draft PR #8784）との `git merge-tree --write-tree` は**衝突0**。同branchが「P0-2統合時に必要」と名指した5 command（`collection-save`・`plugin-plan-recheck`・`plugin-package-sign`・`plugin-trust-directory`・`plugin-revocation-list`）は、本branchですべてplacementと宣言を持ち、`TestCommandSystemCoversTheDispatchSurface` が通る。同branchのworktreeは変更していない。

残る未決は §6 のまま（dslの `-json` 契約、`.dsl` Sourceの製品入力化、session server/cache、ファイル引数補完、`commands` 既定v1切替、平坦名の版付き移行、Studio UIの表示接続）。

## 6. 未決（この文書で決めない）

- `tei dsl` の `-json` 応答契約（`tei.cli.dsl/v0`）とenvelope化。P0-4設計D1選択肢B。
- `.dsl` Sourceの製品入力化（P0-4設計D2選択肢B、Owner判断）。
- reference Shellの数値exitそのもの（参照実装内。CLI adapterで写像）。
- P0-6 PR #8663 のmerge後に増える `target` のflag・失敗符号の最終一覧。
