# plugins.md 編集に対する文書ポリシー試験の確認

HEAD: `ab364e0aeb326465cf9ac44b2094ad94951092aa`（branch `feat/p0-3-plugin-cli-matrix`）

`docs/plugins.md` は `origin/main` に対して 2 行の書き換え（`2 insertions / 2 deletions`、`git diff --stat origin/main -- docs/plugins.md`）を持つ。編集は commit `d19cbcde4f1730674cded36de69476eaf9113d56`（"docs(plugin): 子エージェントの監査を自身で検証し、文書ドリフト2件を修正する"）で入っている。

- 編集(a): `-revocations` を受け付けるコマンドの枚挙を 3 コマンドから 6 コマンドへ（`docs/plugins.md:285`）。
  `plugin-package-verify`・`plugin-package-adoption`・`plugin-package-conformance`・`plugin-package-switch`・`plugin-plan-recheck` と `plugin-plan install` の 6 コマンド。
- 編集(b): `plugin-package-conformance` の `notEstablished[]` の語数を 12 語から 14 語へ（`docs/plugins.md:597`）。14 語の列挙を追加。

実行条件: `go version go1.27.0 windows/amd64`、`go test -count=1 -v`、タイムアウト 20m（`./cmd/tei` は 20m、`./internal/...` は 10m）。経過時間は `go test -v` が表示した各試験の値。

## 結果

| パッケージ | 試験 | 結果 | 経過 | 対象文書箇所 |
| --- | --- | --- | --- | --- |
| tei/tools/repository-plan-check | TestPluginsDocNamesEveryAdvertisedPluginCommand | PASS | 0.01s | `docs/plugins.md` 全体（CLI が広告する plugin コマンド名の網羅。編集(a)の 6 コマンド名を含む） |
| tei/tools/repository-plan-check | TestAdvertisedPluginCommandsAreNamedInThePluginManual | PASS | 15.96s | `docs/plugins.md` 全体（`tei commands` の広告名の網羅。`go run ./cmd/tei` を使用） |
| tei/tools/repository-plan-check | TestThePluginDocumentNamesEveryDialectMethod | PASS | 0.00s | `docs/plugins.md` の Dialect メソッド記述（`internal/database/sqlgen/dialect.go` と照合） |
| tei/tools/repository-plan-check | TestNoMarkdownFileCarriesReplacementCharacters | PASS | 0.33s | `docs/plugins.md` を含む全 Markdown（U+FFFD / UTF-8 妥当性） |
| tei/tools/repository-plan-check | TestUserFacingTablesKeepTheirColumnCount | PASS | 0.01s | `docs/plugins.md` を含む `docs/` の表（セル数とヘッダの一致） |
| tei/tools/repository-plan-check | TestNoJapaneseMarkdownCarriesNonJapaneseForms | PASS | 0.56s | 全 Markdown（簡体字・ハングル混入） |
| tei/tools/repository-plan-check | TestMarkdownRelativeLinksResolve | PASS | 0.41s | 全 Markdown の相対リンク（編集はリンクを追加していない） |
| tei/tools/repository-plan-check | TestMarkdownTitleAppearsOnce | PASS | 0.28s | 全 Markdown のタイトル重複 |
| tei/tools/repository-plan-check | TestMarkdownHasNoEscapedBackticks | PASS | 0.41s | 全 Markdown のエスケープされたバッククォート |
| tei/tools/repository-plan-check | TestDocumentsUseTheRepositoryOwnerInLinks | PASS | 0.29s | 全 Markdown のリンク所有者表記 |
| tei/tools/repository-plan-check | TestInternalAnchorsLandOnAnExistingSection | PASS | 0.44s | 全 Markdown の内部アンカー |
| tei/tools/repository-plan-check | TestNoNewDocumentCrossesTheLargeSizeLimit | PASS | 0.11s | `docs/` の文書サイズ上限（編集で `docs/plugins.md` が増えたが上限内） |
| tei/tools/repository-plan-check | TestLargeDocumentsHaveASectionIndex | PASS | 0.29s | 大型文書の節索引（編集は見出しを増やしていない） |
| tei/internal/plugin/database | TestTheDefaultRegistryRegistersExactlyPostgresAndSQLite | PASS | 0.00s | `docs/plugins.md` の DialectRegistry 記述と既定 registry の一致（文書自体は読まない） |
| tei/internal/plugin | TestPackageConformanceCeilingIsTheUnionOfItsStages | PASS | 0.00s | conformance の `notEstablished` 天井（14 語のうち 8 語の包含と重複なしを固定。語数そのものは固定しない） |
| tei/cmd/tei | TestPlanCLIRejectsTrustMaterialOutsideInstall | PASS | 15.25s | `plugin-plan` の trust 材料が `-action install` 限定であること（文書は読まない） |
| tei/cmd/tei | TestConformanceCLIWithAWithdrawnKeyFailsTheSignatureStage | PASS | 10.20s | `plugin-package-conformance` が `-revocations` を受理すること（編集(a)の新文と整合） |
| tei/cmd/tei | TestSwitchCLIReportsTargetTrustWithoutMovingSwitchable | PASS | 14.45s | `plugin-package-switch` が `-revocations` を受理すること（編集(a)の新文と整合） |
| tei/cmd/tei | TestConformanceAndSwitchRequireASignatureForTrustMaterial | PASS | 5.41s | conformance / switch が trust 材料に `-signature` を要求すること（編集(a)の新文と整合） |

実行した `go test` は次の 4 呼び出しである（`-count=1` 付き。リポジトリ全体の試験は実行していない）。

1. `go test ./tools/repository-plan-check -run 'TestPluginsDocNamesEveryAdvertisedPluginCommand|TestAdvertisedPluginCommandsAreNamedInThePluginManual|TestThePluginDocumentNamesEveryDialectMethod' -count=1 -v -timeout 20m` → `ok tei/tools/repository-plan-check 18.312s`
2. `go test ./tools/repository-plan-check -run 'TestNoMarkdownFileCarriesReplacementCharacters|TestUserFacingTablesKeepTheirColumnCount|TestNoJapaneseMarkdownCarriesNonJapaneseForms|TestMarkdownRelativeLinksResolve|TestMarkdownTitleAppearsOnce|TestMarkdownHasNoEscapedBackticks|TestDocumentsUseTheRepositoryOwnerInLinks|TestInternalAnchorsLandOnAnExistingSection|TestNoNewDocumentCrossesTheLargeSizeLimit|TestLargeDocumentsHaveASectionIndex' -count=1 -v -timeout 20m` → `ok tei/tools/repository-plan-check 4.714s`
3. `go test ./internal/plugin/database -run TestTheDefaultRegistryRegistersExactlyPostgresAndSQLite` および `go test ./internal/plugin -run TestPackageConformanceCeilingIsTheUnionOfItsStages`（各 `-count=1 -v -timeout 10m`）→ いずれも PASS
4. `go test ./cmd/tei -run 'TestConformanceCLIWithAWithdrawnKeyFailsTheSignatureStage|TestSwitchCLIReportsTargetTrustWithoutMovingSwitchable|TestConformanceAndSwitchRequireASignatureForTrustMaterial|TestPlanCLIRejectsTrustMaterialOutsideInstall' -count=1 -v -timeout 20m` → `ok tei/cmd/tei 46.113s`

## 2 件の編集と、旧文・新文を固定する試験の有無

`docs/plugins.md` を読む Go 試験が検査しているのは、**広告 plugin コマンド名の出現**、**Dialect メソッド名の出現**、および **Markdown の構造・文字コード**（U+FFFD、表のセル数、リンク、タイトル、節索引、サイズ）だけである。散文に書かれた数値（「3 コマンド」「6 コマンド」「12 語」「14 語」）を読んで照合する試験は、`cmd/tei/`・`internal/plugin/`・`tools/` を検索した範囲で**存在しない**。

- 旧文（3 コマンド / 12 語）を固定する試験は無い。したがってこの編集で落ちる試験も無い。実際に HEAD の `docs/plugins.md` から `の3コマンドです`・`は12語` の文字列は消えており（`rg` で 0 件）、旧文を期待する試験があれば落ちるはずだが、そのような試験は無い。
- 新文（6 コマンド / 14 語）を固定する試験も、散文を読むものとしては無い。関連する**挙動**試験（`cmd/tei` の conformance / switch / plan の trust 材料試験、`internal/plugin` の conformance 天井試験）は新文が述べる事実の一部を固定しており、すべて PASS した。ただし `TestPackageConformanceCeilingIsTheUnionOfItsStages` は 14 語の全集合も「14 個」という数も固定せず、8 語の包含と重複なしだけを固定する。

## 失敗がある場合の詳細

なし。上記 19 試験はすべて PASS し、失敗行は無い。

## この確認が確認していないこと

- 編集(a)(b)の**内容の正しさ**は、文書ポリシー試験では検査されない。6 コマンドが実際に `-revocations` を受理すること、`notEstablished[]` が実際に 14 語であることは、この確認の試験だけでは証明されない（一部は `cmd/tei` の関連試験が挙動として固定しているが、14 語の完全な列挙・語数は固定していない）。これらは `plan/evidence/PLUGIN_CLI_LIFECYCLE_MATRIX_2026-12-14/audit-docs-drift.md` の実測記録に依拠しており、本確認はその記録を再測定していない。
- `tools/repository-plan-check` の全試験は実行していない。`docs/plugins.md` を走査対象に含む Markdown 検査のうち、上記に列挙したものを抜粋して実行した。同パッケージの他の試験（`plan/` 対象の設計文書検査など）や、他パッケージの全試験は未実行。
- `go test ./...` によるリポジトリ全体の回帰は未確認。編集は文書 1 ファイル 2 行のみだが、他パッケージへの影響は未確認。
- 編集で追加された `cmd/tei/cli_plugin_trust_material.go:56` というコードパス引用は、`docs/plugins.md` を対象に含む引用検査（`TestDesignDocumentsCiteGoSourcePathsThatExist` は `plan/design` 対象、`TestEntryDocumentsNameExistingPaths` の `entryDocuments` に `docs/plugins.md` は含まれない）では検査されないため、その引用の実在は本確認では確かめていない。
- 文書と evidence 記録（`plan/evidence/PLUGIN_CLI_LIFECYCLE_MATRIX_2026-12-14/README.md` 等）の記述一致は確認していない。
