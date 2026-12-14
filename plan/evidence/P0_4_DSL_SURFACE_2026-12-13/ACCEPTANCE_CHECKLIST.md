# DSL Surface 受入チェックリスト（2026-12-13）

- 対象: `reference/tei-dsl-surface`（read-only Reference）と製品CLI `tei dsl`（read-only観測路）。
- 状態の読み方: **PASS**＝記録済みの独立Expected・実測で確認。**UNVERIFIED**＝実装はあるが
  意味受理・外部作用の確認ではない。**NOT RUN**＝未実施。**OWNER**＝判断待ち。
- 正本の実行記録: `plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md`。
  本書が名指す`Test...`は`TestEvidenceNamesReferencedTests`が実在を検査する（名前の漂流防止）。

## 統合面

記録時点のreference testは**413 PASS**（`TestAcceptanceChecklistPassRowsNameATest`が各PASS行の試験名を検査）。

| 面 | 状態 | 根拠 | 主な試験 |
| --- | --- | --- | --- |
| Semantic Namespace候補へのlowering | PASS | 型・Data・Relation・Operator・Rule・Mapping・Role | `TestLoweredRulesMatchTheProductWorkspaceLoader` |
| 製品Rule-authoring Parserとの同一Source | PASS | 同じSourceから同じ構造の候補 | `TestSameSourceIsReadByTheProductRuleAuthoringSurface` |
| 製品Workspace Loaderとの同値（限定） | PASS | 3 fixtureのnamespace JSON一致 | `TestSecondDomainMatchesTheProductWorkspaceLoader` |
| Markdown定義regionの再利用 | PASS | 製品Scanner＋Mask | `TestMarkdownDefinitionRegionIsRead` |
| Data item table（5列） | PASS | `ParseDataTable`→data形式、製品LoaderとData一致 | `TestDataTableSourceLowersToTheSameNamespaceAsTheProductLoader` |
| 例示表（read/write/role） | PASS | 製品Loader往復、example role保持、型付きセル | `TestProjectedExamplesKeepTheExampleRole` |
| native/authoring/example射影 | PASS | 製品Workspaceで再読・namespace/例一致 | `TestFullDslSourceProjectsIntoAProductWorkspace` |
| 契約と実装選択の分離 | PASS | `implement`、未選択拒否、builtin名照合 | `TestSelectedImplementationTheReferenceDoesNotProvideIsRefusedAtEvaluation` |
| 行スコープ演算 | PASS | Tri・Coverage・空関係fold・定数・`per`必須 | `TestRowScopedRuleWithoutScopeIsRefused` |
| Scope（per relation） | PASS | target検査、未知scope拒否、射影 | `TestScopeRelationIsRecordedAndProjected` |
| 宣言順・複数Source | PASS | 規則より先に宣言をlowering | `TestCrossSourceRuleAndDefinitionsLowerTheSame` |
| 構造マクロ | PASS | params／template、再帰展開、循環拒否 | `TestRecursiveMacroIsRefused` |
| Role投影・形状検査 | PASS | role最小形、`:check-roles` | `TestValidateRolesRefusesAHalfShape` |
| 参照検査 | PASS | 同namespaceのrelation target・型参照 | `TestValidateReferencesFindsUnknownType` |
| 行集合の型検査 | PASS | data/属性ID・値型、`:check-rows` | `TestValidateRowsFindsAWrongValueType` |
| 製品Workspace直接読取 | PASS | `workspace.Load`のNamespace/選択/例示 | `TestLoadWorkspaceReconstructsTheProductDeclarations` |
| 製品CLI `tei dsl` | PASS | read-only観測路、exit code、契約試験 | `TestDslCommandDecidesWithTheShellExitCodes` |
| truth predicate（型付き操作） | PASS | `tei.truth.is-false`（true=not-satisfied・false=satisfied・absent/unread=undecided・number拒否）と行スコープ`tei.truth.every-is-false`（true行で反例・absent/unreadでundecided・空関係成立）を製品意味で固定 | `TestTruthIsFalseDecidesPresentTruths`・`TestEveryIsFalseDecidesRows` |
| 診断コード分類 | PASS | 非テストsourceの全E_*コードを case実発生／言及／未作成理由つきに分類。未分類はFAIL。全93コードを実発生caseで固定（67+26件）。文字列言及だけでは分類しない | `TestDiagnosticCatalogueIsClassified`・`TestDiagnosticCasesProduceTheirCode` |
| 製品Parserとの宣言一致 | PASS | 射影nativeを製品`ParseSemanticFile`で読み、本Surfaceのloweringと宣言（type/data/attribute/relation/key）が一致（マクロ生成Data含む） | `TestDeclarationsAgreeWithTheProductParser`・`TestIntegrationDeclarationsAgreeWithTheProductParser` |
| presence/truth族fixture独立Expected | PASS | `values.demo.dsl`＋`rows.values.json`＋`expected.values.json`：値・absent・unreadの3状態を含む行集合で7 rule | `TestValuesFromFixtures` |
| day族fixture独立Expected | PASS | `days.demo.dsl`＋`rows.days.json`＋`expected.days.json`：単一レコード反例と行スコープ成立/反例/witnessを1行集合で | `TestDaysFromFixtures` |
| any行形（型付き操作） | PASS | `every-different-from`／`some-different-from`：∀/∃、未読undecided、空関係every成立·some反例 | `TestAnyEveryDifferentFrom`·`TestAnySomeDifferentFrom` |
| Musubi worked example | PASS | sum（absent as zeroでnull除外再現）・mean（同じnullでundecided）・distinct・non-emptyを1 Relationで | `TestMusubiExampleFromFixtures` |
| 単一ページ上のShell | PASS | 1ページ由来Workspaceで`:show data/rules/examples`・`:check-projectability`・`:decide`・`:check-examples`がShellOK | `TestShellRunsOnTheSingleMarkdownPage` |
| 括弧省略構文のフェンス内等価 | PASS | インデント綴りと丸括弧綴りが同一Namespace、角括弧の複数行グループが1 Data | `TestFencedParenSpellingMatchesIndentedSpelling`・`TestFencedMultilineBracketGroupIsOneData` |
| マクロ・型valuesの配置非依存 | PASS | マクロ生成`demo.extra`と型values A/Bが、射影後・製品再読後も同一 | `TestBothPlacementsDecideTheSameRule` |
| 例示表の往復一致 | PASS | 射影Markdownを読み戻すとData・見出し・セル・期待が同一 | `TestProjectedExamplesReadBackIdentically` |
| 例示表の配置非依存 | PASS | 単一ページの期待と射影済み例示表でchecks同一・mismatches0 | `TestBothPlacementsCheckTheSameExamples` |
| 配置非依存（単一ページvs製品分割） | PASS | 両配置で同じ判定・同じ規則/operator id。射影のper書き過ぎバグ（operator accepts no scope）を修正 | `TestBothPlacementsDecideTheSameRule` |
| 単一Markdownホームページ | PASS | 参照は定義＋規則＋例を1 `.tei.md`で読む。製品は`*.tei.md`の定義を`rule authoring source`として拒否（境界を固定） | `TestSingleMarkdownHomePageCarriesTheWholeSource`・`TestSingleMarkdownHomePageIsARefusedProductLayout` |
| Owner提示前チェックリスト | PASS | 10項目（最新main・AEL・全体/個別406・cmd必須/横断/負例・plan-check・数値一致・索引・リンク）と提示時のNOT RUN/UNVERIFIEDを1ページ化 | `TestOwnerDocumentClusterIsConnected` |
| Owner向け文書の相互リンク | PASS | サマリ→詳細→下書き→手順→evidenceの約束リンクを検査（残作業・台帳の欠落を検出して追記） | `TestOwnerDocumentClusterIsConnected` |
| 判断の記録書式 | PASS | Ownerサマリに決定日・判断者・選択肢・理由・受入条件写し先・置換/維持・確認のテンプレート | `TestOwnerSummaryCoversEveryDecision` |
| 判断前確認コマンドの集約 | PASS | OwnerサマリがD1〜D7のread-only確認コマンドと期待を1表で提示 | `TestOwnerSummaryCoversEveryDecision` |
| D1/D4/D7の判断前確認 | PASS | `tei commands`にdsl無し、5列表のdescription/display投影と列外拒否、`:check`のok/mismatch | `TestDecisionOptionsCanBeEnumeratedFromTheCLI`・`TestDataTableColumnsFixtureProjectsFiveColumns` |
| D2/D3の判断前確認 | PASS | `.dsl`のみWorkspaceはvalidateが警告・exit 0（読まない）、`-project`は`per`を残すが製品再読でScopeRelation空・E_RULE_SCOPE（運搬の差） | `TestDecisionOptionsCanBeEnumeratedFromTheCLI` |
| D5/D6の対象集合をCLIで列挙 | PASS | briefのD5/D6に`sales.partial`/`aggregates`の`-check-projectability`実行例を記載 | `TestDecisionOptionsCanBeEnumeratedFromTheCLI` |
| CLIにも射影可能性観測 | PASS | `tei dsl -check-projectability`がclean→ok/0、境界→code/1。usageにflag名 | `TestDslCheckProjectabilityFromTheCLI`・`TestDslUsageListsTheProjectabilityFlag` |
| 参照実装名の検知演習 | PASS | 参照map全56名を走査し、製品builtin/明示Reference固有名以外を検出。製品が同名を出荷したらstaleでFAIL | `TestReferenceNameGuardFires` |
| 委任の費用対効果と継続方針 | PASS | 採用率・再測定コスト・読み取り専用に限る方針・失敗は親が引き取る規約を記載 | `TestDelegationPolicyIsRecorded` |
| 委任の採用/失敗の記録 | PASS | 台帳が採用13・無報告/失敗8を列挙し、採用は再測定したという規約を明記 | `TestDelegationRecordListsBothHalves` |
| 一覧から実測節への対応 | PASS | 各ガードをevidence節（§2.x）へ対応づけ、引用節の実在を検査。未記載は初出として明示 | `TestReliabilityPageMapsGuardsToEvidenceSections` |
| 検証信頼性の一覧 | PASS | 守るもの・ガード・発火条件を1ページ化し、引用した検知演習テストの実在を検査 | `TestReliabilityPageNamesTheDetectionExercises` |
| 実演の検知演習（validate負例） | PASS | 型を`std.unknown`に壊した射影を製品validateがexit非0で拒否し、`UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE`を名指す | `TestProjectedWorkspaceValidationRefusesABrokenProjection` |
| 記録ガードの検知演習 | PASS | 索引不一致（節のみ／行のみ）とPASS数不一致（396 vs 395）を合成入力で拒否できることを固定 | `TestDecisionIndexProblemsFires`・`TestPassCountMismatchFires` |
| 語彙ドリフト検知の演習 | PASS | 架空の未分類builtinとstale分類で検知が発火することを合成idで固定 | `TestVocabularyDriftDetectionFires` |
| 残作業の三分割 | PASS | 本worktreeで可能A／Owner判断B（D1〜D7・スカラScope）／環境前提C（NOT RUN）を一覧化 | `TestRemainingWorkSplitsTheThreeBuckets` |
| 計画索引の整合 | PASS | plan/design・plan/evidence・reference/READMEへの登録と節の索引・相対リンク修正後、repository-plan-checkがexit 0 | `TestPlanReadmesMentionEveryEntry`・`TestEveryPlanPageIsReachable` |
| 判断後の作業手順 | PASS | 段ごとのブランチ名・PR単位・AEL/件数/未判断の完了条件を記載 | `TestPostDecisionProcedureCoversTheDecisions` |
| 差分ゼロ確認の1コマンド | PASS | 証拠にrebase/build/AEL/reference/cmd横断/全体を1コマンド列で記載し、実測結果を記録 | `TestEvidenceStatesTheZeroDifferenceCommand` |
| PASS数の一元管理 | PASS | evidenceの件数を正本とし、チェックリスト・brief・サマリの件数が一致することを検査（チェックリストの373残存を検出して修正） | `TestPassCountIsConsistentAcrossRecords` |
| 判断の実行順序 | PASS | D1〜D7の段（独立/連鎖/構文追加）と同一ファイルの並列禁止を記載 | `TestDecisionDraftsStateTheExecutionOrder` |
| 判断後の受入条件下書き | PASS | D1〜D7各節に追加試験名・期待・変更対象・**置換対象／維持**の既存テストがあり、briefへリンク | `TestDecisionAcceptanceDraftsCoverEveryDecision` |
| 判断節の構成要素 | PASS | 各D節が現状・選択肢・（問いまたは受入条件）を保つ（D4の欠落2件を検出して追記） | `TestEveryDecisionSectionKeepsItsParts` |
| Owner判断サマリの網羅 | PASS | 1ページ要約がD1〜D7を全て載せ、briefへリンクする | `TestOwnerSummaryCoversEveryDecision` |
| 受入briefの索引と節の一致 | PASS | D索引行と`## D<N>.`節の集合が一致し、全行が「未判断」を保つ（判断材料の取りこぼし・暗黙採用を検知） | `TestAcceptanceBriefIndexMatchesDecisionSections`・`TestAcceptanceBriefDecisionsRemainUndecided` |
| 部分読みpolicyのrow-scoped実証 | PASS | partial行でrefuteはnot-satisfied/partial、witness無しはundecided/partial（D5選Aでもpolicyは残る） | `TestRowScopedRefutationSettlesOnPartialRead` |
| AEL check | clean（コマンド実行・単位試験ではない） | `go run ./cmd/tei ael check -root . -format text` が findings=0/errors=0/clean（exit 0） | 2026-12-15実行 |
| Shellの`:check-projectability` | PASS | 境界ありは`product boundary <code>`＋ShellFalse、無しは`ok projectability`。help一覧にも登録 | `TestShellReportsProjectabilityBoundary`・`TestShellHelpListsEveryCommand` |
| 製品射影可能性の境界観測 | PASS | `ProjectabilityBoundaries`がrefutes-on-per-record（D5）とnamespace外宣言（D6）を列挙し、clean sourceは0件 | `TestProjectabilityBoundariesAreReported`・`TestCleanSourceHasNoProjectabilityBoundary` |
| absent as 4名（zero/empty/false/open） | PASS | `open`は方向依存（下限=最早日/上限=最末日）で欠落の制約を無くし、`false`はtruth。写像なしはundecided | `TestOpenDayBoundsConstrainNothing`・`TestAbsentFalseTruth` |
| 全fixtureの製品validate横断 | PASS | 全`fixtures/*.dsl`を射影→製品validate。妥当はexit 0、境界は拒否理由文字列を要求（skipなし） | `TestEveryReferenceFixtureProjectsToAValidWorkspace` |
| 属性型語彙の製品stdlib一致 | PASS | `fixtures/*.dsl`の属性型が製品stdlib型（12種）か宣言型のみ。`std.truth`→`std.boolean`修正の回帰 | `TestFixtureAttributeTypesAreProductTypes` |
| CLI `-project-native` の製品Parser受理 | PASS | `tei dsl -file integration.demo.dsl -project-native`の印字を製品Parserで読み、データ2件を含む | `TestDslProjectNativeIsReadableByTheProductParser` |
| Shell判定路のgolden | PASS | `:rows`・`:check-rows`・`:decide`（反例/証拠）・`:digest session`の出力を全行比較、exit=ShellFalse | `TestShellRowsAndDecisionsMatchTheExpectedOutput` |
| 統合デモ（1 Sourceで全表層） | PASS | 6族のoperatorを1 Sourceで宣言し、成立/反例/未読の3判定＋Shell＋射影再読の判定一致 | `TestIntegrationSourceCoversEverySurface` |
| Musubi写像（#4361比較材料） | PASS | 6演算の写像先が参照に実在。G-1（暗黙NULL除外）は`absent as zero`明示で成立／無指定でundecided | `TestMusubiOperationMapIsCarried`・`TestMusubiNullExclusionRequiresExplicitPolicy` |
| day族（型付き操作） | PASS | `before`厳密・`not-before`／`not-after`等号含む・行スコープ4種。日付は`parseCalendarDay`で検査、不正は`E_TYPE`、未読undecided | `TestDayBeforeIsStrict`・`TestDayNotBeforeAndNotAfterIncludeEquality` |
| truth肯定形（型付き操作） | PASS | `is-true`／`every-is-true`が同じ三状態で逆の問いに答える | `TestTruthIsTrueAndEveryIsTrue` |
| presence/truth存在dual（型付き操作） | PASS | `some-present`／`some-absent`／`truth.some-is-true`／`some-is-false`。witness確定・未読undecided・空関係反例 | `TestPresenceSomePresentAndAbsent`・`TestTruthSomeIsTrueAndFalse` |
| number行スコープ形（型付き操作） | PASS | `every-non-negative`／`every-non-zero`／`every-at-least`／`some-negative`／`some-zero`。境界含む・空関係every成立/some反例 | `TestNumberEveryNonNegativeAndNonZero` |
| number単面形（型付き操作） | PASS | `at-most`／`at-least`が境界を含み、`non-zero`が符号非依存 | `TestNumberAtMostAndAtLeastIncludeTheBound`・`TestNumberNonZero` |
| text長（型付き操作） | PASS | `at-most-length`：1文字=1コードポイント（絵文字1・"25"は2・空0）、非整数limitは`E_OPERATION` | `TestTextAtMostLengthCountsCodePoints` |
| any predicate（型付き操作） | PASS | `same-as`／`different-from`が読まれた型ごとに比較（number 5とtext "5"は別値）、未読はundecided | `TestAnySameAsComparesTypedValues` |
| text predicate（型付き操作） | PASS | `same-as`（2 textの等値）・`every-same-as`・`some-different-from`・`some-empty`を行単位比較で固定（空textは値） | `TestTextSameAsDecidesTwoTexts`・`TestTextEverySameAsAndSomeDifferent` |
| presence predicate（型付き操作） | PASS | `is-absent`／`is-present`の3状態区別と、行スコープ`every-present`／`every-absent`（値行/空セル行が答え・未読undecided・空関係成立） | `TestPresenceIsAbsentDecidesThreeStates`・`TestPresenceEveryDecidesRows` |
| 診断コード分類 | PASS | 非テストsourceの全E_*コードを case実発生／言及／未作成理由つきに分類。未分類はFAIL。全93コードを実発生caseで固定（67+26件）。文字列言及だけでは分類しない | `TestDiagnosticCatalogueIsClassified`・`TestDiagnosticCasesProduceTheirCode` |
| 製品Parserとの宣言一致 | PASS | 射影nativeを製品`ParseSemanticFile`で読み、本Surfaceのloweringと宣言（type/data/attribute/relation/key）が一致（マクロ生成Data含む） | `TestDeclarationsAgreeWithTheProductParser`・`TestIntegrationDeclarationsAgreeWithTheProductParser` |
| presence/truth族fixture独立Expected | PASS | `values.demo.dsl`＋`rows.values.json`＋`expected.values.json`：値・absent・unreadの3状態を含む行集合で7 rule | `TestValuesFromFixtures` |
| day族fixture独立Expected | PASS | `days.demo.dsl`＋`rows.days.json`＋`expected.days.json`：単一レコード反例と行スコープ成立/反例/witnessを1行集合で | `TestDaysFromFixtures` |
| any行形（型付き操作） | PASS | `every-different-from`／`some-different-from`：∀/∃、未読undecided、空関係every成立·some反例 | `TestAnyEveryDifferentFrom`·`TestAnySomeDifferentFrom` |
| Musubi worked example | PASS | sum（absent as zeroでnull除外再現）・mean（同じnullでundecided）・distinct・non-emptyを1 Relationで | `TestMusubiExampleFromFixtures` |
| 単一ページ上のShell | PASS | 1ページ由来Workspaceで`:show data/rules/examples`・`:check-projectability`・`:decide`・`:check-examples`がShellOK | `TestShellRunsOnTheSingleMarkdownPage` |
| 括弧省略構文のフェンス内等価 | PASS | インデント綴りと丸括弧綴りが同一Namespace、角括弧の複数行グループが1 Data | `TestFencedParenSpellingMatchesIndentedSpelling`・`TestFencedMultilineBracketGroupIsOneData` |
| マクロ・型valuesの配置非依存 | PASS | マクロ生成`demo.extra`と型values A/Bが、射影後・製品再読後も同一 | `TestBothPlacementsDecideTheSameRule` |
| 例示表の往復一致 | PASS | 射影Markdownを読み戻すとData・見出し・セル・期待が同一 | `TestProjectedExamplesReadBackIdentically` |
| 例示表の配置非依存 | PASS | 単一ページの期待と射影済み例示表でchecks同一・mismatches0 | `TestBothPlacementsCheckTheSameExamples` |
| 配置非依存（単一ページvs製品分割） | PASS | 両配置で同じ判定・同じ規則/operator id。射影のper書き過ぎバグ（operator accepts no scope）を修正 | `TestBothPlacementsDecideTheSameRule` |
| 単一Markdownホームページ | PASS | 参照は定義＋規則＋例を1 `.tei.md`で読む。製品は`*.tei.md`の定義を`rule authoring source`として拒否（境界を固定） | `TestSingleMarkdownHomePageCarriesTheWholeSource`・`TestSingleMarkdownHomePageIsARefusedProductLayout` |
| Owner提示前チェックリスト | PASS | 10項目（最新main・AEL・全体/個別406・cmd必須/横断/負例・plan-check・数値一致・索引・リンク）と提示時のNOT RUN/UNVERIFIEDを1ページ化 | `TestOwnerDocumentClusterIsConnected` |
| Owner向け文書の相互リンク | PASS | サマリ→詳細→下書き→手順→evidenceの約束リンクを検査（残作業・台帳の欠落を検出して追記） | `TestOwnerDocumentClusterIsConnected` |
| 判断の記録書式 | PASS | Ownerサマリに決定日・判断者・選択肢・理由・受入条件写し先・置換/維持・確認のテンプレート | `TestOwnerSummaryCoversEveryDecision` |
| 判断前確認コマンドの集約 | PASS | OwnerサマリがD1〜D7のread-only確認コマンドと期待を1表で提示 | `TestOwnerSummaryCoversEveryDecision` |
| D1/D4/D7の判断前確認 | PASS | `tei commands`にdsl無し、5列表のdescription/display投影と列外拒否、`:check`のok/mismatch | `TestDecisionOptionsCanBeEnumeratedFromTheCLI`・`TestDataTableColumnsFixtureProjectsFiveColumns` |
| D2/D3の判断前確認 | PASS | `.dsl`のみWorkspaceはvalidateが警告・exit 0（読まない）、`-project`は`per`を残すが製品再読でScopeRelation空・E_RULE_SCOPE（運搬の差） | `TestDecisionOptionsCanBeEnumeratedFromTheCLI` |
| D5/D6の対象集合をCLIで列挙 | PASS | briefのD5/D6に`sales.partial`/`aggregates`の`-check-projectability`実行例を記載 | `TestDecisionOptionsCanBeEnumeratedFromTheCLI` |
| CLIにも射影可能性観測 | PASS | `tei dsl -check-projectability`がclean→ok/0、境界→code/1。usageにflag名 | `TestDslCheckProjectabilityFromTheCLI`・`TestDslUsageListsTheProjectabilityFlag` |
| 参照実装名の検知演習 | PASS | 参照map全56名を走査し、製品builtin/明示Reference固有名以外を検出。製品が同名を出荷したらstaleでFAIL | `TestReferenceNameGuardFires` |
| 委任の費用対効果と継続方針 | PASS | 採用率・再測定コスト・読み取り専用に限る方針・失敗は親が引き取る規約を記載 | `TestDelegationPolicyIsRecorded` |
| 委任の採用/失敗の記録 | PASS | 台帳が採用13・無報告/失敗8を列挙し、採用は再測定したという規約を明記 | `TestDelegationRecordListsBothHalves` |
| 一覧から実測節への対応 | PASS | 各ガードをevidence節（§2.x）へ対応づけ、引用節の実在を検査。未記載は初出として明示 | `TestReliabilityPageMapsGuardsToEvidenceSections` |
| 検証信頼性の一覧 | PASS | 守るもの・ガード・発火条件を1ページ化し、引用した検知演習テストの実在を検査 | `TestReliabilityPageNamesTheDetectionExercises` |
| 実演の検知演習（validate負例） | PASS | 型を`std.unknown`に壊した射影を製品validateがexit非0で拒否し、`UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE`を名指す | `TestProjectedWorkspaceValidationRefusesABrokenProjection` |
| 記録ガードの検知演習 | PASS | 索引不一致（節のみ／行のみ）とPASS数不一致（396 vs 395）を合成入力で拒否できることを固定 | `TestDecisionIndexProblemsFires`・`TestPassCountMismatchFires` |
| 語彙ドリフト検知の演習 | PASS | 架空の未分類builtinとstale分類で検知が発火することを合成idで固定 | `TestVocabularyDriftDetectionFires` |
| 残作業の三分割 | PASS | 本worktreeで可能A／Owner判断B（D1〜D7・スカラScope）／環境前提C（NOT RUN）を一覧化 | `TestRemainingWorkSplitsTheThreeBuckets` |
| 計画索引の整合 | PASS | plan/design・plan/evidence・reference/READMEへの登録と節の索引・相対リンク修正後、repository-plan-checkがexit 0 | `TestPlanReadmesMentionEveryEntry`・`TestEveryPlanPageIsReachable` |
| 判断後の作業手順 | PASS | 段ごとのブランチ名・PR単位・AEL/件数/未判断の完了条件を記載 | `TestPostDecisionProcedureCoversTheDecisions` |
| 差分ゼロ確認の1コマンド | PASS | 証拠にrebase/build/AEL/reference/cmd横断/全体を1コマンド列で記載し、実測結果を記録 | `TestEvidenceStatesTheZeroDifferenceCommand` |
| PASS数の一元管理 | PASS | evidenceの件数を正本とし、チェックリスト・brief・サマリの件数が一致することを検査（チェックリストの373残存を検出して修正） | `TestPassCountIsConsistentAcrossRecords` |
| 判断の実行順序 | PASS | D1〜D7の段（独立/連鎖/構文追加）と同一ファイルの並列禁止を記載 | `TestDecisionDraftsStateTheExecutionOrder` |
| 判断後の受入条件下書き | PASS | D1〜D7各節に追加試験名・期待・変更対象・**置換対象／維持**の既存テストがあり、briefへリンク | `TestDecisionAcceptanceDraftsCoverEveryDecision` |
| 判断節の構成要素 | PASS | 各D節が現状・選択肢・（問いまたは受入条件）を保つ（D4の欠落2件を検出して追記） | `TestEveryDecisionSectionKeepsItsParts` |
| Owner判断サマリの網羅 | PASS | 1ページ要約がD1〜D7を全て載せ、briefへリンクする | `TestOwnerSummaryCoversEveryDecision` |
| 受入briefの索引と節の一致 | PASS | D索引行と`## D<N>.`節の集合が一致し、全行が「未判断」を保つ（判断材料の取りこぼし・暗黙採用を検知） | `TestAcceptanceBriefIndexMatchesDecisionSections`・`TestAcceptanceBriefDecisionsRemainUndecided` |
| 部分読みpolicyのrow-scoped実証 | PASS | partial行でrefuteはnot-satisfied/partial、witness無しはundecided/partial（D5選Aでもpolicyは残る） | `TestRowScopedRefutationSettlesOnPartialRead` |
| AEL check | clean（コマンド実行・単位試験ではない） | `go run ./cmd/tei ael check -root . -format text` が findings=0/errors=0/clean（exit 0） | 2026-12-15実行 |
| Shellの`:check-projectability` | PASS | 境界ありは`product boundary <code>`＋ShellFalse、無しは`ok projectability`。help一覧にも登録 | `TestShellReportsProjectabilityBoundary`・`TestShellHelpListsEveryCommand` |
| 製品射影可能性の境界観測 | PASS | `ProjectabilityBoundaries`がrefutes-on-per-record（D5）とnamespace外宣言（D6）を列挙し、clean sourceは0件 | `TestProjectabilityBoundariesAreReported`・`TestCleanSourceHasNoProjectabilityBoundary` |
| absent as 4名（zero/empty/false/open） | PASS | `open`は方向依存（下限=最早日/上限=最末日）で欠落の制約を無くし、`false`はtruth。写像なしはundecided | `TestOpenDayBoundsConstrainNothing`・`TestAbsentFalseTruth` |
| 全fixtureの製品validate横断 | PASS | 全`fixtures/*.dsl`を射影→製品validate。妥当はexit 0、境界は拒否理由文字列を要求（skipなし） | `TestEveryReferenceFixtureProjectsToAValidWorkspace` |
| 属性型語彙の製品stdlib一致 | PASS | `fixtures/*.dsl`の属性型が製品stdlib型（12種）か宣言型のみ。`std.truth`→`std.boolean`修正の回帰 | `TestFixtureAttributeTypesAreProductTypes` |
| CLI `-project-native` の製品Parser受理 | PASS | `tei dsl -file integration.demo.dsl -project-native`の印字を製品Parserで読み、データ2件を含む | `TestDslProjectNativeIsReadableByTheProductParser` |
| Shell判定路のgolden | PASS | `:rows`・`:check-rows`・`:decide`（反例/証拠）・`:digest session`の出力を全行比較、exit=ShellFalse | `TestShellRowsAndDecisionsMatchTheExpectedOutput` |
| 統合デモ（1 Sourceで全表層） | PASS | 6族のoperatorを1 Sourceで宣言し、成立/反例/未読の3判定＋Shell＋射影再読の判定一致 | `TestIntegrationSourceCoversEverySurface` |
| Musubi写像（#4361比較材料） | PASS | 6演算の写像先が参照に実在。G-1（暗黙NULL除外）は`absent as zero`明示で成立／無指定でundecided | `TestMusubiOperationMapIsCarried`・`TestMusubiNullExclusionRequiresExplicitPolicy` |
| day族（型付き操作） | PASS | `before`厳密・`not-before`／`not-after`等号含む・行スコープ4種。日付は`parseCalendarDay`で検査、不正は`E_TYPE`、未読undecided | `TestDayBeforeIsStrict`・`TestDayNotBeforeAndNotAfterIncludeEquality` |
| truth肯定形（型付き操作） | PASS | `is-true`／`every-is-true`が同じ三状態で逆の問いに答える | `TestTruthIsTrueAndEveryIsTrue` |
| presence/truth存在dual（型付き操作） | PASS | `some-present`／`some-absent`／`truth.some-is-true`／`some-is-false`。witness確定・未読undecided・空関係反例 | `TestPresenceSomePresentAndAbsent`・`TestTruthSomeIsTrueAndFalse` |
| number行スコープ形（型付き操作） | PASS | `every-non-negative`／`every-non-zero`／`every-at-least`／`some-negative`／`some-zero`。境界含む・空関係every成立/some反例 | `TestNumberEveryNonNegativeAndNonZero` |
| number単面形（型付き操作） | PASS | `at-most`／`at-least`が境界を含み、`non-zero`が符号非依存 | `TestNumberAtMostAndAtLeastIncludeTheBound`・`TestNumberNonZero` |
| text長（型付き操作） | PASS | `at-most-length`：1文字=1コードポイント（絵文字1・"25"は2・空0）、非整数limitは`E_OPERATION` | `TestTextAtMostLengthCountsCodePoints` |
| any predicate（型付き操作） | PASS | `same-as`／`different-from`が読まれた型ごとに比較（number 5とtext "5"は別値）、未読はundecided | `TestAnySameAsComparesTypedValues` |
| text predicate（型付き操作） | PASS | `same-as`（2 textの等値）・`every-same-as`・`some-different-from`・`some-empty`を行単位比較で固定（空textは値） | `TestTextSameAsDecidesTwoTexts`・`TestTextEverySameAsAndSomeDifferent` |
| presence predicate（型付き操作） | PASS | `is-absent`／`is-present`の3状態区別と、行スコープ`every-present`／`every-absent`（値行/空セル行が答え・未読undecided・空関係成立） | `TestPresenceIsAbsentDecidesThreeStates`・`TestPresenceEveryDecidesRows` |
| 少数概念で広範な要求 | PASS | 7要求族を1 Sourceで表し手書きExpectedで判定。Shell記述出力も期待テキストで固定 | `TestFewConceptsCoverBroadRequirements`・`TestShellObservationsMatchTheExpectedOutput` |\n| 存在量化子（#7154語彙照合） | PASS | some-above/some-below/some-outside、witness行順非依存・空関係反例・不正range拒否。complete/partialの独立Expected fixture | `TestSomeAboveWitnessDecidesAndEmptyRefutes`・`TestExistentialsFromFixtures` |
| coverage語彙境界（#8748） | PASS | complete/partialのみ、unestablishedは行集合coverageとして拒否 | `TestReferenceCoverageVocabularyBoundary` |
| 製品parser・Studio境界 | PASS | DSL頭は製品宣言表に無い・`.dsl`は製品Loaderが読まない | `TestDSLHeadsAreNotProductTopLevelDeclarations` |
| relation key修飾＋製品validate通過 | PASS | 裸local symbolを所有Dataで修飾、射影Workspaceが製品`tei validate`でok・`tei dsl -workspace`でsatisfied（製品suiteでも固定） | `TestOneConceptRelationKeysAreCanonical`・`TestDslWorkspaceDecidesProjectedOneConcept` |
| 未読/欠落の区別 | PASS | JSON `{"unread":true}`・CSV `\N`、反例を隠さない・欠落は最初の欠落行で停止 | `TestOneRecordUnreadDoesNotHideCounterexample` |
| examples digest正規化 | PASS | typed/raw同一例示は同一digest、セル変更はexamplesのみ | `TestShellExamplesDigestTypedAndRawAgree` |

## 未達・境界

| 項目 | 状態 | 備考 |
| --- | --- | --- |
| row-scope規則の`per`運搬 | NOT RUN（製品側待ち） | 製品`semantic.Validation`がscopeを運ばない。`E_RULE_SCOPE`を明示（`TestProjectExamplesAllRowsForARowScopedRule`） |
| `.dsl`の製品Source化 | OWNER | Language Plugin化は#6105/#1251の合意が前提（D2） |
| `tei dsl`のcatalogue掲載 | OWNER | JSON契約が必要（D1）。`TestDslIsAdvertisedButOutsideTheDiscoveryCatalogue`で現状固定 |
| 意味受理・Grant・Provider選択 | NOT RUN | `tei dsl`はread-only観測路。`LoadWorkspace`は意味受理ではない |
| 実Provider・実DB・`targetgen`・Stage1→Stage2 | NOT RUN | 本Referenceの範囲外 |
| 複数行に跨る括弧グループ | PASS | Readerがdata/ruleの子ブロックへ展開、入れ子も展開 | `TestMultiLineBracketGroupLowersLikeIndentation` |
| スカラScope・複数関係join | 意味決定待ち | 1 relationのtargetに限る。製品設計に定義が無く、意味決定が前提（判断材料「スカラScope」節） |
| Data表のRelation／data-level description | NOT RUN | Data表に列が無くnative `data`宣言の担当 |
| 属性型参照の別namespace解決 | UNVERIFIED | 製品Loaderの担当。本Surfaceは同namespaceのみ検査 |
| Role形状検査の権限性 | UNVERIFIED | 投影の最小形でありGrantではない |

## 次に実装できる候補（Owner判断を要さない）

旧候補（`:digest namespace`件数・`:show implementations`全表・`:show types` values全表・
`:show examples`複数表全表）は実装済み（`TestShellNamespaceJSONTypeAndOperatorCounts`・
`TestShellImplementationsFullTable`・`TestShellTypesValuesFullTable`・`TestShellExamplesFullTable`）。
スカラScopeは製品設計に定義が無いため**意味決定待ち**へ分類を改めた（判断材料参照）。
残る非Owner候補:

1. D1〜D4判断材料の最終確認（整理済み・判断はOwner待ち）。
2. 製品registry語彙照合の追随は**実装済み**（`TestProductBuiltinVocabularyIsClassified`が全47 builtinを carried13／not-carried34に分類し、新規builtinの未分類を検知）。

## 何を主張しないか

- 本チェックリストは**受入済み**を意味しない。PASSは候補生成・read-only照合の範囲である。
- Owner判断（D1〜D4、#1251/#6105）を先取りしない。
