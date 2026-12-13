# DSL Surface 受入チェックリスト（2026-12-13）

- 対象: `reference/tei-dsl-surface`（read-only Reference）と製品CLI `tei dsl`（read-only観測路）。
- 状態の読み方: **PASS**＝記録済みの独立Expected・実測で確認。**UNVERIFIED**＝実装はあるが
  意味受理・外部作用の確認ではない。**NOT RUN**＝未実施。**OWNER**＝判断待ち。
- 正本の実行記録: `plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md`。
  本書が名指す`Test...`は`TestEvidenceNamesReferencedTests`が実在を検査する（名前の漂流防止）。

## 統合面

記録時点のreference testは**302 PASS**（`TestAcceptanceChecklistPassRowsNameATest`が各PASS行の試験名を検査）。

| 面 | 状態 | 根拠 | 主な試験 |
| --- | --- | --- | --- |
| Semantic Namespace候補へのlowering | PASS | 型・Data・Relation・Operator・Rule・Mapping・Role | `TestLoweredRulesMatchTheProductWorkspaceLoader` |
| 製品Rule-authoring Parserとの同一Source | PASS | 同じSourceから同じ構造の候補 | `TestSameSourceIsReadByTheProductRuleAuthoringSurface` |
| 製品Workspace Loaderとの同値（限定） | PASS | 3 fixtureのnamespace JSON一致 | `TestSecondDomainMatchesTheProductWorkspaceLoader` |
| Markdown定義regionの再利用 | PASS | 製品Scanner＋Mask | `TestMarkdownDefinitionRegionIsRead` |
| Data item table（5列） | PASS | `ParseDataTable`→data形式、製品LoaderとData一致 | `TestDataTableSourceLowersToTheSameNamespaceAsTheProductLoader` |
| 例示表（read/write/role） | PASS | 製品Loader往復、example role保持、型付きセル | `TestProjectedExamplesKeepTheExampleRole` |
| native/authoring/example射影 | PASS | 製品Workspaceで再読・namespace/例一致 | `TestFullDslSourceProjectsIntoAProductWorkspace` |
| 契約と実装選択の分離 | PASS | `implement`、未選択拒否、builtin名照合 | `TestSelectedImplementationTheReferenceLacksIsRefusedAtEvaluation` |
| 行スコープ演算 | PASS | Tri・Coverage・空関係fold・定数・`per`必須 | `TestRowScopedRuleWithoutScopeIsRefused` |
| Scope（per relation） | PASS | target検査、未知scope拒否、射影 | `TestScopeRelationIsRecordedAndProjected` |
| 宣言順・複数Source | PASS | 規則より先に宣言をlowering | `TestCrossSourceRuleAndDefinitionsLowerTheSame` |
| 構造マクロ | PASS | params／template、再帰展開、循環拒否 | `TestRecursiveMacroIsRefused` |
| Role投影・形状検査 | PASS | role最小形、`:check-roles` | `TestValidateRolesRefusesAHalfShape` |
| 参照検査 | PASS | 同namespaceのrelation target・型参照 | `TestValidateReferencesFindsUnknownType` |
| 行集合の型検査 | PASS | data/属性ID・値型、`:check-rows` | `TestValidateRowsFindsAWrongValueType` |
| 製品Workspace直接読取 | PASS | `workspace.Load`のNamespace/選択/例示 | `TestLoadWorkspaceReconstructsTheProductDeclarations` |
| 製品CLI `tei dsl` | PASS | read-only観測路、exit code、契約試験 | `TestDslCommandDecidesWithTheShellExitCodes` |

## 未達・境界

| 項目 | 状態 | 備考 |
| --- | --- | --- |
| row-scope規則の`per`運搬 | NOT RUN（製品側待ち） | 製品`semantic.Validation`がscopeを運ばない。`E_RULE_SCOPE`を明示（`TestProjectExamplesAllRowsForARowScopedRule`） |
| `.dsl`の製品Source化 | OWNER | Language Plugin化は#6105/#1251の合意が前提（D2） |
| `tei dsl`のcatalogue掲載 | OWNER | JSON契約が必要（D1）。`TestDslIsAdvertisedButOutsideTheDiscoveryCatalogue`で現状固定 |
| 意味受理・Grant・Provider選択 | NOT RUN | `tei dsl`はread-only観測路。`LoadWorkspace`は意味受理ではない |
| 実Provider・実DB・`targetgen`・Stage1→Stage2 | NOT RUN | 本Referenceの範囲外 |
| 複数行に跨る括弧グループ | PASS | Readerがdata/ruleの子ブロックへ展開、入れ子も展開 | `TestMultiLineBracketGroupLowersLikeIndentation` |
| スカラScope・複数関係join | NOT RUN | 1 relationのtargetに限る |
| Data表のRelation／data-level description | NOT RUN | Data表に列が無くnative `data`宣言の担当 |
| 属性型参照の別namespace解決 | UNVERIFIED | 製品Loaderの担当。本Surfaceは同namespaceのみ検査 |
| Role形状検査の権限性 | UNVERIFIED | 投影の最小形でありGrantではない |

## 次に実装できる候補（Owner判断を要さない）

1. `:digest namespace`のtypes/operators件数の独立Expected。
2. `:show implementations`の選択済み/未選択の全表Expected。
3. `:show types`のvalues複数型の全表Expected。

## 何を主張しないか

- 本チェックリストは**受入済み**を意味しない。PASSは候補生成・read-only照合の範囲である。
- Owner判断（D1〜D4、#1251/#6105）を先取りしない。
