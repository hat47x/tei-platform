# 理想の利用像を製品の受入へつなぐ計画

- **状態**：進行中の計画。G01〜G64を引き継ぎ、G65〜G71を加えたところ。各項目の成立状況は項目本文に記し、この行は**最新の追記節の日付**とともに更新する（現在の最終追記は 2026年11月19日・DPC-16a）。
- **この計画は設計書の読書きから実行結果の確認、分野別の標準構成、導入・変更・引継ぎまでを対象とする。**
- 作業と評価の入口は [#3796](https://github.com/hat47x/tei-platform/issues/3796)。G01〜G71はこの計画の引渡しを追うための項目IDである。G01〜G64を引き継ぎ、案件の一巡に必要なG65〜G71を加える。正式な製品要求や独立した試験番号は既存の正本を使う。
- 実装方法は[製品設計](../design/PRODUCT_COMPLETION_DESIGN.md)、着手順の基準は[開発全体計画](../MASTER_PLAN.md)、現行の実証は[実装状況](../../docs/status.md)で確認する。

## 節の索引

この計画は、状態と判定基準を載せる**このファイル**、および次の3ファイルに分かれています。**このファイルのパスは変わりません。**

- [完成と判断する単位（G項目の判定基準）](PRODUCT_COMPLETION_PLAN_UNITS_2026-11.md): この計画の一部
- [最新の作業単位への接続](PRODUCT_COMPLETION_PLAN_UNITS_LATEST_2026-11.md): この計画の一部
- [CLIを起点とするTEIセルフビルドとPluginの段階的な自己構築](PRODUCT_COMPLETION_PLAN_SELFBUILD_2026-11.md): この計画の一部

- [不足を戻す担当](#不足を戻す担当)
- [G49 B0の実装Referenceから実Source・Native Consumerへの引渡し（2026-11-12）](#g49-b0の実装referenceから実sourcenative-consumerへの引渡し2026-11-12)
- [G49 B1a：独立Native Consumerに実データを渡す際の主体と対象範囲（2026-11-13）](#g49-b1a独立native-consumerに実データを渡す際の主体と対象範囲2026-11-13)
- [G49 B1a-P：B2Cの本人・公開・計測を別資格として検収する（2026-11-14）](#g49-b1a-pb2cの本人公開計測を別資格として検収する2026-11-14)
- [G49 B1b〜B3：購入の確定・公開切替・計測の資格を連結せず照合する（2026-11-14）](#g49-b1bb3購入の確定公開切替計測の資格を連結せず照合する2026-11-14)
- [プロセス・イベント・応答を共通の意味から説明する（設計候補）](#プロセスイベント応答を共通の意味から説明する設計候補)
- [案件の一巡で追加した七つの作業](#案件の一巡で追加した七つの作業)
- [最初の申請を、部品の成功から案件の成立へ進める](#最初の申請を部品の成功から案件の成立へ進める)
- [依存に沿って進める](#依存に沿って進める)
- [最初に通す五つの利用](#最初に通す五つの利用)
- [最新の横断検証を実Consumerの受入へ接続する（2026年11月14日）](#最新の横断検証を実consumerの受入へ接続する2026年11月14日)
- [プロセス・イベント・応答を共通の意味から説明する（設計候補）](#プロセスイベント応答を共通の意味から説明する設計候補-1)
- [進行の記録と完了条件](#進行の記録と完了条件)

## 不足を戻す担当

各担当Issueには以下の範囲に属するG項目の作業と正負の受入条件を引き渡す。実装・実行結果はそのIssueと既存のEvidenceに記録する。

| 範囲 | 製品として揃えること | 担当 |
| --- | --- | --- |
| G01〜G07 | 全体案内、通常の編集、診断、改名、復旧、実行の追跡、応答性能 | [#1124](https://github.com/hat47x/tei-platform/issues/1124)、[#3788](https://github.com/hat47x/tei-platform/issues/3788)、[#3789](https://github.com/hat47x/tei-platform/issues/3789)、[#3790](https://github.com/hat47x/tei-platform/issues/3790) |
| G08〜G12 | 同一性、関係、数量、欠測、項目Profile、時点、導出と失効 | [#2495](https://github.com/hat47x/tei-platform/issues/2495)、[#3816](https://github.com/hat47x/tei-platform/issues/3816)、[#3791](https://github.com/hat47x/tei-platform/issues/3791)、[#2600](https://github.com/hat47x/tei-platform/issues/2600) |
| G13〜G20 | 実Read、状態・判断、合成保証、編集保存、現在権限、外部連携、公開確認 | [#2586](https://github.com/hat47x/tei-platform/issues/2586)、[#1125](https://github.com/hat47x/tei-platform/issues/1125)、[#3278](https://github.com/hat47x/tei-platform/issues/3278)、[#1174](https://github.com/hat47x/tei-platform/issues/1174)、[#3796](https://github.com/hat47x/tei-platform/issues/3796) |
| G21〜G29 | 実Provider選択、入出力、構成と配布、独自差分、外部接続、移行、Target、初回利用、セルフビルド | [#1251](https://github.com/hat47x/tei-platform/issues/1251)、[#951](https://github.com/hat47x/tei-platform/issues/951)、[#3267](https://github.com/hat47x/tei-platform/issues/3267)、[#3270](https://github.com/hat47x/tei-platform/issues/3270)、[#1168](https://github.com/hat47x/tei-platform/issues/1168) |
| G30〜G36 | 確定データ、固定・可変・混合版面、PDF/Excel、既存帳票、画像移行、発行運用、符号の実読取り | [#3815](https://github.com/hat47x/tei-platform/issues/3815)、[#3820](https://github.com/hat47x/tei-platform/issues/3820)、[#3798](https://github.com/hat47x/tei-platform/issues/3798) |
| G37〜G44 | 標準表現型としての複合表現、混在座標、多次元、時間、入力・逆編集、Browser/Wasm、科学処理 | [#3827](https://github.com/hat47x/tei-platform/issues/3827)、[#3821](https://github.com/hat47x/tei-platform/issues/3821)、[#4133](https://github.com/hat47x/tei-platform/issues/4133)、[#4122](https://github.com/hat47x/tei-platform/issues/4122) |
| G45〜G48 | 色、精度、資源の上限と代替、VR、実物との状態照合 | [#3827](https://github.com/hat47x/tei-platform/issues/3827)、[#3790](https://github.com/hat47x/tei-platform/issues/3790)、[#1174](https://github.com/hat47x/tei-platform/issues/1174) |
| G49〜G53 | 高度B2C、多言語・アクセシビリティ、AI拡張、用途限定文脈、CLI/MCP/VUIの共通操作 | [#3509](https://github.com/hat47x/tei-platform/issues/3509)、[#3796](https://github.com/hat47x/tei-platform/issues/3796)、[#2515](https://github.com/hat47x/tei-platform/issues/2515)、[#2516](https://github.com/hat47x/tei-platform/issues/2516)、[#3503](https://github.com/hat47x/tei-platform/issues/3503) |
| G54〜G60 | 独立検証、証拠の帰属、多分野の要求化、案件対応率、総費用、資産の再利用、計画の更新 | [#2514](https://github.com/hat47x/tei-platform/issues/2514)、[#1163](https://github.com/hat47x/tei-platform/issues/1163)、[#3791](https://github.com/hat47x/tei-platform/issues/3791)、[#3796](https://github.com/hat47x/tei-platform/issues/3796)、[#2018](https://github.com/hat47x/tei-platform/issues/2018) |
| G61〜G64 | DSL文法と互換、外部形式の取込・交換、オフライン再同期、継続運用と復旧 | [#1063](https://github.com/hat47x/tei-platform/issues/1063)、[#2621](https://github.com/hat47x/tei-platform/issues/2621)、[#3270](https://github.com/hat47x/tei-platform/issues/3270)、[#2597](https://github.com/hat47x/tei-platform/issues/2597)、[#3796](https://github.com/hat47x/tei-platform/issues/3796) |
| G65〜G71 | 業務資産、検索、通知、外部契約、継続イベント、デバッグ・模擬実行、利用者のライフサイクル | [#4426](https://github.com/hat47x/tei-platform/issues/4426)、[#4427](https://github.com/hat47x/tei-platform/issues/4427)、[#4428](https://github.com/hat47x/tei-platform/issues/4428)、[#2542](https://github.com/hat47x/tei-platform/issues/2542)、[#3274](https://github.com/hat47x/tei-platform/issues/3274)、[#3789](https://github.com/hat47x/tei-platform/issues/3789)、[#3412](https://github.com/hat47x/tei-platform/issues/3412) |

## G49 B0の実装Referenceから実Source・Native Consumerへの引渡し（2026-11-12）

- **実装済みの限定足場**：[PR #4506](https://github.com/hat47x/tei-platform/pull/4506)は修正後HEADの健全性・Cache・既知脆弱性CI成功を確認してmain統合（`8c3d1a55`）。`tools/reference-b2c-change-inspector`の明示Graph/Scopeの到達検査と固定Expectedは**合成read-only Reference**であり、実Nativeコード解析・公開許可・Provider/Commerce/Experiment検証ではない。G49受入計画の[PR #4499](https://github.com/hat47x/tei-platform/pull/4499)と[PR #4512](https://github.com/hat47x/tei-platform/pull/4512)もmain統合済み。
- **B0-S0（同一Loadの実Source観測）**：[PR #4517](https://github.com/hat47x/tei-platform/pull/4517)はexact-headの全体健全性・Cache・既知脆弱性検証成功後にmain統合（`2374f338`）。既存`workspace.Load`＋`BuildSourceIndexFromLoad`＋`InspectionFromLoad`を用いる**局所Go試験**で、Source A→B→A、Load後のファイル変更、Workspace manifestの同一性差分、別Root拒否と実Queryの出典を対照する。**製品B0-S1の実Native依存解析の合格ではない**。Load時ByteからのIndexは原子的な多ファイルSnapshot、Imported Provider/Native依存の閉包、Current Grantの証明ではない。
- **B0-S1（次の実装担当）**：[Issue #4518](https://github.com/hat47x/tei-platform/issues/4518)で`Workspace + Qualified Subject/occurrence + Source revision + 既存Operation/Context`から、案件が明示したNative Touchpoint/Action/Consumer Bindingへ限定投影する。Required/Observed/Resolved/Unresolved/Excludedを**用途と質問に相対的に**診断し、未探索のJS/CMS/Edge/外部Tagはunknownとする。Native UIへの項目追加はDB列の作成ではなく、Data/Function Mappingがない場合は未対応として診断する。明示的なData項目削除でMappingが失効してもUI要素は残り得る一方、未取得・非開示・partialを削除として扱わない。`SELECT *`／`alias.*`／`NATURAL JOIN`などの暗黙的な列集合・結合条件への依存は、明示列の参照が0件でも影響候補とし、実Schema/Queryの取得範囲が不足する場合はunknownとする。既存#2582のClaim単位Required Setに従い、影響外と証明できるContextは保持し、影響範囲だけを再検証する。未MappingのNative UI項目はDraftでは保持できても、必要なBindingを欠いた公開・業務Actionを検証済みとしない。削除・改名・DDLの実Applyは既存Data/Schema Ownerが所有し、Source/Scope/Selectionの再確認なしに自動付替えしない。完全なNative Source解析、第二Source Reader/Graph Resolver/Hostは実装しない。
- **問い相対の欠落と再利用**：既存[#2582](https://github.com/hat47x/tei-platform/issues/2582)のRequired Set／Consumer Scopeを利用し、当該変更の到達先・明示的Requiredに接続する欠落は未解決として保持する。一方、無関係な未知Node・未解決Edgeが存在するだけで全Consumerを失効させない。[PR #4530](https://github.com/hat47x/tei-platform/pull/4530)は合成read-only検査の過剰失効と必要依存の見落としを正負テストで抑止し、exact-headの健全性・Cache・既知脆弱性CI成功後にmain統合済み（`8d9a0d97`）。`WHERE`にのみ使う非表示列、`NOT EXISTS`等の否定条件、集計・結合とSource/Schemaの版差を「明示出力列0件＝影響なし」に含めない。実Queryの演算依存は#2387のOwnerに残し、B0に第二SQL解析器を加えない。
- **次の最小受入（B0-S1a）**：[#4518](https://github.com/hat47x/tei-platform/issues/4518)で公開合成Native PDPの**一つの明示Field Binding**を、既存Workspaceの**一つの実Canonical Subject/Source occurrence**と同一Reader結果で照合する。#3262が所有するRequired Universeの列挙根拠、#2586のProvider選択と実Read、実Consumerに到達したResult Scope、#4503/#2516の用途別開示・実送出、現在のGrantを、別の証拠欄として記録する。Toolのページ・End markerが欠落した応答や未取得Native/CMS依存を「閉包済み」としない。対象が一意に解決してもSourceの値Span・書込権限は別条件であり、[#4533](https://github.com/hat47x/tei-platform/issues/4533)の操作単位逆編集の実測をNativeからの自動Source書戻し許可へ拡大しない。**新CLI/API名、第二Reader/Registry、Nativeの必須TEI Runtime、公開Gateは導入しない**。
- **B0-S1aの局所到達とB1aの受渡し（2026-11-13）**：[PR #4540](https://github.com/hat47x/tei-platform/pull/4540)をexact-head CI3種成功後にmain統合（`305e024c`）。一つの宣言Native PDP Fieldを実Workspaceの`semantic-attribute`／Source occurrence／Source bytes／Workspace Rootへ同一Loadで束縛し、誤Target・Source driftを拒否する**Go test-onlyの証拠**を得た。Native/Edgeは入力者が申告した仮説で、ブラウザー・Provider・Consumerの実動作を観測していない。対して[#2586](https://github.com/hat47x/tei-platform/issues/2586)の[PR #4539](https://github.com/hat47x/tei-platform/pull/4539)は、実PostgreSQLへのEnvironment束縛・Query実行・Raw Rows→Function Data Context・独立Reader比較を使い捨てDB上で試行し、exact-head CI成功後にmain統合済み（`ee1af44c`）。**製品の`tei` CLIではなく、別プロセスの限定Reference CLIによる受領**である。Product `tei` CLI接続、独立Native Consumerの実受領、接続先の物理同一性（現状host-asserted）、現行Grant・Owner受理は未実証として残す。B0-S1aの`native-pdp.order-id → semantic-attribute:sales.order.order_id`は、#4539の`order_entry.recent_orders`/`:from`や物理`public.orders.order_id`との正式なMappingではない。近似名・同じSQL Source digestだけでFunction入力・物理列・Provider対象を自動結合しない。#4539では`:from`がQueryの`input`として未宣言（`declaredByQuery=false`）であるため、Native側のTyped Input契約の確認が残る。次のB1aは**同一Attemptの実Product Query/Providerと、Nativeまたは独立CLI Consumerが実際に受け取ったContextを照合**する。RLS/列権限/マスク/0行での`unestablished`、ページ・終了マーカーの欠落、実ReadとBrowser公開・業務Effectの違いを保持し、別Readerによる一致を実Consumer受領へ昇格しない。
- **R0/R1の負の依存とSource存在（B0-S1追加負例）**：入力に`BaseRevision/CandidateRevision`があっても、B0-Rの`Edges`は一式の申告Graphであり**両世界のEdge差分や実Consumed Closureの観測ではない**。R0にあった`Source → Function/Consumer`の依存辺をR1で削除・別Subjectへ再束縛した場合、R1の変更元からConsumerへ到達0でもConsumer不変とは断定しない。旧辺の依存先を変更候補・未知のまま保ち、R0/R1のSource・対象・方向・Scopeを揃えた比較と独立Expectedを[#4518](https://github.com/hat47x/tei-platform/issues/4518) N16／[#2582](https://github.com/hat47x/tei-platform/issues/2582)へ渡す。`SELECT *`／否定述語／Dialect別SQLの新規候補追加も**変わらない元SQL byteだけでは選択・結果・作用の不変を証明しない**ため、Queryの実選択は#2622/#2586 HJ-08で扱う。また、単一Subject参照0件とSubject不存在を分け、[実測Issue #4577](https://github.com/hat47x/tei-platform/issues/4577)と修正PR #4584のCI・採用状況を独立確認する。第二Query Parser/Graph Solver/Registryを作らない。
- **問い相対の旧依存辺の検収（N16/N17）**：明示されたR0-only依存辺から旧Consumerを影響候補に残す限定Referenceは[main #4591](https://github.com/hat47x/tei-platform/pull/4591)へ統合済み（`8709aae7`）。ただし、旧辺すべてを変更元とみなすと**当該Required Consumerとは無関係な削除辺**や、別のRelease ConsumerへのR1下流分岐まで誤って失効させ得る。[PR #4592](https://github.com/hat47x/tei-platform/pull/4592)でR0-only辺とR1候補辺の**問い相対Required上流集合**だけを旧辺変更の対象とする修正・二段旧依存削除・無関係下流Siblingの独立Expectedを提案中。明示`changed`の通常到達は別扱いにする。N16/N17の申告Graph上の成功はR0/R1実Source読取・Imported Source／Native/Queryの完全な依存探索の証明ではない。#3262がRequired Universeの取得根拠、#2582が局所再取得を所有する。#4592のCI・main統合は別確認。
- **Studio同一HEADの実Windows B0とBuild Intentの断線**：[統合Draft #4587](https://github.com/hat47x/tei-platform/pull/4587)の実Windows CIは、一つのexact HEADで生成Inspector readerの使用・配信Workbench JS byte一致・Native Wails WebView2を確認（[#4583 B0](https://github.com/hat47x/tei-platform/issues/4583)）。ただしDraftであり、**N0 Inspector Contract→N1 PoC B Go/TS→N2 esbuild/Embed→N3 nested Studio Wails exeの全工程がTEI BuildIntent/実Builderへ宣言・実消費対応したことは未実証**。B1には変更前のBuild依存辺が削除された場合の実Consumed残留、無関係な旧Sourceの過剰再Build、別HEADの成功の継ぎ合わせをそれぞれ独立負例として追加する（[#4583のBD-07〜09](https://github.com/hat47x/tei-platform/issues/4583#issuecomment-6846881454)）。B2 Stage1実TEI Process→Stage2 Desktop、B3 Stage2 WebView2は別のNOT RUN資格。TEI Studio全体のセルフビルドはB2Cの新Hard Gateを増やさず#2831/#1824で優先する。
- **B0-Rの宣言入力検証とStudio優先度（2026-11-13）**：既存のJSON入力が重複項目・Case Shadow・容量超過により曖昧だった問題は[main #4565](https://github.com/hat47x/tei-platform/pull/4565)で修正済み（`8a119731`）。UnicodeのSimple Fold迂回は[#4580](https://github.com/hat47x/tei-platform/pull/4580)の未マージ修正候補で、確認時のexact-head健全性CIは**gofmt不一致で失敗**。製品全体の最優先は[#2831](https://github.com/hat47x/tei-platform/issues/2831)／[#1824](https://github.com/hat47x/tei-platform/issues/1824)の**実TEI Studio Desktopセルフビルド**であり、[生成Inspector部品の実Windows試行Draft #4572](https://github.com/hat47x/tei-platform/pull/4572)と[生成Desktop WebView2検証Draft #4579](https://github.com/hat47x/tei-platform/pull/4579)は区別して扱う。全体計画main[#4581](https://github.com/hat47x/tei-platform/pull/4581)に不足したBuild graph／実Builderの接続工程を反映済み。B2Cは同じFunction Contextの異質Consumerとして並行し、Studio P0への新規Hard Gateを設けない。
- **順序と証拠の上限**：#2586の実Function→実Query/Provider→Rowset→Function Data Context→ConsumerをP0に維持し、B0-Sの完成をHard Gateとしない。#4350 DF-X06は標準表現/Nativeの異質Consumerの同一意味を検査。#4496/#4515は固定Subject/Scope/Read epoch/操作資格を所有し、#4507/#4514のSource-only driftでは同byteの復帰とSource/Authorityの現行性を区別する。B1a実Native Consumer、B1b実Commerce Effect/別Read、B2実配信/Exposure/Consent、B3のCVR・利益因果評価は**別の未実証資格**。
- **性能・プラグイン・Evidence**：#2018でH0 Native単独/H1 TEIのBuild時契約/H2任意Experiment Adapterを、同じ変更・独立Expectedと導入/改訂/運用費用で比較する。#951/#4198/#3278のProvider/Graph/Traitは実選択と実呼出しを照合。#4307/#2516に従い非公開Evidence・その存在情報をGitHubや外部Harnessへ必須送出しない。公開の権限、Consent/Grant、現在価格、実注文Effect、売上改善をB0で宣言しない。

<!-- b2c-b1a-principal-scope-20261113 -->
## G49 B1a：独立Native Consumerに実データを渡す際の主体と対象範囲（2026-11-13）

**最初の対象を実Functionの意味に合わせる。** main [#4539](https://github.com/hat47x/tei-platform/pull/4539)は`order_entry.recent_orders`の実PG Read→Function Data Contextに限定し、main [#4540](https://github.com/hat47x/tei-platform/pull/4540)は申告されたNative PDPの`order-id`項目→Semantic Source一項目の束縛に限定する。両者を同じ実Frontend Functionとみなさない。B1aの最小候補は非公開の合成データによる**read-only注文履歴Consumer**とし、Function/Query Input/Result列・出典・用途・実Consumer受領の対応を[#2586](https://github.com/hat47x/tei-platform/issues/2586)の同一Attemptで検証する。商品詳細PDPを構築するときは、その目的に適した受理済み商品Data/Queryを別途必要とする。

**B2C利用者と組織所属を分ける。** 公開閲覧者・ログイン済み消費者・ゲスト購入者・業務運用者が、必ずしもOrg Membershipを持つとは限らない。組織モデルをB2C利用の必須条件にせず、案件が必要とする場合に限り[#2386](https://github.com/hat47x/tei-platform/issues/2386)へ結び付ける。認証方法/本人の出所は[#3412](https://github.com/hat47x/tei-platform/issues/3412)、Browser Session/要求保護は[#1043](https://github.com/hat47x/tei-platform/issues/1043)、読み取り用途・行/列Scopeは[#1656](https://github.com/hat47x/tei-platform/issues/1656)、現在の実行Authority/Effectは[#1174](https://github.com/hat47x/tei-platform/issues/1174)、用途別開示は[#2516](https://github.com/hat47x/tei-platform/issues/2516)を既存Ownerとする。TEI Coreに第二のUser/Identity/Tenant台帳を追加しない。**`:from`日時条件やFrontendが指定したcustomerIdは、利用者本人の注文を選別する認可根拠ではない。** Host側の実Principal/業務Subject対応とRead Grant/行範囲が確認できない注文データを一般向けAPIへ公開しない。

**順序・検証資格**：製品`tei`/既存Application経路から実Provider/Raw Resultを読み、独立Native Consumerが同じ値・Presence・Scope/Completeness・版を受領したことを確かめる。Public/Privateの実Hostアクセス、Guest/Checkout、Consent/Experiment、旧Clientの契約版と価格の再確認は後続の独立資格で検査する。既存B0-S1 [#4518](https://github.com/hat47x/tei-platform/issues/4518)を新しい公開APIの前提Gateにしない。独立Expected候補BC-43〜48と担当・停止線は[親Issueの引渡し](https://github.com/hat47x/tei-platform/issues/3509#issuecomment-6847438801)を参照し、別のテスト正本を作らない。

**状態**：B1a Product CLI→実Native Consumer、顧客単位の実Grant/Read、公開Browser、Commerce/売上効果の検証は**NOT RUN / NOT ACCEPTED**。Studio Desktopセルフビルド[#2831](https://github.com/hat47x/tei-platform/issues/2831)の最優先を変えず、Runtime-zeroを選べるHeadless/外部Frontend方式を維持する。

<!-- b2c-b1a-qualified-consumer-20261113 -->
### G49 B1aの受入を二段化する（2026-11-13）

**B1a-I（非公開・隔離した機能結線）**：最初は受理範囲が明示された合成注文履歴のread-only Consumerでよい。既存製品`tei` CLI／型付きApplication Operationから、選択した実Provider、実Queryと宣言済みの型付き入力、実Rowset、Function Data Contextを同一Attemptでつなぎ、**別プロセスのNative Consumer自身が受領した内容**を独立に確認する。DB Reader間の値一致、Reference CLIの成功、宣言Native FieldのSource束縛は、それぞれ異なる証拠であり合算しない。`order_entry.recent_orders`の`:from`は現状Query側の入力宣言を満たしたと認定されておらず、日時条件は本人の注文Scopeも与えない。Query入力・物理列・Function/Result Fieldの対応が未受理なら`unmapped/unsupported`として止める。

**B1a-P（一般消費者への公開資格）**：B1a-Iの成功とは別に、Hostが検証した認証Principal（Issuer/Subject/Session）と業務Customerの対応、対象注文との所有関係、現在Read Grant、行・列・用途別の許可済みProjection、Cache/旧Client/失効の整合を既存Ownerで確認する。公開閲覧者、ログイン済みConsumer、Guest、運用者は同じ主体・権限ではない。消費者に組織Membershipを一律要求せず、Cookie、Frontend指定customerId、メール一致、匿名ID、日時フィルターから権限を導かない。Guest→登録済みConsumerの履歴結合も、選択したCommerce/Hostの明示的なLink・許可なしに行わない。認証だけでは開示資格にならず、診断用ContextのConnection/Provider等をNativeレスポンスやログへそのまま流さない。

**表示・Cacheの受入**：`NULL`／未取得／非開示／RLS・Mask／0行／partial／completeをConsumerまで区別し、Claimに必要な完全性が確立していないとき「全注文を表示」「購入履歴なし」を断定しない。公開資格を確認できない場合は注文内容を返さず、画面側にも無根拠な「0件」成功を表示させない。本人専用レスポンスを匿名CDN/共有Cacheへ混在させず、Client・SSR・Edgeで版、Scope、失効を別々に検証する。実験割当・分析識別子は認証Subject/業務Customerと自動統合せず、Consent/目的・保持条件を別途扱う。

**受領票と停止線**：`Attempt / Source・Function・Query revision / typed parameter declaration / selected→actual provider / Rowset・Context presence / Scope・Completeness / Native receipt / Current Grant / allowed disclosure / cache・release / independent expected / status`を、観測済み・未観測・非開示ごとに分けて記録する。BC-43〜54の独立Expected候補は[親#3509](https://github.com/hat47x/tei-platform/issues/3509)から[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ帰属し、新たなテスト正本は作らない。B1a-Iは[#2586](https://github.com/hat47x/tei-platform/issues/2586)の製品実Read・独立Consumer、B1a-Pは[#3412](https://github.com/hat47x/tei-platform/issues/3412)/[#1043](https://github.com/hat47x/tei-platform/issues/1043)/[#1656](https://github.com/hat47x/tei-platform/issues/1656)/[#2516](https://github.com/hat47x/tei-platform/issues/2516)のHost・認可・開示を利用する。H0 Native単独／H1任意の型付き契約／H2任意の実験Adapterの費用・実測比較は後続B3へ置き、B1a-PやB2C専用Pluginを[#2831](https://github.com/hat47x/tei-platform/issues/2831) Desktop Self-Buildの新Hard Gateにしない。**製品CLI→実Native受領、公開認可、Browser/Cache、Consent、Commerce/売上効果はNOT RUN / NOT ACCEPTED**。

<!-- b2c-crosslane-acceptance-20261114 -->
### G49 横断適合：変更・配布・利用者・実作用の境界（2026-11-14）

B1a-I/Pの二段受入を維持しつつ、独自Frontendを「TEIが制約しない」と認定するための比較対象を明示する。業務上の正本は受理済みSemantic/Function/Action、実行権限はHost/Providerに残し、Frontend・CMS・Edge・実験・検索等の実装先は案件が選ぶ。Journey/Experiment/Releaseは既存の型付きGraph・Operation・Artifact/Scenarioの**投影とAdapter**で扱い、B2C専用のIdentity台帳、Analytics正本、実行Host、Lifecycle/Graph Engineを増やさない。

| 境界・既存担当 | 同じ実Consumerで確認する最小の正負対照 | 判定上限 |
| --- | --- | --- |
| **B1a-Iの値・型・Consumer受領** [#2586](https://github.com/hat47x/tei-platform/issues/2586)/[#2497](https://github.com/hat47x/tei-platform/issues/2497) | 選択した実Providerと実Invoke、Queryの宣言されたTyped Param、Raw Rowset→一個のContext→別プロセスNative/標準表示の受領を対応付ける。NULL・欠損・0行、投影後の同値重複と業務Identity、金額の単位・精度を区別し、同型Fieldからの暗黙Mappingを拒否 | 現在の#4539実PG参照と#4540宣言Native Fieldは**別Attempt**。通常`tei` CLIと実Native受領は未実証 |
| **個人データの開示非干渉** [#1656](https://github.com/hat47x/tei-platform/issues/1656)/[#2516](https://github.com/hat47x/tei-platform/issues/2516)/[#1043](https://github.com/hat47x/tei-platform/issues/1043) | 同一公開資格・公開Sliceで、W0/W1の**非公開の注文行だけ**を変更。HTTP Body/metadata、件数・aggregate・sort/page、diagnostic・digest・ログ・Cache key・Tool応答に秘密由来の差が出ないことをConsumerまで比較。private注文はHost検証済みPrincipal↔Customerと現在Grant/行列/用途Projectionが揃ったときだけ返す | Sourceの参照可能性や`Disclosure.Rows/Columns`欄の存在、Reader成功は実Policy適用の証明ではない。比較していない媒体・Timing等は保証しない |
| **変更影響とAI編集の対象** [#4518](https://github.com/hat47x/tei-platform/issues/4518)/[#2582](https://github.com/hat47x/tei-platform/issues/2582)/[#4515](https://github.com/hat47x/tei-platform/issues/4515) | R0でのみ存在した旧依存辺を消したR1、Required Consumerと無関係な旧辺、C0文言内の実効価格/Consent変更を対照。必要上流は失効対象へ残し、無関係なRelease/Consumerは過剰失効させない。AIの旧Source/Pin、未保存Dirty Buffer、現在選択・実際のBuild入力を区別し、無音Applyしない | #4591は申告Graph局所、#4592は修正提案。実Source全Universe・Source読取り時点・Current Grantの証明に拡大しない |
| **配布・Plugin実消費と撤去可能性** [#1016](https://github.com/hat47x/tei-platform/issues/1016)/[#951](https://github.com/hat47x/tei-platform/issues/951)/[#2604](https://github.com/hat47x/tei-platform/issues/2604) | H0=Native単独、H1=任意の型付き契約/生成Adapter、H2=任意のExperiment Adapterを、同じFrontend・機能・変更で比較。Selected→実Artifact同梱→実Invoke→Consumer受領、未選択Plugin除去、旧Client/SSR/Edge/Service Worker/Cacheの残存と実公開版を別観測 | 「Runtime-zero」はTEI標準UI/常駐JS/Router/Gatewayを必須としない選択であり、外部API/認証/運用コストがゼロという意味ではない。完全静的Compositionは#1016後続P1 |
| **注文Effect・実験計測** [#1174](https://github.com/hat47x/tei-platform/issues/1174)/[#1129](https://github.com/hat47x/tei-platform/issues/1129)/[#1180](https://github.com/hat47x/tei-platform/issues/1180) | Click/Intent→Cart/Checkoutの外部Provider実Call→確定Outcome/Receipt→独立Readを分ける。Timeout/ACK喪失/Hookの`effectUnknown`・`lookup_first`を成功や安全な再送へ降格しない。Assignment≠Exposure≠Outcome、Consent/欠測/SRM/返品等のguardrailを別に観測 | B1b実Commerce、B2実験、B3 CVR/粗利益の因果主張は後段。現在のHook局所Draftを二重購入防止の実証にしない |

**実行順・費用比較**：①#2586の製品`tei`入口からB1a-Iの**同一Attempt実Consumer受領**を一件成立させる、②B1a-PのPublic/Private・W0/W1負例を既存Host/Projectionで実行する、③B2の旧配布版・Effect Unknown・Experimentを段階的に追加し、④#2018でH0/H1/H2の初期実装時間、変更時間、追加JS/Request/TTFB/CWV、誤検出・欠測、Provider/運用費用を同じ独立Expectedで比較する。計測していないCVR改善やRuntime overheadの不存在を主張しない。

**証拠管理・優先順位**：Source/Context/Consumer/Release/Grant/Effect/測定の観測時点と受領媒体を分け、同じID・digestでも現在性や許可を推測しない。非公開注文、Session、内部接続先、非公開Sourceの存在・件数・HashをGitHub/外部AIへ必須送出しない。独立Expectedは[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)の既存Scenarioへ返し、新しいCase台帳は作らない。#2831/#4583のStudio Desktop Self-Build（B1 BuildIntent→B2 Stage1再入→B3 Stage2実Windows受領）を全体P0に据えたまま、B2Cは並行する異質Consumer試験とする。**本節は設計・検証計画であり、各実Target・公開認可・Commerce/Experimentの新しい実行結果を含まない**。

<!-- b2c-b1ai-executable-handoff-20261114 -->
### G49 B1a-I 最初の実行可能な一往復：実装受渡しと停止条件（2026-11-14）

**固定する対象**：`order_entry.recent_orders`の意味に合う、**非公開・使い捨て合成注文履歴のread-only表示**だけを選ぶ。商品詳細PDP用の`native-pdp.order-id`申告Binding（main #4540）はこのQueryへのFunction/Result Mappingではない。注文を一般ユーザーへ公開しない。現在の`:from`は実行用のtyped値を渡せても、Query Source側の`input`宣言・意味束縛が未受理なので、宣言不足を暗黙defaultで埋めない。

| 一Attempt内の検証箇所（既存Owner） | 最小の実Witness | 不合格・不明の場合の扱い |
| --- | --- | --- |
| **A. 対象と入力**（#2586/#4518） | 同一Workspace Load、実Canonical Function/Query Subject、Source occurrenceと版、`:from`のQuery宣言・型・Runtime値・物理SQL選択を照合する | Subject不在を参照0件と扱わず、Queryのinput未宣言ならTyped Contractは`unmapped`。製品`source-index`の不存在拒否はmain [#4584](https://github.com/hat47x/tei-platform/pull/4584)で修正済みだが、Function→Queryの意味受理は別 |
| **B. 製品入口と実Provider**（#2586/#1251/#951） | 通常の実`tei`プロセスまたは既存Product Application Entry、選択Provider/Instanceと**実Call**、実SQL/param shape、物理DB/Session/RLS・Reader時点の観測を区別する | `tools/reference-browse-read`のみ、Provider B選択→A実Call、別物理DBで偶然同値なら製品接続PASSにしない |
| **C. 一つのResult/Context**（#2506/#2497） | 同じ実Rowset→同じContext identity/epoch/Result Sliceから、列Attribute、Presence（missing/NULL/value）、Decimal scale、Grain、Scope、Coverage、完受（EOF/End marker）を保持する | DB cursor完走でも業務母集団/RLSの`complete`は導かない。masked NULL/SQL `NULL AS`/未取得を合算しない |
| **D. 独立Consumerの実受領**（#2586/#2516） | 同じContextを標準表示と独立Native read-only表示の**二Receiver**へ渡し、受信側でAttribute ID・行/Cell・Result revision/ScopeをReadback。Nativeへは事前に許可した投影だけを渡す | 二度のDB Read一致、DB Readerだけの照合、Reference JSON全項目のNative返却はConsumer資格としない。Connection/User/内部Instanceや非公開存在情報を出さない |
| **E. 独立Expectedと結果票**（#1180/#2514/#1163） | 事前固定の正常3行/期間境界/0行、列欠落・NULL/RLS、Provider不一致、Response途中切断を既存Scenarioで比較し、`declared / selected / invoked / consumed / verified`を分けて記録する | 一部局所PASSをB1a-I全体PASSにしない。未実行はNOT RUN、契約不支持はUNSUPPORTED、未確立はUNKNOWNのまま保持 |

**対象外を明示**：ここではPublic APIの認証、本人の顧客ID連携、現在Read Grant、共有CDN/Browser Cache、安全なGuest→会員結合、Cart/Checkout、公開Release/Experiment、CVRを合格とみなさない。B1a-Pでは、許可済みAudience/ScopeのPublic Sliceを先に確定してから、W0/W1で非公開注文だけを変え、Body/DOM/ARIA/metadata/count/sort/aggregate/diagnostic/log/cacheの許可外差分を実Host・Consumerで確認する。情報を伏せたことによる存在・件数の漏えいにも注意するが、Timingや外部経路を未測定のまま非干渉完了とは主張しない。

**変更・配布と次段の接続**：B0-RのR0-only辺／R1 Required上流は[#4592](https://github.com/hat47x/tei-platform/pull/4592)（未統合候補）と#2582へ、Source Root実在性が構造Fingerprint不変でも変わる負例は[#4616](https://github.com/hat47x/tei-platform/pull/4616)の限定提案へ接続する。Desktop側の[#4587](https://github.com/hat47x/tei-platform/pull/4587)ではTEI実CLI `self-build` primitive子起動→Inspector TS→実Windows WebView2まで限定成功したが、正式BuildIntentとStage1→Stage2は未実証。この成功をB1a-IのProduct Read/Native Consumer実証に合算しない。H0/H1/H2の実際の時間・通信/JS・運用費用比較は#2018で別々に採点する。**新CLI名・Host・Identity/Analytics/Commerce正本・Scenario台帳・Hard Gateは作らない**。

<!-- b2c-bridge-entry-temporal-20261114 -->
### G49の実装境界：Query Read・公開Entry・履歴と現在資格を分離する（2026-11-14）

**B1a-I最初の不足辺は公開Functionの新設ではない。** 現行の[Script Launch §12〜13 Draft #4618](https://github.com/hat47x/tei-platform/pull/4618)のSource照合では、製品`cmd/tei/cli_commands.go`に公開Function起動Verbはまだない。既存`semantic/capabilityinvoke.BusinessResult`の単一Output/Outcome区分はあるが、Outputの型/NULL/単位を自動的に全検証するわけではなく、`command.Result`は業務Command/Effect側の契約である。したがって、Read-onlyなB1a-Iではまず#2586の**既存Product Query/Function Data Contextの型付きOperation**を実Providerへ結び、その実Resultを検査する。次に、合意したCLI契約の**薄いAdapter**から同じOperationを呼ぶ。公開Business Entryの発見・発行、pure Functionの正式起動、Command/Effectは[#4495](https://github.com/hat47x/tei-platform/issues/4495)/[#3422](https://github.com/hat47x/tei-platform/issues/3422)の別資格であり、B1a-Iへ公開Entry/Action実行エンジンを偽装・新設しない。

**A〜Eの前段差分と独立Expected**：①現行`order_entry.recent_orders`の`:from`をQuery Sourceで型付き宣言できないなら`unmapped`を維持し、実行時paramだけから公開Operationと認定しない。②同じResult bodyを返しても、選択Provider B→実Invoke A、別物理DB・別RLS Session、欠落したCompletion/Consumer Readbackは不合格。③`source-index`のCanonical存在成功とStudioのPinが成立していても、公開Entry・Provider・現在Grant・実Consumerは未検証。④実ReadのContextは、`Connection.User/Database/Instance`等の内部診断を含むため、Native用の許可済みProjectionだけを配信する。これらは#2586/#1251/#1180/#2514に既存の判別票として引き渡し、新CLI Verb/Schema/Runner/正本をここで確定しない。

**履歴と現在時点の分離**：[組織C1二時点補遺 Draft #4622](https://github.com/hat47x/tei-platform/pull/4622)の`validAt/knownAt/observedAt/effectAt`区分を、B2Cでは必要な場合にだけ採用する。注文履歴の`ordered_at >= :from`は検索期間条件であり、**購入時点の商品価格・注文確定Fact、後日の訂正/返品・現時点の商品価格、現在の本人Read Grant/顧客Link**を保証しない。業務上の履歴値は当該Source/Providerの履歴・訂正契約に従い、Grant/Disclosure/Sessionは**閲覧時**に再評価する。W0（同じ注文内容、現在Grantあり）とW1（同じ注文内容、閲覧前にGrant失効）、または履歴価格同一・現在価格のみ変更を独立対照とし、0行・同byte・以前のReceiptを「購入なし」「現在許可」「現在価格」に昇格させない。全B2Cに二時点テーブルや組織Membershipを強制しない。実Host/DB・販売履歴の二時点試験はNOT RUN。

**Source現在性と配布の独立実証**：[main統合 #4616](https://github.com/hat47x/tei-platform/pull/4616)はWorld/Model revisionを変えずに未モデル化Source Rootの実在が変わり、Catalog/Map/Locate/Validateの判定が変化する局所Go試験を通した。これをNativeの現在Source/Validation再確認へ引き継ぐが、実Source全依存閉包、原子的Snapshot、現在Grantは未証明。Studio側は[#4623](https://github.com/hat47x/tei-platform/pull/4623)でCaller Pinに加え**Opt-inのResolved Builder→起動前Digest照合**を提案し、[#4624](https://github.com/hat47x/tei-platform/pull/4624)で宣言とResolver応答の不一致拒否を局所Goテストで検証した。ただし両PRはDraft・未mainで、B2C Frontendの正式BuildIntent/ArtifactSet、OS Loader TOCTOU、Stage1→Stage2、実B2C Provider受領の保証ではない。全体P0は[#2831](https://github.com/hat47x/tei-platform/issues/2831)/[#4583](https://github.com/hat47x/tei-platform/issues/4583)のB1→B2→B3を維持する。

<!-- b2c-h1-distribution-consumer-witness-20261114 -->
### G49 H0/H1/H2：実成果物・Consumer受領・変更後資格の判定票（2026-11-14）

**B1a-Iの後にH1へ追加するのはビルド時の任意契約であり、TEI標準RendererやBrowser Runtimeではない。** H0 Native単独はこの追加受入の対象外とし、H1/ H2の適用先だけで、案件が選んだContract/Provider/Builder/Memberと実際の生成・配布・受領を同一対象・版・用途で比較する。Plugin管理InventoryやBuilder Resolverの「解決済み」、署名済みReleaseの「検証済み」だけでは、公開画面・注文Effect・現在Grantの資格にならない。

| 検証対象 | 必須の正負対照／不足の場合の停止線 | 現在の実証と担当 |
| --- | --- | --- |
| **H1-A 選択と実Build** | Application/Target Profileが選んだContract・Provider/Builder Aに対して、Resolver応答B・実子image C・必要Artifact Memberを分離。同digest/同値でもID/契約/Target不一致、必須依存欠落は拒否。未選択Pluginの追加・非選択は既存H0成果物と契約選択を勝手に変更しない | [#4624](https://github.com/hat47x/tei-platform/pull/4624)はBuildIntent宣言対Resolverの局所修正（Goテスト確認・Draft）、[#4623](https://github.com/hat47x/tei-platform/pull/4623)は実子Builderの起動前pinと選択Bindingの候補（Draft）。B2C実TargetはNOT RUN。#951/#1016/#1080/#1097を再利用 |
| **H1-B 外部Releaseの独立受領** | H1の生成Member/契約版R1を選んだら、Consumerが実取得したRelease Envelopeと各Member Body/Hash/Targetを独立照合。署名R1なのにBody R0、欠落Member、旧Client/SSR/Edge/Cacheが版混在の場合は**そのReleaseの受領資格なし**。署名確認だけで現在配信・撤去・信頼失効を証明しない | [#4617](https://github.com/hat47x/tei-platform/pull/4617)は別Node ProcessのHTTP署名Release＋実Body取得の限定ReferenceでE1専用CI成功。Draft・固定鍵/localhostなので本番Release/Origin/Trust/CDNはNOT RUN。#2589/#2604/#2516へ |
| **H1-C Nativeの閲覧と編集** | Native FieldのQualified Subject/Sourceと、Data Contextの実Row Identity/Version/Grainは別。表示できても、Projectionがnon-injective・集計・多重Edge・Slot不明ならNative/AIからの自動Source/DB逆編集は禁止。明示Slotだけを変更する場合も現在Source span・OwnerのWriter資格・業務Operationの独立検査を要求 | [#4619](https://github.com/hat47x/tei-platform/pull/4619)は同一製品計画ファイルに別DraftとしてSlot相対のread/edit適格性を提案。#2497/#1124/#2500/#2514がOwner。B2C実Edit/WriterはNOT RUN |
| **B1a-P/B2 現在認可・切替** | W0とW1で注文値同一・Grantだけ失効、または旧Client/R1・新Release/R2・変更後の現在価格/Consentを比較。表示済みの値、Cache、Variant Assignment、Checkout Intentは現在Grantや確定注文/Exposure/Outcomeを代行しない。Plugin/Provider旧世代in-flightと新世代選択、Effect Unknownでは再送前Receipt/現在権限を別照会 | #1043/#1656/#2516（Read/Disclosure）、#1174（Effect/Receipt）、#2044/#1223（Plugin更新）、#2604（Release）、#3509（B2C）。公開Host/切替/Commerce/Experimentの実E2EはNOT RUN |

**評価と作業順**：B1a-I（#2586）を先に実Provider/同一Context/独立Native受領で成立させ、H1-A〜Cは選択して採用したTarget/Pluginに限り局所追加する。B1a-Pの現在Read Grant/W0W1は独立した公開資格、B2の実験はAssignment/Exposure/Consent/Outcomeを別に試す。#2018では同じ変更シナリオをH0 Nativeのみ・H1選択Contract・H2選択Experiment Adapterに適用し、正しい結果・Build/更新時間・JS/通信/Cache・レビュー工数と実費を比較する。H1/H2の自動採用・売上向上を事前に主張しない。新配布Host・Builder/Policy/Graph Engine・Analytics/Identity台帳・Test SSOTを設けない。**この節は既存DraftとReferenceを横断した受入設計であり、新規B2C実行・製品採用はNOT RUN**。

<!-- b2c-b1ai-first-missing-edge-20261114 -->
### G49実装引渡し：B1a-Iの最初の欠落辺を一つずつ埋める（2026-11-14）

**先に未成立の一辺を特定する。** main [#4539](https://github.com/hat47x/tei-platform/pull/4539)のEnvironment→実PG Read→Function Data Contextと、main [#4540](https://github.com/hat47x/tei-platform/pull/4540)の申告Native Field→Source occurrenceは**別の契約・別Attempt**。製品CLI未結線、Query `:from`の`declaredByQuery=false`、Product Function/Query/Resultの正式対応、二Receiverの実受領という欠落を、変更前の固定Workspace/Source/Contract版で区別する。すべてを一PRで修正することを要件にしない。

| 実装Slice（既存Owner） | 最初に固定する最小の実成果と独立負例 | 合格上限・次への引渡し |
| --- | --- | --- |
| **R-A 型付きProduct Read Operation**（#2586/#2506/#2622） | 既存Sourceの`order_entry.recent_orders`と実SQL/`:from`の**宣言・型・Runtime value**を照合し、実Provider選択→実Invoke→一つのFunction Contextの行/列/Scope/PresenceをProduct経路で観測。必要なQuery `input`宣言がなければOwnerへ不足箇所を戻し、暗黙の文字列paramで適合扱いしない。別SQL/別DB・RLS role・Provider A/B取り違えを負例にする | **このSliceだけの局所Product Read**。実ContextであってもCurrent Grant、全母集団、Native受領、正式Business Entry公開は未合格 |
| **R-B 製品CLIへの薄い接続**（#2586/#3422/#1251） | R-Aと**同じProduct Operation**を、通常`tei`実バイナリの子プロセスから呼び、Source/contract/実Provider/Context/CLI exit・stdoutを区別してReadback。正式VerbやWireはCLI Owner判断後に決める。未知Verb/未公開対象/不正入力は副作用・秘密stdoutなしで失敗とする | [Draft #4625](https://github.com/hat47x/tei-platform/pull/4625)は既存`operations.ExternalCandidates`をRead-only CLIへ薄く投影した**別領域の参考実装**。ローカルREA Evidence PathやTool Present、実Process成功をB2C PG Read/現在認可の証拠へ流用しない |
| **R-C 同一Contextから独立Receiverへ**（#2586/#2497/#2516/#3509） | **一度だけ**実Query→Contextを生成し、同じResult/Context identity・epoch・Source/Query/Provider版の許可Projectionを標準表示Aと独立Native read-only表示Bへ配送。受領側プロセスが双方でAttribute ID、セルのvalue/NULL/missing/withheld、行数・grain・Scope/partial/unsupportedを確認する。別々にPGを2回読んで同じ数値を得る方式やPublisher receiptだけでは不可 | Aだけ成功・Bへの配送途中切断・旧Context混入・内部`Connection.User/Database/Instance`のWire漏えい・`COUNT`や`SUM`の未宣言精度/NULLを独立Expectedで拒否。Context ID一致だけでは同一原子的DB SnapshotもGrant受理も保証しない |
| **R-D B1a-Pを別票で資格化**（#1043/#1656/#2516/#1174） | 公開Hostが検証した現在Principal↔Customer/Order、Read Grant、Audience/用途別Projection、Private Cache partitionと失効を確認。注文値同一でGrantだけ失効したW0/W1、別Customerの注文増減、旧Client/ReleaseのCacheを負例にする | R-A〜CがPASSでも非公開合成Readerの資格のみ。自動的なBrowser公開、Guest Link、Checkout Effect、Consent/Exposure/CVRは未合格 |

**選択・配布の横断Witness**：今後H1契約を選択した案件では、[Draft #4624](https://github.com/hat47x/tei-platform/pull/4624)のBuildIntent宣言⇄Resolver整合と、[Draft #4623](https://github.com/hat47x/tei-platform/pull/4623)の**実ResolveしたBuilder digest⇄起動前Child image**を別々に照合する。2026-11-14確認時点で、#4623 exact HEAD `f1e219a`はGitHub Actions 8件すべてsuccess、#4624 exact HEAD `2d403f4`は取得できた5件すべてsuccess。ただし**どちらもDraft・未main、Plugin主体の限定BuildPlan／非Plugin Studio全工程は未受入**。Builder一致は成果物のメンバー実同梱・実配信・Runtime受領でもない。[Draft #4617](https://github.com/hat47x/tei-platform/pull/4617)のtest-only HTTP署名Release/Node Consumer検証とも、同じB2C実Releaseだと合算しない。H0 Native単独にはこれらを必須化しない。

**用途と写像の交差検収**：並行[Draft #4619](https://github.com/hat47x/tei-platform/pull/4619)のD0〜D3、P/J/Q（局所観測・異種Evidence Join・問い相対閉包）を、このR-Cでは**読み取る側の必要条件**として参照する。表・集計・Graphで同じ表示が成立しても、JOIN fanout/重複投影、同Label別Identity、non-injective Map、非表示列や否定条件のUnknownを消さない。表示・閲覧適格性、Slot局所編集候補、現在Writer/Effect Grantは別。#4619のG08等の原文は**同一ファイルを編集する別Draft**に残し、このG49節はB2C実受領への引渡しだけを所有する。採用時は両方の最新main差分を照合し、内容を欠落・二重化しない。

**最小の証拠票と停止条件**：既存#1180/#2514/#1163で`Exact HEAD / Workspace・Source・Function・Query Revision / typed-input declared? / selected→invoked Provider・DB Session / actual Rowset+Context ID・epoch・Scope・Coverage / A,B各Consumer delivered・received Body / allowed Projection・Grant qualification / independent Expected / PASS|FAIL|NOT RUN|UNSUPPORTED|UNKNOWN`を別列管理する。Consumerへ送らない内部接続・個人情報や非公開Source ID/件数/ダイジェストをGitHub/外部Harnessへ必須送信しない。最初に不足した辺を修正し、局所成功を次Sliceの成功へ昇格させない。**この節自体はdocs-only、R-A〜Dの新実行とOwner意味受理はNOT RUN**。

<!-- b2c-ra-source-to-executor-failclosed-20261114 -->
### G49 R-AのCode適合ギャップ：既存Query.Inputsを実Provider呼出し前に束縛する（2026-11-14）

**今回のmain Source静的照合（成果の上限：実装着手点の確定）**：
- `internal/query/model.go`に既存`query.Input {Name core.LocalName, Type core.CanonicalID}`と`query.EmbeddedSQL.Inputs []Input`がある。したがってQueryの型付き引数を表す**新しい公開Model/Core型は不要**。
- `reference/workspace/applications/order-entry/queries/recent_orders.tei`には`query order_entry.recent_orders`、`datasource sales`、SQL source・Result mappingがあるが、**`input from`の宣言がない**。同ディレクトリの`recent_orders.sql`は`WHERE o.ordered_at >= :from`を使用する。Reference WorldのDriver testが通ることと、Query入力意味受理は異なる。
- `internal/driver/browse_query_environment.go`の`ExecuteBrowseQueryInEnvironment`は、Environment/Instance/ProviderとExecutorの照合後に、`map[string]any`を`r.ExecuteBrowseQuery`へ渡す。**Query.Inputsの必須性/型/未知パラメータを、この入口で実Executor呼出し前に検査していない**。Registry側の物理接続が同一Instanceかはhost-assertedで、実Read Scope/現在Grantも別資格。
- `tools/reference-browse-read/main.go`の`parseParams`はCLI引数`from=time:RFC3339`を`time.Time`にする一方、`DeclaredByQuery`を**SQL/Executor実行後**のContext構築前に照合する。したがって参照CLIのtyped tag成功、実PG3行取得、`declaredByQuery=false`をProduct契約適合へ昇格しない。

**Owner #2586/#2622/#3422への実装PR分割案（新Command/APIの採用ではない）**：
1. **RA-0 Source/Parser/型選択**：現行Query DSL Loaderが受け付ける`input`構文とCanonical time型を、既存Reader・Role/型Contractから確認する。採用済み構文・意味へ沿って`recent_orders.tei`へ`:from`を宣言し、再Loadした`Query.Inputs`に**名前・型・Source出典**が実際に反映されることをGo独立Expectedで固定。見た目だけの新DSLや、SQL placeholderからの推測による暗黙宣言はしない。型・構文が未受理なら`UNMAPPED`で止める。
2. **RA-1 Provider前の強制検査**：同じSource/Queryと実Invocationの引数セットを比較し、必須`:from`欠落、型違い、未宣言名、explicit NULL/未取得の不許可、時刻のoffset/precision変換、別Query同名を独立負例にする。**拒否時は既存Counting Executorの実Call 0、Result/成功Receiptなし**。Mapの重複キー表現不可はCLI raw flags段の既存重複拒否と区別する。互換な既存Query/DSLへ一律のBreaking変更を加える前に対象Scope/ContractをOwnerが決める。
3. **RA-2 一Attemptの実Value**：宣言成功かつType適合後だけ、既存#4539の隔離PostgreSQL read-only/REPEATABLE READ Fixtureに実引数を渡し、O-003/O-002/O-001の全3行・10:05境界2行・後方0行、Decimal scale2、Result Scope/0行の`unestablished`を独立Expectedへ照合。`selected provider`・実Executor・SQL byte/params・物理DB/Session/RLSとFunction Contextを同じ実Attemptで記録。選択と実Call一致なし/違うDBで偶然同じ行はFAIL。
4. **RA-3 R-B/R-Cへ引渡し**：受理済み型付きOperationのResultを薄い製品`tei`入口へ渡した後、**同一Context**を標準/Native二Receiverへ配信。Draft [#4625](https://github.com/hat47x/tei-platform/pull/4625)の`external-candidates`は、既存Operation→実CLI childの別領域の**構造参照例のみ**。その実CLIが起動できてもB2C実PGやNative受領ではない。

**Readと更新の境界**：同じ注文が3行返った事実、`:from`の時刻、ProviderのSessionを、全顧客の母集団・本人所有・現在Read Grant・注文確定Effectには読み替えない。非公開合成Readの単一Contextを、必要なAudience/用途の投影を通してからNative Consumerへ渡す。動的依存/Dirty保持/Source A→B→A、二Consumer・二Provider snapshotのCoherenceは移植したG08〜G13データ様式節の#2582/#2597/#1708へ委譲し、B2C用Reactive Engine/中央Snapshot Coordinatorを作らない。

**現行の実コードと受入資格（2026-11-14）**：RA-0 [Draft #4626](https://github.com/hat47x/tei-platform/pull/4626) HEAD `9eecf2b9`は、既存構文`input from std.datetime`を採用し、現在のWorld/Golden/Fingerprintを更新した。歴史RunnerではSHA-256固定の旧Queryだけを隔離Frozen Worktree内で再現する。**同HEADのHealth・歴史Self-buildを含め18 CI中17成功**、API実成果物の`sqlgen`依存検査1件は[#1182](https://github.com/hat47x/tei-platform/issues/1182)の別不合格であり、PR全体は未受入。RA-1 [Draft #4631](https://github.com/hat47x/tei-platform/pull/4631)は既存`Resolver.ExecuteBrowseQuery`で宣言済み入力と実Go値をExecutor前に照合する。`std.datetime`→`time.Time`のみを適格として、欠落・NULL・文字列・未知キー等は実Call 0で拒否し、歴史的に入力宣言のない合成Replayを型付きProduct資格へ昇格させない。**修正RA-0をbaseとした統合[Draft #4644](https://github.com/hat47x/tei-platform/pull/4644) HEAD `b5c23044`では、RA-1のGo/旧Web回帰、RA-2Rの空2 DBを使った実PG16参照Reader親＋7ケース非SKIP、設計検査の3 Workflowがすべて成功**。ただし通常製品`tei` CLIから選択Provider/実Connection/SQL/Params/Rowsetを同一Attemptで受けるRA-2P、標準・独立Native Consumer二者のRA-3、現在Principal/Host GrantのB1a-Pは未実証である。これらのDraftはmain未統合。Stage1→Stage2 Studio Desktopセルフビルド#2831/#4583が全体P0、Product Read#2586が並行P0。

<!-- b2c-ra0-historical-revision-ci-20261114 -->
**Source改訂が他Targetへ波及したときの資格（実CI由来）**：[RA-0 Draft #4626](https://github.com/hat47x/tei-platform/pull/4626)の初回HEAD `1b12c833`では、固定Web Targetの歴史Source受入Fixtureが、新しいQuery InputによりWorld Revision不一致を検出して停止した。これは単なるノイズではなく、**今のSourceが変更された証拠**である。元の受入Fixtureは現在Sourceで自動再受理せず、別のScratch内だけで旧Query byte SHAを照合して復元する変更をHEAD `4f238139`へ追加した。この隔離テストが成功しても、新しいQuery Inputを持つ現行SourceのOwner意味受理・Web/G1資格は得られない。また別Workflowで`tei/internal/database/sqlgen`の予期しないAPIバイナリリンクが見つかった。Query宣言の変更が原因と決めつけず、実API成果物の依存検査Ownerが独立調査し、Allowlist緩和で隠さない。**#4626最新HEAD `4f238139`では歴史Fixture差分の2つのWeb/固定World Workflowは再実行でsuccess**。一方、実APIバイナリの`go tool nm`で`tei/internal/database/sqlgen`が2 symbol出る[E1依存除外failure](https://github.com/hat47x/tei-platform/issues/1182#issuecomment-6869938385)は継続し、セルフビルド系もそのHEADで失敗。Browser Asset側の走査PASSと、E1全体の成功を混同しない。Go/Windows/PGの他WorkflowやRA-1の最新CIを別に確認するまで**PR全体CI PASSは保留**。


<!-- g49-ra1-driver-studio-server-witness-20261114 -->
**Studio Server→B2C公開Hostの連携上限**：[Draft #4627](https://github.com/hat47x/tei-platform/pull/4627)は現行Wails Server Bridgeのexported 15 methodを実Go型・ASTで棚卸しし、非ReadのCommand/外部Child Processも登録されていることを局所検査した。現時点のServerはloopback PoCであり、B1a-Pの公開Host/複数Actor/Workspace隔離/現在Read Grantの実資格ではない。将来のSaaSで必要なread-only façadeと許可済みProjection、WebSocket受信・配信の認可は[#1824](https://github.com/hat47x/tei-platform/issues/1824)/[#3421](https://github.com/hat47x/tei-platform/issues/3421)/[#1043](https://github.com/hat47x/tei-platform/issues/1043)の責務に置く。RA-0/RA-1やStudioセルフビルドのHard Gateへ多利用者Webを追加しない。

<!-- b2c-ra1-gateb-studio-n2n3-capability-preflight-20261114 -->
### G49 横断の実行前拒否とDesktop使用実証を区別する（2026-11-14、実コード・実CI照合）

**共通する設計上の規則は「実実行者へ渡す前に、選択済み契約に照らして拒否できること」であり、すべての操作を単一Runnerへ集約することではない。** 対象・Authority・受入票を次のように区別する。

| 実行境界／Owner | 今回照合した観測 | Product採用へ残る条件 |
| --- | --- | --- |
| **Browse Query入力 #2586** | Draft [#4626](https://github.com/hat47x/tei-platform/pull/4626)の`input from std.datetime`に、積上げDraft [#4631](https://github.com/hat47x/tei-platform/pull/4631)で`Query.Inputs`対`time.Time`をExecutor前照合。最初の実Go CIはGate Bの`:from`欠落を検出してFAILし、Scenarioを修正。旧R0の合成Replayは型付き資格を持たない | 最新HEADのGo/旧Web PASS、Environment選択→実Provider→Function Contextの同Attempt、未宣言/型違い/NULLの実Call 0、通常`tei` CLI・独立Native Receiver |
| **Capability Result契約 #4495/#3422** | [PR #4629](https://github.com/hat47x/tei-platform/pull/4629)は**main統合済み**。不正なResult contractを`capabilityinvoke`の実Adapter前で拒否し、不正6例でCall 0。事前Context cancelと正しいBusiness Outcomeを維持。Exact PR HEADでは9 Workflow success | 公開Entry/選択・実呼出し一致、Owner受理、Current Grant、実Host Effect・Product CLIは**別資格**。Queryの`:from`判定もここへ移管しない |
| **Studio生成WebView2 #4583** | [Draft #4587](https://github.com/hat47x/tei-platform/pull/4587) HEAD `0fcb7b62`は同一HEADで12 Workflow success。WindowsのN2 esbuild出力（`workbench.bundle`）→N3 Go`EmbedFiles`のSHA・role・Attemptをpre/post照合し、変更byteを拒否。実WebView2配信も対応 | 正式`BuildIntent.Resolve`/Builder選択→実`ArtifactSet`、N0→N2接続、**Stage1 TEI生成→Stage2 Wails再構築・Windows実使用**。N2/N3のbyte一致をセルフビルド全体成功へ昇格しない |
| **Studio Server/Web公開 #1824/#3421/#1043** | [Draft #4627](https://github.com/hat47x/tei-platform/pull/4627)はWails ServerのService/公開メソッドを棚卸しし、CommandやSHO Child起動も存在することを確認 | Local loopback PoCと公共Webを分け、Read-only Facade、Actor/Workspaceごとの現在Grant、WS受信者別開示を別検証。Server従属プロセス＋Named Pipe/UDS案は性能・障害回復・配布の**実測前は方式未確定** |

**切替条件**：現在のSource/Query契約と実引数に合致すること、実Providerへ正しい引数が渡されたこと、Function ContextをConsumerが実受領したこと、公開Hostに現在Grantがあることは**4枚の別票**。Result contractの事前拒否やStudioのN2/N3 byte固定は各票を強めるが相互代替しない。#4629のmain成功・#4587のWindows限定成功を#4631の不合格Runへ加算しない。適格な集計Law/粒度は前節のD1.2、Studioは依然P0 #2831/#4583。新Host・Registry・Measure Engine・全工程を待つ巨大Gateは追加しない。

<!-- g49-ra2-reference-pg-and-shared-actual-consumption-20261114 -->
### G49 RA-2の実DB証拠：参照Reader 7ケース全PASSとProduct受入の欠落辺（2026-11-14）

**新たな実行結果**：[積上げDraft PR #4638](https://github.com/hat47x/tei-platform/pull/4638) HEAD `0ce3a52f070314741f72462982ff940a1f791a28`、base [RA-1 #4631](https://github.com/hat47x/tei-platform/pull/4631) HEAD `02af8339`。専用[実PostgreSQL Workflow #43553849861](https://github.com/hat47x/tei-platform/actions/runs/43553849861) は**completed/success（1/1 Job）**。実PR merge SHA `05ab66fae60aa349900c93f306c605d7a819e697`と実HEAD親を照合し、PostgreSQL 16の空DB 2つとReader Roleで、既存`TestBrowseReadAgainstDisposablePostgreSQL`の親・A/B/C/D/E/G/Fの全7 subtestを**非SKIP・全PASS**で実行。これは`tools/reference-browse-read`の実Connection/SQL/Rowsetを使った証拠で、手書き期待値と独立DB readerを維持。Reference用の第二Fixture正本は追加していない。

| 受入対象と資格 | 今回の実観測 | なお未成立の条件（既存Owner） |
| --- | --- | --- |
| **RA-0** Source宣言 | [#4626](https://github.com/hat47x/tei-platform/pull/4626)新HEAD `9eecf2b9`：`input from std.datetime`、Current World/Golden/Fingerprintと旧Frozen Query rawを分離し、旧HEAD `94876821`の未使用`reflect` importによるGo test/vet失敗も修正。旧HEAD `94876821`で16/18成功・HealthとAPI E1不合格は履歴票 | 同じ`9eecf2b9`の全体CI 18系統を[実Run](https://github.com/hat47x/tei-platform/pull/4626/checks)で再検査。E1は依然`sqlgen`のAPIリンク異常として[#1182](https://github.com/hat47x/tei-platform/issues/1182)に独立不合格。Current GoldenとFrozen Historyの意味受理・main採用・他レーンのCIはこの修正だけでは確定しない |
| **RA-1** Go typed preinvoke | [#4631](https://github.com/hat47x/tei-platform/pull/4631) HEAD `02af8339`で[Go回帰CI #43548961899](https://github.com/hat47x/tei-platform/actions/runs/43548961899) completed/success。Gate Bの欠落`:from`をScenarioの`time.Time`入力に直し、防護を緩めなかった | 実Environment-bound Product入口の毎回適用、全型/NULL契約、旧R0のuntyped ReferenceをProduct Readerへ通さない。最新main/RA-0更新後は**積上げ差分を再検証** |
| **RA-2 実PG参照** | [#4638](https://github.com/hat47x/tei-platform/pull/4638)は2 DB／RLS／Source変更・JOIN重複／0行／NULL／列権限／時刻境界を一つの隔離PG Attemptで観測。全7 Case success | **正式Product `tei` CLIから実Operation→実Provider→Context**のSame Attemptと、選択Provider A／実Call B負例、実Consumed SourceとSession Scope/epochの記録は未成立。参照CLIのpassをProduct E2Eへ昇格しない |
| **RA-3/本件R-C** 実受領 | 参照Contextは実読取の結果だが、Receiver間の同一Context deliveryには未接続 | **同一Context ID・epochを持つ標準Display A＋独立Native Bの各受領Body**、Source/Scope/NULL/partial/projection、Expected独立照合。AggregateはD1.2の別受入 |
| **B1a-P** Current Grant | 参照DB Read・RLS Roleの結果は確認できたが、Public Principal/Customer所有のAuthorityではない | Host current Grant、Audience Projection、失効W0/W1、Cache隔離とRelease/旧Clientの別票 |

<!-- b2c-ra0-current-golden-historical-byte-pin-20261114 -->
**RA-0 Source改訂をCurrent/Historyに分離した修正候補（2026-11-14）**：[Draft #4626](https://github.com/hat47x/tei-platform/pull/4626) HEAD `94876821f784d5fa9f71b15a05ac4156221b2bc8`で、旧HEADの[Repository Health #43544373270](https://github.com/hat47x/tei-platform/actions/runs/43544373270)および[セルフビルド #43544373386](https://github.com/hat47x/tei-platform/actions/runs/43544373386)で実際に失敗した契約を4ファイルで修正した。

| 修正箇所 | 観測済みの旧失敗→修正の意味 | 実装後の受入停止線 |
| --- | --- | --- |
| `examples/data-source-workbench/query_route_separation_test.go` | SQL `:from`は宣言なしという旧Expectedが、実Loader宣言後にも`want [from]`として残っていた。新Sourceには`input from std.datetime`を要求し、未宣言入力集合は空へ更新 | SQL字面の静的検知は実PG Parameter Binderの証明ではない。XTEA別Workspaceの`:status`をこのQueryへ混入しない |
| `reference/world.json` | Canonical current Worldの`order_entry.recent_orders`に`inputs:[{name:from,type:std.datetime}]`が欠け、`workspace.Load`とのWorld同一性でFAIL | 旧受理Worldを新Sourceと同一扱いしない。新Goldenは変更後Current Worldに限定 |
| `internal/workspace/load_listing_fingerprint_test.go` | 旧Fingerpint `61ebb5ca...`に対しGo実CIで`435b687e...`を観測。値の来歴とCurrent World意味改訂を注記し、測定済み新値を固定 | この文字列の更新単体はOwner意味受理や過去のSource履歴保証にならない。最新HEAD Loadを実Testで再検証 |
| `tools/reference-plugin-self-build/historical_runner_parity_e2e_test.go` | 旧RunnerのLoaderは新しい`input`行を解析できず実セルフビルドでFAIL。Frozen Worktreeだけに**実git commit `e888bb8f...`の旧Query raw bytes**を戻す。SHA-256 `a7c1c4f6...`と新Sourceとの差を独立検査し、Frozen Diffは旧Manifest 2件＋旧Query 1件の3パス限定 | **現WorkspaceのQueryから宣言を消さない**。旧RunnerがFrozen版を通過しても、現Worldの新Queryを受理したことにはしない |

**再検査**：[#4626最新HEADのCI](https://github.com/hat47x/tei-platform/pull/4626/checks)はexact HEAD `9eecf2b9`で**18/18 Workflow完了（17 success、1 failure）**。[全体Health #43558268996](https://github.com/hat47x/tei-platform/actions/runs/43558268996)と[歴史Self-build #43558269076](https://github.com/hat47x/tei-platform/actions/runs/43558269076)はsuccess。残るAPI実依存E1 failureは別Owner #1182であり、PR全体PASSではない。別[Browser→JSON API実経路](https://github.com/hat47x/tei-platform/actions/runs/43544373457)の旧HEAD失敗はAPIの`tei/internal/database/sqlgen`2シンボル検出（Browser byte自体の走査成功）で、RA-0による因果は不明。#1182に別の実依存調査を残し、許可リストを黙って拡張しない。新RA-0 HEADの合格を確認したあとRA-1 #4631・RA-2 #4638の**積上げbaseが更新された事実**を明記して新Checkoutで再検証する。旧HEADのRA-1 Go成功、RA-2実PG 7/7成功を新baseのPASSとして再利用しない。

<!-- g49-current-windows-e1c-buildintent-heads-20261114 -->
**他レーンの最新実態を受入順に同期（2026-11-14）**：
- **Desktopの実使用**：[Draft #4587](https://github.com/hat47x/tei-platform/pull/4587) はHEAD `9b58533d`で[Windows WebView2 Workflow #43572235468](https://github.com/hat47x/tei-platform/actions/runs/43572235468)の**通常Desktop・生成Desktopの両Jobが成功**し、同HEADの12系統のCIもすべて成功した。旧HEAD `357345d7`のOS版取得に伴うタイムアウトは、Pythonの`sys.getwindowsversion()`による測定へ変更して解消した。これは両Desktopの限定的な実WebView2検証であり、**Stage1のTEI StudioがStage2のStudio実行ファイルを生成し、その実行ファイルを利用した**というセルフビルド一往復の証明ではない。全体P0 #2831/#4583は維持する。
- **Builder選択／実Child pin**：[Draft #4634](https://github.com/hat47x/tei-platform/pull/4634) 最新HEAD `7d6a1238` は**8/8 Workflow completed/success**。BuildIntent宣言→Resolver応答／選択Builder→起動前Image SHAを同じCheckoutで検証したが、Plugin主体の限定BuildPlanであり、非Plugin Desktop `N0〜N3`・OS Loader read-time byte/外部依存閉包、Stage2生成Desktop完成ではない。
- **署名Release独立HTTP受領**：[PR #4617](https://github.com/hat47x/tei-platform/pull/4617)は**main統合済み**。外部Node Processがテスト用loopback HTTPから署名Releaseと2 Member bytesを取得し、正常1／拒否9を検査。実GitHub Releases/外部Assetの配布・現在Trust・Audience Grant/Availabilityとは別であり、[Draft #4640](https://github.com/hat47x/tei-platform/pull/4640)の外部Release readback（GET 200/302、混入、Issuer差、実Body digest）は設計上の次工程。G49 H0 NativeにPlugin/JS/外部Releaseを必須条件として追加しない。
- **Script Launch**：[PR #4639](https://github.com/hat47x/tei-platform/pull/4639)はmain統合済みの計画改訂で、`#4636`の宣言preflightを現行設計に反映。Query RA-0/RA-1/RA-2のProduct Read、実Go Provider Entry/Effect、Studio Stage2のQualified Passには流用しない。

<!-- g49-currentworld-integrated-ra012-and-provider-identity-20261114 -->
### G49 RA-0〜RA-2Rの一体再検収とRA-2Pの実Provider境界（2026-11-14、最新他レーン整合）

**修正後Current Worldで再検証するための独立Draft**：[PR #4644](https://github.com/hat47x/tei-platform/pull/4644) HEAD `b5c23044ebaf8671d73a140da92fc9c4d74edff4` は、[#4626 RA-0](https://github.com/hat47x/tei-platform/pull/4626) HEAD `9eecf2b9`を**base**とし、[#4631 RA-1](https://github.com/hat47x/tei-platform/pull/4631) のGo本体・検査と[#4638 RA-2R](https://github.com/hat47x/tei-platform/pull/4638) の実PG16 Workflowを同一checkoutへ組み合わせた。旧RA-1の変更前Go blobと新RA-0上のblobが5ファイルすべて一致していることを事前検査し、RA-1のGo実装とテストおよびGo CIは**byte同一**。RA-2R CIは本PRでも起動するため`pull_request.branches`にRA-0 branchを追加したのみで、試験値やExecutor/DB契約は変更していない。元DraftはOwner正本として保持し、本統合PRは競合解消・merge順決定の代行ではない。

| 同一HEADの検収票 | 現時点に存在する証拠 | 失効・未成立の条件 |
| --- | --- | --- |
| **RA-0 Current/History** | `9eecf2b9`の18 Workflowは実起動、exact HEADの18 Workflowは**17 completed/success、1 completed/failure、未完了0**。実[Health #43558268996](https://github.com/hat47x/tei-platform/actions/runs/43558268996)と[歴史セルフビルド #43558269076](https://github.com/hat47x/tei-platform/actions/runs/43558269076)が両方success。旧 `94876821` は未使用`reflect`でHealth失敗、新HEADで除去済み | Current World/Golden/Fingerprintと歴史Frozen Runnerの**限定Go/実セルフビルド回帰は成功**。ただしBrowser→JSON APIの`sqlgen`2-symbol E1 failureは[#1182](https://github.com/hat47x/tei-platform/issues/1182)の別Ownerで、**PR全体は不合格・Draft未main**。Health合格を業務Owner Meaning/Current Grantへ昇格しない |
| **RA-0/1同一checkout** | [統合Draft #4644](https://github.com/hat47x/tei-platform/pull/4644)のRA-1 Go／旧Web回帰 Workflow [#43558633790](https://github.com/hat47x/tei-platform/actions/runs/43558633790)が**completed/success**。統合PRの3 Workflowは**同一HEADで3/3 completed/success**（RA-1 Go回帰、RA-2実PG、Issue-to-Design）。Go Driver/Query/Syntax/Validation・旧Web Target・参照Readerと`cmd/tei`の既存Goテスト・`go vet`をPR merge-to-head/clean照合つきで完走 | 旧#4631の[成功Run #43548961899](https://github.com/hat47x/tei-platform/actions/runs/43548961899)は**旧RA-0 base**の限定Go票。新仮統合HEADで`Query.Inputs`／Actual `time.Time`の正常1 Call・不正0 Callを再検証し、仮統合PASSをmain merge合格にしない |
| **RA-2R実PG16同一checkout** | 新Draftの[PostgreSQL Workflow #43558633773](https://github.com/hat47x/tei-platform/actions/runs/43558633773)は**completed/success、空2 DB/RLS/親＋7 subtestが非SKIP・全PASS**。仮統合SHA `fbf8fe55b92f2537cd4197e3c81df077d6f9ba1c`とPR HEAD `b5c23044...`を実Logで照合した。旧[#4638の実Run #43553849861](https://github.com/hat47x/tei-platform/actions/runs/43553849861)では隔離2 DB/RLS/7 subtest全PASS・非SKIP | **修正RA-0を含む同一Checkoutで実PG全7ケース非SKIP成功を確認済み**。ただし本当の通常製品`tei` CLIからのQuery Provider実選択・実呼出しではなく、**参照Readerのみ**の資格 |
| **RA-2P Product Operation** | 既存`ExecuteBrowseQueryInEnvironment`／`BrowseQueryExecutorMap`を利用できる。Provider・Instance選択などの**宣言値**と、実DBが返したByte/Rowsetは区別可能な受入票を作れる | **通常`tei` CLI→実選択Provider→実DB/Role/SQL/Params/Rowset→Function Data Context**の同一Attemptは未実装・未検証。Context実二ConsumerはRA-3、現在GrantはB1a-Pの別資格 |

**RA-2Pの実装を進める前の所有境界（データ様式Draft #4619の最新検討を採用）**：`DatabaseProviderBoundBrowseQueryExecutor.DatabaseProvider()`はExecutorの**自己申告**、`BrowseQueryEnvironmentExecution.Instance`は宣言側の束縛、`QuerySourceSHA256`は渡したQuery Source byteのDigestであり、**実Connection先PG16のDatabase/Role・実消費SQL/Params・Session/Scopeを保証する情報ではない**。製品PRでは既存DriverとEnvironmentの選択をそのまま使い、正例を`selected A→actual A`、負例を`selected A→actual B`／同名異Root・SQL・別DBへ分ける。事前拒否できる失格ParamはDB/Executor Call 0、**接続後に判別した別DBや権限Scopeの違いは不適格Resultとして成功Contextを返さない**。同一Attemptで確認できない項目は`unknown`と記録する。新しいProvider Registry/Host/Source正本/Reactive Engineは作らず、#2586/#2514/#1180へ実結果を渡す。

**並行する他チャットの最新適格性**：[#4642](https://github.com/hat47x/tei-platform/pull/4642)は**main統合済みのScript Launch計画更新（docs-only）**。[#4641](https://github.com/hat47x/tei-platform/pull/4641)はBuilderの**論理Graph→物理Build→実Artifact Consumer**対応とGCX-01〜08を整理した設計Draftで、非PluginのStage1→Stage2 Windows実成功ではない。[#4640](https://github.com/hat47x/tei-platform/pull/4640)は署名Release test-only loopbackで得た実GET証拠を、**実GitHub Releases Asset GET 200/302・署名Issuer/リダイレクト・実Body・現在Trust**へ継ぐ条件を置いた設計Draft。両者はG49のProvider/Native Readをブロックする追加Hard Gateにしない。Studio Desktopセルフビルド#2831/#4583が全体P0、Product Read #2586が並行P0であり、旧版の合格を同じ受入票へ加算しない。

<!-- g49-cross-lane-acquisition-migration-toolchain-20261114 -->
### G49 実際の受領結果に結び付ける追加条件（2026-11-14）

**一つの受注履歴の読取り**は、型付きQueryが実Providerを呼ぶことだけでは成立しない。Sourceと実行対象の対応、現在の利用者に対する読取り範囲、取得結果の被覆、生成したアプリがDBへ及ぼす作用、利用側で受け取った本文までを区別する。この整理は[main統合済みの横断Consumer設計 #4653](https://github.com/hat47x/tei-platform/pull/4653)のDefinition→Binding→Authority→Execution→Acquisition→Delivery→Acceptanceに従う**既存受入票の補足**であり、新しい共通Runner、権限管理機構、永続Evidence正本を追加しない。

| 境界 | 成熟した成果と、今回計画へ追加する条件 | Ownerが引き続き検収すること |
| --- | --- | --- |
| **取得できた範囲**（D1／RA-2P） | [取得条件観測Draft #4647](https://github.com/hat47x/tei-platform/pull/4647) HEAD `a962a3f6`は7系統のCI成功。実PG16でRLS、LIMIT、宣言外JOIN、ViewやPartitionによる制限を観測できる範囲では`partial`として理由を運び、通常のNative SQLでは`native-sql-predicate-not-closed`を`open`に残す。**制限が見えない状態は`complete`でも不存在証明でもない**。0行と未取得・非開示を区別し、会員自身の履歴に別会員の存在を推測させる表示を作らない | #2586／#2514。W4の実列OID・NULLの保存元、実DBと宣言Instanceの一致、Source現在性、Grantは未実証。#4647の参照Readを通常`tei` CLIのRA-2P成功へ加算しない |
| **業務操作によるDB変更**（G13／G25） | [生成アプリ修正Draft #4662](https://github.com/hat47x/tei-platform/pull/4662) HEAD `095c5a11`は、生成された`query`／`command`／`validate`でMigrationを暗黙実行しないコード候補と、生成バイナリの別Process負例を追加。Repository Health／Cache／既知脆弱性の**3系統CI成功**。通常Queryは既存DBを読取専用で開き、Commandは既存DBに限り更新し、ValidateはDBなしで実行する。**DB未存在・Schema不適合で業務操作が勝手にDDLやDB作成を行わないこと**を製品側の安全条件とする | #4657／#4234／#4125。これはSQLite単一Provider向けのRB0安全停止候補。実Schema/History/Release検証、明示Init/Upgrade、複数DB・PostgreSQL移行、旧新ClientのCutoverは未完成。DB接続成功を移行適格・現在Grantと同一視しない |
| **再現可能なビルド**（Studio P0） | [Toolchain観測Draft #4648](https://github.com/hat47x/tei-platform/pull/4648) HEAD `64fb0f9a`は8系統CI成功。Go 1.26.11／1.27.0の実測で同じBuild計画でも生成バイトが異なる例を確認し、`toolchainObservation.matched`と`namedByPlan=false`を区別する。前者は申告されたファイルの読戻し一致で、実際にそのToolchainを起動した証明ではない | #2831／#4583。ToolchainをBuild Intentの正式入力に含めるか、Build子Processの実起動とStage1→Stage2成果物受領をどう束縛するかはOwner判断。現時点のSeed Trust／Stage2完成を宣言しない |
| **Desktopでの利用** | [Windows再検証Draft #4587](https://github.com/hat47x/tei-platform/pull/4587) HEAD `9b58533d`は12/12 CI成功。通常版と生成版のWebView2実Jobが両方成功した | B0の実使用に限定。正式な非Plugin Build Subject→実ArtifactSet→Stage1再生成→Stage2起動→WebView2利用を同じ実行で結ぶB2/B3は未達。計画優先順位は変更しない |
| **専門Toolkit・Plugin** | [数理・統計・科学Toolkit #4663](https://github.com/hat47x/tei-platform/pull/4663)の**設計文書はmain統合済み**。これはWindow集計やPERT等の計算機能が実装済みという意味ではない。[役割別Plugin構成 #4664](https://github.com/hat47x/tei-platform/pull/4664)は未統合で、HEAD `dcb694cd`のRepository Healthに失敗が残る。二つの計画の実装資格は別に検証する。統計Window／WBS・PERT／科学計算等の独立Expected、Studioと他Targetの受領条件を整理した | 新Core型・専用DSL・科学Runtime・第二Plugin Hostは先行採用しない。P0のQuery実Read・Studioセルフビルドを待たせず、外部Runtime不要の小さなWindow集計から既存Operator/Consumerで適合性を測る |

**実装順**：最初に[RA-0〜RA-2R一体検証Draft #4644](https://github.com/hat47x/tei-platform/pull/4644)の実Go／参照PG成功を維持したまま、RA-2Pで**通常製品`tei` CLI→実Provider/実DB・Role・SQL・typed Params→Function Data Context**を一つのAttemptとして検査する。取得範囲を`complete`へ推測昇格せず、通常操作が暗黙DDLを実行しない負例も別Ownerへ渡す。RA-3で標準Displayと独立Native Consumerの受領本文を独立に照合し、B1a-Pで会員・匿名・運用者ごとの現在Grantと開示範囲を別途確認する。Studioは非Plugin DesktopのStage1→Stage2一往復を優先し、Toolkit・Migration本格適用・公開Web共同編集をその完成の前提にしない。

**次に実装する一本の最短経路**：#2586 Ownerが`RA-0 main適格化→RA-1 exact base再検証`を先に行い、RA-2参照PGで既に観測した同じQuery/Input/Resultを**正式Product Operation→通常`tei` CLI（同一Subprocess）→実Context→Receiver A/B**へ接続する。Providerは既存Environment/Registryを選択し、Actual Executor/SQL bytes/Session/Rowsetと独立Expectedが同一Attemptで照合できる場合に限りD1 Productの限定受理を検討する。新Host・第二Resolver・暗黙SQL Placeholder推論・新Measure Engine・関数型DSLの表面露出はしない。RA-2のPG Fixtureから再利用するのは**試験手順と観測上限**であって、Reference入口自体を本番Runnerへ名前変更しない。

**横断的停止線**：main統合された[#4636](https://github.com/hat47x/tei-platform/pull/4636)のCapability Input/Effect宣言preflight、[#4634](https://github.com/hat47x/tei-platform/pull/4634)のResolver→Child Pin、[#4637](https://github.com/hat47x/tei-platform/pull/4637)のREA Host固定Selector byte readは、各別OwnerのDraft・限定CI成功であり、Query/Persist/Native HostのGrantを代替しない。共有するのは`Source/Declaration→Selection→Actual Call/Consumed Bytes→Actual Receiver→Independent Expected→Owner Acceptance`の**受入票の構造**のみ。Web/Wails公開は#1824/#3421へ、Studio Desktopセルフビルド#2831/#4583は全体P0のまま。

**計画統合状況**：同一計画ファイルを変更する並行[PR #4600](https://github.com/hat47x/tei-platform/pull/4600)の「問い相対旧依存辺N16/N17」「Studio Windows B0とBuildIntentギャップ」の二行を、本Draftにも**内容を欠落させず**取り込んだ。双方はまだ別Branch/未mainであり、#4600の採否・閉鎖、mainへの実マージ、競合解消を代行したものではない。新実行試験・Owner Meaning受理はNOT RUN。

<!-- g49-b1ap-trust-scope-matrix-20261114 -->
## G49 B1a-P：B2Cの本人・公開・計測を別資格として検収する（2026-11-14）

**位置づけ**：B1a-IのRA-0〜RA-2Rは、[統合Draft #4644](https://github.com/hat47x/tei-platform/pull/4644)の限定同一checkoutでGo引数拒否・参照PostgreSQL 7ケースが成功したにすぎない。現在の製品入口RA-2P、同じContextの独立二Consumer受領RA-3、実公開HostでのB1a-Pは**未成立**。公開資格を得るために新しいTEI Host・Identity台帳・専用Frontend SDK/Runtimeを設けない。実Hostが既存の認証・認可責務を持ち、TEIの型付きOperationとProviderは業務意味・データ取得・結果構造を共有する。

| 利用場面 | 必要な本人・対象資格 | 開示と操作の境界 | 最小の独立反例 |
| --- | --- | --- | --- |
| **匿名の商品閲覧** | 認証主体を要求しないPublic Scope。公開済み商品・価格の「版」と有効期間は区別する | Publicに分類されたField/Artifactだけ。個人価格、会員在庫予約、運用情報は混入させない | Public CacheへPrivate Projectionを保存、旧公開版だけが残る |
| **ゲストのカート** | 一時Session/所有証拠。認証済み顧客や組織Membershipへ自動昇格しない | 仮CartはOrder確定でもPayment受領でもない。Session回復・紐付け時は別の実Host判定 | 別Guest Sessionから同じCart IDを読める／ログイン時に他人のCartへ誤結合 |
| **本人の注文履歴** | 実Hostで検証した現在Principalと、対象Customer/Orderとの権威ある対応、閲覧時点の現在Grant。期間入力`:from`は絞り込みであって認可ではない | Row Scope＋Field/Column Projection＋用途に沿う説明を独立判定。実DBのRLS/Maskは有効な防御層だが、Customer本人の資格そのものではない | 同じ注文値・同じ`:from`でW0許可→W1失効、他人の注文ID、RLSが0件を返すが全件0と誤認 |
| **運用者・サポート** | 別の運用者Principal、用途・対象・必要な現在権限。一般利用者としてのGrantやOrg Membershipを流用しない | 特権閲覧・訂正・代理操作を混在させず、利用目的と監査を実Hostの契約で判定 | 会員向けPublic/Private Cacheへ運用者の補助列・件数・診断を返す |
| **分析・実験計測** | Consent/目的/有効版を実計測時点で検査。Experiment Allocation IDを本人Customer IDと同一視しない | Assignment・実Exposure・Action Intent・業務Effect・Outcomeを別証拠とする。Consentなし・取得不能を非購入に変換しない | 未同意Event送出、露出のない割当をCVへ計上、母集団/欠測を落としたCVR改善主張 |

**B1a-Pの最小実行順**（R-Dの内部受入手順であり、RA-2P/RA-3の前提Gateにはしない）：

1. **P-A Host identity / audience**：既存Hostで受領したPrincipal・Session/Guest・Audienceの出所を確認。Frontendの自己申告Header、Query、DOM選択、旧Cookieだけでは現在の業務本人としない。匿名Publicはその旨を明示する。
2. **P-B Subject link / Grant**：Customer↔Orderの実関係と操作用途・時点・Scopeを突合。照合不能、permission denied、旧Grant、部分Sourceはunknown/deniedを区別して拒否または限定返却とする。公開向けResponseの許可判定は実返却直前に再確認する。
3. **P-C Actual projection / delivery**：選択Query/Providerだけでなく実SQL/DB Role/実Rowset、Row/Column/Relation/COUNT/SUM/診断Metaの実開示、Serializer/HTTP Response、Cache・旧Clientまで**同一Attempt**で検査。内部DSN、Source Root、秘匿列名、件数などがError/Timing/Cacheから推知できる経路を否定対照に含める。
4. **P-D Revocation / independent readback**：W0閲覧成功→W1 Grant失効、別Principal、旧CDN/Browser Cache、別Tab、Client再送で再試行。実Hostの現在認可と独立受領を確認し、保存済み旧証拠やResult byte一致で権限を復活させない。強い全層原子公開は暗黙の必須要件にせず、残存旧配信を検出・遮断・説明する。

**公開資格票**は `Principal source / customer link / purpose / current Grant / row scope / column projection / actual receiver / response version / cache audience / revocation check / independent Expected / Owner acceptance` を列として持つ。原データが0件、Field NULL、RLSによる部分集合、列Mask、データSource欠落では`empty`と`complete`を同一視せず、取得範囲と不明理由を記録する。既存[#2506](https://github.com/hat47x/tei-platform/issues/2506) Context、[#1656](https://github.com/hat47x/tei-platform/issues/1656)/[#2516](https://github.com/hat47x/tei-platform/issues/2516)開示、[#1043](https://github.com/hat47x/tei-platform/issues/1043)/[#3412](https://github.com/hat47x/tei-platform/issues/3412)本人/Session、[#3271](https://github.com/hat47x/tei-platform/issues/3271)/[#2604](https://github.com/hat47x/tei-platform/issues/2604)失効、[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)独立Expectedへ委譲する。

**先行順位を維持**：全体P0はStudio Desktop Stage1→Stage2セルフビルド[#2831](https://github.com/hat47x/tei-platform/issues/2831)/[#4583](https://github.com/hat47x/tei-platform/issues/4583)。並行P0は[#2586](https://github.com/hat47x/tei-platform/issues/2586) RA-2P通常`tei` Product Read→RA-3二Consumer。B1a-Pはその**外部公開への追加資格**。B1b Cart/Order/Payment副作用、B2 Variant/Experiment、B3 H0/H1/H2の費用・性能比較、B4予約/Subscriptionへの拡張を初回ReadのHard Gateにしない。成功資格はSource宣言、局所Go、参照PG、製品CLI、Native、公開Host、Business Effect、実験効果で別々に記録。本文は設計・受入計画であり、実公開認証・Commerce・Browser E2E・CVR実証を行った意味ではない。

<!-- g49-b1b-effect-measurement-separation-20261114 -->
## G49 B1b〜B3：購入の確定・公開切替・計測の資格を連結せず照合する（2026-11-14）

**採る判断**：B2Cの差別化は新しいCheckout/Analytics Engineを作ることではなく、既存の型付きOperation/Effect/Receiptと、独自Frontend/Commerce/Flag/Analyticsの**異なる正本の間で、何が実際に確定したかを取り違えず変更できること**にある。B1a-Iの正式Product Read（RA-2P→RA-3）とB1a-PのCurrent Grantはそれぞれ未成立のまま。以下はその後段の**実施手順・独立Expected候補**であり、実Commerce・Browser・Field実験の完了を表さない。新StateMachine/Host/決済処理/統計Engine/必須Client SDKは設けず、[#1174](https://github.com/hat47x/tei-platform/issues/1174)、[#1129](https://github.com/hat47x/tei-platform/issues/1129)、[#3503](https://github.com/hat47x/tei-platform/issues/3503)、[#951](https://github.com/hat47x/tei-platform/issues/951)、[#1180](https://github.com/hat47x/tei-platform/issues/1180)を再利用する。

| 一つの購入導線の観測点 | 正本と許される主張 | 禁止する昇格・必須反例 |
| --- | --- | --- |
| **① Product/Offer表示** | Product/Price/Promotionの公開版・通貨・有効時刻・Audience、SSR/Edge/Client/Cacheで実表示したVariantを別票に記録。表示は見積りまたは案内である | 古いCDN/Clientの割引表示を現在の販売価格とみなさない。C0の文言変更に実効Coupon/Disclosure/Consent変更を混入させない |
| **② Cart/Checkout Intent** | 同一操作対象・選択Customer/Guest・数量・Quote版、二重送信を判別できるOperation Identity。Optimistic UIは仮状態に限る | 画面上の「完了」、FlagのAssignment、Click/IntentをOrder・Payment確定とみなさない。Guest→会員結合は現在Hostで別判定 |
| **③ 実Provider確定境界** | 権威あるServer/Commerce Providerが現在の価格・税・Coupon・在庫・対象・実行権限を再評価し、選択Providerと実呼出しProvider・送信要求・応答・Commitを突合 | 旧VariantのOffer、旧Grant、A選択→B実Call、Hookのbefore/after成功だけでCommit成功としない。実Provider能力を超えるexactly-onceを宣言しない |
| **④ Effect/Receiptの確定** | 同じOperation IdentityでReceipt・再照会可能なOrder/Payment Outcome・独立Readを分ける。重複要求はProviderの冪等契約に従い再照合する | Timeout/応答喪失/unknown commitでは**未確定**のまま。安全な自動再送と仮定せずlookup first、照会不能はunknownを維持。Client UIの成功表示やAnalytics Eventで補完しない |
| **⑤ Experiment/Analytics** | Assignment、実際のExposure、許可されたEvent、Action、業務Effect、Outcomeを異なる観測とし、母集団・欠測・Consent版・割当版・観測時刻を記録 | Exposure未観測を非露出確定、計測不能を非購入、Order確定を因果upliftに変換しない。SRM、返品・取消・粗利益等のguardrailは既存分析/Providerを利用 |
| **⑥ Release/撤回** | UI/Creative/Flagのロールバックと、既存Order/Paymentの訂正・返金は**別操作**。旧SSR/Edge/Client/Service Worker・Private Cacheの生存と現在Backend受理条件を照合 | Flag巻戻しで既存の注文Effectを消したと扱わない。既配信・オフライン保存済みbyteを遡及的に消去できる保証はしない。失効後の**新規配信**を現在Grantで抑止し、残存配信は別途検出・運用対処する |

**B1bの最小縦切り**：公開の本番決済ではなく、隔離したCommerce Sandboxを一つ選ぶ。正常Cart→Checkoutだけでなく、同じOperation IDによる重複送信、Commit前拒否、Commit後ACK喪失、旧Quote/旧Grant、Provider選択と実Callの不一致を各一組の正負対照にする。外部Effectについては、Client表示・実Call・Provider Receipt・独立Order再読込みを別列に残す。Writeの効果や権限を証明できないときは`unknown`とし、既存[#1174](https://github.com/hat47x/tei-platform/issues/1174)/[#1129](https://github.com/hat47x/tei-platform/issues/1129)へ未成立を返す。B1a-Pの公開Host合格をSandbox内のEffect実装の着手条件にせず、外部公開の認定には別途現在Grantを要求する。

**B2の最小縦切り**：既存Experiment/Flag Providerを任意選択し、**一つの既存Native画面**でAssignment→SSR実表示→Hydration→Exposure→任意Analytics送出→Checkout Outcomeを時点と版付きで追跡。Variant混在、旧Client復帰、未同意、計測欠落、遅延Event、既存注文取消後のOutcome誤計上を反例にする。Payload/集計で個人識別情報・顧客関係・DSN・内部Evidence位置を無断露出しない。結果の`consent-denied`、`not-observed`、`unavailable`をゼロEvent／ゼロ購入と同一視しない。

**変更影響／失効への引渡し**：Native Frontend・CMS/Creative・Flag/Allocation・Target Build/Release・業務Rule・Provider/Contract・Current Grant/Consent・Source Relationの実効差分から、既存[#4518](https://github.com/hat47x/tei-platform/issues/4518)/[#3271](https://github.com/hat47x/tei-platform/issues/3271)/[#2582](https://github.com/hat47x/tei-platform/issues/2582)/[#2600](https://github.com/hat47x/tei-platform/issues/2600)の必要上流・実消費・失効候補を照合する。ファイル種別が文言/画像でも価格/同意へ影響するなら軽い変更レーンで逃がさない。旧Graphから削除されたRequired辺、A→B→A、Provider/Generator版変更、Audience/時点切替を「byte一致だから安全」と判断しない。逆に無関係なNative Routeや未選択H2 Adapterを巻き込む過剰失効も検出する。Graph/Source Universeがpartial/unavailableなら`no impact`と断定しない。

**B3の比較条件**：[#2018](https://github.com/hat47x/tei-platform/issues/2018)の既存比較に、H0=Nativeのみ、H1=選択した型付きContract/Build-time Adapter、H2=さらに任意Experiment Adapterを、**同じNative Frontend・同じ実Provider/Scenario・同じ機能・同じ変更・同じ測定条件**で投入する。正確性を独立Expectedで先に判定し、初回実装工数・変更時間・Review/復旧工数・追加JS/HTTP Request/TTFB/INP/LCP/CLS・Provider/運用費・発見した不正/欠測を別票に採る。初期値は未測定。H0にTEI JS/DOM/Router/Runtimeを強制しない。H1/H2の費用が便益を超えるときは**Plugin非採用・撤去を正式な合格選択肢**とする。CVR/粗利益の因果効果は標本、割付、Consent、追跡欠測、期間、統計的不確かさを確認した実Experimentがなければ`not measured`とする。

**順序と責務**：全体P0は[#2831](https://github.com/hat47x/tei-platform/issues/2831)/[#4583](https://github.com/hat47x/tei-platform/issues/4583) Stage1→Stage2 Desktop Self-build。並行P0の[#2586](https://github.com/hat47x/tei-platform/issues/2586) RA-2P/RA-3からB1a-Iを実Consumerへ接続。B1a-Pは[#1043](https://github.com/hat47x/tei-platform/issues/1043)/[#1656](https://github.com/hat47x/tei-platform/issues/1656)/[#2516](https://github.com/hat47x/tei-platform/issues/2516)の実Host開示で別検収。B1bは#1174/#1129/#951、B2は#3503/#2604/#3271、B3は#2018へ受入を返す。すべて[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)の既存Independent Expectedに追記し、**B2C専用の第二Scenario/Effect/Analytics正本を作らない**。本文は設計と検収順の更新であり、新規Go/PG/Browser/Commerce/実験試験とOwner意味受理は`NOT RUN / NOT ACCEPTED`。

## プロセス・イベント・応答を共通の意味から説明する（設計候補）

Webの要求、CLIの起動、タイマー、Message、画面操作には、それぞれ異なるHost・起動方式がある。ここで標準化を検討するのは一つのイベントループではなく、**Trigger→型付きInvocation→Function/Rule→State/Effect→Outcome→Response／Consumer受領**という意味の対応である。長寿命Processの起動・停止と、一件の処理の成功・失敗も混同しない。

初期の受入は、受注受付の説明用Fixtureを使い、HTTP/CLIの二入口が同じ意味Operationへ至るかをHeadlessで照合する。期限の境界、現在Grant、DB Commit後の通知結果不明、重複・逆順Event、未実装のTimer Providerを負例にする。外部部品はContractとTODOを先に記述し、既存Driver ScenarioのMockと独立Expectedで基本設計からシミュレーションする。ただし、Mockの成功は実DBやBrokerの実行証拠にならない。

詳細は[Lifecycle・Trigger・Operationの共通意味設計](../design/PROCESS_LIFECYCLE_TRIGGER_OPERATION_SEMANTICS_2026-11.md)を参照する。Ownerは[共通Application API #1158](https://github.com/hat47x/tei-platform/issues/1158)、[Script Launch #4495](https://github.com/hat47x/tei-platform/issues/4495)等の既存Issueに分け、新Runtime・Dispatcher・Schedulerを前提にしない。**現行P0のStudio Stage1→Stage2と通常CLIの実Readには、新しい先行依存を追加しない。**


<!-- g49-lifecycle-process-invocation-acceptance-20261114 -->
### G49の読取りと業務確定を、同じ意味モデルから別々に検証する

[共通実行モデルの設計 #4665](https://github.com/hat47x/tei-platform/pull/4665)と[Lifecycle・Triggerの設計 #4666](https://github.com/hat47x/tei-platform/pull/4666)はmain統合済みである。ただし、両方とも**設計上の対応関係**を定めたもので、共通Event Loop、Scheduler、Graph Compiler、Host、正式DSL構文の新規採用ではない。G49では、Processの生存状態と、利用者による一件のInvocationが成功したかを別に扱う。

**最初は二種類のOperationを混ぜずに試す。** `order_entry.recent_orders`は指定日時以降の注文履歴を読み取るOperationであり、RA-0〜RA-2Rでは型付き入力と使い捨てPGの参照読取りまでを検証している。受注確定`submit`はDB Commit・Receipt・通知などの外部作用が関係し、読取りが成功してもその資格を引き継がない。どちらも、元のSourceにあるSubject・Guard・入力・Output/Outcome・必要なEffectを意味の対応元とし、説明文・処理図・Scenarioを派生表現として生成する。生成した説明文や図を第二の業務意味正本にはしない。

| 段階 | 最小の確認 | 必ず区別する反例 | Owner |
| --- | --- | --- | --- |
| **LifecycleとTrigger** | CLI起動とHTTP要求が同じ意味Operationを指せるか。単発CLIに常駐Loopを要求しない | Triggerの宣言を、実Schedulerの発火や現在の実行許可と混同しない（PL-01/02/06） | [#1158](https://github.com/hat47x/tei-platform/issues/1158)・[#4495](https://github.com/hat47x/tei-platform/issues/4495) |
| **Typed InvocationとRead** | `from`の宣言・実引数・選択Provider・実Connection・取得したRowsetとCoverageが同一Attemptに対応するか | 選択A／実B、型違い、RLSの`partial`、0行を全件不存在と誤認する場合（PL-01/10、PX-10） | [#2586](https://github.com/hat47x/tei-platform/issues/2586)・[#2514](https://github.com/hat47x/tei-platform/issues/2514) |
| **意味評価と実作用** | 受注確定のGuard、期限と現在Grant、提案されたState/EffectをContractとMock／独立Expectedで先に対照する | Mockの受注確定を実DB Commitと呼ぶ、期限の発生時刻と判定時刻を取り違える（PL-03/07） | [#1129](https://github.com/hat47x/tei-platform/issues/1129)・[#1174](https://github.com/hat47x/tei-platform/issues/1174) |
| **EffectとOutcome** | Commit成功・通知送信・通知受領・結果不明を別Receiptで検証する | Commit後のACK喪失を未実行と誤認し、無条件再送で注文を重複確定する（PL-04/05/09、PX-03/04） | [#1174](https://github.com/hat47x/tei-platform/issues/1174)・[#1129](https://github.com/hat47x/tei-platform/issues/1129) |
| **Responseと実Consumer** | HTTP/CLI/Nativeへ同じ対象・版・結果の適切なProjectionが届いたか。必要な現在Grantを受領時にも照合する | HTTP 200、CLI終了コード0、表示成功をConsumerの意味受理／業務確定と同一視する（PL-10、PX-01/11） | [#1251](https://github.com/hat47x/tei-platform/issues/1251)・[#3509](https://github.com/hat47x/tei-platform/issues/3509) |
| **図解・Target移植** | 同じ意味からLifecycle／Control／Effect／Traceの図を読取専用で投影し、Source位置と安定IDを保持する | 図の配置変更で意味Revisionが変わる、同期→非同期移植で順序・期限・Effect保証を落とす（PX-05/06/12） | [#4198](https://github.com/hat47x/tei-platform/issues/4198)・[#1124](https://github.com/hat47x/tei-platform/issues/1124) |

<!-- g49-source-diagnostic-four-layers-20261114 -->
**宣言を編集した時点と実行時の検査も分ける。** [DSLの四層計画 #4652](https://github.com/hat47x/tei-platform/pull/4652)と[引継ぎ・索引修正 #4659](https://github.com/hat47x/tei-platform/pull/4659)はmain統合済み。A＝Source構文・位置、B＝Workspace全体の意味整合、C＝Adapter前の構造拒否、D＝公開Entry・現在Grant・実Consumerの受領を、それぞれ独立に確認する。[実Sourceからの拒否テストDraft #4654](https://github.com/hat47x/tei-platform/pull/4654)はA/C、[同名Capability入力のWorkspace診断Draft #4655](https://github.com/hat47x/tei-platform/pull/4655)はB/CのGo実装候補だが、**両PRとも現HEADのRepository Healthに失敗が残り、main未統合**。ログ上の`gofmt`差分を修正してから同HEADで再試験し、Source位置のないRuntime診断に架空の字句位置を付けない。Parserが受理したことだけで実行許可を付与せず、Bで見つけた違反をCのAdapter call 0と照合する。Dの公開・現在Grant・実Providerは別Ownerで未実証である。

**実現順**は、既存のProduct Read RA-2PとStudio Stage1→Stage2を先に完結させ、共通Lifecycleの最初の読取り専用Projectionをその結果へ結び付ける。TODO・Mockで外部部品を置き換える設計段階では、入力・結果・欠損・副作用・実装未接続を明示し、Mockと本番Providerを同一の成功票にしない。実Targetへの移植は、実際のInvocation、作用、Response、Consumerの受領を比較してから判断する。**この節は設計とScenarioの引渡しであり、新たなGo／DB／Windows／Scheduler実験の完了ではない。**

<!-- g49-effective-placement-evidence-reconciliation-20261115 -->
### G49 横断機能の実効適用：Graphの対象選択から利用側の受領まで（2026-11-15）

**判断の要点**：アプリケーションの構造Graphで「対象を選べた」ことと、その機能が**生成・配布・表示・送信・受領**されたことは別である。全ページ共通の計測、アクセシビリティ補助、監査、キャンペーン挿入などの横断機能に対し、既存のSource/Meaning→Graph索引→Plugin/Hook→Builder→Target→実Consumerという受渡しを、**適用義務単位の照合**として検証する。新しいAspect Weaver、Graph Compiler、常駐Browser SDK、Host、Analytics Engineは追加しない。詳細の受入Ownerは[高度B2C #3509の追補](https://github.com/hat47x/tei-platform/issues/3509#issuecomment-6891903592)、共通Graph/Hookは[#4198](https://github.com/hat47x/tei-platform/issues/4198)・[#3503](https://github.com/hat47x/tei-platform/issues/3503)・[統合設計 #4681](https://github.com/hat47x/tei-platform/pull/4681)とする。

**Graphと意味の分離**：原Sourceを上書きする新しいGraph正本は持たない。NodeはQualified Subject/Role/Scope/Revision、Edgeは方向・関係Role・発生箇所・安定した出現Identityを区別し、同端点間の多重辺を潰さない。Graphの描画座標・折り畳み・視覚的グループ化は意味を変えない。Selectorの対象Universeには、**現在一致したNodeだけでなく、今後一致し得る公開Route・Variant・Plugin公開Facetと未探索依存**を含める。静的なTEI RouteだけでNative Framework、外部CMS、旧CDN/Clientの本番全域を閉じたと主張しない。未観測の外部要素は問い相対のunknownとして持ち、無関係な部分を不必要に失効させない（#2495/#2497/#2582/#3262/#4518）。

| 別々に検収する段階 | 実際に確認するWitness | 誤って認定してはならないこと |
| --- | --- | --- |
| **U：対象と義務** | Subject/Route/公開条件、必須・任意の別、Universeと探索範囲、対象版、除外・未解決 | 宣言Routeを列挙しただけで「本番の全Pageを網羅」 |
| **S：選択** | matched / excluded / undetermined、Selector/Plugin公開Facetと依存版 | matchedだから生成済み、閲覧可能だから実行可能 |
| **G：生成・梱包** | Role付きGraphの対象→Hook Slot/Placement→Builderの実入力→Artifact Member/BOM | 生成ソースに文字列があるだけで配布済み |
| **D：配布・取得** | Release/Response/SSR・Edge・CDN・Cache・旧Clientの実バイト列と時点 | 最新Builderの成功を、利用者の最新Release受領と同一視 |
| **V：利用・露出** | Navigation種別、実表示、Variant、可視化、Consent、実ブラウザ観測 | Feature Flag割付や評価を、実際のExposureと同一視 |
| **R：外部受領・Effect** | Collectorの受領、外部OperationのReceiptと独立Readを別々に照合 | 送信しただけで分析に反映、クリックしただけで購入確定 |

この表は**新しいCore state/API/永続Evidence正本ではない**。U/S/G/D/V/Rは既存の#951/#1016（Composition）、#3278（Trait/Hook）、#1121/#2090（Target/再生成保持）、#2600/#3271（版・Cache）、#2516/#1174（開示・権限・Effect）、#1180/#2514（独立Expected）の観測欄として使う。1 Route→複数Variant/Artifact、1 Asset→複数Route、SSR＋SPA→重複通知があり得るため、**Node件数やScript件数の単純な一致を合格条件にしない**。必要な適用範囲、出現多重度、未観測範囲を明示する。

**表現と工程の再利用**：標準データ構造のGraph/Relation/SequenceとプロセスのTrigger→Invocation→Function/Rule→Outcomeを接合するが、Webページ遷移（Interaction）、販促・実験（Experience）、購入・注文確定（Business Effect）は別Flowのまま対応付ける。Graphは読み取り・変換・生成の共通入力であり、画面の内部状態・業務トランザクション・購買の正本ではない。REAの経済Eventは必要なら業務Outcomeを説明するRoleとして使用し、Analytics EventやFlag Evaluationと同じ実体にしない。Node ViewはPlugin配線、Data Flow、Journey、Lifecycleを別Projectionで表示できるが、Canvasの線をそのまま実Provider Invoke/Grantに昇格させない。Bindingは公開されたContract/Slot/Revisionの範囲だけを継承する（#2619/#4350/#4198/#951/#2386）。

**適用される場所を固定しない**：B2C向けの上位PluginはDistribution（配布・切替）、Authoring（Journey/Rule記述）、Composition（公開Contract/Slot選択）、Organization（担当・承認の責務）、Runtime（任意Providerの実処理）、Disclosure（Audience/用途/同意）の各Scopeへ**分離して実現**する。Pluginを選択しただけで全Scopeの能力・現在のGrantを得ない。H0＝Nativeのみ、H1＝任意ContractとBuild時生成、H2＝任意の実験/計測Adapterは正規の三方式とし、H0/H1はTEI固有Browser JS/DOM/Router/通信Proxyを必須としない。B2Cへの進出を標準Rendererの採用率で評価しない（#2018/#951/#1016）。

**同意と試験母集団を守る**：Assignment（割付）／Flag Evaluation／Rendered・Visible Exposure／User Action／Authoritative Business Effect／Measured Outcomeを分ける。Evaluation回数≠表示回数、計測欠損≠非購入である。未同意の計測送信を「欠測修復」で自動再送せず、実験ID・Targeting Keyから業務Customerや認証Principalを推定しない。公開情報・非公開情報、行列Scope、Cookie/Cache、外部Egress、ログ/診断/集計・件数の漏えいも用途別に区別する。OpenFeatureのEvaluation Context/Hook、Webのbfcache `pageshow.persisted`、WCAG 2.2、Core Web Vitalsは**外部の比較基準**であり、採用済み実装や実適合の証拠ではない（#1043/#1656/#2516/#3412）。

#### 次の実装差分と独立Expectedへの引渡し

| 順番・既存Owner | 最初に固定する一つの試験 | 成立条件と実装しないもの |
| --- | --- | --- |
| **EP-0：read-only Scope/Selector** #4198/#3509/#4518 | 既存Subject・公開Route一つと、未取得Native/CMS Routeを含むUniverseを宣言してGraph/Selectorのmatched・undeterminedを比較 | 実Source/ScopeとDeclarationを区別。静的範囲の一致から全サイトcompleteを発行しない |
| **EP-1：生成物Member照合** #951/#1121/#2090 | EP-0で選択した一つのHook Slotから、既存Builderが実際に含めたMemberを同一Source/World/Generator版でReadback。生成ソースあり・BOM欠落を負例にする | SelectorのPASSだけでは合格にしない。新Graph Engineや全Native Scannerなし |
| **EP-2：配布版とBrowser** #2600/#3271/#3509 | 一Targetの静的ページまたはSSRで、実Response/旧Cache版とBrowserの実Navigation・可視化を別観測 | Release成功からClient受領を推論しない。NativeだけのH0を破壊しない |
| **EP-3：同意/二重送信・効果** #3503/#2516/#1174 | SSR→SPA、bfcache、Consent拒否、Analytics受領と注文Receiptを別々に観測 | 未同意送信ゼロ、必要な多重度の検証、Effect unknown時のlookup-first。実PaymentをMockで置換した合格なし |
| **EP-4：価値の比較と採用** #2018/#3796/#3509 | H0/H1/H2で同じTarget/要求/Provider/独立Expected、変更1回とRollback1回を比較 | 手書き残差、対象漏れ、再生成破壊、JS/通信・Core Web Vitals、検証工数、復旧時間・運用費を測る。CVR改善は適切な実験以外から推論しない |

**負例の固定（新しいScenario正本を作らない）**：既存#3509のAX/GQ/BC、#1180/#2514に `G49-EP-01`〜`G49-EP-10` の参照名で引き渡す。①未探索動的Page、②Member未収録、③SSR/SPA二重通知、④Consent拒否、⑤bfcache復帰・prerender、⑥旧CDN/Client、⑦割付のみで未露出、⑧購入ACK喪失、⑨H0/H1/H2のJS/通信差分、⑩見た目だけの変更に偽装した価格・同意の実効変更を一因子ずつ対照する。前回Issue追補の短縮名`PL-01〜10`は他のProcess/Lifecycle試験名と衝突し得るため、**このG49固有参照名を使い、別のテスト番号体系として採用しない**。

**作業順序と証拠の上限**：全体P0はStudio Stage1→Stage2セルフビルド（#2831/#4583）、並行P0は通常製品`tei`→実Provider→Function Data Context→独立二Consumer（#2586/#1251）。EP-0/1はその足場を再利用する小さなread-only/Builder試験として並走できるが、B1a-P公開Grant、B1b Commerce Effect、B2 Exposure/Consent、B3性能・開発費の実測をP0の前提にしない。B0限定Inspectorと既存Source/Graph設計はmainにあるが、**本節で計画した新たなGo/CLI/Builder/Native Browser/配布/同意/Collector/Commerce実試験、Owner Meaning受理、CVR改善はNOT RUN / NOT ACCEPTED**。


<!-- g49-gpd-placement-mode-20261115 -->
### G49：横断機能の実現方式を選び、実際に使われた成果まで照合する（2026-11-15）

**今回加える判断**：前節のU（対象）→S（選択）→G（生成）→D（配布）→V（実表示）→R（受領）は、どの横断機能でも必ず同じ実行経路を通るという意味ではない。[宣言的実装のG/P/D比較 #5069](https://github.com/hat47x/tei-platform/pull/5069)と[共通Process実現の整理 #5071](https://github.com/hat47x/tei-platform/pull/5071)を受け、**同じ受理済み意味を、対象の場所と時点に応じてどこで実現するか**を先に判断する。Graphの対象選択は共通でも、すべてをGo/JS生成または常駐TEI Interpreterへ通さない。方式はアプリケーション全体に一つではなく、個々のBinding/Placementごとに選ぶ。選択した方式の実証と、別方式への置換可能性は異なる資格である。

| 実現方式 | B2Cで適する例と必要な性質 | 必ず別に確認する事実 |
| --- | --- | --- |
| **G：Targetコード・静的成果物の生成** | 公開可能なSEOメタ情報、静的文言、型付きClient/Server Adapter、変更の少ないHead/Section部品。SEOや初回描画を妨げず、BrowserでのTEI実行を要求しない | Source/Meaning/生成器Pin→実Builder入力→Artifact Member→実配布。コード生成に成功しても公開済み・表示済みではない |
| **P：既存の型付きOperator・汎用Functionによる評価** | 既存RuleやProfileのパラメータに基づく限定判断、Request/Session単位の出し分け。新しい汎用Interpreterを足すのではなく**選択済みの既存評価処理**を適用する | 演算子版、入力の粒度・NULL/未取得、評価時点、Read Footprint、Targetに許される利用範囲。値だけ一致しても不要な秘匿Readや失敗の差は不適合 |
| **D：外部Host/Providerへ委譲** | 最新の価格・在庫・税/クーポン、Cart/Checkout/Payment、現在Grant、外部Flag/Analytics/CMSの権威ある処理 | Selected Providerとactual Call、現在Grant/Consent、外部Effect/Receipt/独立Read。委譲の成功をTEI生成実装の割合へ算入しない |
| **H0：Native実装のみ** | ブランド独自Router/DOM/CSS/状態管理、FrameworkのSSR/SPA/Hydration、手書きFrontend | 型付きContractを使わない場合も正規比較対象。**必須TEI Browser JS/DOM wrapper/Proxyは0**。存在しないTEI経路にG/P/Dの証拠を要求しない |

この節の**方式G/P/D**（コード生成／既存評価／外部委譲）と前節の**段階G/D**（生成物の確認／配布の確認）は、略号が同じでも別の分類である。またH0/H1/H2は、TEI導入と任意プラグイン利用を比較する**構成**であり、方式G/P/Dとは直交する。一つのRouteでHeadはG、Request時の限定表示判断はP、購入確定はD、ブランドの画面はNativeで構成できる。Pで実行した関数がDのProviderを呼ぶ場合には、純粋なPの成功とは別にDの実Call/Effectを確認する。どの方式でもBrowser/Server/Edge/Build-timeの配置はPluginの公開CapabilityとTarget条件から決め、実行先の不適合を暗黙Fallbackで埋めない。

**Bindingの最小検収票（新しいCore schemaではない）**：対象のQualified Source/Meaning・Source occurrence、適用するRoute/Section/Operation/Hook Slot、選択条件とUniverse、配置先とLifecycle phase、必要な多重度、G/P/D選択と実装Pin、利用側のRequired Data Context/Scope/時点、Actual Member/実Invoke、実Consumer、現在の開示・実行資格を**別欄**で記録する。Fragment/Markdown/Graphの見た目やPlugin名だけでBindingの同一性を決めない。Providerの選択と実呼出し、参照したPage集合と未探索の動的Route集合は一致を仮定しない。Requiredな横断適用でScopeが未観測なら全件成功を認定せず、任意の計測・広告が止まっただけで業務Operationを停止させない（#951/#1016/#2497/#3262/#3278/#3503/#4198）。

**実装を急ぐ範囲を限定する**：まず既存[positive Ruleの生成と評価方式](https://github.com/hat47x/tei-platform/pull/5069)を、同じ入力・独立Expectedに対するGとPの差の説明に使う。ただしpositive Ruleの局所結果はB2CのRoute/Hook、実Browserや公開Grantの資格ではない。続けて**公開してよい合成の一Route/一Head Slot**を選び、U/Sの実Source・公開FacetとGの実Builder Memberを同じ版で照合する（EP-0→EP-1）。実Targetの該当Slotがなければ `unbound` と報告し、架空のRouteや生成器を製品の標準機能として追加しない。Generatorのテスト成功から配信D/V/Rを認定しない。[Windowsの実TEI CLI→生成Workbench N2 #5059](https://github.com/hat47x/tei-platform/pull/5059)は子Processと成果物の限定実証であり、**B2C Target生成にもStudio Stage1→Stage2全体にも転用しない**。

**既存の独立Expectedへ渡す最短の反例**：①静的Head MemberがSelectorで選ばれたのに実Bundleへ入らない、②同じ公開RuleのG/Pで値が一致してもPだけ非公開情報を先読み、③Pの入力/演算子Pinが古いのに結果だけ同じ、④Gの旧Release/Edge Cacheが現在版と混在、⑤ConsentなしにD側Collectorへ送出、⑥価格をC0文言扱いで変更しDの再検証を省略、⑦H0にTEI JSを必須注入、⑧選択Aと実Provider Bを同一と扱う。新たなScenario正本を作らず、#3509のBC/AX/GQ/G49-EPと#1180/#2514へ対応付ける。値一致、Browser表示、Analytics成功、実注文Effect、CVR因果改善を一票に合算しない。

**次の引渡し**：EP-0/1はread-only/静的生成の最小縦断として#4198/#951/#1121/#2090、G/P意味比較は#5069/#988/#1121/#2514、Targetへの配信・旧版・Consentは#2600/#3271/#3503/#2516、Commerce Effectは#1174/#1129へ戻す。[型付き配線 #5075](https://github.com/hat47x/tei-platform/pull/5075)と[Plugin充足設計 #5076](https://github.com/hat47x/tei-platform/pull/5076)は**main統合済みの設計**であり、製品Connector実Callや開示・適用の受理ではない。[Plugin実現方式 #5095](https://github.com/hat47x/tei-platform/pull/5095)もmain統合済み。B1a-I（通常`tei`→実Provider→Function Context→独立Consumer）とStudio Stage1→Stage2の製品P0は維持。**本節は設計・実装順の更新であり、新Go/Builder/実Browser/Commerce/実験、Owner意味受理はNOT RUN / NOT ACCEPTED**。

<!-- g49-b2c-typed-placement-minimal-witness-20261115 -->
### G49 EP-0→EP-1：実際のB2C成果物へ至る型付き配置の最小契約（2026-11-15）

[Node配線の意味適合 #5075](https://github.com/hat47x/tei-platform/pull/5075)、[Plugin充足と開示 #5076](https://github.com/hat47x/tei-platform/pull/5076)、[実現方式 #5095](https://github.com/hat47x/tei-platform/pull/5095)を受け、G49の最小実験を**具体的な一つのBinding**へ絞る。候補は、合成・公開可能な商品案内ページの**Headメタ情報一か所**（題名、説明、canonical等）の任意Build時挿入である。これは実装題材の提案であって、現行TEIにNative Route/Head Slot/SEO Generatorが実装済みという主張ではない。既存Targetが当該Slotを公開しない場合、結線は `unbound/unsupported` として報告する。新しいDOM Wrapper、必須JS、Router、SEO Engine、Adapter Solverは作らない。

**一か所をつなぐ際に必要な情報**を、`SourceのSubject/occurrence/Revision` → `提供側の型・意味・公開Facet` → `利用側の必要Shape/多重度・locale・Scope/開示・生成時点` → `明示Adapter（必要な場合）` → `Route/Slotの選択結果と必要性` → `実現方式G/P/Dと実行先` → `実Builder入力・Artifact Member` の順に照合する。型名が一致しても、値の欠損、時点、対象顧客、言語、許容Audience、単位、Error/NULLの意味が合わなければ自動結線しない。逆に値を個々の基本型へ分解することを強制せず、適合する複合型をそのまま結線し、明示Adapterで必要な変換だけ行えるようにする。いずれも新しいCore Port型ではなく、#2497/#951/#1016/#4350の既存評価項目への投影である。

| 対照する一因子 | EP-0（選択・結線）の独立Expected | EP-1（生成・実収録）の独立Expected |
| --- | --- | --- |
| 公開Head一件と、未探索のCMS動的Route | 観測したRoute/Slotの適用義務は判定し、CMSの未知Routeを全サイト適用済みとしない | **実際に選択した一Memberだけ**を生成成果物で照合。知らないRoute用のMemberを捏造しない |
| 必須SEO項目と任意Analyticsを別扱い | 必須項目のBinding欠落は未充足。任意Analytics不採用は業務Operationの失敗ではない | 必須Member欠落は不適合。Analyticsを含めないH0も正規構成として保持 |
| 同じSlotへの二つの適用・順序依存 | 衝突・重複・優先順位が未宣言なら勝手に一つを選ばない。Edgeの出現IDは区別 | 同じMetadata/Scriptの二重収録を単純に「成功2件」と数えない |
| 公開情報の文言変更／価格・同意の変更 | 文字列編集であってもRule/Price/Consent依存があればC0に限定しない | Source/Builderの版と成果物の差を確認。旧Memberや旧配信Responseの現在性を推定しない |
| 公開SEO情報と、非公開Customer/Order入力 | 公開Headへの秘匿依存を、型が合うだけで許容しない。未取得・非開示は空文字として埋めない | 原Source byteや秘密値の無断同梱を拒否。Member Hashが一致しても開示適格性を保証しない |
| 同じMeaningをG/P/Dで実現 | Head静的情報はG候補、現行価格・Cart/Payment・現在Grantは権威あるDに残し、Pは実装済み型付き評価のみ。配置ごとに方式を選ぶ | GならBuilder/Member、Pなら評価時の実Input/Read、Dなら実Provider Call/Receiptを**別の票**とし、不要なArtifact生成を要求しない |

**最小実行順**：(1) 既存Workspaceから一つの対象とSource occurrenceを読み、Route/Slotの実在性を確かめる。(2) 必要Shapeと公開範囲を宣言し、Selectorのmatched/excluded/undeterminedを読み取る。(3) 実Targetがある場合に限り、選択したBuilderの**実Consumed Input**とArtifact Memberを同一World/Generator/Toolchain版で照合する。(4) Memberの削除・重複・未宣言Adapter・非公開入力・旧Sourceという一因子の負例を置く。(5) 配信D、可視化V、外部受領Rは後続の別資格にする。実Target/Slotが存在しない場合には(3)以降を実行済みと偽らず、既存#1121/#2090へTarget拡張要求を返す。

**独立Expectedと採否**：上記は[#3509](https://github.com/hat47x/tei-platform/issues/3509)のG49-EP、[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)に統合する**受入項目**であり、第二Scenario正本ではない。観測した「必須の配置義務が満たされた範囲」と、公開に必要な実Release/Grant/Consentを分離する。対照対象のH0 Native-onlyはTEI JS・Renderer・Contract採用ゼロでも適格とし、契約を使うH1だけを追加生成・運用費用で評価する。既存の正値Rule `validationeval` 対 `tei self-build` の実Go回帰（main [#5095](https://github.com/hat47x/tei-platform/pull/5095)が引用する基線）はG/P比較の実装証拠であって、B2CのHead/実配信/Browserの試験ではない。**本節固有のEP-0/1、実B2C Builder/Browser/Commerceの新試験はNOT RUN / NOT ACCEPTED**。Studio全体セルフビルド#2831/#4583と通常製品実Read#2586は並行P0のままにする。


**SEO Headの情報を一括して扱わない**：初回のEP-0/1は公開用の静的な商品説明（例：`meta description`）**一Member**に限定する。商品名や`canonical`はURL・言語・Variantと紐づくため別の受入に分ける。価格・在庫・会員価格・クーポン・税額などは更新時点と権威をもつCommerce Providerのデータであり、静的ビルド時の値を現在の確定値として出力しない。[Google Search CentralのMerchant Listing](https://developers.google.com/search/docs/appearance/structured-data/merchant-listing)は商品情報の初期HTMLへの配置を推奨しているが、それはBuild時に古い価格を固定してよい根拠ではない。公開する必要がある場合は、対象の配信側で現在の公開可能なSnapshot/更新方針を検証し、UI、初期HTML、構造化データ、Checkoutでの価格確定の異なる時点と責務を区別する。これは既存Target/Providerへの制約であり、B2C専用SEOエンジンの追加要件ではない。

| Head情報の区分 | 初回の実現方式と取得・失効の条件 | 否定条件 |
| --- | --- | --- |
| 公開静的説明 `meta description` | G候補。Source・公開Facet・locale・Builderの実Consumed Input・Memberを照合 | 必須Slot不在、NULL/未取得、非公開Source、Builder未収録を成功としない |
| `title` / `canonical` / `hreflang` | 既存Route所有者のURL/言語/Variantと整合させる。Slot・Route Universeを別に確認 | 未探索CMS RouteやVariantに同じcanonicalを推定適用しない |
| 価格・在庫等のProduct/Offer構造化データ | D側の公開可能な現在Snapshotと配信時の有効期間に従う。SEOの初期HTMLと購入時のServer確定を独立観測 | Builder時の古い価格、会員限定・未開示の価格、UIの楽観表示を業務確定として公開しない |
| 実験用・計測用メタ情報 | H2の任意Extension。Flag Evaluation/Assignment/Exposure/Effectは別証拠 | Consent拒否やH0 Native-onlyで必須Collector/Browser JSを挿入しない |

**止める条件と進める条件**：初回は既存Route/Slotの機械的探索を行い、無ければ `unbound/unsupported` を固定票として#1121/#2090に返す。公開静的説明の一Memberが実Targetに存在し、SourceとWorld/Generator/Toolchainが束縛され、実Builderから読み戻せた場合だけEP-1の限定PASSを認める。外部公開、Crawler受理、現在の商品価格、Commerce、CVRは引き続き未検証とする。この設計差分は#3509の正本、#1180/#2514の独立Expectedに引き渡す。Google/OpenFeatureの仕様記載は外部の比較資料であって、TEI実装の動作証拠ではない。


<!-- g49-b2c-crosschat-portability-and-evidence-20261116 -->
### G49：B2Cの表現・接続・実現・公開を分離する横断受入（2026-11-16）

**設計の収束点**：B2Cで必要なものは第二のWeb HostやB2C専用DSLではなく、標準データ構造・Role付きGraph、型付きOperation、Pluginの能力宣言、Target配置と実Consumerに至る証拠の接合である。Node View、Journey、SEO、Experimentは**既存モデルの用途別Projection**であり、画面上の配線だけで実Providerの選択・呼出し・認可が成立するわけではない。#4198/#4350/#951/#5075/#5076のモデルと、#5095/#1121のG（生成）・P（既存評価）・D（外部委譲）を再利用する。新しいB2C Runtime・第二Resolver・独立Graph Compiler・必須Browser SDKを追加しない。

**一つの意味を異なる入口へ渡す**：共通OperationのRequest/Result/Error/Effect契約を、(a)通常製品`tei`のCLI、(b)Wailsに依存しないGo Operation、(c)案件側Web/HTTP Adapterから利用できる構成を目指す。Wails Serverは(c)のHost Adapter候補であってOperationの正本ではなく、Web側がCLIプロセスをshell実行することを標準方式にしない。B2CのH0 Native-onlyは共通Operationも採用しない対照構成として残し、H1では型付きContractと任意Build-time生成、H2では実験/計測Adapterを追加できる。**同じOperationの意味**と**各入口に許される開示・現在Grant**を分けるため、内部CLI出力をそのまま公開HTTPレスポンスへ転送しない。API PluginのCLI直結/Wails公開は別Ownerの検討であり、旧PR [#5096](https://github.com/hat47x/tei-platform/pull/5096)と三入口試験の後継[#5137](https://github.com/hat47x/tei-platform/pull/5137)はClosed/Unmergedである。ただし対象の限定三入口Go試験は現mainの別更新に収録されており、Web公開の検証済み実装とは扱わない。

**Bindingは粒度と用途の両方で適合させる**：複合型のPort接続、個々のField接続、明示Adapterを同じFlowの選択肢とする。Source/Port/EdgeのIdentity、Direction、Multiplicity、Unit/Precision、Time、locale、NULL/未取得/非開示、Actor/Disclosure、可逆性を保持し、画面上の見た目や型名の一致のみで同値としない。B2CのProduct/OfferやCart/Orderは意味のある業務データとし、`assignment`・`exposure`・`analytics event`は別Roleの観測データにとどめる。REAの業務Eventを計測イベントに置き換えず、Node Viewの表示位置をSource編集の対象確定に使わない（#3503/#2497/#1174/#1124）。

| 実証順（既存のOwner） | 最小の正例と失敗例 | 成立したと認める範囲 |
| --- | --- | --- |
| **EP-0 / #4198・#951・#4350** | 合成商品ページ一件の公開`meta description` Source→実Route/Slotを型と開示範囲込みで選択。Slot不在、未探索CMS Route、複合型の明示変換不足、重複Edgeを対照 | 実際に探索できたSource UniverseとSelector結果だけ。未取得を全対象適用済みとしない |
| **EP-1 / #1121・#2090・#2600** | 同一World/Source/Generator/Toolchainで選択した一Memberを実BuilderのConsumed Inputと生成Artifact/BOMからReadback。Member欠落、旧Revision、非公開入力混入を注入 | 一Memberの実生成・収録まで。外部配信・Crawler・Browserの受領は別資格 |
| **B1a-I/P / #2586・#1251・#5096** | 通常`tei`の同一Typed Operationを独立Consumerが受領。CLI/HTTP/Host各入口で正値・未公開Field・現在Grant失効・欠損/NULLを比較 | 実Consumer・開示資格を入口ごとに検証。APIの見た目、内蔵InspectやReferenceだけで非Builtin Plugin/Commerceが成立したとしない |
| **EP-2 / #3271・#3503** | Native SSR/SPA/旧Clientの実Responseを照合。静的説明文、Route/canonical、配信時の価格/在庫Snapshotを別時点で扱う | 表示/配信の観測に限定。価格/在庫の最終確定と混同しない |
| **EP-3〜4 / #2516・#1174・#1180・#2018** | Flag割付だけで露出無し、Consent拒否、注文Commit後応答喪失、同じ変更のH0/H1/H2比較 | 未同意送信禁止、unknown Effectのlookup-first、工数/性能/回復差の実測。因果的CVR改善は独立の実験が必要 |

**公開情報の有効時点を同一視しない**：公開用説明文のBuild時Snapshot、Route/URLとVariant、Product/Offerの配信時Snapshot、Checkoutの現在価格・在庫、本人注文履歴のHost開示を別の判断とする。[Google Search Central](https://developers.google.com/search/docs/appearance/structured-data/merchant-listing)がProduct構造化データの初期HTML掲載を推奨するのは、古い価格の静的固定を認めることではない。会員価格、通貨、Variant、販促期間を変えた場合は表示HTML・構造化データ・現在Commerceの差を独立確認する。表面上の文言修正でも実効の価格・同意・公開範囲が変われば軽い変更区分に格下げしない。FlagのEvaluation ContextやHookは[OpenFeature](https://openfeature.dev/specification/sections/evaluation-context/)のProvider Adapter候補であり、AssignmentとBrowser Exposureを同一視しない。

**初回の停止線**：EP-0で既存TargetのRoute/Head Slotが未接続なら`unbound/unsupported`を記録し、#1121/#2090へ要求を返す。実Slotが見つかった場合だけEP-1の実Builder一Memberを試す。途中で該当Targetを作り足して「当初から利用可能」と扱わない。旧#5096のCLI/HTTP設計や#5119系のHost試験をB2C用の新しいHard Gateにしない。対象限定Go試験の実在と、B2C公開Host/HTTP・非Builtin Providerの証拠は別である。独立Expectedは#3509の既存BC/G49-EPを#1180/#2514へ返し、新しいScenario正本を立てない。全体P0はStudio Stage1→Stage2（#2831/#4583）、並行P0は通常製品`tei`の実Provider Read→独立二Consumer（#2586/#1251）で不変。**この節は設計・実装順の追記のみで、B2Cの新Go/Builder/Browser/Commerce/Consentの実験とOwner受理はNOT RUN / NOT ACCEPTED**。


<!-- g49-b2c-ep0-real-target-witness-20261116 -->
### G49 EP-0：既存Web Targetの能力を先に確認し、実Sourceと一つのHead出力を結ぶ（2026-11-16）

**今回の実装引渡し**：B2Cの初回は新しいSEO機構を作るのではなく、公開できる合成商品案内の`meta description`一項目が、**既存のどのTarget・Route・Slot・Builder契約に置けるか**を調べる。Sourceの意味とSource occurrence、要求される型・locale・公開範囲、配置先、実Builderの消費入力、生成Memberを一つの試行として対応付ける。見た目が同じ、型名が同じ、生成文字列が同じだけでは接続を認定しない。

**実コードで確認した足場とその限界**：`tools/reference-first-web-target/README.md`は既存実装を**診断用Web Reference**と明示している。`combined_scenario_templates.go`と`custom_ui.go`にはGo HTML templateと静的`<head>`があり、同じCommandをHTML/JSON/Custom UIへ投影できる。ただし、これらのファイルに**汎用の公開Head Slotを宣言した証拠は見当たらない**。`internal/artifact/manifest.go`には既存Artifact集合のManifest、`internal/buildintent/resolve.go`にはSource/Builder解決の契約があるが、この二つの存在だけで商品ページのHeadへ実挿入できるわけではない。これは確認したファイルの範囲内の所見であり、Repository全域にHead機構が存在しないとの断定ではない。

| 受入の順番 | 実際に読むもの・固定する条件 | 成立・停止の判断 |
| --- | --- | --- |
| **EP-0a：Capability棚卸し**（#1121/#2090） | 既存Target Catalog、公開されるRoute/Head Slot/Builder ContractとProvider/Generatorの版。調査対象ファイル・探索範囲も記録 | 実在Slotなら候補を固定。見つからなければ調査範囲付き`unbound/unsupported`。未探索を「不存在」や「全体適合」にしない |
| **EP-0b：型付きBinding**（#4350/#951） | 実WorkspaceのSource Subject/occurrence/Revision、公開Facet、単一のlocale、必要Shape/多重度、`present/null/not-fetched`、Audience/Disclosure、Adapterの有無 | 必須入力の欠落・曖昧な公開範囲・未宣言変換は拒否。非公開Customer/Orderを商品Headへ暗黙転送しない |
| **EP-1：Member実収録**（#1121/#2600） | 実際に選んだBuilderのConsumed Input、Source/World/Generator/Toolchain Pin、生成した一Memberと既存Manifest/BOMのReadback | 同一値でも別Read ID、旧Source/Plan、生成元と成果物の版不一致は不適合。Builderを呼んでいなければ`NOT RUN` |
| **EP-2以降：配信・利用**（#3271/#3503/#1174） | Response/Cache/Browserの実バイト、Experimentの実露出とConsent、Commerceの現在Price/Inventory/Receipt | EP-1成功から配布・検索エンジン受領・業務確定・CVR改善を認定しない |

**G/Pの同値性を強化する**：main統合[#5118](https://github.com/hat47x/tei-platform/pull/5118)は、Ruleの直接評価Pと生成Go Gで出力値とRead回数が同じでも、**Read IDの違いを検出する**限定テストを持つ。main統合[#5129](https://github.com/hat47x/tei-platform/pull/5129)はBuildPlan固定後の元Markdown差替えを旧Planで拒否する。main統合[#5142](https://github.com/hat47x/tei-platform/pull/5142)はRule判定でNULL・未取得・部分取得を区別する。これらをEP-0/1の独立Expectedに接続するが、Ruleの局所Go PASSをB2C Headの実Builder PASSとして流用しない。Function Contextの列由来／粒度の拡張[#5144](https://github.com/hat47x/tei-platform/pull/5144)は確認時点でClosed/Unmergedの候補であり、B2Cの現在適格性を先取りしない（#2586）。

**Head Slot未接続でもH0の価値を損なわない**：初回の既存TargetでSlotが発見できなければ、EP-0の結果を`unbound/unsupported`として固定し、#1121/#2090へ最小の拡張要求を返す。その後に案件所有のNative Headへ**任意のBuild-time成果物**を渡すH1方式を試す場合は、別の試行・別の資格として扱う。当初の製品能力の発見結果を後から書き換えず、必須Browser JS/DOM wrapper/通信Proxyは追加しない。H0 Native-onlyは正規の比較対象として残し、TEIを全Routeへ適用するよう強制しない。

**横断計画との整合**：main統合[#5128](https://github.com/hat47x/tei-platform/pull/5128)のWEB-P1〜P3はWeb公開方式とConsumer受入を所有し、main統合[#5130](https://github.com/hat47x/tei-platform/pull/5130)は型付きMappingと実Readを所有する。B2Cはこれらの機構の一Consumerとして検収する。API Pluginの旧[#5096](https://github.com/hat47x/tei-platform/pull/5096)と三入口試験の後継[#5137](https://github.com/hat47x/tei-platform/pull/5137)はClosed/Unmergedであり、正式な非Builtin Provider呼出しやWeb公開の合格には算入しない。独立Expectedは#3509から#1180/#2514へ引き渡し、第二Scenario正本を作らない。全体P0はStudio Stage1→Stage2（#2831/#4583）と通常製品`tei`実Provider Read→独立二Consumer（#2586/#1251）で不変。


**新しい共通機構をそのままHeadの適格性にしない**：main統合[#5166](https://github.com/hat47x/tei-platform/pull/5166)では、暦日の`not-after` Ruleは既存評価Pで扱える一方、生成Gでは`unsupported generated kind`として止まる。このためEP-0bでは、**対象のRule/Operatorごとに選択したG/P/D方式の能力、失敗分類、実Targetでの実行位置**を判定する。Pの存在からGへの暗黙Fallbackを認めない。mainの[Web-P1a設計 #5157](https://github.com/hat47x/tei-platform/pull/5157)にあるread-only ViewModelも、Head向けの生成器や外部Releaseを代替しない。

**公開FieldはWhole Recordの見た目から決めない**：[PluginのField Projection試験候補 #5156](https://github.com/hat47x/tei-platform/pull/5156)は、Record全体を扱うと`internalNote`など追加列を含む一方、明示二Field投影では含めないことを既存純粋Transformで対照する。[#5156](https://github.com/hat47x/tei-platform/pull/5156)はmainへ統合済みだが、これは純粋Transformの出力整形試験であり、TEIの公開Host適格性を実証したものではない。B2CではProduct全体を`meta description`へ暗黙渡しせず、必要な公開Fieldを最小に選ぶ。NULL・未取得・部分取得とRead Footprint、Audience/Disclosure、生成Memberに残った原Source/埋込JSONも検証する。匿名Page/本人注文/運用者画面の各Audienceへ同じ結果を再公開しない。

**実Targetの入口を一段ずつ確認する**：現行`internal/buildintent/resolve.go`の`TargetCatalog.Check(target, profile)`はTarget/Profileの存在確認であって、Route/Head Slot/Builder出力Memberの存在証明ではない。Targetの存在、提供されたSlot、選択したBuilderと実消費、Member/BOMのReadbackを段階別の証拠として記録する。公開用のNative Headを案件側で任意に利用するH1と、TEIが標準Targetとして提供するSlotとを同一能力と数えない。

**現時点の資格**：この節は既存ソースの限定的な棚卸しと実装順の更新である。新規のB2C Head/Builder/Browser/Commerce/Consent/実験のGo試験、外部公開、Ownerによる業務意味の受理は**NOT RUN / NOT ACCEPTED**。

<!-- g49-b2c-ep0-read-projection-realization-20261117 -->
### G49 EP-0b→EP-1：必要な情報を読み、公開用の一Memberへ渡すまでを分けて確かめる（2026-11-17）

**次の一往復**：公開可能な合成商品案内の`meta description`一つを使い、Source選択→値と取得状態の確認→公開Fieldだけの投影→実現方式の選択→Target／Builderの実消費→一Member読戻しを、一つの問いに対する別々の証拠として接続する。Record全体の転送や単なるHTML文字列の存在を、公開適格性・配布成功と読み替えない。既存のG49 EP-0a（Target／Route／Head Slotの実在調査）に合格していない場合、EP-1は実行せず`unbound/unsupported`を記録する。

| 確かめる境界 | 現行mainで利用できる限定基線 | B2Cで追加すべき独立Expected・停止条件 |
| --- | --- | --- |
| **SourceとRuleの同一性** | [#5179](https://github.com/hat47x/tei-platform/pull/5179)の同一`Workspace.Load`→Source Index→Inspector→`validationeval.Decide`。Read対象ID、Source位置、NULL／未取得と判断理由を同じ試行で記録 | 公開説明の値が一致しても、別Attributeを読んだ実装は不適合。Source版が変われば元の選択を現在資格へ自動継承しない。これは実Provider Readではない |
| **値・範囲の取得** | [#5149](https://github.com/hat47x/tei-platform/pull/5149)のContract Query行に対する`validationread`。`present`／`null`／`not-fetched`とRelationの`complete`／`partial`を区別 | 空文字、NULL、未取得、対象外、非開示を同じ値にしない。全件取得という申告だけで公開Audienceの全データを読んだと認定しない。未取得でも結論が変わらない場合はRuleごとに判定する |
| **公開Fieldの絞込み** | [#5156](https://github.com/hat47x/tei-platform/pull/5156)の既存純粋Transform。Whole Recordには追加`internalNote`が残るが、明示二Field投影では残らない | 商品説明に必要な一Fieldだけを選び、非公開Field・原文・埋込JSONの余分な同梱を拒否。投影結果の安全性と、Sourceの開示権限・実HTTP公開は別資格 |
| **実現方式と能力** | [#5166](https://github.com/hat47x/tei-platform/pull/5166)のRuleごとのP対応・G未対応の区別、[#5204](https://github.com/hat47x/tei-platform/pull/5204)のPlugin Capability述語の限定負例 | `Supports*`の宣言やPでの評価成功だけで、生成G・外部D・Head Slotへの配置を成功としない。未対応のRule／Targetは理由を付けて停止する。暗黙Fallbackで結果を作らない |
| **実成果物と利用者** | `internal/buildintent`のTarget/Profile確認、`internal/artifact`のManifest、[#5188](https://github.com/hat47x/tei-platform/pull/5188)のCLI／Studio同一Subject照合は互いに異なる限定基線 | 実Route／Slotの公開Contract、Builderが消費したSourceとPin、生成一Member、BOM／Manifest読戻し、配信Response・Browserの実受領を段階別に確認する。CLI／Studio一致からB2C Browser受領を推定しない |

**最小の負例**：同じ説明文を返す誤Attribute、必要Fieldが未取得、公開Field投影に秘匿Fieldを追加、Pでは扱えるがGでは未対応のRule、Targetだけ存在してHead Slotが無い、選択したSourceとは異なるBuilder入力、旧RevisionのMember、生成物はあるが配信Responseに無い――これらを一因子ずつ変え、[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)の独立Expectedへ渡す。新しい検収表の正本、公開権限台帳、SEO生成器は作らない。

**現在資格と優先順位**：[#5173](https://github.com/hat47x/tei-platform/pull/5173)の純粋Presenterはmainに存在するが、旧Workbenchへ未接続の実装であり、B2C Headの出力先ではない。[#5198](https://github.com/hat47x/tei-platform/pull/5198)のCLI読取Snapshot前提指紋は審査中であり、現在のB2C受入で利用可能な正式資格として前提化しない。今回の記載は**既存実装の検収順とOwnerの引渡し**である。新しいB2C実Target/Builder/HTTP/Browser/Commerce/Consentの試験、業務Owner受理は`NOT RUN / NOT ACCEPTED`。全体P0のStudio Stage1→Stage2（#2831/#4583）と通常`tei`実Provider Read→二Consumer（#2586/#1251）は維持する。


## 案件の一巡で追加した七つの作業

申請、現場保守、公開、外部連携、設備監視、予約・制御の模擬実行を[製品設計](../design/PRODUCT_COMPLETION_DESIGN.md#案件の一巡から標準構成の不足を補う)で具体化した。以下の作業は既存G項目の読取り・外部作用・出典追跡へ接続し、案件に必要な入出力と寿命を補う。

| 項目・既存項目との差分 | 最初の作業と独立した正負の受入 | 段階と担当 |
| --- | --- | --- |
| G65 業務添付・大容量資産。G25の接続に、転送・関連付け・派生・利用終了を加える | 小さい合成資産を中断・再開し、確認した版へ関連付けて別Readで取得する。DBだけ成功、物体だけ成功、位置・内容の不一致、期限・権限失効、派生の途中失敗を試す | P1。転送・保管・変換の選択を既存構成へ結ぶ。[#4426](https://github.com/hat47x/tei-platform/issues/4426) |
| G66 アプリケーション内の全文・複合検索。G25の取得に、索引の追随と探索操作を加える | 同じ申請集合へ構造・全文条件とページ継続を適用する。更新・削除・索引遅れ・同順位・非開示の件数/候補/抜粋・失効した継続を対照にする | P1。既存Query/Contextの最小能力、言語のFixture、必要な索引の順で検証。[#4427](https://github.com/hat47x/tei-platform/issues/4427)、[#2622](https://github.com/hat47x/tei-platform/issues/2622) |
| G67 業務通知。G18/G19の送信に、宛先・本文版・期限と結果を加える | 同じ確定申請から合成送信先へ通知し、宛先ごとの結果を読む。確定前、重複、宛先変更、版混在、部分失敗、応答断、期限切れを試す。受付・配達を人の承認にしない | P1。既存Scenarioと隔離Providerを先に使い、実配信は別試験。[#4428](https://github.com/hat47x/tei-platform/issues/4428)、[#1130](https://github.com/hat47x/tei-platform/issues/1130) |
| G68 同期API・イベントの外部契約。G19の方式選択に、Schema・向き・版互換を加える | 一要求・一応答または一イベントをNative原本から既存Operationへ対応付ける。未知拡張、NULL/欠落、送受の逆転、旧Client、新Server、業務不成立と技術エラーを独立Expectedで照合する | P0でread-onlyの契約比較、P1/P2で必要な実接続。型・Functionは#4350、表層は#4359の責務。[#2542](https://github.com/hat47x/tei-platform/issues/2542)、[#3274](https://github.com/hat47x/tei-platform/issues/3274) |
| G69 継続イベントの時間・流量・再接続。G19の連携能力に、続けて受ける間の条件を加える | 固定イベント列で窓、遅着、上限、再開位置を比較する。Snapshot/差分間の欠落、重複、保持期限超過、確定後の訂正、購読失効を試す。過負荷の間引きを取引や実機指令へ流用しない | 必要な案件のP2。有限列の検査は先行可。Broker/Targetの保証範囲を明示する。[#2542](https://github.com/hat47x/tei-platform/issues/2542)、[#1130](https://github.com/hat47x/tei-platform/issues/1130)、[#3790](https://github.com/hat47x/tei-platform/issues/3790) |
| G70 設計に戻るデバッグと模擬実行。G06の出典移動に、観察・停止・再現を加える | 最初は同じ試行の入力・規則・分岐・結果をread-onlyでたどる。段階実行は対応Targetだけに追加する。時計・乱数・外部応答を固定した期限の対照で、再生時の外部作用0件を確認し、旧版・開示不足・対応外を明示する | P0で診断、P2で必要な段階実行・模擬時計。[#3789](https://github.com/hat47x/tei-platform/issues/3789)、[#1180](https://github.com/hat47x/tei-platform/issues/1180)、[#1131](https://github.com/hat47x/tei-platform/issues/1131)、[#988](https://github.com/hat47x/tei-platform/issues/988) |
| G71 利用者とSessionの一巡。G17の現在権限に、参加・回復・終了を加える | 初期案件で選んだ認証方式の登録/招待、再認証、組織切替、終了を通す。別IdPの同名主体、回復の誤結合、失効後の別タブ/端末、IdP接続断を試す。RP・IdP・進行中の操作の終了を個別に確認する | P1。方式別適合は[#3412](https://github.com/hat47x/tei-platform/issues/3412)、Sessionは[#1043](https://github.com/hat47x/tei-platform/issues/1043)、実作用の権限は[#1174](https://github.com/hat47x/tei-platform/issues/1174) |

P1では最初の申請に必要な基本添付・検索・通知・認証を選ぶ。動画の派生処理、専用検索エンジン、複数IdPの連携、無制限の継続配信までを一律の開始条件にしない。各担当は利用に必要な最小能力を先に宣言し、未対応と未実施を残す。

## 最初の申請を、部品の成功から案件の成立へ進める

公開合成データで組織Aの申請者と審査者、組織Bの対照利用者、添付一件、検索語、通知先を固定する。構成は一つの認証方式、DB内検索、小さいファイル、隔離した通知先から始める。独立Expectedには対象ID、確定した値と版、許可される操作、隠す対象、確認する外部結果を先に記す。

| 一巡の区間 | 同じ対象と版で確かめること | 必須の反例 |
| --- | --- | --- |
| 参加・下書き・添付 | 本人と組織の選択、未確定の下書き、内容を検査した資産の関連付け | 組織Bの同名主体、中断、DBだけ成功、転送だけ成功 |
| 検索・提出 | 本文と条件による同じ申請の特定、提出時の現在権限、確定した版 | 非開示の候補・件数、索引遅れ、基準版の競合 |
| 通知・審査 | 確定後の正しい宛先、同じ申請の独立再読取り、審査操作 | 失効したSession、旧宛先、二重通知、一部配信不明、旧版の承認 |
| 帳票・取得・訂正 | 同じ確定値からの帳票、許可付き取得、旧発行物と訂正版の別ID | マスターやテンプレート改版、取得時の失効、旧発行物の上書き |
| 更新・引継ぎ | 構成と版を固定した再実行、案件差分の保持、復旧手順の実行 | Providerの非互換、再生成による独自修正の欠落、復旧後の二重作用 |

この一巡では最初にHeadlessで業務操作と結果を確認し、同じScenarioをWeb等のTargetへ接続する。各担当の単体成功を合算して一巡の成功としない。同じ条件・同じ試行で必要な区間が通った範囲を記録し、画面操作、視覚品質、実配信・印刷、利用者の受入は該当する実環境で確認する。構造契約や合成Providerの検査はP0の実Readと並行できるが、製品の案件成立には実Readと利用側確認を省かない。

## 依存に沿って進める

| 段階 | 優先する利用と成果 | 着手に必要なもの |
| --- | --- | --- |
| P0 | 一つのSourceと改訂から、読める設計、通常の編集・診断、選択した実装、実Read、利用側での確認へつなぐ。独立Expectedと用途限定の文脈を用意する | 既存の管理Sourceと意味の再構築、実行・検証の契約を使う。提供実装の実呼出しと、Functionの実Readはそれぞれの担当で並行して進める |
| P1 | 標準の初回構成で一件を完了し、帳票、基本の複合表現、別Target、導入・更新・復旧まで検収する。性能と費用の基準を得る | 各操作に必要なP0の契約と結果。ヘッドレスで配置・編集差分を検証し、その操作をGUIへつなぐ |
| P2 | 公開サイト、非同期連携、画像からの帳票化、科学・時間媒体、複数Plugin生成を対照に共通化を見直す | 対象分野に必要な標準構造、変換、実行先を固定する。全部のP1が終わることを一律の条件にしない |
| P3 | VR、デジタルツイン、必要な構成の継続運用・段階更新・災害復旧を実環境で確認する | 対象の識別、時間と座標、入力と編集、権限、精度、資源上限に必要な検証。姿勢・観測の鮮度、継続中の仕事と復元後の状態を各実行先で確認する |

段階名は実装順の整理である。個々の作業は、その入力と契約がそろえば先に試せる。例えば帳票の確定データと既存エンジン比較は、複合表現やWasmの完成を待たずに進められる。複合表現の軸・選択・編集の評価もXR機器なしで合成データから始められる。GUIは対応する操作のヘッドレス検証の後に接続し、全分野を一つの依存鎖にしない。

## 最初に通す五つの利用

| 利用 | 同じ試行で確認するもの | 最小の反例と次の判断 |
| --- | --- | --- |
| 一つの受注Functionを読む | Source、Query、Alias、実Provider、Rowset、Context、利用側、独立Expected | 同名の別SQLや別集合、空・partialを検出する。読取りの成功を注文確定や発行の成功へ広げない |
| 一つの設計変更を引き受ける | 未保存の内容、診断、参照、差分、実際に使った定義と再試験 | 外部改訂、旧応答、同名異ID、途中保存を試す。利用者がSourceへ戻り、同じ条件で再確認できることを測る |
| 確定値を帳票へ出す | 同じ確定値からPDFとExcelを出し、保存済み発行物と訂正版を取り出す | 価格・コード表の改訂、多数明細、長文、部分取得を試す。値、版面、実印刷と読取り、配布結果をそれぞれ確認する |
| 表現から同じ対象を編集する | ヘッドレスの配置・選択・差分を、帳票と科学の小入力で照合する | 25%とmmの混在、投影で複数になる候補、旧版・権限不足を試す。その後にWebの保存・再読込み・PDFと別入力手段へつなぐ |
| 案件を標準構成から引き継ぐ | 受注・申請・公開等の必須条件、構成、実接続、更新と復旧を記録する | 未成立や対応範囲外も含めて集計する。既存部品で足りない箇所は短い依頼から拡張し、単体と組合せを検査する |

最初のFixtureは物流の由来とGISの座標変換という既存の分野横断計画も併用する。台帳、医療情報連携、設備、科学、映像、編集、教育・組織、申請、イベント、学習データは #3791・#2501 の事例として継続する。学習データでは同じ対象の学習・評価への混入、同名ファイルの改版、非公開行の混入を反例にする。分野の意味と受入判断を専門の担当へ戻し、共通形式に合わせるために意味を落とさない。

## 最新の横断検証を実Consumerの受入へ接続する（2026年11月14日）

局所的な試験が増えても、同じ要求を通常の製品入口から実行し、必要な情報を権限に応じた利用先へ届けたことは、別に確かめる必要がある。Queryの隔離PostgreSQL参照試験、取得範囲の限定観測、BuildのToolchain観測、外部Evidenceの読取り、Pluginの段階別Contribution、B2Cと組織の二時点照会を一つの成功として扱わない。

新しい検査Engineや独立した期待値の正本を追加するのではなく、各担当の試験へ共通の照合観点を渡す。対象Sourceと意味の版、実Provider・実Child、Contextの取得範囲、現在権限、最終Consumerの受領、独立Expectedを段階ごとに確認する。製品のP0は、**StudioのStage1→Stage2実Windowsセルフビルド**と、**通常CLI→実Read→独立Consumer**の二本を維持する。B2Cの本人確認、組織履歴、外部REA、Pluginの実使用は各Ownerの後続資格として進め、未確認の部分を完成扱いしない。

詳しい境界、10件の負例、Owner別の次の検収は[Sourceから実Consumerへの横断受入設計](../design/CONSUMER_QUALIFIED_CROSS_LANE_ACCEPTANCE_2026-11-14.md)に整理した。以下の「進行の記録」では、その観点を既存IssueのAttemptと結果へ結び付ける。

## プロセス・イベント・応答を共通の意味から説明する（設計候補）

Webの要求、CLIの起動、タイマー、Message、画面操作には、それぞれ異なるHost・起動方式がある。ここで標準化を検討するのは一つのイベントループではなく、**Trigger→型付きInvocation→Function/Rule→State/Effect→Outcome→Response／Consumer受領**という意味の対応である。長寿命Processの起動・停止と、一件の処理の成功・失敗も混同しない。

初期の受入は、受注受付の説明用Fixtureを使い、HTTP/CLIの二入口が同じ意味Operationへ至るかをHeadlessで照合する。期限の境界、現在Grant、DB Commit後の通知結果不明、重複・逆順Event、未実装のTimer Providerを負例にする。外部部品はContractとTODOを先に記述し、既存Driver ScenarioのMockと独立Expectedで基本設計からシミュレーションする。ただし、Mockの成功は実DBやBrokerの実行証拠にならない。

詳細は[Lifecycle・Trigger・Operationの共通意味設計](../design/PROCESS_LIFECYCLE_TRIGGER_OPERATION_SEMANTICS_2026-11.md)を参照する。Ownerは[共通Application API #1158](https://github.com/hat47x/tei-platform/issues/1158)、[Script Launch #4495](https://github.com/hat47x/tei-platform/issues/4495)等の既存Issueに分け、新Runtime・Dispatcher・Schedulerを前提にしない。**現行P0のStudio Stage1→Stage2と通常CLIの実Readには、新しい先行依存を追加しない。**

**2026-11-15実行図の最小Go回帰**：[実行モデル図解§63.1](../design/PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)を起点に、`internal/operations/inspect_capability_source_evidence_test.go`で`reference/workspace`内の実Capabilityを`InspectSubject`→Source Index→`TraceSubjectSources`で読み取り、原byte識別子とArtifact fingerprintを比較する。存在しないCapabilityはTraceの空集合とInspectorの正規化対象拒否を区別する。**Go局所テストの追加・合格だけでS-LOCの実Workbench表示、S-OPEN、正式`*.tei.md` Reader、実Provider呼出し、Windows Stage2合格に昇格しない。** 同設計§63.2では、`ReadWorkspaceSubject`を用いたCapabilityのSource改版（一つの末尾改行）とA→B→AのGo負例も追加し、Canonical同一性、管理対象Source版、Source Index/Artifact byte版、現在Grantを別々に評価する。 **同設計§63.3で扱うRule Markdownの製品入口**：内蔵`tei.rule-authoring/v0`が実選択された`internal/workspace/testdata/tei-md-rule`をGoの`workspace.Load`で読み、二件の`semantic.Validation`と同じLoadから得たSource ID byte spanを`InspectionFromLoad`／`BuildSourceIndexFromLoad`で照合する回帰を追加する。説明用`text`コード領域の規則は定義として取り込まない。 **同設計§63.4の次の実行境界**：実選択したRuleの型付きMeaningを既存Evaluatorへ渡し、合成`validationeval.Source`に対する実際の`Number`／`RelationKeys`呼出しを固定Expectedと突合する。続いて入力データとRule IDを固定し、Markdownの評価対象Attributeのみを変更して、現在のTyped MeaningとRead Footprint・評価結果が変わることを検査する。これは生成Go方式Cや実Provider接続の証拠ではなく、次の一因子対照に引き渡す基線とする。さらにmainで限定実装された`validationgen.GeneratePositive`（#4911）を使い、二つの`std.decimal`属性を持つ固定モデルと同一入力の下で、Ruleの参照Attributeだけを変更し、実Source選択→Go再生成→別Process実行の結果・実Read先が追随するかを新しいGo回帰で照合する。これはR1の局所生成試験であり、Builder実入力・Artifact／Plugin選択・通常CLI実Provider・独立ConsumerはR2〜R4として別検収する。数量0／NULL／未取得、重複キー／完全と明示した空集合／範囲不明を、業務不成立と評価エラーに分離する。**実行したのはEvaluatorであって、製品ProviderやDriverから実データを読んだわけではない**。Input取得範囲・Rule集合・時点・実Provider Callは#988/#1180/#2514/#4495で別受入とする。製品に接続済みなのはこの限定Rule Readerであり、Graph/Windowの正式Reader、外部Language Plugin、通常CLI実Provider/DB Effect、現在Grant/Windows Stage2を完了と扱わない。これは実Goの同一読取境界の検査であり、Studio Rendererが現在のSource/Bundleを受領した証拠や現在Grantの成立ではない。 これらは引き続き既存#1124/#1824/#2621/#4495/#2831/#4583の実Consumer検収とする。

**2026-11-15実行図の製品引渡し**：[実行モデル図解§57〜60](../design/PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)では、最初のread-only回答を「固定した一つのEntry／Functionについて、定義・選択・実現・観測を結合できる範囲まで示す」に絞る。#4800の実Plugin Inventory exact LockはDocument／ProviderのLoad・実Call・Disclosureを保証しない。#4805のREA Candidateは同一ID／申告Digestでも観測Factsが変わり得る。#4792のWindow S0-Pは正式S0-Aと別、#4806のInspector制限表示は#4812の生成／配布Asset・実Consumer検証と別である。**実装の最初の切り方**は、#4812のAsset版一致、#2621の一Graph S0-A、#4495の公開pure Entry→実Go Provider→通常CLI、#2831/#4583の実Stage2を既存Ownerに維持する。Mock/TEI内評価は#4808に従い明示的なシミュレーションとして扱う。新しい共通Tracerや一律Hard Gateは設けず、未観測のCall/Effect/受領をPASSと表示しない。

**SL-1の実Input／Source照合（2026年11月15日、[Script Launch §29.5〜29.6](../design/SCRIPT_LAUNCH_ENTRY_TEST_QUALIFICATION_2026-11.md)）**：mainの[組織as-of Query修正 #4847](https://github.com/hat47x/tei-platform/pull/4847)により、宣言した`valid_at/known_at`をSQL Placeholder／実Binder／実DB用試験と一致させる必要性が具体化した。これを公開pure Function一件の、受理済みInput→typed Request→選択済みProviderの実引数の対照へ移す。未宣言Alias／必須欠落／NULL・0・未取得の混同は実Call前に拒否し、結果値が一致するだけの入力不一致を通さない。

さらに[Capability InspectorのGo回帰 #4853](https://github.com/hat47x/tei-platform/pull/4853)では、実Canonical IDとSource Index／元byte位置の一致が検証された。この**読取り専用の出典証拠**をSL-1のPrepareへ利用する一方、Entryの公開・Meaning受理・Host現在Grant・Provider実Callは別に照合する。次の受入は#4495と#1158、独立Expectedは#1180/#2514が担当し、Reader S0-AとStage1→Stage2のP0を先行依存にしない。**本追補は計画上の接続であり、pure Entryの実Provider呼出しと通常CLIの新しいPASSは未確認。**


**SL-1のRule Markdown実Source・非Entry対照（2026年11月15日、[Script Launch §29.7](../design/SCRIPT_LAUNCH_ENTRY_TEST_QUALIFICATION_2026-11.md)）**：製品`Workspace.Load`には内蔵`tei.rule-authoring/v0`の厳密選択と、同一Load原文から`semantic.Validation`と元byte anchorへの読取経路が既にある。従前の「すべての`*.tei.md` Readerが未接続」は現行mainの実装範囲を正しく表さない。最初のHeadless対照は、実選択済みRuleの`semantic-validation`がSource Indexへ結び付く正例と、Rule IDが同名の公開`semantic-capability`／Function Entryを自動生成しない負例を同一Fixtureで確認する。**Rule読取成功をSL-1の実Go Provider・通常CLI起動成功に加算しない**。[#4900](https://github.com/hat47x/tei-platform/pull/4900)の旧Validation↔Markdownの製品型付き意味同値・二重宣言拒否と、[#4901](https://github.com/hat47x/tei-platform/pull/4901)の既存Evaluatorによる八つの合成入力・Read Footprint照合は、実Reader→既存Evaluatorの前進として区別して記録する。次の実装は合成Sourceの「Read要求に答えた」状態と、実Targetの「必要な属性・関係・時点・範囲を漏れなく取得した」状態を別資格として検収し、未取得を空集合やNULLに置き換えない。続く実装は#4495の受理済みpure Function・Host現在Grant・実Binder引数・selected/actual Provider・独立Consumerの別検収を行う。Graph Markdownや外部Language Plugin／Source Open／Studio Stage2は別OwnerのP0を維持する。

**SL-1の生成Rule Go実消費（2026年11月15日、[Script Launch §29.8](../design/SCRIPT_LAUNCH_ENTRY_TEST_QUALIFICATION_2026-11.md)）**：[生成Go実装 #4911](https://github.com/hat47x/tei-platform/pull/4911)では製品で選択した`semantic.Validation`から`validationgen.GeneratePositive`でGoの正値判断を生成し、別OSプロセスの`go run .`で正値／0／負値／NULL／欠損を検査している。既存EvaluatorでRule原文変更がRead先・結果へ伝わる[#4913](https://github.com/hat47x/tei-platform/pull/4913)とは別のR1証拠である。**両試験を足して「編集した原文から生成Goを再構築し、そのコードが製品Builder・公開Entry・実Providerで使われた」とは判定しない。** 最小の追加は、(1) 原文一因子編集→製品再Load→型解決→生成Goと独立Expectedの差分、(2) 生成Go byte／生成器版の実Builder入力とBundle受領、(3) 公開pure FunctionのHost／実Binder／選択済みProvider実Call、(4) 通常製品`tei` CLI別プロセス・独立Consumerの順で、#1121/#1251/#4495へ分けて実装する。R1のRule生成経路と並行P0のpure Entryは相互の先行条件にしない。Rule IDからFunction Entryを自動発行せず、Synthetic Source・Go Run・製品CLI／Provider Witnessを別欄に残す。

**SL-1のR1.5と参照Builder実消費の到達点（2026年11月15日、[Script Launch §29.9](../design/SCRIPT_LAUNCH_ENTRY_TEST_QUALIFICATION_2026-11.md)／[Plugin Rule §14.5](../design/PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md)）**：[#4932](https://github.com/hat47x/tei-platform/pull/4932)・[#4930](https://github.com/hat47x/tei-platform/pull/4930)で、選択Markdown Ruleの一因子改版→実再Load→型解決→生成Go更新→別プロセス・別バイナリのRead先／判断変更を検査するGoテストがmainへ入った。さらに、旧[#4934](https://github.com/hat47x/tei-platform/pull/4934)は未マージながら、同一Blobの`tools/reference-go-build-from-plan/validationgen_build_binding_test.go`が現行mainに存在する。同PRのHealthログでは参照Builderパッケージの試験が成功しており、生成Go／依存GoをBuildPlanのDigestで固定、古いPlanを拒否、`-isolate`実Build、Artifact Digest・Lock・実Binaryを照合している。これは**参照Builder局所R2の先行証拠**であり、正式製品BuilderがRule原Source・Language／Generator版・Owner意味受理を同じBuild Intentとして選択・消費した証拠ではない。次のR2は#4544／#2595の製品Build入口で、Source→型付きMeaning→生成器版→生成byte→Builder実読取byte→Artifactの束縛と負例を一件に絞る。R3は#4495の**別に受理済みpure Function**→Host現在Grant→実Provider→通常`tei` CLIを並行P0で続ける。Data Ruleと独立Functionの境界（#4937）や、Node／Flowのread-only投影と実行資格（#4924）を混同しない。Stage1→Stage2のWindows実受領も独立P0。


**SL-1の実CLI Inspect／非Entry対照（2026年11月15日、[Script Launch §29.10](../design/SCRIPT_LAUNCH_ENTRY_TEST_QUALIFICATION_2026-11.md)）**：新規`cmd/tei/cli_inspect_rule_markdown_process_test.go`で、実ビルドした通常`tei inspect`を別OSプロセスから実行する。選択済みMarkdown Ruleのread-only Canonical／Source byte Range／Artifact Fingerprint一致、同名`semantic-capability`と非`tei`文書Fence内の見せかけRuleの`SUBJECT_NOT_FOUND`を、固定Expectedと実exit codeで照合する。Go内部Inspectorの既存#4902を複製するのでなく、**CLI境界がKindと出典を保ったまま失敗を公開するか**を追加検収する。既存Action Surface実CLI WorkflowでこのGoテストだけをexact HEADに対して独立実行し、全体Healthの他パッケージ失敗と切り分けて記録する。これは公開Function Entryの実行、Host Grant、actual Go Provider Callや独立Consumerの受領ではない。次の実行側P0は#4495、Builder側R2-Pは#4544／#2595、Studio Stage1→Stage2は#2831／#4583。

**SL-1の通常self-buildとOperator実装選択の接合（2026年11月15日、[Script Launch §29.11](../design/SCRIPT_LAUNCH_ENTRY_TEST_QUALIFICATION_2026-11.md)）**：[PR #5009](https://github.com/hat47x/tei-platform/pull/5009)で、選択Rule→実生成Go→`buildintent.Resolve`→通常製品`tei self-build`→隔離Builder→実Binary判断という経路のGoテストがmainへ統合された。既存セルフビルド専用CIで`TestSelectedRuleGoThroughRealCLISelfBuild`を単独実行し、Linux/amd64、実Entrypoint Source ID、Plan／Artifact Bind、再現性と五つの固定Expectedを検収する。[PR #5007](https://github.com/hat47x/tei-platform/pull/5007)のOperator選択はMeaningではなくWorkspace Compositionであり、変更後の古いScenario Command再資格化・実装Lock・Product CLI全体の呼出しが残る。**Builderが実際に読んだ生成Goの資格と、元Rule／Generator／選択実装の現在版を同じBuild Intentで束縛すること**を次のR2-Pの受入単位にし、R3のOwner受理済みpure Function実Provider Invokeと区別する。Studio Stage1→Stage2のP0は維持する。

## 進行の記録と完了条件

各G項目には、対象と版、既存の足場、次の作業、独立した正例・反例、依存、担当Issue、得た結果または未実施の理由を残す。状態は定義済み、実装候補、局所試験、通常入口での実行、利用側確認、案件受入を用途に応じて記す。Issueをclosedにしただけで、別の組合せや実行先が成立したと扱わない。

中小規模案件の対応率は事前に定めた案件と必須条件の集合に対して測る。標準のみ、既存資産接続、新規拡張、未成立を分け、保留・実施不能の理由を示す。大規模案件の省力化は生成時間に加え、追加質問、手修正、レビュー、統合、更新と引継ぎを比較する。性能は正しい結果を保った入力・構成で測り、量、待ち時間、メモリ、費用と取消後の処理を残す。

計画への反映が完了した状態は全G項目の担当、設計への接続、次の受入、依存を確認できることとする。製品としての達成は各Issueと既存の受入経路で判定する。理想像が更新された場合は、既存の項目との関係を先に確認し、不足する作業と条件を同じ担当へ戻す。 [生産性 #2018](https://github.com/hat47x/tei-platform/issues/2018) · [案件対応範囲 #3796](https://github.com/hat47x/tei-platform/issues/3796)


<!-- tei-product-self-description-operator-selection-handoff-20261115 -->
### 自己記述から実装選択・実使用へ進む最小検収（2026年11月15日）

[自己記述設計§48〜49](../design/ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md)を、既存P0を妨げない二つの実装Packetとして引き渡す。

| 並行するPacket | 次の実装と合格範囲 | 既存Owner・停止条件 |
| --- | --- | --- |
| **SD-M1：形と診断** | 製品で選んだ quantity_positive のID／Attribute／Relation／解決型と原Sourceを既存Inspectorからread-onlyで対応付け、Required Shape候補と独立Expectedを照合する。次にGoの重複する検査一箇所を生成処理で本当に置換した場合だけM2とする | #2620／#4359／#1180／#2514。Descriptorを文書へ移しただけではM2ではない |
| **SD-O1：実装選択と実Call** | 同一Operator宣言・入力0のままmanifestの実装名を non-negative→non-zero と変更。Worldが同じでも実Call・結果が変わること、旧生成Scenarioコマンドの選択改版検出が不十分なことを一因子反例で固定する | #988／#1018／#2600とScenario Owner。現行の組込み実装名を外部Plugin Lockと同一視しない |

それぞれの観測は異なるSubjectに属するため、成功を単純加算して全体セルフビルドの合格にしない。後続は既存の**R2-P：生成Go byte→正式Builder入力→Artifact**、並行する**R3：受理済みpure Function→公開Entry→実Provider→独立Consumer**、さらに**Studio Stage1→Stage2のWindows実受領**へ渡す。Node View／Graph／文書／AI向け説明は既存Meaning・Source・版を読み取り専用で投影し、意味受理・実行権限・逆編集権限を自動付与しない。新Core・Registry・Runtime・横断Hard Gateは導入しない。

**状態**：現存のGo実装とPR #5007の限定試験を前提にした受入計画。新Descriptor検査／Go分岐置換、生成Scenarioコマンドの失効修正、外部Plugin、正式Builder、通常CLI actual Provider、Studio Stage2の新検証はNOT RUN。

<!-- tei-product-projection-requalification-20261115 -->
### 設計Projection・実装選択・生成物を同じ成功へ畳まない（2026年11月15日）

[横断受入計画§11〜14](../design/DERIVED_PROJECTIONS_RUNTIME_AND_MIGRATION_ACCEPTANCE_2026-11.md)を製品完成の評価へ接続する。mainにある**実Rule→Go→通常CLIの限定Build（#5009）**、**文書Operator→Workspace選択→Scenario実Call（#5007）**、**二Source→Go AST／元byte位置（#5020）**、**Windows Pin再読込試験のコード（#5025）**は、同じFunctionが全経路で動作した根拠として加算しない。

まずPQ-Aで原RuleのSource／Reader／Generatorと実Builder入力Go byte・Artifactを同一Build Attemptへ束縛し、PQ-Bで同じWorldでも`implementations:`切替後の旧Scenario選択・結果の無条件再利用を拒否する。両者の意味・実装・時点を独立に確認した後、正式Function一件の`入力→Rule→実Provider→独立Consumer`へ段階的に接続する。期待値は既存#1180/#2514を使用し、別のテスト正本を作らない。

次の最上位P0は**通常CLI→実Provider実Read**と**Stage1→Stage2実Windows WebView2**のままとする。Studio Pin試験コードの存在や単独Self-build CI成功をStage2成立としない。業務Snapshot、現在Grant、移行先DB、帳票の実取得はOwner/Host/Providerが持つ別資格を実証するまで未完了。新規Framework／常駐Host／Runtime／Migration Engineは前提にしない。

<!-- tei-product-self-described-conformance-first-witness-20261115 -->
### 自己記述M1から実生成・実Buildへ渡す最初の一義務（2026年11月15日）

[自己記述設計§50](../design/ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md)では、Readerや表の種類を増やすよりも、**手書きの意味処理を一箇所置換し、実Consumerが利用したことを証明する**順番を優先する。

| 対象 | 最小実装差分 | 成立させる資格と既存担当 |
| --- | --- | --- |
| **SD-M1／M2** | 選択したpositive RuleのID／Attribute／Relation／解決型をSource付きでread-only投影し、独立Expectedで不足・禁止・型違いを検査。採用できた一条件を生成処理で置換し、旧Goの重複検査を実利用経路から取り除く | M1の説明・検査とM2の実置換を別検収。#2620／#4359／#1180／#2514 |
| **R2-P出典閉包** | main #5009の通常tei self-build実Binaryと、#5020の原Source→生成Go ASTの局所証拠を、同一AttemptのReader／Generator／Build Intent／Builderが読んだ実Go byteへ接続する | Markdownを偽のgo-packageへ混ぜず、既存Build入口を使用。#4544／#2595／#1121 |
| **SD-O1選択鮮度** | OperatorのLawを入力0の独立Expectedで確かめ、manifestの選択変更を旧Scenario Commandの失効条件として実検査する | World同値と選択／実Call／Law適合を区別。#988／#1018／#2600 |
| **外側の製品受入** | 受理済みpure FunctionのR3公開Entry→実Provider→独立Consumerと、非Plugin Studio Stage1→Stage2 Windows実受領をそれぞれ実測する | R2-P／SD-O1の局所PASSでは代用しない。#4495／#1251／#2831／#4583 |

印付きData項目表はtei.authoring/v1で既存Data意味へ入る**別の読みやすい表現**として検収し、Runtime RecordやMeta契約の正式文法とみなさない。Operatorの実装選択を説明できても、対象Lawの適合・外部Pluginの実byte Lock・実行Grantは別途確認する。**変更した手書き意味分岐の数、固定した実装義務の分母、再生成・Review負担**を比較し、Descriptor件数や生成Go行数を実装置換率にしない。

**状態**：既存製品の限定成果を次の作業へ結んだ計画のみ。新M1／M2実コード、正式R2-Pの原文閉包、Scenarioコマンド失効修正、R3実Provider、Stage2 Windows新受領はこの更新で実行・完了していない。


<!-- tei-product-shape-independent-baseline-source-disclosure-20261115 -->
### 自己記述の実装移管に必要な独立Expectedを先に固定する（2026年11月15日）

[自己記述設計§51](../design/ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md)に従い、positive一規則の必須ID・Attribute・Relation禁止・解決型について、**固定の正常・負例**をfocused Goで追加した。Go package名は業務DSLの条件に含めず、Target Lowering固有の不正入力として別に検査する。これは現行手書きGeneratorの受入形を反証可能にするための基線であり、M1のDescriptor由来検査やM2の実装置換そのものではない。次はこの基線を保持したまま、TEI定義から検査を一条件生成し、そのGo手書き分岐を実使用経路から取り除く。

mainのRule生成Go CLIビルド回帰は、選択Markdown原文のコピーをGo embedで同梱し、完成Binaryが算出する原文Hashまで観測する段階へ進んだ。これを正式R2-Pの「元Source／Reader／Generator資格を同一Attemptに束縛した」実証に読み替えない。原文をBinaryに収録するかは**開示資格を持つ公開可能なFixture**に限定して検証し、製品・Plugin・Studio・AI配布への原byte同梱は既存DisclosureのOwner判断なしに一般化しない。

並行するScenario実装選択A→Bによる旧生成Command失効はPR #5054と既存#2600に委ね、Go修正を重複させない。生成Studioの通常／生成Windows WebView2両Job成功（#5042／#5052）は製品PoCとして採用するが、Stage1→Stage2の実再入（#2831／#4583）とR3のactual Provider（#4495／#1251）は独立P0のままとする。Go focused回帰のCI合否、手書き検査の実削減、原文配布の開示受理を別の検収票で確認する。


<!-- tei-org-c1-model-to-consumer-bridge-20261115 -->
### 組織C1を標準Data・Rule・Node表示へつなぐ一機能縦断（2026年11月15日）

組織モデリングの製品完成は、組織図や二時点Queryが個別に動くことではなく、**一つのAcceptedな所属関係を、記述から保存・読取・判断・表示まで、意味と出典を保って受け渡せること**で判定する。[組織C1補遺§40](../design/ORGANIZATION_C1_TEMPORAL_DECISION_CONFORMANCE_2026-11.md)のO-P1〜5、[段階計画§10.15](../design/ORGANIZATION_STAGED_MODELING_PLAN_2026-11.md)を既存の完了判定とし、新しい製品Gateや第二の期待値正本は作らない。

他レーンのmain成果は三つを再利用する。①[PR #5058](https://github.com/hat47x/tei-platform/pull/5058)の印付きMarkdown項目定義表→既存Data/InspectorとCLI結果の照合、②[PR #5055](https://github.com/hat47x/tei-platform/pull/5055)のREA端点／組織二時点／Node Flowを結ぶ際のMeaning受理境界、③[PR #5061](https://github.com/hat47x/tei-platform/pull/5061)のPlugin接続におけるShape／Law／Binding／Realization／Admission／Consumerの別資格である。これらの成功を組織C1の実Provider・実Rule・Studio E2Eへ足し合わせない。

| 受入単位 | 次の実装・独立Expected | 明示する未接続と担当 |
| --- | --- | --- |
| **ORG-W1 記述と実記録を分ける** | 異動申請TransferRequestの印付き**Data定義表**は既存ReaderでData／Attributeとしてinspectし、型・必須・Source原byte位置を従来Dataと照合する。Membershipの**実所属行**は正式Providerから取得し、定義表の1行を所属データとして取り込まない | #2621/#988のReader・Source、#2386の業務Meaning。Markdown定義が未対応のRelation・複合Key・履歴版・Propertyを推測して埋めない |
| **ORG-W2 二時点の保存と実Read** | Ownerが受理したOccurrence／Assertion revision／Person Linkを正式Persistenceへ反映。validAt・knownAtを宣言したQueryから、同一A2の旧新二版をProviderが実取得する。SQLバインドと非表示allocation_minの依存も固定 | #2386/#1126→#2622/#2586。隔離PGの試験用版と正式Sourceは別。保存時の二軸競合排他は[PR #5063](https://github.com/hat47x/tei-platform/pull/5063)の隔離PG run #43724543096で**一接続の正負例が明示PASS**。二接続の同時Writerは[PR #5099](https://github.com/hat47x/tei-platform/pull/5099)の未確定候補であり、正式Source／Migrationへの採用は別 |
| **ORG-W3 必要な取得の閉包とRule** | 同じvalidAt/knownAt・Scopeで、Membership、Person Relation、Ruleが使うRole/Responsibility、非出力Filterを「必要なRead集合」として明示。全部取得／部分取得／0件／競合／開示拒否を分け、人数・所属件数・FTE・承認候補の粒度を混同しない | #4490/#4501/#2510。BRMSのUnique候補は二軸の「同一所属一版」と別のLaw。Source Revision・Rule revision・Read Cohort・Current Grantを独立に保持 |
| **ORG-W4 二Consumerの投影と逆編集** | 同じAccepted World/Read Cohortの所属A2をCLIのTableとStudio/SHOのGraph／Treeに投影し、Occurrence・版・有効／認識時点・Source位置・Edgeの向き／多重性を照合。第二親と非表示の取得依存を失わない | #1124/#2497/#2516。Source PIN→Preview→再Readを経ないGraph端点ドラッグやAI後着でSource／承認者を更新しない。Studio実WebView2受領は別 |
| **ORG-W5 Plugin・Hostへの公開** | 別Consumer/Pluginで同じShapeが使えても、業務Lawの独立Expected、現在のImplementation/Provider Binding、生成・実Call、公開Slice、Host Guard/Effectをそれぞれ照合する | #951/#1251/#2499/#1174/#5061。所属＝Account/Tenant Grantではなく、Plugin配布＝実Composition／実Invokeではない |

**最小シナリオ**は合成org-synthetic-r7のP2・A2・A3をOwner採否待ちのReferenceとして使う。同じP2が二つのMembershipを持つ時点では「所属件数2／distinct Person1」という粒度の違いを保持し、A2の認識後の訂正で同じvalidAtに対する結果が変わることを観察する。**r7（known境界2027-07-02）と隔離PG候補（2027-07-03）は異なるFixture**であり、同じ正式Worldで実証したことにしない。別Source・別Reader・別Providerの結果は同じ時間ラベルや画面上のNode名が一致しても自動Joinしない。

**Sourceの採否・実装の段階**：まずORG-W1を既存CLI/Inspectorで反証し、ORG-W2は意味Owner判断とProviderの二版保存を待つ。W3は必要Readの全件性を少なくとも一つの負例で示し、W4はRead Cohortの一致が保証できた場合だけ二Consumerへ進め、W5は既存Host・Plugin実CallのOwnerに委ねる。未完了のLinkを説明用Graphで補わず、標準Data/Relation・Query・Rule・Representationの既存層を再利用する。通常CLI実Provider #2586とStudio Stage1→Stage2 #2831は引き続き並列P0であり、相互をHard Gateにしない。

**状態**：これは既存mainの限定成果と、組織C1固有の欠落を結ぶ受入計画である。正式Membership履歴保存、Person Link、製品Read Cohort／二Consumer、BRMSでの実判断、Plugin/Host・Studio E2E、意味Ownerの採用はこの追記だけで成立しない。


<!-- org-matrix-parent-cardinality-realization-20261115 -->
#### ORG-W4a：関係の多重性と、保存・読取で実現できる多重性を照合する

現行[組織Source](../../reference/org-staged-axis/semantic/organization-axes/model.tei)には、`OrgUnit.matrixParent` が **`many` のRelation**として宣言されている。一方、対応するKeyは単一項目`matrixParentId`から`OrgUnit.orgUnitId`への参照であり、現行の`org-staged-axis`にOrgUnit用の正式Persistenceや複数Edgeを実Providerで取得するQueryはない。**多重性を宣言できることと、同じOrgUnitから異なる二つの上位OrgUnitへの関係を保存・再読込できることは別**である。

| 確認する経路 | 独立Expectedと停止線 |
| --- | --- |
| **MP-1 Source／Meaning** | `supervisor`（one）と`matrixParent`（many）の向き・Relation ID・適用時点・業務意味を別に保持する。二つの親が存在する場合も、表示順で本務・指揮系統を決めない |
| **MP-2 保存／Provider** | 同じOrgUnit UからP1・P2の二本の`matrixParent` Relation occurrenceを、別IDとして保存・実Readできるかを正式Relation Storage／中間表／Providerが証明する。単一の`matrixParentId`スカラー、同じUの履歴版二行、`many`という構文宣言だけではこの正例を満たさない |
| **MP-3 標準Graph／Node** | P1・P2への両有向Edgeを別のEdge ID・元Source・Scopeで保持し、同名Node／同ラベルEdgeを潰さない。必要な辺がpartialなら「親は一つだけ」と判定しない |
| **MP-4 Tree／Studio／Rule** | 単一親Treeに投影するとき、省略した第二のEdgeと不可逆性を明示。配置上の主親は表示選択であり、BRMSの唯一承認者・現在Grantの根拠にはならない |

最初の実装は、**一つの正式Relation、二つのEdge occurrence、同じvalidAt/knownAtでの実Provider二件取得**を、Source／Persistence／Query／Graphで独立Expectedに照合すること。これをMembershipの旧新版（二行であって別Edgeではない）や、Personの兼務（別Membership occurrence）と混同しない。#2386/#1126が多重性とRelation保存方式の意味を受理し、#1124/#2497/#2622が実取得と表示上の保持を担当する。Graphの宣言だけから新しいJoin機構、Graph DB、組織専用Authorizationを導入しない。

**現況**：現行Sourceの宣言とKeyの形、OrgUnitの製品Persistence未接続を静的に照合した設計GAP。複数親の実Provider取得、編集往復、Studio／BRMS製品受入は**NOT RUN**。正式所属履歴の二Writer候補#5099とは、対象Relationも試験の合否も独立して扱う。

<!-- tei-product-self-described-validation-data-reader-20261115 -->
### TEI自身の検査規則をDataで記述する製品Reader実験（2026年11月15日）

[自己記述設計§52](../design/ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md)の小さな縦断を追加する。組込みtei.authoring/v1の**印付き項目定義表**を使い、検査規則の識別子・種類・対象属性・任意の関係という**定義情報の形**を既存semantic.Dataへ読み込む。実Workspace.Load／型付きData／既存Validator／元byteのSource Indexを同じFixtureで照合し、同名のsemantic-validationや公開Capabilityを自動生成しないことを負例にする。追加Goはinternal/workspace/tei_md_self_description_test.go。これは新Grammarやメタ専用Runtimeを要しない自己記述D1と通常Data Readerの実消費であり、positive Ruleに対するM1契約解釈ではない。

**特に禁止する誤解**：Data表のoptionalはforbiddenを意味しない。relationIdがrequired=noでも「positiveではRelationを指定できない」とは検査できない。最初のM1/M2は、既存のpositiveの固定独立Expectedに対して、未表現の義務を明示したうえで一条件の検査コードをTEIから実生成し、手書きGoの重複分岐を消すところへ進める。元MarkdownのGo embed（#5064以前の§51参照）も原文とGeneratorの意味適合、Disclosure、R3／Stage2を証明しない。CI合格は本テストのexact HEADで確認する。#2620/#988/#1018/#1121/#1180/#2514が担当し、通常CLI実ProviderとWindows Stage1→Stage2のP0を維持する。

<!-- tei-product-self-description-abstract-path-witness-20261115 -->
### 自己記述の実装義務を、実現方式をまたぐ抽象経路で検収する（2026年11月15日）

[自己記述設計§53](../design/ROLE_BOOTSTRAP_AND_SELF_DESCRIPTION_2026-11.md)では、テストをGoメソッド名へ紐付けず、**正規Subject／実装義務／前提／要求経路／不変条件／独立Expected／実Attempt**の組で対象を特定する。以下は独立Expected #1180／#2514への実装引継ぎであり、新しいTest DSL・Oracle・Trace Storeは設けない。

| 先に検証するもの | 実装Packetと合格の境界 | 既存Owner |
| --- | --- | --- |
| **AW-0：二方式の局所対照** | 既存quantity_positiveを直接Evaluatorと生成Go Binaryで同じ入力／Source／Read一回／NULL・未取得の条件で比較。既存テストの成功と、静的な経路の存在・実際の経由先・状態保存を別々に表示する | #2620／#1121／#1180／#2514 |
| **AW-1：選択と実経路の不一致** | Gを選択したのにPが呼ばれた、別Builder byteを使った、同じ結果を返す別Operatorを呼んだ反例を作る。メソッド名変更だけで業務Subjectは変えないが、実Entry／Export契約の破損は検出する | #951／#2595／#2600／#4544 |
| **AW-2：型付きPlugin Mappingの保存** | PR #5101のWhole／Field／明示Adapterを既存標準型とMappingからread-onlyで比較。必須欠落・二重Binding・秘密Fieldの漏洩・粒度／単位変換のLossを拒否。Node表示の折畳みはSource変更にしない | #1223／#2497／#951／#1180 |
| **AW-3：TEI自身の検査義務へ再入** | 自己記述Data FixtureのGo実証PR #5097は独立検収後に利用し、Relation optionalと禁止を区別。契約から検査一義務を実現し、該当Go手書き分岐の削除と実Callを確認して初めてM2。正式R2-P元Source閉包／R3／Studio Stage2は別資格 | #2620／#988／#4544／#4495／#2831／#4583 |

**Source所有の原則**：DSL正本、Studio／SHOのDesigner投影、Resource、Generator定義、Generated Source、Custom Hook、Build Artifactを役割で区別する。Visual StudioのDesigner・Resource分離は参考とするが、TEIの新しい拡張子をこの段階では採用しない。生成物を手編集して正本化せず、案件固有の処理は既存Hook／Plugin契約で接続する。

**現在の資格**：PR #5073／#5087のP/G比較と#5101のMapping整理を基線にした設計・試験引継ぎのみ。PR #5097は確認時点で未マージであるため、自己記述Fixtureの実行PASSをmainの成立条件へ算入しない。AW-0〜3の新しい抽象経路テスト、自己記述M2処理置換、正式R2-P、実Provider、Studio Stage1→Stage2をこの文書で検収済みとは扱わない。

<!-- mvp-dogfood-decision-transfer-20261116 -->
### MVP dogfoodingの次の実装：検査一条件の移管を、次世代での実使用まで追う（2026年11月16日）

[判断移管の実行パケット](MVP_DOGFOOD_DECISION_TRANSFER_2026-11.md)で、既存I2M §15のM0〜M3と自己記述§53のAW-0〜3を、**実装義務・対象Source・選択経路・同一Attemptの実使用・独立Expected**で接続した。新しいRuntime・Test Registry・Reader・Host・Build Engineは追加しない。

最初に移管するのは現行`validationgen.GeneratePositive`のRequired Shape（Rule ID非空・Attribute非空・Relation禁止）に含まれる**実行可能な一条件**である。Data表に現れた`required=no`はRelation禁止を表せないため、記述だけでM1合格としない。まず現行Goの固定Shape基線を保持してTEI由来の判定を実行するD-1（M1）、その後に当該手書きGo条件を製品実経路から削るD-2（M2）を**別PR**で行う。続いて原Markdown／Reader／Generator／生成byte／実Build入力を同一Attemptで接続するD-3（R2-P）、Stage1実TEIがStage2を作って同検査を実使用するD-4（M3）へ進む。

**変更反証の重点**は、選択G→実P、生成B→配置A、Plan解決後のbyte変異（main統合済みPR #5109）、Source A→B→A、説明変更による出典失効、型付きPortの必須欠落／Loss、実Binary成功と独立Consumer未受領の区別である。既存#1180／#2514をExpectedの正本とし、別HEADの試験成功を移管後の資格として再利用しない。

**MVPの評価値**は、三つの原子的Shape条件のうちTEIが実際に担った数、同義の手書きGo条件の削除数、TEI定義とGenerator／Hookの保守変更量、診断→生成→実Build→Consumerの所要時間とする。生成行数や図面数だけで自己構築率を増やさない。正式Provider Call #2586と非Plugin Windows Studio Stage1→Stage2 #2831／#4583は引き続き**並行P0**とし、D-1〜D-2を両P0の前提Gateへ変更しない。

**現時点の資格**：この追補は計画と受入条件の明確化のみ。D-1〜D-4の新Go製品実装・試験、M2の旧分岐削除、正式R2-P／R3、Studio Stage2の実再入を達成したものではない。

**D-1の実装適格性**：[実行パケット§8](MVP_DOGFOOD_DECISION_TRANSFER_2026-11.md)で、Dataの`required=yes`と元Goの`!= ""`、`required=no`とRelationの`== ""`を区別した。自己記述された項目定義と実ValidationインスタンスのBinding、既存Operatorによる厳密な受理・拒否ができないならM1は`unsupported`とする。元Markdownを正常にLoadできる試験と、不正な型付きValidationを拒否する単体試験も別資格として扱う。

**利用者側の最小dogfooding**：[実行パケット§9](MVP_DOGFOOD_DECISION_TRANSFER_2026-11.md)では、CLI実`tei inspect`と直接`operations.InspectSubject`の同値回帰を基線に、Wails非依存Studio Hostの三入口比較[PR #5119](https://github.com/hat47x/tei-platform/pull/5119)（Draft）を重複実装せず待つ。次はテスト用Ruleの説明変更／参照先変更→再Inspect→生成Go→実Buildという一往復を試す。Sourceの表示・編集Intent・実Provider・Windows Stage2の権限と証拠は混ぜない。

<!-- product-rule-read-eligibility-20261116 -->
### 状態付きRuleを実Readへつなぎ、解釈と生成の対応範囲を誤認しない（2026年11月16日）

[図表実現方式の設計§14](../design/DIAGRAM_TO_REALIZATION_STRATEGY_AND_HOOKS_2026-11.md)と[実証計画DRI-R1〜R5](DIAGRAM_REALIZATION_REFERENCE_EXECUTION_2026-11.md)へ、mainで進んだ値の状態別評価（#5142）、記録例による独立期待との照合（#5143）、暦日の順序Rule（#5146）を接続する。既存のpositive RuleのP／生成G実Binary比較（#5118）を一般的なRule生成へ拡大せず、Ruleの種類・Readの状態／完全性・実Target・実Callerごとに適合を確認する。

**最初に実装する不足辺**は、実Queryが返した値の出典・Presence・Relation Coverageを、既存Function Contextと状態付きRuleへ渡せる範囲の確定である。単に返却値が正しいだけでは足りない。重複のように既知の反例が不成立を確定する場合と、未知の行が残るため成立が未決定の場合を区別する。native SQLの列由来観測を検討した#5144は未マージであり、現行製品のRead Coverageをcompleteへ昇格させる根拠にはしない。期間非重複Ruleの#5148も独立の検証対象として扱う。

**優先P0は維持**する。正式Reader→Builder入力→Artifactの同一Attempt検証、通常CLI→実Provider Read→独立Consumer #2586、Studio Stage1→Stage2 Windows #2831／#4583、および自己記述した検査一条件の手書きGo分岐置換は、それぞれ別の完了条件である。本追補は既存の実装試験に続く作業順を定めたもので、新Go・実DB・Windows受領・Owner意味受理を追加実証したものではない。

### 標準Dataから読取状態と規則の判断を照合する（2026年11月16日）

[標準フロー設計§12.6〜12.8](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)と[dogfooding§17.5〜17.6](../design/IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md)を受け、データ様式の最初の製品接続を次の順序に絞る。現行mainには値の状態を区別する `Decide` と、印付き `example of` の選択・照合が存在する。これらを別Runnerで作り直さず、**一つの選択済みSource版**から型付きData／Rule／記録例・Source位置を出し、規則の要求と判断できる範囲をread-onlyで示す。

- **DF-P1：型付き入力・理由票**。DPC-09〜11のpresent／NULL／not-fetched、partial／complete、観測済み重複を手書きの独立Expectedと照合する。「未取得だから常に未確定」「行が少ないから必ず確定」のいずれの過剰一般化も拒否する。
- **DF-P2：例・改版票**。DPC-12の `example of` の期待結果と元Source位置を、World意味、実Provider記録、独立Expectedとは別の資格で表示する。例だけを修正してもWorld Fingerprintを意味上改変したとは主張せず、旧検収証拠は現在性を再確認する。
- **DF-P3：異質な規則・Consumer**。DPC-13の暦日／期間と、Read対象ID、失効理由を既存Rule／Source／Projectionへ照合する。実Provider・HTTP公開・更新／Effect、BuilderとStage2は各Ownerで別の実Target検収とする。

既存の #5118（Data表由来G/Pの実Read先ID差分）と #5129（Build Plan後の元Markdown改版拒否）は限定基線として再利用する。並行PR #5097／#5114はclosed/unmergedであり、これらの成功をmain実装に数えない。製品の受入には既存#1180／#2514の独立Expectedとexact HEADのCIを要する。今回の追補は新規Go／DB／Windows E2Eの実行を意味しない。

### 標準Dataの型と取得状態を一試行の判断へ結ぶ（2026年11月16日）

[標準Flow設計§12.9](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)と[dogfooding§17.7](../design/IMPLEMENTATION_TO_MODEL_DOGFOOD_2026-11.md)に対応する最初の小コード差分を、`internal/operations/inspect_markdown_data_rule_decision_trace_test.go`で扱う。現行のReader／Inspector／Source Indexと状態付きRule評価を再利用し、一つの`Workspace.Load`に対するData・Ruleの意味ID、Read属性ID、Source byte位置、判断／未確定の理由を四入力の独立Expectedへ照合する。

**次の段階**はDB／API等の実Providerから取得したValueState・Relation Coverage・Source occurrence／時点を、選択したOperation・CLI・独立Consumerへ通すことである。テスト用のStatefulSourceや印付き記録例はProvider実行を代用しない。PluginのWhole Record／Field／明示Adapterの接続（PIO-T0/T1）は別の既存Ownerに保持し、表示上の接続から公開GrantやEffectを生成しない。

**合格範囲**：このPRは狭いGo回帰と計画の接続である。新たな実DB／Windows／外部HTTP試験、正式R2-P、R3、Studio Stage2を実施したと扱わず、exact HEADのGo CIが確認できるまで新回帰のPASSを主張しない。

### DataのSource位置と、実際に原文を開けることを別に検収する（2026年11月16日）

[標準Flow§12.10](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)に沿い、DF-P1の一Load検収の後に、SL-1の相対Path・Source byte位置・省略件数表示を確認する。次にDesktop既存OwnerのSL-2でHostがRoot内の原Sourceを再読取し、改版・対象Occurrence・参照の現在性を確かめる。SL-3の編集・Windows実受領はその先で別途検証する。DPC-14のGo回帰は原文の実Openを試していない。Plugin出力のWhole/Field Projectionやread-only Source表示から、公開権限・更新Grantを推定しない。

### 実SQL Readerが返した範囲を、Ruleへ渡す前に検収する（2026年11月17日）

[標準フロー設計§12.11〜12.13](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)と[DB適合計画§7](../design/DATA_PROVIDER_CROSS_DB_CONFORMANCE_2026-11.md)に従う。main済み#5149のSQLite SQL Executor→`validationread.FromHeaderDetail`→`Decide`と、main済み#5179の選択済みMarkdown Data／Rule→Inspector→`Decide`を、**同じ意味・実取得・Consumerの間に残る不足証拠**として整理する。

- **DF-P4a：取得範囲の根拠**。DPC-16。実際に4行あるRelationの2行だけが返るSQLから、`CoverageComplete`を無根拠に申告しないことを、既存Query／Function Data Contextを持つCallerの負例で固定する。現行`Detail`が申告を信じて`satisfied`を返し得る事実を、誤った完了根拠としない。
- **DF-P4b：値・列の状態**。DPC-17／18。SQL NULLとSELECT未取得の違い、`std.decimal`へREALを渡す精度不適合を、実SQL列MappingとRuleの同じAttribute IDで確認する。Decimal・暦日などのRuleが扱える型を、全ての実現方式で無条件に利用できるとはしない。
- **DF-P4c：投影と公開の境界**。DPC-19。Whole Record／明示Field／任意Fieldを別契約とし、状態を失うProjectionを`lossy`と示す。公開・Host Grant、Editor Open、Provider実Callは投影成功だけでは認定しない。
- **DF-P4d：Relation判断とConsumer**。DPC-20。見えた重複・期間重複による不成立と、部分取得で違反を見ていない場合の判定保留を分ける。その後、通常CLIの実Provider→独立Consumerへ、実Read対象・取得範囲・Rule結果／理由を一つの試行で渡す。

最初のコードPRはDF-P4aの一因子に限定する。既存の`validationread/sqlite_path_test.go`は誤申告の危険性を示しているが、**製品Callerが虚偽の`complete`を拒否したという証拠ではない**。必要な契約が既存Query／Data Contextで説明できない場合は、欠落条件と代案を受入票に残し、汎用Query Engineや新Stateful Portを先行追加しない。

この計画追補だけで実DB／Windows E2E、Owner意味受理、R2-P、R3、Stage1→Stage2をPASSとは扱わない。条件付き必須RuleのPR #5187はmainへ統合済みだが、対象Target・取得範囲・実Consumerでの適格性は別に検収する。任意Fieldの値投影がNULLと欠損を同一化する局所負例（PR #5214）もmainへ統合済みであり、[PC-1bの検収計画§7.1](PLUGIN_PORTABLE_CONTRIBUTION_EXECUTION_2026-11.md)を次の入口とする。研究計画PR #5213はクローズ・未マージで、mainの実装実績には数えない。独立Expectedは引き続き#1180／#2514へ引き渡す。

### 全件性の申告を根拠付きで受理する最小パケット（2026年11月17日）

[標準Flow§12.14](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)のDPC-16a〜dで、既存DF-P4aの最初の実装境界を具体化する。①限定SQLite Fixtureのfirst_page（2/4行）の虚偽completeを製品Callerで拒否、②同じ部分観測で重複違反の確定と一意性成立の保留を区別、③Scope／Binding不一致と0件の誤全件主張を拒否、④Query／Context／実Callの同一Attempt証拠を通常CLI・実Providerへ接続する。

現行validationread.FromHeaderDetailはCallerからのCoverage申告を利用するReaderであり、それ自体で取得完全性を証明しない。既存Coverageの二値は維持し、未立証は検収票でunknown、Rule入力では保守的にpartialとする。単にLIMITがない、結果が0件、ページ終端らしく見えることをcompleteの根拠にしない。新しい汎用Query Resolver、独立Coverage Engine、第二Expected正本やPlugin ABIを先行追加しない。

**今回の追補はdocs-only**。DPC-16a〜dのGo／DB／CLI実行、#2586の実PostgreSQLと独立Consumer、R2-P実Builder、Studio Stage2、Owner意味受理は未実施の独立合格条件とする。

### Rule正規形と標準表現型を、取得の根拠を失わず接続する（2026年11月17日）

[標準Flow§12.15](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)を、[Rule正規形の決定](../design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md)と[三要素モデルの図面契約](../design/THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md)に接続する。Operator署名が要求するRelation／入力範囲、Contract Query束縛の供給宣言、実Providerの取得、Rule判断、表・Graph等へのProjection、Consumerの受領は、**同じ意味IDに基づくが互いに独立して検収する**。全件宣言をQueryのSQL実行の正しさと混同しない。

既存DF-P4の作業順を維持し、(1) DPC-16aの虚偽completeを製品Callerで拒否する一因子Go回帰、(2) Operatorの署名・選択Query束縛から必要Relation／Scopeを確認（新しいRule正規形の実装待ちの場合は既存Rule IDで同等条件を固定）、(3) NULL／未取得、部分観測の陽性違反／成立保留を実Readから検証、(4) 表・Graphのread-only投影でIdentity／Relation・状態・Source版を損なわないことを確認、(5) 実PostgreSQL→通常CLI→独立Consumerを同一Attemptで受領、の順に検収する。

自己記述のSDM-01〜12、Graphの同名異ID・並列辺、組織C1の同一MembershipからPerson数を一意に決められない反例は、新しいFixture Storeを作らず既存#1124/#1131/#2497/#2514に引き渡す。Source編集往復とStudio Stage1→Stage2は別P0として継続し、Data／Ruleの一局所試験を全Modeler・製品セルフビルドの完成とは呼ばない。**ここで追加したのは設計と受入順であり、Operator正規形移行・DPC-16 Caller実装・実GUI・実Consumerの新規PASSではない。**

### DPC-16 Caller資格判定の実装受入票（2026年11月17日）

[標準Flow§12.16](../design/SERVICE_FLOW_STANDARD_COMPOSITION_2026-11.md)に基づき、DF-P4aの実装PRを次の順序に限定する。第一段階は既存SQLite FixtureのD1／`members_first_page`（4行中2行）を使い、実行済みContract Queryと同一Scope／Binding／Attemptの全件保証を示せないCallerが`CoverageComplete`を渡さないことを独立Expectedで検査する。既存Readerの「誤ったcompleteを渡せばseatUniqueがsatisfiedになる」負例を残し、**Callerで防げたこと**を別試験として確認する。

第二段階で、観測済み重複の不成立と未観測行が残る一意性成立の保留、別Scope・Bindingの証拠流用拒否、0行の全件性未立証を追加する。Query契約に保証根拠がない場合は未立証→Rule入力partialとし、契約追加の必要性を受入票に残す。既存`validationeval.Coverage`や汎用SQL Executorの改造、Graph／Studioの新実装をこのPRの必須条件にしない。成功の上限は限定Callerの資格判定であり、一般SQL、全Provider、実PostgreSQL／通常CLI／独立Consumer、Owner意味受理へは昇格しない。

### DPC-16aの着手ゲートと停止条件（2026年11月19日）

実装Ownerは[Issue #5649](https://github.com/hat47x/tei-platform/issues/5649)に従い、まず製品経路で`HeaderDetailContractQueryExecution`を組み立てて`validationread.FromHeaderDetail`を呼ぶCallerを特定する。既存の`internal/driver/validationread/sqlite_path_test.go`にある`readMembers`は試験補助関数であり、ここだけの変更を製品対応と数えない。Callerが未接続なら、存在しない接続を仮定せず、実際の呼出し境界と不足する契約をFit/Gapとして記録する。

`QueryResultMany`、SQLの`LIMIT`不在、0行、SQL実行の正常終了はRelation全件性の証拠ではない。実行済みQueryと必要Relation・Scope・Binding・Attemptを照合できず全件保証が未立証なら、Ruleには既存`CoveragePartial`を渡す。受入票では「部分取得を確認」と「全件性が未立証」を区別する。限定SQLiteの4行中2行で`personUnique=not-satisfied`と`seatUnique=undecided`を同時に維持し、製品Callerを経由した独立Expectedで確認する。完全性が立証された正例は、その根拠となる契約が確定してから別に検収する。

**停止条件**：実製品Callerが特定できない、または必要なScope／Binding／Attemptを既存契約から得られない場合は、テスト補助関数への便宜的な処理追加やSQL文字列の推測で代替せず、#5649に不足条件を記録する。実PostgreSQL→通常CLI→独立Consumer（#2586）、Studio実Windows、Owner意味受理は引き続き独立の合格条件とする。この追補はdocs-onlyであり、新しいGo試験のPASSを意味しない。
