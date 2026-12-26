# データモデルと物理DBの往復：差分・移行・逆解析・互換性の設計

- **役割**: 複数のIssueにまたがる機能設計。データモデル（受理済みの意味）と物理DBのあいだを往復する五つの作業——差分検出、スキーマ変更、データ移行、既存DBの逆解析、互換性検査——を、どの層が何を決めるかという境界として定める。
- **正本との関係**: 本書は設計の本文であり、状態の正本ではない。作業の進行はIssue、採用した設計判断はADR、現行実装の構成は[アーキテクチャ](../../docs/architecture.md)、実装状況は[実装状況](../../docs/status.md)が正本である。段階的な移行の語彙は[意味の変更に伴う既存データの移行設計](SEMANTIC_CHANGE_DATA_EVOLUTION_DESIGN_2026-10.md)を先例として参照し、本書はその語彙を実装の層へ落とす。
- **状態**: 実装前設計と実装済みの現行基線の混在。§3〜§7の各節は、実装済みの入口と、まだ無い判定を分けて記す。
- **対象範囲**: TEIが扱う物理スキーマ（PostgreSQLを主対象）について、望ましい状態・実際の状態・差分・未確定・変更の段階・既存行の影響・既存の利用側への互換性・観測から意味候補への読み替えを扱う。業務データの値そのものの変換規則の構文、本番CDC、異種DB間の移行、Ownerによる意味受理は扱わない。
- **根拠**: `internal/database/schemadiff`、`internal/database/changeclass`、`internal/database/migration`、`internal/database/reconcile`、`internal/database/schematosemantic`、`internal/releaseplan`、`internal/syntax`、`cmd/tei` の実装と試験。関連課題は[#4125](https://github.com/hat47x/tei-platform/issues/4125)（移行互換性ゲート）、[#5877](https://github.com/hat47x/tei-platform/issues/5877)（変更の互換性・DB移行を既存手順で確認する）、[#1126](https://github.com/hat47x/tei-platform/issues/1126)（業務キー・PK・履歴）、[#1192](https://github.com/hat47x/tei-platform/issues/1192)。
- **結論を出していない範囲**: §8に記す。

## 1. なぜ五つを一つの設計として扱うか

五つの作業は、同じ一つの問いに別の側から答える。**このデータモデルとこの物理DBは、同じものを指しているか。** 差分検出は「どこが違うか」を、スキーマ変更は「どう一致させるか」を、データ移行は「揃えるために既存の値を書く必要があるか」を、逆解析は「DBから読んだ形がモデルの候補になるか」を、互換性検査は「揃える途中で古い利用側が壊れないか」を答える。

これらを別々に設計すると、同じ失敗が五つの入口から入る。**構造は一致したが既存行が制約を満たさない**、**DDLは適用できたがデータ手順が黙って捨てられた**、**候補モデルは読めたが列の型が往復しない**、**差分は小さいが古いReaderが参照する列が消える**。どれも「成功」と表示される経路から入る。

本書が定める境界は一つである。**各層は、自分が判定したことと判定していないことを、応答の中に書き分ける。** 空の結果、空の一覧、`ok`、`compatible` は、それだけでは安全の証明にしない。

## 2. 五つの層と、それぞれが決めること

| 層 | 入力 | 決めること | 決めないこと |
| --- | --- | --- | --- |
| 差分検出（`schemadiff`） | 望ましい物理スナップショット、実際の物理スナップショット | 構造として何が違うか。比較できないものは`Unresolved`として変更にしない | その差が安全か、どの段階で行うか、既存行が満たすか |
| 変更の分類（`changeclass`） | 差分、既存行の観測（任意） | 各変更を、既存の利用側から見てどの段階（expand/populate/contract）が運ぶか。既存行を書く必要があるか。値を失うか | 適用してよいか。SQL、順序、トランザクション |
| スキーマ変更（`migration`） | 差分、観測、Definition | どうSQLにするか。適用直前の再観測と一致するか。破壊的変更の前提が揃うか | データの変換規則の意味、既存行の完全性 |
| データ移行（`migration`のdata/verify） | Definition のdata手順とverify手順 | データ手順を実行したか。verifyの測定値が宣言した期待と一致するか | 変換が業務的に正しいか。取り消しの可否 |
| 逆解析（`schematosemantic`） | 実際の物理スナップショット | どんな意味モデルの候補になるか。その候補が何を引き継ぎ、何を落としたか。型が往復するか | 受理済みの意味。業務キー。値 |
| 互換性検査（`reconcile`） | 差分、既存行の観測（任意） | その差分を適用すると古いReader/Writerが動き続けるか | 古い利用側が実在するか。契約版の互換（`database/release`が別に答える） |

**一つの語彙を共有する。** 変更の分類は`releaseplan.ChangeClassification`として段階名（`expand`/`populate`/`contract`/`undetermined`）を使う。新しい段階の梯子を作らない。段階の正本は`releaseplan.Phase`のままである。

**一つの観測を共有する。** 既存行の件数は`postgres.ConstraintDataCheck`が持ち、`changeclass.ConstraintRowCounts`へ写して分類と互換性の両方が読む。観測を二度作らない。観測が無いことを「0件」と読まない規則も一箇所に置く。

## 3. 差分検出：比較できないものを変更にしない

`schemadiff.Compare`は、プロバイダ式のテキスト差や識別子の継承差を**変更にせず**`Unresolved`へ送る。理由は、テキストが違うことが意味の違いである証拠にならないからである。`Unresolved`がある差分は、SQL化の入口（`migration.Render`、`migration.Plan`）が拒否する。**未確定を変更として数えないので、未確定があるまま適用へ進む経路が無い。**

差分は既存の変更種別（`create-table`から`index-state-drift`まで）だけを出す。種別を増やすときは、§4の分類表にも答えを書く。分類が無い種別は`undetermined`になり、expandへは落ちない。

**Mapping から物理の表を作るのは一か所だけである。** 差分の両側は、同じ一つの実現から作る。目標側は `persistence.RealizeDesired` が mapping 集合から作り、比較対象（artifact の表定義が含む形も、観測したスナップショットも）はその実現と同じ形で揃える。`internal/artifact` の表定義スナップショットは独自の組み立てを持たず、`RealizeDesired` を呼んで対象の表を取り出すだけにした。二つの組み立てがあると、宣言どおりのデータベースに対して「同じはずの両側が違う」差分を出す。これは #7154 の受入7 が求めた形であり、`internal/artifact` に `physical.Table` の組み立てが残っていないことを試験で固定している。委譲で表に出た事実は三つ: 索引は方針の既定（方法・unique の NULL 扱い）を伴う、無名の unique 制約は方針の命名規則で名前を持つ、名前空間はプロバイダの規則が決める（PostgreSQL では宣言どおり）。foreign key の参照先 mapping を呼び出し側が持たない場合に限り、参照先の表と列を宣言の識別子からそのまま述べる（解決したふりをしない）。

### 3.1. 比べる前に断る入力と、変更にせず知らせる差

比較は、名前の大文字と小文字を区別しない。そのため、同じ名前が2つあると、どちらを指すか決められない。片方を選んで進めると、もう片方の列を消す計画になり得るので、比べる前に断る。

| 入力 | 扱い | 判定する場所 | PR |
| --- | --- | --- | --- |
| 宣言した名前に、大文字と小文字だけが違うDBの表・列・索引が2つ以上当たる | 断る | `refuseNamesDifferingOnlyInCase` | [#9354](https://github.com/hat47x/tei-platform/pull/9354) |
| 同じ名前の表、または同じ表の同じ名前の列・索引を、2回宣言している | 断る | `refuseRepeatedDeclarations` | [#9359](https://github.com/hat47x/tei-platform/pull/9359) |
| 同じ表名を、スキーマ付きとスキーマなしの両方で宣言している | 断る。どのスキーマかは接続で決まり、同じ表かもしれないため | `refuseUncertainSchema` | [#9359](https://github.com/hat47x/tei-platform/pull/9359) |
| 値の意味が同じか決められない差（`Unresolved`） | 比較の結果に残す。SQLにする時点で、対象の名前と両方の値を出して断る | `RequireResolved` | [#9458](https://github.com/hat47x/tei-platform/pull/9458) |
| DBにあるが、宣言では書けない動作（`Undeclared`。今は外部キーの更新時の動作） | 変更にせず、知らせる。ほかの変更は止めない | `diffTable` | [#9465](https://github.com/hat47x/tei-platform/pull/9465) |

上の3つは`schemadiff.Compare`の中で断るので、これを使う`schema-diff`、`change-classification`、`plan-migration`、`database-reconcile`、`desired-schema -format sql`に同じように効く。

## 4. 変更の分類：段階とデータの必要を別々に答える

`changeclass.Classify`は変更ごとに三つを返す。

1. **段階**（`class`）: その変更を、古い利用側から見てどの段階が運ぶか。
2. **データ移行の必要**（`dataMigration`）: 既存行を書かないと成立しないか。`not-required`/`required`/`undetermined`。
3. **値の損失**（`destructiveness`）: 適用すると保存済みの値が失われ得るか。

**この三つを一つの値にまとめない。** 一意制約の追加は、既存行が全て満たしていても**古いWriterにとっては制限の追加**である（段階は`contract`、データは`not-required`）。逆に既定値付きの必須列の追加は、既存行へ既定値を書くので**データの決定**である（段階は`populate`、データは`required`）。一つの値にまとめると、どちらかの答えが消える。

判定の規則:

| 変更 | 段階 | データ | 値 |
| --- | --- | --- | --- |
| 表の作成、同一差分が作る表への列・制約 | expand | not-required | keeps |
| 任意列の追加 | expand | not-required | keeps |
| 既定値付きの必須列の追加 | populate | required | keeps |
| 既定値の無い必須列の追加 | contract | undetermined（表が空かの観測が無い） | keeps |
| 列・表の削除 | contract | not-required | loses |
| 任意化（required→optional） | expand | not-required | keeps |
| 必須化（optional→required） | undetermined（既存NULL件数の観測が無い） | undetermined | keeps |
| 型の変更（必須化を伴う場合も含む） | contract | undetermined（既存の値が変換でき、変換後もキー・制約・NOT NULLを満たすかの観測が無い） | undetermined（拡大か縮小か未観測） |
| 既定値の変更・削除 | contract | not-required | keeps |
| 主キーの追加（既存表） | contract（`populate`でなく） | 既存行の件数で決める | keeps |
| 主キーの置換（キーを広げる場合も含む） | contract | 既存行の件数で決める | keeps |
| 主キーの削除 | contract | — | keeps |
| 一意制約・外部キーの追加（既存表） | contract | 既存行の件数で決める | keeps |
| 一意制約・外部キーの削除 | expand | not-required | keeps |
| 制約名の変更 | expand（観測が古ければ undetermined） | not-required | keeps |
| 索引の追加・削除・状態の修復 | expand | not-required | keeps |
| 未知の種別 | undetermined | not-required | undetermined |

**既存行の件数は、観測が無ければ`undetermined`にする。** 件数0は「観測して0だった」ときだけ0と読む。制約が比べる列の型を同じ差分が変えるときは、変更前の型で数えた0件を答えにせず`undetermined`にする（`varchar(7)`の`AB`と`AB `は、`char(7)`では等しい）。観測に失敗した理由は応答に残す。これは[意味の変更に伴う既存データの移行設計](SEMANTIC_CHANGE_DATA_EVOLUTION_DESIGN_2026-10.md)§2の「観測できない場合は`unresolved`とし、件数ゼロとはみなさない」を、実装の型で表したものである。

## 5. スキーマ変更とデータ移行：適用境界を二つに分ける

PostgreSQLの適用境界は二つの関数に分かれる。

- `ApplyPostgresWithFreshObservation` はスキーマ側。適用直前にスナップショットを再観測し、計画時のSQLと一致しなければ実行しない。破壊的な表削除には、パーティション観測の完全性と既存行の制約充足を要求する。
- `ApplyDataSteps` はデータ側。`data`手順と`verify`手順をDefinitionの順に実行する。**別のプロバイダのSQL、空のSQL、期待件数を宣言しない`verify`は拒否として返し、黙って飛ばさない。** 実行済みの手順と拒否した手順を分けて報告する。

**分ける理由は二つある。** 第一に、スキーマ変更とデータ変換を同じトランザクションに混ぜると、PostgreSQLでは遅延トリガーの処理と衝突して失敗し得る。第二に、権限が違う。スキーマ変更の権限だけを持つ呼出し元が、データ手順を実行してはならない。

**data手順は書き方の性質を宣言できる。** プロバイダの後に`idempotent`（同じ手順を二度実行しても同じ状態に着く）、`batch <件数>`（1回のトランザクションで書く上限）、`reversible`（Definitionが宣言する回復方針で戻せる）を書ける。いずれも任意で、各一度まで。宣言の無い手順は、宣言のある手順と同じ経路で動く。**宣言が無いことを「繰り返しても安全」とは読まない。** 適用境界は宣言を実行結果に写す。実施するのは報告までで、冪等性の実証（再実行して同じ状態を確かめる）は別の問いである。`reversible`の宣言は、Definitionの回復方針が`not-reversible`のとき矛盾として拒否する（`tei validate`はerror、適用境界の実行は回復方針の仕事のまま）。

**適用は履歴に記録され、再実行は宣言と履歴で判定される。** `ApplyDataStepsWithHistory` は、main が独自に実装した宣言移行の履歴表（`tei_migration_history`、`RecordAppliedMigration`）を読んでから data 手順を実行し、verify 手順の照合が全部通った後に適用を記録する。履歴が「適用済み」を述べるとき、**data 手順がすべて idempotent を宣言していれば再実行は報告付きでスキップ**され、一つでも宣言の無い手順があれば再実行は拒否される。checksum が違う記録（diverged）と failed の記録は、宣言にかかわらず拒否する — idempotent の主張は一つの内容を cover するのであって、すべての内容を cover するのではない。記録は呼び出し側のトランザクションを通して書かれ、この境界が自らトランザクションを開くことはない。この経路が埋める隙間: main の宣言適用は期待件数を照合せず、自分の従来の `ApplyDataSteps` は履歴を記録しなかった。

**適用を記録するとき、接続したサーバーの同一性も残す。** 履歴の行は `server_identity`（`inet_server_addr()` と `inet_server_port()` が示す接続先）を持つ。次の適用は、履歴が述べるサーバーと今の接続先が同じかを確かめ、違えば拒否する。Workspace の `database-instance` は定義と provider を宣言するだけでホストを宣言しないため、「同じ名前のDBを持つ別サーバー」を宣言から照合することはできない。記録した値との比較で検知できるのは、**資格情報の値が後から別サーバーを指すようになった**場合である（東西の変数を最初から入れ替えた状態は、記録が無いので検知できない）。Unix socket 接続では接続先のアドレスが無いため記録せず、比較もしない — この限界は黙って通すことではなく、記録が無いことを明示する。履歴の既存行は列の追加前に書かれていることがあるので、空の `server_identity` は比較から外す。2026-12-12 より前のTEIが作った履歴表にはこの列がなく、適用も `database-reconcile` も `column "server_identity" does not exist` で止まる。履歴表の所有者が次の文を一度実行すれば、履歴を残したまま続けられる。履歴表も観測に入るので、列を足す前に観測した `based-on` は使えなくなる。観測し直す。TEIは自動では足さない。足す文は列がある表でも所有者を要求し、履歴の追加だけを許した役割の適用を止めるためである。履歴表があるDBでは、適用する役割に要る履歴表の権限は `SELECT` と `INSERT` だけで、スキーマの `CREATE` は要らない。

```sql
ALTER TABLE public.tei_migration_history ADD COLUMN server_identity text NOT NULL DEFAULT '';
```

**履歴を比べる側も、その履歴がどこで書かれたかを見る。** `database-reconcile` が `-history-dsn` で履歴を読むとき、行の `server_identity` と今の接続先を比べ、違えば結果の finding に `history-from-another-server` を足して両方のサーバーを名指す。比較そのものは止めない — 復元したコピーの履歴をこの Workspace と比べるのは正当な読みであり、拒否すると利用者が求めた状態の一覧を隠すことになる。finding は「その状態一覧は別のデータベースの過去を述べている」と言う事実であり、どちらを正とするかは人が決める。履歴が複数のサーバーを名指す場合も一つに畳まず全部を出す。履歴ファイル（`-history`）には接続の session が無いため、この比較はしない。Unix socket の接続では接続先のアドレスが無く、記録も比較もできない — 記録が無いことを黙って通すのではなく、比較しないと明示する。

**verify手順は、二つの宣言のどちらかで検査を決める。** 一つは期待件数 `verify sql postgres expect 0 { ... }` で、測定値を0と比較するのは0を期待したと宣言した場合だけである。もう一つは違反行 `verify sql postgres violations { SELECT ... }` で、SQLが返した行そのものを違反として扱う（1行でも返れば不成立）。同じSQLでも二つの宣言は反対の答えを出し得る（違反0件の `COUNT(*)` は値0の1行を返す）ため、片方から他方を推測しない。両方を同時に書くのは文法エラーである。`expect`句と`violations`句は任意なので、句より前に書かれたSourceはそのまま読める。

**両方の宣言を、宣言適用と段階適用の両境界が同じように扱う。** 宣言適用（`ApplyDeclaredStepsInLockedTransaction`）は、件数宣言なら1行1列の数値クエリを要求して測定値と比べ、`violations`なら単一の SELECT/WITH を行の有無だけ読む形に包んで判定する。段階適用（`ApplyDataSteps` / `ApplyDataStepsWithHistory`）も同じ判定を持ち、`violations`は `SELECT count(*) FROM (<sql>) AS tei_violation` に包んで、その境界が持つ整数を読む query 関数で違反行数を測る（呼び出し側の関数を増やさない）。単一の SELECT/WITH でない SQL はどちらの境界でも包む前に拒否する — 任意の文を数に包むのは推測になる。失敗した検査は履歴行を書かない。

**宣言が無い`verify`の扱いは、Source の互換性と適用の安全で強さが違う。** 適用境界（`ApplyDataSteps` と宣言適用）は拒否する。実行しても比較する相手が無いためで、これは手順の実行を止める強い拒否である。`tei validate`は警告（`MIGRATION_VERIFY_EXPECTATION_UNDECLARED`）にする。**警告に留めるのは、句より前に書かれたSourceが検証を通り続ける必要があるからである** — 参照Workspaceの移行がまさにその形で、errorにすると製品の入口の`tei validate`が自分の受理済みSourceで落ちる。Sourceの互換性と適用の安全を同じ強さで扱わない。

**`tei validate`も二つの宣言を区別する。** 警告（`MIGRATION_VERIFY_EXPECTATION_UNDECLARED`）を出すのは、`expect` も `violations` も持たない `verify` だけである。適用境界が実行する宣言を「宣言が無い」と警告すると、著者に動いている宣言を書き換えさせることになるため、検証と適用で同じ宣言を同じ意味に読む。

**データ手順は取り消さない。** 適用境界はデータを書いた後に巻き戻さない。戻すのはDefinitionが宣言した回復方針（`forward-fix`/`explicit-rollback`/`not-reversible`）の仕事であり、境界が推測する仕事ではない。

**指示（`instruction`）は散文であり、実行も比較もしない。** モデル由来の計画は末尾に「再観測して目標の物理スキーマと比べる」という指示を必ず積む（`planWithRenderer`）。指示は SQL も宣言された期待値も持たないので、`ExecutableStepKinds` に含めず、適用境界は実行しない。それでも**宣言には残す**: 宣言の文法は `instruction { <散文> }` ブロックを持ち、`RenderSource` は本文ごと描画し、`syntax.ParseMigration` は `StepInstruction` として読み戻す。落とすと、計画が述べた確認を宣言が述べない状態になる（data 宣言や `expect` の件数を落とさないのと同じ理由）。本文は Definition の一部なので指紋に含まれ、**散文だけを変えた版は別の版**として扱われる — 記録した版が述べていた確認と、今の版が述べる確認は違うからである。散文が空の指示は、何も述べないブロックになるので `RenderSource` が名指して拒否する。

**PostgreSQLで型が組にならない外部キーは、計画の時点で断る（所有者が採用、2026-12-23、#5877）。** 宣言した両側の列の型が外部キーにできない組なら、行の内容にかかわらず適用は42804で失敗する。`plan-migration` と `desired-schema -format sql` は、その計画が外部キーを追加するとき、または宣言した外部キーの列の型を変えるときだけ、理由を示して止まる。同じ型のほかに通すのは、`varchar` と `text`、`date` と `datetime-tz`（どちらも両方向）、`int64` から `decimal` への参照である。PostgreSQLの規則なので、`tei validate` とほかのプロバイダでは断らない。

**途中で組にならない計画も断る（所有者が採用、2026-12-24、#5877）。** PostgreSQLは、既にある外部キーを列の型を変える文ごとに確かめる。両側の型を同時に変える計画は、変更後の型が組になっていても、片側だけが新しい型になった時点で42804になることがある（`int64` の両側を `text` にする場合など）。計画の文を順にたどり、その時点でDBにある外部キーが組にならなければ、理由を示して止まる。同じ計画の後の文で外す外部キーも対象に含む。判定するのは、宣言できる8つの型どうしのときだけである。既存のDBには `int4`、`char(n)`、`timestamp` など宣言できない型もあり、組になる型の表はそれらを含まない。その型を含む途中の組は断らず、適用時の42804に任せる（1つのトランザクションならDBは変わらない）。文の並べ替えと、外部キーを外して付け直す計画の生成は行わない。外部キーだけを外す版、型を変える版の順に分ければ計画できる。既存の表への外部キーの付け直しは `plan-migration` が描画しないので、利用者のSQLで行う。

### 5.1. 生成アプリの `migrate`（#7154 L5）

**生成バイナリは明示の `migrate` サブコマンドを持つ。** `query`・`command`・`validate` は既存のDBに対してだけ動き、暗黙に移行しない（未存在のDBは作らず、「database not initialized」で止まる）。`migrate` が唯一、DBを作ってよい経路である。

**履歴は生成物自身が持つ。** バイナリは `tei_migration_history`（version・checksum・applied_at・tool）を持ち、checksum は宣言の steps（dialect と各SQL、`expect`の件数）を正規化したハッシュである。同じ版IDでも steps が変われば別の定義として扱う。

**適用の規則。** 未適用の版だけをフォルダー名の順に適用する。1版を1トランザクションで実行し、schema step・data step・verify step（`expect <count>` を測って照合）の後、宣言した表と宣言した列が実スキーマにあることを同じトランザクションで確かめてから履歴行を書く。失敗した版は履歴行を残さない。適用済みの版の checksum が違えば再適用せず拒否し、step 間で dialect が混在する版・この binary が適用できない dialect の版は**何も実行する前に**拒否する。

**宣言どおりに扱えない版は、生成の時点で断る。** 生成する `migrate` は `parent` と `based-on` を確かめず、`schema`・`data`・`verify` を1つずつこの順に実行する。それと違う意味を持つSQLiteの版があれば、ファイルを書く前にエラーにする。断る条件の一覧と、生成の途中で失敗したときの出力先の状態は[生成器のREADME](../../tools/reference-application-binary/README.md)が正本である。

**未適用がある DB への通常操作。** `query` と `command` は「未適用の版がある。`<app> migrate` を先に実行せよ」と返して止まる。ただし案内はこの binary が適用できる dialect の版に限る: 参照Workspaceの移行は PostgreSQL 宣言なので、SQLite の生成バイナリでは案内せず、`migrate` 自体が dialect 不一致で拒否する（案内と実行が食い違わない）。

**生成アプリの verify も二つの宣言を区別する。** `expect <count>` は測定値と宣言値を比べ、`violations` は SQL を実行して行が返れば失敗とする（行の有無だけを読み、件数比較と混同しない）。どちらも宣言の無い `verify` は拒否し、0 を推測しない。二つの宣言は checksum に含まれるので、件数だけ・宣言種別だけを変えた定義は別定義として扱う。

**生成アプリは instruction を実行しない。** 散文は呼び出し側の仕事であり、生成バイナリは `migrate` で schema・data・verify だけを扱う。宣言に `instruction` ブロックがあっても生成はそれを読み飛ばし、生成コードへ持ち込まない（生成物に散文が混ざらないことは試験で固定する）。

**生成物は TEI を import しない。** 履歴と判定はテンプレートに埋め込まれたコードで閉じる。L5 の検収（生成バイナリが独立に適用すること）と verify の検収は別々に記録する。

### 5.2. `plan-migration` が残すもの、知らせるもの、断るもの

**DBにあって写像に無いものは、消さない。** 版にも履歴にも「TEIが作った表・列」の記録はない。写像に無いことが「写像から外した」のか「はじめからTEIのものでない」のかは、区別できない。区別できないものを消すとデータを失うので、残して知らせる。消すときは、人が版に `DROP` を書く。

`plan-migration` は次の順に判定する。版や計画のファイルを書くのは最後なので、途中で断ったときは何も書かない。

| 順 | 判定 | 結果 | 判定する場所 | PR |
| --- | --- | --- | --- | --- |
| 1 | DBの `ownership` が `external-observed` | 断る。`database-reconcile` も同じ | `managedDatabaseOrExit` | [#9328](https://github.com/hat47x/tei-platform/pull/9328) |
| 2 | 差分に移行の履歴表が入る | PostgreSQLは `public.tei_migration_history` を予約名とし、比較から外す。この名前の表を宣言すれば断る。SQLiteに予約名はない。生成アプリの履歴表と同じ名前と列を持つ表だけを外し、写像がその表を違う形で宣言していれば断る | `CompareApplicationSchema` | [#8925](https://github.com/hat47x/tei-platform/pull/8925)、[#9424](https://github.com/hat47x/tei-platform/pull/9424)、[#9435](https://github.com/hat47x/tei-platform/pull/9435)、[#9440](https://github.com/hat47x/tei-platform/pull/9440)、[#9443](https://github.com/hat47x/tei-platform/pull/9443) |
| 3 | §3.1の入力 | 断る、または知らせる | `schemadiff.Compare` | §3.1 |
| 4 | 写像に無い表・ビュー・列、それに付く制約・索引、写像で書けない既定値 | 残して `kept …` と知らせる | `KeepUnmapped` | [#9446](https://github.com/hat47x/tei-platform/pull/9446) |
| 5 | 残す外部キーが参照する一意制約・一意索引 | 写像に無ければ残す。写像が同じ名前の別のものに置き換えるなら断る。参照先の列の一意キーを、照合順序を書かずに、または元と同じ照合順序で同じ計画が足すときは通す | `KeepUnmapped` | [#9449](https://github.com/hat47x/tei-platform/pull/9449)、[#9454](https://github.com/hat47x/tei-platform/pull/9454) |
| 6 | 外部キーの両側の型（PostgreSQL） | 組にならなければ断る。規則は§5の「型が組にならない外部キー」 | `RefuseForeignKeyTypes` | [#9366](https://github.com/hat47x/tei-platform/pull/9366)、[#9373](https://github.com/hat47x/tei-platform/pull/9373) |
| 7 | 差分をSQLにできない | 断る。PostgreSQLの表の削除はパーティションの観測が無ければ断る。SQLiteで断る変更は[方言の制限](SQL_DIALECT_LIMITATIONS_2026-11.md)の§4cと、[SQLiteの制限](SQLITE_INTROSPECTION_LIMITATIONS_2026-11.md)の§4 | `migration.Render` | [#9459](https://github.com/hat47x/tei-platform/pull/9459)、[#9460](https://github.com/hat47x/tei-platform/pull/9460) |
| 8 | 同じIDの版がすでにある（`-write-version`） | 断る。上書きしない | `plan-migration` | ADR-0049の決定1 |

順4で残す対象の一覧は[既存データベースから少しずつTEIへ寄せる](../../docs/adopting-an-existing-database.md)の§0が正本である。`database-reconcile` は順4と順5を行わず、写像に無い表や列も差分として返す。見つけるための道具であり、消す文を作らないためである。

残したものがある差分を、表の作り直し（`RenderWithDesired`）でSQLにしてはならない。作り直した表は写像が宣言した列だけを持つので、残すはずの列が消える。

### 5.3. 版を適用する入口ごとの検査

[ADR-0049](../adr/0049-native-versioned-migration-and-deployment-scope.md)は適用の本体を一つにすると決めたが、2026-12-26の時点では入口が二つあり、確かめることが違う。「なし」は、その入口では検査せずに進むことを表す。

| 確かめること | `tei migration-apply -version`（PostgreSQL） | 生成アプリの `migrate`（SQLite） |
| --- | --- | --- |
| 同じ版を、違う内容で適用していないか | 断る | 断る |
| `parent` がすべて適用済みか | 断る | `parent` のある版は生成時に断る |
| `based-on` と今のDBが一致するか | 断る | `based-on` のある版は生成時に断る |
| `based-on` の無い版で、表があるのに履歴が無い（[#9396](https://github.com/hat47x/tei-platform/pull/9396)） | 断る | なし |
| `parent` も `based-on` も無い版が、版名の順に反する（[#9404](https://github.com/hat47x/tei-platform/pull/9404)） | 断る | なし。未適用の版をフォルダー名の順にすべて適用する |
| 破壊的な文を含む版を、名指ししたか | 断る。履歴も表も無いDBでは求めない | なし |
| 履歴にあってSourceに無い版 | なし。上の順序の検査に当たるときだけ断る | なし |
| 接続先のサーバーが履歴と同じか | 断る。§5の限界がある | 対象外 |
| `verify` の宣言と測定値 | 断る | 断る |
| 適用した後のDBの形 | なし | 版に書いた表と列があるかだけ |

どちらの入口も、一つの版を一つのトランザクションで実行し、失敗した版の履歴を残さない。`tei migration-apply` には、計画のJSONを入力にする `-plan` の経路も残っている。

「なし」のうちADR-0049の決定1〜3が求めるものは、まだ実装していない差であり、検査を不要と決めたものではない。進め方は[#7154](https://github.com/hat47x/tei-platform/issues/7154)で扱う。

## 6. 逆解析：候補モデルと、引き継げなかったものの報告

`schematosemantic.Project`は物理スナップショットを意味モデルの**候補**へ写す。候補であることは型と応答で示す（候補キーは`_structural_candidate`を付す）。

`schematosemantic.AssessCoverage`は、その候補が何を引き継ぎ、何を落としたかを報告する。

- **ギャップは件数ではなく対象ごとに返す。** 「3件落とした」では、どの列を古いReaderが参照しているか分からない。
- **列ごとに往復を確かめる。** 観測した物理型を保存型へ読み、提供元の実現ポリシーが書き戻す型と比べる。`pg_catalog.int8`のような名前空間付きの型を読み、`numeric(12,3)`の桁数を運ぶ。桁数を落とすと`numeric`になり、**別の列を作り直すことになる**。
- **引き継げないものは理由付きで残す。** 保存型の無い物理型（`bool`、`jsonb`等）、候補モデルに宣言が無い索引。
- **観測・推論・未観測を応答の中で分ける。** 「表がDataであること」は推論であり、「列の値」は観測していない。

**逆解析の完全性は、受理済みの意味ではない。** 網羅率が`complete`であることは、構造を全て説明できたことだけを言う。業務キー、ドメイン上の任意性、表がDataであることはOwnerの判断である。

## 7. 互換性検査：既存の利用側が動き続けるか

`reconcile.BuildCompatibility`は差分から判定を返す。

- `no-changes`: 差分が空。
- `compatible`: 全ての変更が追加的で、既存行を書く必要が無い。
- `needs-data-migration`: 古い利用側を壊す変更は無いが、既存行を書く必要がある変更がある。
- `breaks-old-consumers`: 古いReader/Writerが使う構造を消すか置き換える変更がある。
- `unknown`: 判定できない変更があり、より悪い判定が無い。

**判定は一番悪い変更が決める。** 一つの破壊的変更は、他の変更が何であっても古い利用側を壊す。

**観測の無い実行は`unknown`にする。** `reconcile.Build`は互換性を判定しない。判定を付けるのは`WithCompatibility`を呼んだ場合だけで、付けなかった結果は`unknown`である。「互換性を見ていない」が「互換」と読まれる経路を作らない。

**契約版の互換性とは別である。** `internal/database/release`の`CheckApplication`は宣言された契約の版を比べる。**契約版が適合していても、古いReaderが参照する列の削除で壊れる。** 二つは別の問いであり、片方を他方の代わりにしない。

## 8. 結論を出していない範囲

- **変換規則の構文。** `data`手順はSQLを書けるが、既存値から新しい値をどう決めるかの対応表の形式は決めていない。冪等性・分割実行の上限・可逆性は§3のとおり宣言できる（2026-12-07に実装）。
- **実データでの検証。** 実装した入口のうち、実PostgreSQLで通したのは既存の参照Workspaceと既存の試験範囲である。`ApplyDataSteps`と`AssessCoverage`の実DB経路は、本書では合成試験で固定した範囲を超えない。
- **古い利用側の実在。** 互換性検査は「古い利用側がいたら壊れる」までを言う。実際に誰が読んでいるかは読まない。
- **ビュー・トリガー・CHECK制約。** カタログ投影が読む範囲の外にある。逆解析のギャップとして数えていない。
- **PostgreSQL以外。** 分類の規則は提供元に依存しない。SQLiteは観測とSQL化を持つが、既存行の件数の観測は持たない。SQLiteの版を適用するのは生成アプリの `migrate` だけで、`based-on` を確かめて適用する手段は無い（§5.3）。ほかのDBへの移行の適用は持たない。
- **本番CDC、異種DB、Ownerによる意味受理。** [#4125](https://github.com/hat47x/tei-platform/issues/4125)のG3〜G5は未実施である。
- **移行の完了。** データ手順が通りverifyが合格したことは、業務上の移行完了の証明ではない。移行後の独立した再読取とOwnerの判断が別に要る。
- **同名DBを持つ2台での検収。** サーバー同一性の記録（§5）は、同じクラスタ上で記録値を書き換えて「別サーバーの履歴」を作る実DB試験で確かめた。**実2台の同名DBへの適用**は、CIに2台目のサーバーが無いため未実施である（試験環境で2台を用意した検収は別途、実施した担当の記録に従う）。
- **生成アプリの方言。** 生成バイナリの `migrate` は SQLite 宣言の版だけを適用する（§5.1）。PostgreSQL 宣言を生成アプリでどう扱うか（どこで方言を判断するか）は Owner 未決である。
- **生成アプリの desired schema 比較。** 宣言した**表と列の存在**までを比べる。型・制約・並び順の一致は見ていない。

## 8.1. internal/adoption との境界（2026-12-09に洗い出した隙間）

main の `internal/adoption`（既存資産からの段階移行、`stages.go`）は、観測した物理スキーマと受容済み World を**表ごとに**突き合わせ、`modelled`／`mapped-with-drift`／`candidate-only`／`unexplained` の CoverageState を返す。自分の `changeclass` は、差分の**変更ごとに**利用側への影響を返す。2つは同じ既存DBを扱うが、**問いが違う**:

| | adoption の CoverageState | changeclass の ChangeClassification |
| --- | --- | --- |
| 単位 | 表（1行1表） | 変更（1行1変更） |
| 問い | 受容済みの意味はこの表をどの程度説明するか | この変更を適用すると古い利用側は壊れるか |
| 答えの性質 | 現在の状態（state） | 移動の性質（sequencing） |

矛盾はない。`mapped-with-drift`（宣言が古いか schema が動いた）は、**差分が生じた**ことを述べる状態であり、その差分を `schemadiff` が出し、`changeclass` が変更ごとに分類する。つまり adoption が「どこにいるか」を述べ、changeclass が「動くと何が起きるか」を述べる。語彙を統合しない理由: 統合すると表の状態と変更の性質が一つの語に押し込まれ、どちらの問いに対しても答えが消える。

機械的な接続は2点だけ確かめた: adoption の `mapped-with-drift` は schemadiff が変更を出す前提と同じ観測から来ること（共通の入口は `schemadiff.Compare`）、changeclass の分類が adoption の状態を前提として読み替えないこと（`mapped-with-drift` の表への変更でも、分類は変更の内容だけから決まる）。


## 9. adoption の drift と changeclass の接続（2026-12-10に起草、未実装）

main の `internal/adoption` は、既存DBの表を受容済みの意味と突き合わせ、`mapped-with-drift` を返す。その drift の検出は `columnDelta` が行い、**列名の集合の差分だけ**を見る。列名が一致しても型・nullability・default が違う列は、adoption からは drift として見えない。

この隙間は、自分の往復設計が埋める形をしている:

### 9.1. 接続点

- adoption は `persistence.Mapping` を既に持っている（`resolvedClaims`）。宣言側の物理スナップショットは `persistence.RealizeDesired(mapping, policy)` で作れる。
- 観測側のスナップショットは adoption が既に読んでいる（`physical.SchemaSnapshot`）。
- したがって drift テーブルごとに `schemadiff.Compare(realize(mapping), observedTable)` が作れ、その `Diff` を `changeclass.Classify` に渡せば、**adoption が drift と名指した表の変更ごとの段階・データ移行の必要・値の損失**が出る。

### 9.2. 必要な型

新しい型は無い。`schemadiff.Diff`、`changeclass.Report`、`releaseplan.ChangeClassification` はすべて既存。足すのは、drift テーブルの Mapping と観測 Table から Diff を組み立てる変換と、`adoption-plan`（または別コマンド）の応答に分類を添える出口だけ。

### 9.3. 試験の Expected

- drift テーブルへの nullable 列の追加は expand
- drift テーブルの列の削除は contract で loses
- 既存行が違反する一意制約の追加は contract で required（件数は観測で決める）
- 名前の一致する列の型変更は contract で、データも値も undetermined（桁数の観測が無ければ）
- adoption の CoverageState は分類の入力にはならない（drift の有無だけが入口）

### 9.4. 証明しないこと

- adoption の gate が閉じたこと（gate は観測でしか閉じない）
- 分類された変更の適用、意味の受理、次の一手の実行
- `columnDelta` の名前差分が全部の drift を見つけること（型差分はこの接続が初めて見せる）

### 9.5. 未実装の理由

adoption-plan の応答の形を変える（分類を添える）のは製品表面の変更であり、Owner 方針の確認を前提とする。この節は接続点と Expected を確定させた設計の起草であり、実装は別 PR とする。
