# 三要素モデルの宣言写像で実 PostgreSQL から行を読んだ観測（2026-12-08）

## 節の索引

各節はこの文書の一番上の見出しです。

- [何を確かめたか](#何を確かめたか)
- [観測に使った実データベース](#観測に使った実データベース)
- [観測した内容](#観測した内容)
- [独立したExpected](#独立したexpected)
- [サイクル全体を実DBで回した観測（同じ使い捨てクラスタ）](#サイクル全体を実dbで回した観測同じ使い捨てクラスタ)
- [TEI 自身の保存経路との関係](#tei-自身の保存経路との関係)
- [主キー以外の一意制約を実DBで観測した（同じ使い捨てクラスタ）](#主キー以外の一意制約を実dbで観測した同じ使い捨てクラスタ)
- [宣言された外部参照を実DBで観測した（同じ使い捨てクラスタ）](#宣言された外部参照を実dbで観測した同じ使い捨てクラスタ)
- [宣言のディレクトリで、mapping をまたぐ参照を解決した（同じ使い捨てクラスタ）](#宣言のディレクトリでmapping-をまたぐ参照を解決した同じ使い捨てクラスタ)
- [TEI 自身の保存経路が書いた行を、TEI 自身の行判定が読んだ（自己適用の最終段）](#tei-自身の保存経路が書いた行をtei-自身の行判定が読んだ自己適用の最終段)
- [読み取りの上限が「見えない3行」だったのを直した（同じ使い捨てクラスタ）](#読み取りの上限が見えない3行だったのを直した同じ使い捨てクラスタ)
- [関係の格納先を宣言から導いた（未読であることを明示して）](#関係の格納先を宣言から導いた未読であることを明示して)
- [関係自身の行を実DBから読み、親の無い組を見つけた（同じ使い捨てクラスタ）](#関係自身の行を実dbから読み親の無い組を見つけた同じ使い捨てクラスタ)
- [外部キーの削除時・更新時動作を観測し、差分で比較した（同じ使い捨てクラスタ）](#外部キーの削除時更新時動作を観測し差分で比較した同じ使い捨てクラスタ)
- [TEI の宣言はリポジトリに同梱されていない（試して分かったこと）](#tei-の宣言はリポジトリに同梱されていない試して分かったこと)
- [この観測が確かめないこと](#この観測が確かめないこと)

## 何を確かめたか

`persistence` 投影が返す写像（`DataElement.table` / `DataAttribute.column`）だけを使い、
`internal/threeelementpg` が実 PostgreSQL 17.12 から行を読み、`check-rows` がその行を
判定できることを、実データベース上で観測した。

**宣言が無いモデルは読まない**ことも同じ観測で確かめた（接続の前に拒む）。

## 観測に使った実データベース

資格情報がこの環境に無い（`pg_hba.conf` は全て `scram-sha-256`、パスワードは
リポジトリへ置かない規約）ため、**使い捨てのクラスタを自分で作って観測した**。
既存のクラスタには触れていない。

```powershell
$pgbin = "C:\Users\yhata\AppData\Local\PostgreSQL\17\bin"
$data  = "D:\GIT\hat47x\.scratch\pg-tei-three-element"
& "$pgbin\initdb.exe" -D $data -U postgres --auth=trust --encoding=UTF8 --no-locale
Start-Process -FilePath "$pgbin\pg_ctl.exe" -ArgumentList @(
  "-D", "`"$data`"", "-o", "`"-p 55433 -c listen_addresses=127.0.0.1`"",
  "-l", "`"$data\server.log`"", "-W", "start") -WindowStyle Hidden
& "$pgbin\createdb.exe" -h 127.0.0.1 -p 55433 -U postgres tei_three_element_e2e
```

`initdb --auth=trust` は**使い捨てのローカルクラスタ**だから成立する。既存クラスタの
認証を変える話ではない。

停止は `pg_ctl -D $data stop`。

## 観測した内容

テーブルは2つ。**キーを強制する表**と、**同じ列を持つが制約を課さない表**。

```sql
create table tei_three_element_orders ("orderId" text primary key, amount_cents numeric);
create table tei_three_element_orders_unconstrained ("orderId" text, amount_cents numeric);
insert into tei_three_element_orders_unconstrained values ('o-1',12.5),('o-1',7),('o-2',null);
```

1つ目は重複を持てないので、読み取りは違反を0件と判定する（**判定は常時オンではない**）。
2つ目は制約が無いので重複とNULLが存在でき、読み取りが両方を見つける。

`tei three-element check-rows -model … -rows-dsn <dsn>` の実測:

```
ok: true | violated: 1 | generatorOutput: False | nulls: ['order.amount']
  order declared-key-is-unique: violated at row(s) [0 1] on orderId=o-1
```

- `generatorOutput: False` — 実DBから読んだ行は生成物ではないので、判定は空ではなく
  そのデータについての証拠になる。
- `violated: 1` — 実表にあった重複キーを見つけた。
- `nulls: ['order.amount']` — 非null許容の欄にあるNULLを名指した。
- 列は宣言された2列だけを読んだ（`select *` ではない）。

宣言の無いモデル（`order-system`）に到達不能な DSN を渡すと:

```
{"ok":false,"error":{"code":"PERSISTENCE_UNMAPPED",
 "message":"the model declares no persistence mapping: no Data element has a table, so there is nothing to read and no name is derived from an identity"}}
```

接続の前に拒むので、メッセージに接続失敗は現れない。

## 独立したExpected

`internal/threeelementpg/rowreader_test.go` の
`TestReadRowsAgainstRealPostgres` が上記を固定する。期待値は実装の出力からではなく、
「実表に置いた重複とNULLを判定が見つけるはず」という意味から書いた。
`TEI_THREE_ELEMENT_PG_DSN` が無い環境では SKIP する（この観測は上のクラスタを
立てたときにだけ実行される）。

## サイクル全体を実DBで回した観測（同じ使い捨てクラスタ）

`dev-check` にも `-rows-dsn` を足したので、5つの段（validate・diagnose・obligations・test-data・check-rows）を1コマンドで実DBの行に対して回せる。実測:

```
clean: False | rowSetSupplied: True | violated: 1 | nulls: 1
  test-data : supplied: 3 row(s), 6 value(s)
  check-rows : 1 satisfied, 1 violated, 0 not evaluable, 1 null(s) in a non-nullable column
```

`rowSetSupplied: True` なので行の段は生成物ではなく実データを判定している。宣言の無いモデルに到達不能な DSN を渡すと、`check-rows` と同じく**接続の前に** `PERSISTENCE_UNMAPPED` で拒む。

## TEI 自身の保存経路との関係

TEI の `-postgres-store`（X-TEA の宣言効果を実DBへ当てる経路）を同じ使い捨てクラスタで走らせ、`TestCLIAppliesADeclaredEffectToRealPostgres` が **PASS** した。TEI が自分で `public.xtea_orders` を作り、行を書いている。ただしこの試験は終了時に表を落とすので、**その表を後から写像で読む観測はまだ行っていない**。TEI 自身の保存データに写像を当てるには、TEI が宣言するデータモデル（X-TEA の `sales.order` など）と三要素モデルの対応を決める必要があり、その対応は未決である。

## 主キー以外の一意制約を実DBで観測した（同じ使い捨てクラスタ）

TEI の宣言は主キー以外にも一意制約を述べられる（`unique <name> { attribute … }`）。三要素モデルは当初それを表現できず、行判定はキーしか一意性を判定していなかった。`DataElement.uniqueConstraints` と義務種別 `declared-unique-constraint-is-unique` を足し、宣言から写像と一緒に運ぶようにした。

実表は「注文 id は毎行違うが reference が重複する」形にした。実測:

```
violated: 1 | satisfied: 2
  sales.order declared-key-is-present: satisfied
  sales.order declared-key-is-unique: satisfied
  sales.order declared-unique-constraint-is-unique: violated at row(s) [0 1] on sales.order.reference=r-1
```

**キーは満たされ、宣言した一意制約だけが破られている**——キーだけを見ていた頃はこの違反を見られなかった。制御実行で確かめた: 制約の判定を外すと `TestRowCheckJudgesADeclaredUniqueConstraint` が「no finding is stated for the declared unique constraint」で落ちる。

## 宣言された外部参照を実DBで観測した（同じ使い捨てクラスタ）

TEI の宣言は外部参照も述べられる（`foreign-key <name> { source … references … target … }`）。三要素モデルは `foreignKeys` と義務種別 `declared-foreign-key-resolves` を持ち、行判定が「子の値に親が無い」を見つけられるようになった。

2つの宣言（子＝注文、親＝顧客）を同じモデルに適用し、実DBの2表を読んだ。子の表は制約を課さずに作った（制約を課す源では違反が存在できないため）。実測:

```
--- PASS: TestReadDeclaredReferenceAgainstRealPostgres
# o-1 -> c-1（親あり）, o-2 -> c-9（親なし）を読み、
# declared-foreign-key-resolves が violated
```

**親の行集合が無いときは not-evaluable** になる（空の親集合は何も決めないので、satisfied と言えば見ずに解決したと主張することになる）。制御実行で確かめた: 親が無いときに violated とする実装へ変えると `TestRowCheckCannotJudgeAReferenceWithoutParentRows` が落ちる。

CLI の `-persist-file` は1ファイル1宣言なので、他の mapping を指す参照は `UnresolvedRefs` として名指される（名前から対象を推測しない）。

## 宣言のディレクトリで、mapping をまたぐ参照を解決した（同じ使い捨てクラスタ）

宣言は他の mapping を参照できる（`references sales_core.customer`）が、その宣言は普通は別ファイルにある。`-persist` が 1 ファイルしか読まなかったため、この参照はCLI から解決できなかった（`UnresolvedRefs` として名指すだけで、推測はしない）。`-persist` を**ファイルまたはディレクトリ**に変え、ディレクトリなら全宣言を読むようにした。

2 宣言（顧客・注文）を 1 ディレクトリに置き、モデルは**写像も参照も述べず**、実DBの2表を読んだ。実測:

```
violated: 1 | satisfied: 4
  sales.order declared-foreign-key-resolves: violated at row(s) [1] on sales.order.customer_id=c-9
```

`persist` で始まらないファイル（capability）は宣言ではないので無視し、`persist` で始まるのに読めないファイルは `PERSIST_DECLARATION_FAILED` で拒む（黙って捨てると、呼び手が読ませたかった宣言が消える）。

制御実行で確かめた: ディレクトリの先頭ファイルだけを読む実装へ変えると `TestPersistenceResolvesAReferenceAcrossADirectory` が落ちる。

## TEI 自身の保存経路が書いた行を、TEI 自身の行判定が読んだ（自己適用の最終段）

これまでの観測は、試験が作った表と行を読むものが多かった。ここでは **TEI 自身の保存経路**（`tei view -execute -postgres-store`）に実DBへ 2 行を書かせ、**その同じ行を TEI 自身の行判定**が、TEI 自身の `persist` 宣言から導いた写像で読んで判定した。試験が書いた行は無い。

宣言に主キー以外の一意制約（`unique by_status { attribute sales.order.status }`）を述べ、TEI に status が同じ 2 行を書かせた。実測:

```
--- PASS: TestTEIsOwnStoreWritesRowsItsOwnRowCheckReads (8.11s)
# TEI の保存経路が 2 行を書き、comitted/persisted を報告
# その行を写像で読み、declared-key-is-unique は satisfied、
# declared-unique-constraint-is-unique は violated（status が同じ 2 行）
```

**キーは満たされ、宣言した一意制約だけが破れている。** 制御実行で確かめた: 宣言から `unique by_status` を外すと「no finding is stated for the declared unique constraint」で落ちる（判定は宣言から来ている）。

表は宣言が述べる制約を課さずに作った（制約を課す源では違反が存在できないため）。

## 読み取りの上限が「見えない3行」だったのを直した（同じ使い捨てクラスタ）

これまでの `check-rows -rows-dsn` は、**DB から最大3行しか読まない**ことをどこにも書かずに固定していた。呼び手は自分の表の3行だけを判定していて、それを知る手段が無かった。

`-db-limit` を足し（既定 100、**0 は LIMIT なし**）、読んだ側が適用した上限を `rowSetNotCovered` に載せるようにした。実測:

```
-db-limit 5 → {} the-read-is-bounded-so-it-is-a-sample-not-the-whole-table (at most 5 row(s) per element)
-db-limit 0 → the-columns-hold-what-the-schema-holds-not-what-the-business-means
              columns-the-model-does-not-declare-are-not-read
              no-limit-was-applied-what-the-table-contains-beyond-the-query-is-not-established
              table public.xtea_bound: every row the table has was read (4)
```

`-db-limit 0` は **2つを並べて述べる**。一般論として「LIMIT を適用しなかった」（`no-limit-was-applied-…`：その表が問い合わせの外に何を持つかはこの読みでは分からない）を述べ、加えて**各表の実際の行数と突き合わせて「全行を読んだか」**を述べる。前者だけでは「全行を読んだか」が分からず、後者だけでは「上限を掛けていない」ことが読み手に伝わらないため、**両方を載せる**。後者の突き合わせは無制限読みのときにしか成立しない強い主張である。

`-db-limit 0` は `LIMIT 0`（0行）ではなく **LIMIT 句を付けない**。最初この2つを取り違えて 0 行を読み、行判定が空になった——自分で書いた変更を実測して直した。

制御実行で確かめた: 固定の3に戻すと `TestCheckRowsStatesTheDatabaseBoundItApplied` が「the answer does not state the applied bound」で落ちる。

## 関係の格納先を宣言から導いた（未読であることを明示して）

TEI の宣言は関係の格納先も述べられる（`relation-storage <mapping> { relation … component … }`）。これは `persist` とは**別のトップレベルの宣言**で、対象の mapping の名前を持つ。三要素モデルの `DataRelation` に `storageTable` / `storageColumns` を足し、写像の導出が `relationStorages` と `unmappedRelations` を返すようにした。

`-persist` の読み取りは、`persist` で始まらないファイルを宣言ではないとして飛ばしていた。そのため関係の格納先は**実ワークスペースからは決して運ばれなかった**。`relation-storage` を別種の宣言として読み、名前の指す mapping に attach するようにした（指す mapping が無ければ `PERSIST_DECLARATION_FAILED` で拒む——付く先が無いのに黙って捨てない）。

実測（実DBは不要。宣言の解釈のみ）:

```
relationStorages: [{dataId: sales.order, relationId: sales.order.lines,
                    table: public.xtea_order_lines,
                    columns: [{sourceAttribute: sales.order.order_id, column: order_id}]}]
limit: relation-storage-is-derived-but-a-relations-own-rows-are-not-read
```

格納先を導いた当初は関係自身の行を読んでいなかったので、限度の言葉を「導出していない」から「導出したが行を読まない」へ直した（**その後の段で関係自身の行も読むようになった**ので、限度の言葉はさらに「この投影は導出するが、行を読むのは行の出所を渡した check-rows だけ」へ直した）。制御実行で確かめた: `relation-storage` のファイルを飛ばすと `TestPersistenceAttachesARelationStorageDeclaration` が「relationStorages = [], want one」で落ちる。

## 関係自身の行を実DBから読み、親の無い組を見つけた（同じ使い捨てクラスタ）

格納先を導くだけだった段を進め、**関係の格納表そのものを読んで判定**するようにした。関係の行は Data 要素の行ではないので `GeneratedDataset.RelationRows` に載せ、義務種別 `declared-relation-storage-resolves` で「関係の行が持つ値は、その元の Data 要素の行に存在する」ことを判定する。

実表は「注文 o-1 は在るが o-9 は無い」形にし、関係表は**制約を課さずに**作った（制約を課す源では違反が存在できない）。実測:

```
--- PASS: TestReadRelationStorageAgainstRealPostgres (0.13s)
# 関係表から 2 行を読み、o-9 の組が元の要素に無いことを violated として報告
```

**元の要素の行が集合に無いときは not-evaluable**（空の親集合は何も決めない）。制御実行で確かめた: 関係行の判定を外すと `TestReadRelationStorageAgainstRealPostgres` が「no finding is stated for the relation storage」で落ちる。

## 外部キーの削除時・更新時動作を観測し、差分で比較した（同じ使い捨てクラスタ）

main には「宣言 → DDL」までが入っていたが、**カタログから動作を読み直して比較する経路が無かった**。そのため DB が `ON DELETE CASCADE` や `ON UPDATE CASCADE` を執行していても `NO ACTION` と見分けがつかず、宣言が述べた執行と実際が違っても「差分なし」と報告されていた。

- カタログが `pg_constraint.confdeltype` / `confupdtype` を読み、`physical.ForeignKey.OnDelete` / `OnUpdate` に載せる。
- 差分は外部キーを**名前だけで突き合わせず削除時の動作も比べる**。宣言 `cascade` 対 DB の NO ACTION は「差分なし」ではなく **drop＋add**（PostgreSQL は動作を in-place で変えられない）。宣言の無指定と DB の NO ACTION は同じ執行なので一致とみなす。
- **更新時は宣言できない差として名指す**: 意味モデルは `OnDelete` だけを持ち（`internal/semantic` の閉包試験が固定）、永続化宣言言語にも欄が無い。よって NO ACTION 以外の観測動作は「一致」でも「変更」でもなく `schemadecl.Diff.Undeclared` に載る。TEI は宣言できない振る舞いを書き換えず、他の変更の計画も妨げない。

実測（使い捨てクラスタ、すべて PASS）:

- `TestOnDeletePolicyIsEnforcedByRealPostgres`: cascade が参照行を削除し、restrict が親削除を制約名付きで拒否する。
- `TestTheObservedDeleteActionIsComparedAndChangedByARealPlan`: 観測が NO ACTION を読む → 一致する宣言は差分ゼロ → `cascade` 宣言は drop＋add → 適用後に DB が CASCADE を執行（親削除で子が消える）→ 再度の差分はゼロ。
- `TestTheObservedUpdateActionIsReportedAsUndeclared`: 既定の DB は `undeclared` 空、`ON UPDATE CASCADE` は名前と動作が載る。同じ diff の列追加はそのまま描画・適用できる。
- `TestTheObservedUpdateCascadeIsEnforced`: 親キーを更新すると子行が実際に書き換わる（名指した動作は実在する）。

制御実行で load-bearing を確かめた: 差分の比較を外す／`confdeltype` を読むのをやめる／`confupdtype` を読むのをやめる／`undeclared` の報告を外す、のいずれでも対応する試験が落ちる。

## TEI の宣言はリポジトリに同梱されていない（試して分かったこと）

「TEI 自身の宣言を正本にする」を強めるため、`examples/xtea-lowcode` に `persist` 宣言を同梱しようとした。**これは失敗で、戻した。**

理由は2つ、どちらも実測:

1. 同梱すると `validate -workspace examples/xtea-lowcode` の警告が **2 件から 3 件**に増えた。同梱した宣言が `ON_DELETE_NOT_CARRIED_BY_STORAGE` を新たに出し、その理由は「関係 `sales.order.lines` の対象 `sales.order_line` に永続化写像が無いので外部キーを作れない」——つまり例の**別の欠落**が露出した。
2. 例の README は「`validate` は2つの警告を返す」と明記しており、3件にするのは例の文書化された振る舞いを壊すことになる。

**訂正（2026-12-09）**: 上を書いた時点では「`sales.order_line` が例のどこにも宣言されていない」と述べたが、**これは誤りだった**。`sales.order_line` は `examples/xtea-lowcode/semantic/sales/order.tei` の `data OrderLine`（namespace `sales`）として宣言されている。当時は使用箇所だけを grep して宣言を読んでおらず、名前が `OrderLine` と綴られることを見落とした。したがって警告が3件になったのは「例の意味モデルが不完全だから」ではなく、**`sales.order` の写像だけを足して `sales.order_line` の写像を足さなかったため、関係の on-delete を運ぶ外部キーが作れなかったから**である。例のモデルは完全であり、写像を完備すればこの警告は解消できる見込みである（本項の続きとして確かめる）。

結論として、この項を書いた時点では **TEI 自身の `persist` 宣言はリポジトリに同梱されていなかった**（存在したのは `cmd/tei/cli_postgres_store_pg_test.go` が実行時に使い捨て DB 用の複製へ書き込む宣言だけだった）。

**その後、同梱された（2026-12-09 追記）**: 例の意味モデルが完全であることを確かめたうえで `examples/xtea-lowcode/databases/sales-core/persistence/`（`order.tei`・`order_line.tei`）を同梱し、`validate` の警告は **3 件**（`UNBOUND_DATASOURCE`・`HEADER_DETAIL_PATTERN_BINDING_REQUIRED`・`sales.order.lines` の `preserve` に対する `ON_DELETE_NOT_CARRIED_BY_STORAGE`）で落ち着いた。例の README もその実測に合わせてある。同梱した写像は後に、**例そのものを入力にした一連の実演**（宣言 → DDL → 実 DB への書込み → 実 DB からの読取り → 行判定 → 削除時の cascade 強制）の正本として使われている（`TestTheShippedExampleRunsDeclarationToDDLToWriteToReadToRowCheck`・`TestTheShippedExampleAdoptsItsOwnTablesFromTheDatabase`・`TestReferenceWorkspaceRelationStorageJudgesTheRelationsOwnRows`・`TestSaveUnitSavesAParentAndItsLinesOnTheShippedExampleMappings`）。**この項の元の結論は当時のものであり、現在は同梱されている。**

## この観測が確かめないこと

- **Owner の意味受理**ではない。列に入っている値が業務の意味で正しいかは判定しない。
- **全テーブルの走査**ではない。宣言写像がある要素だけを読む。
- **行数の網羅**ではない。`-db-limit 0` は LIMIT を付けないが、表の全行を返したことは表の件数との比較で述べるだけで、クエリ結果が表の全体であることの証明ではない。
- 既存クラスタ（`postgresql-x64-17`）に対しては実行していない。資格情報が無いため。
- 関係（relation）の格納先は**導出する**（`relationStorages`／`unmappedRelations`）が、**関係自身の行を読むのは行の出所を渡した `check-rows` だけ**であり、この文書の写像投影は読み取りを行わない。
