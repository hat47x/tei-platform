# 形式・移行・分野別の参照

形式・版移行・分野別の意味づけを扱う参照ツール。各行の固有の使い方や判定条件は、そのディレクトリ内のREADME・実装・Issueを正とします。

この一覧は [`../README.md`](../../README.md) の索引から辿ります。

| 場所 | 役割 |
| --- | --- |
| [`reference-example-slide/`](../reference-example-slide/) | 例から関係図を組み立てる参照資料 |
| [`reference-data-import-check/`](../reference-data-import-check/) | 業務データ取込みの段階D0。タブ区切りの行の形をData定義に照らして検査する参照（#1807） |
| [`reference-etl-batch-slice/`](../reference-etl-batch-slice/) | 固定TSVを型付きで読み、Filter・Convert・Aggregateを経て決定的な`order-summary.tsv`と`run.json`・`manifest.json`を書く、副作用のない決定論的Batchの参照（#4410 W1/W2/W3/W5）。直接Go実行とCLI候補入口を同じ関数へ通し、独立Expectedとの一致を検査する。実DB・外部API・メッセージは使わず、CLI名`batch`は未採用 |
| [`reference-job-workflow/`](../reference-job-workflow/) | ETL step・OSコマンド・`tei` CLI・EKI Task受理を依存グラフとして順に実行する参照（`design`・`run`・`resume`・`verify`・`status`・`tick`・`eki-diagnose`）。journalで再開を判定し、公開一式を独立に読み戻す。EKIへは`parameters`を配送しない契約版のため入力付きTaskを拒否し、受理は`delegated`（実行ではない）としてrun全体を`partial`にする。常駐スケジューラ・実EKI Worker・業務結果受理は未実施 |
| [`reference-run-quality-consumer/`](../reference-run-quality-consumer/) | 公開済みETL/Batch artifacts（`manifest.json`＋`run.json`）を消費者として読む参照（#2604）。manifestのdigestを検算し、`run.json`のmember照合を経て、`quality`・`relationQuality`・`inputClosed`欄を自分の答えとして報告する。入力の再読や再計算はせず、公開ディレクトリに書き込まない |
| [`reference-adoption-plan-consumer/`](../reference-adoption-plan-consumer/) | 公開された`tei adoption-plan`のJSONを消費者として読み、状態別の件数・表・`owner[]` handoff（followable と prerequisite 付きを分ける）・`authorityLimits`を報告する参照（#6964 増分B）。計画を再計算せず、受理・適用を主張せず、データベースもSourceも読まない |
| [`reference-function-definition-document/`](../reference-function-definition-document/) | 受理済みの意味から機能定義書を導出する参照（#1803） |
| [`reference-ddl-entry/`](../reference-ddl-entry/) | 物理対応から提供元が出力できるDDLを表ごとに取り出す入口（#1803） |
| [`reference-expected-state-concurrency/`](../reference-expected-state-concurrency/) | 期待状態の比較による更新が後勝ちを防ぐことを、実PostgreSQLの使い捨てDBで確かめる参照試験（#2483、仮説H1） |
| [`reference-developer-context/`](../reference-developer-context/) | TEIのGoソース1件に対し、実在する関連テストと明示参照する設計資料を根拠付きの調査候補として返す読み取り専用の参照PoC。ローカルのSystem One互換判断モデルは候補の順位付けにだけ使い、失敗時は決定的な基準順を保つ。受理・権限・実行を決めない（#2196 / #2021） |
| [`reference-issue-test-ability/`](../reference-issue-test-ability/) | 既存のTEI Driver Scenario CLIが試験可能かを、実バイナリと合成fixtureだけで確かめる境界付きのprobe。Scenario実行器やDomain Authorityの代替ではなく、正例・負例を同じ実binaryで照合する（#3304） |
| [`reference-design-context-packet/`](../reference-design-context-packet/) | 既存CLI証拠から設計コンテキストのパケットを組み立てる参照Consumer。`obligations.json`の必須項目が欠けた場合・証拠が食い違う場合・応答が完全でない場合は、空の成功ではなく明示の状態として返す。TEI Sourceの解析や開示の権限判断はしない（#3262） |
| [`reference-verified-composition-bom/`](../reference-verified-composition-bom/) | 既に選ばれたバージョン選択（QueryのProvider範囲・Consumer範囲など）を、外部から渡されたexact lock・外部で実行済みのTest Witnessと突き合わせ、束縛の一部が欠けたBOMを`qualified:false`・`reference-fixture-only`として返す参照。BOMは常にこの上限を持ち、公開やVerified BOMとしての推奨をしない（#3267） |
| [`reference-design-output/`](../reference-design-output/) | 受理済みの意味から表・機能・対応一覧・DDL・静的HTML索引を一つのrevisionへ束縛して導出する参照。書式（markdown/text）を差し替えても意味の行を保ち、編集できる正本の位置と、宣言された利用／観測された副作用を別々に示す（#1803） |
| [`reference-access-matrix/`](../reference-access-matrix/) | Application × Dataの宣言された利用の対応表を導出する参照（#1803） |
| [`reference-operation-pattern-crosswalk/`](../reference-operation-pattern-crosswalk/) | 受理済みの意味から、宣言されたPatternと導出された標準操作を、Data ID・能力ID・Relation targetの三つの宣言だけで突き合わせる参照。一致は読み取りであり実行権限ではありません。一致しない宣言は operation-surface の gap 語彙で返し、既定値で埋めません（W3の設計候補を試すためのもの） |
| [`reference-operation-drift-check/`](../reference-operation-drift-check/) | 操作面を後から保存した照合値（WorldFingerprint・ModelRevision）と比べ、一致しなければ STALE_OPERATION_SURFACE を返す参照。Basis は persist 写像の値で属性追加では変わらないため比べません。未指定は unchecked として current と区別します。既定で有効にするかは未決のままです |
| [`reference-plugin-capability-coverage/`](../reference-plugin-capability-coverage/) | プラグインが宣言した能力のうち、どの環境のBindingからも選ばれていないものを一覧する参照。database-instanceは提供技術名を指すため、能力IDと文字列で比べず SupportsDatabaseProvider で解決します。選ばれていないことは欠陥の証明ではありません |
| [`reference-plugin-selection-matrix/`](../reference-plugin-selection-matrix/) | 環境のBinding（配備実行・状態観測・検証根拠・database instance・環境の機能・移行）ごとに、対応するプラグイン能力を既存の `Supports*` で一括して解決し、selected/missing/ambiguous を一覧する参照。ambiguous は解消せず両方を列挙します。診断の権限は internal/validation が持ちます |
| [`reference-binding-to-execution/`](../reference-binding-to-execution/) | 環境の deployment-executor Binding を既存の routing.RouteCommand で解決し、routing.Router.Dispatch で実行、routing.ValidateResult で照合する参照。Executor の registry は Host が渡し、参照は組み立てません。未登録の executor を指す Binding や結果の不一致は実行せず拒否します。実配備の成立は示しません |
| [`reference-executor-id-resolution/`](../reference-executor-id-resolution/) | 環境の deployment-executor Binding から executor の CapabilityID を routing.RouteCommand で解決し、pruntime.BuildPlan の plan がその ID を認めるか（EnvironmentPlan.Capability）と、能力が action を支えるか（SupportsAction）を順に確かめる参照。直書きの ID は比較用に並べるだけで解決に使わない。実行はしない |
| [`reference-observation-router-connect/`](../reference-observation-router-connect/) | ObservationProviders の宣言から observation.Binding で provider を解決し、既存の observation.Router で実際に入る参照。resolved（宣言から解決）・selected（Hostが登録）・invoked（providerのObserveに入った）を別々に数え、解決できたことを実行できたと読み替えない。Router も Provider も参照は組み立てず Host が渡す |
| [`reference-evidence-router-connect/`](../reference-evidence-router-connect/) | EvidenceProviders の宣言から evidence.Binding で provider を解決し、既存の evidence.Router で実際に入る参照。観測側と同じ4段を別々に数え、Collect が durable.ActionRecord を要求するため証拠ゲートでない記録は専用状態で拒否する。Router も Provider も参照は組み立てず Host が渡す |
| [`reference-digest-change-reuse/`](../reference-digest-change-reuse/) | Artifact digest が変わったとき旧いピン留めがどうなるかを、既存の generation.Router だけで確かめる参照（CON-12c）。変更後の新しい取得は新しい digest、変更前にピン留めした lease は古い digest のままであることを示す。Publish が同じ世代番号と contract 越えを拒否することも固定する。実配備の切替ではない |
| [`reference-binding-guarded-executor/`](../reference-binding-guarded-executor/) | 配備実行アダプタがEnvironmentを持たずBindingを照合できない問題への、呼出し側での対処を示す参照。routing.RouteCommandの解決結果と、要求したCapabilityIDを比較し、一致しなければアダプタへ渡す前に拒否する。アダプタは変更しない。NOT_MATCHED（Bindingが別のexecutorを選んでいる）が要点 |
| [`reference-service-carrier-connect/`](../reference-service-carrier-connect/) | 判断材料のC-2を試験の外で組み立てる参照。Hostが渡したCoordinator・Runtime registry・RouteSourceから BindHostApplicationEnvironmentRoute と NewSelectedServiceCarrierInvoker を順に呼び、ピン留めした世代でService要求を運びます。Routeが無い・別Binding用・入力不足は実行前に拒否します。実配備の成立は示しません |
| [`reference-accounting-period/`](../reference-accounting-period/) | 業務日付とシステム時刻を分け、期間の状態・締め済み期間の直接更新拒否・赤黒訂正・締め後の到着方針・順序鍵と版による再生・締め時点の照合値を判定する参照（#2144） |
| [`reference-partial-import-plan/`](../reference-partial-import-plan/) | 別Workspaceから選んだData定義の取込み結果を分類する読取り専用の参照（#1805） |
| [`reference-table-definition-document/`](../reference-table-definition-document/) | 受理済みの意味から表定義書を導出する参照（#1803） |
| [`reference-list-roundtrip/`](../reference-list-roundtrip/) | 意味の要素の一覧を出力し、編集後の一覧を変更案へ戻す読取り専用の参照（#1807） |
| [`reference-type-reorg-impact/`](../reference-type-reorg-impact/) | 意味の型の統合案が及ぼす影響を一覧する読取り専用の参照（#1806） |
| [`reference-model-search/`](../reference-model-search/) | 意味の名称を横断して検索し、置換を変更案として出す読取り専用の参照（#1804） |
| [`reference-semantic-mapping-check/`](../reference-semantic-mapping-check/) | 意味の定義と物理項目の対応について、定義へ遡る道が一つか、未記入の要素、複数の定義に一致する要素、定義の追加で変わる要素の範囲を検査する参照。合成データのみで、実在のデータ辞書とは未接続（#2095） |
| [`reference-projection-edit-check/`](../reference-projection-edit-check/) | Property/Table行の編集を、既存`reference-shared-acceptance`の手前で判定する参照。行がSource Identityとspan・Revisionを持ち、`APPLIED`以外ではSourceを1byteも変えない。損失のある写像は逆編集の門で閉じる。書込・Acceptanceは既存のものだけを使い、実UI・実Provider・Owner受理は示さない（#2497） |
| [`reference-facet-mapping-check/`](../reference-facet-mapping-check/) | 標準データ構造と標準表現型の間の写像を、12列の写像契約と両側のFacetで突き合わせ、保持・損失・不適合・不明を判定する参照。読み取りの成功を編集逆写像の成功から分け、証拠のない保存主張は`unknown`へ落とす。合成fixtureのみで、実Provider・実Renderer・業務意味の受理は示さない（#4351 / #4350 S1） |
| [`reference-facet-structure-check/`](../reference-facet-structure-check/) | 標準データ構造の族ごとに、直交Facetの記述で載るか・現行Sourceに場所が無い意味は何か・どの採用先（基礎型／合成型／意味Facet／標準Plugin／表現型）へ返すかをread-onlyで判定する参照。Core型の採用は判定せず`core-type`を拒否してADRへ戻す。多重度・単位は推定しない。合成descriptorのみで、実Provider・Owner意味受理は示さない（#4352 / #4350 S2） |
| [`reference-graph-declarations/`](../reference-graph-declarations/) | 図の宣言駆動配置（geo・timeline）が読む文書を、TSV または実 PostgreSQL の行から作る参照。位置と瞬間を宣言された CRS・軸順・時計とともに書き、列名が違う表・非数値・非有限値は拒否する（位置の表を (y,x) として読めば転置した地図を描き、下流では区別できないため）。図は描かず、実地理・実時刻も主張しない |
| [`reference-representation-binding-check/`](../reference-representation-binding-check/) | 意味を伴う表現インスタンスが1つのFunction Data Contextに所有され、Scope・grain・軸role・Selection・操作資格へ束縛されているかをread-onlyで検査する参照。Context外の配置、layoutを意味とする主張、SelectionをIdentityとする主張、Domain TimeとPlayback Timeの同一視、集約点の逆写像を拒否する。合成descriptorのみで、実Renderer・実Media再生・業務意味の受理は示さない（#4353 / #4350 S3） |
| [`reference-planning-cpm/`](../reference-planning-cpm/) | 計画分野の最初の構造実証。宣言した作業・依存・WBS親子・専有資源から、単位時間のCPM日程を手計算の独立Expectedと照合して返す。WBS親子は先行関係として読まず（読む変異は循環になることを試験で固定）、循環は構成員を名指して拒否し、資源の直列化はCPMの答えを書き換えない別の問いとして返す。暦・確率的見積・実データ・製品CLI公開は未実装（#4660 TA-02） |
| [`reference-solver-enumeration/`](../reference-solver-enumeration/) | Solver分野の最初の構造実証。宣言した整数変数のドメインを穷举列挙して制約を満たす割当の中から目的関数を最小化する。実行成功を最適性と同一視せず（TA-03 の教訓）、矛盾する制約は infeasible で返す。実 Solver Provider・混合整数計画・連続変数は未実装（#4660 TA-03） |
| [`reference-statistics-sample/`](../reference-statistics-sample/) | 統計分野の最初の構造実証。宣言した観測の標本から記述統計（mean・stdDev・min・max）を手計算の独立Expectedと照合して返す。欠測（missing）と null を区別する——欠測は計算から除外し、null は解決を求める。facet カタログの統計族（DSF-12）の presence 要求を演算で実行する。実DB・推測統計は未実装（#4660 TA-04） |
| [`reference-doe-full-factorial/`](../reference-doe-full-factorial/) | DOE分野の最初の構造実証。宣言した因子・水準・反復から全因子実験計画を生成し、ランダム化の種と実行順序を記録する。組合せ列挙と実験設計を区別する（TA-04 の教訓）。実 DOE Provider・ランダム化法の実装は未実装（#4660 TA-04） |
| [`reference-semantic-extension-catalog/`](../reference-semantic-extension-catalog/) | 意味拡張の登録・解決・検証 |
| [`reference-subsystem-cud/`](../reference-subsystem-cud/) | 部分システムの登録・参照・更新・削除の境界確認 |
| [`reference-tei-eki-contract/`](../reference-tei-eki-contract/) | TEIのJob・Flow設計がEKIのP0 OpenAPIで失う意味（`notBefore`・期限・effect_mode・資源制約など）を、実contractへの射影で検出する隔離した試験用の参照。実Provider・認可・実行層ではなく、外部contractの受理を示さない |
| [`reference-subsystem-partition/`](../reference-subsystem-partition/) | 候補として与えた固定Data Owner・直接C/U/D・所属許可・must-linkだけを対象に、越境更新重みの厳密最小値を読取り専用で算出する参照。実Sourceの受理済み所有関係・開示資格・Effectは判定しない（#3250）。 |
| [`reference-sui-action-boundary/`](../reference-sui-action-boundary/) | SUIの操作とTEI Actionの接続例 |
| [`reference-sui-adoption/`](../reference-sui-adoption/) | SUI移行の参照データと検査 |
| [`reference-sui-canonical-probe/`](../reference-sui-canonical-probe/) | SUIの意味構造を `.tei` で宣言したときの解決結果と、宣言しない損失を read-only で報告する probe（M2） |
| [`reference-sui-reference-consumer/`](../reference-sui-reference-consumer/) | SUIが返す`tai.reference.sui-document-reference/v0`のenvelopeを検査するread-only consumer。acceptedMeaningの一留、未レビュー本文の保留、同名Card・並行Edge・containment/affiliationのoccurrenceを保つことを確認する（P7、Product APIではない） |
| [`reference-sui-record-projection/`](../reference-sui-record-projection/) | SUIの reference envelope から、開示判断つきの record 投影を作る read-only 参照（M3・M4・M5）。本文を運ばず、項目×開示先を present/withheld/unknown/not-applicable で返し、Source状態を宣言のまま使う |
| [`reference-scope-isolation-matrix/`](../reference-scope-isolation-matrix/) | SUI の scope isolation 14経路（ADR-0059 gate 5）を言語非依存の機械可読行列として検査する。経路の網羅・coverage状態・根拠の有無を確かめ、SUI checkout を渡したときは試験名の実在まで照合する（認可の正本ではない） |
| [`reference-state-machine/`](../reference-state-machine/) | 状態・イベント分野の最初の構造実証。宣言した状態機械に対してイベント列を検証し、宣言されていない遷移・未宣言のイベントを位置付きで拒否する——拒否されたイベントは状態を動かさない。手計算の独立Expectedと照合する。実Provider・実DB・実画面は未実装（#4660 の状態・イベント分野） |
| [`reference-sui-interaction/`](../reference-sui-interaction/) | 画面操作とApplication Actionの接続例 |
| [`reference-transform-runtime-engine/`](../reference-transform-runtime-engine/) | 決定的な変換処理の実行例 |
| [`reference-transform-runtime-engine-build/`](../reference-transform-runtime-engine-build/) | 変換実行基盤の構築確認 |
| [`reference-transform-seed-builder/`](../reference-transform-seed-builder/) | 変換用の初期データを組み立てる処理 |
| [`reference-xtea-control/`](../reference-xtea-control/) | X-TEAのSwingアプリとXeadServerを、AIが再現可能に操作する参照用テストインターフェース |
| [`reference-xead-cross-view/`](../reference-xead-cross-view/) | Xeadの複数表示間の意味照合 |
| [`reference-xead-source-adapter/`](../reference-xead-source-adapter/) | Xead資産を読むSource接続例 |
| [`reference-xead-source-inspect/`](../reference-xead-source-inspect/) | Xead資産の読取り・調査補助 |
| [`sei-resume-reference/`](../sei-resume-reference/) | SEI参照の再開条件と根拠の確認 |
| [`reference-unit-conversion/`](../reference-unit-conversion/) | 数量分野の最初の構造実証。宣言した変換係数だけで値を単位間で変換する——係数は基底型や単位名から推定しない。宣言されていない組合せ（mm→kg など）・非有限な値・ゼロ係数は拒否し、逆方向は宣言された順方向の係数から導出する。複合単位・実Providerは未実装（#4660 TA-05） |

