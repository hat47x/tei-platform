# ADR-0049: DBの移行をSourceの版と生成したmigrateに一本化し、deployment-*の状態機械を外す

- 状態: 提案中
- 日付: 2026-12-09
- 関連Issue: #7154（2026-12-05の判断3、2026-12-07の判断の更新1-5）、#7160（判断3）、#7153（判断2）
- 置き換える範囲: [ADR-0003](0003-reference-fixtures.md)のうち、Durable Runの開始状態と、deploymentの観測fixtureにかかわる部分。詳しくは「既存ADRとの関係」に書きます。

## 背景

TEIの開発の一巡は、生成、build、DBの移行、開発サーバでの起動です。移行には、判断が二か所に分かれる問題と、適用器が複数ある問題があります。origin/main `f8378a60f`（2026-12-09）で確かめた事実は次のとおりです。

- 移行を表すものが二つあります。`plan-migration`の計画（JSON）と、Sourceに宣言した版（`reference/workspace/databases/sales-core/migrations/20260826_001/migration.tei`）です。`docs/first-change.md:288`は前者を正本とし、`plan/design/CLI_FIRST_INTERFACE_DESIGN.md:275-276`は両方を「正本」と書きます。空のDBは`desired-schema`の出力を`psql`へ流して作ります（`docs/first-change.md:50`）。
- 適用器がTEIの中に三つあります。`tei migration-apply`の計画の経路（`cmd/tei/cli_migration_apply.go`）、同じコマンドの宣言の経路（`cmd/tei/cli_migration_apply_declared.go:28`）、`tools/reference-order-data-realization/schema.go:242`です。生成したアプリには移行の手段がありません。
- 計画の経路は文を一つずつ自動コミットで実行します（`cli_migration_apply.go:196-204`）。そのため、失敗時に`databaseChanged`で「一部適用」を報告します（同`:227`、`docs/first-change.md:286`）。宣言の経路は版と履歴の記録を一つのトランザクションで実行します（`cli_migration_apply_declared.go:104-131`）。`lock_timeout`を付けるトランザクションは`schema.go:192-211`にだけあります。
- 観測の指紋を求める関数が二つあります（`cli_migration_apply.go:308`、`schema.go:61`）。計画は`BasedOnActualFingerprint`を持ちますが（`internal/database/migration/plan.go:36`）、適用はそれと比べません。`ApplyPostgresWithFreshObservation`（`internal/database/migration/postgres_apply.go:33-67`）は計画の差分を新しい観測で描き直して比べるだけで、手で足した表や列は見つけません。
- Sourceの版の構文は`database`、`parent`、`recovery`と、`schema`／`data`／`verify`のSQLブロックだけを受け付けます（`internal/syntax/parser.go:889-941`）。指紋の欄も、トランザクションの外で実行する宣言もありません。`plan-migration -plan-source`は版を書けますが、指紋を落とし（`internal/database/migration/source.go:24-69`）、既存のファイルを上書きします（`cmd/tei/main.go:1668`）。
- `verify`のSQLは他の文と同じく実行されるだけです（`internal/database/migration/declared_apply.go:65-82`）。`20260826_001`の`SELECT COUNT(*)`（`migration.tei:16-20`）は、違反があっても失敗しません。
- 破壊的かどうかは、SQLの文字列に`DROP `などが含まれるかで決めています（`cli_migration_apply.go:273-287`、`cli_migration_apply_declared.go:168-181`）。
- 接続先は`-dsn`で受け取り、`-confirm`は計画のDB名と打った文字列を比べるだけです（`cli_migration_apply.go:325`、`:328`、`:138`）。instanceのIDは`postgres`に固定しています（同`:180-184`）。`reference/workspace/environments/development/environment.tei`の`database-instance`（`:7`）と`database-credential`（`:32`）は読みません。
- `deployment-*`は13のコマンドです（`cmd/tei/cli_commands.go:33-45`）。durable runの状態機械（`internal/deployment/durable`）と`internal/deploystatus`はpaused、needs-recoveryなどの状態を持ちます。`migration-provider.tei:2`は`tool atlas`で、developmentの`environment.tei`はatlas用のexecutor（`:21`）、grant（`:36-38`）、lease-policy（`:40`）と、ほかの`deployment-executor`（`:22-25`）を宣言します。productionの`environment.tei`も同じ宣言を持ちます。

## 決定

### 1. 移行の正本はSourceの版だけにする

移行の判断は`databases/<db>/migrations/<version>/migration.tei`の版にだけ書きます。`plan-migration`は観測との差分から、この版を作業ツリーに書きます。同じ版がすでにあればエラーにし、上書きしません。書かれた版は普通のSourceのファイルなので、人が読んで直し、commitします。適用の入力は版の列と履歴表で、計画のJSONは適用の入力にしません。

空のDBもmigrateで作ります。最初の版は、空の観測に対する`plan-migration`の出力です。履歴が空なら最初の版から順に適用します。履歴がないのに表があるDBはエラーにします。`desired-schema`を`psql`へ流す手順は消します。

`verify`の合否は言語の定義に一度だけ書きます。「行を返したら違反」とします。`20260826_001`の`verify`は違反の行を返す形に直します。

### 2. 適用の本体は一つにする

版の列と履歴表を扱う本体を`internal/database/migration`に一つだけ置きます。履歴表の形もここに一か所だけ置き、生成したアプリとTEIのnativeの`HistoryReader`（`internal/database/migration/history_provider.go:13`）が同じ定義を読みます。

- 生成器は、この本体を読みやすい標準部品として、生成したアプリの`migrate`に出します。生成した`migrate`はTEIをimportしないので、TEIを外しても残ります。そのため標準部品には、版の列と履歴表の扱いに加えて、観測、指紋の関数（決定3）、適用後の比較に使うdesired schemaを含めます。
- `tei migration-apply`は、同じ本体を呼ぶ開発用の入口として残します。開発DBへの適用はIDEの開発ツールの範囲だからです。二つ目の適用器は持ちません。
- `tools/reference-order-data-realization`の適用の経路は消します。
- migrateは、適用前に履歴を照合します。Sourceにない版や、`migration.Fingerprint`が食い違う版があれば、何も適用せずにエラーで止まります。適用済みの版は飛ばすので、再実行しても結果は同じです。
- `query`と`command`は移行しません。未適用の版があれば、migrateを実行するよう伝えるエラーで止まります。
- すべての版を適用した後に観測し直し、desired schemaと比べます（`internal/database/migration/plan.go:46`の`verify`の段と同じ検査です）。
- `migration-provider.tei`の`tool`は`native`にします。

### 3. ドリフトの検査は一つにする

版が持つ指紋と、適用の直前の観測の指紋を比べます。合わなければ何も実行せずに止めます。指紋は`internal/database/migration`の一つの関数で求め、計画と適用の両方がそれを使います。`plan-migration`は、版に`based-on "<指紋>"`の行を書きます。

`migration.Fingerprint`による履歴との照合は、版の中身が変わっていないかの検査として残します。`ApplyPostgresWithFreshObservation`の描き直しの照合は、破壊的な操作の前提を確かめる検査として本体に残します（ADR-0027）。これをドリフトの検査とは呼びません。

### 4. 一つの版を一つのトランザクションで実行する

一つの版の文と、履歴表への記録を、同じトランザクションで実行します。既定で`SET LOCAL lock_timeout`を付けます。失敗したらrollbackし、結果は「DBは変わっていない」というエラーだけにします。`databaseChanged`と「一部の可能性あり」の報告は消します。

トランザクションに入れられない文は、その文だけの版に分け、Sourceで明示したときだけトランザクションの外で実行します。構文は本ADRの決定6で決めます。

### 5. 接続先はAliasから導いた鍵で受け取る

接続先と資格情報の鍵は、#7160 判断3のとおり、Applicationの`DatabaseRequirement.Alias`から導きます。#7153 判断2の開発サーバのDSNも同じ鍵を使います。

- 生成した`migrate`は鍵の名前だけを持ち、値は持ちません（ADR-0007）。
- 鍵へ値を入れるのは開発サーバの起動の手順で、`tei migration-apply`もその一つです。値は、environmentの`database-instance`と`resource secret database-credential`から入れます。
- 接続した後に`current_database()`をinstanceの宣言と照合し、合わなければエラーにします。
- `-dsn`と`-confirm`は消します。
- 破壊的かどうかは、差分の種別から一か所で決めます。SQLの文字列の走査は消します。

### 6. 本ADRで決めること

次の二つは、#7154の判断の更新3と4がADRに任せたものです。本ADRで決めます。決定3の指紋の欄の構文（`based-on "<指紋>"`の一行）も本ADRで決めたものです。

**(a) 指紋のない版。** `20260826_001`のように人が手で書いた版は、`based-on`を持たなくてかまいません。migrateは、その版についてだけ適用の直前のドリフトの検査をせずに適用します。

理由：手で書いた版には、もとにした観測がありません。欄を必須にすると、人はツールが観測していない指紋を書き写すことになり、同じ事実が二か所にできます。欄がなければ検査もない、という形にすれば、新しい状態を足さずに済みます。ほかの検査は残ります。履歴との照合、`verify`、全版の適用後のdesired schemaとの比較です。

**(b) トランザクションの外で実行する宣言。** 版の中に`transaction none`の行を書きます。`recovery`と同じく、版全体にかかる一行です。

```tei
migration 20261210_001 {
    database sales_core
    recovery forward-fix
    transaction none

    schema sql postgres {
        CREATE INDEX CONCURRENTLY orders_created_idx ON public.orders (created_at);
    }
}
```

- `transaction none`の版は、文を一つだけ持てます。二つ以上の文や`verify`ブロックがあれば、`tei validate`のエラーにします。
- `transaction`の行に書ける値は`none`だけです。行がなければ、決定4のとおり一つのトランザクションで実行します。
- どの文がトランザクションに入れられないかは、DB providerの標準部品が決めます（ADR-0015の、SQLの文法をproviderに置く判断に沿います）。そうした文を`transaction none`のない版に書くと、`tei validate`と生成の両方でエラーにします。逆に、`transaction none`の版の文がトランザクションに入れられる文でも、エラーにはしません。providerの一覧に漏れた文も、人が明示すれば実行できるようにするためです。
- 実行は、文をトランザクションの外で実行し、成功したら履歴の記録を別のトランザクションで書きます。`lock_timeout`はセッションに同じ既定値を付けます。
- 文が失敗したら、何も記録せずにエラーで止まります。エラーは版のIDを名指し、その文の効果がDBに残った可能性があると伝えます。新しい状態は記録しません。次のmigrateは同じ版を実行し直し、DBのエラーで止まれば、人がDBを直します。

理由：Sourceを読めば、どの版がトランザクションの外で動くかが分かります。生成したコードも、同じ一行から分岐するだけなので読みやすいままです。状態を足さず、失敗はDB自身のエラーと履歴の照合に任せます。

### 7. deployment-*の範囲（#7154 判断3）

残すものは次のとおりです。

- releaseの意味の宣言（ApplicationRelease、DatabaseRelease、SolutionRelease）
- そこから順序を導く読み取り専用の`solution-release-graph`
- 観測と照合する`database-reconcile`と`plan-migration`

消すものは次のとおりです。

- `deployment-*`の13のコマンドと、`cmd/tei/main.go`のそのcase、`cmd/tei/cli_deployment_status.go`
- `internal/deployment/durable`、`internal/deploystatus`、`internal/deployment/evidence`と、`internal/plugin/runtime/adapters.go:122`のdurableへの依存
- developmentとproductionのenvironmentの`deployment-executor`、`evidence-provider`、grant、lease-policy、読む側のないresource。`observation-provider`は、残るコマンドが読んでいなければ消します。
- `reference/order_rollout.durable-run.m0.21.start.json`と`reference/observed/production*.deployment-state.json`。残すコマンドの試験が観測を要るなら、最小の観測に置き換えます。

読む側と宣言は同じPRで消します。消した構文は`tei validate`のエラーにします。本番のrollout、canary、traffic-shift、leaseは、SIerの既存のCI/CDとジョブ運用に任せます。開発サーバへの配備は、生成、build、migrate、起動の明示の手順と、migrateの再実行で足ります。

evidence-providerの役割と、消すことになった場合のobservation-providerの役割をプラグインから外すのは、契約の破壊的変更です。参照のbundle（`tei.reference.providers`）のメジャーバージョンを上げます。

設定の欠けと失敗を分ける考え（`internal/deploystatus`）は、生成した`migrate`と起動の終了コードとメッセージに引き継ぎます。宣言や環境変数の欠けと、DB側の失敗を区別します。

消すまで、`internal/deployment`、`internal/deploystatus`、`cli_deployment_*`には機能を足しません。判断の後に入った`internal/deploystatus/pins.go`と`deployment-status -plugin-lock`（`e6f6cea61`）も消す対象です。`migration-apply`の計画のJSONの入力と`-confirm`にも足しません。

## 既存ADRとの関係

- **ADR-0003（一部を置き換え）**：置き換えるのは、Reference artifactの一覧のうち`reference/observed/production.deployment-state.json`、`reference/observed/production.canary.deployment-state.json`、`reference/order_rollout.durable-run.m0.21.start.json`の三つと、それを説明する部分です。#7154 判断3がADR-0003について名指すのはcanaryのfixtureだけですが、同じ判断が`production*.deployment-state.json`の両方を消すため、`production.deployment-state.json`も含めます。具体的には、背景の`tools/reference-deployment-attempt`の段落、判断の節のDurable Runの開始状態とobserved state 2件の段落、「Goldenとして保持するもの」のDurable Runの段落と`m0.21`の段落、「観測fixtureとして保持するもの」の節、影響の節の`tools/reference-deployment-attempt`の出力の段落です。`reference/world.json`と`reference/workspace/.tei/plugin-lock.json`のgolden、CIで作り直して差分をレビューする原則、artifactを選ぶ基準は残します。
- **ADR-0007（補う）**：ADR-0007はmigration executorを決めないとしていました。本ADRはその適用の本体を決めます。DSNと資格情報をartifactへ保存しない判断は、決定5でそのまま守ります。
- **ADR-0015（補う）**：トランザクションに入れられない文の判定をproviderの標準部品に置きます。SQLの文法をproviderに置く判断を広げるもので、置き換えません。
- **ADR-0027（変えない）**：破壊的な操作の前に新しい観測で確かめる検査は、適用の本体に残します。
- **ADR-0005、ADR-0045（変えない）**：ADR-0005のDurable Invocationは`internal/plugin/runtime`の実行の監督で、本ADRが消すdeploymentのdurable runとは別のものです。ADR-0045の証拠は生成器と生成物のもので、evidence-providerとは別のものです。

## 結果

- 移行の判断はSourceの版の一か所にあり、`plan-migration`はそれを書く道具になります。適用の本体も一つになり、開発DBへの適用と生成したアプリの`migrate`が同じ規則で動きます。
- 生成したアプリは、TEIなしで空のDBから最新の版まで移行できます。
- 「一部適用」の報告と、deploymentのpaused、needs-recoveryなどの状態がなくなります。トランザクションの外の版の失敗は、DBのエラーと履歴の照合で扱います。
- 文書の修正と実装の順は#7154に従います。

## 見直す条件

- 最初のSIerの採用先が、DBの変更を既存の版付き移行ツールでしか許さないと分かったとき。`migration-provider`の`tool`を変え、そのツールの版付きディレクトリを出す生成器プラグインを標準の部品に加えます。
- 最初のSIerの採用先が、rolloutの順序の管理をTEIの生成物として求めたとき。状態機械は戻さず、releaseの順序を既存ツールのパイプラインやジョブネットの定義へ出す生成器プラグインで足りるかを先に確かめます。
