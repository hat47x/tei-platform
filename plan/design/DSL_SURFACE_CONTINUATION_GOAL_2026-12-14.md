# DSL Surface 継続ゴールと受入条件（2026-12-14）

- 位置づけ: 2026-12-14の利用者指示「本作業から継続すべき計画や仕様、他セッションのテーマとの
  隙間にある課題を達成するためのゴールを設定して」に対して、**ゴール内容と受入条件を固定する台帳**。
  セッションのgoalツールへの適用は、直接人間ターンでのみ許可される運用のため、本文書を実行上の
  正本とする（goalシステムの状態に依存しない）。
- 対象: `reference/tei-dsl-surface`（read-only Reference）と製品CLI `tei dsl`（read-only観測路）。
- 正本の実行記録: `plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md`。
  判断材料: `plan/design/DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md`。

## 目的

TEIの標準データ型・データ構造・演算・意味Role・写像を発展させ、括弧省略Clojure系DSL・構造
マクロ・宣言的記述・型付きデータ操作・Shellを共通基盤へ統合し、**少数の基本概念で広範な要求を
表現できること**を実証する。核心は維持し、本作業から継続すべき計画・仕様と他セッションとの
隙間を次の受入条件で埋める（関連: #4359、#2619、#2620）。

## 項目と受入条件

| # | 項目 | 状態 | 受入条件（検証方法） |
| --- | --- | --- | --- |
| 1 | Owner判断材料D1〜D4の確定 | 完了（整理） | D1 JSON案・D2/D4受入条件・D3境界を判断材料に記載し、判断は先取りしない。`TestDslDecideJSONStaysBareUntilD1`が未実装境界を固定 |
| 2 | 製品registry語彙のドリフト検知 | 完了（維持） | `TestProductBuiltinVocabularyIsClassified`が製品全builtinを carried/範囲外に分類。未分類が出たらFAIL。現在47名（carried47/not-carried0（製品の全出荷builtinを運ぶ））。存在量化子はfixture独立Expectedでも固定（`TestExistentialsFromFixtures`） |
| 3 | coverage語彙とunestablished（#8748）の境界 | 完了（維持） | `TestReferenceCoverageVocabularyBoundary`が製品定数と照合し、unestablishedを行集合coverageとして拒否 |
| 4 | 射影Workspaceが製品経路を通る | **進展**（validate通過を製品suiteへ固定） | `TestProjectedOneConceptWorkspaceValidates`（cmd/tei）が製品`validateWorkspace`でexit 0、`TestDslWorkspaceDecidesProjectedOneConcept`が`tei dsl -workspace`でsatisfied/exit 0。reference側`TestOneConceptRelationKeysAreCanonical`等がloweringを固定。実DB・意味受理はNOT RUN（Owner合意待ち） |
| 5 | cmd/tei完走手順 | 完了（維持） | evidence §2.18: 必須PASSコア（Dsl契約・約0.7s）と全件（`-timeout 25m`・環境ゲート・814s実行完走/環境依存FAIL）を区別 |
| 6 | #4169構文参照・Studio一巡（#4583）との境界 | 完了（維持） | `TestDSLHeadsAreNotProductTopLevelDeclarations`（製品宣言表と生成文書にDSL頭が無い）、`TestProductLoaderDoesNotReadDSLFiles`（`.dsl`非読取） |
| 10 | 統合デモ（1 Sourceで型・マクロ・Relation・6族operator・Shell・射影） | 完了 | `TestIntegrationSourceCoversEverySurface`が成立/反例/未読＋Shell＋製品Loader再読の判定一致を固定 |
| 9 | Musubi式DSLとの写像（#4361/MUS-03） | 完了 | 6演算の写像を実装名で固定し、G-1（暗黙NULL除外vs明示Policy）を対で実証（`TestMusubiNullExclusionRequiresExplicitPolicy`） |
| 8 | 少数概念で広範な要求の実証 | 完了 | `TestFewConceptsCoverBroadRequirements`が7要求族を1 Source＋手書きExpectedで固定、`TestShellObservationsMatchTheExpectedOutput`が記述出力を期待テキストで固定 |\n| 7 | 最新mainへの追随と製品変化の検知 | 継続 | 毎ラウンドrebaseし、`go build ./cmd/tei`・reference全体・cmd必須PASSコア・drift guardを再実行。失敗したら追随か明示的範囲外化を判断 |

## 製品変化の検知機構（追随の判断点）

- builtin追加・改名 → `TestProductBuiltinVocabularyIsClassified`／
  `TestReferenceImplementationNamesMatchProductBuiltins`がFAIL。追随するか範囲外へ分類する。
- parser/loaderのSource選択変更 → `TestProductLoaderDoesNotReadDSLFiles`／
  `TestDSLHeadsAreNotProductTopLevelDeclarations`が変化を検知（D2判断の前提が動く）。
- coverage語彙変更 → `TestReferenceCoverageVocabularyBoundary`が製品定数不一致でFAIL。
- 射影の受理変更 → `TestProjectedOneConceptWorkspaceValidates`（cmd/tei）がFAIL。

## Owner判断または設計決定が前提の境界（先取りしない）

- D1 catalogue掲載（`tei.cli.dsl/v0`のJSON契約・`tei commands`更新）
- D2 `.dsl`の製品Source化（Language Plugin・#6105/#1251）
- D3 row-scope規則の`per`運搬（製品`semantic.Validation`）
- D4 Data表の属性修飾・Relation（製品`ParseDataTable`側の拡張が前提）
- スカラScopeの意味（製品設計文書に定義が無い。意味決定後に独立Expectedを写す）
- 意味受理・実Provider/DB・`targetgen`・Stage1→Stage2

## 委任の実測（2026-12-14）

`subagent_oss`への委任は**多数回試行**（実装・監査・小タスク。個別の成否は以下の列挙のとおり）。**有用な報告は少数**で、
委任の成否にかかわらず最終根拠は自分で再測定する。
（`read-golden-drift`: goldenのdrift要因と更新規約、`read-status-dsl`: `tei commands`は全一覧でない旨の確認、
`read-validate-codes`: 製品validate診断の一部列挙、`read-operator-namespace`: namespace規則のfile:lineと参照の非対称、
`read-absent-policy`: absent as 4名と参照Gap、`read-example-requirement`: 例示表要件と参照の差）。
（`read-musubi-map`: 写像表の演算・G-1・資格文、`read-integration-fixture`: 統合fixtureの宣言読解（1件の誤指摘を訂正）、
`read-concepts-claims`: 概念fixtureとREADME主張の突合＝claim-gapなし）。残り5回は無報告失敗または無言終了。
委任報告は**レビューで再測定**する: `read-integration-fixture`の「`demo.line`が未宣言」という指摘は、
マクロ`defline Line`の展開後には`demo.line`が実在するため**誤り**（`TestIntegrationDeclarationsAgreeWithTheProductParser`が
製品Parserの読取と一致を固定）。子の指摘は自前の検証と突合してから採用する。
`crowllm`直指定はセッション不許可、Codex CLIは利用上限のため、本セッションの実作業は
親エージェントが引き取る。委任結果を採用する場合は、子の報告を再測定してから統合する。


## 他セッションのDSL成果（棚卸し 2026-12-15）

- `origin/main`に未mergeのDSL関連branchは2本: `test/dsl-shell-workspace-boundary-20261206`（4コミット、
  `tools/reference-dsl-shell/`・`reference/dsl-language-plugin/comparison_form.go`・workspace境界試験を追加）と
  `recovery/dsl-shell-lock-wasi-20261207`（2コミット）。どちらも最終更新は2026-12-07。
- **本worktreeの変更ファイル（`reference/tei-dsl-surface/`・`cmd/tei/cli_dsl*.go`）との重複は無い**。
  再利用候補は`comparison_form.go`（構文比較）で、本Surfaceの「3表層がbyte一致」主張と接続し得るが、
  未mergeのため本セッションでは**入手不可（UNVERIFIED）**。merge後に意味の正本関係を確認してから再利用する。
- `origin/main`にmerge済みのDSL関連は`reference/dsl-language-plugin`（製品Parserを呼ぶ最小片）のみで、
  本SurfaceはそのParserを再実装せず宣言一致をテストで固定している（既存「との関係」節）。

## NOW道1〜5との接続点（実測 2026-12-15）

- `plan/NOW.md`の5ステップは「実PostgreSQLで受注一件を読み、規則の答えを出し、規則を1つ追加し、
  `tei validate`を通し、生成Webで同じ答えを見る」。`tei validate`は**ステップ4**で明示され、
  射影Workspace（native `.tei`＋`tei.authoring/v1` Markdown）が受理されることが前提。
- **ステップ1**が最初に実DBを要する（読み取り専用の射影だけでは行を供給できない）。
  本worktreeの受入材料は、射影Workspaceが`tei validate`を通ることまでを実測済みで、
  実DB読取はOwner合意と環境（DSN）が前提（NOT RUN）。
- `plan/NOW.md`の「Batch意味のDSL統合（W4の残り）も実装済み」は**ETL batchの宣言的DSL**を指し、
  本Surface（括弧省略Clojure系・`tei dsl`）とは別物。混同しない。
## 毎ラウンドの進め方

1. `git fetch origin main` → rebase → `go build ./cmd/tei` → `go run ./cmd/tei ael check -root . -format text`（変更前後でcleanを確認）。
2. `go test ./reference/tei-dsl-surface/...`（375 PASS基準）、`go test ./reference/... -timeout 20m`（exit 0）。
3. `go test ./cmd/tei -run 'TestDsl|TestAcceptedCommandsMatchDispatch|TestSharedFlagNamesFollowTheDispatchTable|TestCommandCatalogReadOnlyDiscovery|TestProjectedOneConceptWorkspaceValidates'`。
4. drift guardの結果を確認し、製品変化があれば追随か範囲外化を行う。
5. evidence／チェックリストのbase・count・PASS/NOT RUN区分を更新し、独立Expectedを足したら試験名を記録。
