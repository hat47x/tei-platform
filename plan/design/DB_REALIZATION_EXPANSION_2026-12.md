# 標準Query・Data Script・業務処理のDB実現展開（Native SQL・ストアドプロシージャ・DB関数）

- 状態: **実装前設計＋実装済みの初回切片**。本文は、解くべき問題と契約を先に固定し、実装済みの範囲を「動く／試験だけ／未実装」で指示する。未採用の案を確定仕様として扱わない。
- 対応課題: [#1121](https://github.com/hat47x/tei-platform/issues/1121)（段階的Lowering）、[#2622](https://github.com/hat47x/tei-platform/issues/2622)（Data Operations・2way SQLの多Provider契約）、[#2387](https://github.com/hat47x/tei-platform/issues/2387)（Query構造Explain）、[#4120](https://github.com/hat47x/tei-platform/issues/4120)（SQL/DDLの資格境界）、[#2586](https://github.com/hat47x/tei-platform/issues/2586)（製品Readの縦断）
- 前提: [モデル駆動パターンの保証境界](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)、[DB Contract Query v1](DATABASE_CONTRACT_QUERY_V1_DESIGN.md)、[SQL方言の限界](SQL_DIALECT_LIMITATIONS_2026-11.md)、[ADR-0004](../adr/0004-source-to-canonical-traceability.md)
- この文書の役割: 「標準の意味からDB内の実行へ展開する」機能について、**どの実行形を選べるか、選ぶときに何を保存しなければならないか、既存DB資産をどこまで再利用できるか、性能と保守性をどう主張できるか**の契約を置く。個別Issueの進捗や検証結果はIssueと`docs/status.md`へ戻し、ここでは重複させない。

## 1. 何を解くか

TEIには標準Query（Database Contract Queryのsignature）、標準Data Operations、業務処理（Function・Rule・RunPlan）の意味がある。実装の一部は既にある。

| 既存の部品 | 何を保持するか | 何を保持しないか |
| --- | --- | --- |
| `internal/database.QueryContract`（`model.go`） | Query名、型付きinput（名前・型・NULL可否）、result Data、cardinality | 物理parameter名、raw列名、SQL本文、DB object |
| `internal/realization.ContractQuerySQLRealization` | targetの同一性・provider・native SQL source・input→parameter写像・raw列→Semantic attribute写像 | 意味の正本、実行結果、権限、性能 |
| `internal/driver/queryruntime/sql.Executor` | target+provider一致のrealizationを一つだけ選ぶ。複数・不在はerror | 意味同値、DB objectの内容、呼出しの成功 |
| `internal/syntax` の `contract-query-sql-realization` | 上記の宣言をSource位置つきで読み込む | providerの実在、SQLの正当性、結果型 |
| `internal/database/realization.ProviderCapabilitiesOf` | このbinaryが組み立てるprovider別capabilityと、無い理由 | 特定DBへの到達、実測性能 |

足りないのは、**同じ標準Queryに対して「native SQL」「既存ストアドプロシージャ」「既存DB関数」が並立し得るという事実を扱う層**である。今はnative SQL realizationだけがあり、呼出し可能な既存DB資産を宣言する構文・同一性・選択規則・保守の判定が無い。また、realizationが「どのContract signatureに対して書かれたか」を宣言していないため、Contractが変わった後に**staleを判定できない**。

したがって本設計は、新しい意味モデルや新しいSQLエンジンを作らない。既存の四つ（Contract signature、realization写像、Executor選択、provider capability）を、実行形と保守の軸で拡張する。

## 2. 実行形（DBExecutionForm）と同一性

実行形は三つに固定する。

| 実行形 | 本文の正本 | TEIが宣言するもの | TEIが宣言しないもの |
| --- | --- | --- | --- |
| `native-sql` | Workspaceが保持するSQL source byte（または外部SQL file） | input→parameter写像、raw列→attribute写像 | SQLの意味同値、方言の正当性、性能 |
| `stored-procedure` | **DBに既に在るprocedure body**（Workspace外） | provider、object identity、input→parameter写像、raw列→attribute写像 | bodyの内容、引数の順序、副作用、内部の読取範囲 |
| `database-function` | **DBに既に在るfunction body**（Workspace外） | 同上 | 同上 |

規則:

1. **実行形はrealizationの同一性の一部であり、Queryの意味の同一性の一部ではない。** 同じContract Queryに三つのrealizationが並立してよい。
2. realization identityは `target/sql/<provider>`（native SQL、既存互換）と `target/<form>/<provider>`（callable）で分ける。procedureとfunctionが同じQueryに同居しても衝突しない。
3. native SQL realizationはsource byteを持ち、callable realizationはobject identityを持ち、**両方を同時に持たない**。二つの正本を持つrealizationは拒否する。
4. callable realizationのobject identityは `schema.name` または `name` の**裸のobject名**である。`fn(:arg)` のような呼出し式や引数順を宣言に書かない。引数はinput→parameter写像で明示する。
5. callable realizationは既存DB資産の**再利用の宣言**であり、bodyの意味受理ではない。bodyがContractと同値であることは、この層では証明しない（§4・§10）。

## 3. 選択規則

`tei db-realization-plan`（読み取り専用）は、targetとproviderの組ごとに候補を分類し、**選ばれるものを一つに決めるか、決められない理由を返す**。

| 状態 | 意味 |
| --- | --- |
| `selected` | 実行可能な候補がちょうど一つ。`selected`にidentity・form・provider・（callableなら）object名を持つ |
| `ambiguous` | 実行可能な候補が複数。どれも選ばない |
| `declared-only` | 構造的に妥当なcallable候補だけがある。このbinaryにはcallable executorが無いので実行可能とは言わない |
| `none` | 妥当な候補が無い。理由を名指しする |
| `contract-not-found` | 候補が指すContract signatureをWorldから解決できない |

規則:

1. **暗黙のfallbackを禁止する。** providerが違う・formが違う・契約がstaleである候補へ黙って移らない。移れる候補が無ければ`none`と理由を返す。
   `tei db-call` は、Workspaceの宣言からtarget・provider・formを明示選択して一つのcallable realizationを実行する直接入口である。Pattern・Environmentを推測して構成せず、宣言が一意でないときは停止する。
   product Read経路では、`contract-query-executor-binding`の`form`（省略時`native-sql`）が実行形を明示し、宣言されたformのexecutorを組成する。候補が存在するformを推測して選ばない。
2. provider capability表（`ProviderCapabilitiesOf`）と**同じ表**で実行可能性を判定する。binaryが組み立てていない経路を計画が「実行可能」と言わない。
3. **候補を落とすときは理由を名指しする。** 少なくとも `contract-not-found`、`contract-revision-stale`、`invalid-contract-mapping: …`、`provider-does-not-compose-contract-query-execution`、`procedure-or-provider-form-does-not-compose-callable-execution`。
4. 並び順はidentityの辞書順で固定し、宣言順やmap順に依存しない（同じWorldから同じbyte列）。
5. 計画は**実行ではない**。接続・procedure呼出し・SQL実行・性能測定を行わない。

## 4. 意味保存の契約

realizationがContractに接続されるとき、次の項目を**明示宣言**で満たす。名前の一致や型の見た目から補完しない。

| 項目 | 契約 | 補完してはいけないこと |
| --- | --- | --- |
| inputの同定 | Contract input名→物理parameter名を一対一で宣言。input名とparameter名が同じでも省略しない | 同名からの暗黙接続、順序からの位置引数 |
| inputの型 | `tei db-call`／`tei db-measure`は宣言された`std.*`型に従って値を変換する（`std.integer`→whole number、`std.decimal`→exact decimal spellingのみ、`std.boolean`→bool、`std.date`→YYYY-MM-DDのdate、`std.datetime`→RFC3339のinstant、`std.text`／`std.identifier`→text）。規則の無い`std.*`は**textとして束縛せず拒否**する。custom Semantic型はstorage表現がContractから導けないため値をそのまま渡す | binary floatをdecimalとして黙って束縛する、非date綴りをdateとして渡す、未対応std型をtextでごまかす |
| NULL可否 | mappingのnullableがContract inputのnullableと一致する | 「NULLを渡せる」と「未指定」の混同 |
| 欠落・明示NULL・値 | 実行時mapにkeyが無い＝不足（エラー）。keyがありnil＝明示NULL（nullableでのみ通る） | 不足をNULLへ、NULLを0や空へ |
| result列 | raw列名→Semantic attributeを一対一で宣言。同じ列・同じattributeの重複を拒否 | raw列名やattribute名からの推測、`SELECT *`の位置対応 |
| 重複 | 同じ物理parameter・同じraw列・同じattributeを二重に使わない | 片方を黙って選ぶ |
| cardinality | `one`／`zero-or-one`／`many`はContractが決める。realizationは結果行数の契約を上書きしない | 「行が返った」ことをcardinality成立の証拠にする |
| 取得範囲・順序・時刻・精度 | **realization宣言からは導出しない。** 必要なら別の契約（coverage・sort・時点・precision）で宣言する | SQLの見た目から全件性・順序保証・同時刻性を推定する |

**この層が保証すること**は、宣言された写像がContract signatureと矛盾しないことまでである。
**保証しないこと**は、次である。

- native SQLの述語が完全にContractの意味と同値であること。
- procedure/functionのbodyがContractと同じgrain・NULL・bag・順序を返すこと。
- 実行結果が全件であること（RLS・LIMIT・内部述語・例外は宣言から見えない）。
- 実DBへの到達、現在の権限、性能。

反例（この設計が誤るとき）:

1. 同じraw列名を持つ二つのresult mappingの片方を「近い方」として選ぶ。
2. callable realizationの`fn(a,b)`を書いて引数順を宣言だと思う。
3. `SELECT *`の列順とattribute宣言順が一致しているとみなす。
4. Contractのinputにnullableを足した後、mappingのnullableを更新せずに「検証が通った」と読む（→§7のdriftで検出）。
5. procedureが内部で`WHERE`を足しているのに、宣言の結果行数を全件と表示する。
6. 同じtarget+providerに二つのrealizationがあり、片方を「新しい方」として自動選択する（→`ambiguous`）。

## 5. 既存DB資産の再利用

TEIが既存DB資産を再利用するときの境界:

1. **bodyの正本は`Database.Ownership`で分ける。** `external-observed`ではprocedure/functionのbody・既存SQLファイルのbyteは外部が持ち、TEIはobject identityと写像だけを持つ。`managed-here`では、TEIが生成する本体はSourceのversioned migrationの版として出し、既存の単一の適用器で適用する。realization宣言経由や`db-call`では本体を出さない。いずれのOwnershipでもTEIが既存bodyを無断で書き換えることはないけを持つ。
2. **既存資産をTEI標準Queryへ「変換」しない。** 逆解析で得た候補は候補であり、業務意味の受理やContractの書き換えではない（ADR-0004）。
3. **再利用は明示選択。** 既存資産はrealization宣言があって初めて候補になる。名前が似ているだけのDB objectを自動で候補にしない。
4. **asset revisionは宣言であって観測ではない。** `asset-revision`はWorkspaceが主張する版であり、DBに実在するbodyのdigestをTEIが読んだ結果ではない。計画はこの区別をauthority limitsに載せる。
5. **bodyの意味受理は別の受入。** 既存procedureを選択した実行がContractの意味を満たすかは、実DBの行・独立Expected・Consumer受領で別に検証する（#2586・#2514）。
6. **移行・再生成は別契約。** Contractを変えたときにbodyを書き換えるか作り直すかは、DB移行・所有権・互換性（#4125・#4120）の判断であり、この層が自動で行わない。

## 6. 性能

性能は**宣言と実測を分ける**。

1. 計画は「どの実行形が選ばれるか」を返すが、**速いという主張をしない。** 実行形の選択理由に性能を使うなら、同じDataset・同じWorkload・独立Expected・p50/p95の実測（#2018）を伴う。
2. DB内処理（procedure/function・native SQL）とアプリ側処理の比較は、結果の同値性（NULL・bag・順序・粒度・時点・丸め）を先に確認してから行う。速いが結果が違う候補を「最適化」と呼ぶことを禁止する。
3. 計画のauthority limitsに `performance-is-not-measured-here-and-a-form-choice-is-not-a-performance-claim` を載せる。
4. 将来、実測を足すときも、計画と同じtarget+provider+form identityに結び、別Identityの測定結果を流用しない。
5. **実測の受け口を分ける（実装済み・試験だけ）。** `db-realization-plan -measurement <file>` は、別の場所で観測された測定レコード（`tei.db-realization.measurement/v0` または `v1`）を読む。レコードはtarget・provider・実行形・callable objectの**完全identity**で候補に結び、dataset digest・workload digest・independent Expected digest・sample数・p50/p95・measuredAt・hostを必須にする。同じidentityでもdataset/workload/Expectedが違えば**別の問い**として保持し、同一identityかつ同一dataset/workload/Expectedの重複だけをambiguousとして拒否する。値の異なる複数レコードを平均せず並べ、一致しないレコードは`unmatchedMeasurements`として理由つきで報告する。測定レコードは**宣言された観測**であり、この投影は測定・検証・再実行をしない。
6. **両formの同一Dataset/Expected比較を実DBで観測する（試験、実DBでPASS）。** `cmd/tei/db_callable_execution_pg_test.go` の `TestBothFormsReturnTheSameExpectedRowsAndReportASmallMeasurement` は、同じseed・同じContract・同じExpectedでnative SQLとdatabase functionを各30回実行し、全サンプルの答えを確認したうえでp50/p95をCIログへ記録する。**1ホストの30回の観測であり、どちらが速いかの最適化主張ではない。** 実測値をmeasurementレコードとして生産する製品機能は未実装。
7. **観測サンプルを測定レコードへ組み、受口へ読み戻して計画に結ぶ（試験、実DBでPASS）。** 同じ実DB試験で、観測したサンプルを `operations.BuildDBRealizationMeasurement`（nearest-rankの単一規則）で2つの測定レコードへ組み、`ReadDBRealizationMeasurementsFromBytes` で受口へ読み戻し、`DeriveDBRealizationPlansWithMeasurements` で両formの候補にidentityで結び、記録したp50/p95と候補に付いた値が一致することを確かめる。**producer→intake→planの結合を実データで閉じる試験であり、製品の測定コマンドや最適化の結論ではない。**
8. **製品の測定producer `tei db-measure`（実装済み・試験だけ）。** `-expected-rows`（呼び出し側が用意した独立ExpectedのJSON配列）・`-dataset-digest`・`-workload-digest`・`-samples` を受け、宣言されている複数form（native SQL／database function）を同じdataset・workload・Expected・sample数で測り、formごとに`tei.db-realization.measurement/v1`レコードを出力する（旧v0の受口は維持）。各サンプルの実行結果をExpectedと照合し、**違う答えの所要時間は記録しない**。数値の局所比較ではint64に収まらないJSON数値や小数の綴りを保持し、浮動小数点への丸めで異なる値を同一視しない。binary floatは実際に表現された値で比較し、decimalとの近似一致や文字列からの数値推測はしない（意味型に応じた許容誤差・複合値の比較契約は別途検討）。read-only transactionで走り、DSNは`TEI_DB_CALL_PG_DSN`。**どちらのformが速いかは宣言せず、比較の共通基盤だけを作る。旧v0の実DBはCI（head cbc39aac3, run 48260073335）とローカルfixtureの双方でPASS。v1の証拠はそのheadのCIと別に確認する。**
9. **比較は同一条件のgroupとして表す（実装済み・試験だけ）。** 測定レコードは、target・provider・dataset・workload・independent Expectedの**同じdigest**、同じ`contractSignature`と入力の指紋（§6.1）を持つものだけを一つの比較groupにまとめ、異なる条件を混ぜない。groupは`comparable`（複数formを測った）/`single-form`（代替未測定）/`ambiguous-identity`（同じform・同じcallableを同じ条件で重複測定）を返し、**順位付けや優劣の宣言はしない**。`comparable`は比較の問いが共通という意味で、実行環境の同等性を保証しない。各entryは記録済みhostとproviderVersion（未観測なら省略）を保持し、異なる値・不明値をreasonsで明示する。hostは測定側のホスト名であり、DBインスタンスや負荷・キャッシュ状態の同一性ではない。現行実装版への測定帰属もidentity一致だけでは確定しない。`db-measure`はv1測定レコードに実際に選んだ宣言のfingerprintとContractSignatureを記録する。planは現行宣言との一致・不一致・未照合を各runの`declarationMatch`に投影し、旧v0も履歴として読む。`measured`は従来通りidentityに観測があることを示す。宣言一致はDB内routine本文や依存先の観測版一致ではない。同一identity・同一3 digestの重複拒否は維持する（版の異なる同一条件記録の同時読込みは今は対象外）。v1は二つのSHA-256指紋を必須とし、旧readerはv1を拒否する。比較群のIDは、宣言されたdigestの中の`%`と`/`を`%25`と`%2F`に置き換えて組み、異なる条件が同じIDにならないようにする。受付の重複判定は、文字列を連結せず値の組で比べる。

### 6.1 比較してよい条件（仮の決定、2026-12-31、[#8183](https://github.com/hat47x/tei-platform/issues/8183)）

dataset・workloadのdigestは呼ぶ側の申告で、実際に使った入力とは照合していない。そのため、違う入力で測った2件が`comparable`になる。記録の保存と、比較してよいかの判定を分け、次の形にする。

- 測定レコードに、**実行に渡した型付き入力の指紋**を足す。中身は、実行先へ値を結ぶ直前の入力の名前・宣言型・指定の有無・値である。入力の名前順で作り、ファイルの並びや空白の違いは無視する。NULL・指定なし・空文字・値の違いは区別する。省略と明示NULLが同じ引数になる契約でも、指定の有無の違いは残す。独自の意味型は、宣言の型IDと渡す値の形で区別する。契約に宣言のない入力を渡した時は型が分からないので、未照合にする。入力の原文は記録しない。指紋が示すのは入力だけで、DBのデータや手続きの中身が同じことは示さない。
- 比較groupのキーに、この指紋と`contractSignature`を足す。宣言の指紋は実行形ごとに違うのが普通なので足さない。
- 指紋がない旧レコードは今までどおり読める。指紋や`contractSignature`がないレコードは、指紋があるレコードとも、ないレコード同士でも、`comparable`にしない。一覧には出し、状態を`unverified-input`にして理由を添える。指紋の項目名は`inputFingerprint`で、v1に足した任意項目である。この項目を知らない版は、項目を持つレコードを拒否する。
- 指紋は値の少ない入力だと推測できる。測定レコードは利用者の手元の資料で、公開の成果物に含めない。

新しい台帳・実行機構・順位付けは足さない。意味の違う入力や契約の混同が、今のレコードだけで防げると示せた場合は、この追加をやめる。

## 7. 保守性

Contractが変わったとき、realizationが**古い契約に対して書かれていた**ことを検出できる必要がある。

1. `ContractSignature(contract)` は、Query名・型付きinput（名前・型・NULL可否）・result Data・cardinalityの決定的digest（`sha256:`）を返す。物理parameter名・raw列名・SQL byteは含めない（それらはrealization側の変更）。
2. realizationは`contract-revision`を任意で宣言できる。計画は次の三状態を区別する。
   - `current`: 宣言digestが現在のContractと一致。
   - `stale`: 一致しない。**実行可能候補から外し、理由を名指しする。**
   - `unbound`: 宣言が無い。**currentとは読まない。**
3. **再生成を強制しない。** staleは「bodyを書き換えろ」ではなく「宣言と現在のContractを照合して、再利用してよいか決めよ」という信号である。
4. **同じ変更で三つの正本を更新しない。** Contract signatureの変更、realizationの写像変更、bodyの変更は別の変更として扱い、どれが変わったかを計画が示す。
5. 保守の入口は既存の`tei validate`・Source Index・CIへ載せる。第二の台帳や第二の検証エンジンを作らない。
6. **選択の宣言と実現の宣言を突き合わせる。** Bindingが選ぶformにrealizationが無い・複数ある・選択先のtargetが無い状態を`tei validate`が名指しする。realization不在は警告（宣言の欠落）、複数はエラー（読み取りが一つを選べない）。

## 8. 初回切片（実装済みの範囲）

初回切片は、**宣言を読んで計画を返す読み取り専用の層**に限定した。実行（callableの呼出し・native SQLの実行）は既存Executorの担当のままで、この切片は新しいExecutorを作らない。

| 項目 | 状態 |
| --- | --- |
| `contract-query-stored-procedure-realization`／`contract-query-database-function-realization` のauthoring構文 | 実装済み（§9のCLIから到達可能） |
| Worldへの`contractQueryCallableRealizations`の読込み・Source Indexへのauthoring位置の追跡 | 実装済み |
| `DBExecutionForm`・`ContractQueryCallable`・`ContractQueryCallableRealization`と、native SQLと共有する写像検証 | 実装済み |
| `ContractSignature`と`current`／`stale`／`unbound`の判定 | 実装済み |
| `tei db-realization-plan` による (target, provider) ごとの選択・理由・authority limitsの投影 | 実装済み（native SQLとdatabase-function formはprovider capability（postgres）と宣言formが揃えば実行可能候補。両方実行可能なら`ambiguous`、procedure formは`declared-not-executable`のまま。実行は`db-call`／製品Readの別入口。試験＋実DB受入） |
| callable executor境界（target+providerの完全一致で唯一のcallable realizationを選び、signature検証・parameter写像・result写像を行う） | 実装済み（試験だけ：合成Runnerで確認。product Read経路への組込み済み） |
| PostgreSQL database functionのcall-text builder（named-argument・識別子検証） | 実装済み（試験だけ：呼出しtextの期待一致と注入拒否。実DBでは未実行） |
| `tei db-realization-plan`のinvocation投影（call textまたは描画できない理由） | 実装済み（試験だけ） |
| `contract-query-executor-binding`の`form`（省略時`native-sql`） | 実装済み（authoring・World・`EffectiveForm`。未知formと重複宣言を拒否）
| product Read経路（`tei view -environment`）のexecutor組成 | 実装済み（BindingのformからSQL executor/callable executorを組成し、procedure formは明示拒否。実PostgreSQL 16.14（ローカルfixture）で製品Read経路のcallable読み取りがPASS）
| callable realizationをproduct Read経路から実行する組込み（実DBでのprocedure/function呼出し） | 実装済み（`tei view -environment` がBindingの`form database-function`から既存DB functionを経由して実PostgreSQLの明細を読み、seed由来の行と独立fixtureのRule回答を照合。native SQL realizationを外したためcoverageは`partial`のままで全件性を主張しない。`TestCallableRealizationReadsThroughTheProductViewPath`） |
| `tei db-call`（宣言から直接one callable realizationを実行する読み取り専用CLI入口） | 実装済み（`-workspace`/`-database`/`-query`/`-provider`/`-input-json`/`-out`。DSNは`TEI_DB_CALL_PG_DSN`、server-enforced read-only transaction、function form限定、procedure formは明示拒否。**実DBはCI（head cbc39aac3, run 48260073335）とローカルfixtureの双方でPASS**） |
| `tei db-call` の書き込み副作用拒否（read-only transaction） | 実装済み（試験。書き込みを行う関数はDBがread-only transactionで拒否し、行数が変わらないことを実DB試験で確認する予定。**CIでPASS**） |
| 実PostgreSQLでのdatabase-function実行の受入 | 試験を追加（`cmd/tei/db_callable_execution_pg_test.go`。seedから手で決めたExpected、独立SQL再読取、missing keyの0行、物理parameter名を変えた負例。実DBはCIの使い捨てPostgreSQLで実行し、DSN未設定時はSKIP。**この環境では未実行**） |
| 実DBでのprocedure/functionの存在確認・引数型確認・実行結果の照合 | **未実装** |
| 測定レコードの読取りとidentity結合（`-measurement`） | 実装済み（試験だけ。dataset/workload/Expected digestを必須にし、完全identityで結び、平均しない。unmatchedを報告） |
| 実DBでの両form（native SQL／database function）の同一Dataset/Expected観測 | 実装済み（試験。`TestBothFormsReturnTheSameExpectedRowsAndReportASmallMeasurement` が各30サンプルのp50/p95をCIログへ記録。**CI（run 48260073335）とローカルfixtureでPASS**） |
| 観測サンプル→測定レコード→受口→計画の結合 | 実装済み（試験。`BuildDBRealizationMeasurement` がnearest-rankのp50/p95でレコードを組み、`ReadDBRealizationMeasurementsFromBytes` と `DeriveDBRealizationPlansWithMeasurements` でidentity結合までを実DB試験内で確認。**CI（run 48260073335）とローカルfixtureでPASS**） |
| 製品の測定producer `tei db-measure`（宣言された複数formを同一dataset/workload/Expectedで測り、レコードとplan受口用のrecordファイルを出力） | 実装済み（`-expected-rows`・`-dataset-digest`・`-workload-digest`・`-samples`。各サンプルをExpectedと照合し、read-only transaction、DSNは`TEI_DB_CALL_PG_DSN`。**実DBはCI（head cbc39aac3, run 48260073335）とローカルfixtureの双方でPASS**）`-records-dir`でformごとのrecord JSONを書き、`db-realization-plan -measurement`がそのまま読める。**実DBはCIとローカルfixtureでPASS**） |
| 実測結果の比較group（同一dataset/workload/Expectedのform一覧、条件違いの分離、重複identityの明示） | 実装済み（`CompareDBRealizationMeasurements`。`comparable`/`single-form`/`ambiguous-identity`を返し、順位付けはしない。`db-measure`と`db-realization-plan -measurement`の応答に`comparisons`として載る。候補に結んだレコードだけをgroupにし、unmatchedは入れない。**実DBはCIとローカルfixtureでPASS**） |
| 実測結果からの最適化の判断（どちらのformが速いかを決める） | **未実装**（比較groupは材料だけ。判断は別受入・Owner判断） |
| `tei validate`への組込み（参照整合・写像・result Data一致） | 実装済み（`internal/validation/contract_query_callable_realization.go`。native SQLと共通の検証経路を一箇所化） |
| `tei validate`でのstale宣言の検出 | 実装済み（宣言した`contract-revision`が現在のContract signatureと違えば警告で両digestを名指しする。宣言なしはunboundで警告しない。**保存を拒否するかはOwner判断で未実装**） |
| `tei validate`によるBindingのformとrealizationの一致検査 | 実装済み（環境・instance・provider・targetの解決、formごとのrealization件数。realization不在は警告、重複Bindingとform内の複数realizationはエラー。選択先のgateは読み取りの同じ規則） |
| 宣言型に従うCLI入力の変換（`tei db-call`／`tei db-measure`） | 実装済み（`std.integer`/`std.decimal`/`std.boolean`/`std.date`/`std.datetime`/`std.text`/`std.identifier`を規則で変換し、未対応std型・binary float・非date綴りは拒否。custom型はstorage表現を推測せずそのまま。**実DBはCIとローカルfixtureでPASS（std.date・std.decimalを実DBで観測）**） |
| `tei db-callables`（既存DB資産の発見：PostgreSQLの関数・procedureを読み取り専用で列挙） | 実装済み（`-catalog-schema`・`-out`。catalogの引数/結果text・volatility・rowset可否・宣言に使うformを返し、bodyの意味受理ではないことを明記。DSNは`TEI_DB_CALL_PG_DSN`。**実DBはCI（head cbc39aac3, run 48260073335）とローカルfixtureの双方でPASS**） |
| 既存DB objectのbody・引数型・結果形状の宣言との照合 | **未実装**（catalog textの発見まで。Contract Queryへの束縛は明示realization宣言と写像が行う） |
| 宣言callable realizationと実DB catalogのread-only照合（`tei db-callables -check-declarations -workspace`） | 実装済み（object存在・kind・宣言parameter名・function formのrowset有無をcatalog factsと照合し、`current`／`object-missing`／`object-ambiguous`／`argument-missing`／`argument-shape-unverified`／`catalog-scope-unverified`／`kind-mismatch`／`not-a-rowset`／`result-column-missing`／`result-column-unmapped`／`declared-not-executable`を返す。`TABLE(...)`の結果textでは従来の宣言列の存在照合を維持する。完全な構造化結果列（OUT/INOUT/TABLE・直接名前付き複合rowset）では必要列の欠落と未写像列を区別し、改名時は両方向の理由を残す。名前が未観測・無名の場合は全列照合をしたとはみなさない。**body・型・意味の一致は主張しない**。実PostgreSQL 16.14でPASS（ローカルfixture） |
| `tei business-procedure -db-realizations`（business-procedure step→Pattern binding→Contract Query→宣言formの接続） | 実装済み（解決済みstepのapplication-pattern参照をheader-detail binding経由でtargetへ接続し、form/status/callableを返す。manual/validation/unresolved/binding不在は推測せずstatusで名指し。**実行・Effect/Tx/冪等の判断はしない**。reference fixture＋reference workspaceでPASS） |

### 8.1 実DB観測の記録場所（履歴はPR本文とIssue #8183へ）

実PostgreSQL 16.14（ローカル使い捨てDocker fixture）での受入観測、CI実PostgreSQLスイート（run 48260073335・48269561199・48315395695）とbrowse CI（run 48315395456）のsuccess実績、および当時見つけて直した欠陥の記録は、**[PR #7962本文](https://github.com/hat47x/tei-platform/pull/7962)の履歴節**を正とする。この設計文書は観測値・CI run番号を履歴として保持しない（文書冒頭の自己規定）。

## 9. 受入条件と独立Expected

1. 同じContract Queryに対してnative SQLとprocedureを併記したWorldで、計画が**両方を候補として報告**し、実行可能なnative SQLだけを`selected`にする。procedureは`declared-not-executable`と理由つきで残る。database-function formはpostgres capabilityと揃えばnative SQLと並んで実行可能候補になり、両方実行可能なら計画は`ambiguous`になる（form選択はBindingの責務）。
2. native SQLだけのWorldで`selected`がちょうど一つ。二つにすると`ambiguous`で、どちらも選ばない。
3. input写像が欠けたrealizationは`rejected`で、理由`invalid-contract-mapping`を持つ。これが`selected`へ昇格しない。
4. `contract-revision`が現在digestと違うrealizationは`stale`として`rejected`。宣言が無い場合は`unbound`で、`current`とは表示しない。
5. provider capability表に無いproviderのrealizationは`rejected`で、`provider-does-not-compose-contract-query-execution`を持つ。
6. 宣言されたContract Queryにrealizationが一つも無い場合、フィルタ付きの計画は`none`と`no-realization-declared`を返す（黙って空にするのではない）。
7. 同じWorldから同じ計画byte列が得られる（並び順はidentityの辞書順）。
8. CLIの`-h`が引数と意味を説明し、`tei commands`の一覧と`acceptedCommands`が一致する（§8のCLI登録検査）。
9. callable realizationの参照・写像・result Data整合が`tei validate`の共有経路で診断される（不正なmappingなら`INVALID_CONTRACT_QUERY_CALLABLE_REALIZATION`、参照切れなら`UNKNOWN_CONTRACT_QUERY_CALLABLE_REALIZATION_*`）。
10. callable Executorは、同じtarget+providerにcallable realizationが**ちょうど一つ**あるときだけ実行し、複数ならerror、不在ならerror（別form・別providerへfallbackしない）。
11. callable realizationのinput不足・禁止NULLはRunnerへ到達する前に拒否され、raw resultの列が宣言と一致しなければSemantic rowへ変換しない。
12. `db-realization-plan`のinvocationは、宣言順のnamed argumentとnamed placeholderを描画し、**値をtextへ入れない**。描画できないprovider/formは理由を名指しし、別候補を選ばない。PostgreSQL procedureは`CALL`がrowsetを返さないため明示拒否する。
13. 宣言した`contract-revision`が現在のContract signatureと違えば、`tei validate`は警告で両digestを名指しする（`CONTRACT_QUERY_SQL_REALIZATION_CONTRACT_REVISION_STALE`・`CONTRACT_QUERY_CALLABLE_REALIZATION_CONTRACT_REVISION_STALE`）。宣言が無い場合は警告しない（unboundはdriftではない）。
14. 既存Environment解決・明示Executor Binding・Executor registryの境界から、callable executorをSQL executorの代わりに注入してContract Queryを実行でき、target・parameter・result mapping・Payloadが保存される（合成Runner。実DBは呼ばない）。
15. `contract-query-executor-binding`の`form`が実行形を決める。省略時は`native-sql`、`database-function`はcallable executorを組成し、function call text・parameter・result mappingが合成Runnerで確認できる。`stored-procedure`（PostgreSQL）はrowsetを返さないため組成時に明示拒否する。未知form・重複formはauthoring時に拒否する。
16. `tei validate`が、各executor Bindingの環境・instance・provider・targetを解決し、Bindingのformに対してrealizationがちょうど一つあるかを検査する。不在は警告（`CONTRACT_QUERY_EXECUTOR_BINDING_FORM_HAS_NO_REALIZATION`）、同一選択の重複Bindingはエラー、form内の複数realizationはエラー（`CONTRACT_QUERY_EXECUTOR_BINDING_FORM_REALIZATION_AMBIGUOUS`）。
17. 実PostgreSQLで、seedから手で書いたExpected（42→Ada／43→Grace、999→0行）と、独立SQL再読取、物理parameter名を変えた負例を照合する。DSN未設定のSKIPは成功とみなさず、CIの使い捨てPostgreSQLジョブで実行する（この環境では未実行）。
18. `-measurement` のレコードは、target・provider・実行形・callable objectの完全identityが一致する候補だけに結ばれる。dataset/workload/Expected digest・sample数・p50/p95・measuredAt・hostが欠けたレコード、未知field、`p50>p95`、`sampleCount<=0`は拒否する。複数レコードは平均せず並べ、一致しないレコードは`unmatchedMeasurements`に載せる。
19. 実PostgreSQLで、native SQLとdatabase functionを同じseed・Contract・Expectedで各30回実行し、全サンプルが期待行を返し、p50<=p95であることを確かめる。値はCIログへ記録し、どちらが速いかは主張しない（実DBはCIとローカルfixtureでPASSで、この環境では未実行）。
20. 同じ実DB試験で、観測サンプルから2つの測定レコード（native-sql／database-function）を組み、`ReadDBRealizationMeasurementsFromBytes` で受口へ読み戻し、`DeriveDBRealizationPlansWithMeasurements` が両formの候補へidentityで結び、記録したp50/p95と候補の値が一致し、unmatchedが0であることを確かめる（実DBはCIとローカルfixtureでPASSで、この環境では未実行）。
21. `tei db-call` が、宣言から解決した一つのdatabase-function realizationを実PostgreSQLで実行し、seedから手で決めた行（42→"Ada"）をJSONで返す。書き込みを行う関数はread-only transactionで拒否され、独立SQLの行数が変わらない。DSN未設定のローカルはSKIPとし、CIの使い捨てPostgreSQLジョブで実行する（この環境では未実行）。
22. `tei db-measure` が、宣言されたnative SQLとdatabase functionを同じdataset/workload/Expected/sample数で測り、formごとの測定レコードを出力する。各サンプルが独立Expectedと一致しない場合は記録せず停止する。出力レコードは`ReadDBRealizationMeasurementsFromBytes`で受口に受理され、dataset/workload/Expected digestが一致し、p50<=p95である（実DBはCIとローカルfixtureでPASSで、この環境では未実行）。
23. `tei db-callables -catalog-schema <schema>` が、実PostgreSQLのschemaから関数とprocedureを読み取り専用で列挙し、fixtureから手で決めたidentity・引数text・結果text・volatility・rowset可否・宣言formを返す。procedureには「CALLはrowsetを返さない」注記が付く。列挙はbodyの意味受理ではない（実DBはCIとローカルfixtureでPASSで、この環境では未実行）。
24b. `tei db-call`が、宣言された`std.date` input（YYYY-MM-DD）をdateとして実PostgreSQLの関数へ渡し、seed由来の行を返す。非date綴りは接続前に変換規則で拒否する。rulesの無い`std.*`はtextとして束縛しない（実DBはCIとローカルfixtureでPASSで、この環境では未実行）。
24. 測定レコードの比較groupは、target/provider/dataset/workload/Expectedが同じdigestのものだけをまとめ、`comparable`/`single-form`/`ambiguous-identity`を返し、entriesをform順に並べて数字を変えない。dataset・workload・Expectedのいずれかが違うレコードは別groupになる。空入力ではgroupを作らない（実DBの`db-measure`はCIで、この環境では未実行）。
25. `db-realization-plan -measurement` は、候補へidentityで結んだ測定レコードだけを`comparisons`groupへまとめ、unmatchedレコードを含めない。両formの測定が同じ条件ならstatusは`comparable`でentriesは2、片方だけなら`single-form`になる。
29. 同じidentityの測定でもdataset/workload/Expectedが異なればintakeは別の問いとして受け、planは別々の比較groupとして並べる（実DBの`db-measure`2条件→planで2 groupを確認）。同一identity・同一dataset/workload/Expectedの重複だけはambiguousとして拒否する。
30. `tei db-measure -records-dir <dir>` がformごとのmeasurement record JSONを書き、`db-realization-plan -measurement`がそのファイルをそのまま受け、比較groupを作る（実DBのproducer→intake→planをproduct CLIで確認）。
26. `tei view -environment` が、Bindingの`form database-function`を選んだときに既存のDB function経由で実PostgreSQLの明細を読み、seed由来の行と独立fixtureのRule回答を照合できる。native SQL realizationが無い場合はcoverageを`complete`と主張しない（ローカル実PostgreSQLでPASS）。
27. `tei db-callables -check-declarations -workspace <ws>` が、Workspaceのcallable realizationを実PostgreSQLのcatalog factsと照合し、fixtureから手で決めたstatus（present function→`current`、missing function→`object-missing`、procedure→`declared-not-executable`、`TABLE(...)`に無い宣言result column→`result-column-missing`）を返す。実行はしない（実DBはローカルfixtureでPASS）。
28. `tei db-call` の`std.decimal`入力（exact decimal spelling）が実PostgreSQLの`numeric` parameterへ届き、seed由来の行を返す。JSON numberや指数表記は接続前に拒否する（実DBはローカルfixtureでPASS）。

期待は実装の出力から取らず、上記の規則から手で書く。§8の「実装済み」は、これらの試験が実際に走った範囲を指す。

## 10. 主張しないこと

- native SQL・procedure・functionのいずれも、**Contractの業務意味と同値であることをこの層は証明しない**。
- 既存DB資産の再利用は、**現在のDB objectの存在・版・権限を観測した結果ではない**。
- `selected`は「この候補が正しい」ではなく「宣言上、実行可能な候補がこれ一つ」である。
- `current`は「今のDBと一致している」ではなく「宣言したContract signatureと現在のContractが一致している」。
- 計画は性能を測っていない。実行形の選択を最適化の証拠にしない。
- call-textの描画は実行ではない。`db-realization-plan`のinvocationは、関数のIN引数名やrowset形状をDBから読んだ結果でも、呼出しが成功した証拠でもない。
- 実DBのprocedure/function呼出し、実Rowset、Consumer受領は、この切片の後にそれぞれ独立に受入れる（#2586・#2514）。

## 11. 引継ぎ（次の作業候補）

1. **callable executorの残り**。境界・PostgreSQL database functionのrunner・product Read経路の組込みは実装済みで、実PostgreSQLの製品Read経路でも通った（`TestCallableRealizationReadsThroughTheProductViewPath`）。次はprocedure形をどう扱うか（rowsetを返すProvider機能があるか）をOwner判断へ戻す。
2. **実DBでのobject観測**。procedure/functionの存在・引数型・返却列を実カタログから観測し、宣言との差分を返す。これは§4の写像検証とは別の資格であり、実DB試験として#3270の棚卸しへ接続する。
3. **性能の実測**。#2018のWorkloadで、native SQL／procedure／function／アプリ側処理のp50/p95を同じExpectedで比較する。結果同値性の検証と性能比較を同じ表に混ぜない。
4. **`tei validate`への組み込み**。staleな`contract-revision`を保存時に拒否するか警告にするかはOwner判断。現時点では計画の読み取り専用状態であり、保存を止めない。
5. **既存SQL fileのasset revision**。native SQLのsource digestはSource Indexの版で追える。procedure/functionのbodyはWorkspace外なので、asset revision宣言とDB観測を分ける（§5）。

## 12. 実装位置（現行mainの読み取り）

- `internal/database/model.go`（`QueryContract`・`QueryInput`・`ResultCardinality`）
- `internal/realization/contract_query.go`（`ContractQueryTarget`）、`contract_query_sql.go`（native SQL realization）、`callable_realization.go`（本設計のcallable realization）、`mapping_validation.go`（実行形で共有する一つの写像規則）、`contract_signature.go`（digestとdrift）
- `internal/syntax/contract_query_realization.go`（keywordで実行形を決めるdispatch）、`contract_query_callable_realization.go`（callable構文）
- `internal/workspace/contract_query_sql_realization_loader.go`（両形式の読込み・authoring位置の追跡）
- `internal/operations/db_realization.go`（読み取り専用の計画投影）、`cmd/tei/cli_db_realization_plan.go`（CLI入口）。測定レコードを候補へ結び、matched分から`comparisons`を作る
- `internal/operations/db_realization_measurement.go`（測定レコードの検証・identity結合。平均しない）
- `internal/validation/contract_query_realization_common.go`（native SQLとcallableで共有する参照・写像・result Dataの検証規則）、`contract_query_callable_realization.go`（callableの診断コード）
- `internal/dbcallexpr/render.go`（provider別call textの描画規則。planとrunnerが同じ規則を使う）
- `internal/driver/queryruntime/callable/executor.go`（callable realizationの選択・検証・写像・実行境界）
- `internal/driver/queryruntime/postgres/callable.go`（PostgreSQL database functionのcall-text runner。procedureは明示拒否）
- `internal/driver/contract_query_sql_result.go`（native SQLとcallableで共有するraw result→Semantic row写像）
- `internal/syntax/contract_query_executor_binding.go`（Bindingの`form`宣言）・`internal/realization/contract_query_binding.go`（`EffectiveForm`）・`cmd/tei/cli_contract_query_executor_composition.go`（formからのexecutor組成）
- `cmd/tei/cli_db_call.go`（`tei db-call` の直接入口。read-only transaction・環境変数DSN・JSON入力）
- `cmd/tei/cli_db_call_inputs.go`（宣言型に従うCLI入力の変換。未対応std型は拒否、custom型は推測しない）
- `cmd/tei/cli_db_measure.go`（`tei db-measure` の測定producer。Expected照合・formごとの測定レコード）
- `cmd/tei/cli_db_callables.go`（`tei db-callables` の既存資産発見。catalog列挙・宣言formの提示）
- `internal/operations/db_catalog_declaration_check.go`（宣言callableとcatalog factsのread-only照合）
- `cmd/tei/db_callable_product_path_pg_test.go`（製品Read経路（`tei view -environment`）がcallable realizationで実DBを読む受入試験）
- `internal/operations/db_realization_comparison.go`（測定レコードの比較group。条件一致の分離・順位付けなし）
- `internal/driver/queryruntime/sql/executor.go`（既存のnative SQL Executor。本設計は変更しない）

## 13. Data Script・業務処理への拡張境界（判断は[Issue #8183](https://github.com/hat47x/tei-platform/issues/8183)で確定）

この機能は**標準QueryのDB実現展開**までを実装した。Data Script・業務処理のDB実現は同じ「既存DB資産を明示宣言で再利用する」形を採れるが、業務意味・Effect・Tx・冪等の正本は別Ownerにあり、ここでは境界だけを固定する。

### 13.1 この文書が決めないこと

- 新しいData Script DSL・Parser・Scheduler・Workflow Engine・Journalを**作らない**。
- 業務処理のロジックを、自動翻訳でprocedure/function bodyへ**書き換えない**。bodyはDBの正本である（§5）。
- 「procedureを宣言した」ことを、業務意味の受理・Effectの許可・Tx境界の確定の**代わりにしない**。

### 13.2 既存Ownerと再利用する材料

| 対象 | 既存の正本 | この機能が再利用できるもの |
| --- | --- | --- |
| 業務処理の意味（入力・出力・結果・Effect） | `semantic.Capability`・`semantic.RunPlan`（#2622・#2502） | 型付き入出力、Outcomes、Effectの宣言 |
| 実行・Tx・冪等・回復 | #1129・#1130・#1174・#4502 の実行Owner | 既存のOperation/Entry境界（新しい実行Engineを作らない） |
| 既存DB objectの発見 | `tei db-callables`（§8） | 関数・procedureの引数text・volatility・rowset可否・宣言form |
| 測定の比較基盤 | `tei db-measure`・比較group（§6） | dataset/workload/Expectedを固定したform比較 |
| 保守の判定 | `ContractSignature`・`tei validate`（§7） | stale判定・Binding/form検査の語彙 |

### 13.3 将来の最初の縦断候補（read-only planのみ）

1. **業務procedureの宣言**（未採用）: `semantic.Capability`の一操作に対し、実行形（procedure/function）・object identity・引数/結果写像・Effect種別・Tx境界・冪等キーを**別々の欄**で宣言する。TEIはbodyを読まない。
2. **read-only計画**（未採用）: `db-realization-plan`と同じ形で、宣言された業務procedure候補を列挙し、Effect・Tx・冪等の宣言が欠けていれば`not-executable`と理由を名指す。**実行はしない**。
3. **受入の分離**（未採用）: 実DBでのbody観測、Effectの実適用、冪等再送、回復の照会は、それぞれ独立の受入として設計する（この機能の写像検証とは別資格）。

### 13.4 この境界での未実装（明示）

- 業務処理のDB realizations（Capability操作欄からの実行・RunPlan接続・書込み）: **未実装**（D1で宣言欄の所在は確定。実装は#2622/#1129/#2502の後続）
- Effect/Tx/冪等キーの宣言欄と、その検証: **宣言欄の所在は確定（D1=A）**、具体欄の実装は**未実装**
- bodyの引数型・rowset形状と宣言の照合: catalog textの名前照合まで実装（`db-callables -check-declarations`。構造化引数情報で必須入力の未写像・OUT/TABLEの入力扱い・既定値の省略を区別する増分を追加（新headの実DB検証待ち）。variadicはargument-shape-unverified、overloadは曖昧のまま。スキーマ絞込みの範囲外と、絞込み下の非修飾名の不在・一意性はcatalog-scope-unverifiedとし、観測範囲の制約を名前解決や不存在の証明に読み替えない。PostgreSQLの除外system schemaも未照合。既存PostgreSQL Providerの共通Queryerを使うReadRoutinesへroutine取得を移し、OUT/INOUT/TABLEの名前を構造化して照合する（新headの実DB検証待ち）。直接名前付き複合rowsetの物理列を取得し、削除済み属性を除外する増分は#8635で実PG・全CI成功。動的record等の未観測形状は未照合のまま。構造化された完全な名前一覧ではSELECT * の実行時写像と整合するよう未写像列も報告する増分は#8639で全23 CI成功・統合済み。既存ReadRoutinesで物理parameterの順序・mode・型の名前空間と型名、直接複合型属性の物理型とatttypmodを取得し、従来の名前一覧は同じ観測から導出する増分を追加（新headの実DB・CI未確認）。domain/arrayのcatalog identityを保持し、routine parameterの型修飾を推測しない。関数のprorettypeの名前空間・型名も構造化し、scalar/domain・record・直接複合型を区別する。SPに関数戻り型を付与せず、OUT/INOUTをparameterとして保持する（#8655統合済み、最終headの実PG対照成功、全CIは確認途中）。物理型の直接pg_type情報（typtype、domainの基底型・typtypmod・typnotnull、typelemの参照先）を追加する増分では、引数・複合属性・関数戻り型に共通の観測を適用する。domainの制約全体、配列の完全な型解決、値域・意味型の適合、body・依存先・実行資格の保証は後続）
- 性能比較からの自動選択・最適化の判断: **未実装**（D4=順位付けなし。将来は#2387/#4120と接続）

### 13.5 引継ぎ

宣言欄の所在は[Issue #8183](https://github.com/hat47x/tei-platform/issues/8183)のD1で確定済み（§13.6）。後続実装は既存担当Issue（#2622・#2502・#1129・#1130・#2387・#4120）へ接続し、新しい正本をこの文書に作らない。

### 13.6 Owner判断の結果（[Issue #8183](https://github.com/hat47x/tei-platform/issues/8183)で確定）

判断依頼への回答は[Issue #8183](https://github.com/hat47x/tei-platform/issues/8183)を正とする。確定した結果だけをここに残す:

- **D1（Effect・Tx境界・冪等キーの宣言欄）= A**: 意味契約としてのEffect分類は既存`semantic.Capability`の操作欄を正本とする。実行順序・具体的Tx境界・冪等キー値の束縛はRunPlan、確定・再試行保証はProvider/Host、確定結果は既存Receipt/Evidenceの責務。Data Ruleの意味正本は#1129に残す。未宣言・未受理・保証不足は理由付き`not-executable`。結果不明を未作用とみなして再試行しない。「受理」は状態ではなく、CapabilityがEffectとReceiptを宣言しProviderが対応していることの読み替え。
- **D2（Data Script構文）= A**: 新しいDSL・Parser・意味正本を作らない。Data Scriptの構文・Parserは担当Owner側に委ねる。DB実現の宣言と設計境界までを本PRの範囲とする。
- **D3（procedure formの実行）= A**: 宣言・catalog発見/照合のみ。実行は明示拒否、暗黙fallbackなし。これは恒久的なSP実行禁止ではない。既存Native SQL/Procedure/Function/Trigger/Constraintの再利用と、TEI標準記述からのDB内実現生成を第一級の発展対象とし、#2622等でProvider capability・型付き入出力・Outcome写像・Tx/Effect/冪等・認可と独立実DB受入を設計する。bodyの正本は`Database.Ownership`で分ける（`external-observed`は外部が持ちTEIは同定と写像のみ、`managed-here`はTEIが生成する本体をSourceのversioned migrationの版として出す）。
- **D4（比較groupからの選択）= A**: 同一dataset/workload/Expectedの比較材料を返し、順位付け・暗黙選択をしない。選択はBindingの明示変更だけで行い、その変更はGitのPRとCIを通す。
- **D6（CI受入）= A**: ランナー回復を待ち、新headで必須CIを実行してから統合判断する（DSN追加提供不要）。
- **D7（business-procedure接続）= A**: 解決済み業務step→既存pattern binding→Contract Query→realizationの読み取り専用投影を含める。未解決/manual/non-patternは推測接続せず、RunPlan/Effect実行や意味受理には拡張しない。
- **D8（記録場所）= 本Issueを正とする。** 後続実装は既存担当Issueへ接続し、重複起票・新規共通型・第二Runnerを避ける。

後続の分担（PR-1〜PR-5）は[Issue #8183](https://github.com/hat47x/tei-platform/issues/8183)の回答本文を正とする。
