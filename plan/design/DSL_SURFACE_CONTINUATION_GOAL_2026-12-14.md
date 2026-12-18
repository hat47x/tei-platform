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

## 委任の実測（2026-12-15 更新）

`subagent_oss`への委任は**合計21回**（実装1・小タスク20）。**採用に至った報告は13回**、
**無報告/失敗は8回**。成否にかかわらず、採用した報告はすべて**自分で再測定**した。

**採用した報告（再測定してから統合）**

- `audit-diagnostic-cases`: caseの誠実性とガードの穴（数値「77件」は再測定で67件と訂正）。
- `read-musubi-map` / `read-absent-policy`: Musubi演算・G-1・`absent as`4名と参照Gap。
- `read-integration-fixture` / `read-concepts-claims`: 統合fixtureと概念fixtureの読解（後者はclaim-gapなしを裏付け、前者の誤指摘1件を訂正）。
- `read-status-dsl` / `read-golden-drift`: 文書の非主張とgoldenのドリフト要因。
- `read-validate-codes` / `read-operator-namespace` / `read-example-requirement` / `read-now-steps`: 製品validate診断・namespace規則・例示表要件・NOW5ステップ（いずれもfile:line付き）。
- `read-a-items`: A2/A4の具体コマンド欠落（三リストへ反映）。

**無報告/失敗**（採用せず、自分で実施）: `probe-diag-shapes`・`impl-more-diag-cases`・
`audit-operator-guide`・`read-other-worktrees`・`read-namespace-rationale`・`read-d2-d3-basis`・
`read-doc-quality`・`read-d1-d4-options`（最後は子が正しいworktreeを解決できず）。

**運用**: ①子には再委任禁止・変更ファイル/実テスト/未達の報告を明示。②報告の数値・引用は
再測定した値だけを採用する。③失敗した作業は親が引き取る。④委任先の追加（`crowllm`等）は
セッションの許可の問題であり、許可されていない経路を試した回数は成功と数えない。


## 委任の費用対効果と継続方針（2026-12-15）

- **採用率**: 21回中13回（約62%）。内訳は**読み取り専用の小タスク**が採用の大半で、
  書き込みを伴う実装委任は0回（依頼自体が失敗）。
- **コスト**: 採用した報告もすべて**再測定**が必要（数値・引用・前提のいずれかが違う例が複数）。
  無報告/失敗8回は、待ち時間と再試行のコストのみで成果0。
- **価値**: 読み取り専用の探索（file:line付きの根拠、文書の非主張、goldenのドリフト要因）は、
  親の読解を短縮する点で有効。書き込み・設計判断・統合は親が行う方が速く、責任も明確。

**継続方針**
1. 委任は**読み取り専用・単一目的・小さい**タスクに限る（探索、突合、読解）。
2. 書き込み・設計判断・意味受理・統合は**親が行う**（委任しない）。
3. 子の報告は**数値と引用を再測定**してから採用し、誤りは訂正して記録する。
4. 失敗した委任は**親が引き取り**、試行回数を成果として数えない。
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
