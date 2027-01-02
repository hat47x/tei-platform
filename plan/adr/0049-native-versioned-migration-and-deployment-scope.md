# ADR-0049: DBの移行をSourceの版と生成したmigrateに一本化し、deployment-*の状態機械を外す

- 状態: 採用（2026-12-12、アーキテクトによるオーナー判断の代行。#7154）。条件：決定7の削除は、決定2の一つの本体を `tei migration-apply` が使い、生成した `migrate` が空のDBから最新の版まで実PostgreSQLで通った後のPRで行う。決定2の標準部品の複写の単位は、#7760 の判断2（部品ごと）に従う
- 日付: 2026-12-09
- 関連Issue: #7154（2026-12-05の判断3、2026-12-07の判断の更新1-5。更新3-5の一部は本ADRで改めます）、#7160（判断3）、#7153（判断2）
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

空のDBもmigrateで作ります。最初の版は、空の観測に対する`plan-migration`の出力です。版の列全体を流すときは、履歴が空なら最初の版から順に適用します。履歴がないのに表があるDBはエラーにします。`desired-schema`を`psql`へ流す手順は消します。

検証の合否には、現行の `verify sql postgres expect <件数>` を使います。問い合わせが返した1行1列の非負整数と、宣言した期待件数を比べます。たとえば `SELECT COUNT(*) FROM public.orders WHERE status IS NULL` は、欠損がなくても値が0の行を1行返します。`expect 0` なら合格です。行がない場合や、期待件数がない場合に0を補いません。

**旧版の扱い。** 参照版 `20260826_001` に期待件数を追記すると、同じ版の指紋が変わります。配布済みの版は保存し、未適用のDBではこの版の実行を拒否します。空のDB向けの初版をどう配布するかは [#7154](https://github.com/hat47x/tei-platform/issues/7154) に残ります。既適用のDBでは、旧版の成功履歴と指紋を確認したうえで、必要な補正と明示的な検証を後続版に書きます。旧版の成功履歴だけでは現在のデータが検証に合格するとはいえません。

**親版の照合。** 選んだ版のSQLを実行する前に、履歴のロックを取ってから、明示した `parent` を同じDB内で再帰的にたどります。すべての親版に成功履歴があり、記録された指紋が宣言と一致することを求めます。未適用、失敗、指紋の欠落や相違、宣言の欠落、循環があればその版を実行しません。版名の順序から親子関係を推測しません。この検査は、決定2に記す版の列全体と履歴の照合の一部です。

**順序の書かれていない版。** `tei migration-apply -version`で選んだ版に`parent`も`based-on`もないときは、同じDBの版を版名の文字順で比べます。前の版に未適用のものがあるか、後の版が適用済みなら、その版を実行しません。名前から親を決めるのではなく、順序の根拠が書かれていないことをエラーにします。どこかのDBに適用した版へ`parent`や`based-on`を足すと指紋が変わるので、その版は変えず、新しい版で補います。`parent`か`based-on`のある版はこの検査の対象外で、未適用の版を飛ばすことがあります。生成した`migrate`は、未適用の版を版名の順にすべて適用するので、後の版が適用済みのときだけ止めます（[#7154の比較](https://github.com/hat47x/tei-platform/issues/7154#issuecomment-8024415894)）。

### 2. 適用の本体は一つにする

版の列と履歴表を扱う本体を`internal/database/migration`に一つだけ置きます。履歴表の形もここに一か所だけ置き、生成したアプリとTEIのnativeの`HistoryReader`（`internal/database/migration/history_provider.go:13`）が同じ定義を読みます。

- 生成器は、この本体を読みやすい標準部品として、生成したアプリの`migrate`に出します。生成した`migrate`はTEIをimportしないので、TEIを外しても残ります。そのため標準部品には、版の列と履歴表の扱いに加えて、観測、指紋の関数（決定3）、providerの破壊的な文の分類（決定3）、適用後の比較に使うdesired schemaを含めます。
- `tei migration-apply`は、同じ本体を呼ぶ開発用の入口として残します。開発DBへの適用はIDEの開発ツールの範囲だからです。二つ目の適用器は持ちません。
- `tools/reference-order-data-realization`の適用の経路は消します。
- migrateは、適用前に履歴を照合します。Sourceにない版や、`migration.Fingerprint`が食い違う版があれば、何も適用せずにエラーで止まります。適用済みの版は飛ばすので、再実行しても結果は同じです。
- `query`と`command`は移行しません。未適用の版があれば、migrateを実行するよう伝えるエラーで止まります。
- すべての版を適用した後に観測し直し、desired schemaと比べます（`internal/database/migration/plan.go:46`の`verify`の段と同じ検査です）。
- `migration-provider.tei`の`tool`は`native`にします。

### 3. ドリフトの検査と破壊的な操作の確認

版が持つ指紋と、適用の直前の観測の指紋を比べます。観測は、決定4のロックを取り、履歴を読み直した後に、同じトランザクションの中で取ります。合わなければ何も実行せずに止めます。指紋は`internal/database/migration`の一つの関数で求め、計画と適用の両方がそれを使います。`plan-migration`は、版に`based-on "<指紋>"`の行を書きます（構文は本ADRで決めます）。

`migration.Fingerprint`による履歴との照合は、版の中身が変わっていないかの検査として残します。

`ApplyPostgresWithFreshObservation`の描き直しの照合は、`plan-migration`が版を書く時点に移します。適用の時点にはDefinitionの差分がないため、描き直す材料がありません。適用の時点でこの照合が受け持っていたことは、指紋の比較と、次の破壊的な操作の確認が受け持ちます（ADR-0027の「古い観測のまま壊さない」は、この二つで守ります。指紋のない版（決定6(a)）では名指しだけで守ります）。

破壊的かどうかは、版の文の種類から、DB providerの標準部品の一つの関数で決めます（ADR-0015）。`plan-migration`が書いた版も、人が手で書いた版も同じ関数を通します。

- 列や表の削除、型の変更、`TRUNCATE`、行を消すか上書きするDML（`DELETE`・`UPDATE`。`WHERE`の有無を問いません）など、providerが破壊的と分類した文を含む版は破壊的です。
- providerが分類できない文を含む版も、破壊的として扱います。手で書いたDDLやDMLを安全とはみなしません。
- 破壊的な版は、migrateの実行でその版のIDを名指したとき（`-allow-destructive <版のID>`。版ごとに繰り返して書けます）だけ適用します。名指しはその実行だけに効き、どこにも記録しません。名指しがなければ、何も実行せずに、該当する版と文を示すエラーで止まります。
- 空のDB（履歴も表もないDB。決定1）でも、名指しを求めないのは最初の版だけです。最初の版を確定した後の破壊的な版には、版ごとの名指しを求めます。確定した後は、ほかのアプリが書き込めるからです。TEIは、渡された接続先を専有していることを証明できないので、専有は「ない」と扱います（[2026-12-12のオーナー判断](https://github.com/hat47x/tei-platform/issues/7154#issuecomment-7646239494)）。
- 呼出し側が専有を明示して宣言したときだけ、空のDBから始めた実行の全版で名指しを省けます。開発やCIで作った専用のDBのためのものです。その実行で確定する履歴の行には、宣言があったことと、それを根拠にその版の名指しを省いたことを残し、名指しで通した版と区別します。古い行は「不明」のままにし、版の指紋には混ぜません（[記録の判断](https://github.com/hat47x/tei-platform/pull/8572#issuecomment-7650249828)）。別の実行が先に版を確定した場合や、途中の失敗から再実行した場合に、省略を持ち越しません。宣言できるのは生成した`migrate`だけです（`migrate -exclusive`。[往復の設計](../design/DATA_MODEL_PHYSICAL_DB_ROUNDTRIP_2026-12.md)の§5.3）。
- SQLの文字列に`DROP `などが含まれるかを調べる今の走査は消します。

#7154の判断の更新3「再描画の照合を破壊的操作の準備の検査として本体に残す」と、更新5「破壊的かどうかをDefinitionの差分の種別から一か所で決める」は、上のとおり改めます。適用の入力がSourceの版になると、適用の時点にはDefinitionの差分がなく、どちらもそのままでは実行できないからです。一か所で決める点は変えず、決める材料を差分の種別から版の文の種類に替えます。

### 4. 一つの版を一つのトランザクションで実行する

一つの版の文と、履歴表への記録を、同じトランザクション（READ COMMITTED）で実行します。既定で`SET LOCAL lock_timeout`を付けます。`databaseChanged`と「一部の可能性あり」の報告は消します。

トランザクションの冒頭で、`lock_timeout`を付けた後に、既存のPostgreSQLの機構である`pg_advisory_xact_lock`を履歴表ごとに決まった鍵で取り、ロックの中で履歴を読み直します。同じ版がすでに記録されていれば、その版は飛ばします。履歴表の作成（`CREATE TABLE IF NOT EXISTS`）も、同じ鍵のロックを取った後に行います。既存の履歴表の主キー（`database`, `id`）により、同じ版の記録は二重に書けません。同じDBに二つのmigrateが同時に起動しても、同じ版を二回は適用しません。後から来た方が`lock_timeout`までにロックを取れなければ、何も実行せずにエラーで止まります。

失敗は、DBから分かることに応じて二つに分けます。どちらも新しい状態は記録しません。

- **rollbackが確かめられた失敗**：`COMMIT`を送る前のエラーと、DBが`COMMIT`にERRORを返し、接続が続いている場合です。DBは変わっていないというエラーにします。`tei migration-apply`は、取り消しのときだけ返る種類のSQLSTATE（制約違反の23、直列化の失敗の40001、デッドロックの40P01、遅延トリガーの例外のP0）で見分けます。ほかのエラーは次の項目と同じに扱います。
- **結果を確かめられない失敗**：`COMMIT`を送った後に応答を失った場合と、FATALなどで接続が閉じた場合です。DBは変わったかもしれません。元のトランザクションはまだ終わっていないことがあります。migrateは接続し直し、同じ鍵で`pg_advisory_xact_lock`を取ってから履歴を読みます。つなぎ直した先が同じDBなら、ロックは元のトランザクションが終わるまで取れないので、取れた後に読んだ結果は確定しています。版の文と履歴の記録は同じトランザクションなので、履歴が事実を表します。ただし、同じDB名の別のサーバーにつながることがあるので、結果は次のように決めます（2026-12-27に改めました。それまでは、版のIDと`migration.Fingerprint`の有無だけで決めていました。[#9493](https://github.com/hat47x/tei-platform/pull/9493)）。
  - この適用が書いた履歴の行（版、指紋、適用時刻、サーバーなど）がそのままあれば、適用済みとして続けます。
  - その版の行がなく、サーバーのアドレスとポートが適用したときと同じなら、「DBは変わっていない」というエラーで止まり、再実行で適用します。
  - ほかの場合は、版のIDを名指して「適用されたか分からない」というエラーで止まります。別の適用が書いた行があるとき、サーバーが違うか特定できないとき、接続し直せないとき、`lock_timeout`までにロックを取れないときなどです。

  同じアドレスとポートで別のサーバーにつながる構成は、区別できません。次のmigrateは、何かを適用する前に必ず履歴を照合する（決定2）ので、同じDBに、同じ版を二重に実行しません。

検収として、同じDBに二つのmigrateを同時に流し、各版の履歴が一行だけで、各版の文が一回だけ実行されたことを実PostgreSQLで確かめます。

トランザクションに入れられない文は、第1版では扱いません（決定6(b)）。

#7154の判断の更新4のうち、「失敗の結果は『変わっていない』エラーだけ」と「Sourceで非トランザクションと明示した文を別に実行する」は、上と決定6(b)のとおり改めます。`COMMIT`の応答を失うとDBが変わったかを断定できず、トランザクションの外の文は再実行で直らないからです（#8066のオーナーのレビュー）。

### 5. 接続先はAliasから導いた鍵で受け取る

接続先と資格情報の鍵は、#7160 判断3のとおり、Applicationの`DatabaseRequirement.Alias`から導きます。#7153 判断2の開発サーバのDSNも同じ鍵を使います。

- 生成した`migrate`は鍵の名前だけを持ち、値もenvironmentも持ちません（ADR-0007）。
- 鍵へ値を入れるのは開発サーバの起動の手順で、`tei migration-apply`もその一つです。値は、environmentの`database-instance`と`resource secret database-credential`から入れます。instanceを選ぶのも、選んだinstanceのIDを出すのも、この入れる側です。
- environmentに同じDefinitionのinstanceが二つ以上あるときは、入れる側にinstanceを名指す必要があります（`tei migration-apply -instance <ID>`）。名指しがなければエラーにし、どれかを選びません。
- 生成した`migrate`は、適用の前に実際の接続先を出します。Aliasと、鍵の値から資格情報を除いたホスト、ポート、DB名です。サーバーが報告する`current_database()`、`inet_server_addr()`、`inet_server_port()`も並べ、NULLのときは「不明」と出します。
- 接続した後に`current_database()`を鍵の値のDB名と照合し、合わなければエラーにします。この照合は同じ名前の別のサーバーを区別しません。区別は、鍵がinstanceごとの資格情報から値を受け取ることと、上の表示で行います。
- 検収として、同じDB名のinstanceを二つ宣言したenvironmentで、名指しがなければエラーになり、そのエラーに二つのinstanceのID、ホスト、ポートが出ることを確かめます。
- `-dsn`と`-confirm`は消します。
- 破壊的かどうかの確認は決定3で行います。

#### 検討案　インスタンスごとに移行用の資格情報を指定する

同じ環境の東西に同名のDBがあると、DB名を照合しても東西を区別できません。そこで、各 `database-instance` の `migration-credential` で、その環境の `resource secret` のスコープを指定します。次の例では `-instance sales_core.west` を指定すると `west-secret` を経て `MIGRATION_WEST` だけを読みます。

```tei
environment development {
    bundle tei.reference.providers ^1
    database-instance sales_core.east {
        definition sales_core
        provider postgres
        migration-credential east-secret
    }
    database-instance sales_core.west {
        definition sales_core
        provider postgres
        migration-credential west-secret
    }
    resource secret east-secret -> vault.blue inject environment "MIGRATION_EAST" refresh live
    resource secret west-secret -> vault.green inject environment "MIGRATION_WEST" refresh live
}
```

- 同じ環境で同一定義のインスタンスを複数使う場合は、すべてに別々の移行用スコープを指定します。一部だけ明示すると検証エラーになります。別の定義の省略形が使う秘密も流用できません。
- 同じ環境の移行先ごとに、リソースIDを分けます。移行以外の用途で同じリソースを参照する場合は、注入先の変数を分ければ使えます。Windowsでも同じ結果になるよう、変数名の大文字と小文字は区別せずに比較します。
- 移行CLIで複数の環境を読み込むときは、選んだ変数が別環境の秘密にも割り当てられていて、どちらかが明示指定に関わる場合は接続しません。双方が省略形の場合は、これまでどおり接続します。参照例の development と production はともに `TEI_DATABASE_CREDENTIAL` を使うため、この場合に当たります。
- PostgreSQLドライバーが接続設定を補う際に読む `PGPASSWORD`、`PGHOST` などに秘密を注入する宣言があれば、未選択の環境にある場合も移行CLIは接続前に拒否します。これはWorkspaceの宣言を検査するものです。プロセスに元からある変数や利用者の `.pgpass` の読み取りを無効にはしません。
- 明示したスコープが見つからない場合や、選んだ変数に値がない場合は接続しません。選ばなかったインスタンスの変数に値を用意する必要はありません。
- 従来の参照例は、その環境に対象定義のインスタンスが1つだけあり、`database-credential` が `<環境ID>.<定義ID>.migration_credential` を指す場合に限り、指定を省略できます。
- この試作は指定が曖昧なときに候補のIDを示し、秘密を読む前に止まります。上記のホストとポートの表示には、未選択の資格情報を読まずに接続情報を得る方法が必要です。運用者が東西の変数に逆の値を入れた場合の検出も別途検討します。

参照例の移行案では、実行ホストの `database-credential` と `TEI_DATABASE_CREDENTIAL` は維持します。各環境の `sales_core` インスタンスで `migration-credential cli-migration` を指定し、同じリソースIDを指す `resource secret cli-migration` を追加します。注入先は開発用の `TEI_DEV_MIGRATION_DSN` と本番用の `TEI_PROD_MIGRATION_DSN` に分けます。実行ホストにはこのスコープの権限を追加しません。

`TestDeclaredReferenceHostPlan` は参照例のコピーにこの案を適用し、プラグインのロック、権限、注入先を含む実行計画が元と一致することを確かめます。`TestDeclaredReferenceTwoServers` は同じコピーに試験用の新しい版を追加して、開発と本番を模した別々のDBで表と履歴を照合します。受理済みの環境宣言とリリース済みの版は変更しません。

[同名DBを持つ2台への移行試験](../../docs/postgres-local-suites.md)で、選んだ側だけに表と履歴が残ることを確認します。

### 6. 本ADRで決めること

次の二つは、#7154の判断の更新3と4がADRに任せたものです。本ADRで決めます。決定3の指紋の欄の構文（`based-on "<指紋>"`の一行）も本ADRで決めたものです。

**(a) 指紋のない版。** `20260826_001`のように人が手で書いた版は、`based-on`を持たなくてかまいません。migrateは、その版についてだけ適用の直前のドリフトの検査をせずに適用します。

理由：手で書いた版には、もとにした観測がありません。欄を必須にすると、人はツールが観測していない指紋を書き写すことになり、同じ事実が二か所にできます。欄がなければ検査もない、という形にすれば、新しい状態を足さずに済みます。ほかの検査は省きません。履歴との照合、決定3の破壊的な操作の確認、決定5の接続先の確認、`verify`、全版の適用後のdesired schemaとの比較です。

**(b) トランザクションの外で実行する文。** 第1版では扱いません。providerの標準部品が「トランザクションに入れられない」と分類した文（`CREATE INDEX CONCURRENTLY`など）を版に書くと、`tei validate`と生成の両方でエラーにします。`transaction none`のような宣言も足しません。#7154の判断の更新4の「非トランザクションと明示した文を別に実行する」は、これで改めます（決定4）。

理由：トランザクションの外の文は、文が成功してから履歴を書くまでの間に止まると、「履歴にないのに効果はある」状態が残ります。`CREATE INDEX CONCURRENTLY`は、失敗しても無効なindexが残ることがあります。どちらも、次のmigrateで同じ文を実行し直すだけでは直りません。安全に扱うには、対象を観測し直して照合し、照合できなければ止まって人が直す手順が要ります。今の参照のWorkspaceにこの文を要る版はないので、トランザクションで扱える版だけを先に完成させます。

見直す条件：大きな表へのindexの追加など、トランザクションの外の文を要する版が実際の業務で出たとき。そのときは、宣言の構文と合わせて、文の実行の前後で対象を観測し直す照合と、照合できないときの停止を決めます。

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
- **ADR-0015（補う）**：トランザクションに入れられない文の判定と、破壊的な文の分類をproviderの標準部品に置きます。SQLの文法をproviderに置く判断を広げるもので、置き換えません。
- **ADR-0027（守り方を変える）**：古い観測のまま破壊的な操作をしない、という判断は変えません。新しい観測での描き直しの照合は`plan-migration`の時点に移し、適用の時点では指紋の比較と破壊的な版の名指し（決定3）で守ります。指紋のない版では名指しだけで守ります。
- **ADR-0005、ADR-0045（変えない）**：ADR-0005のDurable Invocationは`internal/plugin/runtime`の実行の監督で、本ADRが消すdeploymentのdurable runとは別のものです。ADR-0045の証拠は生成器と生成物のもので、evidence-providerとは別のものです。

## 結果

- 移行の判断はSourceの版の一か所にあり、`plan-migration`はそれを書く道具になります。適用の本体も一つになり、開発DBへの適用と生成したアプリの`migrate`が同じ規則で動きます。
- 生成したアプリは、TEIなしで空のDBから最新の版まで移行できます。
- 「一部適用」の報告と、deploymentのpaused、needs-recoveryなどの状態がなくなります。`COMMIT`の応答を失ったときは、履歴を読み直して適用済みかを決めます。
- 文書の修正と実装の順は#7154に従います。

## 見直す条件

- 最初のSIerの採用先が、DBの変更を既存の版付き移行ツールでしか許さないと分かったとき。`migration-provider`の`tool`を変え、そのツールの版付きディレクトリを出す生成器プラグインを標準の部品に加えます。
- 最初のSIerの採用先が、rolloutの順序の管理をTEIの生成物として求めたとき。状態機械は戻さず、releaseの順序を既存ツールのパイプラインやジョブネットの定義へ出す生成器プラグインで足りるかを先に確かめます。
- 大きな表へのindexの追加など、トランザクションの外の文を要する版が実際の業務で出たとき（決定6(b)）。
