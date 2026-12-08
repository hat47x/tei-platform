# モデル駆動パターンの保証境界（標準定義・Native SQL・手書きコードの三経路）

- 状態: **観測記録を含む設計候補（未採用）**。#1127 の三経路で「何を保証でき、何を保証できないか」を、実行した観測と未実行の仮説を分けて置く。
- 対応課題: [#1127](https://github.com/hat47x/tei-platform/issues/1127)
- 参照実装: [reference/model-driven-pattern](../../reference/model-driven-pattern/README.md)（`reference/model-driven-pattern/workspace` と `verification/`）
- 前提: [標準CRUDの導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)、[操作面の導出](OPERATION_SURFACE_DESIGN_2026-11.md)、[Command境界の安全設計](COMMAND_BOUNDARY_SAFETY_2026-11.md)、[データベース・コントラクト・クエリ v1](DATABASE_CONTRACT_QUERY_V1_DESIGN.md)
- この文書の役割: 三経路の**検収結果と未対応条件を、後続の実装判断が読める形で固定する**。実装の説明や使い方は参照実装のREADMEに置き、ここには保証の境界だけを書く。

## 1. 三経路を同じ契約で扱う、とは何を指すか

参照実装は、一つの操作を次の六つの要素で表す。経路が違っても、この六つが同じ意味を持つことを検収の条件にした。

| 要素 | 標準定義からの生成 | Native SQL | 手書きコード |
| --- | --- | --- | --- |
| 型付き入力 | 導出`inputs`（Persistence Mappingの列） | Query Contractの`input`（Semantic型） | 能力の`input`と、adapterが受ける型付きenvelope |
| 型付き出力 | 生成SELECTの行 | Query Contractの`result`（Semantic Data・cardinality） | 能力の`outcome`（payload Data） |
| 業務キー | `candidate-key`または物理主キー | Relation Storageの成分（未宣言なら被覆はpartial） | adapterが決めるOperationIDの資源 |
| 規則 | 導出`preconditions`と行ごとの判定 | 同じ（読みの結果に対して評価） | 権限検査と業務ルーチン内の条件 |
| 更新範囲 | 期待状態の比較（`concurrency: expected-state`） | 同じ（標準更新へ戻す） | ルーチンのCAS引数（`p_expected`） |
| 確定結果 | 業務結果（`created`/`duplicate`/`saved`/`conflict`） | 同じ | `committed`/`replayed`/`denied`/`conflict`/unknown を業務結果へ写す |

**この六要素が揃うことは、実行の可否や権限を保証しない。** 導出操作面は読み取り専用の投影であり、実行権限ではない（[操作面の設計](OPERATION_SURFACE_DESIGN_2026-11.md)15章）。

## 2. 検収結果（2026-11-29、実PostgreSQL 17.12・使い捨てDB `tei_mdp_e2e`）

環境: Windows、Go 1.26.11、PostgreSQL 17.12 を、リポジトリ外の一時クラスタ（`initdb -A trust`、専用ポート）で起動。DSNは環境変数のみで渡し、作業領域へ書いていない。**各試験はSKIPせずにPASSした。** SKIPは証拠に数えない。

| # | 経路 | 参照実装の試験 | 状態 | 何を観測したか |
| --- | --- | --- | --- | --- |
| 1 | 標準定義からの生成 | `TestStandardMasterMaintenance` | **PASS** | 導出`list`/`read`/`create`/`update`の存在、`update`の`concurrency=expected-state`、createの規則前提、生成SELECTの一覧が手書きSeedと一致、生成INSERTの行を別接続で再読取、重複キーが`duplicate`（実行エラーでない）、生成CASの`status`反映、消費済み期待状態が`conflict`で行を変えないこと |
| 2 | Native SQL | `TestRankingNativeSQLThenStandardUpdate` | **PASS** | 窓関数`RANK()`による**並び順**が手書き順序（102,103,101,104）と一致、`rank`は保存列に無いため結果は保存列だけを返し並び順だけをSQLが決める、別接続の手書きSQL再計算と一致、被覆は`partial`（理由付き）、その後の標準更新が保存され別接続で読める、同経路の期待状態`conflict` |
| 3 | 手書きコード | `TestHandwrittenNotifyWithIndependentRead` | **PASS** | 能力のbinding解決、`effectcommit.Runner`経由の通知行・外部効果代替行・確定記録の同時確定、別接続での再読取、同一OperationIDの再送が`not_sent`で行を増やさない、異内容同一IDが`conflict`、権限失効が業務拒否（effect無し）、`Lookup`が`replayed` |
| 3' | 手書きコード（応答喪失） | `TestHandwrittenNotifyCommitAnswerLossIsNotSuccess` | **PASS** | Commit成功後に回答を失わせると実行エラー（`COMMIT_UNCERTAIN`）であり業務成功へ丸まらない、独立再読取では効果と確定記録が実際に残る、同一OperationIDの`Lookup`が`replayed` |
| 4a | 明細同時変更の未検出（限界の観測） | `TestCollectionSaveHeaderOnlyGuardCannotSeeDetailOnlyChange` | **PASS（限界の観測）** | ヘッダ値を変えない2つの保存が両方`saved`を報告し、明細は後勝ちで片方だけが残る。ヘッダ期待状態が明細を被覆しないことの反例 |
| 4b | 規則の物理強制（限界の観測） | `TestRuleIsNotEnforcedWithoutPhysicalConstraint` | **PASS（限界の観測）** | 物理一意索引があると重複学生は`conflict`、索引を外すと同じ入力が`saved`で2行保存される。宣言だけでは規則が強制されないことの反例 |
| 4 | ヘッダ＋明細の一括保存（複数階層・手書き） | `TestCollectionSaveIsOneTransaction` | **PASS** | ヘッダ改名＋明細3行の保存、別接続でヘッダと明細3件を再読取、明細1行への差し替え、重複学生での規則違反が`conflict`で全ロールバック、古い期待値が`conflict`でヘッダ・明細いずれも不変、明細0行の保存が成功 |
| — | 製品CLI同一経路 | `tei view -environment`（手動実行） | **成功** | `coverage: partial`、`rows` 4件、`perRow`の規則`satisfied`、`-format html`も同じ契約から描画 |

補足: 既存の`internal/driver`の実PostgreSQL往復試験（`TestStandardCRUDUpdateAgainstIsolatedPostgres`）も同じ環境で**PASS**した。これは三経路の外にある既存証跡であり、今回の検収と混ぜない。

### 2.1 経路ごとに「標準定義がどこまで決めるか」

| 経路 | 標準定義が決める | 手書き・Native SQLが決める | 残る穴 |
| --- | --- | --- | --- |
| 標準 | 操作、入力属性、業務キー、規則の前提、CAS、SQL（mapping→dialect） | なし | 書換え可能属性の範囲、並行性の実測 |
| Native SQL | 読みの契約（input/result/cardinality）、binding、環境選択、その後の標準更新 | 文の本体（窓関数・順位） | 被覆（全件性）、方言 |
| 手書き | 型付き入力・結末語彙、権限・確定記録・確定順序、CAS引数 | 業務本体（DB所有者のルーチン） | 外部作用の受信観測、応答喪失時の意味の承認済み対応 |

## 3. 保証できる範囲

観測にもとづき、次は「この参照実装の範囲で」保証すると書ける。

1. **一つの操作契約から三経路を選べる。** 同じ`data`・`persist`・能力宣言から、標準の導出操作、Native SQLの読み、手書き能力の実行が並立し、どれも同じ属性ID・同じ規則・同じ結末語彙で呼べる（例1・2・3の試験が同時に成立）。
2. **標準経路のSQLは宣言から導かれる。** 表名・列名・主キーはPersistence Mappingだけが決め、adapterは文を書かない。したがって同じmappingから別の方言の文を出す余地がある（ただし後述U3により未実証）。
3. **業務拒否は実行エラーではない。** 重複キー（`duplicate`）、期待状態の不一致（`conflict`）、権限失効（`denied`）は、いずれも業務結果として返り、行を変えないことを独立再読取で確かめた。
4. **確定結果は独立に観測できる。** 効果・外部効果・確定記録は同一トランザクションで確定し、別接続から三つとも読めた。確定記録の再送は`replayed`として区別される。
5. **複雑な読みをNative SQLへ委ねても、更新の契約は緩まない。** 窓関数の読みの直後に行う標準更新は、期待状態の比較を保ったまま保存された。
6. **同一トランザクションの一部が失敗すると効果は残らない。** 確定記録の書込みを拒否させると、通知行・外部効果代替行・確定記録のいずれも0件で、原因を除いた同一OperationIDの再試行は新規の試行として1件だけ保存された（応答喪失で「効果は残る」場合とは別の状況である）。
7. **同じ期待状態を持つ二つの接続が同時に更新すると、片方だけが適用される。** 既定の分離水準で`saved`1件・`conflict`1件を観測し、行は1回だけ変化した。
8. **宣言済みの手書き能力により、同一データソース内でヘッダと明細を1トランザクションで確定できる。** ヘッダ改名と明細3行の差し替え、明細1行への差し替え、明細0行を観測し、いずれも別接続で保存結果を確認した。**古いヘッダ期待値と、物理一意制約が有効な状態での重複学生では、ヘッダも明細も変わらない**（全ロールバック）。
9. **操作一件の契約を、同じWorldから導出して読める。** `tei operation-contract` が、型付き入力（属性・型・保存列）、業務キー、規則（種類つき）、更新範囲、同時更新の方法、確定結果の語彙、bindingを返す（`TestOperationContractBindsTypedIOKeyRulesScopeAndOutcomes`・`TestOperationContractUpdateStatesNoScopeAndTheExpectedState`）。契約は`contract-is-not-execution-authority`を必ず含み、**導出していない更新範囲を推測で埋めない**（`updateScope.derived=false`と理由を返す）。導出されていない操作IDは空の契約ではなくエラーで拒否する（`TestOperationContractUnknownOperationIsAnError`）。
10. **操作一件の画面材料も、同じ契約から導出して読める。** `tei operation-form` が、表示名・入力種別・必須・業務キー・確定結果・規則を操作契約から導き、更新範囲が導出されていない`update`では入力を読み取り専用にする（`TestOperationFormIsAConsumerOfTheContract`・`TestOperationFormDoesNotOfferAnEditScopeTheContractLacks`）。**画面は契約の消費者であり、実行権限を持たない。**
11. **更新してよい属性の範囲は、宣言された`write <attribute>`から導出できる。** Database Contractが書換え属性を宣言していれば、`operation-contract`の`updateScope`が`derived=true`と属性集合を返し、`operation-form`はその属性だけを編集可能にする（`TestOperationFormEditFieldsFollowTheDerivedUpdateScope`）。宣言が無い・保存列に無い・対象Dataに属さない場合は`derived=false`と理由を返す。**範囲を推測で埋めない。**
12. **複数階層の保存にも操作同一性を持たせられる。** ヘッダ＋明細の保存を`effectcommit.Runner`に接続すると、OperationID・確定記録・権限検査・確定順序が同じ操作契約で扱える。同じ内容の再送は`replayed`になり明細は2行のまま、確定記録も1件のまま、`Lookup`は書込みなしで答える（`TestAggregateSaveCarriesIdentityAndSurvivesRetry`）。**手書きのままなのはSQLであり、同一性と確定結果は宣言された経路に乗る。**
13. **明細集合のダイジェストを提示すれば、明細だけの同時変更を検出できる。** 古いダイジェストでの保存は`conflict`で明細を変えず、読み直したダイジェストでは保存できる（`TestDetailSetDigestDetectsAConcurrentDetailOnlyChange`）。ダイジェストはDBが同一トランザクション内で計算し、**Go側で独自の正規化を発明しない**。ただし版番号ではないので順序・回数は分からない。
14. **関係の全件性は、宣言・SQL形・物理状態が一致したときだけ`complete`になる。** 親キーをRelation Storageで保存し、単表の等値読みにし、`covers`を宣言すると`coverage: complete`と根拠が返る。VIEW差し替えやRLS有効は物理的に行が隠れ得るため`partial`になり、理由を返す（`TestRelationOwnedParentKeyGetsCompleteCoverage`と、同じ環境で観測したVIEW・RLSの`coverageReason`）。**行数やSQLの形だけでは全件性を証明しない。**
15. **規則の宣言と物理制約の対応を、実行前に警告で読める。** `tei validate` は、関係一意の規則に対してその属性をちょうど覆う一意制約／一意索引が無ければ`RULE_PHYSICAL_ENFORCEMENT_UNDECLARED`を**警告**として出す。索引が別属性・超集合では強制とみなさない（`TestRulePhysicalEnforcementDistinguishesDeclaredFromEnforced`）。宣言だけを「DBが拒否する」と読ませない。
16. **外部作用の受信確認は、ローカルの確定記録と分けて観測できる。** 受信確認は受信側の記録に書き、Runnerのトランザクションに含めない。受信確認が欠けた場合、ローカル効果は残ったまま`not_sent`と報告し、`localEffect=committed`と`receiverAck=missing`を同時に示す。`Lookup`はローカルの確定記録にしか答えない（`TestExternalAcknowledgementIsSeparateFromTheLocalEffect`）。**「ローカルで確定した」を「外部が受け取った」と読み替えない。**
17. **方言差を、能力×プロバイダの対応表として読める。** `tei provider-capabilities` が、このバイナリが構成している能力（Desired Physical生成・Migration生成・Contract Query実行・関係クエリ実行・カタログ読取り）を postgres/oracle/sqlite ごとに返す。未対応の行は理由つきで返し、呼出し側は**失敗の再試行ではなく答えとして読む**（`TestProviderCapabilitiesMatchWhatTheCompositionImplements`）。**表は「構成しているもの」であり、`supported`行は特定DBでの観測を意味しない。**
18. **期待状態の比較による更新は、測った4つの分離水準すべてで同じ業務結果になる。** default・read-committed・repeatable-read・serializable のいずれでも`saved`1件・`conflict`1件で、行は片方の状態になる。**比較を持たない更新は水準で変わる**（後勝ち、または`40001`の実行時失敗で、分割はスケジュール依存）。これは比較が**単一文の`WHERE`**にあるためであり、複数文にまたがる判断には及ばない（`TestExpectedStateUpdateUnderOtherIsolationLevels`・`TestUpdateWithoutTheExpectedStateGuardDependsOnIsolation`）。
19. **複数階層の保存も、宣言から操作として導出でき、その未導出部分を名前で言える。** 3条件で`save_collection`を導出し、契約は`detailSet`で明細の関係・対象・規則を返す。**明細の防具は`guard: not-derived`、確定記録は`receipt: false`として理由つきで明記し、空の防具を「後勝ちでよい」と読ませない。** `operation-form`はこの状態を画面材料に載せる（`TestCollectionOperationIsDerivedFromOneDeclaredCapability`・`TestCollectionContractCarriesTheDetailSetAndItsStatedGaps`）。 ヘッダに many 関係があり、`effect update <ヘッダ>`で明細Dataを受け取る能力が宣言されていれば、`save_collection`が入力（ヘッダのキー＋明細集合）・効果（ヘッダの更新＋明細集合の差し替え）・`concurrency: expected-state`・bindingを伴って導出される。能力が無ければ導出しない（`TestCollectionOperationIsDerivedFromOneDeclaredCapability`・`TestNoCollectionOperationWithoutADeclaredCapability`・`TestCollectionOperationNeedsAHeaderKey`）。**導出が言うのは「1つの宣言済み能力がヘッダと明細を保存する」ことだけであり、明細の期待状態・ダイジェスト・確定記録は導出していない。**
20. **操作一件の外部向けAPI文書も、同じ契約から導出して読める。ただし経路は導出しない。** `tei operation-api`が、操作契約の入力・出力・業務キー・更新範囲・結末語彙を、JSON Schema付きのOpenAPI 3.1形の文書へ写す。意味型が原始型まで解決できれば`integer`・`boolean`・`format: date-time`などへ写し、**十進数と金額は文字列にして桁落ちを許さない**（`TestOperationAPISchemaFollowsTheSemanticType`）。**経路・動詞・状態コード・認証方式はどこにも宣言が無いので導出せず、`paths: {}`と`x-tei-transport`の`not-derived`で不在を表明する**（`TestOperationAPINamesNoHTTPRoute`）。導出した欄は独立Expectedと照合する（`TestOperationAPIMatchesTheIndependentExpected`）。**これは外部形式への写像であって、配備・適合検査・Owner意味受理の証拠ではない。**
21. **Application全体の文書も、操作面と操作契約から導出して読める。** `tei application-api`が、そのApplicationで標準導出が運ぶ操作を1つの文書に並べ、各操作の入力・出力スキーマと`x-tei-transport`を載せる。**操作の集合は操作面（`DeriveOperationSurface`）から読み、文書と操作面が「どの操作があるか」で食い違わない**（`TestApplicationAPICoversEveryDerivedOperation`）。各項目が指す`requestSchema`・`responseSchema`は`components.schemas`に実在する（`TestApplicationAPIPublishesOneSchemaPairPerOperation`）。**経路はここでも導出せず、業務上の結末（`conflict`など）をHTTP状態コードへ読み替えない**（`authorityLimits`の`business-outcomes-are-not-http-status-codes`、`TestApplicationAPINamesNoHTTPRoute`）。操作が0件のApplicationは空文書ではなくエラーで拒否し、同じWorkspaceの2回の読取りは同一バイトになる（`TestApplicationAPIUnknownApplicationIsAnError`・`TestApplicationAPIDocumentIsDeterministic`）。

22. **宣言された外部接続の意図は、効果規則から読める。ただし接続の作法は読めない。** `tei integration-surface` が、宣言済みの`effect-rule`を接続の一覧へ投影する（`tei.operations.integration-surface/v0`）。各接続は**トリガとなる能力・段階（`before-write`/`with-write`/`after-commit`）・効果の種類と対象・委譲先の能力・失敗時の扱い**を持つ（`TestIntegrationSurfaceNamesTheDeclaredConnection`）。**宛先・本文形式・認証・再試行・冪等キー・配信確認は、効果規則の宣言に無いので`not-derived`とし、推測で埋めない**（`TestIntegrationSurfaceInventsNoConnectionBehaviour`）。トリガや委譲先が宣言に無い規則は落とさず、`unattributedRules`／`unresolved`として理由つきで並べる（`TestIntegrationSurfaceStatesWhatItCannotPlace`）。参照Workspaceは効果規則を0件しか宣言していないため、投影は空と件数0を返し、**「接続が無い」と「何も調べていない」を件数で区別する**（`TestIntegrationSurfaceReadsAnEmptyWorkspaceWithoutClaimingNothingExists`）。**宣言された効果は送信されたMessageではない。ローカルの確定は外部の受領ではない。** この投影は外部へ何も送らず、呼出しの権限も与えない。

23. **外部APIの仕様は読める。ただし読んだ仕様は、受理でも接続でもない。** `tei external-contract` が、外部のOpenAPI文書を1つ読み、**経路・動詞・経路/クエリ/ヘッダのパラメータ・状態コードごとの要求/応答スキーマ名・宣言された認証方式**を返す（`TestExternalContractReadsFullOperationObjects`）。**版は文書の宣言をそのまま写す**（`TestExternalContractCarriesTheDeclaredEditionVerbatim`）。**読めなかったものは落とさず理由つきで並べる**：マップしていない経路項目のキー（`callbacks`など）、スキーマを持たない状態コード、保持用fixtureが元から省いている要求/応答スキーマ（`TestExternalContractReportsUnmappedPathItemKeys`・`TestExternalContractMarksARetainedDeclarationAsIncomplete`）。**文書が認証方式を宣言していないことは、認証が不要という意味ではない**（`TestExternalContractDoesNotEquateNoSecurityWithNoAuthentication`）。この入口はファイルを読むだけで、取得・認証・送信を一切しない。**コンポーネントのフィールドも読む**：各スキーマの直接の`properties`について、名前・JSON型・参照先（`$ref`／配列の`items.$ref`）・`format`・`const`・`enum`を、文書の書いたとおりに返す（`TestExternalContractShapesEachSchemaFields`）。**`allOf`／`oneOf`／`anyOf`などの合成は平坦化せず、合成であることを名指す**（`TestExternalContractReportsCompositionItDoesNotFlatten`）。**文書が宣言していないコンポーネントへの参照は、参照元つきで名指す**——保持用fixtureが一部のスキーマだけを残す場合、フィールド一覧だけを見た読み手は「説明された」と誤解する（`TestExternalContractNamesSchemasItReferencesButDoesNotDeclare`）。オブジェクトでないコンポーネントは、空のフィールド一覧ではなく「オブジェクトではない」と述べる（`TestExternalContractReportsANonObjectComponent`）。**外部のフィールドをTEIの意味型へ写すことは、ここでは一切しない**：その対応はU15の判断であり、ここで決めれば判断を仮定で埋めることになる。**代わりに、判断に要る材料を「候補」として並べる**：各フィールドについて、文書の型情報（JSON型・`format`・値集合）だけから、標準の原始型への対応を`candidate`（1つに決まる）・`ambiguous`（複数が同程度に適合し、人が選ぶ）・`unmapped`（文書が型を言っていない）の三語で返す（`TestExternalContractProposesCandidatesFromDeclaredTypeInfo`）。**`ambiguous`と`unmapped`を区別する**——前者は人が選べば進み、後者は文書がもっと語る必要がある（`TestExternalContractMappingCountsAreReported`）。**配列・オブジェクトは原始型へ写さない**：TEIの標準原始型はスカラーを表し、構造はData／Relationの判断を要する（`TestExternalContractDoesNotMapAStructureToAScalarPrimitive`）。実測（EKIの実OpenAPI snapshot）では68フィールドが **`candidate` 14・`ambiguous` 42・`unmapped` 12** に分かれ、**判定の多くが人に残る**ことを数で示す。（`TestExternalContractRejectsWhatIsNotAnOpenAPIDocument`）。

24. **イベントが運ぶものは、hookの宣言から読める。ただし配信の作法は読めない。** `tei event-envelope` が、アプリケーションのPatternが宣言するhookを、**どのPatternが・どの段階に・何を運ぶか（`produces`）・どの能力を介すか（`uses`）・何を読み decides するか（`reads`）・失敗をどう扱うか**として投影する（`TestEventEnvelopeNamesWhatEachHookProduces`）。**hookが出力先を宣言しないので、channel・宛先・本文形式・配信確認は導出せず`not-derived`とする**（`TestEventEnvelopeInventsNoTransport`）。**`produces`の無いhookはイベントとして数えず、`hooksWithoutOutput`に置く**——動くと宣言されているが、何を運ぶかは宣言が語っていない（`TestEventEnvelopeTellsAHookWithoutOutputFromAnEvent`）。**宣言にない能力を`uses`するhookは、落とさず`unresolved`として名指す**（`TestEventEnvelopeReportsUnresolvableDeclarations`）。**`reads`も`uses`・`produces`と同じくWorldに対して解決する。** 宣言にないDataも属性も読むと述べるhookは、落とさず`unknown-read`として名指す——3つのうち1つだけ照合を欠くと、動けないhookがきれいなイベントとして投影される（`TestEventEnvelopeResolvesTheReadTarget`）。出荷済みの例の`reads`が解決することも固定している（`TestXteaLowcodeReadsResolve`）。**hookを1つも宣言しないPatternも名指す。** 出荷済みの例は10個のPatternを持ち、hookを宣言するのは1つだけである。`declarations.patterns` は読んだ数を述べるが、**そのうちどれが宣言ゼロでどれが未調査なのかは、`patternsWithoutHook` が名指さなければ区別できない**——出荷済みの例では1＋9＝10で計数が閉じる（`TestEventEnvelopeAccountsForEveryPattern`・`TestEventEnvelopeCountsHooklessPatterns`）。出荷済みの例（`examples/xtea-lowcode`）のhookを実測で固定している（`TestXteaLowcodeHookIsReadAsAnEvent`）。**宣言されたイベントは配信されたMessageではない。** この投影は発行も購読もしない。

25. **データがどこに在るかと、どのProviderが選ばれているかは、宣言から読める。ただし、そのinstanceを提供するhostと到達性は読めない。** `tei data-linkage` が、アプリケーションの`database`別名がどのDataに届くかを、**別名・アクセス mode・対象Database・Data・表・必要contract・contractの被覆・契約が書込みを宣言する範囲・選ばれているProviderとそれを選んだenvironment**として投影する（`TestDataLinkageNamesWhereEachDataLives`）。**別名は、その別名が必要とするcontractが被覆するDataにだけ届く。** Databaseが持つ全Dataを並べれば、読取り専用の別名が持たない権限を読めることになる（`TestDataLinkageApplicationFilterNarrowsTheAnswer` と合成Worldの被覆検査）。**contractが書込みを宣言するのはData一件か属性一件かで意味が違う。** 両方をそのまま持ち、どちらを宣言したかを見せる（`TestDataLinkageNamesWhereEachDataLives`）。**満たされない必要contractは、別名が何にも届かない場合でも別名の位置で名指す**（`TestDataLinkageNamesAnUnmetContractRequirement`）。**どの別名も格納しないDataは`unlinkedData`に置き、落とさない**（`TestDataLinkageNamesDataNoAliasStores`）。**選ばれているProviderは、environmentのdatabase-instanceと別名のbindingから導出する。** **そのProviderを選んだenvironmentも名指す**——Worldは複数のenvironmentを持ち得て、参照Workspaceは同じ別名をdevelopmentとproductionの両方でbindしている（`TestDataLinkageNamesTheEnvironmentThatAnswered`）。**environmentが食い違う場合は単一のProviderを返さず、`disagreement`に全environmentと各Providerを並べる**——宣言順で最初を採れば、その順序が誰も選んでいない決定になる（`TestDataLinkageRefusesToPickBetweenDisagreeingEnvironments`）。**hostと到達性は`not-derived`とする。** instanceを提供するhostを名指す宣言も、接続が成功するという宣言も無い（`TestDataLinkageDoesNotInventAProviderForAnUnboundAlias`）。
26. **外部APIを使うのに何が足りないかは、取り込んだ文書から数えられる。ただし、埋めることはできない。** `tei external-utilization` が、取り込み済みの外部操作ごとに、**文書が述べていること（`known`）**と、**呼出すのに要るが文書が供給しないもの（`requirements`）**を分けて返す（`TestExternalUtilizationInventsNoRequirementSource`）。**すべての要求は`source`=`not-derived`。** 起点URL・資格情報・転送形式・タイムアウト・再試行規則・冪等キーはどのTEI宣言も述べていないので、既定値を埋めない。**起点URLと資格情報は`blocking`、残り4つは`unspecified`。** 呼出しを不可能にする欠落と、呼出しを未規定にする欠落を混同しない（`TestExternalUtilizationMarksABlockingGap`）。**文書が`security`を宣言しないことは「認証が要らない」ではない。** 宣言が無くても資格情報の欠落は報告する（`TestExternalUtilizationSeparatesASchemeFromASecret`）。**操作にschemaが結ばれていない場合、`linkedSchemas`を空にして`no-schema-linked`を名指す。** 「項目が無い」と「schemaを読めなかった」を混同しない（`TestExternalUtilizationCountsTheOpenMeaningDecision`）。実測: 保持済みEKI文書は11 schemaを持つが操作へ1つも結んでおらず、5操作・blocking 10・unspecified 20・externalFields 0。**取り込んだ操作は呼出し可能なProviderではない。** この投影は要求を組み立てず、hostへ接続せず、資格情報を読まない。

## 4. 保証できない範囲（未対応条件）

以下は「実装が無い」ではなく、**現行の宣言・導出・契約が表現していない**ため、この経路では主張しない条件である。IDは参照実装のREADMEと対応する。

| ID | 条件 | 何が足りないか | いま言えること | 次に要る判断 |
| --- | --- | --- | --- | --- |
| U1 | 更新してよい属性の範囲 | 操作面の`update`は業務キーと期待状態のみを持つが、Database Contractの`write <attribute>`宣言から`operation-contract`が`updateScope`を導出できる（`TestOperationContractDerivesUpdateScopeFromTheDeclaredWriteContract`）。**導出できない場合は`derived=false`と理由を返し、読み手は欠落を欠落として読める** | 更新範囲はContractの宣言を正本とする。導出`update`自体は範囲を持たない | 対象Dataに書換え属性を宣言するContractを必須にするか、無い場合をどう扱うか |
| U2 | 関係の全件性 | 受理されるSQL形が等値条件＋`ORDER BY`に限られ、窓関数・`LIMIT`・`DISTINCT`・`GROUP BY`・JOINは被覆`partial`。**関係の親キーをRelation Storageで保存し、単表の等値読みにすると`coverage: complete`**（`TestRelationOwnedParentKeyGetsCompleteCoverage`）。VIEW差し替え・RLS有効は物理的に行が隠れ得るため`partial` | 行の正しさと**全件性**は別。宣言・SQL形・物理状態の3つが一致したときだけ`complete` | 親キーが属性列と重複するモデル（既存`reference/workspace`）でも全件性を宣言できる形にするか |
| U3 | 方言差 | `tei provider-capabilities` が、このバイナリの構成を能力×プロバイダの表として返す（`TestProviderCapabilitiesMatchWhatTheCompositionImplements`）。**2026-12-02 更新: SQLite の Desired 物理実現を実装し、`desired-schema -provider sqlite` が通る**（`TestSQLiteDesiredSchemaAppliesAndConverges`）。SQLite の移行描画も、SQLite が実装する `ALTER TABLE` の部分集合（CREATE TABLE・ADD/DROP COLUMN・CREATE/DROP INDEX）だけを出し、型変更・制約追加削除・主キー変更は変更種別ごとに名指しで拒否する（`TestSQLiteIncrementalChangesAreRefusedByName`）。**2026-12-06 更新: `sqlite/migration-rendering` も `supported` になった。** 宣言された名前空間は provider 自身が解決する（`persistence.NamespaceResolutionPolicy`。SQLite は `main` へ解決し、名前空間が2つ以上なら名指しで拒否する）ので、参照Workspace の `public.*` という PostgreSQL 向けの宣言が SQLite でも製品経路を通る（`TestSQLiteReferenceWorkspaceRendersAndConverges`）。`tei plan-migration -provider sqlite` は実行できる文を返す。**2026-12-06 更新: Contract Query も postgres/oracle/sqlite で `supported` になった。** SQLite の Runner は realization の named parameter を束縛して native SQL を実行する（`:name` を SQLite 自身が解釈するので SQL 文は書き換えず、単一引用符文字列・引用識別子・コメント・blob リテラルの中の `:name` は parameter として扱わない。同一名の再出現は1つの値に束ね、値の無い parameter と使われない値は名指しで拒否する）。関係クエリとカタログ読取りは postgres/sqlite。**未対応の行は理由つきで返り、失敗の再試行ではなく答えとして読む** | 表は「構成しているもの」であって「プロバイダが原理的にできること」ではない。`supported`行は特定DBでの観測を意味しない。**SQLite は動的型付けで、宣言型はアフィニティにすぎない。decimal は精度保持のため TEXT に落とし、幅宣言は拒否する**（[方言の制限](SQL_DIALECT_LIMITATIONS_2026-11.md) §4b） | 残り: 表再構築を要する変更の扱い、SQLite の Contract Query 実行、SQLite 以外の異種DBとの同値、実業務DBでの適用 |
| U4 | 他の分離水準 | 期待状態の比較を持つ更新は、default・read-committed・repeatable-read・serializable の4水準すべてで`saved`1件・`conflict`1件と同じ業務結果になった。**比較を持たない更新は水準で変わる**（read-committedは後勝ち、repeatable-readとserializableは`40001`で1件が失敗、分割はスケジュール依存）（`TestExpectedStateUpdateUnderOtherIsolationLevels`・`TestUpdateWithoutTheExpectedStateGuardDependsOnIsolation`） | 期待状態の比較は分離水準に依存しない業務結果を与えるが、それは比較が**単一文の`WHERE`**にあるため。複数文にまたがる判断は同じようには守られない | 分離水準を宣言できるようにするか、既定のまま「比較は単一文の条件に限る」と契約に書くか |
| U5 | 外部作用の受信観測 | ローカル効果と受信確認は**別の記録**。ローカル確定＋受信確認なしは`not_sent`（`localEffect=committed`、`receiverAck=missing`）で報告し、届いたと読み替えない（`TestExternalAcknowledgementIsSeparateFromTheLocalEffect`）。`Lookup`はローカルの確定記録にしか答えない。**2つの記録を1回の読みで突き合わせ、`observed`／`pending`／`not-recorded`／`orphaned`の4状態で返す**（`TestAckReconciliationNamesTheCombinationOfBothRecords`） | 記録は融合しない（受信確認は後から届き、失われ得る）。**結合しないが、両者の関係は名指せる**——「受信側だけが承認した」も独立した状態として返し、成功にも無視にもしない | この4状態を操作契約の結末語彙へ載せるか、参照実装の読みに留めるか |
| U6 | 確定結果の対応付け | `submit.Dispositions`が処分の全集合を列挙し、`ExecuteDispositions`・`LookupDispositions`が各入口で答え得る集合を分ける（`Lookup`は書かないので`committed`も`uncertain`も返さない）。**`submit.BuildOutcomeMapping`が、宣言済み結末と処分の対応を読み取り専用の表として返す**——対応の無い処分は`unmapped`として並べ、黙って落とさない（`TestOutcomeMappingKeepsEveryDispositionVisible`） | 表は**現在の読みを記録したもの**であり、所有者の承認ではない。`uncertain`と`failed`は業務結末にしない。`replayed`を成功と同じ結末にするか別にするかは未決のまま | 結末語彙と処分の対応を所有者が承認する（A2） |
| U7 | 権限の正本性 | 失効が先なら効果は`denied`で何も書かれず、確定が先なら効果は残り、その後の失効で効果は取り消されない（`TestAuthorityRevocationIsOrderedAgainstTheCommit`）。**`Lookup`はreceiptを読む前に権限を再確認する**ので、失効後は`denied`を返し、receipt自体は残る。競合では失効と確定の両側が到達可能で、間には落ちない（`TestRevocationRacingACommitLandsOnOneSideOfIt`） | 検収のGrantは合成で、実運用は`security.authorize`の成功結果のみ。**権限の確認と効果の確定が同じトランザクションで順序づけられる**ことを観測したが、権限の正本が別DBにある場合の線形化は未実測 | 権限正本と効果が同一DBにあることの適合試験 |
| U8 | 画面の構成と生成 | `tei operation-form`は操作一件の画面材料を、`tei application-screen`は対象Dataごとの配置と遷移を、`tei application-screen -format html`は**その配置から実際に操作できるHTML文書**を生成する（`TestScreenMarkupIsGeneratedFromFormsOnly`・`TestApplicationScreenHTMLIsGeneratedFromTheMarkupModel`）。書き込みはPOST、読み込みはGET、明細集合は`textarea`、確定結果と規則は各フォームのそばに載る | 配置・遷移・複数操作の合成と**生成された画面**まで動く。**反復の実行・保存は未接続**（フォームの送信先は操作の識別子で、动作可能なエンドポイントの存在を意味しない）。CSS・コンポーネント・画面外の遷移は持たない | 生成画面を実Webの実行経路へ接続するか、参照実装として留めるか |
| U9 | 複数階層の一括保存の導出 | ヘッダのmany関係と`effect update <ヘッダ>`による明細入力が揃う場合に`save_collection`を導出する。契約は`detailSet`と規則を返し、`receipt required`の宣言は`receipt: true`として読む。**所有者の方針（2026-12-08 採択）として、要求を満たせない経路は書込み前に拒否する**——素のトランザクション経路は、`receipt required`を持つCapabilityを`BeginTx`の前に実行エラーで拒み、ヘッダ・明細・receiptのどれも書かない（`TestDeclaredReceiptRequirementIsSatisfiedByTheReceiptRoute`）。receiptを要しない保存は、同一の形で`receipt required`を持たない兄弟Capability（`school.enrollment.save_all_direct`）として所有者が宣言し、素の経路がそれに仕える | 2階層のみ。拒否は実行エラーであり、業務の`conflict`とは別の答え | 素の経路が取り得るCapabilityの範囲を、契約の投影として名指し続けるか |
| U10 | 規則の物理的な強制 | 規則の宣言だけではDBが拒否せず、業務結果の`conflict`が起きない。`unique-index`を足して初めて`conflict`になり、索引を外すと同じ入力が`saved`になった（`TestRuleIsNotEnforcedWithoutPhysicalConstraint`）。**`tei validate` が`RULE_PHYSICAL_ENFORCEMENT_UNDECLARED`を警告として出し、`tei rule-constraint-plan` が`enforced`／`proposed`／`blocked`を返し、`-format sql` が提案を文として描く**（`TestRuleConstraintPlanSeparatesEnforcedProposedAndBlocked`・`TestRuleConstraintSqlRendersOnlyProposals`） | 宣言と物理制約の**両方**が要る。描いた文は提案であり、**TEIは適用しない**。適用した証拠にはならない。optional列・複数Mapping・名前の無い提案は文にしない | 文を自動適用するか、所有者が手で適用するままにするか |
| U11 | 明細の同時変更の検出 | ヘッダの期待状態だけでは、ヘッダ値を変えない並行の明細変更を検出できない（`TestCollectionSaveHeaderOnlyGuardCannotSeeDetailOnlyChange`）。**呼出し側が明細集合のダイジェストを提示すれば検出できる**（`TestDetailSetDigestDetectsAConcurrentDetailOnlyChange`）。**所有者の方針（2026-12-08 採択）として、ダイジェストは読取から保存までの窓を守るものとして使う**——DB所有者のルーチンが、明細の差し替え前に同じトランザクション内でダイジェストを比較し、古いダイジェストは対象版不一致と同系の`conflict`で拒む（`TestStaleDetailDigestConflictsBeforeAnyWriteFixesTheOwnerComparison`）。**別の集合へ動かして元の行へ戻すと、動かなかった集合と同じダイジェストになる**限界は実測済み（`TestDetailDigestCannotDistinguishHistoryFixesTheVersionLimit`）で、窓より前の履歴は運ばない | 行版（誰がいつ変えたか）は、この窓の外。必要なら別の記録として要る | 行の履歴が要求されたときの記録の形 |
| U13 | 外部APIとしての公開 | `tei operation-api`が操作契約からJSON Schema付きのOpenAPI 3.1形文書を導出する（§3.20）。**入出力の型・業務キー・更新範囲・結末語彙までは写せる。経路・動詞・状態コード・認証方式・メディア型は、契約のどこにも宣言が無いため`not-derived`として明示し、`paths`を空にする**（`TestOperationAPINamesNoHTTPRoute`） | 外部形式への写像は契約から導ける。**配備されたEndpointの存在、OpenAPI適合、TLS・認証・流量制御、実Clientの受領は、この文書から何も導けない** | 経路と認証をどの宣言へ載せるかを決め、載るまでは`not-derived`を維持する。G68の入力契約（OpenAPI/AsyncAPI原本の版保持）とは別の段階として扱う |
| U14 | 外部システムとの接続の作法 | `tei integration-surface`が宣言済み`effect-rule`を接続の一覧へ投影し、トリガ能力・段階・効果・委譲先・失敗時の扱いを返す（§3.22）。**宛先・本文形式・認証・再試行・冪等キー・配信確認は`not-derived`**（`TestIntegrationSurfaceInventsNoConnectionBehaviour`） | 接続の**意図**は宣言から読める。**実際に誰へ送るか、どう認証するか、失敗したとき何を再送してよいか、相手が受け取ったかを、この投影から何も導けない** | 宛先と作法をどの宣言へ載せるか（effect ruleの拡張か、別のProvider契約か）を決める。イベントの受信側（Webhook）と送信側（outbox）は別の受入として測る |
| U15 | 外部API仕様の取り込み | `tei external-contract`が外部OpenAPI文書を読み、経路・動詞・パラメータ・状態コードごとのスキーマ名・認証方式を返す（§3.23）。読めない欄は`unresolved`に理由つきで並べる | **仕様の読み取りはできた。意味の受理・Provider選択・実呼出し・応答の検証はいずれも別の問いで、この投影から何も導けない。** 文書のスキーマとTEIの意味型を対応づける規則も未決 | OpenAPIのスキーマをTEIのFunction/Capabilityへどう写すかを決める（G68の次段）。その後に一要求・一応答の契約例と独立Expectedを照合する |
| U16 | イベント連携の作法 | `tei event-envelope`が宣言済みhookを投影し、トリガPattern・段階・運ぶもの・使う能力・読むもの・失敗時を返す（§3.24）。channel・宛先・本文形式・配信確認は`not-derived` | **イベントが運ぶものは宣言から読める。** **誰がこのイベントを購読し、どのchannelで、どのcredentialで、再送してもよいか、相手が受け取ったかを、この投影から何も導けない** | 購読の宣言と配信確認の契約をどこへ置くかを決める。送信側（outbox）と受信側（Webhook）は別の受入として測る |
| U17 | データ連携の作法 | `tei data-linkage`が、アプリの`database`別名からData・表・contract・書込み宣言までを投影する（§3.25）。**選ばれているProviderは、environmentのdatabase-instanceと別名のbindingから導出する。** 別名の被覆はcontractから読み、読取り専用の別名に権限を広げない | **Dataがどこに在り、どのProviderが選ばれているかは宣言から読める。** **そのinstanceを提供するhost・到達性・実読取り結果を、この投影からは何も導けない。選ばれたProviderは宣言であって接続ではない** | host・到達性の宣言をどこへ置くかを決める。実接続と実読取りは別の受入として測る **既存の機構がある（実測で確認）**：environmentは`resource network <scope>`・`resource secret <scope>`を`ResourceBindings []resource.Binding`として宣言し、`Kind`・`Scope`・`ResourceID`（と任意の`SecretDelivery`・`SecretTarget`・`Refresh`）を持つ。能力は`permission.Grant{CapabilityKind, CapabilityID, Permission{Kind, Access, Scope}}`で許可され、実行時は両者を`(Kind, Scope)`で突き合わせる。**ただし宣言が名指すのは論理IDだけ**（`production.sales_core.database_endpoint`）で、実アドレス（`sales-db.production.internal:5432`）は参照ホストが対応づける。**だから`host=not-derived`は省略ではなく正しい**——workspace単体にアドレスは書かれていない。判断は「新しい宣言言語を作るか」ではなく、**既存のresource/grantを投影が読むか、読まないか**である。現在のgrantは`migration.atlas`向けで、7投影のどれもこの資源を解決していない。 |
| U18 | 外部API利用の作法 | `tei external-utilization`が、取り込み済み操作ごとに「文書が述べていること」と「呼出しに要るが文書が供給しないもの」を分けて返す（§3.26）。blocking（起点URL・資格情報）とunspecified（転送・timeout・再試行・冪等）を区別する | **何が足りないかは数えられる。** **起点URL・資格情報・timeout・再試行規則・冪等キーの値は、この投影からは何も導けない** | 呼出しに要る宣言をどこへ置くかを決める。実呼出しと受領確認は別の受入として測る **既存の機構がある（実測で確認）**：資格情報は`resource secret <scope>`として宣言でき、`SecretDelivery`（`inject environment`）・`SecretTarget`・`Refresh`（`live`）を持ち、`permission secret read <scope>`で能力ごとに許可される。**secretの宣言・配信・更新・許可の語彙は既に在る。** 判断は「資格情報の宣言を新設するか」ではなく、**`external-utilization`の`credential`要求がenvironmentのgrantを読むかどうか**である。読めば「宣言が無い」と「宣言はあるが許可が無い」を区別でき、いまは両方が同じ欠落として出る。 |
| U19 | 未知のApplicationの扱い | 5つの投影（`data-linkage`・`event-envelope`・`integration-surface`・`operation-api`・`application-api`）は `-application` で絞れるが、**未知の名前を渡すと `exit 0` で空の投影を返す**。実測: 4コマンドすべて `exit=0`・`links=0` | **絞り込みは効くが、名前が存在するかは答えていない。** 空の表を「このApplicationは何もしない」と読ませない、という[文書草案](../design/TEI_SHO_DOCUMENT_DRAFT_NEXT_STAGES_2026-11.md) S2-c の原則は`internal/documentdraft` の `APPLICATION_NOT_FOUND` で既に実装されているが、**この5投影には適用されていない** | 投影の `-application` にも `APPLICATION_NOT_FOUND` を適用するかを決める。適用すれば既存の読み手（空を正常として扱う経路）の解釈が変わるため、版を要する判断である |
| U12 | 内容が変わった再送 | OperationIDは**一つのリクエスト**を識別する。同じIDで内容を変えると`conflict`になり、ヘッダ・明細は変わらない。元の内容は引き続き`replayed`になる（`TestAggregateOperationIDCannotBeReusedForChangedContent`） | 内容が変わった再送は**新しいOperationID**を要する。IDを再利用して別内容を適用する経路は無い | 内容由来のID生成を参照実装から標準の規約へ昇格するか |

**これらを「未実装」と混同しない。** U2・U3・U5 は、正しい実装を足しても宣言・契約の意味が変わらない限り保証へ進めない。

## 5. 旧製品との対応から得た条件

旧製品（非公開の資料庫にある参照実装）は、今回の三経路に対応する三つの実装形を持つ。**内容と所在は複製せず、条件だけを抜き出す**（[文書品質 §11.1](../../docs/documentation-quality.md#111-非公開資料を指すときの書き方)）。

| 旧製品の形 | 対応するTEIの経路 | 旧製品で観測できること | TEI側で置き換えたもの／残した穴 |
| --- | --- | --- | --- |
| 画面ごとにSQLを生成し、項目検証を宣言から当てる | 標準定義からの生成 | SQLの組立てが文字列連結で、`?`の位置が宣言順に依存する | 文の組立てを方言ビルダへ移した（U1・U3は残る） |
| 総件数＋明細の二問い合わせ、`ORDER BY`文字列、`LIMIT ? OFFSET ?` | Native SQL | 同時刻・同値行の並びが一意でなく、ページ境界が決まらない | 順位をSQL realizationとして明示し、被覆は`partial`のまま主張しない（U2） |
| パラメータ行を挿入してから外部プロセスを起動し、待機しない | 手書きコード | トランザクション境界が無く、起動失敗で行が残る／孤児プロセスが残る | 効果・確定記録・確定順序を同一トランザクションのRunnerへ移した（U5・U6・U7は残る） |
| 入力recordが複数行なら、1行ごとにSQLを1文生成して実行する | 手書きコード（複数階層） | 明細行ごとに文が分かれ、全体の確定はモデル呼出しの単位に依存する。途中で止まった行の扱いが文ごとに違う | ヘッダ＋明細を1能力・1トランザクションとして保存し、規則違反・期待値不一致で両方を戻すことを観測した（U9・U10は残る） |
| `?`を文字列連結で置換し、空文字と nil をどちらも`NULL`に落とす | 標準定義からの生成 | 値の型と「未設定」と「空」を区別できない | typed値の束縛で区別する。**この区別が業務規則へ及ぼす影響は未検収**（U11候補） |

この対応は、旧製品の不具合をTEIの欠陥と読み替えるためのものではない。**同じ業務形を、どこまで宣言で扱えるかの境界を示すために置く。**

## 6. 停止条件

- 導出`update`の意味を変えずに、adapter固有の更新範囲を正本として扱い始めた場合は停止する（U1）。
- `coverage: partial`を、行数やSQLの形から`complete`へ読み替えた場合は停止する（U2）。
- 生成SQLの方言差を、一つの方言の成功で全方言へ一般化した場合は停止する（U3）。
- 逐次検収を同時実行の保証として引用した場合は停止する（U4）。
- 応答喪失を業務拒否や成功として表示した場合は停止する（U5・U6）。
- 合成Grantの成功を、実運用の認可の証明として引用した場合は停止する（U7）。
- 既存の汎用描画を「宣言から生成した画面」と表現した場合は停止する（U8）。
- 導出に無い複数階層の保存を、導出が作った操作として数えた場合は停止する（U9）。
- 規則の宣言だけを、DBが拒否する保証として引用した場合は停止する（U10）。
- ヘッダの期待状態だけで明細の同時変更も防げると書いた場合は停止する（U11）。

## 7. 次の作業（この文書から名指しする）

1. **U1**: 導出`update`へ更新範囲を持たせるか、Contractの`write`宣言を正本にするかを決め、決めた側を操作面の契約へ反映する。
2. **U2**: 被覆の`partial`を既定として維持しつつ、全件性を宣言で表す案（Relation Storageの完全宣言など）を、実DBの反例つきで評価する。
3. **U3**: 方言ごとの物理実現ポリシーとSQL Runnerの対応表を作り、未実装の方言を`unsupported`として明示する。
4. **U4**: 2接続同時の観測は得た。次は他の分離水準・切断・3接続以上・読取りスナップショット整合を反例つきに測る（既存の`tools/reference-expected-state-concurrency`を拡張する）。
5. **U5**: 外部作用の受信確認を確定記録と結ぶ設計を評価した。受信確認を別記録にし、欠けたときに`not_sent`＋`receiverAck=missing`で報告する形を観測済み。**残るのは、受信確認を確定記録へ結ぶか、結ばないまま「外部の受信は未保証」と契約に書くかの判断である。**
6. **U8**: 画面生成を同じ操作契約へ接続する（この文書の後に）。
7. **U9**: 明細集合の差し替えを導出へ載せるかを決める。載せないなら、手書き能力の宣言形式（入力の形・結末語彙・同時更新の対象）を標準化する。
8. **U10**: 規則の宣言から物理制約を導出できる範囲を、反例つきで測る（宣言だけ／制約だけ／両方の3通り）。宣言だけ／制約なしの反例は観測済みで、`tei validate` が警告を出す。**`tei rule-constraint-plan` が、正確な制約がある`enforced`、required列だけからなる`proposed`、optional列・未保存属性・複数Mappingの`blocked`を返す。残るのは、宣言からDDLを生成するか、対応を必須にするかの判断である。**
9. **U11**: 明細の行版または集合ダイジェストを期待状態に含める案を、今回の反例（明細だけの並行変更）で評価する。
10. **U12**: 差し替えの冪等性。同一内容の再送は`replayed`で二重適用にならない（`TestAggregateSaveCarriesIdentityAndSurvivesRetry`）。**同じOperationIDで内容を変えると`conflict`になり、ヘッダ・明細は変わらず、元の内容は引き続き`replayed`になる**（`TestAggregateOperationIDCannotBeReusedForChangedContent`）。内容が変わった再送は新しいOperationIDを要する。残るのは、この規約を標準へ昇格するかと、明細の版を期待状態に含めるか（U11）である。
11. **U13**: 外部公開の宣言をどこへ置くかを決める。`tei operation-api`（操作一件）と`tei application-api`（Application全体）は入出力の型までは契約から写せるが、経路・動詞・認証方式は宣言が無いため`not-derived`のままである。**次は、経路・動詞・認証を既存のどの宣言（Pattern／Application／Environment／Plugin）へ載せるかを決め、載るまで`not-derived`を維持する。** 文書からのClient生成と実Clientの受領は、その後に別の受入として測る。
12. **U14**: 外部システムとの接続の作法をどこへ載せるかを決める。`tei integration-surface`は`effect-rule`から接続の**意図**（トリガ能力・段階・効果・委譲先）を読めるが、宛先・本文形式・認証・再試行・冪等キー・配信確認は宣言が無いため`not-derived`である。**次は、これらを`effect-rule`の拡張として持つのか、別のProvider契約（送信先・受信確認の契約）として持つのかを決め、載るまで`not-derived`を維持する。** 送信側（outbox）と受信側（Webhook）は、その後に別々の受入として測る。
13. **U15**: 外部API仕様のスキーマを、TEIのどの意味へ写すかを決める。`tei external-contract`は外部OpenAPI文書の経路・動詞・パラメータ・スキーマ名・認証方式まで読めるが、**外部のスキーマとTEIの意味型の対応は未決**であり、読めたことを受理にも実接続にも昇格させない。次は、一つの外部Operationを一つのTEI Capabilityへ写す最小の対応を決め、契約例と独立Expectedで照合する。実HTTPの送信と応答の検証は、その後に別の受入として測る。
14. **U16**: イベント連携の作法をどこへ載せるかを決める。`tei event-envelope`はhookの宣言から「何が運ぶか・どの能力を使うか」を読めるが、購読先・channel・credential・再試行・配信確認は宣言が無いため`not-derived`である。**次は、購読の宣言と配信確認の契約をどこへ置くか（hookの拡張か、別のProvider契約か）を決め、載るまで`not-derived`を維持する。** 送信側（outbox）と受信側（Webhook）は、その後に別々の受入として測る。
15. **U17**: データ連携の作法をどこへ載せるかを決める。`tei data-linkage`は宣言から「どのDataがどの表・contractに結ばれるか」と「どのProviderが選ばれているか」を読めるが、**そのinstanceを提供するhost・到達性は宣言が無いため`not-derived`である。** **次は、host・到達性の宣言をどこへ置くかを決め、載るまで`not-derived`を維持する。** 実接続と実読取りは、その後に別々の受入として測る。
16. **U18**: 外部API利用の作法をどこへ載せるかを決める。`tei external-utilization`は取り込み済み操作ごとに「文書が述べていること」と「呼出しに要るが文書が供給しないもの」を分けて返すが、起点URL・資格情報・timeout・再試行規則・冪等キーの値は宣言が無いため`not-derived`である。**次は、呼出しに要る宣言をどこへ置くか（`effect-rule`の拡張か、別のProvider契約か）を決め、載るまで`not-derived`を維持する。** 実呼出しと相手の受領確認は、その後に別々の受入として測る。
17. **U19**: 未知のApplicationを `-application` に渡したときの扱いを決める。**5つの投影は今 `exit 0` で空を返す**ので、読み手は「このApplicationは何もしない」と「そのApplicationは存在しない」を区別できない。`internal/documentdraft` は同じ懸念に対して `APPLICATION_NOT_FOUND` を実装済みである（S2-c）。**次は、投影にもこの code を適用するかを決める。** 適用は既存の読み手の解釈を変えるため、v0 のまま欄を足すのか v1 を要するのかも併せて決める。

補足（2026-11-29の追加観測）: U4の既定分離水準での同時更新、および同一トランザクション内の確定記録失敗による全ロールバックは観測済みである（§2の6・7）。**未実測のまま残るのは、他の分離水準、途中切断、3接続以上、読取りスナップショットとの整合**である。
