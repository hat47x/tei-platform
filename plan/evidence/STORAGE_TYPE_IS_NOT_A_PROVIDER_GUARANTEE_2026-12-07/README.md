# 保存の型は Provider が保証する型ではない（実測）

- 日付: 2026-12-07（JST）
- 対象: `main` `199225a4cc`。作業領域は `origin/main` の worktree。
- 目的: 対応表（`internal/typemapping`）の**保存の型**が、実際の DDL で何になるかを Provider ごとに測る。**意味の受理や製品受入ではない。**

## 節の索引

各節はこの文書の一番上の見出しです。

- [1. 測ったこと](#1-測ったこと)
- [2. 測定から分かったこと](#2-測定から分かったこと)
- [3. Provider ごとに落ちる先が違うことの帰結（実測）](#3-provider-ごとに落ちる先が違うことの帰結実測)
- [4. この記録が言うこと / 言わないこと](#4-この記録が言うこと--言わないこと)
- [5. 後始末](#5-後始末)
- [6. SQLite の TEXT 日付列と、読み手の拒否（2026-12-07 の追記）](#6-sqlite-の-text-日付列と読み手の拒否2026-12-07-の追記)
- [7. SQLite の `TEXT` 瞬間列では、同じ瞬間が2つの綴りで別の値になる（2026-12-08）](#7-sqlite-の-text-瞬間列では同じ瞬間が2つの綴りで別の値になる2026-12-08)
- [8. SQLite へ TEI が瞬間を書くと、Go の `String()` 形式で入る（2026-12-08）](#8-sqlite-へ-tei-が瞬間を書くとgo-の-string-形式で入る2026-12-08)
- [1. 測ったこと（`:memory:`、`time.Time` を束縛する）](#1-測ったことmemorytimetime-を束縛する)
- [2. TEI の書き込み経路は正規化しない](#2-tei-の書き込み経路は正規化しない)
- [3. 実現ポリシーのコメントが実際より強く書いている](#3-実現ポリシーのコメントが実際より強く書いている)
- [4. この記録が言うこと / 言わないこと](#4-この記録が言うこと--言わないこと-1)
- [5. 後始末](#5-後始末-1)
- [9. この記録が扱う SQLite の経路は、製品に合成されていない（2026-12-08）](#9-この記録が扱う-sqlite-の経路は製品に合成されていない2026-12-08)
- [1. 製品に合成されているもの／いないもの](#1-製品に合成されているものいないもの)
- [2. だから第 1〜8 節は何を言っているのか](#2-だから第-18-節は何を言っているのか)
- [3. この記録が言うこと / 言わないこと（改めて）](#3-この記録が言うこと--言わないこと改めて)
- [10. 4つの Provider それぞれで、製品のどこまでが動くか（2026-12-08）](#10-4つの-provider-それぞれで製品のどこまでが動くか2026-12-08)
- [1. 製品コマンドを実際に走らせて測った](#1-製品コマンドを実際に走らせて測った)
- [2. Oracle は「SQL は出せないが、スナップショットは出せる」](#2-oracle-はsql-は出せないがスナップショットは出せる)
- [3. 4つの Provider × 4つの能力（実測）](#3-4つの-provider--4つの能力実測)
- [4. この記録が言うこと / 言わないこと](#4-この記録が言うこと--言わないこと-2)
- [6. `declared-convention` の組を読み手の側で測った（2026-12-08）](#6-declared-convention-の組を読み手の側で測った2026-12-08)
- [1. 測った組](#1-測った組)
- [2. 測ったこと（読み手の側、`semantic.ParseOperatorCaseValue`）](#2-測ったこと読み手の側semanticparseoperatorcasevalue)
- [3. だから何が言えるか](#3-だから何が言えるか)
- [4. 検査へ変えた](#4-検査へ変えた)
- [5. この記録が言うこと / 言わないこと](#5-この記録が言うこと--言わないこと)
- [6. 後始末](#6-後始末)

## 1. 測ったこと

各 Provider の実現ポリシー（`internal/database/providers/*/realization_policy.go`）の `PhysicalType` が、TEI の8種の保存の型をどの物理型へ落とすかを読んだ。**これはコードを読む測定であり、実DBへ DDL を当てる測定ではない**（その区別は §4 に書く）。

| 保存の型 | PostgreSQL | Oracle | SQLite |
| --- | --- | --- | --- |
| `int64` | `pg_catalog.int8` | `NUMBER(19)` | `INTEGER` |
| `varchar` | `pg_catalog.varchar` | `VARCHAR2(255)` | **`TEXT`** |
| `text` | `pg_catalog.text` | `CLOB` | **`TEXT`** |
| `datetime-tz` | `pg_catalog.timestamptz` | `TIMESTAMP WITH TIME ZONE` | **`TEXT`** |
| `date` | `pg_catalog.date` | `DATE` | **`TEXT`** |
| `decimal` | `pg_catalog.numeric` | `NUMBER` | **`TEXT`** |
| `json` | `pg_catalog.jsonb` | **`CLOB`** | **`TEXT`** |
| `boolean` | `pg_catalog.bool` | **`NUMBER(1)`** | **`INTEGER`** |

## 2. 測定から分かったこと

**保存の型は TEI の語彙であって、Provider が保証する型ではない。**

- **SQLite では 8 種のうち 6 種（`varchar`・`text`・`datetime-tz`・`date`・`decimal`・`json`）がすべて `TEXT` に落ちる。** SQLite に日付型も小数型も無いので、これは正しい実現である。
- **Oracle では `json` が `CLOB`（テキスト）、`boolean` が `NUMBER(1)`（数）に落ちる。** Oracle に JSON 型も boolean 列型も無い。
- **PostgreSQL だけが 8 種すべてに固有の型を持つ。**

**この意味**：対応表の `exact`・`declared-convention` は「**その保存の型の列があったとき**」の話である。SQLite で `std.date` を `date` として宣言しても、できる列は `TEXT` であり、**`date` 型の列は存在しない**。表の `std.date` × `date` の `exact` は、SQLite の `TEXT` 列については何も言っていない。

## 3. Provider ごとに落ちる先が違うことの帰結（実測）

同じ Workspace 宣言が、Provider によって別の物理型になる。**意味が保たれるかは、保存の型だけでなく Provider にも依存する。**

**測ったこと（SQLite、`:memory:`）**

SQLite の実現ポリシーは `decimal` を `TEXT` に落とす（§1 の表）。その列で数として比較できるかを測った:

```sql
CREATE TABLE t (amount TEXT);
INSERT INTO t (amount) VALUES ('10'), ('9');
SELECT '10' < '9';                       -- true   （TEXT の比較）
SELECT CAST('10' AS NUMERIC) < CAST('9' AS NUMERIC); -- false（数の比較）
SELECT amount FROM t ORDER BY amount;    -- 先頭は '10'
SELECT typeof(amount) FROM t;            -- text
```

| 何を | 結果 |
| --- | --- |
| `'10' < '9'`（TEXT の比較） | **真** |
| `10 < 9`（数の比較） | 偽 |
| `ORDER BY` の先頭 | **`10`**（数なら `9`） |
| 保存された値の `typeof` | `text` |

**これは数の比較と順序が壊れることを意味する。** 対応表は `std.decimal` × `decimal` を `declared-convention`（宣言した幅に条件が付く）と書いており、`int64` は「小数を落とす」と `lossy` と書いている。しかし **SQLite の `TEXT` 列では、桁が違う数を数の順に並べられない**。この帰結は表に書かれていない。

**同じ種類の危険が `datetime-tz` にある**（`TEXT` に落ちるので、瞬間の比較が文字列の比較になる）。**これは測っていない。**

**Oracle の `boolean` は `NUMBER(1)`** なので、真偽は 1/0 として保存される。SQLite の `INTEGER` と同じ扱いである。**1/0 以外の値を拒否するかは測っていない**（SQLite のポリシーは「拒否しない」と明記している）。

**これらは対応表の `lossy` とも `declared-convention` とも書かれていない。** 表は保存の型の語彙で書かれており、Provider の実現を含んでいない。**だから表だけを読むと、SQLite でも PostgreSQL と同じ保証が得られるように見える。**

## 4. この記録が言うこと / 言わないこと

**言う**

- 各 Provider の実現ポリシーが、8種の保存の型をどの物理型へ落とすか（上表）。
- SQLite では 6 種が `TEXT` へ、Oracle では `json` → `CLOB`・`boolean` → `NUMBER(1)` へ落ちる。
- PostgreSQL だけが 8 種すべてに固有の型を持つ。

**言わない（未確認）**

- **実DBへ DDL を当てて確かめてはいない。** 上の表は `PhysicalType` の戻り値を読んだもので、実際に `CREATE TABLE` した結果ではない。PostgreSQL については第 7.9 節までの実測があるが、Oracle・SQLite は無い。
- **SQLite の `TEXT` 列で `std.datetime`・`std.date` を読むと規則が何を答えるか**は測っていない。`decimal` の比較と順序は §3 で測った（数として比較できない）。
- Oracle の `NUMBER(1)` を `std.boolean` として読み戻せるかは測っていない。
- 意味の受理、製品受入、Owner の確認。

## 5. 後始末

第 1〜4 節はコードを読む測定のみで、DB は作っていない。**第 6 節は SQLite の `:memory:` と実 SQLite ファイルを作って測った**（どちらも一時ファイル／メモリで、残していない）。作業用 worktree は削除した。

## 6. SQLite の TEXT 日付列と、読み手の拒否（2026-12-07 の追記）

第 1 節の表は「SQLite では `date` が `TEXT` に落ちる」と書いた。**その列で規則が何を答えるかを測った。**

**測ったこと 1（`:memory:`、値の受け付け）**

```sql
CREATE TABLE orders (ordered_on TEXT);
INSERT INTO orders (ordered_on) VALUES ('2026-03-31');
INSERT INTO orders (ordered_on) VALUES ('2026-03-31T23:30:00Z');
```

| 何を | 結果 |
| --- | --- |
| `'2026-03-31'` の保存と `typeof` | `"2026-03-31"` / `text`（書いたとおり） |
| ISO 日付の文字列比較 `'2026-03-31' < '2026-04-01'` | 真（**`YYYY-MM-DD` は辞書順＝時系列順なので、日付の比較は壊れない**） |
| `'2026-03-31T23:30:00Z'`（瞬間）を日付列へ | **受け付ける。拒否しない**（2行とも入る） |

**SQLite は型の所属（affinity）であって制約ではないので、日付列に瞬間を入れても止まらない。** これは実現ポリシーのコメントが「宣言が DB にできること」について書いているとおりである。

**測ったこと 2（読み手の側）**

`semantic.ParseCalendarDate` に、SQLite の TEXT 列が実際に受け付ける値を渡した:

| 値 | 読み手の答え |
| --- | --- |
| `2026-03-31` | 2026-03-31 として読む |
| `2026-03-31T23:30:00Z` | **拒否**「暦日ではない。YYYY-MM-DD で書く」 |
| `2026-03-31 23:30:00` | **拒否**（同上） |
| `2026-3-31`（先頭ゼロ無し） | **拒否** |
| `2026-02-30`（暦に無い日） | **拒否** |
| `2026-03-31 `（末尾空白） | **拒否** |
| `2026-03-31\n`（末尾改行） | **拒否** |

**だから何が言えるか**：SQLite の `TEXT` 日付列は、DB が瞬間を入れても止めないが、**TEI の読み手が読む時点で拒否する**。瞬間が暦日として黙って読まれる道は無い。**この意味で、SQLite の `date` → `TEXT` は「意味を保つ」実現である**（DB の強制は無いが、製品の読み手が型の意味を守る）。

**何を言えないか**：DB の側に強制が無いので、**TEI を通らない書き込み**（別のアプリが直接 SQL を書く）は瞬間を入れられる。その行を読むと拒否される（規則は答えを出せない）。**これは「拒否」であって「意味の保存」ではない。**

**測ったこと 3（既に試験されていた）**

`internal/driver/validationread/sqlite_path_test.go` が、実 SQLite ファイルに `starts_on text`・`ends_on text`（日付）と `allocation text`（小数）を持つ表を作り、製品の SQL 実行器と製品の写像を通して規則を判定している。走らせた:

```
TestWhatSQLiteReturns                          PASS (0.19s)
TestRulesAreDecidedFromRowsOfARealDatabase     PASS (0.54s)
TestAFloatingPointColumnIsRefused              PASS (0.11s)
```

**つまり「SQLite の `TEXT` 列で日付・小数を読むと規則が何を答えるか」は、私が未確認と書いていただけで、既に試験があった。** 第 7.13 節の「未確認」のうち、この項目はこれで閉じる。

## 7. SQLite の `TEXT` 瞬間列では、同じ瞬間が2つの綴りで別の値になる（2026-12-08）

第 6 節で SQLite の `TEXT` **日付**列を測った。残した「瞬間（`datetime-tz`）は測っていない」を測った。**日付より危ない。**

**測ったこと 1（`:memory:`、値の受け付け）**

```sql
CREATE TABLE probe (ordered_at TEXT);
INSERT INTO probe VALUES ('2026-03-31T12:34:56Z');
INSERT INTO probe VALUES ('2026-03-31 12:34:56');
INSERT INTO probe VALUES ('2026-03-31T12:34:56+09:00');
INSERT INTO probe VALUES ('2026-03-31');
```

| 書いた値 | `typeof` | Go の `time.Parse(RFC3339)` |
| --- | --- | --- |
| `2026-03-31T12:34:56Z` | `text` | 成功 |
| `2026-03-31T12:34:56+09:00` | `text` | 成功 |
| `2026-03-31 12:34:56`（空白区切り） | `text` | **失敗** |
| `2026-03-31`（日付だけ） | `text` | **失敗** |

**4つの綴りが同じ1列に共存する。** SQLite は型の所属なので、どれも `text` として入る。

**測ったこと 2（順序が壊れること）**

```sql
SELECT '2026-03-31 12:34:56' < '2026-03-31T12:34:56Z';  -- 真
SELECT '2026-03-31T12:34:56Z' < '2026-03-31T12:34:57Z';  -- 真
```

**最初の2つは同じ瞬間である**（`2026-03-31T12:34:56Z` と `2026-03-31 12:34:56` は同じ時刻を指す）。しかし文字列としては別で、**空白区切りの方が「小さい」と判定される**。つまり **`ORDER BY` も比較も、瞬間の順序にならない**。

**測ったこと 3（TEI の側の扱い）**

`internal/driver/validationread` の読み手:

| 要求 | 答え |
| --- | --- |
| `ReadDate`（暦日として） | **拒否**「暦日として宣言されていない」（`std.datetime` は `kindOther`） |
| `ReadAny`（任意の型として） | **通す。値は保存されたテキストそのもの** |

`internal/driver/validationread/sqlite_text_moment_test.go`（新規）で固定した:
- 瞬間の列は暦日として読まれない（`TestAMomentColumnOnSQLiteIsNotReadAsACalendarDate`）
- `any` で読むと**保存されたテキストがそのまま規則へ渡る**（`TestAMomentReadAsAnyArrivesAsTheStoredText`、4つの綴りすべてで確認）

**これが意味すること**：SQLite の `datetime-tz` は `TEXT` なので、**瞬間を `any`（または `text`）として読む規則は、瞬間ではなく綴りを比べている**。同じ瞬間が2つの綴りで列にあれば、規則はそれを別の値として扱う。**対応表の `std.datetime` × `datetime-tz` の `exact` は PostgreSQL の話であり、SQLite の `TEXT` 列には当てはまらない。**

**日付（第 6 節）との違い**：日付は `YYYY-MM-DD` の1つの綴りしかなく、辞書順＝時系列順なので比較が壊れなかった。**瞬間は綴りが複数あり、辞書順が時系列順にならない。** だから日付より危ない。

**未確認**：SQLite へ TEI 自身が書き込む経路が綴りを正規化するかは測っていない。`RealizationPolicy` は `datetime-tz`→`TEXT` としか決めておらず、書き込み側の綴りを固定する記述は見つからなかった。**TEI を通した書き込みだけなら綴りが揃う可能性はあるが、確認していない。**

## 8. SQLite へ TEI が瞬間を書くと、Go の `String()` 形式で入る（2026-12-08）

第 7 節で「SQLite へ TEI 自身が書き込む経路が綴りを正規化するかは未確認」と書いた。**測ったら、正規化しない。しかも最も読みにくい形で入る。**

## 1. 測ったこと（`:memory:`、`time.Time` を束縛する）

```go
CREATE TABLE probe (ordered_at TEXT);
// 同じ瞬間を、4つの形で束縛する
db.Exec(`INSERT INTO probe (ordered_at) VALUES (?)`, instant)                       // time.Time (UTC)
db.Exec(`INSERT INTO probe (ordered_at) VALUES (?)`, instant.In(JST))               // time.Time (+09:00)
db.Exec(`INSERT INTO probe (ordered_at) VALUES (?)`, instant.Format(time.RFC3339)) // 文字列
db.Exec(`INSERT INTO probe (ordered_at) VALUES (?)`, "2026-03-31 12:34:56")         // 文字列
db.Exec(`INSERT INTO probe (ordered_at) VALUES (?)`, "2026-03-31T12:34:56+09:00")   // 文字列
```

| 束縛した値 | 列に入った値 | `typeof` |
| --- | --- | --- |
| `time.Time`（UTC） | **`2026-03-31 12:34:56 +0000 UTC`** | `text` |
| `time.Time`（+09:00） | **`2026-03-31 21:34:56 +0900 JST`** | `text` |
| `string`（RFC3339） | `2026-03-31T12:34:56Z` | `text` |
| `string`（空白区切り） | `2026-03-31 12:34:56` | `text` |
| `string`（オフセット付き） | `2026-03-31T12:34:56+09:00` | `text` |

**2つが重大である。**

1. **`time.Time` を束縛すると、Go の `String()` 形式（`2026-03-31 12:34:56 +0000 UTC`）が入る。** これは RFC3339 でも ISO 8601 でもない。**`time.Parse(time.RFC3339, ...)` では読めない。**
2. **同じ瞬間が UTC と +09:00 で別の文字列になる**（`12:34:56 +0000 UTC` と `21:34:56 +0900 JST`）。**タイムゾーンの名前も文字列に入る。**

**5つの綴りが同じ1列に共存する。** しかも `ORDER BY` は文字列順なので、`2026-03-31 12:34:56 +0000 UTC` は `2026-03-31T12:34:56Z` より前にも後にもなる（`' '` < `'T'` なので前）。

## 2. TEI の書き込み経路は正規化しない

`internal/standardadapter` の `create`・`update` は、呼び手が渡した `values[attribute]` を**そのまま** SQL のパラメータへ渡す（`adapter.go` の 349・443 行）。**`time.Time` を `string` へ直す処理は無い。** `semantic` パッケージにも瞬間の正準綴りを返す関数は無い（`IsMomentType` はあるが、綴りを決める関数は無い）。

**だから、呼び手が `time.Time` を渡すと、上表の第1・第2行が列に入る。**

## 3. 実現ポリシーのコメントが実際より強く書いている

`internal/database/providers/sqlite/realization_policy.go` の 32 行目はこう書いている:

> `datetime-tz and date map to TEXT.` SQLite stores no timezone and no date type; **the reader converts the stored text** (see the PostgreSQL runner's calendar-day handling for the same day/moment distinction).

**「読み手が保存されたテキストを変換する」と書いてあるが、瞬間を変換する読み手は無い。** 暦日の読み手（`semantic.ParseCalendarDate`）はあるが、瞬間の読み手は `kindOther` として素通りする（第 7 節で実測）。**コメントが実装より強い。**

## 4. この記録が言うこと / 言わないこと

**言う**
- `time.Time` を SQLite の `TEXT` 列へ束縛すると、Go の `String()` 形式が入る（実測）。
- 同じ瞬間がゾーンによって別の文字列になる（実測）。
- TEI の書き込み経路（`standardadapter`）は値をそのまま渡し、正規化しない（コードを読んで確認）。
- SQLite の実現ポリシーのコメントは「読み手が変換する」と書いているが、瞬間を変換する読み手は無い（コードを読んで確認）。

**言わない（未確認）**
- **TEI の製品経路が実際に `time.Time` を渡すか**は確かめていない。`values` は `map[string]any` なので、呼び手が文字列を渡すこともある。**製品のどの経路がどの型を渡すかは追えていない。**
- **`standardadapter` を通した実書き込みを実DBで行ってはいない。** 上の表は `time.Time` を直接束縛した測定であり、`standardadapter` を通した測定ではない。
- Oracle・MySQL での同じ測定はしていない。

## 5. 後始末

DB は `:memory:` のみ。残していない。作業用 worktree は削除した。

## 9. この記録が扱う SQLite の経路は、製品に合成されていない（2026-12-08）

第 1〜8 節は SQLite の実現ポリシーと、その列に何が入るかを測った。**測った対象が製品のどの経路に当たるのかを確かめたら、範囲を書き足す必要があった。**

## 1. 製品に合成されているもの／いないもの

非テストのコードで、SQLite の方言・実行器・標準アダプタがどこで組み合わされているかを探した。

| 何 | 製品での状態 | 根拠 |
| --- | --- | --- |
| SQLite の **DDL 生成**（`tei desired-schema -provider sqlite`） | **合成されている** | 実行して DDL が出た（`INTEGER`・`TEXT` の宣言） |
| SQLite の **行の読み取り**（Contract Query 実行器） | **合成されていない** | `sqlitequery.Runner` を使う非テストのコードが 0 件。使っているのは `contract_query_test.go`・`cross_db_conformance_test.go`・`sqlite_path_test.go` の3つだけ |
| SQLite への **行の書き込み**（標準アダプタ） | **合成されていない** | `standardadapter.New` に SQLite の方言を渡す非テストのコードが 0 件。製品の合成は `cmd/tei-studio/write_composition.go` の1箇所で、**Postgres の方言**を渡している |
| SQLite の **方言の登録** | 合成されている | `internal/plugin/database/registry.go` が `ProviderSQLite` を登録する。**登録されているのは PostgreSQL と SQLite の2つだけ**（Oracle は実現ポリシーを持つが、この registry には居ない。試験で実測） |

**`tei view` の実DB読み取りも確かめた**：`-postgres-store` と `-reference-store` はあるが、**SQLite の store は無い**（`-lifecycle-state` の SQLite ファイルはコマンドのライフサイクル記録であり、規則の読み取りではない）。

## 2. だから第 1〜8 節は何を言っているのか

**第 1〜8 節は「SQLite という Provider の性格」を測ったものであり、「いま製品で起きている危険」ではない。**

- 第 1〜5 節（列の型、`money`・`char`・`citext`、`TEXT` の比較と順序）は、**SQLite の DDL を作ったときに何ができるか**を述べている。DDL 生成は製品経路なので、この部分は読者に直接効く。
- 第 6・7 節（`TEXT` の日付列・瞬間列を規則が読むと何を答えるか）と第 8 節（書き込み時の綴り）は、**行の読み書きが合成されたときに何が起きるか**を述べている。**いまは合成されていないので、製品では起きていない。**

**これは記録の弱体化ではなく、範囲の明確化である。** 「SQLite では瞬間の綴りが揃わない」は真だが、**その経路を製品がまだ持っていない**という事実を書かないと、読者は「いま使うと危ない」と読む。

## 3. この記録が言うこと / 言わないこと（改めて）

**言う**
- SQLite の実現ポリシーが8種の保存の型をどう落とすか（第 1 節、実測）
- その列に何が入り得るか（第 3・6・7・8 節、`:memory:` で実測）
- SQLite の **DDL 生成は製品経路**である（実行して確認）
- SQLite の **行の読み書きは製品に合成されていない**（非テストの利用箇所を探して確認）

**言わない（未確認）**
- **SQLite の行の読み書きが将来合成されたとき**に、この記録の測定がそのまま当てはまるかは、合成のされ方（呼び手が `time.Time` を渡すか、文字列を渡すか）に依存する。**合成されてから測る必要がある。**
- Oracle・MySQL の行の読み書きも、製品に合成されているかは確かめていない（Postgres だけを確かめた）。

## 10. 4つの Provider それぞれで、製品のどこまでが動くか（2026-12-08）

第 9 節で SQLite の範囲を確かめた。**残る Oracle・MySQL も確かめた。**

## 1. 製品コマンドを実際に走らせて測った

```powershell
tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql   # → DDL が出る
tei desired-schema -workspace reference/workspace -database sales_core -provider sqlite   -format sql   # → DDL が出る
tei desired-schema -workspace reference/workspace -database sales_core -provider oracle   -format sql   # → 拒否
tei desired-schema -workspace reference/workspace -database sales_core -provider mysql    -format sql   # → 拒否
```

| Provider | `-format sql` | 拒否の言葉 |
| --- | --- | --- |
| PostgreSQL | **DDL が出る** | — |
| SQLite | **DDL が出る** | — |
| Oracle | **拒否** | `migration SQL rendering is not implemented for provider "oracle"` |
| MySQL | **拒否** | `physical realization policy is not implemented for provider "mysql"` |

**Oracle と MySQL は、DDL の SQL を出せない。**

## 2. Oracle は「SQL は出せないが、スナップショットは出せる」

`-format json` を試したら**出た**。しかも物理型が解決されている:

```powershell
tei desired-schema … -provider oracle -format json
```

```
order_line_id -> NUMBER(19)
item_code     -> VARCHAR2(255)
quantity      -> NUMBER
shipped_on    -> DATE
ordered_at    -> TIMESTAMP WITH TIME ZONE
```

**これは第 1 節の Policy 読み取り（`int64`→`NUMBER(19)`・`varchar`→`VARCHAR2(255)`・`date`→`DATE`・`datetime-tz`→`TIMESTAMP WITH TIME ZONE`・`decimal`→`NUMBER`）と完全に一致する。** 対応表の Oracle の列は、**製品経路で確認できる**（SQL にはならないが、型の解決は動く）。

MySQL は `-format json` も同じ拒否で、**物理型の解決そのものが無い**（`sqlgen/mysql` は方言だけで、実現ポリシーは無い）。

## 3. 4つの Provider × 4つの能力（実測）

| Provider | DDL の SQL | スキーマのスナップショット（物理型） | 行の読み取り | 行の書き込み |
| --- | --- | --- | --- | --- |
| PostgreSQL | **動く** | **動く** | **製品経路**（`tei view -environment`） | **製品経路**（Studio の合成） |
| SQLite | **動く** | **動く** | 試験のみ（第 9 節） | 試験のみ（第 9 節） |
| Oracle | **拒否** | **動く** | 参照ツールのみ（`tools/reference-oracle-local-fixture`） | 試験のみ |
| MySQL | **動く**（2026-12-10 更新） | **動く**（2026-12-10 更新） | 無い | 無い |

**対応表は Provider ごとに列を持つが、4つの能力すべてが揃うのは PostgreSQL だけである。** SQLite は DDL とスナップショットまで、Oracle はスナップショットまで。**MySQL の行は 2026-12-10 に更新された**: `mysql.RealizationPolicy` と `mysql.RenderMigrationSQL` と information_schema 経由の introspection が実装され、生成 DDL を実 MySQL 8.4.11 へ適用して introspect する往復が差分ゼロで収束することを実測した（`internal/database/providers/mysql`、方言の制限文書 §4f）。**行の読み取りと書き込みは依然として無い**（capability 表が理由つきで unsupported と返す）。測定時点（2026-12-07）の MySQL の拒否の記録はこの節の上にある表のとおり。

**Oracle の行の読み取り**：`internal/driver/queryruntime/oracle` は製品コードからは使われていない（非テストの利用は `tools/reference-oracle-local-fixture/observe.go` の1件だけであり、`tools/` は参照ツールである）。

## 4. この記録が言うこと / 言わないこと

**言う**
- 上の 4×4 の表（製品コマンドを走らせて測った）
- Oracle の物理型が製品経路（`-format json`）で解決できること、その値が方策の読み取りと一致すること
- MySQL は実現ポリシーを持たないこと

**言わない（未確認）**
- **Oracle の実データベースに対する往復**はしていない（Oracle の実インスタンスを用意していない）。
- **Oracle の行の読み書きが将来製品に合成されたとき**の挙動は測っていない。
- MySQL を Provider として使う経路（方言だけを持つ状態）が将来どこまで広がるかは分からない。

## 6. `declared-convention` の組を読み手の側で測った（2026-12-08）

第 7.15 節は「96組のうち実PostgreSQLの実列で測ったのは13組、残る83組は分類の理由・Provider ポリシーの読み取り・**規則の側の測定**で支えられている」と書いた。**その3つ目の「規則の側の測定」が、どの組について実際にあるのかを書いていなかった。** ここで1組を測って足した。

## 1. 測った組

**`std.decimal` × `varchar`** と **`std.decimal` × `text`**（2組。表の `declared-convention` 24組のうち）。

表のその組の備考はこう書いている:

> a decimal is kept only as its exact spelling; the reader refuses a binary float and an exponent

`varchar`・`text` の列は小数をテキストとして保存するので、**読み手が受け取るのはそのテキスト**である。だから「読み手が何を受け付けるか」が、この組の意味を保つ条件そのものになる。

## 2. 測ったこと（読み手の側、`semantic.ParseOperatorCaseValue`）

| 書かれた値 | 読み手の答え |
| --- | --- |
| `1234.5678` | 正確に読む |
| `-12.5` | 正確に読む |
| `0.000` | 正確に読む（0） |
| `10` | 正確に読む |
| `1e5` | **拒否**「小数ではない。数字と任意の符号・小数部で書く」 |
| `1.5E3` | **拒否** |
| `0.1e-2` | **拒否**（符号付き指数） |
| ` 12.5`（先頭空白） | **拒否** |
| `12.5 `（末尾空白） | **拒否** |
| `+12.5`（明示のプラス） | **拒否** |
| `1,234.5`（桁区切り） | **拒否** |
| `0x10`（16進） | **拒否** |
| `NaN` / `Infinity` | **拒否** |
| `""`（空） | **拒否** |
| `1.2.3`（点2つ） | **拒否** |
| `--1`（符号2つ） | **拒否** |

**備考は正確である。** 指数は展開されず、**拒否される**。空白・プラス・桁区切り・16進・非数もすべて拒否される。**「正確な綴りだけを受け付ける」は、綴りのゆれを黙って直さないという意味で成り立っている。**

**さらに、`float64` として届いた値も拒否される**（`a binary floating point value (…) is not an exact decimal`）。列がテキストでなく二進浮動小数で届いた場合も、小数として読まれない。

## 3. だから何が言えるか

**`std.decimal` × `varchar`・`× text` の `declared-convention` は、読み手の側で実測された。** 条件（正確な綴りであること）が現実にどう働くか——**満たさない値は変換されずに拒否される**——を確かめた。

**これは実列での測定ではない。** 列が値をテキストで保つことは型の性質であり、ここで測ったのは読み手の側だけである。**第 7.15 節の「実列で測った13組」には数えない。**

## 4. 検査へ変えた

`internal/driver/validationread/decimal_text_spelling_test.go`（新規）が、上の17の値それぞれについて受け付け／拒否を固定する。**期待は備考から書いた**（実行結果から読んでいない）。

**検査が本当に効くことを確かめた**：`1e5` の期待を「受け付ける」に反転すると `"1e5" is the exact spelling but was refused: … "1e5" is not a decimal number; write digits with an optional minus sign and fraction, for example -0.01` で落ち、戻すと通る。

## 5. この記録が言うこと / 言わないこと

**言う**
- `std.decimal` × `varchar`・`× text` の読み手は、正確な綴りだけを受け付け、指数・空白・プラス・桁区切り・16進・非数・空を拒否する（実測）。
- 二進浮動小数として届いた値も拒否する（実測）。

**言わない（未確認）**
- **この2組を実列で測ってはいない**（`varchar` 列がテキストを保つのは型の性質であり、規則の側だけを測った）。
- **`declared-convention` の残り22組は、読み手の側でも測っていない。**
- `std.date` × `varchar`・`× text` の「YYYY-MM-DD だけを読む」は、暦日の読み手として別に試験済み（第 7.9 節・`sqlite_text_day_refusal_test.go`）だが、**組として数え直していない**。

## 6. 後始末

DB は使っていない（読み手の側の測定のみ）。作業用 worktree は削除した。
