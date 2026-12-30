# `internal/concern` — 横断関心の型付き貢献

このパッケージは、認証・認可・検査・監査・通知・計測・トランザクションを、既存の境界へ**透過的に**適用するための共通契約を持つ。万能な割込み基盤ではない。

## 位置づけ

[横断Plugin設計 §25](../../plan/design/PLUGIN_ROLE_COMPOSITION_AND_STUDIO_REENTRY_2026-11.md)の原則に従う。この実装の契約・受入引渡し・限界は[横断関心チェーン設計](../../plan/design/CROSS_CUTTING_CONCERN_CHAIN_2026-12.md)にまとめてある。

- 新しいRunner・第二のAuthority・Global Interceptorを作らない
- 既存Ownerが公開した接続点（join point）への型付き貢献として扱う
- Plugin Packageは配布単位、貢献は設計・検収単位

このパッケージは**何も認証・認可・検査・記録・送出・計測・取引しない**。宣言の形を検証し、決めた順序で1回だけ適用し、何を決めたか・何を観測したか・何を確認できなかったかを記録として返す。意味の正本は各Ownerに残る。

## 語彙

| 語 | 値 | 意味 |
| --- | --- | --- |
| Kind | `authentication` `authorization` `inspection` `audit` `notification` `metrics` `transaction` | 関心の種類。閉じた語彙 |
| JoinPoint | `before-effect` `transaction` `after-effect` | 適用位置。既存境界が公開する接続点 |
| Role | `guard` `observer` `boundary` | 何を決めてよいか |
| Delivery | `not-attempted` `sent` `acknowledged` `unknown` | 通知の受領状態。`sent` と `acknowledged` は別 |
| Status | `applied` `warned` `refused` `failed` `skipped-unresolved` `not-reached` | 記録ごとの結果 |

`Kind`・`JoinPoint`・`Role` の組合せは`Resolve`が閉じて検証する。通知を`before-effect`に置く、認可を`after-effect`に置く、取引以外を境界に置く、といった組合せは拒否する。宣言できて走らない定義（D-9）を作らないため。

## 順序・失敗・取引

1. `before-effect`の貢献（Guard）を宣言順で実行する。必須Guardの失敗は**効果の前**に止める。任意Guardを警告として継続できるのは、**分類済みで効果不明でない失敗**だけ。効果不明の失敗と未分類のエラーは、任意でも停止する（同じ効果の二度適用と、落ちた検査を「通した」と記録することを避ける）。
2. 計画が`transaction`を宣言していれば、まず境界の前提検査（取引contributionsのHandler）を実行し、その後に取引を開く。取引は任意指定できず（`CONCERN_TRANSACTION_OPTIONAL`）、`UnitOfWork`未設定なら**どのGuardよりも前に**拒否する（宣言を不活性にしない）。取引は1操作に1つだけ。
3. 保護対象の操作を**ちょうど1回**実行する。貢献には操作を実行する手段を渡さない。`UnitOfWork.Begin`が取引を返さない場合（nil・型付きnil）は、宣言した境界を守れないため**操作の前に**拒否する。取引が`ContextTransaction`として返すcontextがnil・型付きnilの場合は、束縛したと報告せず（`OperationTransaction=false`）元のcontextで操作を実行する。
4. 取引をCommitする。Commit失敗は効果不明として記録し、Observerを`skipped-unresolved`にする。
5. `after-effect`の貢献（Observer）を宣言順で実行する。Observerは確定済みの効果を書き換えられない。任意Observerを警告として継続できるのは分類済みで効果不明でない失敗だけ。効果不明の失敗は`CONCERN_OBSERVER_UNRESOLVED`で停止し、未分類のエラーも停止する（同じ観測を二度送らない）。
6. 記録をSinkへ渡す。記録は必ず`Result.Records`として呼出し側へも返る（全貢献ぶん・未実行含む）。`Sink`を設定した場合、必須（`Required`）の記録を保存できなければ成功扱いにせず`CONCERN_RECORD_FAILED`を返す。保存できなかった記録は、そのエラー（`*concern.Error`）の`Records`にも載る。操作が走った後の失敗は常に`LookupFirst`で返し、Commitを観測していなければ効果不明として扱う。

宣言の検証は型付きnilのHandlerも拒否する（`CONCERN_HANDLER_REQUIRED`）。nilのまま通すと実行時にpanicするため。保護対象が無い場合も、非空Planなら全貢献の`not-reached`記録を返しSinkへ渡す（「動かなかった」を「何もしなかった」と報告しない）。

失敗は既存の[`failure`](../failure)契約で分類する。Guardの失敗は分類済みならその`Kind`・再試行方針・効果不明マーカーを保つ。分類の無いエラーは技術的失敗であって、業務拒否ではない。必須Observerの失敗はCommit後に`LookupFirst`で返す（再送は効果を二重にする）。**Observerの失敗は、報告された`Kind`が業務拒否でも`TechnicalFailure`として返す**（効果不明の有無を問わず、業務拒否の`Kind`は引き継がない）。効果が確定した後に下された拒否は、実行済みの仕事を拒否したことにはならないため。`LookupFirst`の射程は**その観測（通知のACK・監査書込み）の照会**であり、保護対象の操作を再送してよいという意味ではない（操作側の再送禁止は既存のlifecycleが持つ）。

## 既存機能への適用

`internal/concern/commandwrap`が、既存の`command.Executor`／`command.UnitOfWork`を変更せずに包む。

```go
plan, err := concern.Resolve([]concern.Contribution{ /* 宣言 */ })
invoke := commandwrap.WrapInvoker(existingCommandInvoker, concern.Engine{Plan: plan})
```

`Compose`は`Executor`合成の検査経路である。認可を宣言する計画（`CONCERN_AUTHORIZATION_CONFLICT`）と、取引を宣言する計画で内側の`command.Invoker`が取引を持つ場合（二重取引）・エンジン側`UnitOfWork`が無い場合を**組成時に**拒否する。`Executor`と`WrapInvoker`は、必須記録（`Required`）を宣言した計画でSinkが無ければ`CONCERN_RECORD_SINK_UNAVAILABLE`で拒否する（Command合成は記録の返却経路を持たず、必須記録を落とすため）。手組みの`command.Invoker{Executor: Executor{...}, UnitOfWork: ...}`はこれらの検査を通らない。

`WrapInvoker`は既存の`command.Invoker`の認可・期間・記録・永続観測をそのまま残す。認可を宣言する計画は`WrapInvoker`では受け付けない（`CONCERN_AUTHORIZATION_CONFLICT`）。境界が既に認可判断を持つため、外側の認可Guardは第二のAuthorityになる。取引を宣言する計画も受け付けない（`CONCERN_TRANSACTION_CONFLICT`）。境界が取引を持つ場合は二重になり、持たない場合は認可より前に`Begin`してしまうため。取引を含む計画は`Executor`合成を使い、認可・期間検査の後に取引を開く。既存の実装・呼出し側は変更しない。

`command`以外の境界（読取り経路など）にも`concern.Engine.Run`の`Base`として包める。接続点の所有と現在のGrantは、その境界のOwnerが決める。

`internal/concern/hookwrap`は、既存の`hook.Implementation`（宣言済みフック本体）を変更せず包む。Engineが取引を文脈へ束縛した場合は、そのcontextをフック本体へ渡す（渡さないと取引を宣言しても本体が取引に参加しない）。フック契約は記録を返さないため、必須記録のある計画でSinkが無ければ`New`が拒否する（必須記録を黙って落とさない）。認可を宣言する計画も拒否する（`CONCERN_AUTHORIZATION_CONFLICT`）。フック位相は認可判断を持たないため、そこへ第二の認可Guardを置かない。`RefusalOutcome`を設定すると、**分類済みで効果不明でないGuard拒否（`CONCERN_GUARD_REFUSED`）だけ**を宣言済みの`hook.NotSatisfiedOutcomes`の名前へ写像できる。チェーン自身の設定不備（取引未設定など）は業務結末へ写像しない（語彙外の名前は既存Runnerが拒否し、写像で語彙を広げられない）。効果不明・LookupFirstの拒否は業務結末へ写像せず、失敗のまま返す。`CallingImplementation`のCallerは転送し、実装が持たない場合は`Run`へ落とす。フック位相のGuard拒否は既存`hook.Runner`が`HOOK_REJECTED`で包むため、Commandの結末名（`hook.NotSatisfiedOutcomes`の語彙）へは写らない。これは既存Runnerの契約であり、この基盤は変更しない。

`tools/reference-concern-chain`は、既存`command.Invoker`を変更せず計画を適用したときの記録・失敗・取引をJSONで出す参照ツールである（実DB・実通知・外部計測は未接続）。`-read`は取引を持たない読取境界に同じ基盤を適用する例で、既存境界が包まない場合はGuard拒否のコードと分類がそのまま残ることを示す。読取経路では既存の認証adapter（`legacyauth`）と既存の認可adapter（`legacyauthorization`）を**両方**Guardとして使い、viewerのbrowse許可・execute拒否を実Adapterの判断で示す（subjectはフラグで提示する参照実装）。

`internal/concern/securityguard`は、既存の認証・認可capability adapter（`security.authenticate`／`security.authorize`の`capabilityinvoke.Adapter`）を`concern.Handler`にする。判断はadapterが行い、このパッケージは判定しない。正常な拒否は業務拒否（既定コード`CONCERN_AUTHENTICATION_DENIED`／`CONCERN_AUTHORIZATION_DENIED`）、判断を完了できない場合は技術的失敗（`CONCERN_SECURITY_DECISION_FAILED`）として区別する。adapterの失敗が`failure`契約で効果不明・`LookupFirst`を示す場合は、その不確実性と再試行方針を引き継ぐ（固定値で消さない）。`reference/legacy-auth`のfixtureを使った実Adapterの統合試験がある。

`internal/concern/sinkjsonl`は、記録をJSON Linesへ保存するSinkである。既存の`internal/jsonl`（追記専用・所有者限定のファイルモード・欠損行はエラーで先行行を返す）を再利用し、新しい追記ループを作らない。保存された行は証拠であり意味ではない。

取引が文脈に束縛されたことは`Result.OperationTransaction`に出る。これは「操作に取引が**渡された**」事実であり、「操作がその取引を**使った**」証明ではない。操作が自分のpoolで書いた場合、エンジンはそれを検出できずCommit済みと報告し得る。取引に参加する操作は、取引が渡されないとき自分で拒否する必要がある。

`internal/concern/pgunit`は、実PostgreSQLの取引境界を`concern.UnitOfWork`として提供する。既存の`database/sql`トランザクションをそのまま使い、新しい実行器・再試行・第二の文型を持たない。`ContextTransaction`により保護対象の操作は同じ取引の`*sql.Tx`を文脈から受け取れる（`pgunit.TransactionFromContext`）。取引を宣言しない計画では操作に取引は渡らない。

実PostgreSQLの試験（`TEI_CONCERN_PG_DSN`と`TEI_CONCERN_PG_CONFIRM_ISOLATED`で有効化、CIの`tei-postgres-unrun-suites-ci.yml`が起動する）は次を独立した接続で確かめる。**ローカルでも使い捨てクラスタで実測済み**。

- Commit: 独立接続が確定行を見る
- 操作失敗: Rollback後、独立接続は0行を見る
- 必須Guard拒否: 取引は開かない（Begin回数0）、行0
- Commit後の必須Observer失敗: 行は残り、`CONCERN_OBSERVER_FAILED`/`lookup_first`で返る
- 取引を宣言しない計画: 操作は「取引が渡されていない」として自分で拒否する

`internal/concern/notifyoutbox`は、通知の「意図」をJSON Linesのoutboxへ記録するHandlerである。既存の`internal/jsonl`を再利用し、送信器・再試行・ACK照会は実装しない。記録するDeliveryは`not-attempted`（queue済みで未試行）であり、`sent`や`acknowledged`と書かない。queueの書込み失敗は`CONCERN_OUTBOX_APPEND_FAILED`（技術的失敗・`LookupFirst`・効果不明）として返す。部分追記の可能性があるため、任意の通知でもoutboxを確認せず再queueしない（要求されない限り警告にしない）。

## 限界（自己申告）

- 記録は「貢献が報告したこと」であり、世界が変わった証明ではない
- `Record.DurationMS`／`Record.Counts`を性能値・SLO・Provider/SQL実行計画・行数/bytes・cold/warm・queue/tail・エンドツーエンド遅延・CPU/RSS/IO・Effect適用・業務成功へ昇格させない。`DurationMS`は同一操作・同一境界の反復比較に限る「貢献ハンドラの所要時間」である（性能予測側との接続整理は[#8009](https://github.com/hat47x/tei-platform/issues/8009)）
- Guardが走ったことは、その背後の権限が現在有効である証明ではない
- 通知はoutboxへの記録まで。実配送（SMTP・webhook・ブローカ）、受領ACK、再送、宛先・本文の資格は未接続
- 取引分離レベル・並行書込み・行ロック・複数接続の競合は未観測
- 取引に参加しない操作（自分のpoolで書く操作）を検出できない。
- 実PostgreSQLの**限定試験**は行の可視性を観測する。Commitの耐久性（電源断・fsync）、制約の執行、RLS、分散取引、複数接続の競合は観測していない
- **責任境界**: `Result.Operation`は操作の同一性だけを持ち、宣言入力の値は**基盤が**載せない（Readsの直接非保持は基盤の責務）。一方、Handlerが`Observation.Message`／`Code`／返したエラーの文言へ書いた内容はRecordへ記録される。基盤はSecretを検出・除去しないため、**Handler（その内容のOwner）が秘密を載せない責任**を持つ。
- 計画が宣言していない操作は、その計画の対象ではない。貢献の不在は関心の充足の証拠ではない
- 通知の実配送、計測の外部送出、**製品経路での**実PostgreSQL取引参加は**未接続**。限定された実DB試験（行の可視性）は動くが、製品結線・分離レベル・並行制御・取引外書き込み検出は未確認。試験は合成の入出力で契約を固定する
- 統合：PR [#8001](https://github.com/hat47x/tei-platform/pull/8001)（merge `0061963f9`、main健全性 run [48276287235](https://github.com/hat47x/tei-platform/actions/runs/48276287235) は success）。統合後のOwner Proxy Review（[#1119](https://github.com/hat47x/tei-platform/issues/1119)）の指摘（R1〜R7）と再レビューのB1〜B3に対する補強は、PR [#8149](https://github.com/hat47x/tei-platform/pull/8149) としてmainへ統合済み（merge `c004a3f4a`、統合後のmain健全性 run [48364184111](https://github.com/hat47x/tei-platform/actions/runs/48364184111) と実PostgreSQL run [48364184802](https://github.com/hat47x/tei-platform/actions/runs/48364184802) は success）。残余のフォローアップ（F1〜F8）は [#8328](https://github.com/hat47x/tei-platform/issues/8328) で管理する

## 試験

- `internal/concern`: 宣言の拒否（語彙・順序・取引重複・取引の任意指定、型付きnil Handler）、取引前提検査、取引を返さないBegin（nil・型付きnil）の拒否、取引が返すcontext（通常nil・型付きnil）を束縛と報告しないこと、保護対象なしでも全not-reached記録を返すこと、必須/任意のGuardとObserver、任意Guard・任意Observerの効果不明/未分類での停止、効果不明の伝播、Commit失敗時のRollback失敗、必須記録のSink失敗（記録失敗は独自の技術的失敗としてLookupFirst）、Delivery語彙とその不確実性の継承、Resultが入力値を運ばないこと、時計注入による計測
- `internal/concern/commandwrap`: 既存の`command.Invoker`と`ReferenceAuthorizer`を使った透過適用、Guard拒否が効果と取引の前に来ること、計画を2つの既存Executorへ使い直せること、認可宣言・取引宣言・**必須記録+Sink欠落（通常nil・型付きnil）**の合成拒否（WrapInvoker／Compose／直接Executor）、型付きnil Executorの拒否、**取引adapterがnil/型付きnilの取引をwrapperに隠さないこと**（Begin拒否でBase=0、Commit/Rollbackは拒否により到達不能、wrapperのCommit/Rollbackもnil防御）
- `internal/concern/hookwrap`: 既存フック本体への適用、Caller転送、必須記録のSink必須（通常nil・型付きnil）、認可宣言の拒否、**取引文脈のフック本体への転送**、型付きnil本体の拒否、**Newを経ない直接構築でも実行前に同じ検査**、宣言済み結末名への拒否写像（語彙外は既存Runnerが拒否、効果不明は写像しない）、実`hook.Runner`の位相解決・拒否包み込みのもとでの適用
- `tools/reference-concern-chain`: 既存Command境界の合成を変えずに`Compose`経由で計画を適用した実行結果と、取引を持たない読取境界の適用
- `internal/concern/sinkjsonl`: 追記・再読・欠損行・Engine経由の永続化
- `internal/concern/commandwrap` の capstone: **同一の既存`command.Invoker`に7関心を同時適用**する試験（合成と実PostgreSQL）。認証（既存legacyauth adapter）→検査→取引→監査（jsonl sink）→通知（outbox）→計測。独立接続で確定行を確認し、監査ファイルとoutboxを読み、認証拒否では取引開始0回・行0・outbox 0、必須監査記録の保存失敗でもCommit済みの行は残る（`CONCERN_RECORD_FAILED`を原因鎖に残す）
- `internal/concern/notifyoutbox`:  queue・Deliveryの区別・append失敗・破損行・Engine経由の記録
- `internal/concern/commandwrap`: `Compose`組成検査（二重取引・取引不在）
- `internal/concern/pgunit`: 実PostgreSQL取引のCommit/Rollback/Guard拒否/観測失敗/取引不在の拒否（独立接続で行を照合）
- `internal/concern/securityguard`: 既存`security.authenticate`／`security.authorize` Adapterの委譲（許可・拒否・判断不能・入力投影不能・結果契約不一致）、未分類のadapter失敗を効果不明・LookupFirstとしてfail-closedに扱い任意Guardを警告で通さないこと、Adapter失敗の不確実性引継ぎ、`reference/legacy-auth`fixtureでの実Adapter統合（通常・誤Credential・ロック済みaccount・認可拒否）とEngine合成

```bash
go test ./internal/concern/... ./tools/reference-concern-chain/
go run ./tools/reference-concern-chain
```




