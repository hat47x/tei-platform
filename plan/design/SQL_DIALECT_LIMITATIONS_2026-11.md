# SQL Dialect Abstraction の制限事項

- **状態**: 実装済みの範囲と未対応の記録（2026-12-02 更新: SQLite の Desired 実現と移行描画を追加）
- **対象**: `internal/database/sqlgen`、`internal/database/providers/{postgres,oracle,sqlite}`、`internal/database/persistence`、`internal/database/migration`
- **関連文書**: [プラグインと配布一式](../../docs/plugins.md)、[全体構成](../../docs/architecture.md)、[オフライン物理実現ポリシーのADR](../adr/0013-offline-physical-realization-policy.md)

## 0. この文書の対象範囲は二つに分かれる

同じ「方言」でも、**読む/書くためのSQLを組み立てる層**（`sqlgen` と各 dialect adapter）と、**Persistence Mapping から物理スキーマと移行SQLを作る層**（`persistence.RealizeDesired` と各 provider の realization policy／migration renderer）は別の契約である。前者は §2〜§5、後者は §4b〜§4d で扱う。片方の対応を他方の対応と読み替えない。

## 1. この文書の役割

SQL方言の共通契約（`internal/database/sqlgen`）が何を吸収し、何を吸収しないかを一か所にまとめる。契約の正本は実装と、実装と表が一致することを確認する試験である。この文書はその記録であり、契約そのものの正本にはならない。

## 2. 共通契約が運ぶもの

次の構成要素は `SelectOptions` が運び、各 adapter が生成する。

| 構成要素 | 生成位置 | PostgreSQL | SQLite | MySQL |
| --- | --- | --- | --- | --- |
| CTE（`WITH`） | 文の先頭 | 対応 | 対応（`WITH RECURSIVE` も可） | 対応 |
| 名前付きウィンドウ（`WINDOW`） | `GROUP BY` / `HAVING` の後、`ORDER BY` の前 | 対応 | 対応（3.25.0 以降） | 対応 |
| 集合操作（`UNION` / `INTERSECT` / `EXCEPT`） | 文の末尾 | 対応 | 対応 | 対応 |
| `UNION ALL` 等の重複保持 | 同上（`All: true`） | 対応 | 対応 | 対応 |

ウィンドウの位置は、select list の直後に置くと構文誤りになるため、`HAVING` の後とする。SQLite の in-memory データベースで CTE・ウィンドウ・集合操作を実行する試験（`TestSQLiteExtendedFeaturesExecute`）で確認している。

集合操作は文の末尾にkeywordを出すだけであり、もう一方の select は呼出し側が続ける。このため、呼出し側が `ORDER BY` や `LIMIT` を第一select側に置いた場合、それが集合結果ではなく第一selectに束縛される。集合結果全体に対する並び順が必要なときは、共通契約ではなく native SQL realization を使う。

## 3. 未対応の構成要素

| 構成要素 | 状態 | 回避策 |
| --- | --- | --- |
| `INSERT ... ON CONFLICT`（upsert） | 未対応。共通表現がない | native SQL realization |
| 配列型と配列演算子（`ANY` / `ALL` / `ARRAY[...]`） | 未対応 | native SQL |
| JSONB 演算子（`->` / `->>` / `@>` / `?`） | 未対応。`StorageJSON` は型映射のみ | native SQL |
| `SELECT DISTINCT ON (...)` | 未対応。汎用等価物がない | native SQL |
| `TABLESAMPLE` | 未対応 | native SQL |
| `IS DISTINCT FROM` / `IS NOT DISTINCT FROM` | 未対応。NULL を比較可能な値として扱う | `IS NULL` / `IS NOT NULL` の組み合わせ |
| `LATERAL` 結合 | 未対応。PostgreSQL 固有 | native SQL |
| 再帰クエリ（`WITH RECURSIVE` の意味表現） | 再帰の構造表現は未対応。CTE 文字列として渡せる | native SQL |
| 全文検索 | 対象外。DB 固有 | provider ネイティブ機能 |
| 空間型・空間演算子 | 対象外。DB 固有 | native SQL |
| ストアドプロシージャ | 対象外 | native SQL |

## 4. DB ごとの差

| 項目 | PostgreSQL | SQLite | MySQL |
| --- | --- | --- | --- |
| プレースホルダ | `$1`, `$2`, ... | `?` | `?` |
| `RETURNING` | 対応 | 3.35.0 以降（古い版では失敗） | 非対応（生成しない） |
| `FOR UPDATE` / `FOR SHARE` | 対応 | 非対応（生成しない） | 非対応（生成しない） |
| 日時型 | `timestamptz` | `TEXT` | `DATETIME(6)` |
| 小数型 | `numeric(18,2)` | `TEXT` | `DECIMAL(18,2)` |
| JSON 型 | `jsonb` | `TEXT` | `JSON` |
| 制約違反の判定 | SQLSTATE（`pgconn.PgError`） | **拡張結果コード**（実測: 主キー重複 1555・UNIQUE 2067・FK 787・NOT NULL 1299・CHECK 275。`*sqlite.Error.Code()` が返す。コードを持たないエラーだけ各違反の固有句で判定する） | メッセージ一致（コード未公開） |

**制約違反の分類を拡張結果コードへ直した（2026-12-12 実測）**: SQLite の4分類器（`IsUniqueViolation`/`IsForeignKeyViolation`/`IsNullViolation`/`IsCheckViolation`）は、コードではなく**メッセージの部分一致**で判定しており、しかも4つとも汎用句 `constraint failed` に一致していた。実測（modernc.org/sqlite 3.46.0）では、FOREIGN KEY 違反・NOT NULL 違反・CHECK 違反も**「一意違反」と判定**され、呼出し側 `internal/standardadapter` がそれを業務の重複結末語（`duplicate`）へ写していた——壊れた参照や欠けた値が「重複キー」として返る、誤った業務結果である。拡張結果コードで判別する形へ変えた（主キー重複 1555・UNIQUE 2067・FK 787・NOT NULL 1299・CHECK 275。重複は主キーと UNIQUE の2コードを同じ答えとして受ける）。コードを持たないエラーだけ、各違反の**固有句**（"unique constraint failed" 等）で判定し、汎用句は認めない。**PostgreSQL（SQLSTATE）と SQLite（拡張コード）が同じ4種の違反を同じ1種だけと判定することを実測で固定**した（`TestCrossDBConstraintClassificationAgrees`）。**外部キー強制は接続ごとの設定**であることも実測した——`PRAGMA foreign_keys` は既定で 0 で、`?_pragma=foreign_keys(1)` を付けない接続では参照違反が起きない（`TestAForeignKeyViolationIsNotTheDuplicateOutcome` が前提として確認する）。
`RETURNING` は adapter が版を判定せずに生成する。SQLite 3.35.0 未満を扱う場合は、呼出し側が版を確認するか native SQL realization を使う。

## 4b. SQLite の Desired 物理実現（`persistence.RealizeDesired`）

`internal/database/providers/sqlite/realization_policy.go` が実装する。PostgreSQL／Oracle と同じ `persistence.PhysicalRealizationPolicy` であり、`tei desired-schema -provider sqlite` が通る。**SQLite は動的型付けであり、宣言型は「型アフィニティ」であって値の制約ではない。** 判断はすべて「その宣言で DB に何を強制できるか」で決めている。

| 正規の保存型 | SQLite の宣言型 | 理由 |
| --- | --- | --- |
| `int64` | `INTEGER` | |
| `varchar` / `text` | `TEXT` | SQLite はどちらも TEXT アフィニティで、長さ制限を強制しない。`VARCHAR(n)` と書くと DB が課さない制限を示唆する |
| `datetime-tz` / `date` | `TEXT` | SQLite に日付型・時刻帯は無い。暦日と瞬間の区別は読取り側が担う |
| `decimal` | `TEXT` | **精度を保つため。** `DECIMAL(12,3)` 宣言は NUMERIC アフィニティで値が REAL へ変換され、`'123456789012345.678'` は `123456789012346.0` に落ちる（3.46.0 で実測）。代価は `ORDER BY` が辞書順になることで、数値順序が要る呼出し側は明示する |
| `boolean` | `INTEGER` | SQLite に真偽型は無い。`BOOLEAN` 宣言は NUMERIC アフィニティで `2` も保存する（3.46.0 実測）。実際に保存される 1/0 を宣言し、Oracle の `NUMBER(1)` と同じ扱いにする |
| `json` | `TEXT` | |

- **真偽の値域は DB が強制しない。** `INTEGER` も `BOOLEAN` も `2` を受け付ける。`CHECK (flag IN (0,1))` を付ければ拒否できるが、**物理モデルに列 CHECK を表す欄が無いため、その CHECK を落としても差分はゼロのまま**になる。強制しているつもりで読者を誤らせないよう、この層は CHECK を出さず、強制しないことを明記する。
- **`varchar(n)` の長さ宣言も拒否する。** SQLite は TEXT に長さ制限を課さず、`VARCHAR(5)` 宣言の列へ 10 文字を入れてもそのまま保存・読み出しできる（3.46.0 実測）。`decimal` の幅と同じ理由で、落として成功させると Workspace が列を有界と誤認する。`CHECK (length(col) <= n)` なら強制できるが、物理モデルに列 CHECK の欄が無いため、その CHECK を落としても差分はゼロのままになる。
- **`decimal(N,S)` の幅宣言は拒否する。** SQLite に正確な小数型が無く、幅を運ぶ宣言型が存在しないため。幅を落として成功させると Workspace が列を制約付きと誤認する。同じ Mapping は PostgreSQL では通る（試験で両方を固定）。
- **索引の既定値は `Method: "sqlite"`。** PostgreSQL の `"btree"` を既定にすると、Desired と観測が同じ索引でも毎回差が出る。SQLite の索引実装は一つで、別の方法を選ぶ構文も無い。
- **`NULLS FIRST/LAST` は宣言できない。** 3.46.0 で `CREATE INDEX ... (x NULLS LAST)` は `unsupported use of NULLS LAST` で失敗する。NULL の位置は並び方向に従う（ASC は NULL が先、DESC は後）。その2通りは既定として畳み、表現できない2通り（ASC NULLS LAST / DESC NULLS FIRST）は残して renderer が拒否する。
- **宣言された名前空間は provider が解決する（`persistence.NamespaceResolutionPolicy`、2026-12-06 追加）。** SQLite のカタログは `main` 固定で、3.46.0 で `CREATE TABLE "public"."t"` は `unknown database "public"` になる（`ATTACH` すれば同名スキーマは作れるが、カタログ読取りが `main` 固定なので attached schema は報告できない）。参照Workspace は `table public.orders` と書く（PostgreSQL 向けの宣言）なので、宣言された名前空間をどう解釈するかを **provider 自身の規則**として決め、SQLite は `main` へ解決する。規則は provider ごとのもので、persistence 層は他 provider の名前を知らない。修飾なしの表名も同じ規則で「provider の既定の名前空間」になる。
- **宣言された名前空間は provider が解決する（`persistence.NamespaceResolutionPolicy`、2026-12-06 追加）。** 上の `DefaultTableName` は修飾なしの名前の話であり、**修飾あり**の名前の話ではない。参照Workspace は `table public.orders` と書く（PostgreSQL 向け）。SQLite のカタログは `main` 固定で、3.46.0 で `CREATE TABLE "public"."t"` は `unknown database "public"` になる（`ATTACH` すれば同名スキーマは作れるが、カタログ読取りが `main` 固定なので attached schema は報告できない）。そのため SQLite は **宣言された名前空間を持つ将自己的规则**で `main` へ解決する。解決は provider ごとにOwn であり、persistence 層が他 provider の名前を知っているわけではない。
  - **名前空間が 2 つ以上なら拒否する。** 1 つの名前空間は SQLite が持てる 1 つの場所へ写すだけで足りるが、2 つは「表を分けて置きたい」という宣言なので、`main` へ潰すのは宣言を失う。どちらの名前空間だったかを名指しで拒否する（`TestSQLiteRefusesTwoNamespacesItCannotHold`）。
  - 修飾なしの表名は「provider の既定の名前空間」を意味するので、名前空間の衝突件数には数えない（宣言された名前空間だけを数える）。
  - PostgreSQL／Oracle はこのフックを実装しないので、宣言された名前空間をそのまま使う（既存挙動は変わらない）。

## 4c. SQLite の移行SQL描画（`migration.Render` → `providers/sqlite.RenderMigrationSQL`）

**SQLite の `ALTER TABLE` が実装するのは `ADD COLUMN`・`RENAME COLUMN`・`RENAME TO`・`DROP COLUMN` だけ**である（3.46.0 で実測）。制約の追加・削除、列の型変更、既存表への主キー追加は構文として存在しない。したがって PostgreSQL の差分を文へ写すことはできず、**できる部分だけを出し、残りは変更種別ごとに名前を付けて拒否する。** 拒否は答えであり、失敗ではない。

| 変更 | SQLite 描画 | 備考 |
| --- | --- | --- |
| `CREATE TABLE` | 列・主キー・UNIQUE・FK を1文に含めて出す | PostgreSQL 実装は `CREATE TABLE x ();` ＋ `ADD COLUMN` だが、SQLite は空の `CREATE TABLE t0 ()` が構文誤りで、`ADD COLUMN ... UNIQUE` も不可 |
| `ADD COLUMN` | 出す | **既定値なしの `NOT NULL` は拒否**する。行のある表では SQLite が失敗し、renderer は行を見られないため |
| `DROP COLUMN` / `DROP TABLE` | 出す | |
| `CREATE INDEX` / `DROP INDEX` | 出す | **索引名はスキーマ修飾、`ON` の表名は非修飾**。3.46.0 で `CREATE INDEX i ON "main"."t"(c)` と `ON other.t(c)` は構文誤り、`CREATE INDEX other.i ON t(c)` は通る |
| `ALTER COLUMN TYPE` / 主キー変更 / UNIQUE・FK の追加削除 / 制約名変更 | **表の再構築**（2026-12-09 実測、`RenderMigrationSQLWithDesired`） | SQLite に増分の構文が無く、唯一の忠実な形は表の再構築。**Desired schema を渡すと再構築シーケンスを出す**: `PRAGMA foreign_keys=OFF` → 旧表を `ALTER TABLE … RENAME TO …_tei_old` で退避 → Desired 定義で新表を作成 → 共通列を `INSERT … SELECT` で写す → 退避した旧表を DROP → 索引を Desired 定義から再作成 → `PRAGMA foreign_key_check` → `PRAGMA foreign_keys=ON`。**再構築は rowid を変える**ので、呼出し側は破壊的な手順として扱う。**新しく追加する列が既定値なしの `NOT NULL` なら拒否**する（写す行がその制約に違反するため）。Desired schema を渡さない呼出し（`migration.Render`）は、増分でできない変更を名指しで拒否する |
| `main` 以外のスキーマ修飾 | **拒否** | 3.46.0 で `CREATE TABLE "public"."t"` は `unknown database "public"`。解決されるのは **Desired を作る段階**（§4b の `NamespaceResolutionPolicy`）で、この描画段へ到達する Desired は既に `main` を持つ。手書きで `public` を持つ快照を渡せば拒否する（安全網）。接続時に `ATTACH` すれば同名スキーマは作れる（実測）が、**カタログ読取りが `main` 固定**（`sqlite_master` と `Schema: "main"` 決め打ち）なので `tei db-introspect` は attached schema を報告できず、Desired と観測が一致しない |

**FK の on-delete ポリシーの観測（2026-12-10 実測）**: `PRAGMA foreign_key_list` は `CASCADE`・`RESTRICT`・`NO ACTION`・`SET NULL`・`SET DEFAULT` を返す。カタログはこれを宣言語彙へ正規化して運ぶ: CASCADE→`cascade`、RESTRICT→`restrict`、NO ACTION→空（宣言はポリシー省略で既定を述べる）、**SET NULL と SET DEFAULT は宣言語彙に書込み経路が無いので生値のまま報告する**（`set null`・`set default`）。観測は DB が述べる形のまま残り、宣言を当てたときポリシー差として浮かぶ。**再構築の手順は Method 2**（一時名で新表を作成 → 行を写す → 旧表を DROP → 新表を実名へ RENAME）で、退避リネームでは**参照側の表の REFERENCES 句が書き換わる**ことを実測した（3.46.0、foreign_keys=OFF でも書き換わる。退避名を指した FK は、その後の収束検査で全 FK が「削除＋追加」として浮かぶ）。Method 2 では参照側の句が実名のまま保たれ、宣言された ON DELETE 句も再構築を生き抜く（`TestSQLiteRebuildKeepsTheDeclaredOnDeleteClause`）。宣言語彙の往復は3値（cascade・restrict・無し）が `TestSQLiteOnDeletePolicyRoundTripsThroughIntrospection` で固定され、ポリシー差は沈黙せず drop-and-add のペアとして浮かぶ（`TestSQLiteOnDeletePolicyDifferenceSurfacesAsRebuild`）。**意味の Relation.OnDelete から物理への運搬は #8124 close 後に未統合** — mapping に直接宣言した on-delete が対象で、意味側から自動では運ばれない（属性契約 §8.1 の境界）。

**この描画は `plan-migration` の経路に接續している（2026-12-06 実測）。** `tei plan-migration -workspace reference/workspace -database sales_core -provider sqlite` は `main` を持つ表の `CREATE TABLE` と `CREATE INDEX` を含む文を返す。`tei provider-capabilities` の `sqlite/migration-rendering` も `supported` になった。型変更・制約追加削除・主キー変更という **変更種別ごとの制限**は、この行ではなく描画側の拒否と §4c の表が担う（PostgreSQL の行も同じ扱い）。

## 4d. SQLite の Contract Query 実行（2026-12-06 実測）

`internal/driver/queryruntime/sqlite.Runner` が `sqlquery.Runner` を実装し、`sqlquery.Executor` 経由で Database Contract Query を実行する。実装は `internal/database/providers/sqlite/query_parameters.go` の束縛に乗る。

**SQL 文は書き換えない。** SQLite 自身が `:name` を解釈するので、この層が決めるのは「どの `:name` が parameter か」と「その値をどの順で渡すか」だけである。書き換えると SQLite の読み方と食い違いうる。

SQLite が代入しない場所（3.46.0 で実測。リテラルはそのまま返り、クエリは実行された）は parameter として扱わない:

| 場所 | 実測 |
| --- | --- |
| 単一引用符文字列 `':v'` | `:v` がそのまま返る |
| 二重引用符識別子 `":v"` / `[…]` / `` `…` `` | 識別子であり parameter ではない |
| `--` 行コメント / `/* */` block コメント | 無視される（block コメントは**入れ子にしない**） |
| blob リテラル `x'…'` | リテラル |

**同一名の再出現は1つの値に束ねる。** `WHERE id = :id OR id = :id` に `id` を1つ渡すと両方が束縛される（実測）。**名前無しの `?` と混在したら拒否する**（位置で値が決まり、呼出し側が宣言した対応と食い違う）。**値の無い `:name` と、SQL が読まない値は名指しで拒否する**（どちらも「どのクエリを呼んでいるか」の食い違いであり、SQLite の文言や黙った破棄に任せない）。

**主張しないこと**: 実業務DBの Contract Query、`?` 形 realization の実行、複数接続下での同時実行。

## 4d. 実DBでの往復検証（2026-12-02 実測）

`internal/database/providers/sqlite/migration_sql_test.go` が、実 SQLite（3.46.0、`modernc.org/sqlite`）に対して次を固定する。期待値は Mapping と SQLite の仕様から手で書き、Desired（オフライン生成）と Actual（実DB読取り）の**別々に得た2つの事実**と突き合わせる。renderer の出力を期待値にしない。

- Mapping → Desired → DDL → 実DB適用 → 再 introspect で差分ゼロ。
- 併せて、適用後の列の宣言型・NULL 可否・主キー・索引のキー列を独立期待と照合する（両側が対称に誤っても通らないようにするため）。
- `decimal` が桁を保つこと、**同じ値を `DECIMAL(18,3)` 宣言の列に入れると REAL へ落ちること**の対比。
- `decimal(12,3)` の拒否と、同じ Mapping が PostgreSQL では通ること。
- 増分変更の拒否（型変更・主キー・制約）と、`ADD COLUMN`／`CREATE INDEX` が実表に適用され読み戻せること。

**主張しないこと**: 本物の業務DBの移行、既存データのある表への破壊的変更、表再構築の実装、SQLite 以外の異種DBとの同値、`plan-migration` の **適用**（文を出すところまで）、複数接続・WAL・同時実行下での適用。

## 4e. D1 — 同一業務要件の SQLite・PostgreSQL 比較（2026-12-07 実測）

`internal/driver/validationread/cross_db_conformance_test.go` が、出荷する参照 Workspace の `find_by_order`（受注明細の読み）を2つの provider で実現し、答えを比較する。計画 [DPC の D1](DATA_PROVIDER_CROSS_DB_CONFORMANCE_2026-11.md) の実装である。

**SQLite 側（実測 PASS）**: 参照 Workspace を写して4か所を変える（instance の provider、SQLite の capability plugin を bundle へ登録、executor binding、SQL realization の provider と名前空間）。mapping・rule・contract・query は1バイトも変わらない。実 SQLite ファイルへ seed し、`sqlitequery.Runner` で読み、Rule の三値を独立 Expected と照合する。

**PostgreSQL 側（opt-in、2026-12-08 に実 PostgreSQL で実測 PASS）**: 参照 Workspace をそのまま使い（変更0行）、`postgresquery.Runner` で同じ行を読む。DSN 未設定では SKIP する。**SKIP を PASS とは読まない。**2026-12-08 に、WSL Docker の実 PostgreSQL 16（使い捨て DB `tei_validation_read_e2e`、DSN `postgres://tei_fixture:…@localhost:55432/…`）で **`TestD1TheSameRequirementAnswersTheSameOnPostgreSQL` が PASS した**。同じ時刻に SQLite 側も PASS し、**同一業務要件が両 provider で同じ Rule 三値を返すことを両側の実測で確かめた**。CI では `tei-postgres-unrun-suites-ci.yml` が DSN を設定して同じ試験を選ぶ（-run 式へ登録済み）。

実測で名指しできた方言差:

| 項目 | SQLite | PostgreSQL | D1 の扱い |
| --- | --- | --- | --- |
| decimal の保持 | TEXT に正確な桁（`2.5`） | numeric(12,3) は宣言 scale で返す（`2.500`） | **値は等しい、表記は違う。** 比較対象は値であって表記ではない |
| 日付 | TEXT（moment 型に読めない） | date → time.Time | 型差。Rule の判定には影響しない |
| 名前空間 | `main` に解決される（§4b） | 宣言どおり `public` | Desired と Actual が同じ綴りになる |
| SQL 文 | realization が SQLite 向け | realization が PostgreSQL 向け | **共通 SQL は存在しない。** 各 provider に1つの realization — 「共通 SQL の存在だけで Equivalent としない」はこの形で実測される |

**CTE と COUNT の拡張（2026-12-08 実測）**: 同一業務要件の一つの読みを「一日以降に出荷された行を CTE で選び、品目ごとに count(*) で数える」業務質問として2つの provider で実現し、答えを比較した（`TestD1ExtensionCountViaCTEAnswersTheSameOnBothProviders`）。COUNT の読みと JOIN fanout の読みは、参照 Workspace の契約ファイルに無い **新しい query 宣言**（`find_by_customer`）として名指しした。既存の `query find_by_id` は input が合わないため再利用しない。**両 provider とも同じ数え上げを返した**（ITEM-A: 1、ITEM-C: 1。`shipped_on` の無い ITEM-B は日付の条件で除かれる）。方言差は parameter の渡し方に現れた: SQLite は `:ordered_on` を TEXT と比較し（SQLite に date 型は無い）、PostgreSQL は `:ordered_on::date` の cast を要した。数え上げの結果は等しい。

**JOIN fanout の拡張（2026-12-08 実測）**: 一人の顧客が持つ複数の受注と、それぞれの受注が持つ複数の明細を、header と明細を結合して一つの読みで答えた（`TestD1ExtensionJoinFanoutAnswersTheSameOnBothProviders`）。**両 provider とも同じ状態ごとの明細数を返した**（submitted: 3、draft: 1）。fanout は header を明細の数だけ繰り返す形なので、読みは繰り返し行を生で返さず、受注ごとに GROUP BY して数える。方言差は名前空間（main/public）と、driver が返す列の型に現れた。数え上げの結果は等しい。測定で得た制約: **SQLite の FK 参照は schema 修飾を受けない**（`references main.customers(...)` は `near "."` で失敗し、`references customers(...)` は通る。3.46.0 で実測）。

**主張しないこと**: 実業務DBでの適用、使い捨て DB 以外（本番・共有環境）での適用。

## 4f. MySQL の物理実現・introspection・DDL 描画（2026-12-10 実測）

`providers/mysql` の第一断片。実測は `tei-mysql-fixture`（Docker、mysql:8.4.11、ポート55433、STRICT_TRANS_TABLES を含むサーバ既定の sql_mode）で行った。

**物理実現（`mysql.RealizationPolicy`）**: 8つの保存の型の対応を実列で確定した。

| 保存の型 | MySQL 宣言型 | 実測の振る舞い |
| --- | --- | --- |
| `int64` | `BIGINT` | information_schema.COLUMNS が bigint と報告 |
| `varchar`（幅つき） | `VARCHAR(n)` | **長さは強制される**: `VARCHAR(5)` への10文字は strict 既定で error 1406 で拒否され、行は保存されない |
| `varchar`（幅なし）/ `text` | `TEXT` | VARCHAR に長さは必須なので、幅のない宣言は TEXT（64KiB）へ落ちる |
| `date` | `DATE` | |
| `datetime-tz` | `DATETIME(6)` | **タイムゾーンは運ばれない**: `2026-03-31T12:34:56.789+09:00` はセッションタイムゾーン経由で変換され `2026-03-31 03:34:56.789000` で戻る（オフセットは消え、マイクロ秒は保たれる） |
| `decimal`（幅つき） | `DECIMAL(p,s)` | 桁の丸めは declared-convention: `DECIMAL(6,2)` への `1.234` は `1.23` に丸まって保存（strict 既定でも error 1264/1265 は桁の丸めでは出ない）。幅そのものは運ばれる |
| `decimal`（幅なし） | `DECIMAL(65,30)` | MySQL の bare `DECIMAL` は `DECIMAL(10,0)` で小数を一切保持しないため、最も広い形で宣言する |
| `json` | `JSON` | **キー順は正規化され重複キーは落ちる**: `{"b":1,"a":2}` は `{"a": 2, "b": 1}` で戻る |
| `boolean` | `TINYINT(1)` | **真偽は強制されない**: 2 を入れると 2 のまま戻る（SQLite ポリシーの INTEGER と同じ扱い） |

**DDL 描画（`mysql.RenderMigrationSQL`）**: CREATE TABLE（列・主キー・UNIQUE KEY を1文に含める）、ADD/DROP COLUMN、DROP TABLE、CREATE INDEX、DROP INDEX（`ALTER TABLE … DROP INDEX`。MySQL に独立した DROP INDEX 文は無い）、FK の追加。**FK は全表の作成後に出す**——MySQL は参照先の無い CREATE TABLE の FOREIGN KEY で error 1824（Failed to open the referenced table）で落ちる（8.4.11 実測）。無名 FK は MySQL が自分で名前を付けるため名指して拒否。型変更（MODIFY COLUMN）・主キーの追加置換・UNIQUE 制約の追加削除・既存表への FK 追加削除・制約名変更は、この断片では名指して拒否する。

**introspection（`information_schema`）**: 表・列（COLUMN_TYPE の宣言形）・主キー・UNIQUE 制約・FK（REFERENTIAL_CONSTRAINTS.DELETE_RULE を正本語彙 no-action/cascade/restrict/set-null/set-default へ正規化）・索引（SHOW INDEX と同じ BTREE 表記）。**MySQL は FK をその裏の索引で実装し、索引名を制約名と同じに付ける**（実測: ALTER ADD CONSTRAINT と同じ名前の索引が STATISTICS に現れる）ため、FK 名と同じ名前の索引は観測から除外する（PRIMARY 索引の除外と対称）。UNIQUE 索引は UNIQUE 制約として観測する（MySQL では両者は同一体）。**接頭辞索引（SUB_PART）と FULLTEXT/SPATIAL は物理モデルに載らないため名指して拒否する**。

**収束の実測**: 生成 DDL を実 MySQL へ適用 → introspect → Desired と差分ゼロで収束（8つの型・主キー・FK CASCADE を含む。`TestMySQLGeneratedDDLAppliesAndConverges`）。FK ポリシーの往復も cascade/restrict/no-action の3値で固定（`TestMySQLForeignKeyOnDeletePolicyRoundTrips`）。

**Contract Query の実行と値の形（2026-12-11 実測）**: `driver/queryruntime/mysql.Runner` が `sqlquery.Runner` を実装し、native SQL を実行する。実測（MySQL 8.4.11、go-sql-driver/mysql v1.9.3）:

- **named parameter は driver が拒否する**: `sql.Named` を渡すと "mysql: driver does not support the use of Named Parameters"。位置の `?` は動く（`SELECT ?+?` に 1・2 を渡すと 3）。そこで `:name` を **出現順に `?` へ書き換え**、値を同じ順で並べる（`mysql.BindNamedParameters`）。同じ名前が2回出る場合は2つの `?` と2つの値になる——SQLite が1つの値を共有するのと対照的である。
- **parameter として扱わない字句**: 単一引用符文字列（`'it''s'` と `'it\'s'` の両方がリテラルを開いたままにする。MySQL は逆斜線エスケープと重複引用符の両方を解釈する）、二重引用符文字列、バックティック識別子、`#` 行コメント、`-- ` 行コメント（8.4.11 実測で `--1` は構文誤りなので、`--` の直後が空白・制御文字・入力末のときだけコメント）、`/* */` ブロックコメント。**ソース中の `?` との混在は名指しで拒否する**。
- **値の形**: 整数以外はすべて `[]uint8` で届く——`DECIMAL(12,3)` は `"2.500"`（**宣言スケールを保つ**。PostgreSQL の numeric(12,3) と同じで、SQLite の TEXT が `"2.5"` になるのと違う）、VARCHAR/TEXT は本文、`DATE` は `"2026-04-01"`、`DATETIME(6)` は `"2026-04-01 12:34:56.789000"`、JSON は正規化後の本文。`BIGINT` と `TINYINT(1)` は `int64`、NULL は `nil`。Runner は `[]uint8` を**テキストとして**意味境界へ渡す（保存語彙に binary 型が無いので、バイト列として保つ列は宣言されたデータベースに存在しない）。

**D1 の第三のエンジン（2026-12-11/12 実測）**: 同じ業務要件（参照 Workspace の `find_by_order`）を MySQL で実現し、実 MySQL の使い捨てDBへ DDL を適用して読んだ答えを、SQLite・PostgreSQL と同じ独立 Expected（Rule 三値）と照合する（`TestD1TheSameRequirementAnswersTheSameOnMySQL`）。**答えは3 provider で一致し、値の綴りは方言差として残る**（quantity は MySQL・PostgreSQL が `"2.500"`、SQLite が `"2.5"`）。

**D1 の拡張も第三のエンジンで実測（2026-12-12）**: 2エンジンだけで固定していた CTE+COUNT（`TestD1ExtensionCountViaCTEAnswersTheSameOnMySQL`、ITEM-A 1・ITEM-C 1）と JOIN fanout（`TestD1ExtensionJoinFanoutAnswersTheSameOnMySQL`、submitted 3・draft 1）を MySQL でも読んだ。MySQL で現れた差:

- **COUNT の型**: `count(*)` は `int64` で届く（PostgreSQL の `int8` と同じ扱い。driver は整数を int64 で返す）。
- **DATE と文字列の比較**: `WHERE shipped_on >= :ordered_on` に `"2026-04-01"` を渡すと、MySQL は DATE と文字列を比較して同じ行を返す（`CAST(... AS DATE)` 形でも同じ）。realization に cast は要らない。
- **ONLY_FULL_GROUP_BY**: 既定の sql_mode にこれが入るので、`SELECT o.order_id, o.status, count(*) ... GROUP BY o.order_id, o.status` のように**集約しない選択列をすべて GROUP BY に名指す**必要がある。同じ文が GROUP BY を欠くと MySQL は答えずに拒否する（PostgreSQL・SQLite は通す）。
- **金額の並び（ORDER の比較）**: `TestD1TheAmountOrderDiffersBetweenProviders` が3エンジンで同じ明細集合を `ORDER BY unit_price` で読む。**集合は同じ、並びは違う**——PostgreSQL `numeric(12,2)` と MySQL `DECIMAL(12,2)` は数値順（10.00, 500.50, 1000.00 → 明細 13, 12, 11）、SQLite の TEXT は辞書順（"10" < "1000" < "500.5" → 明細 13, 11, 12）。**D1 はこの差を平滑化せず、名指しで表明する**（金額の並びが要る呼出し側は SQLite で明示的な数値順を宣言しなければならない）。
**主張しないこと**: 関係クエリ実行・行の書き込み・`tei view` への MySQL store 合成は未実装（capability 表は relation-query-execution を理由つき unsupported と返す）。Contract Query の読みは runner で可能だが、製品の `tei view -environment` 経路はまだ PostgreSQL 固定である。`FOR UPDATE`/`RETURNING` は非対応（§4 の表のとおり）。実業務DBでの適用、使い捨て DB 以外での適用。

## 5. 既知の制限（呼出し側の契約）

- **識別子は呼出し側が検証済みのものを渡す。** 表名・列名・別名はそのまま文字列へ埋め込む。この契約はSQL本文の検証境界ではなく、`Condition.Expression` が生のSQL fragmentを受け取る設計とも一致する。未知の入力から組み立てる経路では、native SQL realization を使う。
- **名前付きパラメータ（`:name`）は未配線。** `SelectOptions.Parameters` 等は将来のnamed bindingのための予約であり、現状の adapter は対応するプレースホルダを生成せず、値も束縛しない。構造化した `Condition` を使う。
- **`UPDATE` の代入順序は map 走査に従う。** 生成SQLの文字列順は実行ごとに変わらない保証はない（束縛値との対応は保たれる）。文字列比較に依存する試験は両順序を受ける。

## 6. 失敗の分類

データベースエラーは `sqlgen.ToDatabaseFailure` が `failure.Failure` へ変換する。ドライバーがコードを公開する場合（PostgreSQL の SQLSTATE、SQLite の**拡張**結果コード＝違反種別まで名指す）はコードを優先し、公開しない場合はメッセージ一致を fallback とする。**違反種別（一意・外部キー・NOT NULL・CHECK）の判別も同じ規律である**: コードがあるときはコードで決め、無いときだけ違反の固有句を使う（2026-12-12 実測、§4 の表と下の段落）。未知のエラーは技術障害として扱い、効果不明のときは `lookup_first` に昇格する（同一 identity で照和してから再送）。
