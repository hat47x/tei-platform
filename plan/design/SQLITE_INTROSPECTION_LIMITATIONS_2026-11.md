# SQLite introspection の制限と未対応事項

このドキュメントは、TEI の SQLite スキーマ introspection 実装で未対応または
制限がある事項を整理する。既存 Issue へのリンクと、PoC 段階でのsafe defaultsを記載する。

## 1. SQLite の動的型付き列（動的型付き言語的挙動）

SQLite は列の型宣言を「アフィニティ」として扱い、実際の値の型は実行時に決定される。
TEI の `mapPhysicalType()` は宣言された型名を正規化するが、以下は保証しない:

- `INTEGER` 列に格納された TEXT 値
- `TEXT` 列に格納された INTEGER 値
- BLOB 列に格納された任意の型

**safe default**: 宣言型を正規化して `db.integer` / `db.text` / `db.decimal` / `db.blob` に写す。
実行時の値のアフィニティ逸脱は、上位層の Validation で検証する。

## 2. CHECK 制約のパース

SQLite の CHECK 制約は `sqlite_master.sql` から取得できるが、
式の構造は複雑で、依存関係のない孤立した式として扱う。

**safe default**: CHECK 制約は `UniqueConstraint` / `Index` として観測するが、
TEI の標準 Candidate Key / Relation には変換しない。診断 `check-constraint-skipped` をemitする。

## 3. ALTER TABLE の制限

SQLite の `ALTER TABLE` は以下の変更に制限される:

- `RENAME TABLE`
- `ADD COLUMN`（制限付き）
- `DROP COLUMN` (3.35.0+)
- `RENAME COLUMN` (3.25.0+)
- `ADD CONSTRAINT` / `DROP CONSTRAINT` / `ALTER COLUMN TYPE` は不可

**TEIの扱い**: `plan-migration -provider sqlite` は、`ALTER TABLE` と索引の文でできる変更だけをSQLにし、
残りは対象の名前を出して断る。変更ごとの可否は[方言の制限](SQL_DIALECT_LIMITATIONS_2026-11.md)の§4c、
外部キーと一意制約は下の§4.3にある。表を作り直すSQLの部品はあるが、`plan-migration` は使わない。
写像に無い列を残す規則（[往復の設計](DATA_MODEL_PHYSICAL_DB_ROUNDTRIP_2026-12.md)の§5.2）と両立しないためである。
書かれた版をどの入口で適用できるかは、同じ文書の§5.3にある。

## 4. 外部キーと一意制約

### 4.1 実行時の強制

SQLite は FK 制約を `PRAGMA foreign_keys = ON` で初めて強制する。
 introspection 時点では、制約が宣言されているか、実行時に有効かは分からない。

**safe default**: FK を `Relation` として写すが、`referential-integrity-not-enforced` 診断をemitする。

### 4.2 何がどこまで伝わるか（Data）

モデルに書いた外部キー・一意制約の各項目が、SQL、観測、比較でどう扱われるかの表である（#7154）。
「仮決め」は正式な採用ではない。

| 項目 | モデル | SQLiteへ出すSQL | SQLiteからの観測 | 比較 |
| --- | --- | --- | --- | --- |
| 外部キーの列、参照先の列 | 書く | 出す | 読める | 比べる |
| 参照先の表 | 書く | 表名だけ。`REFERENCES` はスキーマを書けない | 実際の表名とスキーマ `main`。`REFERENCES P` と書いてあっても、表が `p` なら `p`。その名前の表がなければ、書かれた綴りのまま | 比べる。大文字と小文字は区別しない（下の注） |
| `ON DELETE` | 書ける | 出す | 読める | 比べる。書いていない場合と `NO ACTION` は同じ |
| `ON UPDATE` | 書けない | 出さない | 読める | 比べず、`NO ACTION` 以外なら知らせる |
| `DEFERRABLE`、`MATCH` | 書けない | 出さない | 読まない | 比べず、知らせもしない |
| 制約の名前 | 書ける | 一意制約だけ出す | 読めない。`fk_<表>_<番号>` などの仮の名前を付け、`nameGenerated` を真にする | 比べない（仮決め。規則の正本は[制約出力の設計](POSTGRES_CONSTRAINT_RENDERING_DESIGN_2026-10.md)の「2番目の仮決め」） |
| 一意索引の `null-treatment not-distinct` | 書ける | 出せないので断る（仮決め） | 一意索引は常に `distinct` | 計画が断る |

制約の名前は `sqlite_master.sql` の文字列には残っている。読むにはSQLの解析が要り、名前が違っても
制約の働きは同じなので、読まない。

注：SQLiteは英字（ASCII）の大文字と小文字だけを区別しない。`P` と `p` は同じ表で、`Ä` と `ä` は別の表である。観測はこの規則に従う。
PostgreSQLの引用符付きの名前では、`"P"` と `p` は別の表になる。比較の処理は両方で共通で、どの文字の大文字と小文字も区別しないため、
こうした違いは差分に出ない。大文字と小文字だけが違う
名前がDBに2つあるときは、どちらを指すか決められないので断る。参照先の列名は、外部キーに書かれた綴りのまま観測する。

### 4.3 操作ごとの結果（Function）

| 操作 | DBとモデルの状態 | 結果 |
| --- | --- | --- |
| `desired-schema -format sql` | モデルに外部キーがある | 外部キー付きの `CREATE TABLE` を出す |
| `plan-migration` | 外部キー・一意制約が同じ | 変更なし |
| 同上 | 同じだが、DBに `ON UPDATE CASCADE` などがある | 変更なし。`not compared foreign-key-on-update …` と知らせる |
| 同上 | `ON UPDATE CASCADE` などがある外部キーを、計画が消す・作り直す | PostgreSQLでは、その動作も消えると知らせる。SQLiteは次の行のとおり断る |
| 同上 | 参照先・列・`ON DELETE` が違う、またはどちらかにしかない | 断る。直すには表の作り直しが要る |
| 同上 | 計画のあとも残る外部キーが参照する一意索引を、モデルから外した | 索引を残し、`kept index …` と知らせる |
| 同上 | 同じ索引を、同じ名前で別の列へ移した、または一意でなくした | 断る。索引名を出す |
| 人が版に `DROP` を書く | どの場合も | TEIは版を書き換えない |

`based-on`（計画の元にした観測の指紋）は観測の全項目から作る。SQLiteの観測項目が増えると値が変わるが、
比べるのはPostgreSQLの適用だけなので、書いてあるSQLiteの版には影響しない。
以前に保存した観測ファイルは、項目が足りないため差分が残る。`db-introspect` で観測し直す。

## 5. 部分インデックスと式インデックス

SQLite は `CREATE INDEX ... WHERE ...` と式インデックスをサポートするが、
`PRAGMA` は条件や式の内容を返さない。

**safe default**: どちらかの索引が1つでもあると、`db-introspect` は索引名を出して終了コード1で止まり、
`-snapshot-out` のファイルに観測の内容を書かない（空のファイルが残ることがある）。読み飛ばして続けると、普通の索引と同じだと誤って扱うおそれがあるためである。

## 6. ビューの依存性追跡

SQLite のビュー定義は `sqlite_master.sql` に格納されるが、
ビューが参照するテーブルや他のビューの依存関係は静的に解析する必要がある。

**safe default**: ビューは `TableMeta.Kind == "view"` として観測し、
物理テーブルと区別して `semantic.Data` に写す。依存関係の深い検証は未実施。

## 7. トランザクション分離と並行性

SQLite のデフォルトは `SERIALIZABLE` だが、WAL モードと `PRAGMA journal_mode`
で挙動が変わる。 introspection は単一接続で行うため、並行 DDL の検出は不可能。

**safe default**: 観測時点のスナップショットを `CapturedAt` で固定する。
並行変更の検出はアプリケーション層で `contentFingerprint` の比較により
 eventual に検出する。

## 8. 権限制限

SQLite はファイルシステムレベルの権限のみをサポートし、
ロールベースのアクセス制御はない。

**safe default**: 権限不足は `os.Open` / `sql.Open` のエラーとして伝播する。
診断 `permission-denied` をemitする。

## 9. 既存ブランチのブロッカー（この実装とは無関係）

- `internal/query/standard` に import cycle が存在する（PoC 範囲外）
- `cmd/tei/cli_operations_artifacts.go` の `ReadBuildIdentity` が未定義

これらは SQLite introspection 機能の検証範囲外である。
別 Issue で個別に修正する。

---

## 参照 Issue

- [#3676](https://github.com/hat47x/tei-platform/issues/3676) SQLite introspection の実装
- [#3681](https://github.com/hat47x/tei-platform/issues/3681) PostgreSQL の row lock・再接続の確認
- [#3807](https://github.com/hat47x/tei-platform/issues/3807) 共通失敗モデルの provider error code 分類
- [#2999](https://github.com/hat47x/tei-platform/issues/2999) Command 段階の再起動境界
