# DSL Surface の検証信頼性一覧（2026-12-15）

- **位置づけ**: 提案。本Surfaceのガードが「何を守るか」「どう発火するか」を1ページに集めたもの。
- 正本: [実行記録](../../plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md)（reference 398 PASS）、
  [判断材料](DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md)、
  [Owner判断サマリ](DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md)。
- **原則**: 「ガードは検知するはず」ではなく、**合成入力で検知が発火すること**をテストで示す。

## 守っていること（ガードと発火条件）

| 守るもの | ガード | どう発火するか（検知演習） | 実測 |
| --- | --- | --- | --- |
| 製品builtin語彙の分類（47名） | `TestProductBuiltinVocabularyIsClassified` | 架空の未分類builtinとstale分類を合成idで検出（`TestVocabularyDriftDetectionFires`） | 2026-12-15 |
| 参照実装名↔製品builtin（56名） | `TestReferenceImplementationNamesMatchProductBuiltins` | 参照map全体を走査し、製品builtinでも明示のReference固有名でもない名前を検出（`TestReferenceNameGuardFires`）。製品が後から同名を出荷したらstaleとしてFAIL | 2026-12-15 |
| 判断材料の索引と節の一致 | `TestAcceptanceBriefIndexMatchesDecisionSections`・`TestAcceptanceBriefDecisionsRemainUndecided` | 節のみ・行のみの不一致を合成briefで検出（`TestDecisionIndexProblemsFires`） | 2026-12-15 |
| PASS数の一元管理（evidenceが正本） | `TestPassCountIsConsistentAcrossRecords` | 古い数（396 vs 395）を拒否（`TestPassCountMismatchFires`） | 2026-12-15 |
| 射影Workspaceの製品受理 | `TestProjectedOneConceptWorkspaceValidates`・`TestEveryReferenceFixtureProjectsToAValidWorkspace` | 型を`std.unknown`に壊した射影を製品validateがexit非0で拒否（`TestProjectedWorkspaceValidationRefusesABrokenProjection`） | 2026-12-15 |
| 宣言と製品Parserの一致 | `TestDeclarationsAgreeWithTheProductParser`・`TestIntegrationDeclarationsAgreeWithTheProductParser` | 製品Parserで読み、type/data/attribute/relation/keyの事実を突合 | 2026-12-14 |
| 規則と製品Loaderの同値 | `TestLoweredRulesMatchTheProductWorkspaceLoader`ほか同値性テスト | 射影→製品Loader→同じ判定 | 2026-12-14 |
| 診断コードの網羅 | `TestDiagnosticCatalogueIsClassified`・`TestDiagnosticCasesProduceTheirCode`・`TestProducedDiagnosticCasesProduceTheirCode` | 非テストsourceの全`E_*`をcase実発生で分類（未分類はFAIL） | 2026-12-15 |
| Shell出力の形状 | `TestShellObservationsMatchTheExpectedOutput`・`TestShellRowsAndDecisionsMatchTheExpectedOutput` | 期待テキストの全行比較（fixtureと同時更新） | 2026-12-15 |
| 計画索引・節索引・リンク | `TestPlanReadmesMentionEveryEntry`・`TestLargeDocumentsHaveASectionIndex`・`TestMarkdownRelativeLinksResolve`（tools） | 未登録文書・索引欠落・不在リンクでFAIL | 2026-12-15 |
| AELの構成・依存・規約 | `go run ./cmd/tei ael check -root . -format text` | findings>0で非clean | 2026-12-15 |
| 属性型の語彙（製品stdlib 12種） | `TestFixtureAttributeTypesAreProductTypes` | `fixtures/*.dsl`の属性型が製品stdlib型か宣言型でなければFAIL（`std.truth`→`std.boolean`修正の回帰） | 2026-12-15 |
| D5/D6の境界観測（判断はしない） | `TestProjectabilityBoundariesAreReported`・`TestCleanSourceHasNoProjectabilityBoundary`・`TestShellReportsProjectabilityBoundary` | `refutes`の全行読み要求違反とnamespace外宣言を列挙。clean sourceは0件 | 2026-12-15 |
| Musubi G-1（暗黙null除外 vs 明示Policy） | `TestMusubiExampleFromFixtures`・`TestMusubiNullExclusionRequiresExplicitPolicy` | 同じnull行で`absent as zero`は成立、無指定はundecidedを対比 | 2026-12-15 |
| 少数概念で広範な要求 | `TestFewConceptsCoverBroadRequirements`・`TestFewConceptsDeclarations` | 7要求族を1 Sourceと手書きExpectedで固定 | 2026-12-15 |
| 統合デモ（1 Sourceで全表層） | `TestIntegrationSourceCoversEverySurface` | 成立/反例/未読＋Shell＋製品Loader再読の判定一致 | 2026-12-15 |
| 全fixtureの製品validate横断 | `TestEveryReferenceFixtureProjectsToAValidWorkspace` | 妥当はexit 0、境界は拒否理由文字列を要求（skipなし） | 2026-12-15 |


## 実測節への対応

各ガードの実測を、実行記録の節へ対応づける。**未記載**の項目があれば「本一覧が初出」と明示し、記録の追加を次の作業にする（成功として扱わない）。
現在は全行が実測節を持つ。

| 守るもの | evidence の実測節 |
| --- | --- |
| 製品builtin語彙の分類 | §2.27（検知演習）・§2.1（399 PASS） |
| 判断材料の索引・未判断 | §2.28 |
| PASS数の一元管理 | §2.28 |
| 射影Workspaceの製品受理（正例/負例） | §2.17・§2.29 |
| 宣言と製品Parserの一致 | §2.1 |
| 規則と製品Loaderの同値 | §2.6 |
| 診断コードの網羅 | §2.16 |
| Shell出力の形状 | §2.12・§2.15 |
| 計画索引・節索引・リンク | §2.23 |
| AEL | §2.21 |
| 属性型の語彙 | §2.17（型一致がvalidate通過の前提） |
| D5/D6の境界観測 | §2.30（観測の実測）・§2.20（製品側境界の固定） |
| Musubi G-1 | §2.30（sum/meanの対で実測） |
| 少数概念・統合デモ | §2.1（Go試験の内訳に含む） |
| 全fixtureの製品validate横断 | §2.20 |
## この一覧の使い方

1. Owner提示時は本ページで「何がどう守られているか」を先に示し、詳細はevidence節番号へ案内する。
2. ガードを弱める変更（削除・条件緩和）は、対応する検知演習も同時に更新する。
3. 新しいガードを足すときは、**検知演習の行**も追加する（本ページが抜けを検知する）。
