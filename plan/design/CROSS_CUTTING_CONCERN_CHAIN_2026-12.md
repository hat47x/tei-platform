# 横断関心チェーン：既存境界への型付き貢献（2026-12）

- **状態**：`internal/concern` 以下は**動く（合成試験）**。実PostgreSQLの取引は**動く（実DB・限定）**、通知の実配送・外部計測・製品CLI入口は**未実装**。PR [#8001](https://github.com/hat47x/tei-platform/pull/8001) はmainへ統合済み（merge `0061963f9`、main健全性 run [48276287235](https://github.com/hat47x/tei-platform/actions/runs/48276287235) は success）。統合後のOwner Proxy Review（[#1119](https://github.com/hat47x/tei-platform/issues/1119) のコメント）のR1〜R7に対する補強を、`fix/concern-proxy-review-20261209` で行った（§8）。再レビューのB1〜B3補強も§8に記す。補強はPR [#8149](https://github.com/hat47x/tei-platform/pull/8149) としてmainへ統合済み（merge `c004a3f4a`、統合後のmain健全性 run [48364184111](https://github.com/hat47x/tei-platform/actions/runs/48364184111) と実PostgreSQL run [48364184802](https://github.com/hat47x/tei-platform/actions/runs/48364184802) は success）。残余は [#8328](https://github.com/hat47x/tei-platform/issues/8328) で管理する。
- **位置づけ**：[横断Plugin設計 §25](PLUGIN_ROLE_COMPOSITION_AND_STUDIO_REENTRY_2026-11.md)（1400〜1487行）の「既存Ownerが公開した接続点への型付き貢献」を、実装可能な最小契約に落とす設計である。§25を複製せず、語彙・順序・失敗の扱い・再利用先だけを固定する。新しいRunner・第二Authority・Global Interceptor・新しい実行Graph正本は作らない。
- **実装の入口**：[`internal/concern/README.md`](../../internal/concern/README.md)、参照ツール [`tools/reference-concern-chain/`](../../tools/reference-concern-chain/)。

## 1. 語彙と接続点

関心の語彙は閉じており、実行時に拡張しない。宣言されていない語は`Resolve`が拒否する（D-9予防）。

| 語 | 値 | 意味 |
| --- | --- | --- |
| Kind | `authentication` `authorization` `inspection` `audit` `notification` `metrics` `transaction` | 関心の種類 |
| JoinPoint | `before-effect` `transaction` `after-effect` | 適用位置。既存境界が公開する接続点 |
| Role | `guard` `observer` `boundary` | 何を決めてよいか |
| Delivery | `not-attempted` `sent` `acknowledged` `unknown` | 通知の受領状態。queueと送達と受領を区別する |

| Kind | 許される Join / Role | 備考 |
| --- | --- | --- |
| authentication / authorization / inspection | `before-effect` / `guard` | 認可は`after-effect`に置けない（効果後の判断は止められない） |
| audit | `before-effect` / `guard`（事前記録）、`after-effect` / `observer`（結果記録） | 効果後の監査失敗はCommitを取り消さない |
| notification / metrics | `after-effect` / `observer` | `before-effect`には置けない |
| transaction | `transaction` / `boundary` | 1操作に1つだけ。任意指定は拒否 |

## 2. 宣言の検証（D-9）

`Resolve`は次を拒否する。宣言だけ存在して走らない定義を作らないため。

- 未知のKind・JoinPoint・Role、および許されない組合せ
- IDの欠落・重複、契約版の欠落、Handlerの欠落
- 同一join point内での順序の重複（名前や型の一致から順序独立性を推測しない）
- 取引境界の二重、取引境界の任意指定

`Plan`は操作に必要な取引境界の有無を宣言から読み、`Engine`は取引宣言と`UnitOfWork`不在を**操作の前**に拒否する。

## 3. 実行順と失敗の扱い

1. `before-effect`のGuardを宣言順に実行する。必須Guardの失敗は効果の前に止める。任意Guardを警告で継続できるのは**分類済みで効果不明でない失敗**だけ。効果不明・未分類は任意でも停止する。
2. 取引境界の前提検査（取引contributionsのHandler）を実行し、その後に取引を開く。前提検査が失敗したら取引は開かない。
3. 保護対象は**ちょうど1回**実行する。貢献には保護対象を実行する手段を渡さない。
4. Commitする。Commit失敗は効果不明（`LookupFirst`）として返し、Observerは`skipped-unresolved`にする。Commit後のRollback失敗は`rollback-failed`として別事実を残す。Beginが取引を返さない（nil・型付きnil）場合は、宣言した境界を守れないため操作の前に拒否する。
5. `after-effect`のObserverを宣言順に実行する。Observerは確定済みの効果を書き換えられない。必須Observerの失敗は`CONCERN_OBSERVER_FAILED`/`LookupFirst`で返し、効果は既知として`EffectUnknown=false`。任意Observerも、効果不明なら`CONCERN_OBSERVER_UNRESOLVED`で停止する。
6. 記録を、最後にまとめてSinkへ渡す。`Engine.Run`を直接呼ぶ側には、記録が必ず`Result.Records`でも返る。Commandへの組込み（`commandwrap`）では、必須記録のSink失敗のときだけ、エラーに載って返る（3.1）。必須記録のSink失敗は`CONCERN_RECORD_FAILED`（`LookupFirst`、Commit未観測なら効果不明）で返し、元の失敗は原因鎖に残す。

失敗分類は既存[`internal/failure`](../../internal/failure/failure.go)を再利用する。分類済みの失敗はその`Kind`・再試行方針・効果不明マーカーを保つ（**Observer失敗は効果不明の有無にかかわらず「効果確定後の観測失敗」として技術的失敗に寄せる**）。未分類エラーは技術的失敗であり業務拒否ではない。任意貢献が未分類エラーと未宣言のDelivery語を同時に返す場合も、不確実性を消してwarnへ流さない。

### 3.1 確定した後に、必須の記録を残せなかったとき

- 状態: **設計候補**。

保存の結果と、記録が残ったかどうかは、別の事実である。保存の結果は照会で閉じる（[共通の失敗モデル 2.4](UNIFIED_FAILURE_MODEL_2026-11.md#24-書いていないと言えるのは取引の全体を知る層だけ)）。照会で「確定した」と分かっても、記録は欠けたままである。記録を埋めるために、業務操作を送り直さない。

Sinkが失敗すると、効果の前の記録も後の記録も一緒に保存されない。`CONCERN_RECORD_FAILED`のエラー（`*concern.Error`）は、その記録を`Records`に載せて返す。`commandwrap`で組み込んでも、呼出し側は`errors.As`で取り出し、別の場所へ保存できる。エラーの文面には含めない。

ただし、**取り戻せるのは、エラーを受け取った呼出し側が動いている間だけである。** 答えを返す前にプロセスが止まれば失われる。宣言した更新のHTTPの入口は、記録を応答にもログにも出さない。入口まで戻ってからでは取り出せないので、`command.Invoker`か`commandwrap.Executor`を包むHostの部品で取り出して保存する。Sinkが成功したときと、必須でない記録だけが残せなかったときは、`commandwrap`は記録を返さない。

そのため、記録がどこまで要るかで、置き場所を選ぶ。

| 要ること | 置き方 | 残る限界 |
| --- | --- | --- |
| 欠けたことが、後から分かればよい | 監査を`before-effect`にも置き、そのHandlerが自分で保存する。「試みた」記録だけがあり、結果の記録がない操作を探して照会する | 「試みた」は確定の証拠ではない。拒否やRollbackでも残る |
| 確定した保存に、記録が欠けることを許さない | 記録を、保存と同じ取引の中で書く。記録を書けなければ、保存も確定しない。`effectcommit`の受取記録がこの形である | `after-effect`の監査とSinkでは守れない。`effectcommit`の監査（`Audit`）も取引の外で渡すので、当たらない。拒否した操作の記録は、Rollbackで消えるので別に残す |

| 誤った実装 | 起きること |
| --- | --- |
| 記録が残らなかったので、同じ操作をもう一度送る | 確定した保存が二重になる |
| 照会で「確定した」と分かったので、正常に終わったと扱う | 監査の欠けに、誰も気づかない |
| `before-effect`の監査も、Sinkだけに任せる | Sinkが失敗し、呼出し側も止まると、試みたことも残らない |
| 残せなかった記録を、エラーに載せずに捨てる | 呼出し側が動いていても、保存し直せない（`TestTheAdapterMapsANewRecordsSinkIntoACommandFailureWhenTheEffectMayExist`） |
| 残せなかった記録を、HTTPの応答かHostのログに出す | 業務の値が、読む権限のない人に見える（`TestTheHostKeepsAnUnstoredRecordInside`） |

どの操作に「欠けることを許さない」を求めるかは、操作ごとの要求で決める。ここでは決めない。

## 4. 既存機能への適用

| 既存境界 | 適用方法 | 残るOwner |
| --- | --- | --- |
| `command.Invoker`（認可必須・期間・取引・記録・永続観測） | `commandwrap.Executor`（認可・期間検査の後に取引を開く。必須記録+Sink欠落は実行前に拒否）、`commandwrap.WrapInvoker`（既存合成の外側にGuard/Observerのみ。認可宣言・取引宣言・必須記録+Sink欠落を拒否）、`commandwrap.Compose`（認可宣言・二重取引・取引不在・必須記録+Sink欠落を組成時に拒否） | 認可・期間・取引・記録の正本は`internal/command`。第二の判定/取引を作らない |
| `hook.Implementation`／`hook.Runner` | `hookwrap`（Caller転送、必須記録+未Sink拒否、認可宣言拒否、宣言済み結末名への拒否写像） | 位相・scope・宣言された能力呼出しは`internal/hook`。写像で語彙を広げない |
| 読取境界（取引を持たない） | 汎用`Engine.Run`の`Base`として包む（参照ツールの`-read`） | 認可・可視範囲はその境界のOwner（現状は未接続） |
| 認証・認可 | `securityguard`（既存`security.authenticate`／`security.authorize`の`capabilityinvoke.Adapter`へ判断を委譲）。参照ツール`-read`は両Adapterを実fixtureで同時に使い、viewerのbrowse許可・execute拒否を実Adapterの判断で示す | 判定・現在GrantはHost/Adapter。主体の真正性と提示経路はHost/認証層。値の漏出防止はHandler側 |
| 記録 | `sinkjsonl`（既存`internal/jsonl`の追記・再読規則を再利用） | 記録の意味は各Owner。行は証拠であり意味ではない |
| 通知 | `notifyoutbox`（意図をJSON Linesへ記録し、`not-attempted`と書く） | 実際の配送・ACK・再送・宛先資格は未実装（Outbox ConsumerのOwner未定） |
| 計測 | `Record.Counts`／`Record.DurationMS`（貢献が報告する数値とハンドラ所要時間のみ） | 外部計測（OTel等）への送出は未実装。**`DurationMS`／`Counts`からProvider/SQL実行計画・行数/bytes・cold/warm・queue/tail・エンドツーエンド遅延・CPU/RSS/IO・Effect適用・業務成功を導出しない**。`DurationMS`は同一操作・同一境界の反復比較に限る（性能予測側との接続整理 [#8009](https://github.com/hat47x/tei-platform/issues/8009)）。`DurationMS`は貢献のハンドラの所要時間で、[#6082](https://github.com/hat47x/tei-platform/issues/6082) の2026-12-12の判断が求める時間（受付から結果まで（commitを含む）の経過時間と部品の処理時間の別、始点と終点の時刻）ではない。その表示は未実装 |
| 取引 | `pgunit`（実`database/sql`トランザクション、`ContextTransaction`で保護対象へ同一`*sql.Tx`を文脈で渡す） | 分離レベル・並行制御・取引外書き込みの検出は未実装。`Result.OperationTransaction`は「渡された」事実のみ |

## 5. 実PostgreSQLの取引（現在地）

CIの[実PostgreSQLスイート](../../.github/workflows/tei-postgres-unrun-suites-ci.yml)が専用DB`tei_concern_e2e`で次を独立した2本目の接続から確かめる。ローカルでも使い捨てクラスタで実測済み。

| シナリオ | 期待 |
| --- | --- |
| Commit | 独立接続が確定行を見る |
| 操作失敗→Rollback | 独立接続が0行を見る |
| 必須Guard拒否 | 取引は開かず（Begin 0回）、行0 |
| Commit後の必須Observer失敗 | 行は残り、`CONCERN_OBSERVER_FAILED`/`LookupFirst`、効果不明でない |
| 取引を宣言しない計画 | 操作自身が「取引が渡されていない」として拒否する |
| **全7関心の同時適用（capstone）** | 既存`command.Invoker`に認証Guard→検査Guard→実PostgreSQL取引→監査(jsonl)→通知(outbox)→計測を同時適用。独立接続で確定行を見、監査ファイルとoutboxを読む。認証拒否では取引開始0回・行0・outbox 0。必須監査記録の保存失敗でもCommit済みの行は残り、`CONCERN_RECORD_FAILED`が原因鎖に残る |

## 6. 受入差分（既存Ownerへの引渡し候補）

新しいExpected正本は作らず、[#1180](https://github.com/hat47x/tei-platform/issues/1180)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ差分候補として渡す。

- 同じ計画で、Guardが効果前に止まる場合／ObserverがCommit後に失敗する場合の**記録と失敗分類**が混ざらないこと
- 効果不明の失敗が任意貢献でも停止し、無条件再送を招かないこと
- 必須記録のSink失敗が、元の業務拒否の`Kind`に読み替えられないこと
- 取引が渡されない操作が黙って成功しないこと
- 認可宣言・二重取引の組成が拒否され、第二Authority/二重Commitが起きないこと
- フック位相の拒否が、宣言済み結末名の範囲を超えて写像されないこと
- 通知の`not-attempted`が`sent`/`acknowledged`と混同されないこと

これらは設計候補であり、Ownerの意味受理や製品合格を意味しない。

## 7. 限界（自己申告）

- 実PostgreSQLで観測したのは**行の可視性のみ**。Commitの耐久性（電源断・fsync）、分離レベル、制約執行、RLS、分散取引、並行書込み・行ロックは未観測
- 取引に参加しない操作（自分のpoolで書く操作）は検出できず、Commit済みとして報告し得る
- 通知はoutboxへの記録まで。実配送・ACK・再送・宛先/本文の開示資格は未接続
- 外部計測への送出は未接続。計測は`Record.Counts`/`DurationMS`まで
- 製品`tei`CLIの通常入口への組込みは未接続。適用はアダプタの試験範囲と参照ツール
- **宣言した更新を通常起動するHostにも、組み込んでいない。** このHostの保存では、3.1の失敗（`CONCERN_RECORD_FAILED`）は起きない。監査を残す処理そのものがないためで、記録が守られているからではない
  - `NewHost`は、監査の処理（`Dependencies.Audit`）を渡さないと組立てを拒否する。しかし通常起動は空の関数を渡すので、検査を通ったまま記録は捨てられる。「渡したか」の検査は、「残るか」の証拠にならない
  - 空でない関数を渡しても、`AuditRecord`が持つのは経路・操作・段階・HTTPの状態・認証元だけである。だれが、どの対象を変えたかは分からない
  - 監査が業務で必須の操作を、この入口で断る手段もまだない。必須かどうかの宣言と、失敗したときに止めるかは[#5880](https://github.com/hat47x/tei-platform/issues/5880)で決める
- 認証・認可の実判定は`reference/legacy-auth`の合成fixtureによる参照実装のみ
- 実PostgreSQLの**限定試験**（行の可視性）と、製品経路での実DB取引参加（未接続）を区別する。限定試験は合成・CIの専用DBで動くが、製品結線・分離レベル・並行制御・取引外書き込み検出は未確認
- **責任境界**: `Result`は宣言入力を基盤が載せない（Readsの直接非保持は基盤の責務）が、Handlerが`Observation.Message`／`Code`／返したエラーの文言へ書いた内容はRecordへ記録される。基盤はSecretを検出・除去しないため、**Handler（その内容のOwner）が秘密を載せない責任**を持つ
- CI証拠: 初版統合の main 健全性 run [48276287235](https://github.com/hat47x/tei-platform/actions/runs/48276287235) は commit `0061963f9` で success。補強の統合（merge `c004a3f4a`）では main 健全性 run [48364184111](https://github.com/hat47x/tei-platform/actions/runs/48364184111) と実PostgreSQL run [48364184802](https://github.com/hat47x/tei-platform/actions/runs/48364184802) が success（回帰試験は名前指定ステップと repository-health の `go test ./...` の双方で実行）。
- 長寿命Serverの世代切替時の結線再検証、性能・並行性、Windows実機は未確認

## 8. 統合後Owner Proxy Review（2026-12-09）への補強

統合後の独立レビュー（#1119のコメント）が指摘したR1〜R7を、対象SHA `0061963f9` と現mainで独立に確認し、次を補強した（詳細は #1119 のコメント）。

| ID | 指摘 | 対応 |
| --- | --- | --- |
| R1(P0) | `Compose`が認可宣言を拒否せず第二Authorityを許す | `CONCERN_AUTHORIZATION_CONFLICT`を`Compose`でも拒否 |
| R2(P0) | Required記録+SinkなしでCommand合成が記録を落とす | `Executor`／`WrapInvoker`／`Compose`が`CONCERN_RECORD_SINK_UNAVAILABLE`で拒否（hookwrapと同じ責任境界） |
| R3(P0) | 未分類+未宣言Delivery、securityguardの不確実性消失 | 未分類の失敗は効果不明のまま停止。securityguardはadapter失敗の`LookupFirst`／効果不明を引き継ぐ |
| R4(P1) | 型付きnil Handler、取引を返さないBegin、hookの文脈破棄 | 宣言時・Begin直後で拒否。hookwrapはEngineが渡すcontextを本体へ転送 |
| R5(P1) | 非空Plan+Baseなしで記録が空 | 全貢献の`not-reached`記録を返しSinkへ渡す |
| R6(P1) | Observerの不確実な業務拒否Kind、秘密の責任境界 | 効果不明でもObserver失敗は技術的失敗。HandlerがMessage/errorへ書いた内容はHandlerの責任（§7） |
| R7(P2) | 文書と実装・CIの整合 | 本文書とREADMEの状態・保証範囲を更新（§7・§8） |

再レビュー（2026-12-09、PR #8149コメント）で反証された境界を追加で閉じた。

| ID | 指摘 | 対応 |
| --- | --- | --- |
| B1(P0) | 型付きnil Sinkが通常nil判定をすり抜け、EngineがEmitをskipするため必須記録が消える | Command 3経路と`hookwrap.New`が型付きnil Sinkを`CONCERN_RECORD_SINK_UNAVAILABLE`で拒否（Engine直呼びはResult返却契約として区別） |
| B2(P0) | `commandwrap.UnitOfWork`がnil/型付きnil取引を非nil wrapperに隠し、EngineのBegin実在検査を迂回してCommitでpanicし得る | `Next`と`Begin`戻り値のnil/型付きnilを拒否（wrapperのCommit/Rollbackも防御）。Base/Commit/Rollback=0を試験 |
| B2-2 | hookwrapのexported構造体の直接構築が`New`の検査を迂回できる | 実行経路でも同じ検査（本体・認可・必須記録+Sink）を適用 |
| B2-3 | `ContextTransaction`がnil contextを返しても参加済みと報告しない | 元contextで続行し`OperationTransaction=false`を試験で固定（参加済みとは報告しない。旧版でも成立する契約pin） |
| B3 | securityguardの未分類adapter失敗が任意Guardでwarnへ流れ得る | 効果不明・LookupFirstとしてfail-closed（任意Guardは停止） |

回帰試験は`internal/concern/*_proxyreview_test.go`、`commandwrap/proxyreview_test.go`・`boundary_nil_test.go`、`hookwrap/proxyreview_test.go`・`boundary_nil_test.go`、`securityguard/proxyreview_test.go`・`boundary_nil_test.go`、`engine_boundary_nil_test.go`に置く。

**製品結線前のOwner判断候補（[#8328](https://github.com/hat47x/tei-platform/issues/8328) F6/F7。本節は判断を確定しない）**

- **F6 型付きnil context**: `Engine.Run` の文脈束縛（`bound != nil`）は通常nilのcontextだけを排除し、型付きnil contextは `OperationTransaction=true` になり得る。候補は (a) 取引参加必須の境界では `isNilValue(bound)` も拒否してfail-closed、(b) 現行どおり契約pin（参加済みと報告しない契約を文書化）の二つ。通常nil時の既存契約（元contextで続行、`OperationTransaction=false`）は変更しない。採用はOwnerが決め、決定後に試験を固定する。
- **F7 手組み`command.Invoker`の迂回**: `Compose` の認可・二重取引検査は、手組みで `command.Invoker{Executor: Executor{...}, UnitOfWork: ...}` を構築すると通らない（既存docに明記）。製品接続では検査済みの合成経路（`Compose`/`WrapInvoker`）を標準とするか、既存境界（#8018のAuthorizer責任）で検証する方法をOwnerが明記する。この判断のために第二正本や新しいRunnerを作らない。B1の旧版反例は合成3経路を個別の試験で観測する。

## 9. 未決事項

1. 製品経路で関心計画を**どこから宣言するか**（既存のHook宣言に相乗りするか、Plugin ManifestにContributionsを持たせるか）。この決定まで、製品CLIへの組込みは行わない。
2. 通知OutboxのConsumer（配送器・ACK・再送・宛先/開示資格）のOwner。
3. 計測の外部送出形式（OpenTelemetry互換へ対応付けるか、JSONL記録に留めるか）。
4. 分離レベル・並行制御・取引外書き込み検出の要求水準。
