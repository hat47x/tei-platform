# 適用の深化（§55〜70、2026-11-03〜11-06）

What-if世界、E2実Read、テナント接続、商用製品との差分。

このファイルは [組織関係・時点・統制の標準意味モデル](ORGANIZATION_RELATION_GOVERNANCE_MODEL_2026-10.md) の一部です。位置づけ・状態・関連する正本と担当は、その入口を正とします。

## 節の索引

各節はこの文書の一番上の見出しです。

- [55. 組織TransitionのWhat-ifを独立世界として扱う：採用世界・提案差分・Rule評価・実Effectを混同しない（2026-11-03、組織AI/Capacity/SHO/EKI横断、採用前）](#55-組織transitionのwhat-ifを独立世界として扱う採用世界提案差分rule評価実effectを混同しない2026-11-03組織aicapacityshoeki横断採用前)
- [56. 組織E2にSQLを必須化しない：宣言済みData/Relationから実Function Data Contextへ（2026-11-03、#1126/#2622/#2506/#2586との横断受入案）](#56-組織e2にsqlを必須化しない宣言済みdatarelationから実function-data-contextへ2026-11-031126262225062586との横断受入案)
- [57. 組織Domain ProfileとAI支援によるPlugin接続（2026-11-03、採用前）](#57-組織domain-profileとai支援によるplugin接続2026-11-03採用前)
- [58. 組織によるレコード可視性・参照専用を広域設定する：再帰Relation、例外、実Host認可を別契約にする（2026-11-03、#2386／Plugin横断、採用前）](#58-組織によるレコード可視性参照専用を広域設定する再帰relation例外実host認可を別契約にする2026-11-032386plugin横断採用前)
- [59. 現物TEIでRecord→OrgUnitを保持する：構造関係からPolicy/Grantを生成しない（2026-11-03、§58のE0から実Native E1への限定接続）](#59-現物teiでrecordorgunitを保持する構造関係からpolicygrantを生成しない2026-11-0358のe0から実native-e1への限定接続)
- [60. 表示後の組織・Policy・Grant変更：後着ResponseとConsumer資格を現在に束縛する（2026-11-03、#2582/#2506/#2516/#2631横断、採用前）](#60-表示後の組織policygrant変更後着responseとconsumer資格を現在に束縛する2026-11-032582250625162631横断採用前)
- [61. 同じ組織意味でもSource原文が変わる：Read/Policy/Consumer資格の選択的再確認（2026-11-04、Source Index/Org E1/外部Import/AI-firstテスト横断）](#61-同じ組織意味でもsource原文が変わるreadpolicyconsumer資格の選択的再確認2026-11-04source-indexorg-e1外部importai-firstテスト横断)
- [62. Source・World・Operation三者の同値性は別：移動・ABA・関係多重度の実Go負例（2026-11-04、#2600/#2582/#2811/#2586横断、E1実証）](#62-sourceworldoperation三者の同値性は別移動aba関係多重度の実go負例2026-11-042600258228112586横断e1実証)
- [63. 組織モデルから実Provider・Commandへ：DB選択と二つのABAを別々に検収する（2026-11-05、#2860/#2862/#2853/#2854/#2822横断、採用前）](#63-組織モデルから実providercommandへdb選択と二つのabaを別々に検収する2026-11-0528602862285328542822横断採用前)
- [64. 組織Profileの凝集Bundleと未利用モジュールの非干渉：Source選択・Capability・Build含有・実行資格を分ける（2026-11-05、#951/#1130/#2600横断）](#64-組織profileの凝集bundleと未利用モジュールの非干渉source選択capabilitybuild含有実行資格を分ける2026-11-0595111302600横断)
- [65. 組織Case移管の実行前条件は『チェックがある』ではなく『必須チェックが揃っている』（2026-11-06、#1130/#1129/#2564/#1174/#2882横断、採用前）](#65-組織case移管の実行前条件はチェックがあるではなく必須チェックが揃っている2026-11-0611301129256411742882横断採用前)
- [66. 組織Caseを横断System Compositionの受入へ接続する：必要条件Closure・時間・Role・Plugin・DB移行（2026-11-06、採用前）](#66-組織caseを横断system-compositionの受入へ接続する必要条件closure時間roleplugindb移行2026-11-06採用前)
- [67. 組織再編時の未決事項・判断・責任引継ぎ：直接Relationと実体化Relation、歴史的判断と現在資格（2026-11-06、採用前）](#67-組織再編時の未決事項判断責任引継ぎ直接relationと実体化relation歴史的判断と現在資格2026-11-06採用前)
- [68. 実Provider Readへの接続を最初の製品受入とする：Source・Context・Claim・独立Expected（2026-11-06、採用前）](#68-実provider-readへの接続を最初の製品受入とするsourcecontextclaim独立expected2026-11-06採用前)
- [69. 組織分割・統合時の業務責任：後継組織、未決案件、実行資格の非自動継承（2026-11-06、採用前）](#69-組織分割統合時の業務責任後継組織未決案件実行資格の非自動継承2026-11-06採用前)
- [70. 組織モデリングとマルチテナントの一体設計：共有する意味と独立する分離保証（2026-11-06、採用前）](#70-組織モデリングとマルチテナントの一体設計共有する意味と独立する分離保証2026-11-06採用前)

## 55. 組織TransitionのWhat-ifを独立世界として扱う：採用世界・提案差分・Rule評価・実Effectを混同しない（2026-11-03、組織AI/Capacity/SHO/EKI横断、採用前）

### 55.1 組織AIは「提案の可視化」と「実際の発令」を一工程にしない

TEI上の組織/Capacity Planningを、コアに組み込まれた例外的なEntityではなく**標準Data/Relation/Rule/Function/Projectionを組み立てた標準Application**として提供する。生成AIの提案・シミュレーションは可視化とレビューを助けるが、Ownerの意味受理・組織の改編発令・Host Grant/実Effectは別である。特に、**組織の遷移計画と、個々のPerson/Position/Membership/Case Responsibility/Capacity/Grantの遷移は一致しない**。

分析上の最小試行単位は `BaselineRef + ProposalDelta + Valid/Known Cut + Rule/Measure/Capacity Revision + Read Qualification + Consumer Projection` とする（正式API/DSL/schema決定ではない）。`BaselineRef`は既存Accepted Source/Meaningへの参照であり、提案で直接上書きしない。`ProposalDelta`は独立した仮想変更で、単なる将来日時を`validAt`に設定した実Source状態でもない。`What-if`の評価は独立世界の**Simulation Claim**であり、通常の取引・操作・承認資格とは別段階。

| 何を変えるか | 試行に含める | 自動継承してはいけない |
| --- | --- | --- |
| 組織・構造 | D1→D1a/D1b、Org IDとsuccessor候補、適用時点/Source | 同一Org ID・既存配賦・Capacities・責任業務の完了 |
| 所属と在任 | A1/A2の終了、新A1new/A2newの作成、既存A3配賦変更 | Person IDの重複加算、Occupancy⇒Membership、旧Action Target |
| 資源/Capacity | 部門FTE供給と別Sourceの収容上限/要員スキル/時点 | FTE=同時稼働可能人数、部門Capacityの無条件承継 |
| 業務責任/統制 | Q1など進行中Caseの移管候補、単一/共同責任RuleのOwner選択 | successor relationからCase責任・代理承認・Grantへ飛躍 |
| 公開と実行 | Preview/差分/Reason/Rule衝突/SHO計画案、Commit後観測 | Preview成功≠Owner承認≠現在Grant≠実書込/発令≠Completed |

**シミュレーションの「安全」**は成功を意味しない。制約を満たすかどうかの限定試算と、その判定に不足するSource/Field/Read Witness/Owner Ruleを別々に説明する。組織全Dataの特殊ACLは設けない。保護が必要な個別項目や対外開示は既存Disclosure契約で処理する。

### 55.2 二つの反例世界と独立期待値

基礎はmain統合済み`org-synthetic-r7`のR1 cut（2027-06-15 valid、2027-07-01 known）：A1=P1/D1/100、A2=P2/D1/60、A3=P2/D2/40、A4=P3/D2/100。Personは3、Relation occurrenceは4、FTEはD1 1.6+D2 1.4=3.0、試験用CapacityはD1 1.8、D2 1.6。正式なCapacity業務Ruleではない。

**Trial T-A（配賦計画）**：A2を終了し、**既存**A3を40→100へ変更する仮想差分。新結果はD1 1.0、D2 2.0、全体3.0、Person3、現役Membership occurrence3。試験用のD2収容値1.6に対し**0.4超過**する。試験用Capacityを2.2へ緩める別案なら計算上は満たすが、Capacity Source改版をOwnerが承認した根拠は**存在しない**。P2のPosition Occupancy O1や旧D1担当Case Q1はこの配賦変更から自動移管されない。

**Trial T-B（組織分割計画）**：D1をD1a/D1bへ分割しA1/A2を終了、新しいA1new=P1/D1a/100、A2new=P2/D1b/60とする。全体FTEは3.0、人は3、所属occurrenceは4だが旧D1と後継のIDは別。新D1a/D1bのCapacityは試験データに**未設定**である。旧D1のCapacity 1.8を勝手に相続させた「適合」は`unverified`とし、受理済みのFTE限定比較Bridgeがない限り旧D1/新D1a+D1bの集計比較を断言しない。Case Q1の責任先や人員・Grantも不変のまま**移管未決**として表示する。

**二つの世界に共通**：Baselineのsource byteは不変、複数Trial間でDeltaが混入せず、`sourceRevision / valid-at / known-at / RuleRevision`が変わったTrialは再評価・Rebaseを求める。R1計画をR2の遡及訂正後へ自動適用しない。ScenarioのSource referenceを既にAccepted Sourceへ昇格させない。旧A2のAction Intentは、個々の実世界の現行Relation occurrenceと発令時点へ再束縛しなければならない。

### 55.3 実装したE0 Pressureと証拠境界

独立[Draft #2779](https://github.com/hat47x/tei-platform/pull/2779)の`reference/org-semantic-views/verify-transition-simulation.mjs`に**TS-01〜20**を追加。既存合成`source-fixture.mjs`をimportし、Fixtureを改変せず仮想Deltaだけを別世界で検証する。Base/Split/ReallocateのPerson・Membership・Capacity、提案の独立、Rule version/Source time不一致、空・部分観測、Position/Case非継承、明示Bridge、Effect/Grant未発生を対照する。

- **局所実測**：既存Fixture Blob `d66f29505389f2096e9b825ba4f5e2d799d607d4`を読み、同じcut選別・20テスト本体をV8互換Runnerで実行して**20/20 PASS**。これを実TEI Native/ProviderやNode CIと称しない。
- **CI接続**：既存のexact-head Node合成Workflowに当該テストとblob記録を追加。新PRの固定HEADに紐付くActionsの完了/ログを確認して初めてCI PASSと呼ぶ。既に成功した#2655/#2681の異なるfixed HEADを#2779へ流用しない。
- **現実の受入資格**：TEI Runtime上のSimulation一般API、新World複製モデル、差分永続化、Resource Scheduling Engine、組織発令Worker、Host Grant制御、外部DB保存/原子性は**まだ設計・実装を受理していない**。Node合成の`complete`/`cohort`は試験仮定であり実Provider Witnessではない。

### 55.4 統合の依存順序（#2586/#1119の既存Gateを維持）

1. **E1の現物を契約化**：#2681の固定合格Sourceと実Operation Surfaceの意味を保持しつつ、`.tei`の通常Attribute（validFrom/knownFrom）をBitemporal Engineの実装と誤認しない。Org/Member/Occupancy/PositionのIDを型/Source/Relationとして独立に扱い、抽象Simulation用の新Core型や新Parserを追加しない。
2. **E2の一固定Trialへ橋渡し**：#2586、#2387、#2506、#2628、#2624の既存Query/Context/実Read資格にT-A/T-Bの**同じIndependent Expected**を渡す。現実のReadでPerson/Relationの選択、Allocation/Capacity Field、Scope/cohort、time cut/Rule版を再現し、動的Rule Footprint/Negative dependency/部分Dataを検査する。既存Native WorkspaceはSchema/operationのみなので、実レコードをロードしたふりをしない。
3. **E3のPreview/SHOへ投影**：標準Studio/SHOの既存ProjectionにBaseline/Scenario/Delta/Unverified/Rule説明を分け、R1公開済み文書・現在のAccepted World・what-if図を同一正本の別Projectionとして示す。生成AIは根拠と未確定点を提示できるがOwner承認を代行したとは扱わない。表示済みの失効とDirty Patch保護は§52を適用する。
4. **E4の発令・Effect**：業務Ownerが移管の規則・対象・発効日を受理した場合に限り、新しい**実Intent/Request**を現行Provider/Hostへ束縛し、必要なGrant・SoD・実Target・最終post-image・receipt・独立Readを再検証。Simulation Plan IDを直接write API/authorization tokenとして使わない。複数Provider/途中失敗は保証された単位だけでCommitを語る（#2598/#1129/#1174）。
5. **資源コントローラへの汎化**：EKI等がCPU/GPU/Memory/Node資源を共同管理する場合も、TEIはモデル・依存・可視化・予測シミュレーションを提供できる。しかし**資源予約の現物観測・Node実制御・Authority・Failure Recovery**は当該Controller/外部HostのOwner契約に属する。FTE容量をCPU数量・Quotaの意味へ無断一般化しない。独自TEI Host/中央組織Registryや第二Auth/Workflow Engineを足さない。

**採否票**：Trial/Baseline Source+Meaning/Rule+Role Pin/valid+known/Delta+Proposal Revision/Field・Row Read qualification/Constraint owner+scope/Projection+SHO revision/Owner acceptance status/Action intent+target+grant+effect+receipt/Independent Expected+Runner+fixed SHA。欠ける項目は「未知」として説明し、豊富なメタ情報を全利用者が手で必須入力する方式へはしない。

**未決**：業務別Rule・承継Bridge・Case移管・兼務・Capacity意味、提案の評価モデル・受理資格、実RDB/Providerコントロール、実Studio/SHO/外部Host試験。今回のE0合成・E1 read-only Local Nativeの成功と、組織再編の本番運用・実発令の受理は明確に別である。

### 55.5 CI fixed-head 追加実測（E0の範囲）

2026-11-03 09:03Z実行の[PR #2779 Actions #41607867473](https://github.com/hat47x/tei-platform/actions/runs/41607867473)は、fixed HEAD `e51a7bb692177c0a50daf7686649da530f5e1a0d`に対し**completed/success**。Node **v22.16.0**、`verify.mjs`の**27 checks PASS**、`node --test`の**225/225 PASS・fail 0**（そのうち新規TS-01〜20の20件）をログから確認。今回の新SourceのBlobは`3b314fef6d19a98bb5f55400dc69335687f2676f`、利用した共通Fixture Blobは`d66f29505389f2096e9b825ba4f5e2d799d607d4`。Workflowのexact-head照合・試験後cleanもsuccessful。旧「V8局所PASSのみ／CI未確認」は記録時点の状態であり、本節の新しい固定版の実測を優先する。

**ただし、この合計252 checksを製品横断252件と呼ばない。** 27は別Reference検査、225はNode合成テストであり、同じRunnerで成功した局所E0のみ。PR #2681の実Go E1は別固定Source/別Run、#2779に実TEI Native・SQL・Provider/DB・Studio/SHO・Host・Owner受理の証拠はない。#1119のP0 DB/Owner-write優先や既存Gateを変えない。

## 56. 組織E2にSQLを必須化しない：宣言済みData/Relationから実Function Data Contextへ（2026-11-03、#1126/#2622/#2506/#2586との横断受入案）

### 56.1 既存実装を照合した決定：Data Modelは直接宣言が正本、SQL Queryは利用側の手段

- **実Authoringの正本入口**：[PR #2681](https://github.com/hat47x/tei-platform/pull/2681)の`reference/org-headless-workspace/semantic/organization/model.tei`は`Person`、`OrgUnit`、`Membership`、`Position`、`Occupancy`を`data`で直接宣言する。所属/在任は別DataのRelation occurrenceであり、SQL/DDLを逆解釈してEntityを作る方式ではない。Membershipの物理`persist`と`primary-key`は別の保存契約。現状の`validFrom`/`knownFrom`は**単なるAttribute**であり、Bitemporal評価の実装ではない。
- **実Surfaceの限界**：main `internal/operations/surface.go`の`SurfaceWorkspace`は実Loader/Source Index/Worldを読み、`DeriveOperationSurface`へ渡し、`worldFingerprint`/`modelRevision`を付与する。Surface自身の`effect=read-only`および`AuthorityLimits`は実読取や実行権限を表さない。#2681 fixed-head CI成功は**E1: native Model→read-only OperationSurface/Artifacts**に限る。
- **既存Query入口の限界**：mainの`internal/query/model.go`で現行`EmbeddedSQL`はNative SQL＋`Inputs`＋`ResultColumns`を持つ。`internal/syntax/query_authoring.go`はSQL本文/fileを構文処理し、`internal/query/derived.go`の`DeriveFromAnalysis`はSQL Analyzer結果からスコープ/Lineage/RelationalIRを作る。SQL由来`FieldID`はTEI Semantic IDではない。**この実装が存在することから、標準Relation Traversalが既に動作するとは言えない**。
- **表示入口の限界**：main `internal/applicationview/browse.go`の`BuildBrowse`は`Pattern.Query`から`EmbeddedSQL.ResultColumns`をSemantic Attribute/表示項目へ解決する**read-only projection**。#2679の`query.input`↔`filter.parameter`の型検証とHTMLへの表示は実装済みでも、Data Contextを実Providerから取得してQueryを実行した証拠ではない。

これらは二者択一ではない。TEIの**業務/データ正本は直接宣言**、通常の関連データ取得は**既存Data/Relationに基づくData OperationsとFunctionごとの明示Mapping**を主経路とし、集約/複雑な結合/DB特有演算などにはQuery（TEI Query/Native SQL）を補助として利用する。**QueryにSQLが現在実装されていることを理由に、ドメイン専門家へ普段からSQLを強制しない**。Relationを根拠にQuery候補・Planを自動導出することは可能でも、無制限な暗黙Fetchは認めない。何を取得するかはFunctionの宣言がOwnerで、Studioは補完/診断を提供する。

### 56.2 E2の最初の一往復を固定：Read Planが先、SQL形式は後

既存`.tei`モデルを更新する前に、次の**実製品受入対象**を限定する。

`org_view`が`organization.membership`をRelation occurrence IDで取得し、Function Data Contextが必要な`membership_id/person_id/org_unit_id/allocation`、`person`・`unit`の参照関係、`validAt/knownAt`の必要条件を**明示して指定**する。実Providerは要求と実Readを別のEvidenceとして返す。現在の`.tei`の有効/認知日時はAttributeのみのため、cut条件の意味・実SQL生成/Provider pushdownを **まだ実装済みと扱わない**。

同じSource/Meaning/Role Pin/Query・Mapping/Read sessionに対し、固定したA1〜A4、P1〜P3、D1/D2、配賦100/60/40/100、容量D1=180/D2=160を外部DB実レコードとして登録した試験を実行できた場合にのみE2の評価へ進む。**現在のNative WorkspaceにはSchema・Read Operation宣言しかなく、試験データは登録されていない**。現実のProvider接続が不足する場合、独立合成E0の値を貼り付けたデモでE2 PASSとは報告しない。

提案するTrial（例示ID、採用API名ではない）：

| Trial | 同一入力での差分 | 独立Expectedと必要観測 | 成立させてはいけないClaim |
| --- | --- | --- | --- |
| ORG-E2-01 | 元A1〜A4をMembership ID単位で取得 | 4 occurrence、3 distinct Persons、D1=160、D2=140、全体300のbasis-points。実readした4行と必要4 FieldのWitness | `Person=4`、`JOIN行数=実体件数` |
| ORG-E2-02 | D1でRelation/filterを選択 | A1/A2のみ。条件に使う`org_unit_id`は出力に隠れても依存 | D1の0件/全員数をpartialで確定 |
| ORG-E2-03 | Person P2をAnchorとした二所属 | A2/D1とA3/D2の2 occurrence、Personは一人 | 1 PersonだからRelation一つ、A2= A3 |
| ORG-E2-04 | `Membership→Person`と`Membership→OrgUnit`を追う | それぞれ明示Relationのtarget/foreign-keyのみ。Source側1のcardinalityが全Person側の所属1件を意味しない | Occupancy⇒Membership、未宣言Relationの自動Fetch |
| ORG-E2-05 | A2のAllocation Fieldだけ非観測／observed NULL／0の3世界 | Membership ID一覧は維持可能。FTEはunknown/Owner NULL policy/zeroを区別 | `not-requested=NULL=0` |
| ORG-E2-06 | Rowset partial 1ページ、または0件の不明Cohort | 限定的正のWitnessのみ保持。全体count・NOT EXISTS・Capacityはunverified | 不明0件から「組織不存在」 |
| ORG-E2-07 | knownAtのR1→R2遡及訂正（同validAt） | R1/R2の旧公開と現行評価を別Claim/Result Slice。Query/Providerで時点実装がないならNOT RUN | SQL/Attribute名があればbitemporal対応済み |
| ORG-E2-08 | WHERE/ORDER/EXISTSの非出力Field・依存Ruleを変更 | 変更が出力列不変でも結果資格は再評価。Source/Queryの必要Footprintと実Read Witnessの不一致を説明 | 出力の等しさから同じDependency/取得 |
| ORG-E2-09 | D1→D1a/D1bのWhat-if overlay | BaselineとProposalの別Slice/Source資格、旧Capacity未継承。実DB変更なし | Simulation PASSからOwner Acceptance/Grant/Effect |
| ORG-E2-10 | 旧A2を画面選択後、同じP2のA3／新A2newが候補に現れる | 別Relation occurrence/Context epoch/期待版を維持、Dirty Patchは無断消去しない | 任意の同一Personへ書込Targetを付替え |

**SQLはE2-01〜04の正本生成手段でない**。既存実Providerが標準Relationの読取り/自動Relation Traversalをまだ提供しない場合は、そのGapを#2622/#1127へ返し、具体的なProvider実装を最小化する。いきなり`query { sql postgres ... }`をAuthoring前提としてORG標準モデルを変えない。ただし比較・調査用の明示Native SQLが必要なら、Query Source/Dialect/Schema/Analyzer版・実Executionを別契約として評価する。

### 56.3 物理取得の「実行された」という証拠を最小化する

同一Trialの記録は **(a)要請されたData/Field/Relation/Scope**、**(b)実Providerがアクセスした物理対象・Field・行集合/ページ・Route・Read Session**、**(c)結果として返したResult Slice・粒度・Version**、**(d)Consumer/Ruleが実際に使った依存**を分ける。Providerに実Read Witness APIがない場合は「witness unknown」を正直に保持し、Source/Mapping一致や出力一致で代理証明しない。秘密Field/外部Sourceの読む/見せる権利も、通常Dataの利用や現在の書込Grantとは異なる。

特にE2-01の`D1/D2 FTE合計`は、同一Cohortで四つの所属occurrenceとAllocation値の観測が必要。観測可能性の一部が欠けた場合、Member一覧のL0表示は可能でも`capacity satisfied` Claimはできない。Field例の`allocation`は試験用basis pointsであり、業務の配賦単位/有効時点/丸め/労働契約を受理したわけではない。

### 56.4 受入計画とOwner

1. **E1固定証拠**：#2681 fixed HEAD `8efe0d351a244b57fefd00b498a5b47136619ac5`、Actions #41580077197の`go test`・`validate`・`operations`・`artifacts`成功を入力資格とする。ここを変更したら元CIを流用しない。
2. **実Data Ops優先のE2受入**：#2622/#1127はRelation path→物理Mapping→Provider readの具体入口を調査。#2506はFunctionの明示要請とContext Result Sliceを担当。#2628/#2611は実Route/Read Witness/多重Mapping、#2387はQueryによる依存、#2635は非出力Query Footprintの照合。#2586は同一Source/一Attemptの端から端の消費を束ね、個別Provider/Loader実装を二重に所有しない。
3. **E3/E4は引継ぎのみ**：#2497/#2631/SHOはBaseline/Proposal/Publishedと編集逆射影、#2582は変化後の用途相対再資格、#2598/#1174は現在Request/Host/Effectを別受理する。#2779（合成TS Node）と#2681（E1 Go）は**別試行の成功**であり、E2〜E4達成ではない。
4. **試験失敗時の停止**：実Relation Data Ops不在→`NOT RUN: relation-path-producer-unavailable`、実Provider/DB未接続→`NOT RUN: provider-unavailable`、Query解析実Producer未特定→`NOT RUN: sql-worker-unavailable`、必要Field/Rowset/Cohort不明→`unverified`、Meaning Owner未受理→`not accepted`。Errorを成功やfalseへ丸めない。#1119の既存P0-a/P0-b実DB/Owner-write Gateを変えない。

**扱わない**：新Domain Core、SQLから組織Dataを逆生成する新正本、Go固有構文を日常DSLへ強制すること、第二Query/Context/Host/Proof/Authorization Engine、通常の組織Dataに対する専用ACL、外部Authoritative Sourceの勝手な受理。受入票は既存Evidence/ID/Revisionへの参照で構成し、巨大な全機能共通DTOを導入しない。

**本節の証拠境界**：既存Go/Nodeのfixed-head CI成功とmain code読取にもとづく**設計・Gap判定のみ**。本節でORG-E2-01〜10の実Query／実Provider／実DB／Studio／SHO／Hostを起動してはいない。別のToolchainでのSQL解析・実データ取得成功を推測しない。

## 57. 組織Domain ProfileとAI支援によるPlugin接続（2026-11-03、採用前）

企業が「兼務あり、指揮命令系統で承認、所属はHR正本、AD/Entraで認証、来年度の改組を事前表示」と説明するだけで、生成AIが標準Data/Relation/RuleとProvider・Pluginの適合候補を選択する設計案。組織ごとに新しいCore/Host/Registryを作らず、既存契約のパラメータ化を優先する。

**独立する設定軸**：組織の安定IDと法人Scope、指揮命令/原価/プロジェクト等の型付き階層（単一/複数親・循環・再帰Path）、Person/Membership/Position/Principalの区別、validAt/knownAt/組織全体公表Revision/個別所属Revision、属性・RelationごとのSource of Record、Provider Readの完全性、業務Rule/承認経路、表示/Simulation/Effect。

**連携境界**：SAML/OIDCは認証Assertion、AD/LDAP/GraphはDirectory読取り、SCIMはUser/Group同期の候補、HRは業務所属の正本候補。GroupやManagerをOrgUnit・実行Grantへ自動変換しない。外部IDはIssuer/Tenant等を含めて照合し、同名・メール一致によるPerson統合を避ける。

**Harness側の手順**：自然言語の制約→既存Command/Contract/Provider発見→候補Parameter/依存/版の照合→曖昧性・取得不足の診断→構造/Source差分Preview→独立Expected→Owner受理→実Host/Provider認可と実Effect。mainの `tei commands`・`plugin-lock`・`plugin-resolve`・`plugin-runtime-plan`は読取り用の既存入口であり、組織Fittingを実装済みとみなさない。未実装の `tei org fit` 等をSkillから呼ばない。#2605のProduct SkillとTAI SK-02の独立H2/H3比較を再利用する。

**最小反例とOwner**：階層循環/複数経路、将来発効と遡及訂正、HR/IdP属性競合、削除/部分同期、同Contract複数Provider、Grant失効、Proposalと業務Commitの差を#2510/#2681/#2779に割り付ける。組織意味#2386、Plugin契約#951、Function Read#2506/#2622、Harness Skill#2605、実Effect#1119/#1174。実CLI・IdP/SCIM接続・E2E・正式Profile採用はNOT RUN。

### 57.1 階層と時点の契約を分割する

階層は単一のparent列やGraphレイアウトではなく、型付きRelationの集合として扱う。指揮命令、予算・原価、地理、プロジェクト、法人支配は別の辺種とし、各辺にはSource/Target、Occurrence ID、valid期間、必要ならrecorded期間と公表Revisionを束縛する。単一親を要する辺種で二重親や循環を検出する一方、兼務やGraph上の複数経路まで一律に拒否しない。

再帰Queryの結果は「到達Node」「使用した辺Occurrence」「到達Path」を区別。A→B→C、A→Cという二経路が存在しても、同一Cへの到達を一回に集約した表示と、複数経路を保持すべき業務判断は別。Pathの重複、循環、深さ制限、取得途中失敗を診断し、上限到達を末端到達と判定しない。Treeに一つの親を選ぶ場合も、本務・優先度はOwnerが定めたPreferenceがあるときだけ使用する。

時間のパラメータは、①業務上の有効時点 validAt、②当時把握できていた記録時点 knownAt、③全体改組の公表版、④個別所属・職位・RelationのRevision、⑤Source/Provider Readの版、に分ける。組織全体の公表と個々の辞令の発効が食い違う場合、Profileは優先規則の候補を提示し、未受理なら曖昧と診断する。古い時点の組織図と現在の認可を混同しない。

**受入反例**：同じ部門名でStable IDが別、A→B→Aの所属変更、未来発効の改組を過去のknownAtで照会、取得できなかった下位部門を0件とする、異なるSource時点のRelationをつないで存在しないPathを生成する。これらを既存#2510/#2779 Corpusへ割当て、単純な現在木Profileに不要な履歴表を強制しない。

### 57.2 認証・Directory・HR・業務権限の接続

Providerの役割を、Authentication Assertion Reader（SAML/OIDC）、Directory Reader（AD/LDAP/Microsoft Graph）、Provisioning Sync（SCIMなど）、業務上のPerson/Membership/Approval Resolverへ分ける。SAMLはAttributeを運べるものの、それだけで将来・過去を含む組織正本を提供しない。SCIM Enterprise Userのorganization/department/managerは有用な初期候補だが、OrgUnitの同一性・指揮命令関係・実行権限の証明ではない。

外部Identityは認証発行者・Tenant/Directory・外部IDの組で照合し、OIDCではiss+subを基本にする。SAML NameIDはそのFormatと永続性・対象SPの性質を踏まえて扱う。AD/Graph側は当該DirectoryのStable Object IDをProvider依存のIdentityとして保持。メールアドレス・氏名・従業員番号や再利用される部署コードを暗黙のUniversal Keyとしない。退職・再雇用や複数アカウントのCrosswalkは候補を記録し、必要ならOwner確認する。

属性単位でSource of Recordを指定する。例えば「HR=雇用・所属・辞令の有効日」「Directory=ログインAccount・Group」「TEIアプリ=案件担当」「外部Host=今回の実行許可」。差分同期は初期Full Syncとdelta、cursorの期限・無効化、tombstone、ページ欠落、更新順不同、権限不足、外部ソースの訂正を別診断にする。同期成功は業務上の全所属・全時点を取得した保証ではない。

実Plugin接続時はConnectorの必要Read Scope/Context、許可されたDisclosure、Data Ownerと運用Owner、Error/Unknown、版・契約fingerprintを識別する。取得認証情報・署名情報・Secretを生成AIの文脈へ移さず、許された構造メタデータと必要最低限の証拠を渡す。ログイン済み・Group所属はBusiness Actionの許可ではない。

### 57.3 AI HarnessのFitting作業票と最小受入

**入力**：企業の説明文、利用目的、公開可能なSource/Connectorメタデータ、解決対象Workspace。Agentは必要なパラメータを「確定」「推定候補」「未確認」に分ける。すべての専門Facetを顧客に質問するのではなく、標準Profileで決まる部分は既定値を提案し、意味やAuthorityに影響する分岐だけ追加確認する。

**配線作業票**：①既存Contract/Provider/Environmentを発見、②Organization ProfileのHierarchy/Time/Identity/Sync/Policy/Projectionの要求を型付きInput/Outputへ対応、③Service Contract ID/Version/Fingerprint、Provider Conformance、Scope/Effect/FailureとPlugin/Role Pinの閉包を照合、④選択が複数・不足・衝突なら理由つきで停止、⑤Source/意味/依存/表示差分をPreview、⑥独立Expectedで正負試験、⑦Owner意味受理と実Host Grant/Effectを別に審査する。

現mainの `tei commands` は選抜read-only Catalogであり、`plugin-lock`、`plugin-resolve`、`plugin-runtime-plan` は既存の観察・計画入口。これらから新しい組織Pluginの自動選択・導入・設定適用を完了したと推定しない。新規Fittingコマンドや外部Harness用Toolは既存機能の不足を確認した後の設計候補とする。#2607のProduct Skillはread-only調査で再利用し、#2605・TAI SK-02でSkillの実ロード有無、Tool-only対Skill＋Toolの比較適格、作業時間・Token・誤ったSource/権限主張を検査する。TAI自体はTEI組織モデルの実行依存にしない。

**段階**：P0 既存CLIとNative組織E1の正確な機能棚卸し→P1 単一階層・兼務・未来版の標準Profileを小例で比較→P2 AIがPlugin配線候補を出すread-only実Harness試験→P3 実Directory/HR Providerの現在ReadとRow/Field/Relation完全性→P4 必要な企業だけOwnerが承認した改組・更新を実Provider/HostのCommit/Receiptへ接続。正しい既存Host権限を満たすまではP4へ進まない。

**回帰条件**：単純企業に不要Pluginを強制しない、Hierarchy循環と多重経路を区別する、valid/known/公表版を混ぜない、同名Accountの誤同定を拒否する、Sync部分0件を不存在としない、複数Provider候補・Plugin版ドリフトを診断する、Groupから自動Grantを与えない、Simulationを実Commitに昇格しない。これは計画であり、新しいCLI/Skill/Plugin/IdP連携・本番適合・Owner受理はNOT RUN。

### 57.4 PluginパラメータをAIが誤配線しないための契約（提案）

**パラメータの説明もDataとして扱う**。各Parameterには、論理名、意味Roleと対象Subject/Relation kind、型/多重度/既定値、選択可能な値、他Parameterへの依存、Source/Owner、Source Revision、秘密/開示範囲、未設定時の振る舞い、否定例、互換性条件を持たせる候補。AIに渡すのは許可されたDescriptorと観測結果の要約であって、Directoryの認証情報・保護対象者の実データではない。

**Contract側の別記録**：Required/Provided Data・Relation/Query/Operation、Version/Fingerprint、Provider/Environment Binding、read/write Effect、Failure/Unknown、Source Provenance、Conformance Evidence、実行側が要求するScope。これは#951の既存Service Contract拡張範囲で評価し、組織用の第二Plugin Registryを作らない。Parameterを設定できてもProviderが存在しない、異なるSource Owner、時点を扱えない、Conformance未確認なら「配線候補」に止める。

**AI支援の出力形式**は「採用する標準Profile＋必要なAdapter」「Parameterの値／出典／推定・確定」「Contract/Provider選択とConflict」「Previewで変わるModel/Relation/Source」「必要なOwner質問」「実験・未実行の境界」の六面を基本にする。明示的なWrite Intentがない限り候補を保存せず、適用時にはSource版CAS・差分と現在Authorityを再確認する。モデルの元DSL/Markdown糖衣記法は通常Saveで保持し、Formatは独立操作とする。

### 57.5 人が入力する内容を最小にする利用体験

利用者は次のように依頼する想定：「指揮命令は単一の上司系統。兼務はできる。来年4月の改組を事前に確認したい。社員の所属は人事DB、ログインはEntra。組織の下位部署まで承認対象に含めたい。」

AIの初回応答は構築済み宣言ではなく、(a)単一のcommand階層＋兼務可能なMembership、(b)validAtと公表Revを使うFuture Preview、(c)HR所属とEntra Principalの属性別Connector候補、(d)下位部署の再帰Pathと承認Ruleの別Binding、(e)Owner確認が必要な「兼務先も承認するか」「組織改編を遡及訂正するか」、を提示する。標準部品で十分ならそれ以上の手入力を要求しない。

適合性テストでは同じ組織Worldに対し、設定を一つだけ変えた場合のSource差分／生成差分／Previewと、変更すべきでない属性や権限の不変を独立Expectedで比較する。導入工数はPlugin選択数でなく、必要な質問数、手修正数、独立Test成功率、実Tool呼出とToken/時間、誤配線/誤権限の発生で評価する。最初の実Harness試行は公開合成Sourceのみで、秘密情報や実運用のIdP資格を前提にしない。

## 58. 組織によるレコード可視性・参照専用を広域設定する：再帰Relation、例外、実Host認可を別契約にする（2026-11-03、#2386／Plugin横断、採用前）

### 58.1 要件の読み替え：通常Dataを特別保護しないが、必要なApplicationでは広域Policyを一元化する

組織Dataそのものは標準Data/Relationとして通常利用できる。一方、個々の業務Recordの`ownerOrg`／`handlingOrg`／`projectOrg`等との関係を辿って、**指定した業務Data群に対し組織関係由来の可視性・参照専用の要件を一括適用**したい企業はある。これは§57のOrganization Profile／Pluginが選択可能な**用途別Policy Binding**として扱う。特殊な全組織ACLや第二Hostを標準機能として強制しない。

基本UXの想定は「特定のData/用途にOrganization Ruleを広く有効化し、業務上の例外だけ明示する」。設定はStudioで一か所に見えるようにし、各Data/Function/Query/ConsumerがどのRule・Organization軸・Source/Role版・例外の影響を受けるかをImpactとして展開できるようにする。ただし、**『適用対象から除外したRecord』＝『全員に公開』ではない**。これは当該Policyに対する`not-applicable`だけであり、残るHost/ProviderのRead/Disclosure/書込権限判定を通す。公開許可は別の明示的な業務・Host判断を要する。

### 58.2 設定を直交する独立契約に分ける

| 契約／設定項目 | 何を決めるか | 勝手に補完しないもの |
| --- | --- | --- |
| 適用範囲／Behavior | どのData型・Function/ConsumerのRecord/操作に、表示制限・参照のみ・特定操作可を適用するか | 全組織Data・全Applicationへの暗黙一括ACL |
| Record→Org Relation Binding | Recordの責任Org・取扱Orgなど対象Relation occurrenceと必要Field/Join path、粒度・時点・Source | 列名やUI表示・Person所属からの推測 |
| 対象Organization axis | command／budget／project等の型付き辺、起点Org、下位方向、有効/認知時点、選択版 | 階層名称が似た別軸・複数親の暗黙権限継承 |
| Principal/Grant入力 | 現在の認証Principal、対象Scope、Hostから確認できたRead/Operation Grantと有効期間 | HR Membership/Directory Group/Role名から新Grant生成 |
| 多重Org/階層のRule | Recordに複数Orgがある場合のany/all、単一親が必要かDAG可か、循環・越境・上限処理 | 未受理のany、無制限に他Tenantへ到達 |
| 規則の合成・例外 | 明示Deny、Read-only化、特定Policyの適用除外、複数Ruleの優先、理由/Owner/有効期間 | `exclude`を許可、`read-only`を全外部開示許可、例外を時点無関係に継続 |
| 物理Enforcement | Provider/外部Hostで必要なRead・Count・検索・書込経路に適用する条件と実Witness | TEIのPreview/Filter/Nodeの合成PASSから本番防御成立 |
| Consumer・鮮度 | UI、SHO、AI、レポート、Batch等の実消費対象と開示/キャッシュ/表示済み資格 | 同じRecord表示や同じRole名から現在開示/実行許可 |

**Policyを定義することと実際にアクセスを制限できることは別**。TEIは業務のScope Rule候補と型付きBinding・診断・生成可能なPolicy Projectionを担えるが、認可決定・Provider行制限・現在のGrant検証は利用する既存Host/専門Providerが実施する。Providerが効率的・完全な行制限を実装できない場合、ブラウザーに全件を読み込んだ後に隠す方式で代用しない。各Query/Report/Export/Batch経路を拒否または未対応として明示する。

### 58.3 指揮命令の再帰パスは組織上の到達を表すだけ

Record R1の取扱OrgがL1で、PolicyがD1以下のcommand階層に限定するとき、D1→L1の存在は**Organization Scopeの候補**である。R1の現在Readを許可するには、Recordの取扱Relation、現在Principal、Host Grant、他Policy、Read Routeを別に評価する。本人がD1所属、L1の上司、Directory GroupのMemberであるという事実だけからRead Grantを導出しない。

**グラフの反例**：H→D1→L2とH→S→L2の二経路があれば「到達Node L2は一つ、Pathは二つ」と数える。厳密な単一親Profileなら多重親を診断するが、明示DAGを選んだProfileでは構造としては保持できる。別軸のD1→B（budget）はcommand配下へ含めない。L1→D1の循環、深さ制限、権限/同期不足で未取得の子、Tenant外のXへの辺は、到達不能の証明として扱わない。異なるSource/knownAtの辺を連結して存在しない一つの組織Pathを構築しない。

**時間**：例示valid=2027-06-15、known=2027-07-01ではD1→L2が到達可能だが、known=07-03の遡及訂正でvalid=06-15の辺が除外される。H起点なら別のH→S→L2が残る場合もある。階層の到達は`root/axis/validAt/knownAt/Source-Graph Revision`の組に相対的であり、表示済み・キャッシュ・Queryの非出力Filter/EXISTSも再資格化する。ただし**現在Grant**は歴史組織のas-ofに巻き戻さない。

### 58.4 一括適用と除外は「Policyの適用」と「効果」を分ける

採用前の参照用判定：

| 事象 | 組織Policy候補 | その先の必要条件 |
| --- | --- | --- |
| Scope内、標準Read | `eligible-for-read`の候補 | 実Host/Providerの現在Read許可・他Policy・実行時点 |
| Scope外・必要Collection完全 | `deny-candidate`（対象Ruleに限る） | 実HostとのBinding／全RouteでEnforcement |
| Relation/階層/Fieldが部分取得 | `unverified` | 安全な実行・開示は拒否/延期、Queryの実Readで補完 |
| 指定Recordをread-onlyにする | Read候補は保つがUpdate候補を除く | 実Host側の現在Readと別のUpdate/Effect検証 |
| 指定RecordをPolicy対象から外す | `not-applicable-to-this-policy` | **他Rule/Hostの判定に戻す。一般公開・Update許可ではない** |
| Record固有の明示Deny | 当該Ruleの適用範囲内ではDenyが優先候補 | 他Ruleで覆す自動Allowを作らない |
| Tenantを越えるLink/不明ID | 不整合/未解決としてReject/Diagnosis | 例外的越境が必要ならOwner/Hostが別Contract受理 |
| 同じRecordの複数Org link | 明示受理したany/all、Owner Ruleに従う | 「兼務＝anyが当然」ではない。関係集合の完全性を確認 |

通常の`Data Model`はあくまで通常Data。Policyの適用対象が未設定のDataへ、Org Linked Ruleを自動的に掛けない。一方、対象Recordでは**複数経路**（一覧・詳細・Query・外部API・Report・集計・検索・キャッシュ・Export・AI/SHO）から条件がすり抜けないことを、実Provider/Hostと消費先で立証する。表示後にJavaScriptで行を消すことだけでは防御にならない。ページング/全件数/存在判定/集約/NOT EXISTS/非表示列の読取りは特に別試験を要する。

**例外とRule優先のOwner判断**：広域Default→用途/Record例外とするとき、`exclude`がどの一つのPolicyからの除外か、他Policy・個別Deny・上位Hostの許可がどう合成されるかを明示する。保守的な拒否優先を検証候補とするが、既存HostのPolicy Engineの組成規則をTEIが勝手に上書きしない。特別保護されたFieldの取扱いも別Contractであり、`read-only`は情報開示が広がる根拠ではない。

### 58.5 標準Data Operations・Studio・Function Data Contextと接続する順序

1. **Meaning/Plugin**（#2386/#951/#2619/#2510）：Organization Profileが標準Hierarchy Relation/Record→Org link/Rule Parameterを宣言し、AIは「特定Data型で一括有効」「一部Recordは参照専用」「特定Recordは適用除外」を提案/差分表示する。原Source/Role/Plugin VersionとOwner承認を固定する。新Core enumや第二Permission Registryは作らない。
2. **明示Context**（#2506/#1126/#2622）：Functionが必要なRelation path/Field/Scope/Consumerを明示。Hierarchy traversalは複数経路、循環、時点、未知Readを扱い、無宣言Fetchや列名による近道を行わない。通常ReadのData Operationsと物理Enforcement契約を分離する。
3. **Query/実Provider**（#2387/#2635/#2628/#2611）：WHERE/ORDER/EXISTS/NOT EXISTSやRowsetの完全性、Providerの実Read Witness、Policy施行対象、paging/count/aggregationの実結果を同じRead attemptで観測。Provider別にRDB RLS・API Filter・専用Host Boundary等の既存方式への実現適合を比較。適用できないRouteを黙って通さない。
4. **Consumer**（#2582/#2631/#2516/SHO）：Studioには「広域Rule・例外・依存対象の影響一覧」を統合表示できる候補を持たせる。現在表示と過去公開SHOの版を分け、Read可能だがUpdate不可と未検証を誤認させない。AI用文脈へのSecret/特別保護Field/非許可Recordの露出、診断文や件数からの漏れも別検証する。
5. **実Action**（#2598/#1174/#1129）：read-only候補をUpdate/Unlink/承認Actionに変換しない。Owner承認、現在Principal/Grant、実Target/Context epoch/Version、Effect Receipt/独立post-imageで資格を検証する。既存外部Hostの認可を尊重する。
6. **EKI連携の限界**：EKIがジョブとしてTEIのRead/Reportを配置する場合、ジョブPrincipal/Delegationと利用Dataの実Read/Disclosure許可を最新資格で照合し、過去のOrg階層やJob割当てからGrantを生成しない。TEIはJob構成・業務意味、EKIは配置・再試行・リードタイム/予算最適化、実Provider/Hostは最終Access/Effectを所有。再試行時も失効済Grant/Sourceを再利用しない。

### 58.6 実行可能なE0 PressureとE2/E4への不足証拠

[独立Draft #2781](https://github.com/hat47x/tei-platform/pull/2781)に`reference/org-semantic-views/verify-transitive-record-policy.mjs`の**VP-01〜30**を作成。単純Hierarchyだけでなくtyped Axis/DAG/複数Path/Cycle/Depth/Tenant、record-link完全性、any/all、global Policyの対象Data Kind、read-only・exclusion・deny、valid/known訂正、Source/Policy/Grant Epoch、ExportとPage/Countの非証明を検証する。**最初のV8互換Runnerの局所30/30 PASS**は合成E0のみで、Node exact-headの合格は別確認。Workflowへ新スクリプトのBlob/Node Testを追加した。ここでの`synthetic-host-candidate`は**架空の入力だけで実Host認可の成功証拠ではない**。

実製品での受入反例（新機構の採用前）：

| Trial | 実際に必要な試験 | 受入失敗・保留条件 |
| --- | --- | --- |
| ORG-SEC-E2-01 | 同一DataでPolicy ON/OFF、Org配下1件・別Scope1件の実Provider取得 | Policy ONでもRDB/APIが全件返す、UIでだけ隠す |
| ORG-SEC-E2-02 | 同じPolicyでList/Detail/Count/Page/Filter/Join/Report/Exportの実Read | 未対応Routeからの行/件数漏洩、非表示依存の誤利用 |
| ORG-SEC-E2-03 | 二所属・多重Path・循環・複数親・partial同期 | 同一Recordの二重加算・無限走査・partial0件を未所属確定 |
| ORG-SEC-E2-04 | Read-only例外、Update/Unlinkの実Request | View表示成功からWrite/Effectを許可 |
| ORG-SEC-E2-05 | Policy適用除外のRecordと他Policy/Host Denyが共存 | `exclude`からpublic/allow/bypassを生成 |
| ORG-SEC-E2-06 | valid/known/Policy/Grant/Role版と既表示Cacheの変化 | 昨日のPermission/Sourceから現行Readを許可 |
| ORG-SEC-E2-07 | Tenant外の同名Org/Directory Group/未知External ID | Scope/Identityを跨いで許可、受理ないCrosswalk |
| ORG-SEC-E2-08 | SHO/AI/Batch/API/別Providerへの開示とRead Witness | 画面に出ない非許可RecordやSecret/件数を渡す |
| ORG-SEC-E4-09 | 実HostのGrant/Principal/SoD、Commit/Receipt/post-image | 合成Policy Eligibleを実行許可・確定成功として記録 |

**受入票**：Source/Policy/Plugin/Owner Revision、Data Kind/Record→Org Relation pathとOccurrence、axis/root/valid/known、Host Principal/Grant Scope/Epoch、例外の適用対象と優先Rule、Provider actual read＋施行点、Query/Consumer/Cache/Count/Disclosure、候補Read/Writeと実Host判定、試験Runner/HEADとOwner採否。既存Evidence参照で構成し、巨大な共通Policy DTO/Policy Engineを先行導入しない。

**停止線**：現在の#2681 E1 Native、#2779 E0 Transition、#2781 E0 Visibilityは別World/Run。これらの成功を実RLS/DB Enforcement、外部API/Host/Studio/SHO、正式Owner Meaning受理や製品E2Eへ昇格しない。実Provider内の制約を観測できない場合は`NOT RUN: enforcement-unavailable`、部分同期/権限不明は`unverified`、Owner未判断のPolicy Priority/any/all/例外は`not accepted`として扱う。実装は#1119の既存P0-a/P0-b/Owner-write優先を維持する。

### 58.7 合成E0の実Node fixed-head証拠

[Draft PR #2781](https://github.com/hat47x/tei-platform/pull/2781)のfixed HEAD `88f3e3e2e1a2352fa53625732f465fb2b8b07761`に対する[Actions #41632269936](https://github.com/hat47x/tei-platform/actions/runs/41632269936)は**completed/success**。Node v22.16.0、`verify.mjs`の**27 checks PASS**と`node --test`**235/235 PASS・fail 0**、新規VP-01〜30全成功、Source Blob `bdc4e63649fa3e728c8293fef55b43a0d278b1c1`をログから確認した。jobのexact-head照合／clean-before-afterもsuccess。本文§58.6の「V8局所のみ／Node未確認」はPR作成当時の履歴であり、現在の合成E0実測は本節で更新する。

これは`org-synthetic-r7`を含む**Node合成Referenceのみ**の235件＋別27 checksである。前回の[Draft #2779](https://github.com/hat47x/tei-platform/pull/2779)は別HEAD・別ブランチなので、TS 20件をこの235件に上乗せして「同一Runで255件成功」としない。実TEI Plugin/Role Policy、物理RDB RLS・API/Host Enforcement・Directory、秘密情報・実Disclosure、改編Agent/Studio/SHO、Owner Rule受理は引き続き**NOT RUN/未受理**。重要なセキュリティ要件についてE0成功だけから安全性を主張しない。

### 58.8 Scope/Axis/Policy版のHost Binding反例と最終E0実測

[PR #2781](https://github.com/hat47x/tei-platform/pull/2781)へ、当初30件に**VP-31〜33の3件**を追加した。**同じPrincipalとRead actionでも、Host側に現在受理されているScope Root・Hierarchy Axis・発行時Policy Revisionが候補と異なれば、Policy Eligibleを実HostのRead/Update許可へ昇格しない**という境界を固定する。特に、利用者またはAIが設定D1をHへ拡張しただけで旧D1 Grantを流用しない、`command`のGrantを`budget`へ転用しない、Policy `p-r1`のBindingを`p-r2`の根拠にしない、の三反例である。これは旧Hostの認可機構を作り直す案ではなく、既存Host/Providerへ渡すBinding/Version Fenceの必要条件。

固定HEAD `565a260403445556bb088f0433a53760fdcddda7`に対する[Node Actions #41632981999](https://github.com/hat47x/tei-platform/actions/runs/41632981999)は**completed/success**。ログ上のNode **v22.16.0**、`verify.mjs`**27 checks PASS**、`node --test`**238/238 PASS・fail 0**（VP-01〜33全成功）、Source Blob `9cb39f44a9eb55be51c3e56cc1cb19bbf16c4e8d`を確認した。exact-head/cleanもjob step success。§58.7の235件は**以前のHEADの履歴**であり、現HEADの資格は本節による。実Provider Enforcementや実Host Grantのテストを実施したものではない。

**最優先の実製品負例**：一つのData recordが下位Orgに属し、Org Policyの範囲をD1→Hへ変更する操作、Role軸`command`→`budget`の変更、Owner Policy版変更の各場合に、同じ既表示RecordやCache/Query/Batchの旧Read Grantを使えないことを、当該Provider/Hostの**実施行点**で確認する。合成モデル中の`hostSimulation`は現在Grant実証ではない。#1119実DB/Effect/Ownerの優先を維持する。

## 59. 現物TEIでRecord→OrgUnitを保持する：構造関係からPolicy/Grantを生成しない（2026-11-03、§58のE0から実Native E1への限定接続）

### 59.1 今回追加した実現物と成立させる主張

[PR #2681](https://github.com/hat47x/tei-platform/pull/2681)の既存`reference/org-headless-workspace`に`organization.case_record`を**通常のData**として加え、`case_id`と`handling_unit_id`から、明示`relation handlingUnit to organization.org_unit one`を表現した。これは§58の`Record→OrgUnit`の最小出典となる。同一Workspaceの既存`Person/OrgUnit/Membership/Position/Occupancy`、read-only Application、MembershipのPersistence mappingは保持する。`CaseRecord`にはあえて新しい物理Persistence mapping・Application CRUD・Policy/Grantを宣言しない。

`internal/operations/org_headless_characterization_test.go`に`TestOrgHeadlessCaseRelationDoesNotAuthorizeReadOrWrite`を追加。実TEI `workspace.Load`からDataが残るか、Relationのtarget`organization.org_unit`とSource/Target Semantic AttributeのKeyが正確に保持されるか、`SurfaceWorkspace`がCaseの操作・Effect・Bindingを自動生成しないかを検査する。これにより次の**否定的な実装契約**がテスト可能になる。

- `CaseRecord.handlingUnit`という**構造上の参照が成立する**ことと、D1以下という**Scopeの計算資格**、当該Recordの**可視性**、現在Principalに対する**実Host Grant**、実Providerの**Row Filter Enforcement**は別。
- `Membership`/旧(validFrom, knownFrom)は業務所属/時間の出典候補であって、Login Principal・Role・権限・現在Sessionの同一性を保証しない。
- `case_record`にPersistence/Operation bindingがない現在のWorkspaceで、構造Relationの追加だけを理由にCaseの`list/read/update`を導出しない。実Providerへ読みに行く設定も未受理である。

**証拠の状態**：新規`.tei`モデル／Go Native characterization／README差分はPR #2681へ保存。更新済みfixed HEADのGitHub Actions結果は**別途確認してから**この節へ追記する。先の#2681 HEAD`8efe0d35...`のGo CI PASSは**変更前**のE1履歴であり、新版の試験結果と混同しない。#2781 VP-01〜33 Node実行は**独立したE0合成世界**であり、今回のGo Testを実Host Securityや実DB Policy enforcementへ昇格しない。

### 59.2 直交させた最小責務と、E2の具体的接合

| 所有者／契約 | 今回の実現物で成立する範囲 | E2〜E4への不足 |
| --- | --- | --- |
| #1126／#2386：構造・業務意味 | 実`.tei`のCase→OrgUnit Relation ID・明示Key、Membershipと別Data | 業務Ownerが`handlingUnit`を可視性根拠として受理する条件、複数Org link/時点 |
| #951／#2619：Profile・Policy Binding | Node E0に既定Policy・read-only/exception/denyの反例、実TEIには通常のRelation | Plugin選択とContract版、Function/Consumerへの適用範囲・相互優先順位 |
| #2622／#2506：実Data取得 | CaseRecordのRelation Pathを正本として参照可能な構造 | 明示Function Mapping→Provider Binding→実Read Witness/Result Slice、必須Field/Rowset/Cohort |
| #2387／#2635：Queryと否定依存 | 既存Query Analyzer/DerivedIRと非出力Field依存の素材 | 実Source/SQL Worker/Schema/Dialect/Query版、負のPath/0件/Predicate/Count/Page |
| #2628／#2611：実Read/施行点 | E0で例外/Partialを検討済み | DB/API/Hostが非許可行を**取得・返却・集計・外部送出しない**実観測。多Provider経路 |
| #2516／#2582／#2631：Consumer・鮮度 | E0で役割/時点/Root/Axis改版を分ける | 実Studio/SHO/AIの資料/表示/開示資格・旧Cache撤回 |
| #2598／#1174／#1119：実Action/Effect | E1はread-only・write Bindingなし | 現行GrantとIntent/Target/Scope/Effect/Receipt、実DB統合と独立Post-image |

**次の最小E2試行**は、既存Case→OrgUnit Relationを実Providerが辿るかという単一の実Query／Function Readで開始し、正常1件／Scope外1件／0件complete／Read partial／同じRecordのPolicy除外・read-onlyを、同一Source/Policy/Role+Consumerの固定Versionで比較する。**UIで後から行を消すのは不合格**とし、Providerまたは既存Hostがどの時点・どのRead Routeで行フィルタを施行したかを要求する。実施行点がない場合は`NOT RUN: enforcement-unavailable`と明示し、合成Nodeで補完しない。

**優先順位**：本件は現行#1119 P0-a/P0-bのDB/Effect Gateを変更しない。独自TEI Host・組織専用ACL/Policy Engine・新Core固定Data・自動的なSQL逆生成を増やさず、既存のData/Relation/Provider/Host契約へ必要な証拠を還流する。Ownerの広域Policy適用・個別例外・実開示の意味はまだ採用前。

### 59.3 最新Native E1の実測とArtifact completeを区別

[PR #2681](https://github.com/hat47x/tei-platform/pull/2681)の更新HEAD `a2110f4a8e8cfa60a2f2c57c1de4a84d75c5bcec`に対する[Native Actions #41640612514](https://github.com/hat47x/tei-platform/actions/runs/41640612514)は**completed/success**（job `native-org-workspace`）。Linux/amd64 Go **1.26.10**、exact source SHA checkout/clean、`go test ./internal/operations -run '^TestOrgHeadless' -count=1`（追加のCase→OrgUnit関係負例を含む）、実`tei validate`、実`tei operations`、実`tei artifacts`、別Python Reader、試験後cleanが成功した。

**重要な独立出力**：Artifact Readerは`findings=0, complete=False`を記録した。テスト/Artifact出力は成功だが、**Artifact Manifestがcompleteという意味ではない**。独立Readerが断定したのは、入力Revision/項目Digest/Rule fingerprint/Operation Surfaceが相互対応するという限定事項であり、全Target生成・Consumer実受領・本番配布の完了ではない。生成物完全性は#1163/#2604の既存契約へ返す。

この成功が証明するのは、**実TEI構文でRecord→OrgUnitの関係を正しく保存し、未BindingのRecordに無根拠なOperation/Grantを導出しない**ことまで。#2781の合成VP Rule、組織Policyの実用、実DB/Provider enforcement、Read/Write Host Grant、UI/SHO/AI非開示、業務Owner受理は未実証。特に実RLS/テナント隔離・非許可Recordの不流出はSecurity要件であり、このGo E1で安全性を主張しない。

## 60. 表示後の組織・Policy・Grant変更：後着ResponseとConsumer資格を現在に束縛する（2026-11-03、#2582/#2506/#2516/#2631横断、採用前）

### 60.1 有効だった表示を、現在も有効な表示と混同しない

§58のOrg Linked Record Policyと§59の実TEI`CaseRecord → OrgUnit`が成立しても、**既に画面へ表示済みのレコードが、組織異動・Grant失効・再取得・検索条件改版の後に保持できるとは限らない**。前回の`Read OK`は、後刻の`Commit to visible state`を許可したことにならない。また同じRecord IDが再表示されても、親選択、Function Context、Read Cohort、可視性の根拠が異なれば**同じ現在資格ではない**。

- **生成・取得時**：Source（Path/Revisionを含む）／Accepted Meaning／Role Pin／Query非出力依存／Record→Org Relation／Hierarchy root+axis／valid+known cut／Provider Route+Read Cohort／現在Principal・Tenant・Grant epoch／Function selection epochを明示したRequestを作る。
- **受信・表示直前**：古いRequestのResult Sliceが現在のSource・Policy・Role・Grant・選択・Read範囲に適格か再照合する。未知・部分取得・Provider失敗や可視性/開示資格不明を`正常0件`に置換しない。現在のProvider/Hostが必要なReadを強制できないRouteは**拒否/未対応**とする。
- **変更発生時**：影響を受ける既表示行・Cache・検索候補・集計・診断・Operation候補・AI Tool/SHO Export準備物を**用途ごとに再資格化**する。不要な全体再計算は避けるが、依存閉包が不明なら`影響なし`としない。古いResponseの後着を現在の画面やCUIへコミットしない。
- **未保存編集**：編集Patchの存在と現在の保存許可は別。GrantやParent/Recordが失効したら、機密でない未保存Patchは**隔離された編集下書き**として残す候補だが、古いRequest TargetやSource版で自動送信しない。隔離状態自体の読取資格・保存場所・寿命も別に確認する。機密Patchを「保護されたから安全」と無証拠に保持しない。
- **外部へ既に送出済み**：以前に正当に取得した画面の撮影・Download・受信済みAI/SHO資料を**事後に完全消去できるとは主張しない**。できるのは後続のアクセス／アプリ管理下のCache・画面・今後の開示の制限、必要な通知・訂正/監査である。取り消せない既知情報と、将来の利用資格は別管理する。

### 60.2 同じRecordと見える世界でも、保持可能性は異なる

| Trial | 観測・変更 | 独立Expected |
| --- | --- | --- |
| ORG-VE-01 | D1のCase 1件を現行Policy/Grantで読取 | 実Provider/Hostで適格Readを確認できた場合に限り当該Consumerへ反映。候補Ruleだけでは不可 |
| ORG-VE-02 | 画面表示後、Policy `p-r1→p-r2`またはRead Grant失効 | 影響する表示/Cache/候補を再資格化。発生前に合法Download済の外部コピーの完全消去は主張しない |
| ORG-VE-03 | 旧GrantのRead要求が遅れて到着、画面は既にp-r2 | 旧応答を現在表示へ戻さない。元レコードが同じIDでも失効 |
| ORG-VE-04 | 親選択A→B→A、Record IDと表示値が再一致 | selection epoch/Context epochが異なれば、A時代のRequestを復活させない |
| ORG-VE-05 | root D1→H、axis command→budget、Principal/Tenant/Grant変更 | 旧Grantを広いScope・別軸・別Principalへ無断流用しない |
| ORG-VE-06 | 未要求Field/partial Rowset/Provider unavailable/0件 | 正常な空集合・完全FTE/NOT EXISTSへ変換しない |
| ORG-VE-07 | UI listはRead候補だがCount・Export・SHO/AIは別用途 | 既表示資格を件数、外部開示、実Update、Batchへ転用しない |
| ORG-VE-08 | WHERE/ORDER/EXISTS非表示Field・Provider cohort・Source locator改版 | 表示が同一でも依存/取得資格を再評価。モデル移動/再束縛で旧出典を無断維持しない |
| ORG-VE-09 | Grant失効中に未保存Patchが存在 | 失効版でSubmitしない。Patch保護・隔離の可否はHost/Studio契約で別確認 |
| ORG-VE-10 | 表示の色・幅のみ変更（Meaning/Policy/Grant/Readは不変） | 該当表示の構築は変わっても、独立したData Read Claimまで一律失効させない |

**意味上の重要な違い**：履歴組織図の`validAt/knownAt`を過去に戻しても、現在のRead/Disclosure Grantを過去へ戻せない。合法に公開した過去資料の正本再現と、現在その資料を開示してよいかは別判定である。

### 60.3 合成Referenceの位置と実試験の停止線

[Draft #2781](https://github.com/hat47x/tei-platform/pull/2781)の新`verify-visibility-epoch.mjs`に**VE-01〜20**を実装、既存exact-head Node Suiteへ接続。作成直後のV8互換局所実行は**20/20 PASS**。固定HEAD native Node CIは**別確認**しなければならない。これは閉じた合成`synthetic-provider-observed`と架空Permitによる状態の差を検査するだけで、実ProviderやOS/Host認可の証拠ではない。前PR HEADのVP-01〜33 Node成功も新版へ無条件転用しない。

実E3以降への追加の最小受入票：実`.tei`のCase/Policy/Meaning/Role Pin／起点選択と現在Epoch／Provider Route+物理Read/Enforcement Witness+Rowset/Field/Cohort／非表示Query依存／Host Grant root+axis+policy version+principal+tenant+action／受信時点と表示コミット時点の二照合／表示・DOM/a11y・Cache・Count/診断・SHO/AIへの実開示と不可逆コピー／未保存Patch／操作Intentと独立Effect Receipt。**一つの実Run**で、旧Read応答が変更後に到着する負例を、現物Bytes・独立Expectedを使って評価する。

Ownerは#2582（再資格化とDependency）、#2506（Context/Selection）、#2516（用途別開示）、#2631（Studio/表示）、#2622/#2628（Provider実Read）、#2598（Intent/現在Target）、#1174（実Effect）。新しいReactive Broker/第二Source・Host・Policy Engine/専用ACLを追加しない。**新しい結合テストを未実施なら`NOT RUN`、Policy Owner採否未決なら`not accepted`、物理Read/Enforcement witness不足なら`unverified`**を保持する。

### 60.4 現固定HEAD Node CI記録

[Draft #2781](https://github.com/hat47x/tei-platform/pull/2781)のfixed HEAD `77ac2f3e49394aa8742c39181168607d8e3aff77`に対する[Actions #41641623522](https://github.com/hat47x/tei-platform/actions/runs/41641623522)はcompleted/success。Node v22.16.0、`verify.mjs` 27 checks PASS、`node --test` **258/258 PASS（fail 0）**。新規VE-01〜20の成功、Source Blob `93cfbe4146904c2d8c3c613c4a67bae6ecb0e340`、fixed-head/cleanをログで確認。前HEADの結果を混同しない。

これは**合成E0限定**の成功で、実TEI Provider RLS、Hostの認可、Studio/SHO/AI実開示、Owner受理は未実証。別PR #2779のTSを同一Runに足さない。

## 61. 同じ組織意味でもSource原文が変わる：Read/Policy/Consumer資格の選択的再確認（2026-11-04、Source Index/Org E1/外部Import/AI-firstテスト横断）

### 61.1 実Go Characterization：同じWorldは同じSourceではない

[PR #2681](https://github.com/hat47x/tei-platform/pull/2681)の実`.tei`組織Workspaceを複写し、`semantic/organization/model.tei`の末尾に**コメントだけ**を追加した。現mainの`sourceindex.ModelRevision`は管理Sourceの**path+raw byte fingerprint**を集める一方、`operations.SurfaceWorkspace`の`WorldFingerprint`は正規化された意味モデルに由来する。これらは異なる検収列であり、どちらか片方では現在の出典・実行資格を証明しない。

同一Goテスト`TestOrgHeadlessSourceByteEditPreservesWorldButChangesModelRevision`が、実`workspace.Load`／Source Index／read-only OperationSurfaceを使用して、(a) **WorldFingerprint同一**、(b) **ModelRevision相違**、(c) **Operation集合同一**、(d) **Effectはread-only、Host Authorityなし**を同時に検査。[PR HEAD `c3695ffccdcea115d8445505552b3ae0777f782c`](https://github.com/hat47x/tei-platform/pull/2681)に対する[GitHub Actions #41786879258](https://github.com/hat47x/tei-platform/actions/runs/41786879258)は**completed/success**。Go **1.26.10/Linux**、focused `go test ./internal/operations -run '^TestOrgHeadless' -count=1`、実`tei validate/operations/artifacts`と独立Readerが成功した。Artifactは別判定で`findings=0, complete=False`のまま。

独立[PR #2801](https://github.com/hat47x/tei-platform/pull/2801)では、別ケースとして**外部Importを後から再解決して得たraw byteは初回Consumer Loadの消費byte Witnessではない**ことを実Goで示している。これらは同じSource改訂を対象とした同一Runではなく、証拠を合算しない。

### 61.2 正しい再利用単位は一律無効化でも一律許可でもない

| 対象 | コメントだけの改訂／意味World同一で再利用候補となるもの | 再確認を省略できないもの |
| --- | --- | --- |
| Data/Relation/Operation構造 | SourceごとのParse結果・必要Operator/Role版が適合する範囲で正規化Worldや同じOperationの**計算結果** | `ModelRevision`・Source occurrence・Locator・Source span・引用根拠の最新性 |
| 組織Policyの適用 | 同じRule意味／Scope構造からの限定**候補**を再計算せず保持できる可能性 | Owner受理したPolicy版・Scope root/axis/valid/known・本当に実消費したSource・現在Principal/Grant。旧OfferをGrantに昇格しない |
| Function Context/Provider Read | 同一Query/Footprint/Context/Read Cohortであると証明できる場合だけ既存Result Sliceの用途相対再利用を検討 | Row+Fieldの実Read完全性、Predicate/否定依存、Route、Provider Permission、後着Responseの現在資格 |
| Studio/SHO/AI | 不変の構造や計算値のread-only表示は用途別資格で再利用候補 | 引用のSource URL/Path/Span、Display/Disclosure資格、診断文・ログ・AI JSONに載せる秘匿原文 |
| Build/Artifact/Job | 意味生成の再実行省略と、Source非依存Artifactの再利用は**別々の可能性** | 現在の実Build Input・Toolchain・Generator・全member・実Consumer受領・Job/Host Receipt。旧`complete=False`を補完しない |

注意すべき両方向の誤りは、(1) `WorldFingerprint`が同じなので**古いSource/Grant/開示が有効**と結論すること、(2) `ModelRevision`が変わったので**業務意味も変更され、全Dataを必ず再取得**とすること。失効判定は#2600のSource/Meaning/Rule/Artifact/Consumerの各依存と既存Host認可に戻す。新しい共通`isFresh`一値や全域再許可のAPIを導入しない。

### 61.3 AI-firstテスト足場と一Attempt E2への引継ぎ

#2811/#2813のAI追加テストには、**期待値が先に固定された一対の変更**を最初の入力として渡す。ORG-SR-01（元Source）とORG-SR-02（コメントのみ変更）で、独立Expectedは`World同一 / ModelRevision相違 / Operation同一 / 実権限不明`。自動生成されたExpectedをActualで上書きしない。追加反例：`Source path移動`、`意味Role/Relation target変更`、`外部Source再解決`、`A→B→A`、`Provider cohort/Policy/Grant改版`、`required Source rootの未探索・空集合`。それぞれ別の入力・Source選択・独立Expectedを要し、今回成功した1つのコメント試験と同じ保証を持つと見なさない。

実Sourceの観測・ParsingとAI入力への開示は別。#2812の内部raw Witnessを**新しい公開APIとして自動転送しない**。Import結果から秘密原文をStudio/SHO/AIへ勝手に出さない。AIが増やせるのは隔離されたテスト候補であり、Ownerの意味受理、Source正本、Current Grant、固定Coverage分母を無断更新しない。実E2では`CaseRecord→OrgUnit`の構造Sourceと実Provider Requestの引継ぎを**同一Attemptで**記録し、Scope内/外、Read-only、Policy除外だがHost Deny、部分取得、後着Responseの負例を一つの固定Provider/Functionへ適用する。Provider実施行点がない場合は`NOT RUN: enforcement-unavailable`。

**判定**：今回の**E1 Native Goは完了**、外部Source Importの別PR Go負例は独立局所実証、**E2実Provider/Host Enforcement・E3 Studio/SHO/AI実受領・E4 Commit/Receipt/業務Owner意味受理は未完**。#1119の実PostgreSQL/Owner-write P0を優先し、第二Source Store、Policy Engine、Query Runtime、TEI独自Hostを追加しない。

## 62. Source・World・Operation三者の同値性は別：移動・ABA・関係多重度の実Go負例（2026-11-04、#2600/#2582/#2811/#2586横断、E1実証）

### 62.1 実Sourceを使った3つの追加負例

既存[PR #2681](https://github.com/hat47x/tei-platform/pull/2681)の実`.tei` Workspace（Person/OrgUnit/Membership/Position/Occupancy/CaseRecord、read-only Membership Mapping）に、前節§61のコメント変更に加え**3つのFocused Go Test**を追加した。現CoreのWorld/ModelRevision/OperationSurfaceをそのまま使用し、独自Semantic Resolverや模擬Coreを作らない。

| ID・変更 | 独立Expected | 契約上の含意 |
| --- | --- | --- |
| ORG-SR-MOVE：`semantic/organization/model.tei`の同byteファイル名変更 | `WorldFingerprint(A)=WorldFingerprint(B)`、`ModelRevision(A)≠ModelRevision(B)`、Operation集合同じ | 内容・意味が等しくてもSource Locator/Span/引用を旧参照へ固定できない。ファイル移動を業務Meaning改訂とはしない |
| ORG-SR-ABA：同じSourceへコメント付加してから元byteへ復帰 | `ModelRevision(A)≠ModelRevision(B)`、`ModelRevision(A)=ModelRevision(C)`。World・Operationは同じ | Source state hashは時系列Event IDではない。中間Bが存在しなかった／Grantが失効しなかった証拠にならない |
| ORG-SEM-REL：CaseRecordの`handlingUnit` cardinality `one→many` | **Source revisionとWorld fingerprintは変化**するが、現在`org_view`のMembership Operation集合は同じ | 同じOperation ID/JSONやManifest結果は、Case→OrgUnit Relationに依存するFunction/Policyの意味互換性を保証しない |

旧ORG-SR-COMMENT（§61）は`Source変更/World同じ/Operation同じ`。**同じ操作集合でも意味が変化する**という新ORG-SEM-RELを加えたことで、Source→World→Operationを直列の単純な同値条件へ潰せないことを実Goで反証した。

[HEAD `a36ca136957284a9af1dadc3fe3b40940d2f3269`](https://github.com/hat47x/tei-platform/pull/2681)で、[Native Actions #41849999230](https://github.com/hat47x/tei-platform/actions/runs/41849999230)は**completed/success**。Go **1.26.10/Linux**、`go test ./internal/operations -run '^TestOrgHeadless' -count=1`（既存4＋追加3＝**計7テスト**）、実`tei validate/operations/artifacts`、別JSON Reader、exact candidate HEAD/cleanが成功。Artifact Readerは`findings=0, complete=False`なので、全Target/Consumer受領の証拠とはしない。PR #2681は**open・未統合**であり、main全体の最新健康状態/製品正式受理は別で確認する。

### 62.2 依存再資格化の判定順：最小の差分で十分な範囲を止める

**正規化World同値は、意味計算結果の再利用候補条件であってRead/Action許可ではない**。例えば、単なるSource移動で計算結果を全面再作成する必要は通常ないが、SHOの原典リンク、StudioのSelection→Source逆追跡、Alias/Import Locatorは再解決を要する。一方、Case Relationの多重度変更では、Membership CRUDが無変化でも**Caseを取るQuery、Record→Orgの可視性Policy、Actor Resolution、Row/Join grain、件数/NOT EXISTS、SHO/AIの説明**を再資格化しなければならない。

**A→B→Aで守るべき線**：現在のraw byte SHAがAに戻った事実から、途中のSource変更・配布/撤回・Host Grant revocation・外部開示・Consumerの遅延Replyを観測したとは推論できない。同じfinal hashは**現在の内容同一性**の証拠には使えるが、時系列履歴の完全性ではない。必要なら既存Source受理/Read Attempt/Host Receiptで**実際に観測されたepochと出来事**を別票で持つ。全Sourceに新しいGlobal Event Registryを強制しない。

**限定Scopeの再利用条件**（既存#2600/#2582/#2516に接続、正式schema未採用）：

| Consumer/計算 | Source Move | A→B→A | Relation one→many |
| --- | --- | --- | --- |
| Parser/Worldの計算 | 意味同じなら再利用候補 | A/Cの内容同一は可。ただしBの履歴不明 | 関係Cardinalityに依存する意味/Rule/Queryは失効 |
| Source Citation/Import | Locatorを再解決、必要byte Witness確認 | 古いPath/Span/Revisionの現行性を再確認 | Cardinality説明/出典/Owner Meaningを再受理 |
| UI/SHO/AIの既表示値 | 値の表示と出典の現在性を分ける | 古いResponseを現在表示へ自動再投入しない | 同じ行が見えても粒度・Relation/Policy依存を再評価 |
| 権限・Provider実Read | 現在Grant/Route/Row Field Witnessは独立 | Grant復活をhash一致で推論しない | 実施行Scope・Join/Count/Export/Read Cohortを確認 |
| Build/Artifact | 実Builderの消費Source/Member/Generator/Toolchainに従う | 実消費Attempt/選択閉包とArtifact資格は独立 | 関係依存する生成物/テストの選択的再構築を要求 |

### 62.3 「テスト件数」ではなく変化の識別力をAI-firstへ渡す

#2811/#2813/#2514のAI-first足場に、**先に固定するExpectedと故障注入対照**として4件を渡す。例：`same operations→same meaning`とする偽のキャッシュ/RuleをORG-SEM-RELが検出すること、`same final Source hash→no intermediate events`とする推論をORG-SR-ABAが拒否すること、`file moved→Meaning changed`の過剰失効をORG-SR-MOVEが検出すること。各ケースは元の実`.tei`と現存Go Loaderを使い、AIが生成した予想Outputを独立Oracleに採用しない。まだ自動生成AIをこのGoテストに接続した訳ではなく、既知Mutant検出率/独立Coverageは**NOT RUN**。

#2586の次の一固定E2試行では、実`CaseRecord.handlingUnit`の変化をFunction Contextの必要Relation pathとGranularity/Query`EXISTS/COUNT`/Provider Routeの実取得に結ぶ。CaseRecordのPersistence/実Provider Requestの入口が未接続なら、合成VP/VEを実RLSの代替とせず`NOT RUN: enforcement-unavailable`として#2622/#2628のOwnerへ戻す。

**非採用**：第二組織Schema・新Source Event DB・第二Query/Cache/Policy/Host Engine、Owner判断を伴わない自動Hierarchy変換、全Consumer一斉失効。実E2 Provider・実Host・Studio/SHO/AI開示、業務Owner受理は未実施。#1119 P0-a/P0-bの実DB/Owner-writeのGateを維持する。

## 63. 組織モデルから実Provider・Commandへ：DB選択と二つのABAを別々に検収する（2026-11-05、#2860/#2862/#2853/#2854/#2822横断、採用前）

### 63.1 11月5日の新しい実装証拠／未接続部分

- **E1 組織モデル実装**：[PR #2681](https://github.com/hat47x/tei-platform/pull/2681)の実`.tei` Data/Relation（Membership/Occupancy/CaseRecord→OrgUnit）とread-only Membership Operation。fixed HEAD `a36ca136957284a9af1dadc3fe3b40940d2f3269`の[Native Go Actions #41849999230](https://github.com/hat47x/tei-platform/actions/runs/41849999230)は成功。Source Move／ABA／Case Relation `one→many`で、`WorldFingerprint`・`ModelRevision`・Operation IDの一致条件が異なると実証。ただしCaseRecordのPersistence/Provider Read・SQL Query・Function Data Contextを通したE2試験は無い。
- **実PostgreSQLの実行境界（別Function）**：main統合済み[PR #2852](https://github.com/hat47x/tei-platform/pull/2852)は`internal/command`のLifecycle（dispatched/observed/unknown）、[PR #2853](https://github.com/hat47x/tei-platform/pull/2853)は製品Invoker＋Lifecycle＋実PostgreSQL CAS、応答喪失→unknown→同Attempt再送拒否→takeover→独立Readをopt-in DBで実証。これらは**sales/order系の別Source/別世界**であり、組織PolicyやCase引継ぎを実証したわけではない。
- **ABAの実DB負例（別Run）**：main統合済み[PR #2854](https://github.com/hat47x/tei-platform/pull/2854)は値A→B→A復帰のあと、新Idempotency Keyによる更新が再適用され得ることを実PostgreSQLで確認した。これは§62で実Go Source A→B→Aを行った場合の`ModelRevision(A)=ModelRevision(C)`と**似た失効問題**だが、前者はDB行・Command、後者はSource byte。Receipt・Owner・防止方法を同一視しない。
- **DB別Native SQL選択（計画）**：[Draft #2862](https://github.com/hat47x/tei-platform/pull/2862)は既存`environment.DatabaseInstance`／`ApplicationDatabaseBinding`、`QueryContract`／`ContractQuerySQLRealization`、`query.EmbeddedSQL`と2way SQLの適合を検討。選択したDB Provider、専用SQL、共通SQL、行方不明・Unsupportedの優先/拒否はまだ**契約・実Provider・二DB比較が未受理**。Doma等の知見は候補でありSQLからTEI Data/Relationを逆生成しない。
- **自己記述RoleとSource入場（計画＋限定Go）**：[Draft #2860](https://github.com/hat47x/tei-platform/pull/2860)は既存Workspace/Go Semantic Parserへ限定接続したが、Roleの独立意味受理・完全なSource closure・Type/Operator/Provider資格は未証明。#2822/#2823の「空Workspaceでもvalidate成功／std Catalogだけで非0」の負例を組織受入へ適用する。

**決定**：再利用するのは既存のData/Relation、Data Operations、Query Contract/Provider、Command Lifecycle/Effect Receipt。これらを**同じ組織Function一Attemptでつないだという主張はまだ行わない**。一個の成功したGo/DB Testを別PRへ横流ししない。

### 63.2 普段の業務ReadはRelation-first、特殊QueryだけDB別選択

**業務表現の原則**：CaseRecordが`handlingUnit`という**宣言済みRelation**を使い、Function Data Contextが`case_id`、`handling_unit_id`、必要なPerson/Org情報、軸・起点・時点・Field/Rowsetの要求を明示する。標準Data Operationsで取得できるならSQLはユーザーに要求しない。Studioは業務名で候補/不足を知らせる。下位のDB AliasやSQLファイル名は日常DSLの必須記述ではない。

**Native SQLが必要な場合だけ**、同じQuery Contractに対して固定した`Data/DB Alias → Environment DatabaseInstance → Provider →（明示選択済みSQL Realization）→ Query実行`の経路を利用する候補。Provider名をテーブル名から推測しない。通常SQLがない/専用SQLが失効した/対象DBが違うときに、結果の似た別SQLや共通SQLへ**黙ってfallbackしない**。Fallbackを認めるか、どのVersion/Schema/Capabilityで認めるかは#2862のOwnerの選択条件に従う。SQL原文は独立Sourceであり、SQL dialect解析/二Way編集可と実行/Owner受理は別。

| E2試行 | 同じSource/Contextで差し替えるもの | 必須観測／停止 |
| --- | --- | --- |
| ORG-PQ-01 標準取得 | Case`handlingUnit` Relationだけを選択 | 通常業務DSL/Functionが明示Path/Fieldを要求し、実Providerの物理Readを観測できる。SQL全文を利用者に要求しない。未実装なら`NOT RUN: relation-read-producer-unavailable` |
| ORG-PQ-02 選択されたDB | 同一Data、明示AliasをPostgreSQLまたは第二DBにBinding | 実Resolved Instance/Provider/Route/Read Cohortと選択版が一致。未Bindingならstop。Provider名やDSNを勝手に漏洩しない |
| ORG-PQ-03 SQL版／fallback | 指定専用SQLを削除、共通SQLを残す | Owner許可の明示Fallbackがなければ実行/公開を止める。SQLソースRaw変更・代替候補追加・Dialect/Schema改版も再資格化 |
| ORG-PQ-04 粒度／完全性 | Case→複数Org、Hierarchy複数Path、部分Row/Field | 同一Case件数、Relation occurrence件数、Person distinct、Policy Scope Countを別々に算定。0件partial/NOT EXISTSは不明であり不存在ではない |
| ORG-PQ-05 内部Read/外部開示 | Tenant/Policy Join補助列、未選択private Field、SHO/AI Consumer | Declared Footprint／合法なPredicate補助Read／実Observed Read／Result Projection／External Disclosureを分ける。JSON結果同値でもOverfetchは別 |
| ORG-PQ-06 旧Response | Source移動・Hierarchy版変更・Grant取消後に旧Query結果到着 | Source/Meaning/Query/Provider/Read Cohort/Selection/Current Host Grantの用途別資格がなければ表示・Count・Export・Actionを再有効化しない |

E2開始の**先決条件**：#2822/#2823のWorkspace宣言数・必須Source対象・実Parser消費の照合を行い、`std`のみの有効な空Workspaceを「Case Data検査済み」としない。§62の`WorldFingerprint`やOperationが同じだけではQuery SQL/Provider/Policyの選択資格を再利用しない。

### 63.3 組織改編の二つのABAは、異なるIdentityを持つ

**構造のABA**：組織の`D1→L2`承継や`CaseRecord→OrgUnit`のRule/SourceがA→B→Aへ戻っても、現在の組織Query/権限/出典/Consumerの資格がそのまま復活するわけではない。ここでのモデルを識別するものはSource identity、Meaning/Role/Policy版、valid/known、選択Root/Axis、Ownerの受理と現在のHost Grant。値とWorld hashが同じでも中間に受理撤回や権限失効が起きた可能性がある。

**業務行のABA**：Case C1の担当Org D1→D2→D1のように物理行の値が同じに戻っても、別の承認／再試行／受領の履歴を消せない。比較対象は業務対象のOccurrence/Key、expected row version、Operation identity、Host current Grant、Command Lifecycle/Idempotency Key、実Commit・独立Read／Receipt。**Value-only CASと新Idempotency Keyでは別の更新として再適用され得る**という実PG反例#2854が参考になる。組織改編案の`What-if`が一致しても現行Write Grantや既存Case引継ぎを生成しない。

これらは二つの同じレコード識別子を要求するわけでも、TEI内に新しい共通ABA Engineを要するわけでもない。必要なSource/Meaning/Receiptの**現在資格と実観測時点**を既存Ownerが用途相対に束縛する。

### 63.4 E4への一Attempt受入：Case移管の再送・独立検査

次段の最小更新Scenario（**提案、実行していない**）はC1 `handlingUnit=D1, rowVersion=7`、旧操作対象C1・旧Relation occurrence・Source/Policy/Grant版を明示。Ownerが移管を受理し、現在Hostが`transfer-case` Operationと対象C1/expected-stateを許可した場合だけ、実Commandへ渡す。正常なら`D2, rowVersion=8`と独立Post-image/Receiptを比較する。拒否・未知は混同しない。

| Trial | 入力変化 | 受入Expected |
| --- | --- | --- |
| ORG-CA-01 | D1→D2の正当なCase移管 | **Owner/現在Host/実Provider**を全て通過し独立Post-image＋Command Receiptが一致した場合のみ`effect-observed` |
| ORG-CA-02 | 見かけのCase IDは同じでSelected Relation occurrenceが変わる | 古いContextのWrite Targetに無断Bindしない。グラフの同じLabelやPerson IDを利用して移管先を推測しない |
| ORG-CA-03 | commit応答不明→元owner/genで自動再送 | `unknown`・再送拒否。takeoverが許される場合も新owner/gen、同Operation identity/Receiptの照合と独立観測を必要とする |
| ORG-CA-04 | D1→D2→D1の値ABA、古いexpected値で再送 | 値一致から「以前のまま」としない。現在版/CASとOperation ledgerまたはOwner承認済み再試行規則を確認。二重作用の有無を独立Read |
| ORG-CA-05 | Policy/Role/SQL Assetだけ変更、Case値・表示は同じ | 旧Read/Offer/Grant/Previewを現在の実行資格に昇格しない |
| ORG-CA-06 | What-if改編で新OrgのCapacityとCase責任が変化 | 旧OrgのCapacity・Case担当・承認/委任を新Orgへ自動承継しない。OwnerのMeaning/移管判断を別に求める |

`ORG-CA-01`の値とVersionは**この受入試験用の独立Expected候補**であり、現在の業務契約、実DB fixture、Owner受理値ではない。Referenceの数値や本番ポリシーへ勝手に反映しない。

**実証順序**：E1の実Sourceと同じRevisionを固定→#2506/#2622/#2586がE2 Function→Provider Readで行/Field/Scopeを記録→#2862のDB/Query Bindingが必要なときだけ宣言されたRealization選択を検証→#2516/#2582でConsumer現在資格→#2598/#1174/実`internal/command`/`effectcommit/postgres`へE4を接合。前段の必要Source/Owner Meaning/実DB Endpoint/Host Grantがない場合は`NOT RUN`／`not accepted`／`unverified`で止め、合成Nodeや別PG Testを新しい組織E2E PASSとしない。

**最優先Gate**は#1119の実PostgreSQL/Owner-write。新たなTEI独自Host、組織専用Permission Registry/Policy Engine、第二DB Selector/Query Planner、全面自動SQL変換を必要条件にしない。

## 64. 組織Profileの凝集Bundleと未利用モジュールの非干渉：Source選択・Capability・Build含有・実行資格を分ける（2026-11-05、#951/#1130/#2600横断）

### 64.1 大きな配布単位と内部凝集モジュールは矛盾しない

**提案するOrganization Profile**は、一つの業務意味正本（Person、OrgUnit、Membership、Position、Occupancy、CaseRecord、Relation、時点）に対して、通常参照／組織階層参照／Record Policy／Capacity・FTE／Transition What-if／各DB Provider・SQL実現／SHO・Studio表示／Target Generatorの**凝集度の高い部品**を束ねて提供する。利用者は必要な標準セットをまとめて導入でき、内部は契約・版・実利用で独立更新できるようにする。「大きくまとめる」ことはすべての内部部品を密結合・常時実行・常時リンクすることを意味しない。

純粋抽象だけの特別なPluginを必須とせず、基本インターフェース群を関連実装と一緒に配布することも許容する。ただし契約は別のProvider/Generatorから利用でき、CycleやSource/Authorityの隠れた依存を生まないこと。一般組織DataとRecord Policyを混同しない。Org Dataが存在するだけでHierarchy Grant、Case Read、DB driver、What-if、SHO Rendererを自動有効化しない。

**既存実装から観測可能な境界**：現main `internal/plugin/model.go`の`Definition`／`Bundle`／`ResolvedSet`／`Capability`、`internal/plugin/resolve.go`の`Catalog.ResolveEnvironment`を再利用。現`ResolveEnvironment`は選択された**Bundleの全Plugin Requirementをキューへ展開**し依存を解決する。これは`Selected/Resolved`であって**Functionが実際に利用した**とか**Go最終Binaryへ含めた**という証明ではない。全Bundle解決結果を無条件にBuild/実行能力へ昇格すると、使わないProviderまで閉包へ混入し得る。Bundle自体は配布・整合単位、必要な実Build/Artifact閉包はTarget/Functionごとの使用集合から別に選ぶ、という段階を明示する。

### 64.2 未選択Pluginは実Loaderに入らない——確認済みの最小事実

[実TEI組織PR #2681](https://github.com/hat47x/tei-platform/pull/2681)の`org-headless-workspace/tei.workspace.yaml`は`semantic`・`applications`・`databases`のみをSource rootとする。今回追加の`TestOrgHeadlessUndeclaredPluginRootDoesNotChangeSemanticOrOperations`は、同Workspaceを複写し、**manifestに列挙されない`plugins/unused-org-profile/plugin.tei`へ意図的に構文不正の内容**を置いて、実Workspace Loader／SourceIndex／OperationSurfaceを確認する。

fixed HEAD `e0cfebf14d40db81bdef77d6c3e4898ed75d999f`の[Native Actions #42031418190](https://github.com/hat47x/tei-platform/actions/runs/42031418190)は**completed/success**。Go 1.26.10/Linux、`go test ./internal/operations -run '^TestOrgHeadless' -count=1`（合計8件）、実`tei validate/operations/artifacts`と別Reader、exact HEAD/clean成功。**追加RootはManagedFilesに存在せず、WorldFingerprint／ModelRevision／Operation集合が全て同一**。Artifact Readerは`findings=0, complete=False`で、配布可能Artifactの完全性を示さない。

**重要な証拠上限**：これは`manifestで未選択のSource root`というE1の証拠のみ。`Plugin rootに登録済みだがEnvironmentで未選択`、`Bundleに選択済みだがCapability未利用`、`Go buildが実際に未利用コードを含めなかった`、`最終binaryのdigest/size/startupが無変化`、`現在Host Grantがないので実Invokeできない`は**別契約・未検証**。見かけのGlobal ModelRevisionが変わった場合も、Function/Target依存閉包が変わったとは限らない。反対に、無関係に見えても参照先が追加/削除され依存解決が変化すれば再確認が必要。

### 64.3 選択／使用／配布／実行の受入列を固定する

| レベル | 既存Ownersと利用する機構 | 独立に確かめること |
| --- | --- | --- |
| Available／Discovered | Workspace Manifest／Source Inventory／Plugin Catalog | Source rootの選択、列挙範囲、raw byte、plugin.teiの読込状態。未読込の定義を「存在しない」と言わない |
| Selected／Resolved | Environment Plugin/Bundle選択、Version Lock、`ResolveEnvironment` | Bundle展開とRequiresの解決・曖昧／不適合／Cycle診断。複数候補から勝手に選ばない |
| Used／Required | Function→Data/Relation/Query/Policy/Operator/Plugin Capabilityの明示必要集合 | Case Viewだけ、Record Policyあり、Capacityあり等のFunction/Target別依存。未使用Capabilityで業務意味を汚染しない |
| Build included | 既存Builder／Target Generator／Go link／Build Input Evidence | **そのBuild/Target**に本当に必要な実装・Source/Generatorが入力に含まれたか。選択されただけでは「含有」の根拠にしない |
| Exposed／Invokable | CLI/HTTP/Job Entry・既存DispatcherとHost/Provider | Bundle含有でもEntryを公開するとは限らない。現在Principal/Grant・Operation/Targetを検査 |
| Actual Effect／Disclosure | Provider Read/Host Invoke・Receipt・Current Consumer/SHO/AI | 実Read/Export/Update・Row/Field/Scope/Effectの受領観測。構造関係・Capability存在から権限生成しない |

**ビルド単位と業務単位を分ける**。Org`case_view`、Org Report、Transfer Jobは同じ業務モデルに属してよいが、実配布は通常一つのGo単一バイナリを基本とし、運用上必要なJob/CLI/Web別Buildだけを#1130/#1167で明示する。Buildが分割されてもCase Relation、Policy Source/Owner Meaning、Function/Operation IDを勝手に別意味へ分けない。

### 64.4 追加する受入試行（適用前の期待値、実装はまだ未実施）

| ケース | 変更と固定する比較 | 正例／負例の受入 |
| --- | --- | --- |
| ORG-PB-01 | Manifest未選択Plugin rootへ構文不正Sourceを追加 | **実Go E1 PASS**：Loader/ModelRevision/World/Operation不変。ただしGo binary未計測 |
| ORG-PB-02 | Catalogに登録済みだがEnvironment未選択のOrg RendererまたはProviderの版を変更 | Catalog InventoryとFunction/Build入力を分ける。Target Buildに無関係かは実Resolved/Build closureで確認。Global Source revision不変とは要求しない |
| ORG-PB-03 | 選択Bundleに未使用Module/Capabilityだけを追加・更新 | `ResolveEnvironment`が全Requirementを選ぶ現動作を実確認し、**Used closure/Build inputs**への影響を独立検査。実必要Module以外がGo Binary/Artifactへ混入したら方針違反候補 |
| ORG-PB-04 | Record Policy/Capacity Moduleを初めてFunctionが参照 | 同じCase Data/Relation IDを維持、必要Module/契約/Plugin版・Build Artifact・Consumer Impactだけ変更。Policyの追加で現在Grantは生まれない |
| ORG-PB-05 | PostgreSQL用Realization選択中に別DB Provider/SQL assetを更新 | 同一Function/Query IDでも、選ばれなかった候補がUsed/実Providerに混入しないことを確認。DB Alias/専用SQL選択の結果は#2862と同じExpected |
| ORG-PB-06 | 選択された必須Generator/Providerが欠落・曖昧・互換不明 | silent fallback不可、Build/Read/Generationを停止し必要能力・Source・版を診断 |
| ORG-PB-07 | BinaryにRead/Transfer Entryが含まれるが現在Grantなし | Selected／Included／Exposed／Authorizedを区別し、実Host/Dispatcherで拒否。合成Policy PASSで実権限を代用しない |
| ORG-PB-08 | Source A→B→A、Plugin/Role/Build Input改版、生成結果が同byte | 現在内容同一と変更履歴／Owner撤回／Generator版／実Consumer受領を混同しない。必要Artifactだけ再生成し実Receiptを比較 |

**完了条件の優先**：P0はPB-01の実Go固定Headと現`ResolveEnvironment`の選択意味を明示。P1はPB-02/03/05の**実Go Build比較**で同一Toolchain/Flags/GOOS/GOARCH/Source/Lockを固定し、影響を受けないTargetのビルド入力、実Artifact member/digest/size、必要なInvocationを対照で確認。ビルド結果のbyte同一が得られない環境では差分理由を限定観測として記録し、容量や速度の改善を推測しない。P2はPB-04/06/07のProvider/Host/Target側の実証。#1119の実DB/Owner-write Gateの優先を変えない。

**本節の状態**：PB-01のみ実E1 Go 成功。PB-02〜08、選択後の実Module liveness、実Build binary 比較、実DB/Host、Studio/SHO/AI、Owner業務意味受理は**NOT RUN/未受理**。既存Plugin/Bundle/Builder/Provider/Permission契約の組合せで判断し、新しいPlugin Registry、Graph Compiler、組織専用Host/ACL、第二Query Engineを作らない。

## 65. 組織Case移管の実行前条件は『チェックがある』ではなく『必須チェックが揃っている』（2026-11-06、#1130/#1129/#2564/#1174/#2882横断、採用前）

### 65.1 新たに統合された実RunPlan証拠と、依然として保証されないもの

[main統合 #2882](https://github.com/hat47x/tei-platform/pull/2882)は、実WorkspaceのSemantic Period・EffectRule・Application/Persistenceから操作面を作り、`RunPlan`に`PeriodPreconditions`と`EffectPreconditions`を合成した**実Go**テストを持つ。Closed periodでStep呼出し0、Openで`completed`、after-commit Observerが無ければ`blocked`とRule IDを診断できる。**ただし**`CombinePreconditions`は「少なくとも一つの非nil checkがあるか」を判定するだけで、未渡しの**業務Owner/Host Grant/Target/Scope/Expected State/Provider/Receipt/Disclosureチェック**が必要かどうかを推論しない。また`EffectPreconditions`はObserverの**存在**を条件とし、`ObserveEffect`による実観測を行ったと主張しない。`RunPlan completed`はStepが`resolved`を返した結果で、実DB Commit/外部Effect/独立Post-imageの証拠ではない。

今回の[独立Draft #2889](https://github.com/hat47x/tei-platform/pull/2889)は現行`internal/execution`へ3つの**Org Case名を使ったtoy Step/JournalのGo負例**を追加し、これらの境界を直接Characterizeする。これらは実`.tei` CaseRecordや実PostgreSQL、実Host/Provider/OwnerとのE2Eではない。Go CIの固定HEAD結果は**別途確認**するまで未実行欄に残す。

**組織固有の重要点**：`CaseRecord.handlingUnit`は本物の`.tei` RelationとしてE1で確認済み（#2681）。ただしこの**構造関係は実行Grantではない**。MembershipやOccupancyの存在からCurrent Principal、承認責任者、移管前後のCase Record ID、採用時点・関係Occurrence、更新のExpected Versionを自動決定しない。Caseの担当変更を実行してよいかは、Ownerが意味受理したBusiness Procedureと既存Host/Providerの現在資格へ委譲する。

### 65.2 所有者が受理すべき必要条件集合と、実行側が観測した条件集合を分ける

以下は**既存のSource／Context／Policy／RunPlan／Command／Receiptへの証拠項目**であり、新しい汎用Precondition Registryや認可エンジンを意味しない。必要条件の分母は、対象のBusiness Procedure／Function／Effect/ProviderのOwnerが受理したContractと実行先Hostの要求から決まる。

| 実行前に必要な条件（例） | 実際に確かめる事実とFailure | 既存Owner |
| --- | --- | --- |
| Case/Relationの意味 | C1・旧`handlingUnit` Occurrence・移管先Orgのqualified ID、valid/known、Cardinality、Source/Meaning Revision、Ownerの移管受理 | #2386/#1126/#1125 |
| Read・操作対象 | 明示Function Data Context、必要Row/Field集合、完全性、実Provider Route/Cohort、Target IDとexpected row version | #2506/#2622/#2628 |
| Actor/Scope/権限 | 現在Principal/Delegation/Host Grant、Tenant・Org軸/Scope、Policy版と参照専用/例外、Target単位のUpdate資格 | #951/#2598/#1174 |
| 期間・業務拒否 | Period状態・Rule・確認時点・必要な業務停止条件。closed拒否とCommit時再確認を別観測 | #2144/#1130 |
| 非同期/外部Effect | EffectRuleのObserver設定有無と**実ObserveEffect/Source/Receiptの到達**、Provider Guarantees/原子性宣言の根拠 | #1129/#1174/#1119 |
| Recovery・重複 | Operation identity、RunKey/Attempt/Fence epoch、Durable Provider idempotency、unknown/restart/takeover、独立post-image | #2564/#1174/#2146 |
| Consumer/外部開示 | 現在Read/Display/SHO/AI/Batch/Export用途、Policy/Source/Selection epoch、後着応答の資格 | #2582/#2516 |

**チェックが部分的に存在する**ことと、**業務上必要な全チェックが提供され、対象・版・実行時点で成功した**ことを区別する。`RequiredChecks`の特定・受理がない場合、`all supplied checks passed`でも`admissibility=unknown`とする。Provider/Hostが強制できない必須条件は、TEI側の`candidate`/Preview/合成判定では代用せず、当該実行を保留または拒否する。

### 65.3 実Go Runner負例と組織Product Gateの対応

| ケース | 実Go Characterizationまたは未実行E4試行 | 証拠の正しい読み方 |
| --- | --- | --- |
| **OC-RP-01**（Draft #2889） | `CombinePreconditions`に一つの無害checkだけ提供→toy Stepが`resolved`。`Host Grant`不在の明示checkを追加→`blocked` | 実Runnerの**チェック網羅性をCallerが所有**。無条件の`completed`を実認可としない |
| **OC-RP-02**（Draft #2889） | after-commit Observerがnon-nilでも`RunPlan`はObserverの`ObserveEffect`を呼ばない | `observer supplied`≠`effect observed`。実RunEffect/実Provider receiptは別資格 |
| **OC-RP-03**（Draft #2889） | 最初のtoy Step resolved→次のStepがSource/Policy staleでblocked | 全体blocked≠先行Step Effect 0。部分作用とRollback/Compensation/Recoveryを別記 |
| ORG-E4-01（未実施） | 実Case C1の担当D1→D2更新・独立post-imageの一致 | Current Grant/expected row version/Owner受理/actual Provider readが揃ったときだけ`effect-observed` |
| ORG-E4-02（未実施） | commit応答喪失→unknown→再起動／別owner-gen takeover／Provider ledger照会 | [main #2870](https://github.com/hat47x/tei-platform/pull/2870)のLifecycle in-memory Stage消失、別PG Referenceの同key再送保護は**別Function**。Caseの再起動安全性と同一視しない |
| ORG-E4-03（未実施） | 同値A→B→Aと新Idempotency Key／部分Commit | [main #2854](https://github.com/hat47x/tei-platform/pull/2854)のPG反例を必要な期待値に使うが、Org Caseとしての実験は独立 |
| ORG-E4-04（未実施） | Provider Guarantee未申告・`not-atomic`・暫定宣言 | [main #2869](https://github.com/hat47x/tei-platform/pull/2869)の監査PacketはE2を`INCOMPLETE/UNQUALIFIED`へ判定可能。ただし`atomic-with-commit`は自己申告で、実原子性を証明しない |

**二層の判定**：(a) `executability`＝特定Intent/Scopeに必要な実行前条件が現在のHost/Providerに強制されているか、(b) `outcome`＝実Commit/外部Effectが独立観測・Receiptで確認されたか。`blocked`、`failed`、`unknown`、`provider rejected`、`committed but unobserved`を一つの「失敗」へ潰さない。過去の`RunPlan completed`、Operation JSON、Source/World fingerprint、AI提案採用を将来の実Effect資格へ流用しない。

### 65.4 最小垂直Sliceと非採用条件

**E2 Read最優先**：#2586が実`.tei` `CaseRecord→OrgUnit`のFunction必要Read/ScopeとProvider Result/Rowset・Field Witnessを接合。実Case用Data Provider/Query/Contextが接続されるまでは`NOT RUN: physical-read-unavailable`。E1→E2未成立のままE4移管を製品完了と呼ばない。

**E4 変更は別Owner・限定環境**：同じCase/Relation ID、Owner移管受理、Current Principal/Grant、Expected row version、Effectrule/Provider Guarantee、Operation IDを一固定Attemptへ束縛し、実更新前条件→Commit/応答不明→Receipt／独立再Readまでをつなぐ。業務Ownerが許したrollback/compensationだけ実施する。複数Step中の片方がblockedでも先行Stepを存在しなかったと扱わない。安全な物理施行点がないRouteは停止し、UI-only Filter/Previewや別FunctionのPG成功を代替としない。

**責務の最小性**：#2882の実Workspace/RunPlan、#2869のAudit、#2870のLifecycle、#2853/54の実PostgreSQL、#2681のOrg Modelを**別々の成功した部品**として再利用し、#2889のtoy Go負例で**誤った合成を検出**。新しいOrg専用Host・Policy Engine・認可Registry・Universal RunPlan Engine・第二Receipt Storeを導入しない。本節とOC-RPの成功だけで実Case Write/rollback/Provider Guarantee、Ownerの受理を主張しない。

### 65.5 OC-RP実Go fixed-head結果と製品資格の上限

[Draft #2889](https://github.com/hat47x/tei-platform/pull/2889)の実Go Runner test固定HEAD `e671aa41a8b7fd40de8602595e98ebf624043371`に対する[Actions #42100472921](https://github.com/hat47x/tei-platform/actions/runs/42100472921)は**completed/success**。Go **1.26.10 linux/amd64**、`go test ./internal/execution -run '^TestOrgCaseRunPlan' -count=1 -v`で**OC-RP-01/02/03の3件すべてPASS**、実Source checkout HEADとclean-afterが成功した。ローカルTest Envを使った**Product `RunPlan`／toy Step/Journal**のCharacterizationであり、実Org Case Source/Provider/Host/DB/AI/SHO／正式Owner Meaningを通した証拠ではない。§65.1／§65.3の「CIは別確認」はPR作成時点の記録であり、現HEADの判定は本節を優先する。

**責務補正**：テストで`completed`が返ること自体を「不正なアクセスの本番実証」とは呼ばない。RunPlanは与えられたStep/Preconditionに忠実な汎用Runnerである。**不足Checkを補う責務は、Operationの必要条件を決めるOwner/Caller・Host/Providerにある**。必要条件の宣言と実装が接続されない間は、Org Caseの無人移管は`not admitted`。別Functionの実PG成功、Audit Guarantee自己申告、Observer非nilは不足条件を埋めない。

## 66. 組織Caseを横断System Compositionの受入へ接続する：必要条件Closure・時間・Role・Plugin・DB移行（2026-11-06、採用前）

本節は[組織意味Issue #2386の§66追補](https://github.com/hat47x/tei-platform/issues/2386#issuecomment-6669314574)を、[Data/Function/Business意味整合 Draft #2886](https://github.com/hat47x/tei-platform/pull/2886)、[System Composition Draft #2896](https://github.com/hat47x/tei-platform/pull/2896)、[DB移行 Draft #2887](https://github.com/hat47x/tei-platform/pull/2887)、[Plugin方式 Draft #2885](https://github.com/hat47x/tei-platform/pull/2885)、[Role自己記述 Draft #2860](https://github.com/hat47x/tei-platform/pull/2860)の横断受入へ引き渡す**設計・計画**である。§63〜65のE1、E2、RunPlanの証拠を置換しない。新Semantic正本・認可エンジン・Host・Requirement Registry・Migration Engine・Runner・Plugin Registryを設けない。

### 66.1 共通Dataに記述できることと、意味・権限が同じことは異なる

組織Relationを標準Dataに置く方針を維持しつつ、以下を分離する。

| 区別 | 具体例と保存すべき意味 | 禁止する短絡 |
| --- | --- | --- |
| Entity・Relation定義・Relation実出現 | Person P1、OrgUnit D1、独立ID付きMembership A2／Occupancy O1と、CaseRecord C1上の単一値handlingUnitId | CaseRecordの直接Relationへ独立edge IDを創作する、表示Node名やJOIN行を永続IDとする |
| Factとnorm | 本務、兼務、職位在任、Case責任、移管Rule、委任・代理 | 所属・在任を承認Grant/業務Actionへ自動変換 |
| Timeとpublication | validAt、knownAt、decisionAt、公開組織Revision、Case row version | 遡及訂正、組織発効、DB切替、作用時刻を一つに潰す |
| Data/Function/Business | handlingUnitの構造、Function Required Read、Ownerが受理したCase移管手続 | Relationから暗黙取得・全件取得・自動CRUDを導出 |
| ActorとAuthority | 業務上の担当者、外部認証Pluginの主体参照、現在Host Grant | Semantic Role/Business Roleを実行権限の正本にする |
| ProjectionとEdit | Table/Graph/Tree/SHOの組織表示、Selection、typed Intent | 派生値・集計・Treeの単一親Preferenceを更新対象へ昇格 |

**11/1 Owner訂正を維持**：組織管理Dataというだけで専用ACL/RLSを一律追加しない。通常DataとしてRead/Join/Query/SHO等へ使い、個別保護指定Field、外部開示、Tenant間境界、実副作用について既存Authorityを適用する。これらを同じ機構とみなさない。

### 66.2 Required Obligationsと与えられたCheckを別に確定する

同じCaseの受入主張を **C-Read / C-Effect / C-Publish / C-Build / C-Portability** に分ける。これは#2896のClaim相対評価を組織例へ対応づけた**文書上の分類**であり、正式Runtime enum、新しい製品Gate、第二のSchemaではない。

1. **Required**：受理済みBusiness Procedure・Function・Data/Relation・Effect契約と、Host/Providerの実要求から必要条件の母集団を確定。CandidateやCaller自身のsupplied checksを必要条件の分母にしない。
2. **Declared/Discovered/Loaded/Resolved**：Source root・Import・Role・Function Mapping・Provider/Bundleが本当に対象Workspace/Revisionで読まれ、対象Functionに選択されたかを分ける。未読込Source、曖昧Role、未選択Pluginを成功扱いしない。
3. **Evaluated/Enforced**：Actionの業務適用、valid/known時点、Read scope/完全性、現在Principal/Host Grant、Target/row version、Effect Fenceが必要な作用境界で有効か。Previewと本番Commit時点は別資格。
4. **Invoked/Observed/Consumed**：実Provider Row/Field Read（非出力Query依存を含む）、実Dispatch/Commit/unknown、Receipt、独立Post-image、Consumer開示をそれぞれ観測する。Observerの設定やProcess完了は実Effect観測ではない。
5. **Qualified**：Source/World/Meaning、Plugin/Role/Generator、Provider/Cohort、Host Grant epoch、Operation/Target/Attempt、Consumer/Artifactの変化をClaim別に照合。A→B→Aで履歴・撤回・旧開示は消えない。

| Claim | 最初の限定実証 | 不合格・未確認の例 | 既存Owner |
| --- | --- | --- | --- |
| C-Read | C1→D1/D2の明示Function Contextから、実Provider Row/Field/Scope/Query dependencyとConsumerの同一Attemptへ | partialをcomplete扱い、NOT EXISTSの非出力依存欠落、Cohort混在 | #2506/#2586/#2628/#2516 |
| C-Effect | C1行＋handlingUnit Role＋旧値D1＋expected row version、Current Host Grant、Operation identityによるD1→D2移管・Receipt・独立Read | Grant検査未提供、Commit unknownから新key盲再送、先行Step部分効果を無かったことにする | #1125/#1129/#1174/#2564 |
| C-Publish | 組織公開Revision、valid/known、Axis/Root、Audience/Consumerの現在資格を固定した表示・SHO/AI出力 | 旧Preview/後着応答の復活、隠し件数・Export、派生線の直接編集 | #2497/#2516/#2582/#1124 |
| C-Build | Profile選択、Function Used Capability、実Build Input、Target Binaryの比較 | 選択済み未使用Bundleの暗黙リンク、未選択Plugin干渉、旧Artifact誤利用 | #951/#1130/#1167/#1251/#2600 |
| C-Portability | 同一Business Function/Expectedで旧新DB・別ProviderのRead/Result同値を独立照合 | 方言Assetの黙示fallback、NULL/Scope/Time/Grain差、History unknownをApplied扱い | #2622/#2611/#2555/#2892/#2897 |

**AdmissionとOutcomeは別**：必要条件が未定義・欠落・未評価なら、supplied checksが全PASSでも当該Effectはnot-admitted。Outcomeは実行後のReceipt/独立Readで別途確定する。[Draft #2889](https://github.com/hat47x/tei-platform/pull/2889)のOC-RP-01〜03は実Go RunPlanに対するtoy Step/Journalの限定反証であり、実組織CaseのHost Enforcementを証明しない。

### 66.3 組織改編とDB移行は二つの独立したCutover

組織改編は**業務上の発効・組織公表Revision**、DB移行は**旧新Schema/Provider/ClientのRead/Write切替**を持つ。2027-04-01のD1→D2発効と旧DB→新DB移行が重なる仮想Fixtureでも、両Cutoverを同一イベントにしない。

- **Expand/Backfill/Validate**：Person/Employment/実体化MembershipのBusiness ID・Occurrence、Case直接Relationの所有行・Role・値・版、validAt/knownAt、NULL/欠落・保護指定、履歴/遡及訂正を保持。旧新Readerの値同一だけでScope・完全性・多経路集計の同値を主張しない。
- **Cutover**：旧新Client共存、旧新Writer作用競合、業務validAtとknownAt、公開Org revisionと物理DB routeを別観測。Migration History取得失敗/partial/unknownを真正の空履歴・成功へ昇格しない（#2892）。同一DB ID/Contract IDの入力重複による後勝ち判定を許さない設計の修正責務は#2897。
- **Contract**：旧Schemaを縮退しても過去CaseのD1参照・合法な履歴読取・Receipt・既存Workflow引継ぎを失わない。組織図からD1が消えることと過去の業務根拠を削除可能であることは別。Old Reader停止・Owner/Consumer互換・独立Readと現在Grantを確認する。

Meaning同一はDB実現同一ではなく、Schema互換はMeaning受理や実Effect資格を意味しない。ReleasePlan/#2555と#2887の五段階へ反例だけを引き渡し、本節で別Migration Engineを作らない。

### 66.4 Role/AI/Plugin境界の追加反例

AI-assisted Fittingは自然言語からRole/Assignment/Rule/Procedureの**引用位置つきCandidate**を作り、Owner受理前・Source矛盾時はPreviewにとどめる。Role自己記述、Business Role、Host Current Grantを一つの権限にしない。

- [Draft #2860](https://github.com/hat47x/tei-platform/pull/2860)のGo Characterizationでは、現ParserでAttribute role重複がCandidateの最後の値へ畳まれる可能性が示されている。Candidate値が単一でも元Sourceの宣言一意性が証明されたわけではない。Source byte/span・重複診断・Role Revision・編集対象Anchorを確認する。
- Source再読込後のAttribute/Role変更、同名異Scope、未解決Ref、Source A→B→Aを、旧Previewや受理済みMeaning/Host Grantへ無音昇格しない。Studio/SHOのEditは、実体化されたPosition Occupancy/Membershipなら**元のRelation occurrence**を、Case直接Relationなら**所有Case＋Role＋期待版**を束縛し、派生線や単一親Treeから実Targetを推測しない。
- Organization Profileをまとまった配布Bundleとして提供しても、Catalog Available、Environment Selected/Resolved、Function Used、Build Included、Entry Exposed、Current Authorized、Actual Effectを分ける（§64、#2885/#2896）。通常利用者へGo固有構文・DB方言/SQL Asset/メタOntology注釈を日常必須入力として課さない。

### 66.5 既存Fixtureを用いる最小実装順序と証拠上限

§39〜46の合成Person/Membership/Position、[実TEI組織E1 #2681](https://github.com/hat47x/tei-platform/pull/2681)のCaseRecord→OrgUnit、および§63.4の独立Expected（C1 handlingUnit=D1,rowVersion=7 → D2,rowVersion=8）を再利用。**OC-CL-01〜10は#2386 §66の受入票を唯一の参照**とし、本節に新たな競合Scenario正本を作らない。

| 優先 | 実行する最小縦断試行 | 停止条件 | 引渡し |
| --- | --- | --- | --- |
| P0-0 | 実Source Root/Role・実体化Relation occurrence又は直接Relationの所有行/Role・Required Obligationを列挙し、Candidate/Acceptedを区別 | 未読込Source、Role重複、意味未受理ならWriteなし | #1126/#2620/#2621/#1180 |
| P0-1 | C1の**read-only E2**：実Function Context→Provider Row/Field/Scope→Result Slice→Consumer | Read/Scope/Cohort unknown・partialはcompleteではない | #2506/#2586/#2628/#2516 |
| P0-2 | Required対Supplied/EnforcedのClosureをOC-CL-01〜06で反証。現Host Grant未提供、越境、時点変更、Hidden Query依存 | toy Runner PASSは実Grantの代用不可 | #1180/#2514/#1129/#1174 |
| P1 | C1移管の単一Attempt・Commit/unknown/restart/Receipt/独立post-imageをOC-CL-07〜10で検証 | same-key/idempotencyと新key再作用を分け、Provider自己申告Guaranteeだけで合格にしない | #1174/#2564/#1163 |
| P1並行 | §64のPB-02〜08：Catalog/Environment選択・Function使用・実Go Build依存と未選択の非干渉 | Artifact/Input/Invocation未観測でBuild効率・リンク除外を主張しない | #951/#1251/#1130/#2600 |
| P2 | 業務組織発効×DB移行の旧新Reader/Writer、履歴とRelease Gateを検証 | History unknown、重複State、部分Backfill、未承認Cutover | #2555/#2622/#2887 |

同じC1を使っても、Source/Meaning、直接Relationなら所有Case/Role/値/版・実体化RelationならOccurrence ID、Function Required/Provider Actual、Role/Plugin version、Host Current Grant、Operation ID/row version/Attempt、Target/Consumer、実Timeを必要範囲で束縛しない限り「同一AttemptのProduct E2E」とは呼ばない（#1163/#1180/#2514）。必要観測が不明ならunknown/not observed、not-applicableは担当Ownerが明示した場合のみ。

**実証状態**：本節はdocs-only追補。ここに列挙した組織CaseのE2→E4一Attempt、実二DB移行、実Host/Studio/SHO/AI、業務Owner受理は**NOT RUN**。#2681実Go E1、#2596合成Node、#2889 toy Runner、#2853/#2854別Caseの実PG結果は互いに別の限定Evidenceであり、本件の完了を証明しない。#1119のG1/G2/G4と既存Critical Path優先順位を変更しない。

## 67. 組織再編時の未決事項・判断・責任引継ぎ：直接Relationと実体化Relation、歴史的判断と現在資格（2026-11-06、採用前）

### 67.1 第66節のSource実物照合による補正

[組織Issueの関係識別補正](https://github.com/hat47x/tei-platform/issues/2386#issuecomment-6669823771)と[#2586 E2a/E2b](https://github.com/hat47x/tei-platform/issues/2586#issuecomment-6669805095)に従う。現実の[Native E1 #2681](https://github.com/hat47x/tei-platform/pull/2681)は**組織関係の構造を実Parser/Loaderで処理した証拠**であり、C1などの行を実DBへ保存・取得した証拠ではない。CaseRecord.handlingUnitはCaseRecord.handlingUnitIdからOrgUnit.orgUnitIdへの**直接単一値Relation**。独立した関係Occurrence IDは現Sourceにない。MembershipはmembershipIdを持つ**実体化した関係Data**であり、A2/A3の区別が必要。データモデルの表現差を表面的なGraph edgeの区別へ消してはならない。

| Relation形態 | 意味のある更新対象束縛 | 実行時に創作しないもの |
| --- | --- | --- |
| CaseRecordの直接Relation | Case C1の識別子、handlingUnit Role、旧handlingUnitId=D1、expected Case rowVersion=7、更新先D2、必要なOwner/Host条件 | 独立したedge occurrence ID、独立RelationのDELETE、Graph描画辺IDからの自動Write |
| Membership等の実体化Relation | Membership A3の永続ID、Person P2、OrgUnit D2、Allocation・valid/known・関係版、対応Source/Key | P2を削除してunassignの代わりにする、同じPersonの二本のRelationを畳む |
| 直接→実体化へ移行 | 旧Case ID＋Relation Role＋値と、新Occurrence集合の対応・業務有効期間・Authoritative Source/Owner受理 | 不可逆1:N変換を一般に双方向編集可能とみなす、表示edge IDを業務Keyへ昇格 |

第66節の「Relation occurrence」という表記は、**実体化RelationにIDが存在する場合に限る**。直接Relationに要求するのは所有Entity/Relation Role/現在値/期待行版である。過去の第65節・#2386 §66の記述もこの優先順位で解釈し、独立edge IDを新設することをE2/E4の必須条件にしない。新しいRelation Core種別は不要。

### 67.2 組織変更で移るもの／移らないものを明示する

組織改編時に、部門の後継対応、在任者、所属、未決案件、判断済み履歴、代理権限が一斉に継承されるわけではない。**Org successor relationは候補となる構造Factであり、業務責任と実行Grantの移管ではない**。同じCaseについて次を別々に保持・説明する。

- **open question / unresolved obligation**：まだ判断されていないこと、必要な調査・回答・期限、現在責任主体、引継ぎの受理状況。担当組織の変更後も消さない。
- **historical decision**：誰が、どのRule/組織Revision/有効時点と既知情報を用いて何を判断したか。後継者や組織改編で過去の判断主体を上書きしない。
- **prospective responsibility**：変更後の未決事項を誰が引き受けるべきか。Rule/ProcedureとOwnerの判断が必要であり、D1→D2の図上の後継関係から自動確定しない。
- **current executability**：実操作者、現在のHost Grant、対象Case/rowVersion、委任・職務分掌・時点を実作用境界で確認。業務上の担当候補と分離。
- **retrospective assessment**：後日遡及訂正を知った時点で過去判断を再評価した結果。Historical Decision/当時の実Receiptを改変せず、必要なら別の是正Procedureへつなぐ。

監査のため、validAt（業務有効）、knownAt（当時利用可能な記録）、decisionAt（業務判断）、authorizationAt（現在権限検査）、commitAt（実効果確定）を**観測できた範囲だけ**残す。全Domainに一律五種類の新しい時刻Fieldを要求しない。特にauthorizationAt/commitAtを計画上の日時から推測せず、Host/Providerの実観測でのみ資格付けする。

### 67.3 進行中Caseの承認Rule切替はOwnerが選択する

D1の部門長P1からD2の部門長P3へ2027-07-01に変わる合成例。Case C1は2027-06-28に申請され、7月1日時点では未承認。Caseの担当は直接Relation handlingUnitId=D1, expected rowVersion=7。組織発効/Case移管/承認Rule再適用/実Grant失効/Provider DB Cutoverは別イベントである。

進行中案件の扱いは、いずれかを自動既定にせず、業務OwnerがProcedure/適用範囲とともに選択・受理する。

| 案件ごとの方針候補 | 判定の意味 | 必須の独立確認 |
| --- | --- | --- |
| 申請時Rule固定 | 申請時のBusiness Rule Revisionで候補を決定する | 当時の適用範囲/Rule版が確定しても**現在のHost Grantがなければ実行しない** |
| 判断時Ruleで再解決 | 実行時の有効組織Relation/Policyから候補を選定し直す | validAtとknownAtを指定し、Source/Provider Cohort、現在Grant/SoDを確認 |
| 明示的な引継ぎ | 未決Caseを旧担当から新担当へBusiness Procedureで移す | 引受対象・未決事項・履歴・前後責任・期限・承認/Receiptを追跡 |
| 保留・例外処理 | 時点・Rule・責任者・対応先が曖昧である | 現Caseの合法なRead/提示は可能な範囲だけ行い、承認Effectと不可逆編集を停止 |

これは新しいWorkflow State Machineの固定enumではない。Definition/Instance、As-Is/To-Be、Business ProcedureとRuntime Effectの分離は[#1440](https://github.com/hat47x/tei-platform/issues/1440)/#1125/#1129を使用する。人事交代は原則として今後の責任主体を移すが、過去の意思決定の著者を書き換えない。委任・代理を認める場合も、委任先と委任元、期限・理由・実Grantを独立表示する。

### 67.4 独立Expected：責任継承と歴史的判断の判別試験

既存§39〜46/#2596のSynthetic Source/Scenarioと#2681のE1構造を再利用。C1/P1/P3/D1/D2は**今回の試験用の仮説**であり、Native .tei上の実行済み行やOwner受理済み制度ではない。新しい中央Fixture正本を作らず、#2510/#2514のPressure Corpusに検査票を渡す。

| Case | 入力差分 | 独立Expected／禁止すべき誤成功 |
| --- | --- | --- |
| ORG-SU-01 | Case C1は単一値handlingUnit、Membership A2/A3は独立Data | C1対象はCase行＋Role＋値＋版。A2/A3は別Occurrence。Graph上の辺IDを永続Relation IDにしない |
| ORG-SU-02 | D1→D2後継Org Relationのみ追加、C1は未決 | 未決案件・責任・Grantの自動移管なし。後継Factだけを説明 |
| ORG-SU-03 | C1の申請時Rule固定、P1のGrantが失効 | P1を歴史的候補として示せても現在承認Effectは不可。P3へ無条件に承認権限を継承しない |
| ORG-SU-04 | 判断時Rule切替、P3が複数法人に兼務 | 候補の多重経路・Person同一性・Scopeを区別し、別Tenant Host Grantを推測しない |
| ORG-SU-05 | validAt同一でknownAtに遡及訂正、過去判断D0あり | Historical Decision D0と新Retrospective Assessmentを別記。以前のReceiptを改変しない |
| ORG-SU-06 | P1からP3へ未決Caseの引継ぎ、回答不能の質問Qあり | Qの未決/Owner/期限/根拠を維持。引継ぎ「処理済み」≠Qへの回答やリスク解消 |
| ORG-SU-07 | 接続先Replicaは旧組織、Primaryは新組織、結果画面の件数が同じ | Alias/valid/known/Scope/Cohortが不一致なら適格性の同値としない |
| ORG-SU-08 | What-ifでD2へ全Caseを配置、RuleとGrantは未採用 | What-if previewはBusiness Action/権限/実DB変更を生成しない。Ownerが受理するまでは将来案 |
| ORG-SU-09 | 直接Relationを履歴付き多重Occurrenceへ移行 | 旧1値→新集合の対応、粒度/NULL/Historyを確認。多対一投影からの逆編集は未確定として拒否 |
| ORG-SU-10 | 途中Stepの引継ぎ成功、承認通知後着、次Step失敗 | 既存部分Effect/Receiptと未決Qを保持。late responseを現行Authority/表示資格へ復活させない |

ORG-SUは**受入候補**。ORG-RI-01〜04（#2386補正）、OC-CL-01〜10、#2586 E2a/E2b、§65のOC-RP-01〜03を置換せず、同じ既存Case/Source/Read/Effectを使い回す。Query非出力依存、Provider Alias/Revision、Source/Value ABAも既存試験の追加変異として扱い、重複する新Coreテストランナーは起こさない。

### 67.5 実行順・Ownerと停止線

**次の最初の実作業は、#2586 E2aの実Product Readerを成立させること**。現状のNative E1はCaseRecord Persistence/Function Context/Provider実Readと未接続。最初はC1→D1 1件、C2/D2が混入しないread-only独立Expectedを実Loaded .tei→Function Mapping→Provider Route/Args→Row/Field/Scope/Completeness→Consumerで照合。接続APIがなければ具体的な未接続箇所を報告して停止し、合成JSON/直接SQLの成功を製品E2合格としない。

並行するP0-Mの**意味判別**はORG-SU-01/02/05/06/09（直接/実体化Relationと責任・履歴の保存）で、#1126/#2386/#2510/#2497へ引き渡す。E2読取が成立してからP1へ進み、ORG-SU-03/04/07/08のRule/Provider/What-if再資格を#2506/#2582/#1131で検証。最後にORG-SU-10を既存#1129/#1174/#2564の実Host/Effectへつなぐ。新Org専用Workflow/ACL/Identity Provider/Time Engine/SQL Resolverは作らない。

**記録資格**：この第67節はdocs-only設計。ORG-SU-01〜10は未実行。現在の限定証拠＝#2681 Native実Parser/Loader E1、#2596合成、#2889 toy Runner、別FunctionのPG CASのみ。組織Caseの実Provider E2、Host/DB Effect、現在Grant、進行中CaseのOwner業務受理、実GUI/SHO/AIはNOT RUN。#1119既存G1/G2/G4優先順不変。

## 68. 実Provider Readへの接続を最初の製品受入とする：Source・Context・Claim・独立Expected（2026-11-06、採用前）

本節は§63〜67の組織意味・責任引継ぎ・Required Obligationの設計を置き換えず、**最初の実行可能な製品E2 Read**の検収を明確にする。横断元は[#2586](https://github.com/hat47x/tei-platform/issues/2586)、[#2506](https://github.com/hat47x/tei-platform/issues/2506)、[#2514](https://github.com/hat47x/tei-platform/issues/2514)、[#1180](https://github.com/hat47x/tei-platform/issues/1180)、[#2622](https://github.com/hat47x/tei-platform/issues/2622)、[#2611](https://github.com/hat47x/tei-platform/issues/2611)、[#2499](https://github.com/hat47x/tei-platform/issues/2499)、[#1174](https://github.com/hat47x/tei-platform/issues/1174)。**新しいCore組織型、専用ACL、第二Query/Host/Authorization/Obligation Engineを作らない。**

### 68.1 実Source照合で判明した機能境界

- merged [#2596](https://github.com/hat47x/tei-platform/pull/2596) の `reference/org-semantic-views/source-fixture.json`・`scenario-fixture.json` は合成値・履歴のExpectedを持ち、固定HEADでNode synthetic 166チェックのCI成功記録がある。ただしTEIの実Query/Provider/Owner意味受理ではない。
- open [#2681](https://github.com/hat47x/tei-platform/pull/2681) の `reference/org-headless-workspace/semantic/organization/model.tei` はPerson、OrgUnit、Membership、Position、Occupancy、CaseRecordを実Loaderへ渡せる。`CaseRecord.handlingUnit` は`case_record.handling_unit_id -> org_unit.org_unit_id`という**直接単一値Relation**であり、独立Edge occurrence IDを持たない。一方`Membership`は`membership_id`を持つ**実体化Relation Data**。
- 同Native Workspaceの `applications/org-view/application.tei` は`org_read`を`org_store`にreadで束縛する。`databases/org-store/persistence/membership.tei`はMembershipのみのPersistence Mappingを持つ。**CaseRecord/OrgUnitの実データ・Persistence Mapping・Function Data Context・実Provider Row Readは未確認**。既存`OperationSurface`の`list/read`はread-only派生物であり、実Reader/Grantの証人ではない。
- **Version gap**：現`CaseRecord`のNative `.tei` Dataには`caseId`と`handlingUnitId`のみが定義され、`rowVersion`属性はない。E2aの`rowVersion=7`は試験Provider側の仮定入力であり、現NativeのSemantic Fieldとして読める証拠ではない。E2 Readで版を必要とするなら実Provider/Contextの明示Bindingを別途検収し、E4 CASへ引き渡す前に型・Owner受理・物理版の対応を確定する。
- `Membership.validFrom/knownFrom`は現時点のNative `.tei` では通常のAttributeである。合成Fixtureの`validTo/knownTo`と二時点選択がNative製品で再現されるとは推定しない。実データの時点評価はE2aの後のE2bに分離する。
- 現`internal/realization/contract_query_sql.go`の`ValidateContract`は宣言済みSQL実現とQuery signatureの対応確認であり、SQL実行・ProviderのRowset・実データSnapshotを証明する機能ではない。通常のOrg ReadにNative SQL作成を必須条件としない。

### 68.2 E2a：独立した一件の構造Readを最初に検収

試験のためにProvider側へ**公開の合成行** `Case C1(caseId=C1, handlingUnitId=D1, rowVersion=7)`、対照`C2(...D2)`、`OrgUnit D1/D2`を設定する。この行群は実`.tei`のSource/意味正本を置換しない。**事前に手で固定したExpected**は`C1 → D1`の一件だけ。`C2/D2`はC1選択Contextに混ぜない。C1のCase ID・handlingUnit Role・旧値D1・必要なrow versionを同じ観測単位で保持する。

| 検収位置 | 必要な実消費・観測 | 不足時の判定 |
| --- | --- | --- |
| E2a-1 Source/Meaning | 実Managed `.tei` byte・Source Index/ModelRevision・Loaded Relation Key・対象Role | 未読込・重複・曖昧Roleなら`unresolved` |
| E2a-2 Context | Functionが**明示**した`CaseRecord(caseId=C1) → handlingUnit`、Field/Scope、Relation path、結果grain | Relation存在のみではFetch資格なし |
| E2a-3 Provider | 実DB alias/instance/provider・選択Realization・実Query/args・実Row/Field Read trace | Mapping/Provider不在なら`product-read-not-connected` |
| E2a-4 Result | C1の行ID・D1の対象ID・Read cohort・Field coverage・complete/partial/unknown | 取得1行だけでは全件Completeや不存在を推定しない |
| E2a-5 Consumer | Table/Graphで同Case・同Role・同Scopeを保持し、現在の開示資格に応じて送出 | renderer成功だけでは実Read・開示許可の証拠なし |

実証の入口は既存`workspace.Load`→明示Function Data Context/Query Binding→実Provider Read。途中に接続APIがなければ**その具体的な未接続コード位置で停止**し、手書きSQL・試験専用JSON helper・生成されたOperation一覧の成功をE2a製品PASSに代用しない。最初から実Host Writeやbitemporal判定を依存条件にしない。

### 68.3 E2b：実体化Relationと時点・非出力依存の比較

既存`org-synthetic-r7`の手固定Expectedを再利用する。`validAt=2027-06-15, knownAt=2027-07-01`ならD1のMembership occurrenceは`A1/A2`、D2は`A3/A4`で、Personは3人、D1のAllocationは100+60=160 basis points（1.6 FTE）。同validAtで`knownAt=2027-07-03`なら、遡及訂正によりD1は`A1`のみ（1.0 FTE）。この値は**合成Expected**であり、現Nativeの時点Read成立を示さない。`O1/O2`というPosition OccupancyもMemberOf/Business Grantへ自動変換しない。

WHEREで参照する非表示Allocation、ORDER依存、EXISTS/NOT EXISTSの関連Project集合、別Replica/Primaryの`knownAt`、部分PageのCohort、Query SQL候補の選択版は、**表示する3列が同じでもClaimの成立に影響する**。A2のAllocationを変えても単純Member listには無影響の可能性がある一方、Filter/Sort/Capacity Claimは別々に再資格化する。R1のPage1とR2のPage2を混合して`complete`としない。欠落した関係を不存在と推定しない。

### 68.4 根拠完結性をObligationの母集団から構成する

§66のClosureを一つの`true`へ畳まず、**Claimの必要条件集合を別の受理済み契約から導出し、そのClaimについて実際の証拠と突合する**。Read-only Claimに不要なWrite/Grant/Commit項目を一律Requiredにしない。各必要項目は`required / not-applicable(根拠あり) / unresolved`、実測は`pass / fail / unknown / not-run`を区別する。Callerが供給したPrecondition集合は**検査済み項目**であって、必要母集団の正本ではない。

- **E2 Read Claim**：Source/Role・明示Context・実Provider Read/Row/Field/Scope・Result completeness・Consumer Disclosureを照合。Read Valueが正しいだけでは用途別全称/不存在/現在開示資格を満たさない。
- **E3 Business Decision Claim**：利用者に見える所属・役職のほか、Rule Footprint、意思決定の適用時点、自己承認/職務分掌、Owner受理済みRule版を確認。`eligible / ineligible / unresolved`はBusiness Meaningの評価であり、Host `permitted`ではない。
- **E4 Effect Claim**：Owner受理済みAction/対象Case＋Role＋expected version、Current Principal/Host Grant/Period/Provider保証、Operation IDの継続性を**作用境界**で検査。実Dispatch/Commit/Unknown/Receipt/独立post-imageを**事後証拠**として別評価。§65/#2889のtoy Runnerが渡されたCheckをPASSしても、未提供の必須Grantが充足したことにはならない。
- **Oracle独立性**：同じAI/Rule/Provider helperからActualとExpectedを両方生成して見かけ上PASSにしない。事前に人手で固定したExpectedと既知Mutantで判別力を評価する（#2514）。同じSource/ScenarioでもReadとEffectは別のClaim ceilingを持つ（#1163）。

### 68.5 組織改編・DB移行・Plugin構成の相互非同値を維持

- 直接Relationを実体化Membershipへ移す際は、元Case ID/Relation Role/旧値と新Occurrence集合の対応を明示。業務Key・Relation ID・物理PK・Graph表示Edge IDは同一視しない。履歴/遡及訂正とDBのExpand/Backfill/Validate/Cutover/Contractは二つの独立したCutover（§66.3）。旧Readerと新Readerの**同じ値**だけでNULL、Scope、Cohort、業務意味まで互換とは言えない。
- Organization ProfileはIdentity/Membership/Hierarchy/Temporal/Providerを用途ごとに合成し、通常の小規模組織にBitemporalや特別ACL/IdPを強制しない。Catalog Available、Environment Selected、Function Used、Build Included、Current Authorized、Effectを別々に評価（§64/#951/#1251）。
- AI Fittingは自然言語による構成Candidateと引用位置、Source/Role/Plugin Pin、Preview/負例、Owner受理まで。AIが組織上のManagerやRoleから実Grantを発行したことにはしない。内部はGoの単一バイナリを基本としつつ、日常のDSLへGo固有の宣言文法を露出させない（#988/#2619）。

### 68.6 実装順・停止条件・Owner

| 順序 | 最初の成果物 | 判定と担当 |
| --- | --- | --- |
| P0-A | 実`.tei` Source/Relation/Persistenceの既存Code path map、C1の独立Expected、必須Row/Field/Scope票 | #2681/#2506/#2586。現在Case Mappingがないなら明示Gap。新Core追加なし |
| P0-B | 単一CaseのProduct Function→Provider実Read＋対照C2混入拒否＋別Readerの実Row/Field | #2586/#2622/#2628/#2514。Source/実Provider未観測なら未合格 |
| P0-C | synthetic MembershipのA1/A2/A3/A4・遡及訂正・Query非出力依存をNativeへ段階接合 | #2386/#2510/#2582。Temporal/Provider不足はunsupportedと明示 |
| P1 | Admission CoverageとHost Effect Fenceを同じC1/Operation ID/Attemptで検収 | #1180/#1174/#1129/#1163。異CaseのPG CAS成功を転用しない |
| P2 | Organization Profile/Plugin Bundle・DB移行旧新Read・SHO/Studio投影の用途別Conformance | #951/#1251/#2555/#1124/#2516。未選択依存や不可逆Graph編集を成功扱いしない |

**今回の証拠と採否**：公開GitHubの現行Source、merged合成Reference、open Native E1、各既存Issue/PRの静的照合に基づく**文書計画のみ**。本節で新TEI Product E2/E4、Provider実Read、SQL、Owner受理、外部Consumer実受領、Plugin Buildの実測は**NOT RUN / NOT ACCEPTED**。正式なSource/ABI/Runtime/DSL変更や#1119の既存Gate更新を要求しない。

## 69. 組織分割・統合時の業務責任：後継組織、未決案件、実行資格の非自動継承（2026-11-06、採用前）

### 69.1 第68節の実Read優先を維持したまま検討対象を拡張する

本節は§67の責任継承と§68の実Source→Context→Provider Readを踏まえ、**1対1の異動だけでなく、1対多の分割・多対1の統合・組織廃止・同一識別子の再利用**を区別する。組織図の後継線は、次の四つを自動的に確定しない。

1. **Identity continuity**：旧OrgUnitと新OrgUnitが同じEntityであるか。名称・業務・構成員・事業所の一致からOrgUnit IDの継続を推論しない。
2. **Successor correspondence**：後継関係とその軸・有効期間・Source。D1→D2,D3の後継候補や、D1,D2→D4の統合があっても、対応関係はそのままCase担当の移管を意味しない。
3. **Business responsibility disposition**：進行中Case、未決の質問・期限・手作業・外部手配、承認待ち、既存の決定履歴を、それぞれ継続・引継ぎ・保留・終了・再審査等の受理済みBusiness Procedureで扱う。これらの分類は検収用の説明であり、共通Runtime enumを新設しない。
4. **Current authority and effect**：実行者の現在Principal/Host Grant、Target、row version・Operation identity、ProviderのCommit/Receipt。業務上の引継ぎが受理されてもHost権限は自動発行しない。

特に[PR #2681](https://github.com/hat47x/tei-platform/pull/2681)の実Native Sourceでは`CaseRecord.handlingUnit`は単一値の**直接Relation**であり、ひとつのCaseへD2とD3を同時に「担当」として保存できる表現ではない。必要なら(a)一つの現担当と複数の協議先を**別Role**にする、(b)担当自体を多重・属性付きRelationに**明示的に実体化する**、(c)正式担当を未決のまま保留する等を**業務Owner受理を条件に**選択する。表示Graphの二本線を理由に既存RelationのCardinalityを暗黙変更しない。

### 69.2 分割・統合の引継ぎはCase集合の完全性と案件別処遇で検収する

`D1→D2,D3`に対して、引継ぎ対象Case集合を`Cases(D1, tenant T1, asOf, knownAt, providerScope)`として**限定された範囲・取得時点・対象種別とともに**宣言する。すべてのCaseを引き継いだというClaimを立てるなら、この入力集合の完全性をProvider Readで観測する必要がある。部分Page、非開示、複数AliasのCohort混合なら`unqualified/unknown`であり、「対象0件」「残件なし」を確定してはならない。

組織改編への**案件別Disposition**は既存Business Data/Relation/Procedure/Ruleの組合せで表現する。新しいCase移行専用Ledger/Registry/Org Workflow Engineは本節の前提にしない。

| 入力条件と引継ぎ候補 | 必要なExpected | 主張しないこと |
| --- | --- | --- |
| C1（D1担当）をD2へ移管し、D1→D2,D3の後継も記述 | C1の担当先候補D2、必要Owner受理、直接RelationのCase ID＋Role＋旧値/期待行版を保持 | D3にも同じC1担当を自動作成、D2のGrantを生成 |
| C2（D1担当）の新担当が未決 | C2を明示的な保留/未割当てとして残し、未決理由・現在の対応責任・期限を追跡 | C2が消えた、対応済み、対象なし |
| 一つのCaseを複数組織が共同処理 | 協議/作業/承認等のRole・Relation粒度・個別責務、必要なら実体化したOccurrenceをOwnerが明示 | 単一handlingUnitへ二つの値を暗黙保存、同じBusiness Effectを二重起動 |
| 旧D1とD2がD4へ統合 | 各旧Case IDと既存判断・未決事項を保存し、対象Caseごとに引受範囲を確定 | 部門集合の重複消去でCaseや履歴が一つに畳まれる |
| 旧部門D1廃止・後継なし | 過去D1を指すCase/Decision/Receiptを履歴として保持、現行処遇は未決で停止 | 過去Relation/判断/監査を削除してよい |
| 同じID/名称D1で別組織を再発足 | Source/Identity/Revision/valid/known境界とOwnerの同一性受理を確認 | ID文字列・表示名一致を同じ組織の継続と扱う |

**検収における保存則の使い分け**：全Case対象集合が独立に完全取得され、期間内の新規・終了・移管・取消が契約で区別される場合に限り、入力とDispositionの対応・二重処理の有無を照合する。組織別Case件数やFTEの単純総和を**無条件の不変量としない**。案件の新規発生・取消、重複所属、複数Role、兼務、工数配賦の変更で値は合法に変わり得る。FTEの合計保存は受理済みの配賦Rule・Measure grain・完全性がある用途だけのClaim（#2593/#2510）。

### 69.3 どの事実を固定し、どの時点で再評価するか

Case C1が組織改編をまたぐとき、**過去の判断（Historical Decision）と現在の処置（Current Disposition）を別の記録**として扱う。

- `validAt`：業務規則/組織関係がいつ有効か。
- `knownAt`：判断時にどのSource・改訂を知り得たか。遡及訂正で過去の当時既知情報を上書きしない。
- 公開組織RevisionとBusiness Procedure/Rule Revision：後継対応と申請中Caseへの新ルール適用を区別。
- 実Provider Read cohort・Scope/Completeness：対象集合の候補を取得した条件。旧Replicaと新Primaryの結果が見た目同数でも同値を推論しない。
- `decisionAt`と現在のPrincipal/Grant epoch：業務候補の決定と実行時の権限判定を区別。
- `operation identity`・実`commitAt`・Receipt/independent post-image：作用の証拠。What-if/Preview/候補選択・RunPlan supplied checkのPASSを実Commitへ昇格しない。

現Native `.tei`のCaseRecordは`caseId`と`handlingUnitId`のみで、`rowVersion`は未定義（§68.1）。C1の`rowVersion=7→8`は**試験Provider入力の仮定**である。CaseのCASを行うには**実Provider row/version binding、Owner受理済み更新対象、現在Grant、同一Operation identityと独立Post-image**を確定する必要があり、旧Caseの合成版番号だけでE4へ進めない。履歴・公開Revision・Source A→B→A・物理Value A→B→Aは別々の失効原因である。

### 69.4 独立Expectedと停止条件（ORG-SM-01〜12、すべてNOT RUN）

固定入力は既存#2596の合成Source・[#2779](https://github.com/hat47x/tei-platform/issues/2779)の分割What-if・#2681のNativeモデル・§68 E2aのCase C1/C2を**再利用する候補**。D3/D4・組織後継関係・C2の未決処遇はこの表の**追加変異**であり、正式TEI実データ/業務制度ではない。期待値は実装結果から計算せず事前固定し、[独立Oracle #2514](https://github.com/hat47x/tei-platform/issues/2514)で判別力を確認する。

| 試験 | 一つの変化 | 独立Expected／拒否境界 |
| --- | --- | --- |
| ORG-SM-01 | D1→D2,D3の後継関係だけ追加 | 組織後継Factは説明可。Case/Grant移管ゼロは実Effectsの非観測でなく、Action非実行の範囲を明示 |
| ORG-SM-02 | C1をD2へ引継ぎ候補化 | 直接Relationの対象はC1＋handlingUnit Role＋旧値D1。D3への自動同時割当てなし |
| ORG-SM-03 | C2の後継担当が不明 | 未決Caseの存在を保持、責任/期限/解決条件を説明。不明をCompleted/Not-foundにしない |
| ORG-SM-04 | D1,D2→D4へ統合、同一Personに複数Membership | Case IDs/履歴を維持し、Person distinctとMembership occurrence・Case countを区別 |
| ORG-SM-05 | 廃止D1の過去判断とReceiptを照会 | Historical Decision/旧Org ID/Rule/valid-knownを保存。現在の部署名で著者を上書きしない |
| ORG-SM-06 | D1を同名・同IDで再利用、意味/Source/期間が変化 | Identity continuity未受理なら同一Orgと推定せず、履歴と当時の判断資格を再評価 |
| ORG-SM-07 | 旧Case集合をpartial Pageだけ読込 | 「すべて移管済み」「残件なし」「全件二重なし」を`unknown`。既知のC1 Readは限定して表示可 |
| ORG-SM-08 | Replica/PrimaryでAs-of/Known-atが異なる | 同じ件数/同じSnapshotラベルでも同一Cohortとしない。Scope/Actual Row witnessで確認 |
| ORG-SM-09 | 直接handlingUnitを多重Relationへ変更 | 新Occurrence ID・旧値Mapping・多重度・編集可能方向をOwner受理前に確定しない |
| ORG-SM-10 | 分割後のCase移管ActionでGrantが失効／二段階の一部がCommit | Actual EffectとUnknown/PartialをReceiptで別確認。現在Grant失効は以降のActionを停止 |
| ORG-SM-11 | What-ifではD2が全Caseを担当、Owner未受理 | Previewから正式Published Org/Responsibility/Grantを生成しない |
| ORG-SM-12 | AIが後継組織表と担当先を推測、未決項目の根拠が欠落 | Candidate/引用範囲/不足問を表示。Current GrantやOwner意味を推定せず、未受理Caseは保留 |

「正常入力における移管先の一意性」は実体化Relation/複数役割の選択を妨げる**普遍的な公理ではない**。このScenarioで直接`handlingUnit one`を採用する場合のContractである。複数Orgの共同処理を必要とするなら、別Roleか実体化Relationを明示的に設計し直す。

### 69.5 最小実装順序とOwner分担

| 段階 | まず実証すること | 未実証なら止めること | 既存担当 |
| --- | --- | --- | --- |
| P0-E2a | 一つのC1→D1実Provider Read、対照C2、caseId/Role/Field/Scope/Read completeness、現在Consumer | 実Case/Org Persistence・Function Context接続が不在なら`product-read-not-connected` | #2586/#2506/#2622/#2628 |
| P0-M | 独立合成でD1→D2,D3とD1,D2→D4の意味、直接/実体化Relation、未決/歴史的判断、Case disposition | 部門後継だけでCase集合やGrantを導出しない | #2386/#2510/#2514/#1126 |
| P1-E2b | 既存Membership時点/Source/Query依存/部分集合のProduct化、分割前後のCase入力集合completeの証拠 | KnownAt/Scope/Historyが不明なら対象全件の引継ぎ完成を主張しない | #2586/#2582/#2628/#2593 |
| P1-Effect | Ownerが受理したCase別処遇、Current Host Grant、C1物理Version Binding、Operation identity→実Commit/unknown/Receipt/独立再Read | 合成Version7や別Function PG CASからOrg Case Effect成功を導出しない | #1125/#1129/#1174/#2564/#1163 |
| P2 | Org改編公表・DB旧新Cutover・Plugin Build/Consumer改訂での再資格 | 外部Provider全体の単一Txや全Case一括原子性を未実証のまま保証しない | #2555/#951/#1130/#2516/#1119 |

**他チャットとの境界**：#2779のWhat-ifは実Case Effectでない。#2586 E2a/E2bを新たな独立製品Readerへ置き換えず、#2510の既存Pressure Corpusへ試験変異を渡す。#1125はBusiness Procedure/Decision、#1126はRelation/Cardinality/Key、#1174はHost/実Effect、#1163は同一Attempt Evidence、#2514は独立Expected。組織データは通常のTEI Dataであり、一律の専用ACL/IdP/Host/Workflowは追加しない。

**現時点の資格**：本節はdocs-onlyの提案。ORG-SM-01〜12の製品/合成試行を新たに実行したものではない。#2596 merged合成Node Reference、#2681 Native E1、#2779 What-if Draft、#2889 toy Runner、別FunctionのPG CASはそれぞれ限定的な過去の証拠。実Org Case E2/E4、実Host Grant/Provider/組織改編の公表/Owner業務意味受理はNOT RUN。#1119の現行Gate優先・mainは変更しない。

## 70. 組織モデリングとマルチテナントの一体設計：共有する意味と独立する分離保証（2026-11-06、採用前）

### 70.1 検討結論：一体設計。ただしTenantをOrgの下位型へ固定しない

本節は「Tenantを組織モデリングに包含できるのではないか。直交する固有概念は分離し、共通関心を分断しない」との検討依頼に対する採用前の設計案である。**共通のData/Relation/Rule/Function/Business・Modeler/SHO/Queryの意味基盤上でOrganization ProfileとTenant/Delivery Isolation Profileを合成する**。TenantをOrgUnit、LegalEntity、Customer、Account、Workspace、Deploymentと同一視せず、業務利用主体と実隔離対象/運用境界との明示Relation/Bindingを設ける。業務Tenant Accountは通常のBusiness Dataとして表現できるが、**Tenant Isolationの現在の強制保証は組織関係だけからは成立しない**。

- 採用済み[ADR-0036](../adr/0036-delivery-forms-as-plugin-composition.md)：提供形態はPluginの選択・構成、SaaS分離は共通Delivery能力。Pluginの選択だけで本番の実隔離が証明されたとはしない。
- 採用済み[ADR-0043](../adr/0043-target-native-artifacts-without-tei-host.md)：TEI独自Hostを必須とせず、対象環境のHost/DB/Storage/Providerが実保証を強制。
- 採用済み[ADR-0044](../adr/0044-authentication-not-a-core-concern.md)と[ADR-0019](../adr/0019-authentication-capability-boundary.md)：認証方式はCoreに固定せず、Application AuthN/AuthZ、Plugin/Runtime Permission、現在Host Grantを区別。
- [組織Issue #2386](https://github.com/hat47x/tei-platform/issues/2386)と11/1のOwner訂正：通常組織Dataは通常のDataとして読み・結合・表現でき、組織管理という理由だけで特別ACL/OS隔離を義務づけない。一方、Tenant-scopedと明示されたResourceの越境、個別の保護指定、外部開示、実Effectは別の実行資格を要する。
- [提供形態Issue #2020](https://github.com/hat47x/tei-platform/issues/2020)はclosedだが、その完了項目・Referenceの**実証範囲**と、未実施の本番SaaS/DB/API/全Resource分離を混同しない。

**新しい固定Core Tenant Entity/Schema、組織専用ACL/Identity Provider、第二Authorization Engine、万能Host/Runtimeを作らない**。本節は既存ADRを変更する新ADRの採用ではない。正式な変更判断が必要となった場合はOwnerに新ADR案として提示する。

### 70.2 三案比較：包含、完全分離、共通意味＋直交保証

| 案 | 利点 | 反例と判断 |
| --- | --- | --- |
| A. TenantはOrgUnit/LegalEntityの一種 | 一法人＝一Tenantの小規模案件は自然 | 一企業がdev/prod・地域別に複数Tenantを使う、一Tenantが複数法人を収容、個人利用者Tenant、組織間共同作業、同じDeploymentに多数TenantなどでIdentity・Grant・Storage分離を誤るため一般化には不採用 |
| B. TenantとOrgは完全独立した意味正本/UI/Relation | Delivery/Storage/Host責務を分割しやすい | Person/Org/Case/Customer/Resourceの相互関係が二重正本となり、編集・意味追跡・組織改編・提供先変更が断絶するため不採用 |
| **C. 共通意味基盤に二つのProfileを合成** | OrgのBusiness Fact/Responsibilityと、Tenant/DeliveryのIsolation/Policy/Provider実現を明示Bindingして一体観察・差分・説明できる | 採用候補。Binding・必要証拠の網羅・実Provider強制と現在Grant・配備世代の資格をテストで検証 |

これは「同一の概念」でも「無関係な二製品」でもなく、**同一の意味空間を共有する直交的なFacet/Contract**の組合せである。直交性は全てのRelationが無関係という意味ではなく、Identityと失効要因・実施責務が相互から自動導出されないことを意味する。

### 70.3 共通の関係とTenant固有の責務

| 意味の軸 | 標準Data/Relationで共有するもの | Tenant/Deliveryに固有の適合・実強制 |
| --- | --- | --- |
| 利用主体・同一性 | Person、LegalEntity、OrgUnit、Customer、Service Subscriber、Business Role、Membership、Case | SubscriberとTenant分離境界は1:1に固定しない。外部verified issuer+subject、Tenant内Accountは別識別子 |
| 時間・組織改編 | validAt/knownAt、Org後継、Case未決事項、過去Decision/Receipt | Tenantのcreate/suspend/migrate/offboard・Data residency/Retention/BackupはDelivery側。Org改編でTenantやGrantを自動移行しない |
| データ所有・利用対象 | Dataset/Data Owner、Function、Business Procedure、Source of Record、共有Reference | Tenant-privateか明示Sharedか、保護指定Field/Resource/Consumer、Tenant別Data Route/Scopeを明示。組織Dataに一律Tenant ACLを追加しない |
| 認証・許可 | 業務上のActor/Approval Candidate、Principal Link、Delegation、Role、Grantの必要Contract | 信頼できるHost/AuthorizationがCurrent Principal/Tenant/Grantを確認。Client指定Tenant、Org所属、Manager線やGraphをGrantへ自動変換しない |
| Provider/配備 | Workspace、Target、Artifact、Query/Function Context、DB Alias、Environment、Operation/Receipt | 共有行分離・別Schema/DB・専用配備、Key/Cache/Search/Queue/Log/Export/AI送出の境界と実観測。Tenant≠Workspace≠Deployment |

考えられるtyped Relationは、Service SubscriberがどのTenantを利用するか、どのOrgがそれを管理するか、Datasetを誰が所有するか、どのDeploymentにTenantを配置するか、どのAccountが検証済みPrincipalに対応するか、という**明示された関係**である。これは概念例であり固定DSL構文ではない。**組織図やTenantの図上で線をつないでも実Grantや実Reader Scopeは付与されない**。必要なProvider/Host側のBindingを明示して適用する。

### 70.4 分離の不変条件と通常Dataの自由な参照を両立させる

1. **Resource相対の境界**：Tenant-scoped Resourceとして宣言されたData/Action/Export/Secret/Receipt等は、実行時に許可のあるTenant/Scope以外からは既定拒否。明示的な共有Dataや共同作業は別の資格付きAccess/Disclosureとして扱う。通常のOrgUnit/Membership/Org図を一律非公開扱いしない。
2. **権限の供給元**：Client送信tenantIdや業務Personの所属ではなく、verified Principal/SessionとHost/Provider側で選択・確認した現在のTenant/Scope/Grantを使用。テナントの切替や部門の改編で旧Grant/Query結果を再利用しない。
3. **実行順序**：認可済みTenant Scope・個別Resource Scopeを、Client Filter/Sort/Limit/Count/Aggregate/Export等の前に実Providerで強制。全Queryを共通SQL文字列改変で書き換えるのではなく、選択したProvider/Realizationで実現できる範囲を検証し、できない操作はunsupported/拒否。
4. **非出力依存と推論**：NULL ASによるField値マスクでも、隠れたORDER/COUNT/存在・タイミングやキャッシュから情報を推論し得る。安全なReadと、Consumerへ許されるDisclosureを別Claimとする。
5. **物理配置独立**：Logical TenantのIdentity/Customer/Org/Caseの業務意味と、現DB・Deployment/Region/Keys/Artifact世代を混同しない。1 Tenant複数Deployment、複数Tenant同じGo単一Binary/DB、地域移動などは用途に応じ選択。
6. **部分失敗**：越境拒否と0件/Not Found、Provider unreachable、partial、Consent revoked、Commit unknownを区別。拒否される側の存在を過剰に開示しない。エラー/診断は信頼できる開示契約で提供する。

ADR-0036のPluginは必要Isolation能力と適合契約を提供するが、**Plugin自身の自己申告で実アクセス経路の分離保証を確定しない**。対象Host/DB/Storageでの実強制と独立Read/拒否観測が必要（#1118/#1174/#1163）。

### 70.5 実装の証拠：実ファイルReferenceと実PostgreSQLは別の保証

- [merged #2052](https://github.com/hat47x/tei-platform/pull/2052) の File Tenant Isolation Reference はos.OpenRootによるTenant rootのRead/Write、別Tenant/絶対Path/Parent Traversal/Symlink拒否とDenialを持つ。現mainの tools/reference-tenant-isolation/plugin.json は **DB行認可・外部API隔離・Process/Network sandboxを保証しない**と明記。Delivery Profileからの実選択・本番SaaS/組織対応までは未証明。
- #1656/#1769の[Scoped PostgreSQL E2E](../../reference/web-api-contract/POSTGRES_SCOPED_E2E.md)では、Tenant/Customer別の明示SQLと使い捨て実PostgreSQLの限定試験の履歴がある（#1656の2026-10-14記録：PR #1801、PG16.15でTenant/Customer双方の限定PASS）。**権限材料は固定合成Grant**で、実IdP/現在Business Authorization/失効との原子的強制、RLS/全API/実運用は未証明。E11/E12には非公開orderedAtが結果順序/Topへ影響する既知の漏洩反例がある。
- [open #2681](https://github.com/hat47x/tei-platform/pull/2681) のOrg Native E1は実Data/Relationの定義をLoad/Parseする範囲。CaseRecord/OrgUnitのProvider実データ・Function Data Context・実Reader・Tenant組織複合Authorityの証拠にはならない。
- [Issue #2020](https://github.com/hat47x/tei-platform/issues/2020)のclosed/チェック済みと、全製品Route/本番Tenant分離の完了は別Claim。閉鎖Issueの履歴や実Referenceは保存し、残余の製品適合は既存#1656/#1769/#2586/#1174等へ引渡す。

外部比較：[Azure Multitenant tenancy models](https://learn.microsoft.com/en-us/azure/architecture/guide/multitenant/considerations/tenancy-models)はCustomer/Tenant/Deploymentを分離し、[AWS SaaS Architecture Fundamentals](https://docs.aws.amazon.com/pdfs/whitepapers/latest/saas-architecture-fundamentals/saas-architecture-fundamentals.pdf)はAuthN/AuthZ成立だけではTenant Isolationとならないと説明する。TEIへの取り込みは**この外部事実を参照した設計仮説**であり、実製品保証の証拠ではない。

### 70.6 共通Sourceで反証するORG-TN-01〜12（すべて追加試行NOT RUN）

試験の既存土台：#2510組織Corpus/#2596合成Source、#2681 Native E1、#2020 File Tenant Reference、#1656/#1769 Tenant/Customer PG Scoped Query、#2586 Case Read E2a。Expectedは実Provider出力から自動生成しない。以下は各既存Fixtureに一つずつ追加する**変異と独立Expected候補**であり、統合試験実行済みではない。

| 試験 | 変異 | 期待する拒否/保存 |
| --- | --- | --- |
| ORG-TN-01 | 同じLegalEntityがdev/prod二Tenantを利用 | Org同一でもTenant Data/Current Grantは別。自動越境不可 |
| ORG-TN-02 | 一Tenantに複数LegalEntity/OrgUnit | Org軸は自由にQuery可能、Tenant共通だから業務Grant一律開放とはならない |
| ORG-TN-03 | P2がA/B法人に兼務、別Tenant Account | Person同一はPrincipal/Account/Grant同一を意味しない。BのEffectは現Grantなければ拒否 |
| ORG-TN-04 | D1→D2組織改編、Tenant/Deployment変更なし | Org後継からTenant移動・Grant発行・Case移管を自動実施しない |
| ORG-TN-05 | Tenant DB/Deployment移動、Org意味は同じ | Provider/Keys/Artifacts/Read cohort/Consumer/Receiptを再資格化、Business Meaningは無断変更しない |
| ORG-TN-06 | ClientがB Tenantを自称、verified Host ScopeはA | BのPrivate Resourceへ実Read/Write前に拒否。ClientはAuthorityではない |
| ORG-TN-07 | 共有SQL表でTenant A/Bの高順位IDを混在 | AのFilter/Sort/Top/CountにBのデータを混入させない。Scope first |
| ORG-TN-08 | 出力Fieldはマスク、非公開ORDERだけ変化 | Raw Fieldマスク成功とConsumer Disclosure合格を分離。順序からの推論は未解決 |
| ORG-TN-09 | 同じDataにFile/DB/API/Cache/Search/Export/AI経路 | File Reference PASSは別Routeの隔離保証を満たさない。Required Route別に実観測 |
| ORG-TN-10 | 明示Shared DatasetとTenant Private Caseが共存 | Sharedを無条件拒否せず、Private越境はdefault deny。共有用途・Scopeを別契約 |
| ORG-TN-11 | 明示Cross-tenant協業と委任の期限切れ | 組織候補・相手側Host・現在Grant・開示・Effectを分離。失効後の旧結果を再利用しない |
| ORG-TN-12 | Local Studio/単一Workspace・Tenant Plugin未選択 | 認証/常駐SaaS/Tenant列なしでも通常Org Modeler・Readが成立する。未選択Isolationは保証しない |

### 70.7 反映先と判断保留

- **意味一体化**：#2386/#1126はTenant/Org/LegalEntity/Person/Customer/Workspace/Deploymentの同一性と非自動導出、#2510はORG-TN-01〜05/10/12のCorpus判別。新Org専用Host/ACL、固定Tenant Core、別の共通Graphを作らない。
- **分離実現**：#2020/ADR-0036のPlugin能力、#1043/#1118の信頼済みHost/Invocation Context、#1656/#1769の実Provider Scoped Read、#1174実Effectを使いORG-TN-06〜09/11をRoute相対に検証。新しい万能Isolation EngineをCoreへ追加しない。
- **最初のProduct E2 Readを維持**：§68/#2586のC1→D1実Provider Readから着手し、Trusted Tenant Scope/Field/Row/Completeness/Consumer/独立Expectedを追加のCross-scope負例で検査。Org E1＋File Reference＋別PG成功を合算してE2E合格としない。
- **Delivery/Build**：#951/#1130/#1251で選択Plugin/Used/Target/Artifact、#2555でDB移行、#1163で同一AttemptのEvidence/Receipt資格を既存契約に渡す。#1119のCritical Pathの順序は変えない。

Owner保留は(1)Service Subscriberに対応する論理Tenantをどこまで推奨Profileに含むか、(2)最小Isolation capabilityと必須対象Resourceの範囲、(3)共有/例外・共同利用と管理者権限の適用契約、(4)closed #2020の残余をどの現役Issueが引き取るか。**この文書だけでADRの新採用やOwner意味受理を宣言しない**。正式ADR更新が必要になれば新ADRを提案する。

**状態**：docs-only設計。ORG-TN-01〜12の新Go/実Provider/GUI/Host/DB統合テスト、実SaaS全Route Isolation、現Ownerの業務受理はNOT RUN。現行File Reference/PG限定試験の成功と安全上の未実証範囲を分離。main・既存ADR・実Codeは変更しない。
