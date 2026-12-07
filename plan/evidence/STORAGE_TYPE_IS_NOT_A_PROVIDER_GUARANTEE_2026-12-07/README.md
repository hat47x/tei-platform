# 保存の型は Provider が保証する型ではない（実測）

- 日付: 2026-12-07（JST）
- 対象: `main` `199225a4cc`。作業領域は `origin/main` の worktree。
- 目的: 対応表（`internal/typemapping`）の**保存の型**が、実際の DDL で何になるかを Provider ごとに測る。**意味の受理や製品受入ではない。**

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

