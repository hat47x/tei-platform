# 旧ローコード製品のバックエンド構造の受容と拒否（2026-11）

- 状態: **設計候補（未採用）**。観測した旧製品のバックエンド構造のうち、TEIが取り入れる知見と取り入れない設計を、実証済みの範囲とともに固定する。
- 対応課題: [#1127](https://github.com/hat47x/tei-platform/issues/1127)。参照実装は[reference/model-driven-pattern](../../reference/model-driven-pattern/README.md)、観測の記録は[三経路の検収記録](../evidence/MODEL_DRIVEN_PATTERN_THREE_ROUTE_2026-11-29.md)。
- 保証の境界は[モデル駆動パターンの保証境界](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)（U1–U11）。この文書はその「旧製品との対応」を実装判断の粒度へ落とす。
- 旧製品の識別情報（名称・所在・集計）は公開文書へ書かない（[文書品質 §11.1](../../docs/documentation-quality.md#111-非公開資料を指すときの書き方)）。以下は**観測した構造だけ**を書く。

## 1. なぜこの文書を置くか

旧製品の業務画面は、データセット・SQL・検証・トランザクションの宣言から標準的な保守画面を作れる。これはTEIが #1127 で目指す「データを書いたら業務画面が動く」体験の先行例である。**構造を取り入れる価値がある一方で、そのまま写すと別の欠陥を持ち込む**。

この文書は、旧製品で観測した8つの構造について、TEIが**採用／同等機構で置換／取り入れない（Unsupportedとして記録）**のいずれかを決め、根拠を検収の観測へ結ぶ。

## 2. 受容と拒否の一覧

| # | 旧製品で観測した構造 | 判定 | 根拠（TEI側の観測・機構） |
| --- | --- | --- | --- |
| A1 | モデル本体は宣言を順に実行するだけで、業務ロジックをほとんど持たない。呼出し単位で開始・確定・取消を行う | **採用（境界の明示のみ）** | 経路1・3・4はいずれも「能力1件＝1トランザクション」として同じ境界を持つ（`effectcommit.Runner`、標準更新）。任意の前後フック基盤は持ち込まない（U16候補） |
| A2 | 宣言（from/where/order/limit/type）からSQLを生成する。更新のSET対象とWHERE対象を、WHERE句の `?` の個数と**入力項目の順序**で切り分ける | **同等機構で置換** | Persistence Mapping＋方言ビルダ（`sqlgen/postgres`）が表・列・主キーから文を作る。**位置依存の切り分けは採用しない**。更新はキーと期待状態を明示する |
| A3 | 入力が複数行なら1行につき1文を生成して実行する | **取り入れない（Unsupported）** | 行ごとの部分成功が業務結果として意味付けられていない。TEIは1能力1トランザクションで全体を確定する（経路4で観測）。行単位の成否を返す語彙はU13候補 |
| A4 | 値を文字列連結で埋め込み、**空文字とNULLを同じ扱い**にする | **取り入れない（Unsupported）** | typed値の束縛と、`presence`（値の有無）を別に入力型として持つ既存機構がある。空とNULLの同一視はU18候補 |
| A5 | 未接続の保存先に出会うとその場で接続し、確定・取消は**保存先ごとに個別**に行う | **取り入れない（前提として明示）** | 経路4は同一データソース内の1トランザクションだけを主張する。複数ストアをまたぐ原子性はU15候補 |
| A6 | 存在チェックを宣言し、結果値で分岐して「エラー状態」に落とす | **同等機構で置換** | 業務拒否・競合・実行エラーを別の結果として返す（`duplicate`／`conflict`／`COMMIT_UNCERTAIN`）。ERROR一色への縮約はU17候補 |
| A7 | 件数を割り算して行範囲に分割し、分割ごとに別プロセス・別接続で実行する。残りは最後へ寄せる | **取り入れない（Unsupported）** | 分割の決定性・分割間の原子性・再送耐性が無い。U14候補 |
| A8 | 画面はデータセット・4種のSQL宣言・検証宣言・トランザクション宣言の4種JSONで組む。ページングは総件数と明細の2問い合わせ | **分解の発想のみ参考。実装は取り入れない** | 画面契約は能力・Contract Queryを参照する形へ寄せる。物理SQLとトランザクション境界を画面側へ置かない（U8・U19候補） |

### 2.1 追加の観測（2026-12-02）

同じアーカイブを読み直し、A1〜A8に載っていなかった構造を6つ確認した。**判定の語はA1〜A8と同じ（採用／同等機構で置換／取り入れない）とし、番号をA9〜A14として足す。** うち二つは、名指しされる設計文書と実装・試験へ反映済みである。

| # | 旧製品で観測した構造 | 判定 | 根拠（TEI側の機構・実装） |
| --- | --- | --- | --- |
| A9 | 段の前後に差し込む処理を、**メソッド名を書いた文字列として評価**する（引数付きの式も書ける）。名前は静的に解決されず、改名にも追従しない | **取り入れない** | `application.Pattern.Interaction.Hooks`が位相・読み取り・提案・結末を型で持ち、`hook.ReadsFor`・`hook.ProducesFor`が宣言外を拒否し、`hook.RunSequence`が`PhaseOrder`で順序を決める。差込みを式ではなく宣言にする判断は既に採っている |
| A10 | 段の戻り値を三つの語（続行・全体停止×2）で読み、**どの比較にも当たらない語は「この段を飛ばす」として働く**。配列の差込みは`OK`以外で後続も止める | **同等機構で置換（一部は空白）** | `hook.ValidateOutcome`が語彙外の名前を`HOOK_OUTCOME_UNDECLARED`で拒否し、「知らない語が意味を持つ」形は塞いだ。**ただし「この段を実行しない」を表す語彙が無い**（[結末名と段の飛ばし方の宣言境界](HOOK_OUTCOME_AND_STEP_SKIP_DECLARATION_BOUNDARY_2026-12.md)§3） |
| A11 | 宣言した結末名を返す実装が同梱に無くても、**気づく場所が無い** | **同等機構で置換（2026-12-02に実装）** | `hook.OutcomeNamer`と`hook.VocabularyReachOf`を足した。語彙の各名前を`Reachable`と`Unreachable`に分けて返す。**到達しない名前があること自体は失敗ではない**（語彙は名乗ってよい名前の上限） |
| A12 | 出力項目の値が`[""]`かどうかで「行が無い」を判定する。**行はあるが項目がNULLでも同じ`[""]`になる** | **取り入れない** | `presence`入力型が「値があるか」を値と別に読み、`Tri`が成立・不成立・判定できないを分け、`Coverage`が読めた範囲を別に持つ。同じ`""`で両方を表さない |
| A13 | 入力文字列を**検査より先に**全角の見た目へ退避し、SQLへ埋め込んだ後に無条件で戻す。長さの検査は退避後の文字数を数える | **取り入れない** | typed値の束縛が退避を不要にする。符号化の前後で検査の対象を変えない |
| A14 | 入力検査は**長さ**（`min`・`max`・バイト数）を宣言できるが、**値の範囲**を宣言する鍵が無い。範囲は個別のコントローラに書く | **同等機構で置換** | `tei.number.within`（`within(value, low, high)`）が値の範囲を宣言でき、`low > high`は範囲指定の誤りとして拒否する。**長さの宣言面は `max-length` として在り、範囲の宣言面と両方持つ**（[#5772](https://github.com/hat47x/tei-platform/issues/5772)）。ただし**宣言が実行時に値へ適用されるかは別**である（A14b） |
| A14b | 長さの上限は、**宣言した行き先が `varchar(n)` である限り、実テーブルが値を受け取る時点で強制される**。TEI のコードが値の長さを見るのではない | **取り入れる（強制の場所を名指しする）** | `max-length` は意味の宣言→`varchar(n)` の実現→食い違いの警告（`VARCHAR_WIDTH_CORRESPONDENCE`）へ届く。**実測: `max-length 20` を宣言した属性の `tei desired-schema` は `pg_catalog.varchar(20)` を出し、そのDDLを実PostgreSQLへ適用した表へ21文字を挿入すると `ERROR: 値は型character varying(20)としては長すぎます` で拒否され、20文字は挿入できた。** つまり値は拒否される。ただし**拒否するのはデータベースであり、TEI のコードではない**（`len(...)` と `MaxLength` を比べるコードは `internal`・`cmd` に一つも無く、長さを判定する規則種も無い）。したがって (a) DDL を適用しない経路、(b) 行き先が `text` の列、(c) 表へ届く前の層では、宣言は何も強制しない |
| A14c | 意味の属性に `max-length` を宣言し、その行き先を **`text`** 列にすると、**宣言は何も強制しない**。`text` 列は長さを持たないため、21文字はそのまま入る | **取り入れた（`MAX_LENGTH_NOT_CARRIED_BY_STORAGE` の警告で黙らない）** | 実測: `attribute item_code type std.text max-length 20` と `-> item_code storage text` の組で `tei desired-schema` は `pg_catalog.text` を出し、21文字は受理される。**強制は無い。** だが `varchar` の行き先なら DB が強制する（A14b）ので、**同じ宣言が行き先の型だけで強制と無視に分かれる**。この差を黙って残さないため、`max-length` を述べた属性の行き先が `text` のときは `MAX_LENGTH_NOT_CARRIED_BY_STORAGE` を警告として出す（[#7289](https://github.com/hat47x/tei-platform/pull/7289)）。警告であり、エラーではない——`text` 格納は常に誤りではなく（長い本文を運ぶ列に意味側でだけ上限を述べる使い方はあり得る）、**黙って捨てるのをやめるのが目的**である |
| A14d | **「必須」（`required`）は、`NOT NULL` として実テーブルへ運ばれ、DBが値を拒否する**。宣言が黙って捨てられることはない | **取り入れる（A14b・A14c と同じ測り方で確かめた）** | 実測: `attribute item_code type std.text required` と `-> item_code storage text required` の組で `tei desired-schema` は `... ADD COLUMN "item_code" pg_catalog.text NOT NULL` を出し、そのDDLを実PostgreSQLへ適用した表へ `insert ... values (NULL)` すると `ERROR: リレーション"t9"の列"item_code"のNULL値が非NULL制約に違反しています` で拒否された。**A14b・A14c と同じ「宣言したことが実テーブルで強制されるか」という問いを、三つ目の宣言についても測った**結果である。長さは行き先の型で強制と無視に分かれた（A14b・A14c）が、必須は分かれない |
| A15 | 版の同一性を**ファイルの更新時刻**で代用し、キャッシュの鍵をファイル名だけにする | **取り入れない** | Source指紋・Model Revision・Source Indexが版を決め、`STALE_SNAPSHOT`で古い版を拒否する |
| A15b | **変更不可**（`immutable`）を宣言できるが、その宣言は**実テーブルへは運ばれない**。行き先の DDL に変更不可を表す制約が入らず、DB は同じ行の値を書き換えられてしまう | **取り入れる範囲を名指しする** | 実測: (1) `internal/database/persistence`・`internal/database/realization` を検索すると `immutable` は**一つも現れない**——DDL 生成はこの宣言を知らない。(2) `CREATE TRIGGER`・`CREATE RULE`・`GENERATED ALWAYS` を出すコードも**無い**——変更不可を強制する仕組みが DDL 側に存在しない。(3) **実 PostgreSQL 17** で `create table (id int primary key, code text not null)` を作り `update ... set code='B'` を実行すると **`UPDATE 1`** が返り値が `A` から `B` へ変わる——DB は書き換えを許す。**強制しているのは参照ストア**（`internal/command/reference_store.go`）で、`checkImmutableInputs` が**メモリ上の記録**と新しい入力値を比べ、違えば `ReferenceValueRejected` を返す。つまり**変更不可は製品のアプリ層で効き、DB 層では効かない**。`max-length` が行き先の型で強制と無視に分かれた（A14b・A14c）のと**同じ形の分離**が、ここにもある——ただし `max-length` は `varchar` の行き先なら DB が強制したのに対し、`immutable` はどの行き先でも DB は強制しない |
| A15c | **（解消済み。今の経路ごとの扱いは A15d）記録時点では、変更不可の強制は参照ストア（メモリ）にしか無く、実 PostgreSQL の実行経路はそれを検査しなかった。** 同じ「変更不可を宣言したデータ」でも、参照実行では拒否され、実DB経路では書き換えが通った | **取り入れる範囲をさらに狭く名指しする（A15b の続き）** | 実測: `ReferenceDataExecutor.Execute` は `checkRequiredInputs`・`checkValueDomains`・`checkImmutableInputs` を順に呼ぶ（`reference_store.go:273・277・284`）。一方 **`PostgresDataExecutor.Execute` はどれも呼ばない**——`findCapability` → `BuildCommandPlan` → `saver.Save` へ直行する（`postgres_store.go:37`）。**`saveunit` に `immutable` を拒否する型（`UnchangedField`）は在るが、`UnchangedField{}` を構築する箇所は全リポジトリで 0 件**（`saveunit.go:701` の宣言だけ）——死んだ型である。`required` は `saveunit` が実DB経路でも `SAVE_PG_NULL_ON_REQUIRED` で拒否する（`postgres.go:795・896`）が、**`immutable` に対応する実行時拒否は無い**。**同じ「宣言」を二つの実行経路が別々に扱っている** |
| A15d | **参照実行の検査は5つあり、そのうち3つが実DB経路に無かった。** 経路によって同じ Accepted Application の業務結果が変わる | **取り入れた（経路の差を一覧で閉じる）** | 5つの検査と、その後の状態を一覧にする。<br>`checkRequiredInputs`（create の必須）→ **両経路に在る**（参照 `reference_store.go:273`・実DB `saveunit` の `SAVE_PG_NULL_ON_REQUIRED`/`SAVE_PG_MISSING_REQUIRED`）<br>`checkValueDomains`（値域）→ **両経路に在る**（共有関数化して実DB経路からも呼ぶ・[#7388](https://github.com/hat47x/tei-platform/pull/7388)）<br>`checkCandidateKeys`（候補キー重複）→ **両経路に在る**（`PostgresStore.CandidateKeyConflict`・[#7418](https://github.com/hat47x/tei-platform/pull/7418)）<br>`checkImmutableInputs`（変更不可）→ **両経路に在る**（`PostgresStore.CheckImmutableChange`・[#7365](https://github.com/hat47x/tei-platform/pull/7365)）。標準の書込み（`internal/standardadapter`）にも在る。何を同じ値とみなすか、経路ごとに何を比べるかは[属性操作契約](ATTRIBUTE_OPERATION_CONTRACT_2026-12.md)の3.4が正本。要点は次のとおり。①直接経路は値の意味で比べ、違う値とNULLへの変更を拒否する。参照実行は入力の文字列で比べる。②標準の一行更新は、操作の契約が変更不可の属性を入力として出さないので、値を見ずに、名指しただけで拒否する。③明細の一括保存は、呼出し側が集合の全項目を送り返すので、保存済みの値と違う行だけを拒否し、保存全体を戻す。どの経路も、保存済みの値が NULL なら一度だけ設定できる（②を除く）。**残る差**：①の参照実行は、同じ日付・数値でも書き方が違うと拒否する。直接経路は見出しだけを調べ、明細行（`Request.Rows`）を調べない。明細行を渡す入口はまだ無いので、入口を作るときに足す<br>`checkDeletePolicy`（削除ポリシー：cascade/preserve/制限）→ **参照経路のみ。実DB経路に無い（未着手）**<br>**値域と候補キーは「意味が宣言したものを物理が強制しない」ため、実DB経路がテーブルを読んで確かめる必要があった**（候補キーは `desired-schema` が `Mapping.UniqueConstraints` からしか制約を作らず、`realize.go` は `semantic` を参照しない）。残るのは削除ポリシー1つ |
| A15e | **削除ポリシー（`OnDelete` の cascade / preserve / 制限）は参照経路にだけ在り、実DB経路には無い。** それどころか**この経路は、製品のどの Workspace でも動かされていない** | **範囲を名指しし、実装を急がない** | 実測: (1) `ReferenceDataExecutor.Execute` は `DataEffectDelete` のとき `checkDeletePolicy` を呼び（`reference_store.go:294`）、`cascade` は `cascadeDelete` で子を辿って消し、`preserve` は何もせず、それ以外は `ReferenceRuleRejected` で拒む。(2) **`PostgresDataExecutor` に相当する検査は無い**——`saveunit` は `ChangeKindDelete` を1エンティティずつ適用するが（`postgres.go:814`）、**`saveunit` と `postgres_store.go` は `semantic.Relation.OnDelete` を一度も読まない**（読むのは参照実装 `reference_store.go:600・622` と、宣言の検査・文書生成・plugin plan だけである）。(3) しかし **`reference`・`testdata` のどの `*.tei` も delete の能力を宣言していない**——つまり**この差は、製品の実データでは一度も観測されない**。<br>**したがって、これは「今すぐ直す欠陥」ではなく「使われていない経路の未実装」である。** 直すなら、まず delete を使う Workspace を一つ用意して実DBで観測し、`cascade` の順序・`preserve` の意味・制限の拒否を独立 Expected で固定する必要がある。**観測なしに実装すると、`cascade` の再帰や循環の扱いを推測で書くことになる**（参照実装は `visited` で循環を切っているが、実DBでは同じ形が要るかは未検証） |
| A15e-2 | **A15e の差は、宣言の層では既に塞がれている。** 実DB経路に無いのは**実行時の強制だけ**であり、宣言の誤りは `tei validate` が警告する | **A15e の範囲を狭める** | 実測: `internal/validation/capability_effect.go` の `validateCapabilityDataEffects` が、**delete 能力の対象 Data に `on-delete` を述べていない inbound relation があれば `DELETE_EFFECT_RELATION_POLICY_MISSING` を警告する**（`capability_effect.go:41`、`validation.go:105` で登録）。最小 Workspace で確かめた: `capability sales.order_cancel { effect delete sales.order }` と、`order_line` から `order` への関係（`on-delete` なし）を書くと、**`warning DELETE_EFFECT_RELATION_POLICY_MISSING capability sales.order_cancel deletes sales.order but inbound relation sales.order_line.order has no on-delete policy` が出る**。つまり**「ポリシーを宣言せずに delete 能力を書く」ことは既に検出される**。**実DB経路に欠けているのは、宣言されたポリシーを実行時に適用する部分だけ**である。したがって A15e の準備作業は「Workspace を用意する」より軽い——**宣言は既に検査されており、実行の適用だけが未実装**である |
| A15e-3 | **`on-delete` は DDL に届かない。** `on-delete cascade` を宣言した関係を持つ Workspace でも、生成される DDL に外部キー制約が入らず、親行を消すと子行が孤児として残る | **実測で確定した（A15e の核心）** | 最小 Workspace（`order`←`order_line`、`on-delete cascade`、両方の persistence mapping）を作って実 PostgreSQL 17 で測った。(1) `tei validate` は `ok`。(2) `tei desired-schema` の DDL は `dp_order` と `dp_order_line` の2表と主キーだけで、**外部キー制約も `on delete` 句も出さない**。(3) DDL を適用して親1行・子2行を入れ、`delete from dp_order where order_id=1` を実行すると **`DELETE 1`** が返り、**子行は2行のまま残る**。(4) `pg_constraint` を見ると `dp_order_line` には主キー（`contype='p'`）だけがあり、外部キー（`contype='f'`）は無い。<br>**原因:** 外部キーは `persistence.Mapping.ForeignKeys`（`ForeignKeyMapping`）からのみ作られ、**`semantic.Relation.OnDelete` を読む経路が DDL 側に無い**。`ForeignKeyMapping` には `OnDelete` フィールド自体が無く、`foreign-key` の構文も `on-delete` を受け付けない（`parser.go` の FK 解析に `on-delete` の分岐が無い）。**つまり `on-delete` は意味の層だけに在り、物理の層へ運ぶ経路が設計されていない**——A15b・A15c で見た「宣言と実行の分離」の三例目であり、ここでは**層の間の運搬そのものが欠けている**。**状態更新（2026-12-09）: この道は在る。** `ForeignKeyMapping.OnDelete` が DDL の on delete 節へ方針を運搬するようになり、`cascade`・`restrict` は DDL に出て `preserve` は実現不可能として拒否される（`migration_sql_on_delete_test.go` が固定）。検査 `ON_DELETE_NOT_CARRIED_BY_STORAGE` の役割も変わった——未運搬の名指しから、**関係が宣言する方針と外部キーが運ぶ方針の不一致の名指しへ**（例: `examples/declaration-correspondence` が運搬された場合と不一致の場合の両方を見せる） |
| A15e-4 | **A15e-3 の断絶は一段ではなく、意味から DDL までの四段すべてに在る。** どの段にも `on-delete` を置く場所が無い | **実装の範囲を四段で名指しする** | 実測で各段を確かめた。(1) 意味: `semantic.Relation.OnDelete` に在る（`parser.go:2264` が `on-delete` を読む）。(2) **物理宣言: `persistence.ForeignKeyMapping` に `OnDelete` フィールドが無い**——`Name`・`Attributes`・`ReferencedMapping`・`ReferencedAttributes` だけである。(3) **物理モデル: `physical.ForeignKey` にも `OnDelete` が無い**——`Name`・`Columns`・`ReferencedSchema/Table/Columns` だけである。(4) DDL: 出すべき値が (2)(3) に無いので、`on delete` 句を書きようがない。<br>**さらに、`ForeignKeyMapping` は `parser.go:1831` の `foreign-key` 宣言からしか作られない**——`semantic.Relation` から外部キーを導出する経路は存在しない。つまり `on-delete` を届かせるには、**「意味の関係から物理の外部キーを導出する」という一段を新設するか、`foreign-key` 宣言へ `on-delete` を書けるようにする**かのどちらかである。<br>**`max-length` の前例が参考になる:** `internal/database/realization/realize.go` の `WithSemanticVarcharWidths` が「**mapping が自分で述べていないときだけ**意味から導出し、mapping が述べた値を上書きしない」形を採っている。同じ形なら、`foreign-key` が `on-delete` を述べていなければ `semantic.Relation.OnDelete` から導出し、述べていればそれを尊重する、と書ける。**ただしこれは設計判断であり、この文書は範囲を名指しするまでである** |
| A15e-5 | **A15e-3・A15e-4 の断絶を `tei validate` が警告するようになった。** 宣言は有効な意味として残したまま、DB が強制しないことを名指しする | **実装した（警告であり、拒否ではない）** | `ON_DELETE_NOT_CARRIED_BY_STORAGE` を `internal/validation/relation_on_delete_correspondence.go` の `ValidateRelationOnDeleteCorrespondence` として足し、`validation.go` へ登録した。`semantic.Relation.OnDelete` を述べている関係のうち、**その Data に persistence mapping があるもの**を警告する——mapping があるのに物理層が運ばないのが欠陥であり、**mapping が無ければテーブルも無いので運び先が無い**。<br>実測: 最小 Workspace（`on-delete cascade`、両 Data に mapping）で `warning ON_DELETE_NOT_CARRIED_BY_STORAGE` が1件出て `ok`。変異: `on-delete` の行を消すと警告も消えて `ok`。`reference/workspace` では警告0件（偽陽性なし）。<br>**A15b の `MAX_LENGTH_NOT_CARRIED_BY_STORAGE` と同じ形にした。** どちらも「宣言は在るが行き先が運ばない」を、拒否ではなく警告として名指しする。**意味を変えずに実装の穴を可視化する**——これが A15e-4 の四段を埋める第一歩であり、残る三段（型に欄を足す・導出を足す・DDL を変える）は設計判断待ちである |
| A15e-6 | **`required` と列の `NOT NULL` も、同じ事実の二つの宣言でありながら突き合わせが無い。** A15e-5 と同じ形の穴が `required` にも在った | **実装した（警告であり、拒否ではない）** | `semantic.Attribute.Required` は「意味が値を要求する」、`persistence.ColumnMapping.Nullability` は「DB が何を作るか」である。**どちらも他方から導出されず、比較もされない。** 実測: 属性 `memo` が `required`、行き先が `storage varchar optional` の Workspace は `tei validate` が `ok` を返し、`desired-schema` は `"memo" pg_catalog.varchar` を **`NOT NULL` なしで**出す——**意味が必須と言う値に、DB が NULL を許す。**<br>`REQUIRED_NOT_CARRIED_BY_STORAGE` を `internal/validation/required_nullability_correspondence.go` の `ValidateRequiredNullabilityCorrespondence` として足し `validation.go` へ登録した。実測: 上の Workspace で警告1件が出て `ok`、変異で列を `required` にすると警告が消えて `ok`、`reference/workspace` は警告0件。<br>**逆向き（属性が何も言わず列が `required`）は報告しない。** 列が意味より厳しいのは意図的な場合があり（他システムが保つ表・移行の制約）、**意味は「列が運べていない要求」を何も述べていない**からである。参照 Workspace はまさにこの形——意味側に `required` が無く、鍵の列はすべて物理的に `required` である |
| A15e-7 | **`semantic.Attribute.Value`（`value "..."` の宣言）は、どこでも強制されていない。** A15e-5・A15e-6 で見つけた形の三例目だが、**前の二例と違い「何を強制すべきか」が決まっていない** | **未決として記録する（実装しない）** | 実測で確かめた: (1) `tei validate` は `attribute status type sales.code value "NEW"` を **`ok`** とする。(2) `desired-schema` はその列に **`DEFAULT` を出さない**（`physical.Column.Default` フィールドは存在し、DDL 側も `DEFAULT` を書けるが、`internal/database/realization/realize.go` は `Default` フィールドを**一度も代入しない**——同ファイルで `Default` が現れるのは `switch` の `default:` ラベル1箇所だけである）。(3) 実行時: `checkValueDomains`（`internal/command/reference_store.go`）は**入力が型の値域に入るか**を見るだけで、`Attribute.Value` は読まない。`internal/validation` にも `a.Value` を読む箇所は無い。(4) `teicodec` は `value` を往復するだけである。<br>**つまり `Value` は「宣言は在るが、意味の検査・DDL・実行のいずれも読まない」**——A15e-5・A15e-6 と同じ形である。**しかし前の二例と違い、正しい強制の姿が一つに定まらない。** `required` は「列が NOT NULL であるべき」と一意に決まったが、`value` は**既定値（DEFAULT）**なのか**唯一の許容値（CHECK）**なのか**初期値の提案**なのかが決まっていない。**だから警告を実装すると、決めていない意味を決めたことにしてしまう。**<br>**次の担当への問い:** `value "..."` は (a) DDL の `DEFAULT`、(b) 値域の検査（その値以外を拒否）、(c) 単なる表示・初期値の提案、のどれか。決まれば A15e-5・A15e-6 と同じ形で警告を足せる |
| A15e-8 | **候補キー（`candidate-key`）も物理 UNIQUE に運ばれていない。** 意味が「この組み合わせが行を識別する」と言うのに、DB は同じ組み合わせの重複行を受け入れる | **実装した（警告であり、拒否ではない）** | `semantic.CandidateKey` は行を識別する属性の組み合わせを述べ、`persistence.UniqueConstraintMapping` は DB が作る UNIQUE を述べる。**どちらも他方から導出されず、`internal/database/realization` は候補キーを一度も読まない**——UNIQUE は mapping の `unique` 宣言からしか作られない。<br>実測: `candidate-key OrderCode { field sales.order.code }` を持ち、`unique` を宣言しない mapping の Workspace は `tei validate` が `ok`、`desired-schema` は2列と主キーだけを出し **UNIQUE を出さない**——**意味が識別すると言う組み合わせに、DB が重複を許す。**<br>`CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE` を `internal/validation/candidate_key_uniqueness_correspondence.go` の `ValidateCandidateKeyUniquenessCorrespondence` として足し `validation.go` へ登録した。実測: 上の Workspace で警告1件が出て `ok`。**変異:** mapping に `unique order_code_unique { attribute sales.order.code }` を足すと警告が消え、DDL に `ADD CONSTRAINT "order_code_unique" UNIQUE ("code")` が出る。`reference/workspace` は警告0件。<br>**属性の順序に依らず照合する**（`attributeSetKey` が正規化する）ので、宣言の書き順が違っても一致する。**部分一致は認めない**——別の属性を束ねた UNIQUE は、このキーを運んでいないからである。これを見落とすと「何か UNIQUE があれば合格」という検査になり、識別と無関係な制約で通ってしまう。<br>**報告しない場合:** mapping が無い Data（テーブルが無い）、および**キーが mapping の持たない属性を跨ぐ場合**（その組み合わせを表現できないのは mapping の被覆の性質であり、被覆の検査が別に語る）。 |

| A15e-9 | **`value "..."` は初期値の提案と決めた（A15e-7の未決への答え）。** 属性操作契約（`tei.operations.attribute-contract/v0`）が三状態（not-declared／explicit-empty／declared）として運び、createのフォーム・APIの入力候補にだけ使う | **決定した（物理の強制は未実装のまま）** | `semantic.Attribute.Value` は意味の宣言であり、DBが何を作るかは persistence の宣言が持つ。意味から `DEFAULT` を導出すると mapping が述べていない既定値を作り、唯一の許容値と読むと既に受理済みの書き込みを新たに拒否する（A15e-5・A15e-6 と同じ「意味と物理の分離」）。だから (c) 初期値の提案を採り、**保存値の既定でも許容値の制約でもない**ことを `AuthorityLimits` に固定した。DDL `DEFAULT`・値域検査・実行時検査はいずれも**未実装**であり、この決定はそれらを主張しない。[設計](ATTRIBUTE_OPERATION_CONTRACT_2026-12.md) §6 |

A9〜A15は、A1〜A8の判断を**変えない**。A1〜A8が「業務の流れと保存の単位」を見ていたのに対し、A9〜A15は**宣言の解決・結末の語彙・値の表現・版の同一性**を見ている。二つの組は同じ製品の別の面であり、どちらも「そのまま写すと持ち込む欠陥」と「TEIの既存機構で代替できる」の区別で読む。

### 2.2 三製品が同じ問いに別々の答えを出している点（A16）

A9〜A15を読む過程で、**三製品が同じ問いに対して別々の答えを出している**箇所が一つ見つかった。差込みでも結末でも入力制約でもなく、**「同じ値を、画面と帳票と一覧でどう見せるか」**である。

| 製品 | その製品の答え | 何が起きるか |
| --- | --- | --- |
| X-TEA | `FieldOptions`・`TypeOptions`の文字列に、幅・改行・配置・編集コード・参照・区分値をまとめる | 意味と表示が混ざり、実行先を変えると再設計になる（知識目録I-2・I-3） |
| LANSA | 項目に既定の表現（Edit Code・Edit Mask・Visualization）を持たせ、画面で上書きできる | 既定と上書きの二層になり、どちらが効いたかを読む必要がある |
| 旧製品 | 出力の宣言に**SQLの書式関数を直接書く**（`TO_CHAR(列, '書式')`）。同じ項目でも出力ごとに書式を選べる | **同じ項目が、同じ宣言層の中で複数の書式を持つ**（A16） |

旧製品の答えは、実際に**同じ項目に二つの書式が併存している**ことで観測できる。採取した宣言のうち、次の6項目が同じ層の中で二つの書式で現れる。

- 日付の4項目（入学・卒業・雇用契約の開始と終了）：`YYYYMMDD` と `YYYY/MM/DD`
- 単価の2項目（受講単価・授業単価）：`FM999999999` と `FM99999999999`

**これ自体は欠陥ではない。** 取込用の画面では `YYYYMMDD`、照会用の画面では `YYYY/MM/DD` で見せたいことはある。問題は、**その差が「表示の都合」なのか「別の意味」なのかを、宣言から読めない**ことである。書式が出力の宣言に散らばると、同じ項目の見え方が出力ごとに違い、正本には何も残らない。

**TEIの現在地は、この問いに答えていない。** `semantic.Attribute` は `Display`（表示名）を持ち、`labelOf`（`internal/applicationview/view.go`）がそれをラベルに使う。しかし**値の書式**を持つ場所が無い。`std.date` は暦日として型で決まり、`std.money` は金額として型で決まる。型が書式を決まると、同じ型を「取込では数字だけ、照会では区切り付き」に見せ分けられない。

**「型が書式を決める」の実体は `inputKind`（`internal/applicationview/view.go`）である。** `typeRef` を一つの `switch` で入力の種類へ写す——`std.integer`・`std.decimal`・`std.money` → `number`、`std.date` → `date`、`std.datetime` → `text`（moment はゾーンを持つ値なので、ゾーンを表せない `datetime-local` ではなく RFC3339+オフセットを受ける text。#9009）、`std.time` → `time`、`std.boolean` → `checkbox`、それ以外 → `text`。**この関数は型だけを読み，属性も出力も見ない**ので、同じ型の項目はどの画面でも同じ入力の種類になる。呼出しは3箇所（`browse.go:156`・`header_detail.go:246`・`view.go:210`）。<br>**これは「値の書式をどこが決めるか」への TEI の現在の答えである**——型が決める。だから同じ型を二つの書式で見せることは、いまはできない。`Display` が見せるのは**ラベル**（人間向けの名前）であって値の書式ではない（`labelOf` は `Display` → `Symbol` の順にフォールバックするだけ）。**A16の反例は、この `inputKind` の設計そのものに対して立つ。**


これは [#2497](https://github.com/hat47x/tei-platform/issues/2497)（構造保存写像と多様なProjectionの意味忠実度・編集逆写像）の範囲である。同 Issue は「可視化のグレイン・選択・Snapshot・完全性・編集操作を明示する」「実装上のRendererやPluginを意味の第二正本にしない」を初期の検討事項に挙げている。**A16は、その検討事項に具体的な反例を一つ足す。**

| 問い | 決めること | 決める場所 |
| --- | --- | --- |
| 値の書式は正本か、投影か | 同じ型の値を出力ごとに違う書式で見せることを、正本の宣言で許すか、投影の設定に置くか | [#2497](https://github.com/hat47x/tei-platform/issues/2497) |
| 書式の違う二つの出力を、同じ意味と読めるか | 値を照合するとき、同一性を書式から独立に決められるか | 同上 |

**採用済みの設計（LA-04）は、まだ実装されていない。** 三製品対照の別稿が「項目に既定の表現（表示書式・候補の出し方）を持たせ、画面で上書きできるようにする」を**採る**と定めている（LANSA の Edit Code／Visualization と X-TEA のプロンプタを根拠にする）。だが `semantic.Attribute` は `Display`（表示名）しか持たず、**既定の表示書式を置く欄が無い**。`inputKind` が型だけで入力の種類を決めるので、**属性ごとの既定書式も画面ごとの上書きも置き場所が無い。**<br>**つまり A16 の反例は「未決の設計問い」ではなく「採用済みの設計が未実装」である。** この区別は次の担当に効く——#2497 で決めるのは「正本か投影か」だけでなく、**LA-04 をどこへ実装するか**（`semantic.Attribute` に欄を足すのか、`inputKind` に上書きを許すのか）である。

### 2.3 値の変換に失敗したときの、影響の広さ（A17）

A12（行の有無を値の空で判定する）を読む過程で、**変換の失敗がどこまで巻き込むか**という別の面が見つかった。三製品を並べると、影響の広さがそれぞれ違う。

| 製品 | 変換に失敗したとき何が起きるか | 影響の広さ |
| --- | --- | --- |
| 旧製品 | 結果セットから値を取り出して型へ変換する箇所で例外を捕まえ、**エラーの印を立ててその関数を閉じる**。閉じる処理はエラー印を見て `RETURN_CODE` に `99` を入れ、**トランザクションをロールバックする** | **関数全体**。1項目の変換失敗で、その画面の一連の操作がすべて取り消される |
| X-TEA | 同じく、値の取り出しで例外を捕まえると `setErrorAndCloseFunction()` を呼ぶ。この呼出しは Driver の 128 箇所にあり、関数を閉じる経路へ合流する。閉じる処理はエラー印を見て `RETURN_CODE` を `99` にし、ロールバックする | **関数全体** |
| TEI | 規則の判定で読めない値に当たると、**その規則だけ**を「判定できない」とし、理由を付けて返す（`UndecidedReason`・`undecided`）。他の規則の判定は続く | **規則一つ** |

**旧製品とX-TEAが同じ形をしている点が要点である。** どちらも「値が読めない」を「関数（画面）の失敗」へ畳む。TEIは「規則の不成立」と「判定できない」と「実行の失敗」を分け、読めない値を**判定できない**として残す。

これは A6（業務拒否をERROR状態にする）と同じ方向の判断だが、粒度が違う。A6は「拒否・競合・障害・不明を区別するか」であり、A17は**「区別したうえで、一つの失敗がどこまでを巻き込むか」**である。TEIは規則の粒度で止める判断を既に採っている。

**ただし、この判断が及ぶ範囲を確かめた文書は無い。** 規則の判定が「判定できない」で止まることは `internal/semantic/validationeval` の試験で固定されているが、**その「判定できない」が能力の実行や確定をどこまで止めるか**は、規則の消費者ごとに違う。次の問いはこれである。

| 問い | いま言えること | 次の判断 |
| --- | --- | --- |
| 規則が「判定できない」とき、その能力の実行を止めるか | `Tri` の三段は決まっている。止めるかは消費者の判断 | 止める／止めないを、規則の宣言で選べるようにするか、能力の結末として固定するか |
| 一部の規則だけが「判定できない」とき、残りの規則の答えを返すか | 現行は規則ごとに答えを返す | 返すことを契約に書くか、全件揃わなければ未判定とするか |

## 3. 取り入れた知見と、その裏付け

取り入れたのは「境界」「宣言から生成」「1能力1トランザクション」「結果の型付き区別」の4つである。いずれもTEIの既存機構で代替でき、新規機構を増やしていない。

- **境界**: 呼出し単位で確定・取消を決めるという発想は、能力1件を1トランザクションにする現行の形に一致する。旧製品は保存先ごとに確定するため、**複数保存先では原子性が無い**。TEIはその前提を明示して主張しない（A5）。
- **宣言から生成**: 表名・列名・主キー・NULL可否を宣言から決める発想は、Persistence Mappingと方言ビルダで実現済み。旧製品の「入力順でSET/WHEREを切り分ける」部分は**採用しない**。列の追加や入力順の変更が意味を壊すためである（A2）。
- **1能力1トランザクション**: 経路4で、ヘッダの更新・明細の削除・明細の挿入が1トランザクションで確定し、規則違反と期待値不一致の双方で全体が戻ることを観測した。
- **結果の型付き区別**: 業務拒否を「エラー」に畳まない。経路1の`duplicate`／`conflict`、経路3の`COMMIT_UNCERTAIN`が該当する。

## 4. 取り入れない設計と、その理由（再掲）

| 取り入れない設計 | そのまま入れると起きること | TEI側の代替 | 記録先 |
| --- | --- | --- | --- |
| 入力順でSET/WHEREを切り分ける | 列追加・入力順変更で更新対象が黙って変わる | キーと期待状態を明示する導出`update` | U1 |
| 値を文字列連結で埋め込む | 型・引用符・NULLの意味が呼出側の規約依存になる | typed値の束縛、`presence`入力型 | U18候補 |
| 保存先ごとの個別確定 | 複数保存先で部分確定が見える | 同一データソース内の1トランザクションだけを主張 | U15候補 |
| 業務拒否をERROR状態にする | 拒否・競合・障害・不明を区別できない | 結末語彙と実行エラーの分離 | U17候補 |
| 行ごとに1文を実行する | 途中までの成功が業務結果にならない | 1能力1トランザクション | U13候補 |
| 件数分割の並列実行 | 分割の重複適用・残り寄せの二重適用 | 単一トランザクション（分割は別の設計課題） | U14候補 |
| 画面が物理SQLとTx境界を持つ | 検収済みの保証を画面経由で迂回できる | 画面は能力・Contract Queryを参照する | U8・U19候補 |
| 差込みを式の文字列として評価する | 名前が静的に解決されず、改名に追従せず、存在しない名前はその段まで失敗しない | 位相・読み取り・提案を型で持つ`application.Hook` | A9 |
| 宣言に無い結末語を「この段を飛ばす」として働かせる | 語彙が閉じず、綴り間違いが意味を持つ | `hook.ValidateOutcome`が語彙外を拒否する。到達性は`VocabularyReachOf` | A10・A11 |
| 行の有無を出力項目の値の空で判定する | 行が無い場合と、行はあるが項目がNULLの場合が同じ表現になる | `presence`入力型、`Tri`、`Coverage` | A12 |
| 特殊文字を検査より先に退避する | 長さの検査が退避後の文字数を数える。復元で利用者の全角文字が化ける | typed値の束縛。符号化の前後で検査の対象を変えない | A13 |
| 値の変換失敗を関数全体の失敗へ畳む | 1項目の変換失敗で、その画面の一連の操作がすべて取り消される | 規則一つを「判定できない」で止め、他の規則の判定は続ける | A17 |
| 版の同一性をファイルの更新時刻で代用する | 内容が同じでも時刻が変われば読み直し、内容が変わっても時刻が同じなら読まない | Source指紋・Model Revision・`STALE_SNAPSHOT` | A15 |

## 5. フロントエンドは旧製品の方式に拘束されない

旧製品の画面4種JSONから**持ち込まない前提**を3つ固定する。

1. **画面が物理SQLを宣言する前提を持ち込まない。** 画面は能力とContract Queryを参照し、表示・入力・検証だけを宣言する。物理スキーマとトランザクション境界は能力側の資産である。
2. **総件数と明細を別の問い合わせにする前提を持ち込まない。** 2問い合わせは同一スナップショットを保証せず、ページ境界で行の重複・欠落が起きる。TEIは読み取りの被覆を`partial`と明示できる契約を持つ（U2）。
3. **検証宣言とトランザクション宣言が、宣言だけで規則と原子性を成立させる前提を持ち込まない。** 規則は物理制約と対応して初めて強制される（U10）。画面生成は同じ操作契約へ接続する段階で、この2つを前提にしない。

TEI独自の発展方向は、既存の生成経路（標準操作の導出・Contract Query・能力宣言）を画面側の単一の参照元にすることである。**画面は操作契約の消費者であり、正本ではない。**

## 6. 適用限界（この文書から名指しする未対応）

| 条件 | いま言えること | 次の判断 |
| --- | --- | --- |
| 明細の同時変更（U11） | ヘッダの期待状態は明細を被覆しない。反例を試験で固定した | 明細の行版／集合ダイジェストを期待状態に含めるか |
| 差し替えの冪等性（U12候補） | 多階層の保存はOperationID・確定記録を持たない。再送で再適用され得る | 経路3の機構を多階層へ拡張するか、拡張しないと明記するか |
| 規則の物理強制（U10） | 宣言だけでは強制されない。索引の有無で結果が変わる | 宣言から物理制約を導出するか、対応表を検収するか |
| 複数階層の導出（U9） | 導出はDataごとの操作しか作らない。多階層は手書き能力 | 導出へ載せるか、能力宣言の形式を標準化するか |
| 行単位の成否（U13候補） | 1能力1トランザクションのため、部分成功の語彙が無い | 必要になった時点で語彙を設計する |
| 分割実行（U14候補） | 取り入れない。原子性・決定性の保証が無い | 必要なら別Issueで設計する |
| 複数ストア（U15候補） | 同一データソース内だけを主張する | 越境が必要な案件で補償・確定記録を設計する |
| 値の書式（A16） | 旧製品は同じ項目に二つの書式を持ち、TEIは値の書式を持つ場所が無い | 書式を正本の宣言に置くか、投影の設定に置くか（[#2497](https://github.com/hat47x/tei-platform/issues/2497)） |
| 「判定できない」の波及（A17） | 規則一つは「判定できない」で止まる。能力の実行や確定をどこまで止めるかは未決 | 止める／止めないを規則の宣言で選ぶか、能力の結末として固定するか |

## 7. 停止条件

- 「宣言から生成」と言いながら、SET/WHEREを入力順で切り分ける方式を残した場合は停止する（A2）。
- 複数保存先にまたがる保存を、単一トランザクションの保証として引用した場合は停止する（A5）。
- 業務拒否と実行障害を同じ結果として表示した場合は停止する（A6）。
- 行ごとの実行を、行単位の成否が返っていると読ませた場合は停止する（A3）。
- 画面が物理SQLやトランザクション境界を宣言する形へ戻した場合は停止する（§5）。
- 値の変換失敗を、規則の「判定できない」ではなく関数全体の失敗として扱った場合は停止する（A17）。
- 同じ項目の見え方の違いを、宣言から読めないまま出力ごとに散らかした場合は停止する（A16）。
- 旧製品の識別情報（名称・所在・集計）を公開文書へ書いた場合は停止する（文書品質 §11.1）。

## 8. 観測対象の保全

この文書の根拠になった旧製品のソース（宣言・画面・帳票、Ruby ライブラリ、JS、テンプレート）は、非公開の資料庫の `archives/` に私的アーカイブとして保全した（採取 2026-11-30、分析に不要な IPA フォント・業務データを含みうる DB ダンプ・接続先情報は除外し、理由をアーカイブの README に記した）。全ファイルの SHA-256 一覧を併置している。

アーカイブは**参照資料**であり、このリポジトリの仕様・設計の正本ではない。分析の結論はこの公開文書へ一般化して書き、元の本文・所在・名称は写さない（[文書品質 §11.1](../../docs/documentation-quality.md#111-非公開資料を指すときの書き方)）。

## 9. この文書が主張しないこと

- 旧製品の構造をTEIが再現した、という主張はしない。観測したのは**構造**であり、その動作をTEIで同一に再現した証拠は無い。
- 旧製品の不具合をTEIの欠陥と読み替えない。ここに書いた「取り入れない設計」は、TEIが同じ問題を持ち込まないための判断である。
- A16（値の書式）と A17（「判定できない」の波及）は、**問いを固定しただけで答えを決めていない**。どちらも「TEIの現在地」を書いたもので、採用する設計ではない。
- A9〜A15 の観測値（件数など）は採取アーカイブの範囲での値であり、頻度や省コード率を表す数値ではない。
- 取り入れた4つの知見のうち、複数ストア・分割・行単位成否は**実証していない**。実証済みなのは単一データソース・1能力1トランザクション・型付き結果の3つである。
