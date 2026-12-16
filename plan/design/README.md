# 機能設計文書

ここには、複数のIssueにまたがる機能について、意味モデル、記述方法、検証、実行時の境界をまとめた設計文書を置きます。採用前の案も、対象となるIssueと文書の状態を冒頭に明記して管理します。

- 作業内容と完了条件：GitHubのIssue
- 方針を採用した理由：[`../adr/`](../adr/README.md)
- 作業の順序と必要な検証根拠：[`../README.md`](../README.md)
- 現行実装の構成と技術的な境界：[`../../docs/architecture.md`](../../docs/architecture.md)
- 実装と検証根拠の現状：[`../../docs/status.md`](../../docs/status.md)
- 画面の試作例：[`mockups/`](mockups/README.md)

設計文書はIssueやADRの代わりにはなりません。作業の進行状況はIssue、採用した設計判断はADRを正本とします。ここには、それらの記録だけでは一つにまとまらない、機能単位の設計本文を置きます。小さな機能については新たな文書を作らず、Issue本文に記します。

`docs/`とは役割を分けます。`docs/`では実装済みの構成と利用方法を説明し、ここでは採用前の案や変更に必要な機能設計を扱います。実装状況が変わった場合は、この設計文書を現行構成の説明に流用せず、`docs/architecture.md`を更新します。

- [重要Issueの実装仕様：確定結果・再送・操作契約の発見](CRITICAL_HEADLESS_ISSUE_IMPLEMENTATION_SPEC_2026-11.md)（#1174/#2564/#3419の設計候補。実装・受入完了ではない）

## 体裁

新しい文書は[`docs/README.md`](../../docs/README.md)の「設計文書の基本体裁」に沿って作ります。冒頭で文書の役割、正本との関係、対象範囲、現在の結論、根拠、何を主張しないかを明らかにします。形式上の項目を埋めること自体を目的にはしません。

文書の状態は各設計文書の冒頭に記し、その文書自身を状態の正本とします。この索引には、変わり得る状態を重複して記載しません。状態を二択に固定せず、文書の性格に応じて`実装済みの現行基線`、`実装前設計`、`評価待ち（未採用）`などと区別します。

ここで示すのは**文書の性格**です。Issueの進行状況、判定段階の結果、実際に得られた検証根拠など、変化する状況は対応するIssue、`docs/status.md`、判定段階の監査記録などを正本とします。設計文書の状態欄には重複して記載しません。

## 一覧

設計文書の一覧です。文書の状態は各設計文書の冒頭に記し、その文書自身を状態の正本とします。

| 文書 | 対象 |
| --- | --- |
| [`DB_REALIZATION_EXPANSION_2026-12.md`](DB_REALIZATION_EXPANSION_2026-12.md) | 標準のDatabase Contract Queryをnative SQL・既存ストアドプロシージャ・既存DB関数へ展開する実行形の契約。実行形ごとのidentity、写像の意味保存、既存DB資産の本文を書き換えない再利用、`ContractSignature`によるcurrent／stale／unboundの保守判定、暗黙fallbackの禁止、性能を宣言と実測に分ける境界を定める。`tei db-realization-plan`・`tei db-call`・`tei db-measure`・`tei db-callables` の読み取り専用切片が動く（実DB受入はCI実行待ち。[#1121](https://github.com/hat47x/tei-platform/issues/1121)・[#2622](https://github.com/hat47x/tei-platform/issues/2622)・[#4120](https://github.com/hat47x/tei-platform/issues/4120)） |
| [`OPERATION_MANUAL_AS_KNOWLEDGE_ASSET_2026-12.md`](OPERATION_MANUAL_AS_KNOWLEDGE_ASSET_2026-12.md) | 運用手順書を知識資産として識別し、Workspaceの宣言と双方向に照合し、仕様発掘の候補・`tei-scenario-md`の試験案・生成AIの根拠を返す`tei operations-manual`の設計と限界。すべて読取り専用の提案で、受理・実行ではない（実装済みの一断面）。 |
| [CROSS_CUTTING_CONCERN_CHAIN_2026-12.md](CROSS_CUTTING_CONCERN_CHAIN_2026-12.md) | 認証・認可・検査・監査・通知・計測・取引を既存境界への型付き貢献として適用する横断関心チェーンの契約。語彙・順序・失敗の扱い、既存adapter・jsonl・実PostgreSQL取引の再利用、受入差分の引渡し、限界と未決事項を定める。実装は`internal/concern`（PR #8001、main未統合）、通知配送・外部計測・製品CLI入口は未接続 |
| [`REGULATION_GOVERNANCE_MODEL_AND_EXECUTION_2026-12.md`](REGULATION_GOVERNANCE_MODEL_AND_EXECUTION_2026-12.md) | 組織規程・業務方針・内部統制・適用範囲・期限付き例外・承認のTEIモデルと実行方式。Readerが事実を読み、モデルの決定表が判断する分離、期限切れ例外を覆いにしない優先順位、宣言された`binding`だけを辿る変更影響、製品Validatorを使う事前検証、付与・失効・延長・期限の遷移と冪等。例と参照実装が動き、実DB・実承認権限・製品CLIは未接続（§7に検証範囲、§8に残作業） |
| [`REGULATION_GOVERNANCE_PRODUCT_CLI_ENTRANCE_2026-12.md`](REGULATION_GOVERNANCE_PRODUCT_CLI_ENTRANCE_2026-12.md) | 規程ガバナンスの四つの問い（適用範囲・例外被覆・変更影響・事前検証）を製品CLIで問う入口の設計判断（#8020）。`tei decide` を `-record` と `-as-of` で拡張し、記録から導けない事実は `undecided` のまま返す。非主張は `authorityLimits` とREADMEに出し、実DB・Effect・Operation APIは別Issueが所有する。 |
| [`INFRASTRUCTURE_COMPOSITION_AND_OPTIONAL_GENERATION_PLUGINS_2026-12.md`](INFRASTRUCTURE_COMPOSITION_AND_OPTIONAL_GENERATION_PLUGINS_2026-12.md) | 非機能要件シートから構成案・構成図・対象別生成物を作り、既存資産を読み戻す参照スライスと、生成器・取り込み器を任意の単位として明示選択する境界。判定は宣言表に基づき測定ではない。生成は配備でなく、取り込みは権威の移転でない。TEIの実行時経路とCapabilityKindの追加は未実装・未決。 |
| [`INFRASTRUCTURE_COMPOSITION_CAPABILITY_CONTRACT_IMPACT_2026-12.md`](INFRASTRUCTURE_COMPOSITION_CAPABILITY_CONTRACT_IMPACT_2026-12.md) | インフラ構成プラグイン群をApplication Runtime Capabilityではなくauthoring/build toolingのTool Capabilityとして位置づけ、#951のgeneric Capability Contractの五つの面・移行状態（R0→R1→R2→P1）・AV-01〜05・Owner判断へ対応づける設計影響分析。production schema・CapabilityKind・Lock・Grantは変更しない。 |
| [`REPORT_MEDIA_EXPANSION_FROM_STANDARD_DATA_2026-12.md`](REPORT_MEDIA_EXPANSION_FROM_STANDARD_DATA_2026-12.md) | 帳票・Excel・PDF・印刷・書籍を、解決済み投影から作る媒体中立の文書と二つの媒体Rendererへ分ける設計。改ページ・見出し繰返しは宣言を写し、空と未取得を区別し、書体が運べない文字は拒否する。`tei view -format xlsx\|pdf`の初版が動く（#3815/#1130/#5846/#3827/#5864、実装中）。 |
| [`BOOK_LAYOUT_CONTRACT_2026-12.md`](BOOK_LAYOUT_CONTRACT_2026-12.md) | 書籍版面の付番（章・頁・目次・索引・奥付・継続）を一走りの版面計算から答える契約。三つの答えが食い違う構造を持たない。索引の印字と前付・柱、束ねの判断は未実装（#3815/#1130）。 |
| [`DATA_MODEL_PHYSICAL_DB_ROUNDTRIP_2026-12.md`](DATA_MODEL_PHYSICAL_DB_ROUNDTRIP_2026-12.md) | データモデルと物理DBの往復（差分検出・変更の分類・スキーマ変更・データ移行・逆解析・互換性）の層境界と、各層が判定しないことの書き分け。実装済み入口と未実装判定を分けて記す。 |
| [`DERIVED_PROJECTIONS_RUNTIME_AND_MIGRATION_ACCEPTANCE_2026-11.md`](DERIVED_PROJECTIONS_RUNTIME_AND_MIGRATION_ACCEPTANCE_2026-11.md) | 設計書・図・帳票・実ロード版・DB移行に加え、Web／API／一括取込の更新Intent、開示、NULL・省略、確定・採番同期の受入を既存Scenarioへつなぐ横断計画（実装前）。 |
| [`STAGED_ADOPTION_FROM_EXISTING_ASSETS_2026-12.md`](STAGED_ADOPTION_FROM_EXISTING_ASSETS_2026-12.md) | 既存DBと受容済みWorldを表ごとに突き合わせ、移行状態と最小の次の一手を読み取り専用で返す初回切片（`tei adoption-plan`）。共存・部分導入の語彙、独立Expected、未実装の境界。 |
| [`APPLICATION_ABSTRACTION_DOCUMENT_METHOD_WEAVING_2026-11.md`](APPLICATION_ABSTRACTION_DOCUMENT_METHOD_WEAVING_2026-11.md) | 文書のスコープ・Role・引用・図表・履歴を既存Data／Function／Projection／Pluginへ編み込み、構造・意味・表現・実現・現在資格の合成判定と独立Expected DW-01〜10を定める横断設計（実装前）。 |
| [`CROSS_CUTTING_ACCEPTANCE_BOUNDARIES_2026-11-12.md`](CROSS_CUTTING_ACCEPTANCE_BOUNDARIES_2026-11-12.md) | 業務意味・生成・実Call・Effect・Consumerの受入資格、失効、Owner間の受渡しを整理する横断検収記録。 |
| [`DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md`](DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md) | 宣言的な構文、共通の意味合成、ノード／Port／Relationの投影と型付き接続を横断する設計。 |
| [`DECLARED_MECHANISM_PRODUCTION_WIRING_AUDIT_2026-12-08.md`](DECLARED_MECHANISM_PRODUCTION_WIRING_AUDIT_2026-12-08.md) | 宣言的機構を持つ7パッケージについて、本番経路からの到達性と呼出し元を測り、未接続のもの（`internal/directexecution` 全体、`decision_inference.go` の複製3件）を名指す棚卸し。呼出し元の数え方で誤りやすい点と、`EffectRule.EffectKind` が実行層に読まれないことも記録する。 |
| [`EDITOR_IDE_LANGUAGE_SERVICE_AND_LEGACY_PROJECT_ADOPTION_2026-12.md`](EDITOR_IDE_LANGUAGE_SERVICE_AND_LEGACY_PROJECT_ADOPTION_2026-12.md) | 既存の開発環境（Eclipse・VS Code 等）へTEIを統合する段階E0〜E3と、Scenario実行の観測をデバッグ相当として読むD0、既存Java/C#プロジェクトへの併存・委譲・生成の導入順を定める設計。E0のみ参照Adapterが動く。 |
| [`GUI_CUI_PINNED_CONTEXT_WORKBENCH_2026-11.md`](GUI_CUI_PINNED_CONTEXT_WORKBENCH_2026-11.md) | GUI/CUIでの対象固定、Source／Selection／Contextの寿命、非同期応答の失効と引継ぎを扱う設計。 |
| [`HUMAN_AI_COLLABORATIVE_STUDIO_UX_2026-11.md`](HUMAN_AI_COLLABORATIVE_STUDIO_UX_2026-11.md) | 人間と生成AIが共通操作・対象固定・差分提案・検証を介してStudioで協業するためのUX設計。 |
| [`IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md`](IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md) | TEI自身の実装から意味あるData／Function／Rule／Processを抽出し、図・DSL・生成と照合するdogfooding計画。 |
| [`THREE_ELEMENT_CRUD_INSPECTOR_CONSUMER_PLAN_2026-11-22.md`](THREE_ELEMENT_CRUD_INSPECTOR_CONSUMER_PLAN_2026-11-22.md) | 三要素CRUD Snapshotの既存CLI結果をStudio Inspector・Source参照へつなぐread-only検収計画。正式なSource保存やWindows Stage2受入は未実施。 |
| [`PLUGIN_CONNECTION_EVIDENCE_AND_COMPOSITION_SLICE_2026-11.md`](PLUGIN_CONNECTION_EVIDENCE_AND_COMPOSITION_SLICE_2026-11.md) | Pluginの接続、構成、実行・検証証拠を一つの小さな実証に結び付ける設計。 |
| [`PLUGIN_CONTRACT_TO_ACTUAL_USE_HANDOFF_2026-11.md`](PLUGIN_CONTRACT_TO_ACTUAL_USE_HANDOFF_2026-11.md) | Pluginの契約・選択・生成・起動・実使用・受領の資格を分離する横断引渡し設計。 |
| [`REA_EXTERNAL_EVIDENCE_INTAKE_2026-11.md`](REA_EXTERNAL_EVIDENCE_INTAKE_2026-11.md) | 外部逆解析Evidenceを入力元のbyteと由来を保持して受領し、候補の意味受理と区別する設計。 |
| [`REA_T1A_EXTERNAL_OBSERVATION_ADMISSION_2026-11.md`](REA_T1A_EXTERNAL_OBSERVATION_ADMISSION_2026-11.md) | 外部ObservationとRelationの受領・型付きread-only投影に関するFit/Gapと段階的な実証手順。 |
| [`PROCESS_EXECUTION_CAUSAL_PROJECTIONS_2026-11.md`](PROCESS_EXECUTION_CAUSAL_PROJECTIONS_2026-11.md) | プロセス実行図を因果関係と独立Evidenceの照合として生成するread-only契約。定義・選択・実Call・Effect／Consumer、観測閉包、CLI／Studio共通Projectionと既存PX／SF／EL反例の接続。§16〜19は異種境界の保証、因果と再送、問い相対の証拠閉包、Rule／Effect反例のC0〜C4を具体化。§20〜24はOperationごとの実行適格性、複数時点にまたがる因果カット、再開・再送・補償の区別、Rule一件の独立反証とCLI／Studio／実Providerへの受入引渡し。§25〜29は現行`tei inspect`正負例を基点に、Source・生成Go・Builder・Provider・Consumerの別証拠とCLI／Studio／AIの表示資格を具体化。§30〜34はOperator選択・実Call、Rule生成Goの実CLIビルド、選択失効、二時点履歴、既存E0〜E4への受入引渡しを最新mainの実装根拠に照合。§35〜39は同一対象・版・Producer・時間・Disclosureによる証拠照合の資格を、CLI/Operation・REA端点・二時点組織・Windows Pinの実装例で反証し、既存P1/P0へ引き渡す（追補は実装前）。 §40〜44は、生成・限定解釈・外部Providerの実現方式を区別し、実際に確認できた範囲を既存Rule・Builder・実Consumerの証拠から説明する。§45〜47は原文→実Builder→Binary→Consumerの受渡し、業務保存・Commit・通知・開示の境界、EC-01〜08の反証を実装引渡しへ整理する。§48〜52は抽象経路を安定Test ID／Guard／不変条件で識別し、生成メソッド名に依存しない実行経路・状態保存の反証AP-01〜08を既存テストへ結ぶ。§53〜56は実Read対象の違いを結果一致で見逃さず、Data表→Rule→P/G生成Binaryの既存実装と型付きNode／Adapter／CLI・Studioの境界へ反証を引き渡す。§57〜61は値の状態・Relationの部分取得から結論が定まる条件、Markdownの規則例、一記録の日付比較と関係期間の別受入、KD-01〜07の実装票を扱う。 |
| [`DECLARATIVE_RESULT_PROCESS_COMPOSITION_2026-11.md`](DECLARATIVE_RESULT_PROCESS_COMPOSITION_2026-11.md) | 成果物要求から計算・集約単位、依存構造、複数出力の共有、物理計画を導出する横断設計。Batch／Node Flowを標準Data・Operator・Processに接続する（実装前）。 |
| [`SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md`](SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md) | 標準Data／Facet・Operation・Processから型付きノード、APIマッシュアップ、Webhook／イベント・軽量サービスを構成する横断契約。ServiceとGraph、Entryと配備、認可・取得完全性・Effectを分離し、既存Flow N0〜N4へ受入候補を引き渡す（実装前設計）。 |
| [`WEB_STANDARD_COMPONENT_AND_AGENT_HARNESS_2026-11.md`](WEB_STANDARD_COMPONENT_AND_AGENT_HARNESS_2026-11.md) | Web標準CSS・Web ComponentsとAI開発ハーネスの横断規約。Lit/TypeScript/JSDocを比較し、CEM・Design Tokens・WebView実機・TEIセルフビルドへの接続を段階検証する設計（#997/#1824/#2831/#1180、実装前） |
| [`TEI_DESKTOP_WEB_STANDARD_UI_IMPLEMENTATION_2026-11.md`](TEI_DESKTOP_WEB_STANDARD_UI_IMPLEMENTATION_2026-11.md) | 現行TypeScriptを基線にWeb Components／LitとWeb標準CSSを比較し、AI開発の型・Lint・DOM/IME/ARIA・正規Bundle・実Wails Consumerを段階検収する実装指針（設計、製品未受入） |
| [`TEI_DESKTOP_PRODUCT_CONTRACT_2026-11.md`](TEI_DESKTOP_PRODUCT_CONTRACT_2026-11.md) | Studio Desktopの製品契約。Sourceから実Consumer、非Plugin Stage1→Stage2セルフビルド、Pin・Backend・配布／復旧／実験Mobileの受入境界（#1824/#2831/#4583。§0.17が現在の統合判断） |
| [`IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md`](IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md) | 外部IdPの主体を業務主体へ結ぶ Identity Link の解決・作成・取り消し・永続化の境界。三つ組の完全一致、scopeと内容の一致、不在/失効/期限切れを区別しない一つの拒否、B2Bの業務subject経路とB2Cのprincipal-only経路の分離を定める。実DBはCIで6件確認済み、実IdP・実Hostは未確認。 |
| [`AUTHZ_ORGANIZATION_BUSINESS_PERMISSION_2026-12.md`](AUTHZ_ORGANIZATION_BUSINESS_PERMISSION_2026-12.md) | 認証認可・組織・所属・職務・業務権限・代理・動的承認を、既存のIdentity Link／Person Link／組織Data／ケース固有モデルへ合成する判断境界。検証済みIdentity→Person→所属・役割→候補→適格性の順序、候補・適格・Grantの分離、代理の不変条件と閉区間、本人不可・職務分掌・版固定を定める。実Ed25519署名fixtureの実CLI一往復と、使い捨てPostgreSQLでの三段はPASS。実IdP・組織Datasetの実表供給・実ケース表・実EffectはNOT RUN。 |
| [`BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md`](BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md) | 業務ルールを既存Data／Function／Operatorと生成コードへ接続する横断設計。有限Unique決定表、partial時の判断可能性、判断理由、変更影響、Sourceから実Consumerまでの検証順（未採用設計） |
| [`SEMANTIC_STRUCTURE_MAPPING_AND_DECLARATIVE_SYNTAX_VIEW_2026-11.md`](SEMANTIC_STRUCTURE_MAPPING_AND_DECLARATIVE_SYNTAX_VIEW_2026-11.md) | 標準データ構造の意味特性・構造間変換、JSON Schemaの図解、DSL構文・View定義、Source編集の可逆性と段階的な検証計画（#2495/#2497/#988/#2620/#1124。横断設計・未採用） |
| [`PROCESS_LIFECYCLE_TRIGGER_OPERATION_SEMANTICS_2026-11.md`](PROCESS_LIFECYCLE_TRIGGER_OPERATION_SEMANTICS_2026-11.md) | Trigger・Invocation・State／Effect・Outcome／Responseを共通の意味から図・DSL・Mock・Targetへつなぐ検討。既存Application API／Script LaunchのOwnerへ返す |
| [`CROSS_DOMAIN_MATH_STATISTICS_PLANNING_TOOLKITS_2026-11.md`](CROSS_DOMAIN_MATH_STATISTICS_PLANNING_TOOLKITS_2026-11.md) | 数理・統計、ウィンドウ集計、工程計画、Solver・実験計画法、物理系・生命科学を、既存のDSL・標準表現型・Operator・Providerと照合し、Studioと一般アプリケーションで検証する計画（[#4660](https://github.com/hat47x/tei-platform/issues/4660)、評価待ち） |
| [`SCRIPT_LAUNCH_ENTRY_TEST_QUALIFICATION_2026-11.md`](SCRIPT_LAUNCH_ENTRY_TEST_QUALIFICATION_2026-11.md) | Script/Functionの公開Entry→製品Go Binary実起動と、OKF/DSL近傍の直接テスト・Driver Scenario結合テストの責務分担（#4502/#4495/#1180、実装前設計） |
| [`PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md`](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md) | 汎用実行構造の型付き投影と契約保存変換。Source/Meaning/View/Artifact/Traceの対応資格、Projectionの損失と安全な書戻し、異Targetの観測範囲、SQL/NoSQL取得条件、独立Expectedによる反例（#4198/#2497/#4502/#2514。新Host・Compilerは未採用） §24〜27は依存Pluginの公開図解・Relationの継承境界、差分合成、CLI先行のTEI-native自己生成とPX-38〜47を対象とする。 §28〜32はApp構造Graphを使う横断Hook/計測の適用条件と、CLI・Studio・AI Harnessの対象引渡しを扱う。 §33〜36はApp Graphの定義／選択／実現／観測の照合と、AI引渡しの三閉包・*.tei.md Readerの資格、既存Scenarioによる一SubjectのHeadless受入順を対象とする。 §37〜39はGraphの向き・ID・配置・Plugin選択の一因子変更から実Go生成・実消費入力・局所再検証へ至る最小検証票を扱う。 §40〜44はProcess LifecycleとInvocationの二軸、受注確定のRule／Effect／Outcome、BRMS・DB・組織・B2C等への接合、Source→Meaning→生成→実Consumerの図解と受入順を扱う。 §45〜50は意味・実行・観測の三面図、因果順序、Effect unknownを含む結果の分離、Target同等性、既存Graph/Rule・製品CLI・Studio Stage2への段階的検収を扱う。 §51〜56は契約上の経路と実Attemptの照合、Traceの取得完全性、Process復旧、read-only Studio／CLI表示、既存Driverへの受入順を扱う。 §57〜60は実Window/Plugin/REA/Studioの既存証拠、問い単位の結合条件、Mockと実Providerの資格分離、製品D0からStage2までの最小実装受入を扱う。 §61〜63は実`InspectSubject`に対応するCapabilityのSource位置をS-LOCで照合し、現在Raw再読取を伴うS-OPEN・実Provider/Stage2とは別資格で検収する。 |
| [`CONSUMER_QUALIFIED_CROSS_LANE_ACCEPTANCE_2026-11-14.md`](CONSUMER_QUALIFIED_CROSS_LANE_ACCEPTANCE_2026-11-14.md) | 定義から実Provider・取得制限・開示・独立Consumerの受領までを、Source／Authority／実行Attemptごとに検収する横断設計（#4502／#2586／#4495／#4583、既存Ownerへ引渡し） |
| [`ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md`](ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md) | ETL・Batch処理を既存Function・Data Operations・Operator・Pluginの合成として表す要件・基本設計・実装計画（[#1130](https://github.com/hat47x/tei-platform/issues/1130)・[#2622](https://github.com/hat47x/tei-platform/issues/2622)・[#4194](https://github.com/hat47x/tei-platform/issues/4194)、実装前設計・Owner未採用） |
| [`AI_PERFORMANCE_TUNING_OBSERVABILITY_2026-11.md`](AI_PERFORMANCE_TUNING_OBSERVABILITY_2026-11.md) | 生成AIによる性能チューニングの設計ヒント・統計の実測と、Source／Function／Query／Provider／受領の資格を分けた独立Benchmark・改善検証（#3271・#3262・#2586、設計・実証候補） |
| [`DATA_SOURCE_WORKBENCH_STANDARD_SCOPE_2026-11.md`](DATA_SOURCE_WORKBENCH_STANDARD_SCOPE_2026-11.md) | 汎用データソース・ワークベンチの標準範囲（接続・閲覧・構造定義・Migration）と縦断実証の設計（[#3270](https://github.com/hat47x/tei-platform/issues/3270)、[RQ-035](../../requirements/TEI_PRODUCT_REQUIREMENTS.md)、設計・検証計画） |
| [`HTTP_RESPONSE_DECISION_GRAPH_DESIGN.md`](HTTP_RESPONSE_DECISION_GRAPH_DESIGN.md) | HTTP応答のServer/Client例外契約と、Graph/Table/Traceの相互検証（[#3274](https://github.com/hat47x/tei-platform/issues/3274)、設計候補） |
| [`TRAIT_ATOMIC_COMPOSITION_AND_FULFILLMENT_2026-11.md`](TRAIT_ATOMIC_COMPOSITION_AND_FULFILLMENT_2026-11.md) | 原子的Traitの実装義務（手動/自動/Provider）、Profile合成、不適合診断、DerivedData/Pluginでの受入負例（[#3278](https://github.com/hat47x/tei-platform/issues/3278)、設計・実証候補） |
| [`AI_FIRST_QUALIFIED_INTERFACE_CURRENT_MAIN_2026-11.md`](AI_FIRST_QUALIFIED_INTERFACE_CURRENT_MAIN_2026-11.md) | AI-firstのSource/Tool/Independent Expected/Meaning/Grant・Effect受入を、mainのTT-56実CLIと盲検T1-B・Plugin実呼出しへ接続（§10現行状態、採用判断は既存Owner） |
| [`COMMAND_BOUNDARY_SAFETY_2026-11.md`](COMMAND_BOUNDARY_SAFETY_2026-11.md) | Command境界の未設定認可・期間状態の拒否、宣言外効果をunknownとして記録する判断と、参照実行の明示的認可（[#2996](https://github.com/hat47x/tei-platform/issues/2996)、[#2997](https://github.com/hat47x/tei-platform/issues/2997)、参照実装） |
| [`EVERYTHING_DATA_MARKDOWN_SOURCE_FIDELITY_2026-11.md`](EVERYTHING_DATA_MARKDOWN_SOURCE_FIDELITY_2026-11.md) | Markdownの元シンタックスシュガーと書式・Source occurrenceを保存で保持する契約、局所Patch・競合・往復受入 |
| [`PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md`](PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md) | 内蔵Rule Authoring Markdown Readerから生成Goの判断、実Builder、実Provider、通常製品CLI／独立Consumerへ進む最小実装計画。静的合成・Process隔離・外部Hostを比較し、§14ではR1の実Go生成を実装済みの限定結果として整理し、R2の実Builder入力byte→Artifact、R3の通常CLI選択Provider actual callと外部Host向け公開Adapterの別資格・負例を定める（R2/R3は計画のみ） §14.4〜14.5はmainにある参照BuildPlanの実入力byte／Artifact／実Binary検査と、未接続の製品R2-P・公開Function Entry／通常CLI実Provider R3を分ける。 |
| [`PLUGIN_FIRST_TOOLING_RUNTIME_DOGFOOD_2026-11.md`](PLUGIN_FIRST_TOOLING_RUNTIME_DOGFOOD_2026-11.md) | CLI／Studioの限定read-only OperationからApplication Runtimeまで同一Plugin契約を再利用する実装検証計画（#1251・#951） |
| [`PLUGIN_ROLE_COMPOSITION_AND_STUDIO_REENTRY_2026-11.md`](PLUGIN_ROLE_COMPOSITION_AND_STUDIO_REENTRY_2026-11.md) | Pluginの役割別提供・静的Composition・Studio自己再構築、Lifecycle Graphの実行境界、構文／意味／演算／Data／表示／実行／検証の貢献、Source往復と局所再評価を既存Owner・Scenarioへ結ぶ設計（§13：PCX-01〜10、§14：工程別依存閉包・配布方式・自己記述段階B0〜B4、PCC-01〜10。正式Schema・実機検収は別） §15〜16で依存先の公開Facet再利用・再公開資格と、Plugin自体のTEI生成比率をHeadlessから検証する順序を追加。 §17〜18は横断拡張の対象選択とPlugin説明・依存先の公開文書・Harness Skillからの参照を扱う。§19は公開Pluginの共通Documentation SurfaceとD0〜D4・PD-01〜10を扱う。§20〜21は実生成Graph Pluginの固定FixtureとR0〜R5（PGF-01〜06）、契約版に基づく階層マニュアル／短いSkillの適合と再公開・失効（PHD-01〜08）を検証する。 §21.5では現行CLIのPlugin Inventory・Resolved Lockを起点に、実Contract／公開文書／Skill手順の対応と不足情報をH0〜H4で検収する。 §21.6は実`pluginInventoryJSON`／`management.Row`と文書SourceRefの不足を確認し、mainの`testdata/tei-md-graph/`を共用しながら一Plugin・一文書の型付きread-only照合へ絞る。 §21.7は6つのGraph/Rule入力・実生成Binary/Node別問合せ・元byteのSource Index検証（#4729/#4733/#4742）をManualの版付き使用例に照合する。Manifest/Pinned SourceとSource Indexの予備試験はmain統合済み#4751（test-only）。次は製品`Load`から選択Frontend/RoleへのS0-A実消費を検証する。通常MarkdownのPlugin文書read-only照合は別の#4679課題とし、業務`*.tei.md` Readerの完成やDisclosure権限を先取りしない。 §21.8はmain #4758の候補構造指紋と原byte・生成Binary・Manual SHA・Plugin版／開示の境界を整理する。§21.9はmain統合済み#4757のPDC-0合成Fixture監査から#4714のPDC-1（製品一文書read-only取得）への実装順を示し、正式Document帰属と現在開示は未受理とする。 §22は一Operation・一Provider・一実Consumerを軸に、選択、工程別収録、実呼出し、Authority、Result、公開Docと現在開示の資格を分けて検収し、更新による局所失効と独立Expectedへの引渡しを定める（設計のみ）。 §23はPlugin Packageと貢献Roleを分け、正式Reader→意味受理→実生成Go/委譲部分→実Provider二入口→Workbench／Manualの受領をC0〜C5の別資格とし、PCG-01〜08を既存Scenarioの候補として引き渡す（計画のみ）。 §24〜25はSource選択・実Reader・生成Plugin・Consumerを段階別に検収し、内蔵Rule Authoring Readerの製品実装を外部Language PluginのResolver/LockやGraph/BRMS/Hook実行とは分ける。 §24.7は参照Builderの実消費を認めつつ、Ruleの正式Subjectと公開Capability Entryを別に保ち、製品Artifact・選択Provider・Authorityを独立検収する。 |
| [`PLUGIN_PORTABLE_CONTRIBUTION_CONFORMANCE_2026-11.md`](PLUGIN_PORTABLE_CONTRIBUTION_CONFORMANCE_2026-11.md) | 型付き貢献の意味・実現方式・実行配置・公開入口を分離し、CLI／Wails／Stage2の独立EvidenceとPCON-01〜09を既存Ownerへ渡す設計案。 |
| [`REA_THREE_ELEMENT_CANDIDATE_INTAKE_2026-11.md`](REA_THREE_ELEMENT_CANDIDATE_INTAKE_2026-11.md) | REA同一Attemptの外部Observation/有向RelationからData/Function/Business構造候補を作り、意味受理前にレビューする読み取り専用の取り込み（[#3394](https://github.com/hat47x/tei-platform/issues/3394)、実装は候補抽出まで） |
| [`REA_ONE_FUNCTION_EVIDENCE_TO_DESIGN_VERTICAL_SLICE_2026-11.md`](REA_ONE_FUNCTION_EVIDENCE_TO_DESIGN_VERTICAL_SLICE_2026-11.md) | 外部REAの観測と三要素の設計候補を、一FunctionのQuestion・Evidence・Owner受理・Source再読取・生成・旧新実測へ接続する縦断設計。実Consumer・正式意味受理を別資格として扱う（#3394/#1124/#4661） |
| [`ISSUE_TO_DESIGN_DOGFOOD_MVP_2026-11.md`](ISSUE_TO_DESIGN_DOGFOOD_MVP_2026-11.md) | Issue→Design Context→Scenario/独立Expected→実CLIを通してMVPのCLI/CUI・Skill・Coverageを検収する計画（[#3273](https://github.com/hat47x/tei-platform/issues/3273)）。**§1〜14 を載せる入口**で、§15（2026-11-13 の横断統合）は下のファイルへ分かれている（パスは変えていない） |
| [`ISSUE_TO_DESIGN_DOGFOOD_MVP_EXECUTION_2026-11.md`](ISSUE_TO_DESIGN_DOGFOOD_MVP_EXECUTION_2026-11.md) | 上の続き（§15、2026-11-13 横断統合）。TEI MVP dogfoodingの実行順と製品資格 |
| [`TEI_PRODUCT_SKILL_HARNESS_BINDING_2026-11.md`](TEI_PRODUCT_SKILL_HARNESS_BINDING_2026-11.md) | TEI read-only Product Skillを既存CLIへ正確に結び、外部Harness/Consumerの受理・許可・開示・実実行と分ける設計候補（[#2605](https://github.com/hat47x/tei-platform/issues/2605)、未採用） |
| [`TEI_MEANING_TO_CAPABILITY_SKILL_WITNESS_2026-11.md`](TEI_MEANING_TO_CAPABILITY_SKILL_WITNESS_2026-11.md) | Everything is Dataの意味Role→標準Operation→限定CLI発見→Product Skill/Harness→実Host/SHO受渡しの資格差とSource-static・合成検証（#2619/#2605/#2614、未採用） |
| [`ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md`](ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md)。**§1〜20を載せる入口**で、§21以降は下の3ファイルへ分かれている（パスは変えていない） | Everything is DataにおけるRole/Operator自己記述の有限bootstrap、eager/deferred循環、Pinと実利用資格を分離する設計案（[#2619](https://github.com/hat47x/tei-platform/issues/2619)／[#2620](https://github.com/hat47x/tei-platform/issues/2620)、未採用） |
| [`ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_ROLES_2026-11.md`](ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_ROLES_2026-11.md) | [最小Bootstrap・Role解釈循環の接続計画](ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md) の一部。**§21〜39（2026-11-08〜11-14）**。実Role・業務規則・Prelude・Desktop自己構築の接続 |
| [`ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_PRODUCT_2026-11.md`](ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_PRODUCT_2026-11.md) | 同上。**§40〜44（2026-11-14）**。製品診断・外部宣言の投影・説明/図解/実行の展開・コード生成 |
| [`ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_REBUILD_2026-11.md`](ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_REBUILD_2026-11.md) | 同上。**§45以降（2026-11-15）**。「読める仕様」から「再構築できる実装」へ |
| [`TEI_CONFIGURATION_DISCUSSION_REVIEW_2026-10-28.md`](TEI_CONFIGURATION_DISCUSSION_REVIEW_2026-10-28.md) | 10月28日時点の構成議論の再精査。三規則合成正常系の訂正、統合された参照実装と次の比較 |
| [`APPLICATION_PATTERN_V1_DESIGN.md`](APPLICATION_PATTERN_V1_DESIGN.md) | アプリケーションの構成パターンの設計・実装基準（ISSUE-000005 / ADR-0017 / ADR-0018） |
| [`LEGACY_AUTH_V1_DESIGN.md`](LEGACY_AUTH_V1_DESIGN.md) | 既存の認証仕様を保ち、認証・認可の機能へ接続する設計（ISSUE-000003 / ADR-0019） |
| [`CAPABILITY_OUTCOME_V1_DESIGN.md`](CAPABILITY_OUTCOME_V1_DESIGN.md) | 機能の業務結果・名前付きの結果と実行エラーを分離する設計（ISSUE-000009 / ADR-0020） |
| [`APPLICATION_DRIVER_V1_DESIGN.md`](APPLICATION_DRIVER_V1_DESIGN.md) | 構成パターンの解決から、機能と契約に基づく問い合わせの実行、観測までの境界（ISSUE-000006 / ADR-0019 / ADR-0020 / ADR-0021 / ADR-0023） |
| [`DATABASE_CONTRACT_QUERY_V1_DESIGN.md`](DATABASE_CONTRACT_QUERY_V1_DESIGN.md) | 契約に基づく問い合わせの形式、SQLによる実現、実行器との対応付け、提供実装の実行基盤という四層（ISSUE-000018〜ISSUE-000021 / ADR-0007 / ADR-0021） |
| [`DATABASE_DIALECT_PLUGIN_DESIGN_2026-10.md`](DATABASE_DIALECT_PLUGIN_DESIGN_2026-10.md) | PostgreSQLとSQLiteを対象に、関係データベースの共通契約と製品ごとの方言プラグインを分ける検討案（識別子、方言の面、製品の版、現行コードの仕分け、実施順序） |
| [`SQL_DIALECT_LIMITATIONS_2026-11.md`](SQL_DIALECT_LIMITATIONS_2026-11.md) | SQL方言の共通契約（`internal/database/sqlgen`）が運ぶ構成要素（CTE・名前付きウィンドウ・集合操作）、未対応の構成要素、DBごとの差、呼出し側が担う契約（検証済み識別子の受渡し、未配線の名前付きパラメータ） |
| [`EXPLICIT_FUNCTION_DATA_MAPPING_AND_STANDARD_ROLES_2026-11.md`](EXPLICIT_FUNCTION_DATA_MAPPING_AND_STANDARD_ROLES_2026-11.md) | Functionごとに必要なRelation Path／Field／Scopeを明示し、標準Data構造へ意味Roleを適用するHeadless検証。Read Footprint・Claim Closure・実Provider／開示資格の区別（[#2506](https://github.com/hat47x/tei-platform/issues/2506)、[#2620](https://github.com/hat47x/tei-platform/issues/2620)、評価待ち） |
| [`DATABASE_QUERY_INPUT_NULLABILITY_2026-10.md`](DATABASE_QUERY_INPUT_NULLABILITY_2026-10.md) | Query入力のmissingと明示NULLを区別し、presence/nullを契約で明示してSQL実行前に拒否する検討案（[#2056](https://github.com/hat47x/tei-platform/issues/2056)、未採用） |
| [`GENERATOR_REVOCATION_APPROVAL_BOUNDARY_2026-10.md`](GENERATOR_REVOCATION_APPROVAL_BOUNDARY_2026-10.md) | 生成器の失効承認recordをregistry編集と分離し、対象一致・監査・再生成の完了条件を整理する検討案（[#2076](https://github.com/hat47x/tei-platform/issues/2076)、未採用） |
| [`CONTRACT_ONLY_GENERATIVE_PROVIDER_POC_2026-10.md`](CONTRACT_ONLY_GENERATIVE_PROVIDER_POC_2026-10.md) | 実装を持たない契約と独立した適合試験を先に共有し、案件内でAIまたは人が必要なProviderだけを補完するPoC案（[#1975](https://github.com/hat47x/tei-platform/issues/1975)、未採用） |
| [`BUSINESS_LIFECYCLE_V1_DESIGN.md`](BUSINESS_LIFECYCLE_V1_DESIGN.md) | 業務の状態遷移を意味の正本として定義し、実行・観測する設計（ISSUE-000038 / ADR-0024 / ADR-0025） |
| [`DESIGN_SYNTHESIS_CROSS_VIEW_PROOF_DESIGN.md`](DESIGN_SYNTHESIS_CROSS_VIEW_PROOF_DESIGN.md) | RQ-026の複数視点の照合を、対象を限定した証明上の条件として設計案の候補を絞り込む処理へ接続する、評価待ちの設計 |
| [`ARTIFACT_SET_SCOPE_AND_CONSUMER_READ_EVIDENCE_2026-11.md`](ARTIFACT_SET_SCOPE_AND_CONSUMER_READ_EVIDENCE_2026-11.md) | #2482・#2604の導出Artifactについて、Application/Consumerの必要集合とManifest内部整合、公開一式の実読取を区別する検証計画（提案中・未採用） |
| [`CROSS_LAYER_CONTRACT_PRESERVATION_AND_CLAIM_QUALIFICATION_2026-11.md`](CROSS_LAYER_CONTRACT_PRESERVATION_AND_CLAIM_QUALIFICATION_2026-11.md) | 意味・Contract・Trait・Mapping・Build・実Consumerを越えるClaimの非昇格、Scope相対の再資格化、複数領域への受入引渡し（横断設計候補・未採用） |
| [`TOPOLOGY_COMPOSITE_VIEWS_AND_PIPELINE_2026-10.md`](TOPOLOGY_COMPOSITE_VIEWS_AND_PIPELINE_2026-10.md) | トポロジーの基本構造・複合図表と関連表・Complect解消・開発パイプラインの完全性を、既存契約へ照合する未採用の設計・段階的実証計画 |
| [`PROJECT_PLUGIN_COMPOSITION_DESIGN.md`](PROJECT_PLUGIN_COMPOSITION_DESIGN.md) | 案件ごとのプラグイン、画面部品一式、仕様テンプレート、構成プロファイルの境界（[GitHub #1016](https://github.com/hat47x/tei-platform/issues/1016)、評価待ち） |
| [`MULTILINGUAL_SEMANTIC_RESOURCE_DESIGN_2026-10.md`](MULTILINGUAL_SEMANTIC_RESOURCE_DESIGN_2026-10.md) | 意味モデルと表示資源を分離する多言語対応、言語資源の所有、代替、配布、翻訳の確認（[GitHub #1396](https://github.com/hat47x/tei-platform/issues/1396)、評価待ち） |
| [`MULTILINGUAL_BUSINESS_DATA_AND_AI_TRANSLATION_2026-10.md`](MULTILINGUAL_BUSINESS_DATA_AND_AI_TRANSLATION_2026-10.md) | 多言語の業務属性、記述の版・保存・検索・公開と、生成AIによる翻訳候補・確認・受理（[GitHub #1453](https://github.com/hat47x/tei-platform/issues/1453)、評価待ち） |
| [`MULTILINGUAL_TRANSPARENT_PLUGIN_OVERLAY_2026-10.md`](MULTILINGUAL_TRANSPARENT_PLUGIN_OVERLAY_2026-10.md) | 通常プラグインへ多言語の表示情報を後付けする意味参照・適用許可・競合解決と合成（[GitHub #1551](https://github.com/hat47x/tei-platform/issues/1551)、参照実装検証中） |
| [`CAPABILITY_INVOCATION_CONTEXT_DESIGN.md`](CAPABILITY_INVOCATION_CONTEXT_DESIGN.md) | 機能に渡す意味上の要求と、ホストが注入する実行時の文脈を分ける、評価待ちの設計（[GitHub #1118](https://github.com/hat47x/tei-platform/issues/1118)） |
| [`TEI_DESIGN_CONTEXT_TEST_HARNESS_INTEGRATION_2026-11.md`](TEI_DESIGN_CONTEXT_TEST_HARNESS_INTEGRATION_2026-11.md) | 設計ContextからTest Skill/Harnessを経て独立検証へ至る統合計画（[#3262](https://github.com/hat47x/tei-platform/issues/3262)、[#3223](https://github.com/hat47x/tei-platform/pull/3223)と接続） |
| [`PLUGIN_DEPENDENCY_IO_MAPPING_DESIGN_2026-10.md`](PLUGIN_DEPENDENCY_IO_MAPPING_DESIGN_2026-10.md) | プラグイン間の依存を、受け渡す項目・パラメータ・値の出どころ・対応付けと変換・多重度・版の変化まで含めて整理する方式設計候補（[GitHub #1223](https://github.com/hat47x/tei-platform/issues/1223)、評価待ち） |
| [`PLUGIN_SEMANTIC_BINDING_AND_STANDARD_COMPONENTS_2026-12.md`](PLUGIN_SEMANTIC_BINDING_AND_STANDARD_COMPONENTS_2026-12.md) | プラグインが提供する標準業務部品（ログイン・組織・ワークフロー・ジョブ等）を、案件固有のSemantic Data・属性・Contextへ結ぶ項目群と標準機能注入の設計。`internal/standardcomponent` と参照CLIで4部品の解決・診断を実装し、製品DSL/loader/CLI接続も実装、実Plugin選択・実行は未実施（#1127・#2506・#2507に関連） |
| [`PLUGIN_NAMESPACE_AND_OPTIONAL_COMPOSITION_2026-10.md`](PLUGIN_NAMESPACE_AND_OPTIONAL_COMPOSITION_2026-10.md) | `tei.std` / `tei.experimental` / `tei.contrib` の管理名前空間と、Principal・DB・TransactionをCoreへ強制しない案件選択型Compositionの設計候補（提案中） |
| [`SUI_REFERENCE_ADOPTION_DESIGN_2026-09.md`](SUI_REFERENCE_ADOPTION_DESIGN_2026-09.md) | SUIの既存実装を生かしながらTEIへ移行するための設計基準 |
| [`SUI_TEI_MIGRATION_IMPLEMENTATION_PACKET_2026-11.md`](SUI_TEI_MIGRATION_IMPLEMENTATION_PACKET_2026-11.md) | SUI→TEI移行のM1〜M6を、変更範囲・型・試験・受入・Owner判断・完了条件までPR単位に具体化した実装前の提案（[#3401](https://github.com/hat47x/sui-sensemaking/issues/3401)、[#2497](https://github.com/hat47x/tei-platform/issues/2497)、未採用） |
| [`CROSS_VIEW_CHANGE_QUALIFICATION_REFERENCE_DRAFT.md`](CROSS_VIEW_CHANGE_QUALIFICATION_REFERENCE_DRAFT.md) | Issue #1143で検討中の、複数の視点にまたがる変更の適格性確認案。参照用の契約としては未採用 |
| [`STUDIO_CONSUMER_FRESHNESS_BOUNDARY_2026-10.md`](STUDIO_CONSUMER_FRESHNESS_BOUNDARY_2026-10.md) | #1124の非Host Studio Consumerが非同期応答・Graph描画選択・Source/Accepted/readinessの鮮度を別々に検査する未採用の設計補足 |
| [`PLUGIN_MANAGEMENT_CONTRACT_2026-11.md`](PLUGIN_MANAGEMENT_CONTRACT_2026-11.md) | プラグイン管理の状態分離・理由コード対応・role契約対応表・データlevel導出を1箇所にまとめる管理契約（[#2044](https://github.com/hat47x/tei-platform/issues/2044)、S1は[#4376](https://github.com/hat47x/tei-platform/issues/4376)で実装、S2〜S5は追記）。§10は配布パッケージの受取り検証、§11は外部作者のプラグインを迎える五つの入口（verify／adoption／switch／catalog-search／inventory）の分担と、語彙・未検証範囲の扱いを定める |
| [`PLUGIN_REQUIREMENT_FORMS_2026-12-05.md`](PLUGIN_REQUIREMENT_FORMS_2026-12-05.md) | 外部作者の依存宣言の現在形（`requires plugin <id> ^<major>` の一形式）と、**表現できない三つ**（能力による依存・任意依存・依存スコープ）を実装から読める事実として残す設計の増分。能力依存は候補選択の規則が、任意依存はLockの意味が未決であることを明記し、いずれも未実装と書く（[#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#5931](https://github.com/hat47x/tei-platform/issues/5931)） |
| [`PLUGIN_CAPABILITY_SELECTION_RULE_2026-12-06.md`](PLUGIN_CAPABILITY_SELECTION_RULE_2026-12-06.md) | 能力による依存を足す場合の**候補選択の規則**（環境が明示したもの→新しい版→同版重複は停止）を定め、既存の`resolvePlugin`・`ResolvedSet`・`Lock`・拒否コードへどう載せるかを書く設計。**実装は含まない**。候補集合を表す型と、各呼び出し元が候補が複数のとき何をするかが未決のため、その二つを先に決める順序も記す（[#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)） |
| [`PLUGIN_SIGNATURE_VERIFY_2026-12-08.md`](PLUGIN_SIGNATURE_VERIFY_2026-12-08.md) | Publisher署名検証の設計。SB-1パッケージのバイト列そのものへの ed25519 署名を sidecar 形式で行い、検証の規則（ダイジェスト一致・鍵形式・署名一致）を決める。**「署名が有効」は「Publisherが信頼できる」とは違う**ため、publisher-key-binding・
evocation・install-or-enable は notEstablished に残す。作成は materialize とは別の `SignPluginPackage` とし、検査の語彙は入口ごとに閉じる（[#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)）。設計済み・未実装。 |
| [PLUGIN_INSTALL_ENABLE_PLAN_2026-12-09.md](PLUGIN_INSTALL_ENABLE_PLAN_2026-12-09.md) | install-or-enable 天井の設計。plugin-plan の閉じた動作集合（disable・remove・delete-data・convert-data・update）に install と enable を足し、install は Workspace外の検証済みSB-1パッケージを入力として受け取る。enable は disable の逆で、得る能力を \OptionalFeaturesGained\ に返す。**計画は自分を適用しない**——適用は #2550/#2553 の資格ある入口であり、実行時の起動も別（[#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)）。設計済み・未実装。 |
| [PLUGIN_TRUST_DIRECTORY_2026-12-09.md](PLUGIN_TRUST_DIRECTORY_2026-12-09.md) | 鍵台帳（trust-directory）の設計。\publisher-key-binding\ 投影が根拠とする「どの鍵がどの Publisher のものか」の供給を、JSON文書として保存し、決定論的で誤りを拒否する読みで読めるようにする。重複した組・形式の誤った鍵・非正準なバイト列は拒否——**二通りに読める台帳は束縛の答えを検証不能にする**。台帳と反復フラグの併用を許し、同じ組の二重供給は拒否する。**台帳は署名されない**——台帳の鍵をどう署名するかという回帰を避け、保全性は台帳を置く場所が担う。\	rust-directory\・\
evocation\・\install-or-enable\ は notEstablished に残す（[#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)）。設計済み・実装済み。 |
| [PLUGIN_REVOCATION_2026-12-10.md](PLUGIN_REVOCATION_2026-12-10.md) | 失効（revocation）の設計。失効の一覧は呼び手が供給するJSON文書（trust-directory と同じ正準化・決定論・誤り拒否の判断）。照合の鍵は \publicKey\——**鍵の失効は鍵に紐付くのであり名前に紐付くのではない**。失効した鍵の署名は署名語彙の新しいコード（\SIGNATURE_KEY_REVOKED\）で拒否し、束縛の答えは現れない——**使えない鍵の束縛は答えとして現れない**。台帳・反復フラグ・失効一覧の三供給源で失効が優先。\
| [`PLUGIN_TRUST_INTO_DECISION_2026-12-11.md`](PLUGIN_TRUST_INTO_DECISION_2026-12-11.md) | 信頼の証拠を決定の入口と受け渡しへ通す設計。**問われて拒否された署名の下で計画を作らない**（`incoming-signature-refused`）・問われていない署名は拒否でない（`publisher-signature` は天井に残る）・`PlanSnapshot.incoming.trust` に問いの記録（`not-asked`/`verified`/`refused`）と答え（署名者・鍵指紋・束縛・失効を問うたか）を載せ適用側が再照合する・**スナップショットは事実であり許可ではない**・**信頼は呼び手に相対的でLockは共有されるのでLockに載せない**（[#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)・[#2550](https://github.com/hat47x/tei-platform/issues/2550)）。設計済み・実装済み。 |
| [`PLUGIN_TRUST_IN_CONFORMANCE_2026-12-12.md`](PLUGIN_TRUST_IN_CONFORMANCE_2026-12-12.md) | 適合性と切替に信頼の段を置く設計。適合性レポートに **`signature` 段**を bytes と declaration の間に置き、問われなければ `not-attempted`・拒否なら `failed`・コードは**既存の `SIGNATURE_*` を再使用**（適合性の語彙を増やさない）。天井は合成する投影の和集合で、**問いの有無で動かない**。切替は **`targetTrust` として事実だけを別欄で報告し `switchable` を動かさない**——切替の問いは「何が変わるか」であり信頼の可否ではない（[#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)）。設計済み・実装済み。 |
| [`PLUGIN_PLAN_SNAPSHOT_RECHECK_2026-12-12.md`](PLUGIN_PLAN_SNAPSHOT_RECHECK_2026-12-12.md) | 計画の事実集合を適用の前に照合する設計。**閉じた12語の移動**（`declaration-fingerprint`・`source-fingerprint`・`plugin-lock-fingerprint`・`permission`・`settings-version`・incomingの7語）を辞書順で返し、現在の事実は**計画を作ったのと同じコード経路**で組み立てる（第二の解決器を作らない）。計画自身の`digest`を検査し、不一致は`INVALID_PLAN_DIGEST`で拒否する。**照合は適用しない・再決定しない・許可しない**——`matches:true`は「事実が同じ」であり「適用してよい」ではない。移動は拒否ではない（[#2550](https://github.com/hat47x/tei-platform/issues/2550)・[#2553](https://github.com/hat47x/tei-platform/issues/2553)・[#4377](https://github.com/hat47x/tei-platform/issues/4377)）。設計済み・実装済み。 |
| [`PLUGIN_PLAN_FACT_PROVENANCE_2026-12-13.md`](PLUGIN_PLAN_FACT_PROVENANCE_2026-12-13.md) | 事実の出所を記録しない事実集合は照合できない、という設計。`sourceFingerprint` が**一つの欄で manifest と Source Index の二つの digest を運ぶ**ため、出所を省いた照合が「動いていないものを動いた」と報告し得る。`PlanSnapshot` に `sourceFingerprintProvenance`（`manifest`／`source-index`）と `targetLockFingerprint`（update が2つの lock から作られる）を記録し、**照合は記録が名指す入力を要求して代用を拒否する**。語彙は12語から14語へ（[#2550](https://github.com/hat47x/tei-platform/issues/2550)・[#2553](https://github.com/hat47x/tei-platform/issues/2553)・[#4377](https://github.com/hat47x/tei-platform/issues/4377)）。設計済み・実装済み。 |
| [`PLUGIN_SIGN_AUTHOR_ENTRY_2026-12-13.md`](PLUGIN_SIGN_AUTHOR_ENTRY_2026-12-13.md) | 署名の作者側の入口の設計。`plugin-package-sign` が作者の ed25519 鍵で sidecar を作り、利用者の `plugin-package-verify -signature` がそのまま読める形にする。**正規のSB-1バイト列にだけ署名**し（署名はバイト列に対するもの）、**秘密鍵は決して出力しない**（報告するのは公開鍵の指紋だけ）、**既存の `-out` は上書きしない**（配布物の写しを黙って替えない）。鍵の生成と保管は運用であり、CLIは渡された鍵を読むだけ。作者の鍵は作者の主張であり、信頼の集合は利用者のもの（[#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)）。設計済み・実装済み。 |
| [`PLUGIN_TRUST_MATERIAL_AUTHORING_2026-12-14.md`](PLUGIN_TRUST_MATERIAL_AUTHORING_2026-12-14.md) | 信頼材料の利用者側の入口の設計。**同じ台帳の中身でも、人が書いた整形式JSONは `TRUST_DIRECTORY_NOT_CANONICAL` で拒否される**（実測）——正準性は「同じ意図は同じバイト列」を保証する規約であり緩めない。代わりに `plugin-trust-directory`・`plugin-revocation-list` が**正準形を作る**。書く前に**製品の読みで受理を確かめ**、既存ファイルは置き換えず、既にある組・鍵の再追加は拒否する（黙って重複を解消すると呼び手の意図が消える）。**道具は信頼を決めない**——記録するのは呼び手の主張であり、天井は既存語のまま（[#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)）。設計済み・実装済み。 |
evocation-freshness\（供給された一覧が今も正しいか）は notEstablished に残す（[#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)）。設計済み・未実装。 |
| [`BUSINESS_EFFECT_LIFECYCLE_DESIGN_2026-10.md`](BUSINESS_EFFECT_LIFECYCLE_DESIGN_2026-10.md) | 副作用を伴う実行の段階、確定後の外部効果、冪等の識別子、確定状態、補償、一括処理の再開をまとめる、評価待ちの設計（[GitHub #1129](https://github.com/hat47x/tei-platform/issues/1129)、[#1130](https://github.com/hat47x/tei-platform/issues/1130)） |
| [`BUSINESS_ACTION_COMPLETION_EVIDENCE_DESIGN_2026-11.md`](BUSINESS_ACTION_COMPLETION_EVIDENCE_DESIGN_2026-11.md) | Business Actionの完了述語、必要対象集合の完全性、Function利用箇所・実確定Effect・外部証拠の接合を区別する未採用の設計（[#1125](https://github.com/hat47x/tei-platform/issues/1125)、[#1119](https://github.com/hat47x/tei-platform/issues/1119)） |
| [`EXECUTION_CORRELATION_DESIGN_2026-10.md`](EXECUTION_CORRELATION_DESIGN_2026-10.md) | 一つの業務操作を実行先から提供元まで追跡し、意味の版・ビルド・ロックへ戻るための識別子と記録の規則。担当Issueは無く、評価待ち |
| [`SEMANTIC_CHANGE_DATA_EVOLUTION_DESIGN_2026-10.md`](SEMANTIC_CHANGE_DATA_EVOLUTION_DESIGN_2026-10.md) | 受理した意味の変更と既存の業務データの両立性の判定、影響の観測、段階的な移行。担当Issueは無く、評価待ち |
| [`KNOWLEDGE_VARIATION_DESIGN_2026-10.md`](KNOWLEDGE_VARIATION_DESIGN_2026-10.md) | 再利用した知識の変動点、適用先での選択と分岐、再利用元の更新の扱い。RQ-027・RQ-029に対応する、評価待ちの設計 |
| [`GENERATOR_CONTRACT_BOUNDARIES_DESIGN_2026-10.md`](GENERATOR_CONTRACT_BOUNDARIES_DESIGN_2026-10.md) | 生成器の契約に宣言する、派生名の規則・拡張点・AIの書込み窓・要求する能力と縮退。評価待ちの設計（[GitHub #2090](https://github.com/hat47x/tei-platform/issues/2090)、[#2092](https://github.com/hat47x/tei-platform/issues/2092)、[#2094](https://github.com/hat47x/tei-platform/issues/2094)、[#2096](https://github.com/hat47x/tei-platform/issues/2096)） |
| [`BUSINESS_DATA_IMPORT_DESIGN_2026-10.md`](BUSINESS_DATA_IMPORT_DESIGN_2026-10.md) | 人が用意した業務データと初期データの取込みを、通常のCapabilityの検証・認可・結果の分離を通して行うための段階案（[GitHub #1807](https://github.com/hat47x/tei-platform/issues/1807)） |
| [`POSTGRES_CONSTRAINT_RENDERING_DESIGN_2026-10.md`](POSTGRES_CONSTRAINT_RENDERING_DESIGN_2026-10.md) | PostgreSQL提供元が主キー・一意制約・外部キーを出力できない現状と、制約の名前の決め方、段階的な解消案（[GitHub #1803](https://github.com/hat47x/tei-platform/issues/1803)） |
| [`AUTHORING_TOOL_FEATURE_TRANSFER_MAP_2026-10.md`](AUTHORING_TOOL_FEATURE_TRANSFER_MAP_2026-10.md) | 既存の設計ツール（X-TEA ModelerとEditor）の機能を、担当Issue・新規Issue・移植しない機能へ仕分けた対応表（[GitHub #1802](https://github.com/hat47x/tei-platform/issues/1802)） |
| [`AUXILIARY_DESIGN_INFORMATION_PLACEMENT_2026-10.md`](AUXILIARY_DESIGN_INFORMATION_PLACEMENT_2026-10.md) | 用語、改訂履歴、注記、区分などの補助情報を、意味の正本・導出・表示情報・運用の記録のどれに置くかの案（[GitHub #1808](https://github.com/hat47x/tei-platform/issues/1808)） |
| [`GENERATIVE_LOWCODE_PRODUCT_STRATEGY_2026-10.md`](GENERATIVE_LOWCODE_PRODUCT_STRATEGY_2026-10.md) | 生成AIネイティブなローコード開発基盤としての価値仮説、適用範囲、優先順位、測定と撤回条件（#2016〜#2021、未採用） |
| [`CHANGE_CONTINUITY_DESIGN_2026-10.md`](CHANGE_CONTINUITY_DESIGN_2026-10.md) | 更新・再生成で案件の知識と処理を保つ機能、AI編集と業務経路、派生名と意味への対応、能力の照合、担当境界と受入候補（#2090〜#2096） |
| [`DSH_DEVELOPMENT_PLUGIN_PROPOSAL_2026-10.md`](DSH_DEVELOPMENT_PLUGIN_PROPOSAL_2026-10.md) | DeepSeek HarnessをTEI開発の薄いAdapterとして使うためのプラグイン・スキル提案（未実装） |
| [`PRODUCTIVITY_BENCHMARK_PROTOCOL_2026-10.md`](PRODUCTIVITY_BENCHMARK_PROTOCOL_2026-10.md) | 従来型コーディング・ローコード・TEIを同じ業務変更で比較する手順、指標、不確かさ、撤回条件（[GitHub #2018](https://github.com/hat47x/tei-platform/issues/2018)、未実施） |
| [`DELIVERY_PLUGIN_COMPOSITION_2026-10.md`](DELIVERY_PLUGIN_COMPOSITION_2026-10.md) | 個人・SIer・SaaSの提供形態を、形態別実装ではなくプラグインの選択で構成する設計案（[GitHub #2020](https://github.com/hat47x/tei-platform/issues/2020)、[ADR-0036](../adr/0036-delivery-forms-as-plugin-composition.md)） |
| [`TECH_VALIDATION_SAMPLES_2026-10.md`](TECH_VALIDATION_SAMPLES_2026-10.md)。**§1〜3・§5〜8を載せる入口**で、§4（サンプルごとの設計）は下のファイルへ分かれている（パスは変えていない） | ピーキーな要件の目録と、それを一つの作業の流れで同時に起こす技術検証用サンプル(既存の検証用資産の再編と新設)の構成案(未採用) |
| [`TECH_VALIDATION_SAMPLES_DESIGN_2026-10.md`](TECH_VALIDATION_SAMPLES_DESIGN_2026-10.md) | [技術検証用サンプルの統合設計](TECH_VALIDATION_SAMPLES_2026-10.md) の一部。**§4（サンプルごとの設計）**を載せる |
| [`AI_NATIVE_PLUGIN_COMPOSITION_DESIGN_2026-10.md`](AI_NATIVE_PLUGIN_COMPOSITION_DESIGN_2026-10.md) | 標準機能を含む製品構成を交換可能にし、生成AIの設計・実装・検証の足場にもする最小プラグイン規約の設計候補（[GitHub #1223](https://github.com/hat47x/tei-platform/issues/1223)ほか） |
| [`BUSINESS_PROCEDURE_DESIGN_QUALITY_MODEL_2026-09.md`](BUSINESS_PROCEDURE_DESIGN_QUALITY_MODEL_2026-09.md) | 業務手順の設計品質を、業務意味を根拠を失わずに説明・検証・修正できる程度で評価するモデル（RQ-025・RQ-026） |
| [`CLI_C2_DISCLOSURE_BOUNDARY_DESIGN.md`](CLI_C2_DISCLOSURE_BOUNDARY_DESIGN.md) | CLIのinspect・traceで、開示してよい内容を既存のAuthorization Capabilityで判定する境界の設計候補（[GitHub #1178](https://github.com/hat47x/tei-platform/issues/1178)） |
| [`CLI_JSON_OUTPUT_CONTRACT_2026-10.md`](CLI_JSON_OUTPUT_CONTRACT_2026-10.md) | `tei commands`が広告する読取りコマンドのJSON出力の現状一覧、`tei.cli.*/v0`の互換変更の区別の規則案、schemaVersion追加と失敗時形式の決定案（[GitHub #2354](https://github.com/hat47x/tei-platform/issues/2354)、提案中） |
| [`CLI_FIRST_INTERFACE_DESIGN.md`](CLI_FIRST_INTERFACE_DESIGN.md) | CLIを主入口とし、画面・API・CLIで共通にする意味（対象ID・版・検証結果・受理の成否など）を分けるインターフェース設計の初期案 |
| [`CORDIS_CONTINUOUS_PLUGIN_UPDATE_EVALUATION_2026-10.md`](CORDIS_CONTINUOUS_PLUGIN_UPDATE_EVALUATION_2026-10.md) | Cordis由来の合成機構とTEIプラグインの継続更新の比較検討記録（[ADR-0032](../adr/0032-composition-kernel-replacement.md)で前提が置き換えられた） |
| [`CORE_SUBPROJECT_ISOLATION_PROBE_2026-10.md`](CORE_SUBPROJECT_ISOLATION_PROBE_2026-10.md) | 合成基盤を独立して構築できるかを確かめる局所的な検証手順（[ADR-0033](../adr/0033-core-and-plugin-subprojects.md)に関連） |
| [`CRITICAL_LOWERING_CONTRACT_DESIGN.md`](CRITICAL_LOWERING_CONTRACT_DESIGN.md) | 宣言からTargetの実現へ段階的に接続するCritical Lowering契約の候補 |
| [`CROSS_ROUTE_FUNCTIONAL_PARITY_AND_TEST_DERIVATION.md`](CROSS_ROUTE_FUNCTIONAL_PARITY_AND_TEST_DERIVATION.md) | 経路間の業務機能の完全性と、Scenarioから導くE2E試験の設計。既存`tei scenario verify/generate/run/check`による限定Referenceと、未実装のWeb/GUI・実Provider E2Eを区別する |
| [`CROSS_SEARCH_AND_REPLACE_PROPOSAL_2026-10.md`](CROSS_SEARCH_AND_REPLACE_PROPOSAL_2026-10.md) | 横断検索と、置換を変更案へ変換する最小経路の設計案（[GitHub #1804](https://github.com/hat47x/tei-platform/issues/1804)、PoC） |
| [`CROSS_SEARCH_ACCEPTANCE_EXECUTION_2026-10.md`](CROSS_SEARCH_ACCEPTANCE_EXECUTION_2026-10.md) | 横断置換の変更案を受理境界へ渡し、受理後に各視点へ再投影する受理実行段の設計案（[GitHub #1804](https://github.com/hat47x/tei-platform/issues/1804)、PoC） |
| [`CROSS_VIEW_TYPED_REFERENCE_CONTRACT_2026-10.md`](CROSS_VIEW_TYPED_REFERENCE_CONTRACT_2026-10.md) | 三視点の意味参照と変更影響の初期契約。参照契約の実装・試験は導入済みで、受理済みモデルの第二の正本ではない（[GitHub #1120](https://github.com/hat47x/tei-platform/issues/1120)） |
| [`DATA_DERIVATION_REFERENCE_CONTRACT.md`](DATA_DERIVATION_REFERENCE_CONTRACT.md) | データ導出規則の最小意味契約（検証案）。導出関係の意味契約の正本 |
| [`DATA_DERIVATION_CONTRACT_REFERENCE.md`](DATA_DERIVATION_CONTRACT_REFERENCE.md) | データ導出規則の参照実装と検証範囲の案内（[GitHub #1637](https://github.com/hat47x/tei-platform/issues/1637)）。意味契約は上の文書が正本 |
| [`EVALUATION_CONTEXT_DETERMINISM_2026-10.md`](EVALUATION_CONTEXT_DETERMINISM_2026-10.md) | データ導出の評価文脈の明示入力と決定的な再評価の設計整理（[GitHub #1720](https://github.com/hat47x/tei-platform/issues/1720)、採用前） |
| [`TEMPORAL_MEANING_DISTINCTION_2026-10.md`](TEMPORAL_MEANING_DISTINCTION_2026-10.md) | 導出値の時間意味(過去時点の再計算・規則の版・確定した保存値)を区別する提案（[GitHub #1727](https://github.com/hat47x/tei-platform/issues/1727)） |
| [`DESKTOP_STUDIO_HOST_INTEGRATION_DESIGN.md`](DESKTOP_STUDIO_HOST_INTEGRATION_DESIGN.md) | Desktop Studio Hostの操作・状態・資源の境界の設計候補。実機の起動と操作の検証は未実施 |
| [`DSL_OPERATOR_PLUGIN_COMPOSITION_DESIGN.md`](DSL_OPERATOR_PLUGIN_COMPOSITION_DESIGN.md) | DSLの言語プラグインと演算子の合成についての設計候補 |
| [`THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md`](THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md) | 三要素分析の意味拡張／方法論・図法／図面投影・配置・編集候補を分離し、既存Studio・Source受理・旧資産Adapterへ接続する設計候補（#1124/#1125/#1126、未採用） |
| [`TEI_SELF_DESCRIPTION_REVIEW_SLICE_2026-11.md`](TEI_SELF_DESCRIPTION_REVIEW_SLICE_2026-11.md) | TEI自身の要求を三要素分析法のモデル定義・同名ノード／並行辺のインスタンス・図面・Source位置・独立Expectedで照合する第一縦断。read-onlyのCRUD対応表の操作集合・独立検証と、原典の実証資格を区別する設計・検収票。例示図は正式な意味受理や実Providerの証拠ではない。 |
| [`EXAMPLE_ER_SLIDE_M1_2026-10.md`](EXAMPLE_ER_SLIDE_M1_2026-10.md) | 具体例からER図のスライドへつなぐ参照実装（M1）の候補 |
| [`EXTERNAL_SEMANTIC_ACCEPTANCE_HANDOFF_2026-10.md`](EXTERNAL_SEMANTIC_ACCEPTANCE_HANDOFF_2026-10.md) | 外部の業務意味資産の選択と、案件での受理を結ぶ証拠契約の候補 |
| [`GENERIC_CAPABILITY_MIGRATION_DESIGN.md`](GENERIC_CAPABILITY_MIGRATION_DESIGN.md) | Generic Capabilityへの移行設計（評価待ち・未採用） |
| [`LOGICAL_RULE_SOURCE_CUT_PREFLIGHT.md`](LOGICAL_RULE_SOURCE_CUT_PREFLIGHT.md) | 候補キー・関数従属性の撤回に向けた、正本ソースの範囲を特定する読み取り専用の参照機構（[GitHub #1126](https://github.com/hat47x/tei-platform/issues/1126)） |
| [`SEMANTIC_LOGICAL_IDENTITY_FD_AUTHORING.md`](SEMANTIC_LOGICAL_IDENTITY_FD_AUTHORING.md) | 論理候補キーと関数従属性を正本ソースで明示宣言する、読み取りと静的検証の最小実装（[GitHub #1126](https://github.com/hat47x/tei-platform/issues/1126)） |
| [`RELATION_HISTORICAL_IMPACT_2026-10.md`](RELATION_HISTORICAL_IMPACT_2026-10.md) | Relationの削除・改名・分割で、変更前の状態から過去の参照を取り出す読み取り専用の拡張（[GitHub #1126](https://github.com/hat47x/tei-platform/issues/1126)） |
| [`PLUGIN_SELF_BUILD_PRODUCTION_CONTRACT_2026-10.md`](PLUGIN_SELF_BUILD_PRODUCTION_CONTRACT_2026-10.md) | プラグインのセルフビルドの最小契約と移行Gateの検討案。production仕様の採用ではない |
| 文書 | 対象 |
| --- | --- |
| [`VERIFIED_COMPOSITION_BOM_AND_MATRIX_DESIGN_2026-11.md`](VERIFIED_COMPOSITION_BOM_AND_MATRIX_DESIGN_2026-11.md) | 検証済みPlugin構成BOM、多版Matrix、Pairwise、独立Expected、実Artifactと同一Attempt、Trait/HTTP例外Coverageの資格分離（[#3267](https://github.com/hat47x/tei-platform/issues/3267)、評価待ち） |
| --- | --- |
| [`THREE_VIEW_DIAGRAM_CROSS_REFERENCE_PROJECTION_2026-11.md`](THREE_VIEW_DIAGRAM_CROSS_REFERENCE_PROJECTION_2026-11.md) | 三視点Data/Function/Business Diagram・CRUD Cross-referenceのSource追跡、複数Canvas・可逆編集の受入と合成Fixture（[#1124](https://github.com/hat47x/tei-platform/issues/1124)、Draft #3263・未採用） |
| [`EXTERNAL_GO_MODULE_ADMISSION_CONTRACT_2026-11.md`](EXTERNAL_GO_MODULE_ADMISSION_CONTRACT_2026-11.md) | 外部Go Module入力をSource閉包へ入れられるかの判断材料。観測済みの事実と三つの選択肢・既定案・覆す条件を並べた検討案で、方針の採用ではない（[GitHub #2831](https://github.com/hat47x/tei-platform/issues/2831)） |
| [`REFERENCE_PORT_IMPLEMENTABILITY_GAP_TRIAGE_2026-10.md`](REFERENCE_PORT_IMPLEMENTABILITY_GAP_TRIAGE_2026-10.md) | 参照モデルの実装可否と欠落機能を、原典側で止まった理由から製品側の責務へ渡す照合方法の設計案（[GitHub #1969](https://github.com/hat47x/tei-platform/issues/1969)） |
| [`REPOSITORY_ARCHITECTURE_DEPENDENCY_GUARD_2026-10.md`](REPOSITORY_ARCHITECTURE_DEPENDENCY_GUARD_2026-10.md) | リポジトリの依存方向を守る最小ガードの実装候補 |
| [`RUNTIME_TARGET_BINARY_COMPOSITION_DESIGN.md`](RUNTIME_TARGET_BINARY_COMPOSITION_DESIGN.md) | 多様な実行環境に向けた最小ランタイムと配備単位の設計候補（評価待ち） |
| [`SEI_REFERENCE_ADOPTION_STAGE0_DESIGN.md`](SEI_REFERENCE_ADOPTION_STAGE0_DESIGN.md) | SEIの既存実装をTEIの参照として取り込む段階0（Resume・Review Projection）の設計。固定した版のみに対する検証 |
| [`STANDARD_MESSAGE_AND_LOCALIZATION_PLUGIN_2026-10.md`](STANDARD_MESSAGE_AND_LOCALIZATION_PLUGIN_2026-10.md) | 標準メッセージと多言語拡張をプラグインとして分離する候補契約とGo参照実装 |
| [`SETTINGS_TABLE_AND_OPERATION_DELEGATION_2026-12.md`](SETTINGS_TABLE_AND_OPERATION_DELEGATION_2026-12.md) | `*.tei.md` の設定の表で、値の持ち主（設計・運用・環境）を表ごとに宣言する設計。三種の委譲、型の解決、`refresh` の規則、負例、未決。読み取りと `tei settings-sheets` の投影は動き、委譲先の保存・保守画面・移行は未実装 |
| [`SUI_MIGRATION_EXTENSION_AND_SPLIT_DESIGN_2026-10.md`](SUI_MIGRATION_EXTENSION_AND_SPLIT_DESIGN_2026-10.md) | SUIの移管に向けたTEIの拡張方針とSUIの分割案（評価待ち・未採用） |
| [`SUI_TEI_MIGRATION_TASKS_2026-11.md`](SUI_TEI_MIGRATION_TASKS_2026-11.md) | read-only参照の実装知見（SUI PR #3429）を*.tei.md＋Pluginの移行タスクへ分解したもの。M0〜M6を「目的・変更境界・依存・契約案・受入・負例・未実施・委譲先・撤退条件」の作業票に整形し、順序とブロッカーを明記する（評価待ち・未採用） |
| [`TYPE_SPLIT_AND_REPLACE_PROPOSAL_2026-10.md`](TYPE_SPLIT_AND_REPLACE_PROPOSAL_2026-10.md) | 意味の型の分割・置換を変更案として扱う最小経路の設計案（[GitHub #1806](https://github.com/hat47x/tei-platform/issues/1806)、PoC） |
| [`WEB_APPLICATION_COMPOSITION_DESIGN.md`](WEB_APPLICATION_COMPOSITION_DESIGN.md) | Webアプリケーションの構成キットとして、安全な要求経路と認証方式を組み合わせる設計候補（評価待ち） |
| [`WEB_READ_WRITE_API_ADAPTER_DESIGN.md`](WEB_READ_WRITE_API_ADAPTER_DESIGN.md) | 標準Webの読込・書込API Adapterの設計候補と合成Reference。OData準拠・実DB書込・本番適合は未確認 |
| [`XTEA_STARTUP_JAR_DISTRIBUTION_EVIDENCE_2026-10.md`](XTEA_STARTUP_JAR_DISTRIBUTION_EVIDENCE_2026-10.md) | X-TEAのstartup JARの配布・版・更新に関する、外部Referenceの静的な証拠整理。実行検証・TEIの更新機構への受入証明ではない |
| [`OPERATION_SURFACE_DESIGN_2026-11.md`](OPERATION_SURFACE_DESIGN_2026-11.md) | 操作面（何ができて何が足りないか）の導出規則・来歴・未解決の分類・自律区分を定める共通設計（[#1127](https://github.com/hat47x/tei-platform/issues/1127)〜[#2144](https://github.com/hat47x/tei-platform/issues/2144)、提案中） |
| [`OPERATION_DIALOGUE_CHANNEL_DESIGN_2026-12.md`](OPERATION_DIALOGUE_CHANNEL_DESIGN_2026-12.md) | 操作一件の契約から、GUI・CLI・HTTP API・自然言語・音声の各入口が読む材料（スロット名・発話・確定結果・入口ごとの対応可否）を一つの導出で作る方式。`tei operation-dialogue`の参照実装を含む（実音声・実NLU・実HTTPは未実施） |
| [`OPERATIONS_TIMELINE_AND_RECOVERY_DIAGNOSIS_2026-12.md`](OPERATIONS_TIMELINE_AND_RECOVERY_DIAGNOSIS_2026-12.md) | 既存5記録（実行ログ・効果ジャーナル・アクセスジャーナル・発行ログ・操作ログ）と配備宣言を一つの運用の問いとして読み、識別子ごとに記録が支持する状態と次の行動を出す標準機構の設計と実装。記録をまたぐ順序は不明であることを出力に明記し、業務上の拒否を障害扱いせず、状態を終了コードに埋めない（実装済み・実運用基盤との接続は未検証）。 |
| [`DERIVED_CRUD_OPERATION_DESIGN_2026-11.md`](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md) | Data-firstから標準CRUD・検索・保守画面までの導出と、同時更新・廃止・提示の受入（[#1127](https://github.com/hat47x/tei-platform/issues/1127)、提案中） |
| [`MULTI_LEVEL_SAVE_INPUT_DESIGN_2026-12.md`](MULTI_LEVEL_SAVE_INPUT_DESIGN_2026-12.md) | 親子（見出し＋明細）を一つの保存単位として実DBへ適用するための、明細行の受け渡し形式・適用の意味・削除の表現の型の設計。実装はしない（[#1127](https://github.com/hat47x/tei-platform/issues/1127)・[#2622](https://github.com/hat47x/tei-platform/issues/2622)、提案中） |
| [`MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md`](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md) | 標準定義・Native SQL・手書きコードの三経路で同じ操作契約を扱うときの保証範囲と未対応条件U1-U8。実PostgreSQL検収の観測を仕様へ戻す（[#1127](https://github.com/hat47x/tei-platform/issues/1127)、観測記録を含む設計候補） |
| [`STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md`](STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md) | 少量の宣言からDataごとに「どこまで機能になったか・次に何を宣言すれば一つ増えるか」と、どのDataにも届かなかった宣言の理由を返す読み取り専用投影`tei recipes`の設計と独立Expected。W3の上書き規則は決めない（[#1127](https://github.com/hat47x/tei-platform/issues/1127)・[#3796](https://github.com/hat47x/tei-platform/issues/3796)、実装済みの読み取り専用投影） |
| [RECIPES_WORKBENCH_UI_SCOPE_SURVEY_2026-12-09.md](RECIPES_WORKBENCH_UI_SCOPE_SURVEY_2026-12-09.md) | Workbench 画面に \	ei recipes\ を表示する次の増分の範囲を、実コードの静的読取りで確定した調査記録。ホスト経路は整備済み、投影系のUI要素は未接続、次は投影系UI要素の共通形の判断を含む（#7800 の続き、調査記録） |
| [`LEGACY_LOWCODE_BACKEND_RECEPTION_2026-11.md`](LEGACY_LOWCODE_BACKEND_RECEPTION_2026-11.md) | 旧ローコード製品のバックエンド構造のうち、TEIが採用する知見と取り入れない設計を、実証済みの範囲とともに固定する（[#1127](https://github.com/hat47x/tei-platform/issues/1127)、設計候補） |
| [`HOOK_OUTCOME_AND_STEP_SKIP_DECLARATION_BOUNDARY_2026-12.md`](HOOK_OUTCOME_AND_STEP_SKIP_DECLARATION_BOUNDARY_2026-12.md) | 結末名の語彙と「この段を実行しない」の表現について、宣言した名前を名乗る実装が構成に存在するかを確かめる検査が無いこと、段を飛ばす語が語彙に無いことを、現行コードと旧製品の構造から固定する（[#1127](https://github.com/hat47x/tei-platform/issues/1127)、設計候補） |
| [`EFFECT_RULE_AUTHORING_DESIGN_2026-11.md`](EFFECT_RULE_AUTHORING_DESIGN_2026-11.md) | 効果規則の宣言・所有者境界の診断・仮想項目の保存境界。実行時の段階は業務副作用の設計が正本（[#1129](https://github.com/hat47x/tei-platform/issues/1129)、提案中） |
| [`RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md`](RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md) | 実行計画の宣言、業務キーによる実行の同定、再開・二重起動の拒否、帳票の決定性、無人の実行条件（[#1130](https://github.com/hat47x/tei-platform/issues/1130)、提案中） |
| [`PERIOD_STATE_SEMANTICS_DESIGN_2026-11.md`](PERIOD_STATE_SEMANTICS_DESIGN_2026-11.md) | 業務日付・会計期間の状態・締めの一貫点・確定した行の不変性・赤黒の訂正・遅延到着の方針（[#2144](https://github.com/hat47x/tei-platform/issues/2144)、提案中・中核変更のためA4判断） |
| [`DERIVED_DESIGN_ARTIFACTS_DESIGN_2026-11.md`](DERIVED_DESIGN_ARTIFACTS_DESIGN_2026-11.md) | 受理済みの意味から表定義書・機能定義書・対応一覧・DDLを決定的に導出し、差分と未解決を読む契約（[#1803](https://github.com/hat47x/tei-platform/issues/1803)、提案中） |
| [`XTEA_STANDARD_BUSINESS_SEMANTICS_2026-11.md`](XTEA_STANDARD_BUSINESS_SEMANTICS_2026-11.md) | X-TEAの標準業務ライブラリ（暦・税・通貨・採番・日付計算・利用者設定）を、宣言された意味と契約へ受け止める設計案（未採用）。年度開始・休日のData化、税率の適用期間の両端、率の種類、採番の桁あふれと欠番の契約を含む |
| [`XTEA_DERIVED_OUTPUT_RECEPTION_2026-11.md`](XTEA_DERIVED_OUTPUT_RECEPTION_2026-11.md) | X-TEAの設計書・DDL・行列・差分・一覧の往復を、TEIの導出成果物の契約（版・規則・未解決・非昇格）へ受け止める設計案（未採用） |
| [`XTEA_AUTHORING_SURFACE_RECEPTION_2026-11.md`](XTEA_AUTHORING_SURFACE_RECEPTION_2026-11.md) | X-TEAのModeler・Editor・Driverを読み、TEI Studioの作者環境と標準業務の基本機能へ受け止める形を整理した設計案（未採用）。配置検査の面分割、検索・置換の版境界、編集履歴のまとまり、雛形生成の未受理扱い、標準業務の宣言化を含む |
| [`XTEA_LOWCODE_RECEPTION_ARCHITECTURE_2026-11.md`](XTEA_LOWCODE_RECEPTION_ARCHITECTURE_2026-11.md) | X-TEAから回収したローコードの知見を、Core・Pattern・生成器・Plugin・Studio・要件のどこで受け止めるかの設計案（未採用）。パッケージ・対話フック・項目の役割・結果型・標準業務意味の判断候補を含む |
| [`DATA_OPERATIONS_KEY_SPACE_AND_MULTIPLICITY_LOSS_2026-11.md`](DATA_OPERATIONS_KEY_SPACE_AND_MULTIPLICITY_LOSS_2026-11.md) | MS-09：多様なData Structure間のKey空間・多重度・逆更新の喪失を明示する |
| [`GO_MODULE_SUPPLY_FOR_SELF_BUILD_SB0B_2026-11.md`](GO_MODULE_SUPPLY_FOR_SELF_BUILD_SB0B_2026-11.md) | セルフビルドで外部Go Moduleを入力として認める条件（供給manifest・`h1:`照合・`go mod verify`・`corrupt-supply`分類・成果物digestを供給同一性の根拠にしない負例）の設計候補（[#2831](https://github.com/hat47x/tei-platform/issues/2831) SB-0b、未採用） |
| [`EVERYTHING_DATA_GO_LANGUAGE_REFERENCE_BRIDGE_2026-11.md`](EVERYTHING_DATA_GO_LANGUAGE_REFERENCE_BRIDGE_2026-11.md) | Everything is Dataの複数表層を既存Go Language Plugin Referenceに接続する限定試験設計（#2619/#2620/#988、Draft #2639。新Core/正式意味受理・実Product/Hostは未実証） |
| [`QUERY_QX31_DYNAMIC_PATH_AND_NEGATIVE_DEPENDENCY_2026-11.md`](QUERY_QX31_DYNAMIC_PATH_AND_NEGATIVE_DEPENDENCY_2026-11.md) | QX-31：SQLのRelation path再束縛、相関NOT EXISTSの0件・否定依存、Read Cohortと現在Claimの分離をSQLiteで反証する補助設計（[#2387](https://github.com/hat47x/tei-platform/issues/2387)、#2582、未採用） |
| [`QUERY_STRUCTURAL_MODEL_AND_FIXTURE_WORKBENCH_2026-10.md`](QUERY_STRUCTURAL_MODEL_AND_FIXTURE_WORKBENCH_2026-10.md) | Query構造Explainのread-only投影と、QX-01〜32のSQL/共通Data Operator/Function Context/Provider・Target同義性、証拠・開示・完全性の境界を分ける継続検証計画（[#2387](https://github.com/hat47x/tei-platform/issues/2387)、Draft #2388、未採用） |
| [`QUERY_QX33_ANALYZER_INVOCATION_BINDING_AND_VERTICAL_HANDOFF_2026-11.md`](QUERY_QX33_ANALYZER_INVOCATION_BINDING_AND_VERTICAL_HANDOFF_2026-11.md) | QX-33：SQL Analyzerの実呼出し・入力byte帰属とQuery→Context縦断の受渡し（2026-11-03） |
| [`QUERY_QX33_V0_V1_WORKER_READINESS_AND_ACCEPTANCE_2026-11.md`](QUERY_QX33_V0_V1_WORKER_READINESS_AND_ACCEPTANCE_2026-11.md) | QX-33 V0/V1：実SQL解析Producerの所在・入力帰属・Go DerivedIR縦断受入票 |
| [`CROSSLANE_REAL_CLI_OPERATION_ARTIFACT_2026-11.md`](CROSSLANE_REAL_CLI_OPERATION_ARTIFACT_2026-11.md) | Everything is Data：実TEI CLIでのOperation→Artifact受渡しを同一版で検証する |
| [`FUNCTION_MAPPING_SQLITE_READ_WITNESS_2026-11.md`](FUNCTION_MAPPING_SQLITE_READ_WITNESS_2026-11.md) | Function Data MappingとProvider側Read Witnessの接合検証（2026-11） |
| [`QUERY_QX14_INPUT_ORIGIN_EVIDENCE_2026-11.md`](QUERY_QX14_INPUT_ORIGIN_EVIDENCE_2026-11.md) | QX-14追補：SQL解析の「入力帰属」と演算・Data Contextへ渡せる証拠 |
| [`GENERIC_STUDIO_OPEN_WORLD_PROJECTION_CONFORMANCE_2026-11.md`](GENERIC_STUDIO_OPEN_WORLD_PROJECTION_CONFORMANCE_2026-11.md) | TEI Studio標準UIの開放的拡張性：標準データ構造／意味Plugin／汎用Projectionの適合計画（2026-11-02） |
| [`EXPLICIT_DATA_FOOTPRINT_VS_PROVIDER_READ_WITNESS_2026-11.md`](EXPLICIT_DATA_FOOTPRINT_VS_PROVIDER_READ_WITNESS_2026-11.md) | Function Read FootprintとProvider実アクセスの差を観測する（2026-11-02） |
| [`EVERYTHING_DATA_SYNTAX_NORMAL_FORM_EQUIVALENCE_2026-11.md`](EVERYTHING_DATA_SYNTAX_NORMAL_FORM_EQUIVALENCE_2026-11.md) | Everything is Data：表層構文からプレーンな標準データへ収束する条件の限定Reference（2026-11-02） |
| [`EVERYTHING_DATA_INTERPRETATION_AND_SOURCE_BINDING_2026-11.md`](EVERYTHING_DATA_INTERPRETATION_AND_SOURCE_BINDING_2026-11.md) | Everything is Data：引用データ・意味Role適用・参照束縛・Source編集の境界（2026-11-02） |
| [`SCRIPT_FIRST_GENERIC_STUDIO_PROJECTION_REFERENCE_2026-11.md`](SCRIPT_FIRST_GENERIC_STUDIO_PROJECTION_REFERENCE_2026-11.md) | Script-first + 標準データ構造からの汎用Studio投影：Headless受入案（2026-11-02） |
| [`SEMANTIC_CONTEXT_ACTION_AFFORDANCE_2026-11.md`](SEMANTIC_CONTEXT_ACTION_AFFORDANCE_2026-11.md) | Semantic Contextに基づく汎用Action発見・UI Affordance・実Request接合（2026-11-02） |
| [`SOURCE_REVISION_CORRESPONDENCE_AND_CONSUMER_IMPACT_2026-11.md`](SOURCE_REVISION_CORRESPONDENCE_AND_CONSUMER_IMPACT_2026-11.md) | Source改版追跡とConsumer別の再適用・再生成（設計候補） |
| [`FUNCTION_PATTERN_ASSUME_GUARANTEE_COMPOSITION_2026-11.md`](FUNCTION_PATTERN_ASSUME_GUARANTEE_COMPOSITION_2026-11.md) | Function Patternの前提・保証と合成可能性：異質Domainの反例検証（2026-11） |
| [`COMPOSITE_FUNCTION_VERSIONED_EVOLUTION_2026-11.md`](COMPOSITE_FUNCTION_VERSIONED_EVOLUTION_2026-11.md) | Composite Function の改版・状態移行・実行世代の交差検証（2026-11） |
| [`FUNCTION_CONTEXT_EDIT_SESSION_SAVE_BOUNDARY_2026-11.md`](FUNCTION_CONTEXT_EDIT_SESSION_SAVE_BOUNDARY_2026-11.md) | 複数Data Contextの編集セッションと保存境界：機能合成の横断設計（2026-11） |
| [`MEASURE_GRAIN_AGGREGATION_CONFORMANCE_2026-11.md`](MEASURE_GRAIN_AGGREGATION_CONFORMANCE_2026-11.md) | 測定値の集計軸・粒度・時間・再集計適合：Function Data Contextの横断圧力試験 |
| [`PLUGIN_REGISTRY_PUBLICATION_VERIFICATION_DESIGN_2026-11.md`](PLUGIN_REGISTRY_PUBLICATION_VERIFICATION_DESIGN_2026-11.md) | 分散型Plugin公開・登録・検証プロトコル（設計候補、2026-11-02） |
| [`FUNCTION_DATA_CONTEXT_PATTERN_PRESSURE_2026-11.md`](FUNCTION_DATA_CONTEXT_PATTERN_PRESSURE_2026-11.md) | Function Data Contextと機能パターンの横断設計・圧力試験（2026-11） |
| [`JAVA_LIBRARY_PORTABLE_CONSUMER_AND_STORE_GATES_2026-10.md`](JAVA_LIBRARY_PORTABLE_CONSUMER_AND_STORE_GATES_2026-10.md) | Java Libraryの外部Consumer・Artifact Store受入計画（2026-10-30） |
| [`ORGANIZATION_RELATION_GOVERNANCE_MODEL_2026-10.md`](ORGANIZATION_RELATION_GOVERNANCE_MODEL_2026-10.md) | 組織関係・時点・統制の標準意味モデル：横断設計と最小検証計画。**§1〜18（概念の基盤）を載せる入口**で、§19以降は日付の区切りごとに下の3ファイルへ分かれている（パスは変えていない） |
| [`ORGANIZATION_RELATION_GOVERNANCE_MODEL_APPLICATIONS_2026-10.md`](ORGANIZATION_RELATION_GOVERNANCE_MODEL_APPLICATIONS_2026-10.md) | 上の続き（§19〜54、2026-10-30〜11-03）。組織ドメインの直交概念、P0検証、Data Facet・可視化・承継への適用 |
| [`ORGANIZATION_RELATION_GOVERNANCE_MODEL_TENANCY_2026-11.md`](ORGANIZATION_RELATION_GOVERNANCE_MODEL_TENANCY_2026-11.md) | 上の続き（§55〜70、2026-11-03〜11-06）。What-if世界、E2実Read、テナント接続、商用製品との差分 |
| [`ORGANIZATION_RELATION_GOVERNANCE_MODEL_CUTOVER_2026-11.md`](ORGANIZATION_RELATION_GOVERNANCE_MODEL_CUTOVER_2026-11.md) | 上の続き（§71以降、2026-11-06〜11-11）。実効Scope Binding、配備切替、実効責務Cutover、Admission |
| [`ORGANIZATION_STAGED_MODELING_PLAN_2026-11.md`](ORGANIZATION_STAGED_MODELING_PLAN_2026-11.md) | 高度組織モデリングの段階計画：5段階の基本設計（Identity・Relation・Cardinality・Time・Validation・Query・表示形式）と作業単位WU-01〜14（[#2386](https://github.com/hat47x/tei-platform/issues/2386)、設計・未受理） |
| [`ORGANIZATION_C1_TEMPORAL_DECISION_CONFORMANCE_2026-11.md`](ORGANIZATION_C1_TEMPORAL_DECISION_CONFORMANCE_2026-11.md) | 組織C1の人物・所属関係、二時点履歴、Case責任、実Provider読取とConsumer受領を、既存r7と担当Ownerに結び付ける横断受入補遺（#2386/#4490/#4501、意味受理・実DB完了前） |
| [`ORGANIZATION_C1_TEMPORAL_DECISION_CONFORMANCE_LATER_2026-11.md`](ORGANIZATION_C1_TEMPORAL_DECISION_CONFORMANCE_LATER_2026-11.md) | [組織C1 横断受入補遺](ORGANIZATION_C1_TEMPORAL_DECISION_CONFORMANCE_2026-11.md) の続き。**§28以降（2026-11-15 以降の設計判断）**を載せる |
| [`ORGANIZATION_C1_CLAIM_SUFFICIENCY_DELIVERY_2026-11.md`](ORGANIZATION_C1_CLAIM_SUFFICIENCY_DELIVERY_2026-11.md) | 組織C1の観測の十分性と業務判断・Consumerの受入条件。段階的な実装順、反例、完了条件を整理する（新しい業務意味の受理ではない） |
| [`DSL_NEUTRAL_UNICODE_AUTHORING_AND_SAFE_AI_2026-11.md`](DSL_NEUTRAL_UNICODE_AUTHORING_AND_SAFE_AI_2026-11.md) | TEI DSL：グローバル共通構文・Unicode表層名・Studio表示・AI入力安全性の統合計画（2026-11-03） |
| [`ETL_ELT_MFT_CROSSBOUNDARY_CONTRACT_PRESSURE_2026-11.md`](ETL_ELT_MFT_CROSSBOUNDARY_CONTRACT_PRESSURE_2026-11.md) | ETL/ELT・MFT/ファイルリレー横断契約の圧力試験（設計候補・2026-11-04） |
| [`PLUGIN_REALIZATION_AND_OPTIMIZATION_REQUIREMENTS_2026-11.md`](PLUGIN_REALIZATION_AND_OPTIMIZATION_REQUIREMENTS_2026-11.md) | Plugin機能の実現・安全な最適化に必要な契約（2026-11-06、設計/要件候補） |
| [`SCRIPT_INVOCATION_FAILURE_AND_RECOVERY_DESIGN_2026-11.md`](SCRIPT_INVOCATION_FAILURE_AND_RECOVERY_DESIGN_2026-11.md) | Script起動の失敗状態・再実行・回復設計（2026-11） |
| [`SEMANTIC_TRAIT_CLAIMS_AND_CONFORMANCE_2026-11.md`](SEMANTIC_TRAIT_CLAIMS_AND_CONFORMANCE_2026-11.md) | 意味的特性の宣言・観測・適合：閉値域／MECE／属性同一性の横断設計（2026-11） |
| [`TEI_MD_UNIFIED_AUTHORING_MIGRATION_2026-11.md`](TEI_MD_UNIFIED_AUTHORING_MIGRATION_2026-11.md) | TEI Authoring Source を .tei.md へ統一する段階移行計画 |
| [`TEI_MD_DOMAIN_DIAGRAM_TO_BUILD_LOWERING_2026-11.md`](TEI_MD_DOMAIN_DIAGRAM_TO_BUILD_LOWERING_2026-11.md) | *.tei.md ドメイン知識の図表表現からコード生成・ビルドへ到る縦断設計（設計候補、2026-11-11） |
| [`TEI_MD_DOMAIN_DIAGRAM_TO_BUILD_IMPLEMENTATION_GUIDE_2026-11.md`](TEI_MD_DOMAIN_DIAGRAM_TO_BUILD_IMPLEMENTATION_GUIDE_2026-11.md) | *.tei.md ドメイン図表→Build 実装導線（P0-A成立後、P1-B〜P3-Dの受入・依存Owner・再利用Fixture） |
| [`TEI_SHO_OKF_DOMAIN_LINT_DOCUMENT_UNIT_2026-11.md`](TEI_SHO_OKF_DOMAIN_LINT_DOCUMENT_UNIT_2026-11.md) | TEI/SHOのOKF知識バンドルとドメインLint：段階導入の検証計画 |
| [`TEI_OKF_K2_PROVIDER_TWO_CONSUMER_ADMISSION_2026-11.md`](TEI_OKF_K2_PROVIDER_TWO_CONSUMER_ADMISSION_2026-11.md) | OKF K2実Provider二Consumerの選択・実呼出し・独立検証と横断証拠境界 |
| [`TEI_SHO_DOCUMENT_DRAFT_INTEGRATION_2026-11.md`](TEI_SHO_DOCUMENT_DRAFT_INTEGRATION_2026-11.md) | TEI受理済みモデルの一要素と一関係を、SourceとRevisionを保持した説明文書DraftとしてSHOへ渡し、編集・保存・再開・モデル改版時の再確認までを行う最小統合機構（[SHO #19](https://github.com/hat47x/sho-composer/issues/19)・[SHO #4](https://github.com/hat47x/sho-composer/issues/4)・[SHO #6](https://github.com/hat47x/sho-composer/issues/6)、[#3394](https://github.com/hat47x/tei-platform/issues/3394)のSHO文書段、実装済みの最小基線） |
| [`TEI_SHO_DOCUMENT_DRAFT_NEXT_STAGES_2026-11.md`](TEI_SHO_DOCUMENT_DRAFT_NEXT_STAGES_2026-11.md) | 上の契約を段階2〜5（CRUD表・三要素分析図・仕様書・固定納品版）へ伸ばす実行計画と、相互CI・Studio実組込み・逆方向禁止・`*.tei.md`取込みの横断課題、Owner判断事項の一覧（実装前設計） |
| [`TEI_STUDIO_SHO_EMBEDDING_FORM_2026-11.md`](TEI_STUDIO_SHO_EMBEDDING_FORM_2026-11.md) | TEI Studio から SHO 文書編集部品を利用する形態の実測と決定（子プロセス起動を維持）・失敗分類6種・未測定（配布・Linux/macOS）（代行決定済み） |
| [`DOCUMENT_DRAFT_CITATION_AND_OCCURRENCE_ID_2026-11.md`](DOCUMENT_DRAFT_CITATION_AND_OCCURRENCE_ID_2026-11.md) | Draft 引用の解決（`recorded-not-resolved` のまま）と Occurrence ID の永続性（snapshot-local のまま）の代行決定と根拠・撤回条件 |
| [`TEI_MD_READ_SIDE_DESIGN_2026-11.md`](TEI_MD_READ_SIDE_DESIGN_2026-11.md) | SHO 保存物（`*.tei.md`）の TEI 側読み取り設計。読み取り側が答えるべき4つ（R-01〜04）・Parser完了後も変えない境界・Parser 入出力契約。実装は Parser（#3346）完了後（設計のみ） |
| [`TEI_MD_RULE_READER_AND_CORE_STRUCTURE_DECISION_2026-11.md`](TEI_MD_RULE_READER_AND_CORE_STRUCTURE_DECISION_2026-11.md) | `*.tei.md`の`rule`を製品Loadで読む経路の設計判断。言語の選択、読む領域、位置の得方、既存Validationへの変換と、その代替案・見直す条件。Role・型・Operator・Contractの区別、ほかの分野で足りない能力、反証の結果、引継ぎ（提案。実装はmain統合済み） |
| [`RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md`](RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md) | 規則を「宣言したOperator一つを名前付きの入力へ当てたもの」と定め、規則の種別を増やす進め方を終える判断。Operatorの署名、評価の入口の一本化、全件かどうかの束縛への宣言、暦日、例の表、式の入れ子・組織・移行候補の方針と、受入れ条件（決定。実装は未着手） |
| [`AI_GENERATOR_AUTHORING_STANDARD_2026-11.md`](AI_GENERATOR_AUTHORING_STANDARD_2026-11.md) | 生成AIがコードジェネレータを作るときの標準方式の設計案（未採用）。Transform Source・外部Generator・Generator Definitionの3方式の比較、共通の最小契約、停止条件、決定性と生成AI過程の分離、メタ生成の境界、検証手順。最小実証は[`tools/reference-generator-selection/`](../../tools/reference-generator-selection/README.md)の`validation`契約（[#4553](https://github.com/hat47x/tei-platform/issues/4553)） |

## 関連する参照事例と評価

`DESIGN_SYNTHESIS_CROSS_VIEW_PROOF_DESIGN.md`の評価順序は、後続の読み取り専用の検証結果に合わせ、R1～R6へ反映済みです。当初、変更や古い状態の再評価として扱う予定だった論点は、R3～R5を先に個別に評価したうえで、R6のスナップショットの失効として扱います。

R3の初期構想にある`proposal_origin`は、現在の本番用フィールドの候補ではありません。R5と、異なる種類の候補が混在する場合の精緻化を優先し、候補が表す意味と、発見経路・出所の記録を別の観点で扱います。

## 設計案の統合で判定段階C前に立ち止まる地点

設計案の統合とローカル認知を扱う作業領域Dでは、判定段階Cより前に安全に進められる読み取り専用の設計評価として、R1～R6、S1・S2の候補群の検証、異なる種類の候補が混在する場合の文脈の精緻化、提供実装の実現可能性と結果の分類に関する検証、S1～S5の受理に関する素案までを実施しました。

ここまでの評価で確認した現行の境界は、次のとおりです。

```text
candidate discovery
  -> exact / Pattern / associative provenanceを分離

candidate qualification
  -> current accepted authorityへ戻る

cross-view proof
  -> supported / contradiction / unresolvedを分離

candidate contraction
  -> exact scopeのcontradictionだけを決定論的に除外
  -> unresolvedは残余dimensionとして保持
  -> frontierを必ず1 candidateへ縮約しない
  -> survived != supported
  -> supported existing candidate != preferred / winner / accepted candidate

provider feasibility
  -> semantic candidate != realization / binding variant
  -> missing provider Evidenceはsemantic contradictionにしない
  -> provider-specific incompatibilityはmatching realization variantへ閉じる
  -> hard Target / Provider requirement時だけcomposite candidate eliminationへ拡張する
  -> provider limitationからBusiness / Canonical meaningを逆authorしない
  -> same error surfaceをsame resultへ畳まず、reason / owner / scopeへ戻す
  -> missing Evidence / operational recoveryはunresolvedとして保持する
  -> observed incompatibility / structural unsupportedだけをexact realization claimへ縮約する

context packet
  -> candidate subject != discovery trace != candidate-local proof / qualification
  -> R3初期の単一proposal_originへ戻さない
  -> supported existing + unresolved proposalをflattenせずS3 / human reviewへ渡す

proof freshness
  -> required accepted authorityのsemantic fingerprintへ束縛
  -> stale contradictionをcandidate eliminationへ使わない

LLM boundary
  -> bounded residualをProposalとして扱う
  -> minimum semantic deltaはS2 proofではなくS3 / human comparisonで扱う
  -> Acceptance / authorityを所有しない
```

判定段階Cより前には、これらの結果だけを根拠として、次の項目を本番向けの契約として固定しません。

- 正本に新設する要素の種類としての`DesignCandidate`
- 本番用の`DesignContextPacket`スキーマ
- 候補の出所を表す排他的な列挙値
- 証明の有効期間や結果を保存する列挙値
- 永続化する`AcceptanceSnapshot`や証明の評価時点の記録
- 本番用の構成パターンの記憶スキーマ
- ローカル・外部の言語モデルを提供する仕組みの契約
- ベクトルデータベース、グラフデータベース、汎用の制約解決機構
- 共通の受理境界での自動的な受理
- 意味の差分を永続化するモデル
- フィードバックの出来事を分類する体系
- 本番用の`ProviderFeasibility`列挙値や候補の階層
- 提供実装のエラーと結果の分類体系を本番向けに固定すること

新しい読み取り専用の検証を追加するのは、R1～R6、S1・S2の候補群の検証、混在する候補の文脈の精緻化、提供実装の実現可能性と結果分類の検証だけでは説明できない問題が、現在の参照事例で見つかった場合に限ります。対象となるのは、具体的な情報の欠落、権限上の矛盾、出所・情報の鮮度・対象範囲・担当への振分けに関する不足です。将来必要になりそうだという理由だけで、抽象化や試験専用の構造を増やしません。

### 判定段階Cの後に引き継ぐ条件

判定段階Cの後に`ISSUE-000047`と`ISSUE-000051`を再開するときは、R5・R6で確認済みの境界を、別のスキーマや認知処理の層として設計し直しません。

`ISSUE-000047`には、次の確認済みの条件を引き継ぎます。

- 意味上の候補と、候補を発見する方式・発見経路の記録を分ける
- 同じ候補を正確な照合、構成パターン、連想処理などの複数の経路で発見しても、候補を複製せず、複数の発見経路を記録できる
- 参照パターンの出所、連想検索の表現を構築した入力の出所と対象範囲内での鮮度、現在のM1の適格性確認をそれぞれ区別する
- 検索の評価点、類似度、過去の利用回数を、適用可能性・検証根拠・受理の判断へ直接変換しない
- 正確に一致する既存資産も、存在するだけで適用可能とは判断しない。現在の識別子、依存関係、対象範囲、必要な受理済みの権限・検証根拠に戻って適格性を確認する

`ISSUE-000051`には、次の確認済みの条件を引き継ぎます。

- 派生した認知用の表現はM2の再生成可能な資源であり、M1で意味を決定する権限ではない
- 候補を検索する方式を変えても、意味上の候補の識別子や受理済みの意味を変えない
- 派生索引を構築した入力の出所・鮮度・失効の判定と、M1で受理済みの権限・証明の鮮度を混同しない
- 派生した表現が最新でも、現在の適用可能性や複数視点の証明は、必要な受理済みの権限と検証根拠に戻って独立に確認する
- R6における証明の鮮度は、証明が依存する受理済みの権限の照合値に関する問題であり、認知用索引のためにリポジトリ全体で共有する改訂番号を導入する根拠にはしない
- 索引を削除したり検索方式を変更したりしても、意味の正本全体が変わらないことを維持する

したがって、再開時には次の仕組みを改めて導入するところから始めません。

```text
candidate.origin = exact | pattern | associative
という排他的origin enum

retrieval score -> confidence / evidence strength
というauthority変換

repository全体のglobal revision counter

cognitive index / pattern memoryを
accepted semantic sourceとする構造
```

実際の判定段階Cの参照事例で、これらの境界による情報の欠落が観測された場合に限って再検討します。判定段階Cの後は、境界を設計し直すのではなく、まず実際のS1の候補群に`ISSUE-000047`の現行の適格性確認を適用します。必要性が確認された場合に限り、`ISSUE-000051`で検索方式を比較します。

### 再開条件

通常は製品の判定段階Cの後に再開します。少なくとも次の条件が実際に成立してから、S1～S5の参照事例を用いた検証に進みます。

```text
Gate B Ready
  -> Handover Baseline B / baseline revision R
  -> First Web Target build T1
  -> Gate C Evidence
```

```text
S1 realistic intent / candidate frontier
  -> S2 incremental cross-view contraction
  -> actual information-lossを見てbounded packetを調整
  -> S3 local LLM / minimum semantic delta
  -> Shared Acceptanceで小さいsemantic changeを1件Accept
  -> S4 implementation / test derivation
  -> S5 one observable feedbackをmeaning ownerへroute
  -> closed loopを1周
```

この一連の改善循環を実際に検証した根拠が得られるまでは、R1～R6の試験専用の構造や、S1・S2の候補群、混在する候補の精緻化、提供実装の実現可能性に関する概念上の構造を、本番用のスキーマには採用しません。

## まだ設計文書を置いていない領域

ここには、実装、ADR、準拠性の検証資料は存在するものの、機能単位の設計本文はまだ置いていない領域を示します。設計本文は必要になった時点で追加し、それまでは対応するADRと準拠性の検証資料を正本とします。

| 領域 | 現在の正本 |
| --- | --- |
| 情報源から正本の意味への追跡と入力元索引 | [ADR-0004](../adr/0004-source-to-canonical-traceability.md)、[`docs/conformance/source-traceability-m0.23.md`](../../docs/conformance/source-traceability-m0.23.md) |
| データベースの物理スキーマに関する期待状態・実際の状態・差分・未解決事項、高度な索引、移行用の生成処理 | ADR-0008〜ADR-0015、`docs/conformance/`のm0.26〜m0.35 |
| プラグインとプロセスの実行基盤、権限、資源の仲介、古い実行担当の排除・担当の交代 | [ADR-0005](../adr/0005-supervisor-and-runtime-fencing-authority.md)、[ADR-0006](../adr/0006-process-command-and-argv.md)、`docs/conformance/`のm0.22.1 / m0.24 / m0.25 |
| 実行先と表示・操作の境界 | 判定段階Cより前のため未確定。[Gate C Evidence契約](../gate/GATE_C_EVIDENCE_CONTRACT.md)とISSUE-000026 |
| [`AI_FIRST_REQUIREMENT_PRESSURE_AND_HEADLESS_VERIFICATION_2026-11.md`](AI_FIRST_REQUIREMENT_PRESSURE_AND_HEADLESS_VERIFICATION_2026-11.md) | （追記） |
| [`COMPOSED_REPRESENTATION_MAPPING_QUALIFICATION_2026-11.md`](COMPOSED_REPRESENTATION_MAPPING_QUALIFICATION_2026-11.md) | （追記） |
| [`FOUNDATIONAL_DATA_CONCEPT_SPACE_2026-11.md`](FOUNDATIONAL_DATA_CONCEPT_SPACE_2026-11.md) | （追記） |
| [`REPRESENTATION_CROSSVIEW_COORDINATION_2026-11.md`](REPRESENTATION_CROSSVIEW_COORDINATION_2026-11.md) | （追記） |
| [`SCRIPT_MACRO_AUTHORITY_AND_EFFECT_TARGET_BINDING_2026-11.md`](SCRIPT_MACRO_AUTHORITY_AND_EFFECT_TARGET_BINDING_2026-11.md) | （追記） |
| [`STANDARD_TYPE_STORAGE_CORRESPONDENCE_2026-12.md`](STANDARD_TYPE_STORAGE_CORRESPONDENCE_2026-12.md) | 標準データ型と保存の型（persistence storage）の対応を、閉じた語彙（exact・declared-convention・lossy・unrepresented）で述べ、validate の判定を別の列に置く。意味を運ばない型には提案しない `tei type-storage`（読み取り専用）が提案と問いを返す（実装済み・試験だけ） |
| [`SELF_BUILD_REENTRY_CONTRACT_SB0C_2026-11.md`](SELF_BUILD_REENTRY_CONTRACT_SB0C_2026-11.md) | （追記） |
| [`STANDARD_REPRESENTATION_TOPOLOGY_AND_MEDIA_AXES_2026-11.md`](STANDARD_REPRESENTATION_TOPOLOGY_AND_MEDIA_AXES_2026-11.md) | （追記） |
| [`STANDARD_GRAPH_OPERATIONS_AND_VIEW_SEPARATION_2026-12.md`](STANDARD_GRAPH_OPERATIONS_AND_VIEW_SEPARATION_2026-12.md) | 標準グラフ（`tei.modelref.v0`）の近傍・到達閉包・単純経路・次数・誘導部分グラフ・和結合と、意味投影／配置を分けた図への射影（隠れた欠落を Loss として明示）。Go 参照実装と単体試験のみで、CLI・Studio・製品図法の採用は未実施。 |
| [`NODE_EDIT_SESSION_LAYOUT_AND_PROPOSAL_SEPARATION_2026-12.md`](NODE_EDIT_SESSION_LAYOUT_AND_PROPOSAL_SEPARATION_2026-12.md) | ノードベース編集を配置の編集と意味の提案に型で分け、配置は受理を要さず意味の変更は提案に留めて sourceWrites を空にする編集セッション（stale 判定・原子的適用・配置のみの Undo）。Go 参照実装と単体試験のみで、画面・Source 書込み・受理接続は未実施。 |
| [`GRAPH_CLI_READ_ONLY_SURFACE_2026-12.md`](GRAPH_CLI_READ_ONLY_SURFACE_2026-12.md) | `tei graph` として、図法への投影と任意の配置を読み取り専用のCLI面に出す。図法ごとの Loss を返し、未知の図法は読み込み前の引数エラーにする。実参照Workspaceでの実測つき、Studio・書込み・受理は未接続。 |
| [`HASH_DERIVED_ID_SCHEME_DESIGN_2026-11.md`](HASH_DERIVED_ID_SCHEME_DESIGN_2026-11.md) | （追記） |

判定段階の前に確定していない領域について、先回りして設計文書は作りません。

## 直近の構成議論

- [TEI構成議論の整理と次の設計判断（2026-10-24）](TEI_CONFIGURATION_DISCUSSION_SYNTHESIS_2026-10-24.md)：独自Host非必須、TEI内での業務シミュレーション、DSL・プラグインの交差的利用、同じ版からのコード・設計書出力を既存Issueへ対応付ける検討メモ。採用・実装完了の宣言ではありません。
- [定義形式の版と変換の境界（2026-11）](FORMAT_VERSION_CONVERSION_2026-11.md)：`.tei`と作業領域manifestの形式版、中心表現経由の変換、プラグインが実行する変換境界、三状態属性の文法提案と残作業（#1920）。
- [実行先の現状調査](HOST_TARGET_SURVEY_2026-11.md)（Web・デスクトップ・サービス・Wasmの現在地。モバイル・組み込みは未着手）
- [制約環境向けコード生成（C99）の適用方式](CONSTRAINED_TARGET_CODE_GENERATION_2026-12.md)（同じ受理済み規則から、組込み・RTOS・ROS 2・Arduino向けのC99を出す。実機は未実施）
- [権限の現状調査](PERMISSION_ENFORCEMENT_SURVEY_2026-11.md)（宣言の検証はあるが、実行時の強制は無い）
- [アクセス経路の棚卸し](ACCESS_PATH_INVENTORY_2026-11.md)（実行の中核が直接触るファイル操作は1件。実際のアクセスはアダプタ側）
- [権限の強制の適用計画](PERMISSION_ADOPTION_PLAN_2026-11.md)（要求＝能力、付与＝環境。実行時に再確認して記録する）
- [動的な出力パスと宣言スコープ](DYNAMIC_PATH_GRANT_DESIGN_2026-11.md)（環境の付与は静的、実行時のパスは動的。両者の不一致と選択肢）

## 機能設計文書

ここには、複数のIssueにまたがる機能について、意味モデル、記述方法、検証、実行時の境界をまとめた設計文書を置きます。採用前の案も、対象となるIssueと文書の状態を冒頭に明記して管理します。

- 作業内容と完了条件：GitHubのIssue
- 方針を採用した理由：[`../adr/`](../adr/README.md)
- 作業の順序と必要な検証根拠：[`../README.md`](../README.md)
- 現行実装の構成と技術的な境界：[`../../docs/architecture.md`](../../docs/architecture.md)
- 実装と検証根拠の現状：[`../../docs/status.md`](../../docs/status.md)
- 画面の試作例：[`mockups/`](mockups/README.md)

設計文書はIssueやADRの代わりにはなりません。作業の進行状況はIssue、採用した設計判断はADRを正本とします。ここには、それらの記録だけでは一つにまとまらない、機能単位の設計本文を置きます。小さな機能については新たな文書を作らず、Issue本文に記します。

`docs/`とは役割を分けます。`docs/`では実装済みの構成と利用方法を説明し、ここでは採用前の案や変更に必要な機能設計を扱います。実装状況が変わった場合は、この設計文書を現行構成の説明に流用せず、`docs/architecture.md`を更新します。
- [設計書から実行結果までをつなぐ製品設計](PRODUCT_COMPLETION_DESIGN.md)

- [成果物の入力契約（設計記録）](ARTIFACT_INPUT_CONTRACT_2026-11.md)
- [SQLite introspection の制限と未対応事項](SQLITE_INTROSPECTION_LIMITATIONS_2026-11.md)
- [共通の例外・失敗モデル（2026-11）](UNIFIED_FAILURE_MODEL_2026-11.md)
- [2waySQL-like記述との整合性](WAY_SQL_ALIGNMENT_2026-11.md)
- [DriverシナリオのMarkdown記述（設計候補）](DRIVER_SCENARIO_MARKDOWN_AUTHORING_2026-11.md)
- [組織データ保護の境界（2026-11）](ORGANIZATION_DATA_PROTECTION_BOUNDARY_2026-11.md)

- [Studio・CLI・WebのBackend起動、Plugin構成、配布・更新](STUDIO_CLI_BACKEND_PROCESS_DISTRIBUTION_UPDATE_2026-11.md)：現行P0基線と子Backendの将来候補を分け、既存Application API・Plugin管理・配布更新へ接続する設計案。
- [Studio・CLI Backendの起動・互換性・更新復旧とRelease Closure](STUDIO_BACKEND_LAUNCH_COMPATIBILITY_RECOVERY_CONTRACT_2026-11.md)：Bootstrapの最小責務、子Backendの比較、Wails UpdaterとD2／D3配布、Plugin Lock・設定Schema・実Imageの閉包検証、Mobile実験、独立Expected BRC-01〜09を扱う設計案。
- [RDB・SQL・NoSQLの横断適合と製品実証計画](DATA_PROVIDER_CROSS_DB_CONFORMANCE_2026-11.md)：業務データモデルとFunction Data Contextを中心に、RDB・Document・Key/Index・Graph・ファイル／APIの取得・導出・更新を一貫して扱う設計統合。通常の業務DSLにDB製品・SQL方言・Go構文を露出せず、Native SQL等の原文・出典・方言・Bindingは保持する。
- [図表から実装へ：解釈実行・コード生成・委譲・フック拡張の選択設計](DIAGRAM_TO_REALIZATION_STRATEGY_AND_HOOKS_2026-11.md)：`*.tei.md`の図表と定義から、汎用Functionによる解釈実行・Targetコード生成・Provider委譲・その組合せを選ぶ。生成物は原則ノータッチとし、既存Applicationへは契約で定めた接続点を通して取り込む。
| [`BROWSE_PATTERN_DATABASE_READ_GAP_2026-12.md`](BROWSE_PATTERN_DATABASE_READ_GAP_2026-12.md) | `browse` Pattern を実PostgreSQLから読む経路が製品CLIに無いことの記録（実装前設計）。`tei view -environment` が `header-detail` を前提に拒否する二箇所、Driver 層と参照Consumer には経路があること、Environment の binding に browse 用の型が無いこと、拒否文言を試験で固定していないことを扱う（[#2586](https://github.com/hat47x/tei-platform/issues/2586)・[#1119](https://github.com/hat47x/tei-platform/issues/1119)） |
| [`ATTRIBUTE_OPERATION_CONTRACT_2026-12.md`](ATTRIBUTE_OPERATION_CONTRACT_2026-12.md) | 操作一件の各属性について、初期値・導出・必須・編集可否・選択範囲・検査・関連更新の7項目をWorldの宣言から一度だけ導出し、GUI・CLI・API・対話が同じ値を読む契約（`tei.operations.attribute-contract/v0`）。A15e-7の`value`を初期値提案として決め、導出・属性ごとの更新時ポリシーは宣言が無いため`not-declared`と理由で運び、その不在をモデル欄の列挙と構文の負例で固定（§8.2）。関連更新は操作レベルの`relatedUpdateEffects`として`EffectRule`を読む。**mainに統合済み（試験だけ、merge `a589b62329`）**で、設定投影との欄非流用・描画計画・理由コード・閉包試験まで適用済み。実DB・実画面での受領は未確認 |
- [ゲーム領域probeが実測した検証パターンの設計案](VALIDATION_PATTERN_CATALOG_FROM_GAME_PROBE_2026-12.md)：範囲・存在・列値・行集合の検査を既存のOperatorと例の表で表す設計案（#2510・#3475の判断材料）。表せない8点と、列挙の根拠を本番コードの定数に置く規約を含む。採用判断ではありません。
| [`GENERATED_SCREEN_EXECUTION_CONNECTION_2026-12-09.md`](GENERATED_SCREEN_EXECUTION_CONNECTION_2026-12-09.md) | 生成した保守画面のフォーム送信を実行経路（`/scenario/submit-bound` と同じ Runner）へ接続する設計起草。送信先は契約でなく配備が名指し（U13 の not-derived を維持）、U9・U11 の強制は経路の側で効く。受入条件5件を名指し、**実装は別の受入**（U8 残り） |
| [`ARTIFACT_PUBLICATION_RECONCILIATION_2026-12.md`](ARTIFACT_PUBLICATION_RECONCILIATION_2026-12.md) | 公開した設計成果物（manifest・ファイル）と、現在の宣言から導出した成果物を読み取り専用で比べ、差と再公開候補を返す。公開・Consumer・意味の受理は別資格（実装済み・合成と参照Workspaceで確認） |
| [`SOURCE_INDEX_CURRENTNESS_2026-12.md`](SOURCE_INDEX_CURRENTNESS_2026-12.md) | 記録した Source Index（`tei source-index` の封筒または `result`）と現在の管理対象 Source を、Workspace同一性→pathごとのbyte指紋の順で読み取り専用に比べ、追加・削除・内容移動と更新候補を返す。Consumerの読取り・再評価・意味の受理は別資格（実装済み・合成Workspaceで確認） |
| [`LIFECYCLE_STATUS_AGGREGATE_2026-12.md`](LIFECYCLE_STATUS_AGGREGATE_2026-12.md) | 設計情報・設定・プラグイン固定・公開artifact・配備環境の五領域の照合を、与えられた入力の範囲で一度に走らせ、領域ごとの状態・差分・候補件数・未検査領域を返す横断read（`tei lifecycle-status`）。`-fail-on-stale`は周期ジョブ用のopt-in。定期実行・保存・通知は作らない（実装済み・合成と参照Workspaceで確認） |
| [`GENERATOR_CONFORMANCE_KIT_2026-12.md`](GENERATOR_CONFORMANCE_KIT_2026-12.md) | 生成器の提供者が共通に使う適合試験（診断・出力・実行・決定性・整形・増分・隔離）のケース配置と検査意味。`conformance/<部品>/cases/` に期待値を置き、`go test` 入口で走らせる。**PASS は受理・適合ではない** |
| [`PROJECT_INDEX_AND_FEATURE_MODULES_2026-12.md`](PROJECT_INDEX_AND_FEATURE_MODULES_2026-12.md) | `index.tei.md`による設計資産のフィーチャ単位構成、物理階層と宣言parentによる意味的階層、所有と参照（宣言・観測）、単一`*.tei.md`から大規模作業領域への段階、初見者向け`startHere`、`tei project-index`の読み取り専用投影を定める。意味の受理・Build・実行の状態は扱わない（CLI・Load・parserの初版を実装し、合成Workspaceと`testdata/project-index`で確認） |

| [`AEL_TEI_SELF_DEVELOPMENT_ADOPTION_2026-12.md`](AEL_TEI_SELF_DEVELOPMENT_ADOPTION_2026-12.md) | TEI CLIへAELを実装し、宣言・構成単位・層・規約・制約・検証条件をTEI自身の健康確認とCIへ適用したときの設計判断と未確認範囲。`internal/`の下位分割、非Go資産、verifyの隔離、既定ビルド外は未実装・未確認であることを明記する（実装済み・CIで実行）。 |
| [`DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md`](DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md) | DSL Surfaceの受入境界と`tei dsl`掲載の判断材料（D1〜D7）。提案であり、採用・受理・掲載・`.dsl`製品入力化は決めない。各節に現状・選択肢・判断に必要な問い・決めない場合の帰結を持つ |
| [`DSL_SURFACE_CONTINUATION_GOAL_2026-12-14.md`](DSL_SURFACE_CONTINUATION_GOAL_2026-12-14.md) | 本作業から継続する計画・仕様と他セッションとの隙間の実行台帳（7項目・受入条件・製品変化の検知・委任の実測） |
| [`DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md`](DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md) | Owner向け1ページ判断サマリ。D1〜D7の決めること・選択肢・選ぶと起きること・根拠の所在・NOW道1〜5との対応・再測定手順 |
| [`DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md`](DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md) | 判断後の受入条件下書き（追加試験名・期待の骨子・変更対象・置換/維持テスト・実行順序）。判断を先取りしない |
| [`DSL_SURFACE_POST_DECISION_PROCEDURE_2026-12-15.md`](DSL_SURFACE_POST_DECISION_PROCEDURE_2026-12-15.md) | 判断後の作業手順（ブランチ／PR分割・同一ファイルの並列禁止・AEL・PASS数一致・NOT RUNの区別） |
| [`DSL_SURFACE_REMAINING_WORK_2026-12-15.md`](DSL_SURFACE_REMAINING_WORK_2026-12-15.md) | 残作業の振り分け（本worktreeで可能A1〜A5／Owner判断B（D1〜D7・スカラScope）／環境前提C1〜C5）。完了の定義つき |
| [`DSL_SURFACE_VERIFICATION_RELIABILITY_2026-12-15.md`](DSL_SURFACE_VERIFICATION_RELIABILITY_2026-12-15.md) | 検証信頼性の一覧（守るもの・ガード・発火条件・実測日）。「検知するはず」ではなく合成入力で発火を固定する原則と、一覧の使い方 |
| [`DSL_SURFACE_OWNER_HANDOFF_CHECKLIST_2026-12-15.md`](DSL_SURFACE_OWNER_HANDOFF_CHECKLIST_2026-12-15.md) | Owner提示前の最終チェック10項目（最新main・AEL・reference全体/個別406 PASS・cmd必須/横断/負例・plan-check・数値一致・索引・クラスタリンク）と提示時のNOT RUN/UNVERIFIED一覧 |
| [`EXPLAIN_SURFACE_NORMAL_PATH_AND_MEASUREMENT_2026-12.md`](EXPLAIN_SURFACE_NORMAL_PATH_AND_MEASUREMENT_2026-12.md) | 説明面（`tei dsl -explain`、PR #8883）が製品の正規観測路 `tei source-index` と cross-process で同じ artifact・byte range・role を答えることを固定し、第二の意味正本でないことを証明する。同時に `semantic-operator` を正規観測路で解決できるようにし（#1130 と同じ 「宣言されたのに読めない」閉塞）、認知負担の測定手順（結果より先に指標を固定）を事前登録する。Notebook と DSL Surface の語彙共通化は lowering 対象が reference ではなく `internal/semantic` であることを理由に見送り、型 chain 解決の停止性・cycle 検出は全グラフ列挙（5^4=625件）で検証した。Lean 4 は本環境に無く未実施。 |
