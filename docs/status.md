# TEIの実装状況

- 整理日: 2026-11-21（実装・検収の現在地。過去の記録はGit履歴と各検証記録を参照）
- 開発段階: **参照実装を使った実験と検証**
- 品質に関する注意: **生成AIを用いて開発中であり、コード・設計・安全性の体系的な人的確認は未実施**です。本番利用を想定していません。

TEIは、分野固有の知識と実装技術を分けて管理するローコード開発基盤を目指しています。現在は業務システムを主な参照事例とし、コマンドラインと参照用作業領域を使って、設計・実装・実行・観測の関係を確かめています。現時点では、完成した製品、画面編集機能、汎用の実行基盤は提供していません。全体像は[README](../README.md)、価値と対象範囲は[製品が大切にする価値](../product/value/TEI_PRODUCT_VALUE.md)と[製品要求](../requirements/TEI_PRODUCT_REQUIREMENTS.md)を参照してください。

## 実装と検証で確認できること


判定段階A・B・Cの「合格」は、**各判定時点に固定したソース、ビルド、検証根拠に対するもの**です。現在の`main`、すべての提供元、未知の業務、本番環境、別の実行先を自動的に合格とするものではありません。過去の検証結果を、そのまま新しい変更の検証根拠にはしません。

合成基盤と[実Processとの接続Reference](../tools/reference-composition-process-bridge/README.md)では、実際に構築した成果物と子プロセスの応答を照合します。呼出しごとに起動するProcessの経路切替と、試験用のHostガードを確認する範囲です。常駐サービスの無停止更新、実配備先の現在権限、製品Consumerからの旧Resolver撤去は未完了で、[合成Kernelの移行判定](../plan/gate/COMPOSITION_KERNEL_MIGRATION_GATE_2026-10.md)と[課題 #1223](https://github.com/hat47x/tei-platform/issues/1223)で追跡します。**この「製品Consumerからの旧Resolver撤去」の実態は、検証と計画の側だけが宣言から作られ、実行の側は別の入口から入る形です。** internal/servicehost の Host世代ピン留めを組み立てる非試験の呼出し元は0件（[記録](../plan/evidence/SERVICEHOST_CONNECTION_PATH_SURVEY_2026-11-08/README.md)）、Runtime へは `InvokeWithProvenance` を直接呼ぶ非試験の箇所が5件あるが、その内訳は Runtime 自身の wrapper 2件・参照実装2件・`DeploymentExecutor` アダプタ1件で、**製品が `composition.Coordinator` を通らずに Runtime へ入る経路はいまのところ0件**です（[記録](../plan/evidence/UNPINNED_ADAPTER_SURVEY_2026-11-09/README.md)、旧記録は[RUNTIME_UNPINNED_PATH_PURPOSES_2026-11-08](../plan/evidence/RUNTIME_UNPINNED_PATH_PURPOSES_2026-11-08/README.md)）。ただしピン留めなしの `Registry.Invoke` を呼ぶ `ObservationProvider`／`EvidenceProvider` アダプタは**宣言だけで構築0件**であり、**使えば Coordinator を通らない**点は変わっていません。配備実行でも同じ形で、環境の deployment-executor Binding は検証と計画（JSON）まで使われ、実行する3件は参照実装で固定の能力を直叩きする（[記録](../plan/evidence/EXECUTOR_BINDING_CONSUMER_SURVEY_2026-11-08/README.md)）。入出力の一般的な対応付けは[評価中の設計候補](../plan/design/PLUGIN_DEPENDENCY_IO_MAPPING_DESIGN_2026-10.md)で、正本の項目定義、集合の縮約、演算子との接続が残ります。**この断絶に対して、6つの参照実装で繋ぎ目を試しました。** C-1 は `routing.RouteCommand`・`routing.Router.Dispatch`・`routing.ValidateResult` だけで Binding から実行まで繋がり（[参照](../tools/reference-binding-to-execution/README.md)、v1 で入場前拒否と入場後不確定を分離）、C-2 は `BindHostApplicationEnvironmentRoute`・`NewSelectedCoordinator`・`NewSelectedServiceCarrierInvoker` を順に呼んでHost世代をピン留めした Service 要求を運び（[参照](../tools/reference-service-carrier-connect/README.md)、v1）、C-3 は `RouteCommand` の解決結果を `BuildPlan` の plan が認めるかと `SupportsAction` を確かめます（[参照](../tools/reference-executor-id-resolution/README.md)、v0。実行はしません）。**ただし C-3 には実行側の盲点があります。** `DeploymentExecutor` アダプタは `Plan` と直書きの `CapabilityID` しか持たず、`Environment` を持たないため **Binding を照合できません**。`routing.RouteCommand` も `ValidateResult` も一度も呼ばず、非試験の4つの構築箇所はどれも `Dispatch` を経由せず `adapter.Execute` を直接呼びます（[記録](../plan/evidence/ADAPTER_BINDING_BLINDSPOT_2026-11-09/README.md)）。**C-3 の参照は「解決できる」ことを示しましたが、実行経路はその解決結果を使っていません。** アダプタを変えずに呼出し側で一致を確かめる形も参照として試してあります（[記録](../plan/evidence/BINDING_GUARDED_EXECUTOR_REFERENCE_2026-11-09/README.md)）。加えて、宣言から解決して既存の Router で実際に入るかを `ObservationProviders` と `EvidenceProviders` で試し（[観測](../tools/reference-observation-router-connect/README.md)、[証拠](../tools/reference-evidence-router-connect/README.md)）、digest が変わったとき旧いピン留めが残るかを `generation.Router` で確かめました（[参照](../tools/reference-digest-change-reuse/README.md)）。**いずれも新しい解決器や選択の仕組みを作らずに動きましたが、これは「繋げられる」ことの証明であって、「繋ぐべき」ことの証明ではありません。** 判断材料の第12節が定めた受入条件 CON-12a〜d（解決と入場の分離・選択されていないProviderを実行しない・識別子が変わったら旧Bindingを再利用しない・部分的成功を保持する）は、**参照実装の範囲で確認済み**です。ただし Provider はすべて合成で、**Grant epoch は比較する項が実装に無く**、失効そのものの検出も未対応です。この確認の過程で、**製品コード側の不具合を2件見つけて直しました**。`internal/plugin/runtime/adapters.go` の観測アダプタと配備実行アダプタが provider／executor の identity を無条件に上書きしており、`observation.Router` と `routing.ValidateResult` の同一性検査が到達不能でした（[観測](../plan/evidence/ADAPTER_IDENTITY_MASKING_2026-11-09/README.md)、[配備実行](../plan/evidence/EXECUTOR_ADAPTER_IDENTITY_2026-11-09/README.md)）。空のときだけ補う形へ修正し、修正前へ戻すと回帰試験が失敗することを実測しています。また `Router.Dispatch` が「実行するが帰属は判定しない」契約を doc コメントと試験で固定しました。 製品の通常CLI・Studio・本番Hostへの接続は未実証で、判断は[判断材料](../plan/workstreams/COMPOSITION_CONNECT_POINT_BRIEF_2026-11.md)のまま Gate と本節の Owner が持ちます。

## 未完成または未検証のこと

- **統合モデラーと編集環境**: 人やAIの入力からデータ、機能、業務の三つの視点を一貫して編集・受理・実行する製品としては未完成です。
- **二つ目の実行先と多様な配備先**: 同じ業務定義から汎用ウェブ、デスクトップ、モバイル、組み込み機器、IoTを動かした製品上の検証根拠はありません。
- **外部接続と実際の提供元**: 参照実装で使う合成試験データによる確認と、Oracleなどの実環境で認証・接続・操作が成立したことを区別します。未取得の検証根拠を成功として扱いません。
- **実データベースでの同時更新**: 使い捨ての PostgreSQL 16.14（`postgres:16`、Docker）で `TestExpectedStateStopsTheSecondWriter` と `TestExpectedStateAllowsTheSecondWriterAfterAReRead` を実行し、2件とも成功しました。初回は試験側の同期不足で二重更新になったため、両読み手が読む前に開始しないよう修正しました（`tools/reference-expected-state-concurrency/`、[#2483](https://github.com/hat47x/tei-platform/issues/2483)）。実Provider・本番権限・データ移行は別途未検証です。接続先の準備状況は `tei dbcheck`（`TEI_TEST_POSTGRES_DSN` か `-dsn`）で確かめられます。DSN が無い場合は検査を実行せず、終了コード 2 で理由を返します。 実行時の判断（期間・効果・実行計画・権限）についても、実DBで「判断が行を変えないこと」を見る試験を用意しました（`tools/reference-runtime-decisions`。DSN 未設定ではスキップ。**この環境では未実行**）。
- **実行先での再現可能な操作**: 判定段階Cの初回結果と、後続のR7再実行・反復確認は別の検証です。未実施の確認も残っています。
- **安全性と品質**: 安全性、個人情報、第三者の素材の利用条件、権限設定に関する包括的な監査、体系的な人的確認、本番運用での耐久性・高可用性の確認は未完了です。
- **開発用CIと製品上の受入**: GitHub Actionsでは固定した版ごとにコード検証とStudioのHost・実ブラウザー・Windows WebView2スモーク確認を実施しています。一方、まだ確認していない改訂や別のプルリクエストまで自動的に合格とはなりません。Studioの確認は、初めて利用する人による一連の操作、三つの視点の編集と再反映、データベースへの保存、独立した読取りによる結果確認、認可境界、実利用者の価値を示しません。PoC A/B/Cの完了判定と必要な製品実証は[協調Issue #1824](https://github.com/hat47x/tei-platform/issues/1824)、[要件の優先順位 #982](https://github.com/hat47x/tei-platform/issues/982)、[横断受入 #1119](https://github.com/hat47x/tei-platform/issues/1119)で追跡します。`main`の保護（PR経由のみ・強制更新と削除の拒否・迂回なし）は2026年10月31日に適用済みで、適用・読み戻し・拒否試験の記録は[課題 #1189](https://github.com/hat47x/tei-platform/issues/1189)にあります。同じ定義を同日、TAI Pleroma・SEI・EKI・MMI・SUIの`main`にも適用し、各リポジトリの適用・読み戻し・拒否試験の記録を残しました（[TAI #178](https://github.com/hat47x/tai-pleroma/issues/178)、[SEI #763](https://github.com/hat47x/sei-cognition/issues/763)、[EKI #331](https://github.com/hat47x/eki-fabric/issues/331)、[MMI #750](https://github.com/hat47x/markdown-matrix-injector/issues/750)、[SUI #3316](https://github.com/hat47x/sui-sensemaking/issues/3316)）。

検証済みの実装と、まだ確定していない設計を区別して開発を進めます。優先順位は[いま進めること](../plan/NOW.md)を正本とし、[全体計画](../plan/MASTER_PLAN.md)はこれまでの経緯を確認するために参照してください。直近の実装対象は、初回利用者による受注規則追加の完走（[#1119](https://github.com/hat47x/tei-platform/issues/1119)）と、StudioのSource一セル正式保存（[#4583](https://github.com/hat47x/tei-platform/issues/4583)）です。技術上の境界は[全体構成](architecture.md)、業務設計の考え方は[業務システム設計](business-system-design.md)にまとめています。

## 最初に動かす

Goの開発環境で行う主なローカル確認は、次のとおりです。

```bash
go test ./...
go run ./cmd/tei validate -workspace reference/workspace
```

詳しい確認手順と参照用作業領域の範囲は[使い始める](getting-started.md)を参照してください。手順の掲載は、公開候補や最新のコミットが試験に合格したことを意味しません。





