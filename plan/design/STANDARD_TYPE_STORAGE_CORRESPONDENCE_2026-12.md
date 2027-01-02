# 標準データ型と保存の型の対応：意味の保存と、保存の型の自動提案（2026-12-02）

- **状態**：**実PostgreSQLで往復を観測済み**。対応表（`internal/typemapping`）と、対応と提案を返す読み取り専用コマンド（`tei type-storage`）を実装し、`internal/validation` の判定と全組み合わせで突き合わせた。**さらに実PostgreSQL 17.12 で、12種の物理型の列を持つ実表の読み取りと、TEI の生成 DDL の適用→読み戻しの往復を観測した**（[記録](../evidence/STANDARD_TYPE_STORAGE_REALDB_ROUNDTRIP_2026-12-05/README.md)）。**規則（`tei view`）が実DBの列から判定を出すことは 2026-12-07 に実測で確認した**（第 7.12 節）。**未確認なのは、この対応表が選んだ保存の型で作った実列に対する規則の判定、Oracle・SQLite での往復、意味の受理である**。提案は適用されておらず、適用されたかの確認もしていない。
- **対象**：`std.binary`・`std.boolean`・`std.code`・`std.date`・`std.datetime`・`std.decimal`・`std.identifier`・`std.integer`・`std.json`・`std.money`・`std.text`・`std.time`（`internal/stdlib/semantic.go`）と、保存の型 `int64`・`varchar`・`text`・`datetime-tz`・`date`・`decimal`・`json`・`boolean`（`internal/database/persistence/model.go`）。
- **責務**：本資料は**説明と提案**の設計を扱う。意味の受理、物理表の変更、Provider の能力、実 DB での確認は既存の Owner（[#4359](https://github.com/hat47x/tei-platform/issues/4359) の道⑤、[#1127](https://github.com/hat47x/tei-platform/issues/1127)、[#2497](https://github.com/hat47x/tei-platform/issues/2497)）に留める。第二の Validator・第二の物理投影・第二の型 Registry は作らない。

## 1. 二つの問いを分ける

保存の型と意味の型の対応を語るとき、次の二つを同じ語で扱うと必ず過大主張になる。

| 問い | 答えを出すもの | 「答えない」の意味 |
| --- | --- | --- |
| `tei validate` はこの組を受け入れるか | `internal/validation` の三つの検査（`PERSISTENCE_CALENDAR_DATE_STORED_AS_MOMENT`・`PERSISTENCE_MOMENT_STORED_AS_DATE`・`PERSISTENCE_CALENDAR_DATE_STORED_AS_NUMBER`） | **黙っていることは許可でも、意味が残ることの証拠でもない**。検査が無いだけである |
| この保存の型は宣言された意味を運ぶか | `internal/typemapping` の対応表 | **意味の分類は判定の代わりではない**。表が `lossy` と言っても `validate` が警告しない組がある |

表の各行はこの二つを別の列（`validation` と `meaning`）で答える。**両者が一致しない組が表の存在理由**であり、隠さない。

## 2. 意味の分類（閉じた語彙）

| 語 | 意味 | 例 |
| --- | --- | --- |
| `exact` | 値と意味の両方を運び、読み手が宣言の約束なしに取り戻せる。備考を持たない | `std.date` と `date`、`std.decimal` と `decimal`、`std.code` と `varchar` |
| `declared-convention` | 宣言が綴りか限界を述べたときにだけ値が残る。その条件を備考に書く | `std.date` と `text`（`YYYY-MM-DD` のみ）、`std.boolean` と `text`（`true`/`false` のみ）、`std.money` と `decimal`（金額は正確、通貨単位は列に無い） |
| `lossy` | 値を置けるが、宣言された意味は運べない。読み戻しで宣言の内容を復元できない | `std.datetime` の多く、`std.datetime` と `date`（時刻も時差も失う）、`std.decimal` と `int64` |
| `unrepresented` | 閉じた保存の型の語彙に、意味を運ぶ型が無い | `std.binary`（バイナリ型が無い）、`std.time`（時刻型が無い） |

`unknown` は**作らない**。全 12 × 8 の組に答えがある（`TestTheRefusedPairsAreTheOnesValidationRefuses`）。答えられない組を `unknown` で埋めると、「答えていない」と「知らない」と「安全」が一つの語に混ざる。

## 3. 突き合わせ：表は Validator の写しではない

`internal/typemapping/correspondence_test.go` は、実際の標準型の前置き（`stdlib.SemanticNamespace()`）と自称の権威の実装（`internal/semantic`）を使い、**全組について `validation.Validate` を呼んで**次を確かめる。

1. 表が `refused` と述べた組は、`validation` がその `refusalCode` をちょうど一度出す。
2. 表が `silent` と述べた組は、`validation` が `PERSISTENCE_*` を出さない。
3. 固定の組み合わせに無関係な診断が混ざっていない（誤った固定を検出する）。
4. `exact` の組は備考を持たず、それ以外は理由を述べる。
5. 別名をたどって標準型に解決できる（`std.money` の別名 → `std.money`）。**別名前空間のプリミティブ（`probe.own`）は標準型として読まない**。

**この突き合わせは検証の代わりではない。** 表は「読み手が三つの分岐を逆算しなくてよい一つの文」であり、判定の正本は `internal/validation` のままである。Validator が変われば表の試験が落ちるので、静かに食い違うことはない。

表と Validator が食い違う組を**わざと**使わないのが現状の設計で、`identifier`/`code` の `int64` は最初 `lossy` と書いた。数値の形をした識別子は値を正確に保つので、実際には**宣言された約束（int64 の範囲と十進整数の形）**を伴う `declared-convention` である。参照 Workspace が識別子を `int64` で保存しており、表の側を実装に合わせて直した（第 7 節）。

## 4. 自動提案の語彙と停止

`Preferred(std)` は標準型ごとに一つの保存の型を返す。**意味を運ばない型には提案を返さない**（`std.binary`、`std.time`）。当て推量を提案にすると、読み手が注意ではなく助言として受け取る。

| 標準型 | 提案 | 宣言の必要条件 |
| --- | --- | --- |
| `std.date` | `date` | 無し（日型がある DB） |
| `std.datetime` | `datetime-tz` | 無し |
| `std.integer` | `int64` | 無し |
| `std.decimal` | `decimal` | 精度と位取り（`decimal(12,3)`）。確かめないと広げない |
| `std.money` | `decimal` | **通貨単位を別に宣言する**。列は単価を運ばない |
| `std.text` | `text` | 無し |
| `std.identifier` / `std.code` | `varchar` | Provider の長さ上限（Oracle は `VARCHAR2(255)`） |
| `std.json` | `json` | 無し |
| `std.boolean` | `boolean` | 無し（boolean 列がある DB） |
| `std.binary` / `std.time` | **提案しない** | 意味を運ぶ保存の型が無い |

`std.boolean` の `text` は `declared-convention` である（`true`/`false` の綴りに限る）。native の `boolean` 列は `exact` であり、規則が綴りを経ずに真偽を判定できる。

`std.integer` の `decimal` は `exact` ではない。整数を正確に保つが、**列は `1.5` も受け付ける**。宣言した意味（整数）を列が拒まないので、`declared-convention` と書く。この区別を `lossy` と混ぜない。

## 5. コマンド：`tei type-storage`

読み取り専用。World も DB も Source も変えない。応答の `schemaVersion` は `tei.cli.type-storage/v0`。

```text
tei type-storage                       # 全対応表（12 × 8 = 96 行）と危険
tei type-storage -std-type std.date    # 一つの標準型だけ
tei type-storage -workspace <dir>      # 全属性へ提案し、宣言済みの保存と比べる
tei type-storage -workspace <dir> -out report.json
```

Workspace 形式の応答は属性ごとに次を持つ。

- `stdType`：`TypeRef` を別名でたどった標準型。解決できなければ空で、`reason` に理由が出る。
- `proposedStorage`／`proposed`：提案。提案できなければ `reason`。
- `stored`：唯一の Mapping が宣言している列と保存の型、その組の `meaning`／`validation`／`note`。
- `storedButNotProposed`：宣言と提案が違う属性。**判定ではなく問い**である。`meaning` と `note` で、その違いは約束か損失かを述べる。
- `findings`：`validation.Validate` の診断。**提案と拒否を一つの応答で読める**ようにするためであり、判定を二度しない。

提案の効かなさも応答に書く（`authorityLimits`）。「読み取り専用」「提案は DB 所有者への答え」「宣言済みの保存は作者が書いたもので、作られた証拠ではない」「`storedButNotProposed` は問いであって判定ではない」。

`tei commands` には出さない。読み取り専用の Discovery 目録は別の契約（`tei.cli.discovery/v0`）で、`tei rule-constraint-plan`・`tei provider-capabilities` と同じ扱いにする。代わりに `-h` がフラグと意味を述べる（`TestUnadvertisedCommandHelpDoesNotPointAtTheCatalogue` が守る）。

## 6. 意味の保存のために表が明示する危険

1. **`std.money` は通貨単位を運ぶ保存の型を持たない。** `decimal` は金額を正確に保つが、`1000 JPY` と `1000 USD` を区別できない。単位は宣言か別の列に要る。
2. **`std.datetime` の保存の型はあるが、規則の評価器は瞬間の入力種別を持たない。** `semantic` の入力種別（`OperatorInput`）は number・date・text・truth・any・presence だけで、規則は `datetime` の列から判定できない。表の `exact` は**保存と読み戻し**の話であり、規則で使える話ではない。
3. **`std.boolean` は `boolean` を持ち、`std.time`・`std.binary` は専用の型を持たない。** time は text に綴ることしかできず、binary はこの語彙に置けない。
4. **`varchar` は Provider の長さに縛られる。** 長い text は拒否され、切り詰められない（Oracle の `VARCHAR2(255)`）。text→varchar は限界付きの約束である。

## 7. 実測

`tei type-storage -workspace reference/workspace -out <file>` の結果（2026-12-02、Windows、`go build ./cmd/tei`）。参照 Workspace の属性 22 件すべてに答え、4 件が「宣言と提案が違う」として出た。

| 属性 | 標準型 | 宣言 | 提案 | 表の意味 |
| --- | --- | --- | --- | --- |
| `sales.order.customer_id` | `std.identifier`（別名） | `int64` | `varchar` | `declared-convention`：十進整数の形に限る |
| `sales.order.order_id` | `std.identifier`（別名） | `int64` | `varchar` | 同上 |
| `sales.order_line.order_line_id` | `std.identifier`（別名） | `int64` | `varchar` | 同上 |
| `sales.order.external_id` | `std.text` | `varchar` | `text` | `declared-convention`：Provider の長さまで |

提案と一致した組の代表は `sales.order_line.quantity`（`std.decimal` を `decimal`、`exact`）である。

**これは判定ではない。** 参照 Workspace の識別子は数値の形をしており、`int64` で意味が失われていない。`storedButNotProposed` は「表の意味論では約束が要る」という問いであり、書き換えを求めていない。**実 DB で列を作って往復した確認はしていない。**

### 7.1 表が先に見つけた、Validator 側の欠け

この表を main へ合わせ直したとき（main `c5e5a564` が native の `boolean` を足した後）、**日付を `boolean` で保存する組**で表と Validator が食い違った。表は `PERSISTENCE_CALENDAR_DATE_STORED_AS_NUMBER` で拒否されると述べ、Validator は黙っていた。同じ規則（日付は数でも真偽でもない）の適用漏れであり、Validator の側を直した。**表は Validator の写しではないが、全組の突き合わせは Validator の穴を見つける。** これは表を置いた理由の一つである。

### 7.2 逆向き：物理型から意味型へ（同じ表が両方向を答える）

同じ表が逆方向も答える。物理型（`pg_catalog.varchar` など）→ 保存の型 → 意味型 の順に引き、三つを一列ずつ返す。

| 列 | 何を答えるか | 例 |
| --- | --- | --- |
| `stdType` | その列が表す意味 | `bytea` → `std.binary` |
| `storage` | その列が実現する保存の型。無いこともある | `bytea` は空 |
| `readBack` | このプログラムの読み手が値を取り戻せるか（`exact`・`conversion`・`unsupported`） | `date` 列は `conversion`（実行器が YYYY-MM-DD にする） |

### 逆向きが受け入れる非単射

順方向は単射でない。`varchar` は `std.code` と `std.identifier` と `std.text` の提案であり、`decimal` は `std.decimal` と `std.money` の提案である。**列はどれを保持しているかを言わない。** 逆向きはその保存の型が運ぶ最も一般的な意味（`varchar` → `std.text`、`decimal` → `std.decimal`）を答え、狭い意味が要る読み手は宣言する。

往復の法則は全単射ではなく引き戻しとして試験で固定する（`TestTheProjectionIsARetraction`）。

1. 提案の保存の型は、その意味を `lossy`・`unrepresented` で運ばない。
2. 引き戻した意味は、その保存の型が実際に運ぶ意味である。
3. 引き戻した意味の提案をもう一度引き戻すと同じ意味へ戻る（不動点）。振動も漂流もしない。

### 逆向きが見つけた過大主張：浮動小数

この逆向きを書く前、`schematosemantic` は `real`・`float4`・`float8`・`double precision` を **`std.decimal`** と答えていた。数の読み手は二進浮動小数を拒否する（`a binary floating point value is not an exact decimal`）。射影は規則が読めない属性を作っていた。逆向きの表からその四つを外し、射影は `db.unknown`（見えたが記述できない）と答える。`numeric`・`decimal`・`money` は `std.decimal` のままである。

### 逆向きが見つけた非対称：binary

`bytea` 列はバイナリである。しかし TEI の保存の型の語彙にバイナリ型は無い。二つの問いを一つの列に押し込むと、どちらかが嘘になる。

- 保存の型が無いことを「記述できない」と混ぜると、`bytea` が `db.unknown` になり、列がバイナリである事実が消える。
- 意味が無いことを「`text` で保存できる」と混ぜると、バイト列を壊す。

表は `Describes`（意味）と `Storage`（保存の型）を別の欄にした。`bytea` は `std.binary` を記述し、保存の型を持たない。射影は列が何であるかを言い、提案は書戻しの方法を持たない。

### 射影の一箇所化

`schematosemantic.mapPhysicalType` は自前の switch を捨て、`typemapping.SemanticTypeForPhysicalType` を呼ぶ。物理型の解釈は一箇所だけになり、順方向と逆向きが同じ列に対して違う答えを名乗れない。

### 7.3 実PostgreSQL 17.12 での往復（2026-12-05）

対応表は「試験だけ」から「実環境で観測」へ進んだ。使い捨てDBを2個作って測った（記録は[別紙](../evidence/STANDARD_TYPE_STORAGE_REALDB_ROUNDTRIP_2026-12-05/README.md)）。

**逆向きを実表で読む**：12種の物理型の列を持つ実表を作り、`tei db-introspect -semantic` で読んだ。`int8`→`std.integer`・`date`→`std.date`・`timestamptz`→`std.datetime`・`numeric(12,3)`→`std.decimal`・`money`→`std.decimal`・`boolean`→`std.boolean`・`varchar(255)`→`std.text`・`text`→`std.text`・`jsonb`→`std.json`・`bytea`→`std.binary` が期待どおりで、**`float8`・`real` は `db.unknown`** となった。

**これが修正の実環境での確認である。** 修正前は浮動小数を `std.decimal` と答えていたが、数の読み手は二進浮動小数を拒否する。つまり射影は、規則が読めない属性を作っていた。**`db.unknown` は「見えたが記述できない」という正直な答え**であり、偽の正確さより正しい。

**意味型→物理型→意味型を実DDLで往復する**：参照 Workspace から DDL を生成して実DBへ適用し、同じDBを読み戻した。読み戻した14属性すべてが `std.*` で、`db.unknown` は0件だった。

**往復は同一視ではない。** `std.money`（`total_amount`・`unit_price`）は `std.decimal` へ一般化されて戻る。表が `std.money` を `declared-convention`（通貨単位は列に無い）と書いていることと一致する。**単位は往復で戻らない**ので、これを「往復で意味が保存された」とは言わない。

### 7.4 整数を小数で保存する（2026-12-06）

設計文書 第 8 節の第 1 項（`std.integer` を `decimal` で保存して `exact` と書いてよいか）を実測で閉じた。

**測ったこと（PostgreSQL 17.12、使い捨てDB）**

```sql
CREATE TABLE probe (id int8 PRIMARY KEY, amount numeric(12,3), whole int8);
INSERT INTO probe VALUES (1, 1.5, 7);            -- amount = 1.500, whole = 7
INSERT INTO probe (id, whole) VALUES (2, 1.5);   -- whole = 2
```

- `decimal` 列は `1.5` を受けて `1.500` で保存する。**列は小数を拒まない。**
- `int8` 列は `1.5` を受けて**黙って `2` にする**。**エラーも警告も無い。**
- 読み手は `std.integer` を `std.decimal` と同じ数の種類（`kindNumber`）として扱うので、`1.5` は数のまま通る（`internal/driver/validationread/integer_decimal_reader_test.go`）。二進浮動小数は読み手が拒否する。

**これが直した過大主張**：表は `std.integer` の `int64` を `exact` と書いていた。しかし `int8` 列は小数を黙って丸めるので、**呼び手が整数を書いたときだけ値が保たれる**。`exact` ではなく `declared-convention`（書かれた値の形に条件が付く）である。表の側を直した。`decimal` も同じ理由で `declared-convention` のままである。

**往復の法則への影響**：`Preferred(std.integer) = int64` は変えていない。`int64` がその意味を `lossy` で運ぶわけではない（整数を書けば正確に保つ）ので、引き戻しの法則は保たれる。変えたのは「正確」という主張の強さだけである。

### 7.5 小数の精度・位取りも黙って丸める（2026-12-06）

第 7.4 節で整数の過大主張を直したあと、同じ種類の主張が `std.decimal` に残っていないかを実測した。

**測ったこと（PostgreSQL 17.12、使い捨てDB）**

```sql
CREATE TABLE probe (narrow numeric(6,2), wide numeric(12,3), bare numeric);
INSERT INTO probe (narrow, wide, bare) VALUES (1.2345, 1.2345, 1.2345);
```

| 列 | 保存された値 |
| --- | --- |
| `numeric(6,2)` | **`1.23`**（黙って丸めた。エラー無し） |
| `numeric(12,3)` | **`1.235`**（黙って丸めた） |
| `numeric`（幅指定なし） | `1.2345`（書いたとおり） |

上限を超える値は**拒否される**：`numeric(6,2)` に `10000.00` を入れると `numeric field overflow`（`精度6、位取り2を持つフィールドは、10^4より小さい絶対値に丸められます`）。

**これが直した過大主張**：表は `std.decimal` の `decimal` を `exact` と書いていた。しかし列は**宣言した精度・位取りが受け付けられる範囲だけ**を保ち、その外は静かに丸めるか、拒否する。`exact` ではなく `declared-convention`（**宣言した幅**に条件が付く）である。

**`std.integer` との違い**：整数は幅を宣言しない（`int64` の範囲は仕様で決まる）ので、条件は「書かれた値の形（整数か）」になる。小数は幅を宣言するので、条件は「宣言した精度・位取り」になる。どちらも `exact` ではないが、**条件の在り処が違う**。

**往復の法則への影響**：`Preferred(std.decimal) = decimal` は変えていない。`decimal` が意味を `lossy` で運ぶわけではない（宣言した幅に収まる値を書けば正確に保つ）ので、引き戻しは保たれる。変えたのは「正確」という主張の強さだけである。

**残る問い**：`decimal(12,3)` を宣言した属性に、位取りを超える値を書いた場合、TEI は今その値を拒否も警告もしない。**列が静かに丸めることを、宣言の側で先に止めるべきか**は未判断である（第 8 節に残す）。

### 7.6 PostgreSQL の `money` 型は decimal ではない（2026-12-06）

第 7.5 節で小数の分類を直したあと、`std.money` の主張も測った。**逆向き（物理型→意味型）の側に過大主張が見つかった。**

**測ったこと（PostgreSQL 17.12、使い捨てDB）**

```sql
CREATE TABLE probe (id int8, money_col money, num_col numeric(12,3));
INSERT INTO probe VALUES (1, 1234.5678, 1234.5678);
INSERT INTO probe VALUES (2, 0.001, 0.001);
INSERT INTO probe VALUES (3, 0.005, 0.005);
```

| 書いた値 | `money` 型の列 | `numeric(12,3)` の列 |
| --- | --- | --- |
| `1234.5678` | **`\1,235`**（小数を捨て、3桁区切りと通貨記号が付く） | `1234.568` |
| `0.001` | **`\0`**（全部捨てる） | `0.001` |
| `0.005` | **`\0`** | `0.005` |

- **`money` 型の列は小数をすべて捨てる。** この DB の `lc_monetary` は `Japanese_Japan.932` で、通貨の最小単位が 1 なので小数が残らない。
- **`money` の表示はサーバーのロケール依存。** 通貨記号と桁区切りは `lc_monetary` が決める。同じ値でも別のサーバーでは別の文字列になる。
- `numeric(12,3)` は第 7.5 節のとおり、宣言した幅の範囲で小数を保つ。

**これが直した過大主張**：逆向きの表は物理型 `money` を `StorageDecimal` に写像していた。つまり射影は `money` 列を **`std.decimal`** と答えていた。しかし小数は捨てられているので、これは「小数を持つ列」と嘘をつく。**`bytea` と同じ形**（意味は記述できるが、忠実に運ぶ保存の型が無い）に直した。`money` は `std.money` を記述し、保存の型を持たない。

**表の `std.money` × `decimal` の分類は変えていない。** `std.money` が提案する保存の型は `decimal` であり、**`numeric` 列は額を保つ**（`1234.568`）。変えたのは「`money` という物理型を `decimal` と読む」という逆向きの主張だけである。

**残る問い**：`std.money` の「金額は正確に保つ」という備考は、保存の型 `decimal` については正しい（`numeric(12,3)` は額を保つ）。ただし**通貨単位は列に無い**（第 1 節からの危険）ので、「正確」は額の話であって意味の話ではない。この区別は表の備考に既に書いてある。

### 7.7 瞬間を規則の入力にする境界（2026-12-06）

第 8 節第 3 項（`readBack` の `unsupported` を使う側でどう扱うか）を、まず**測って**境界を確定した。表は `std.datetime` × `datetime-tz` を、保存と読み戻しの意味では `exact`、**規則**では `unsupported` と書いている。この二つがどう違うかを、読み手の側で固定した（`internal/driver/validationread/moment_readback_boundary_test.go`）。

**測ったこと（合成の行、読み手の側）**

| 入力と読取方法 | 結果 |
| --- | --- |
| `ReadDate` に `2026-04-01T23:30Z` を渡す | 拒否。**「その属性は暦日として宣言されていない」** |
| `ReadDate` に `2026-04-01T00:00Z` を渡す | 拒否。同じ理由 |
| 瞬間を `ReadNumber`・`ReadTruth` で読む | 拒否 |

**拒否は値より先に来る。** `std.datetime` は読み手の種類（`kindOther`）に落ちるので、読み手は**属性の宣言を見て止まる**。値が真夜中かどうかは問わない。だから「値がたまたま真夜中なら暦日として読める」という抜け道は無い。

**これが `unsupported` の意味である。** 瞬間は保存でき、読み戻せる（表の `exact` はこの話）。しかし**規則の入力種別に瞬間が無い**（`semantic.OperatorInput` は number・date・text・truth・any・presence の6つ）。だから規則は瞬間を判定に使えない。この区別を「保存はできるが規則は読めない」と一箇所に書いた。

**なぜ今は直さないか**：瞬間の入力種別を足すのは、**演算子の署名の語彙**を変えることである。規則の設計判断（[規則の正規形と Operator の署名](../design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md) §3）がその語彙を固定しており、読み手の不具合ではなく Owner の判断である。設計文書の第 8 節第 3 項に、足す場合に何が要るかを名指しで残す。

**足す場合に要ること（未実施）**

1. `semantic.OperatorInput` に瞬間の種別を足し、閉じた語彙の一覧（`.Valid()`）と試験を追随させる。
2. 例の表（`*.tei.md`）で瞬間をどう書くかを決める。今の値の綴りは number・date・text・truth の4つで、瞬間の綴りが無い。
3. 読み手が `time.Time` を瞬間として受ける道を作る。今は属性が暦日でない時点で止まる。
4. 三値判定・行集合形・`absent as` のそれぞれで、瞬間の欠落をどう扱うかを決める。
5. 決定表・規則の例の照合（`tei validate` が例と実装を比べる経路）へ瞬間を通す。

### 7.8 JSON の列は文書を書いたとおりに返さない（2026-12-07）

第 7.6 節までで `std.money` の過大主張を直したあと、残る `exact` の主張を実測で点検した。**`std.json` にも過大主張があった。**

**測ったこと（PostgreSQL 17.12、使い捨てDB）**

```sql
SELECT '{"b":1,"a":2}'::json  AS json_text;    -- {"b":1,"a":2}   書いたとおり
SELECT '{"a":1,"a":2}'::json  AS json_dupes;   -- {"a":1,"a":2}   重複キーも残る
SELECT '{"b":1,"a":2}'::jsonb AS jsonb_text;   -- {"a": 2, "b": 1} キーを並べ替える
SELECT '{"a":1,"a":2}'::jsonb AS jsonb_dupes;  -- {"a": 2}        重複キーを落とす
```

**PostgreSQL は JSON の列型を2つ持ち、返す文書が違う。**

| 物理型 | キーの順序 | 重複キー |
| --- | --- | --- |
| `json` | 書いたとおり | 残る |
| `jsonb` | **並べ替える** | **落とす** |

**これが直した過大主張**：表は `std.json` × `json` を `exact` と書いていた。しかし **どちらの物理型を Provider が選んだかで、文書が書いたとおりに戻るかが決まる**。宣言はどちらを選ぶかを言わない。`exact` ではなく `declared-convention` である。

**逆向きの扱い**：`json` と `jsonb` は**別の文書を返すが、同じ意味の種類**なので、どちらも `std.json` を記述し、どちらも保存の型 `json` を実現する。表は差を消さずに、分類の備考へ実測を書いた。第二の保存の型を発明しない。

**`varchar` の幅は正しかった**（点検して確認）：`varchar(255)` に 300 文字を入れようとすると `値は型character varying(255)としては長すぎます` で**拒否され、切り詰められない**。表の `declared-convention`（「長い text は拒否され、切り詰められない」）と一致する。

### 7.9 残る `exact` の主張を実測で点検する（2026-12-07）

第 8 節第 0 項に残した6つの `exact` の主張を、PostgreSQL 17.12 で測った。**1つが覆った。**

**測ったこと（使い捨てDB）**

| 主張 | 測った結果 |
| --- | --- |
| `std.date` × `date` | `'2026-03-31'` を書いて `2026-03-31` が戻る。**一致** |
| `std.datetime` × `datetime-tz` | `'2026-03-31 12:34:56.789+09'` は、UTC のセッションでは `03:34:56.789+00`、Asia/Tokyo では `12:34:56.789+09` と表示されるが**同じ瞬間**。**一致**（表示の時差が変わるだけで瞬間は保たれる） |
| `std.text` × `text` | `あ` を 10000 文字書いて 10000 文字で戻る。**一致** |
| `std.identifier` × `varchar` | `'A-001'` を書いて `A-001` が戻る。**一致** |
| `std.code` × `varchar` | 同上。**一致** |
| `std.boolean` × `boolean` | `true` を書いて `t` が戻る。**一致** |
| **`char` / `bpchar` → `text`** | **`char(10)` に `'ab  '` を書くと `'ab'`（長さ2）で戻り、末尾の空白が落ちる。**`text`・`varchar` は長さ4で保つ。** 覆った** |

**これが直した過大主張**：逆向きの表は物理型 `char`・`bpchar` を `StorageText` に写像していた。つまり射影は `char` 列を **`std.text` の保存の型 `text`** と答えていた。しかし**空白を詰めた文字列を戻すので、書いた値と戻る値が違う**。`bytea`・`money` と同じ形（意味は記述できるが、忠実に運ぶ保存の型が無い）に直した。

**`varchar` は覆らなかった。** 末尾の空白は保ち、幅を超える値は拒否する（第 7.8 節で点検済み）。`identifier`・`code` × `varchar` の `exact` は正しい。

**既にある `char(n)` 列への読み書き（仮の決定、2026-12-30、#9324）。** 上のとおり、TEIは `char(n)` を保存の型として提示しない。利用者が既存の列へ写像した場合は、**末尾の U+0020 を値の一部にしない**。これはPostgreSQLの `char(n)` の意味で、読む側（`internal/database/blankpadded`）と一括保存（`blank_padded_pg_test.go`）はすでにこう扱っている。`AB ` を書くと保存される値は `AB` になる。そのため、今の値が `AB` の行を `AB ` だけで更新し、ほかの項目も変えなければ、版は進まない。全角空白、タブ、先頭の空白は値の一部である。これは方言の物理側の事実で、DSLの型や値域は変えない。値域の検査は今までどおり入力そのものに行い、`{AB}` の値域が `AB ` を受け付けるようにはしない。閉じた値域に末尾が U+0020 の値がある写像は `char(n)` 列と矛盾する。`{AB, AB␠}` のように2つが同じ値になる場合だけでなく、`{AB␠}` だけでも、読み戻しの `AB` が値域の外になる（`␠` は U+0020。PostgreSQL 16の `char(7)` と値域 `{AB␠}` で、`AB␠` の作成は受理されて `AB` が保存され、`AB` の作成は値域外で拒否された）。この写像は使わない。TEIの保存ストア（`saveunit.PostgresStore`）は、閉じた値域の属性の末尾が U+0020 の値を `char(n)` 列へ書こうとすると `SAVE_PG_TRAILING_BLANK_ON_CHAR` で拒否する。構成時の診断は未実装で、このストアを通らない書込みは対象外。末尾空白を区別したい利用が出たら、列を `varchar(n)` にする。

**`timestamptz` の `exact` は「瞬間」の話であって「表示」の話ではない。** セッションの時差で表示文字列は変わるが、同じ瞬間であることは保たれる。表の `exact` はこの意味で正しい。

### 7.10 大文字小文字を区別しない text は text の保存の型ではない（2026-12-07）

第 7.9 節の末尾に残した `citext` の写像を測った。**また過大主張が見つかった。**

**測ったこと（PostgreSQL 17.12、使い捨てDB）**

```sql
CREATE TABLE ci (c citext, t text);
INSERT INTO ci VALUES ('AbC', 'AbC');
SELECT c, t, length(c) FROM ci;                    -- AbC | AbC | 3   値は同じ
SELECT c = 'abc', t = 'abc' FROM ci;               -- t   | f       比較が違う
SELECT 'AbC'::citext = 'abc'::citext AS ci_equal,  -- t
       'AbC'::text   = 'abc'::text   AS text_equal; -- f
```

| 型 | 書いた値 | 大文字小文字を無視した比較 |
| --- | --- | --- |
| `citext` | `AbC`（長さ3） | **等しい** |
| `text` | `AbC`（長さ3） | 等しくない |

**値は同じだが、比較の意味が違う。** 逆向きの表は物理型 `citext` を `StorageText` に写像していた。つまり射影は `citext` 列を **`std.text` の保存の型 `text`** と答えていた。**同じ保存値に対して、規則が別の答えを出す**のに、表は「text の比較」だと名乗っていた。

`bytea`・`money`・`char` と同じ形（意味は記述できるが、その振る舞いを運ぶ保存の型が無い）に直した。`citext` は `std.text` を記述し、**保存の型を持たない**。

**`text`・`varchar`・`string`・`name` は保存の型を持つ**（比較は text のもの）。この区別を試験で固定した。

### 7.11 `exact` の主張を台帳で縛る（2026-12-07）

第 7.4〜7.10 節で、表の過大主張を6つ見つけて直した。**すべて、コードを読んで見つけたのではなく、実PostgreSQLを測って見つけた。** この学びを検査へ変えた。

**作ったもの**（`internal/typemapping/exact_claim_ledger_test.go`）

- `measuredExactPairs` は、表が `exact` と名乗ってよい組の台帳である。各項目は**何を測ったか**を書く（測定の無い「測った」は、台帳が防ぎたい主張そのものである）。
- `TestEveryExactClaimIsInTheLedger` は、表が `exact` と名乗る組が台帳に無ければ落ちる。候補は表自身から取るので、新しい組を足してもこの試験を書き換える必要は無い。
- `TestTheLedgerHasNoClaimTheTableStoppedMaking` は、逆向きの腐敗を防ぐ。`exact` をやめた組の記録が残っていると、「まだ measured-exact だ」と読者に告げてしまう。
- `TestTheLedgerRecordSaysWhy` は、記録が裸の鍵にならないよう、測定の内容を書かせる。

**台帳が最初に見つけたもの**：台帳を入れた瞬間、私が数え落としていた**8組目**（`std.identifier` × `text`）を指摘した。第 7.9 節では `identifier` × `varchar` だけを測って、`text` の方を忘れていた。測ったら保たれていた（`USR-42` が長さ6で戻り、`usr-42` と `USR-42` は別の値のまま）ので台帳へ加えた。**検査が著者の見落としを捕まえた最初の例である。**

**検査が本当に効くことの確認**：`std.money` × `decimal` をわざと `exact` に変えて走らせると、狙った理由で落ちた。

```
std.money|decimal claims exact but no measurement is recorded for it;
measure the real database and add the result to measuredExactPairs
```

確認後は元に戻し、`git checkout` で差分が無いことを確かめた。

**この台帳が縛らないもの**：`exact` 以外の分類（`declared-convention`・`lossy`・`unrepresented`）は縛らない。過大主張の実害は「保たれる」と言い切る `exact` に集中していたからである。他の分類も実測で裏づけるべきだが、まずは最も強い主張から縛る。

### 7.12 規則が実DBの列から判定を出すことは、もう未確認ではない（2026-12-07）

第 1 節から第 8 節まで、私は一貫して「**規則（`tei view`）が実DBの列から判定を出すことは未確認**」と書いてきた。**これは古い。実測したら、既に実装され試験されていた。**

**測ったこと（PostgreSQL 17.12、使い捨てDB `tei_destination_order_e2e`）**

```powershell
$env:TEI_VIEW_PG_DSN='postgres://postgres:postgres@localhost:5432/tei_destination_order_e2e?sslmode=disable'
$env:TEI_VIEW_PG_CONFIRM_ISOLATED='tei_destination_order_e2e'
go test ./cmd/tei/ -run 'TestATypedRuleDecidesRealPostgresRows' -v
```

結果: **PASS（15.67 秒）**。型付き規則（text・truth・any）が、実PostgreSQLの列を読んで判定を返した。さらに暦日の規則・数の規則を含む一群も **PASS（12.62 秒）**。

**`cmd/tei` には実DBで規則を判定する試験が 87 本ある**（`*_real_db_test.go` と `*_pg_test.go`）。そのうち **59 本**が `TEI_VIEW_PG_DSN` を設定したときだけ走り、未設定なら `t.Skip` する。**「未確認」と書いていたのは、私がその環境変数を設定して走らせていなかっただけである。**

**だから何を言えるか、何を言えないか**

- **言える**：規則は実PostgreSQLの行から判定を出す。text・truth・any の型付き規則も、暦日の規則も、数の規則も、実DBの列を読んで答える。
- **言えない（今も未確認）**：`tei view` の**出力形式**（画面・PDF・xlsx）が実DB経路でも正しいこと。上の試験は判定の答えを確かめるもので、版面は別に試験がある。
- **言えない（今も未確認）**：**この対応表（`internal/typemapping`）が選んだ保存の型で作った列**に対して、規則が期待どおりに判定するか。上の試験は `cmd/tei` が自分で作った列を使う。対応表を経由した列ではない。
- **言えない（今も未確認）**：Oracle・SQLite での同じ経路。

**この訂正が意味すること**：私は6つの節で同じ「未確認」を繰り返し、それを根拠に「まだ検証が足りない」と述べてきた。**その根拠の一部は、測っていないことではなく、測る手順を知らなかったことだった。** 環境変数を設定して一度走らせるだけで済んだ。以後、この記録に「未確認」と書くときは、**何をすれば確認できるか**を同じ行に書く。
### 7.13 保存の型は Provider が保証する型ではない（2026-12-07）

第 7.4〜7.11 節で「意味が保たれるか」を実測してきたが、**その測定はすべて PostgreSQL のものだった**。同じ宣言が他の Provider でどう実現されるかを読んだら、**表の主張の適用範囲が見えていなかったことが分かった**。

**測ったこと（各 Provider の実現ポリシーの `PhysicalType` を読んだ）**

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

- **SQLite では 8 種のうち 6 種（`varchar`・`text`・`datetime-tz`・`date`・`decimal`・`json`）がすべて `TEXT` に落ちる。**
- **Oracle では `json` が `CLOB`、`boolean` が `NUMBER(1)` に落ちる。**
- **PostgreSQL だけが 8 種すべてに固有の型を持つ。**

**これが意味すること**：表の `exact`・`declared-convention` は「**その名前の型の列があったとき**」の話である。SQLite で `std.date` を `date` として宣言しても、できる列は `TEXT` であり、**`date` 型の列は存在しない**。表の `std.date` × `date` の `exact` は、SQLite の `TEXT` 列について何も言っていない。

**SQLite の帰結を実測した**（`:memory:`）

```sql
CREATE TABLE t (amount TEXT);
INSERT INTO t (amount) VALUES ('10'), ('9');
SELECT '10' < '9';                       -- true
SELECT CAST('10' AS NUMERIC) < CAST('9' AS NUMERIC); -- false
SELECT amount FROM t ORDER BY amount;    -- 先頭は '10'
```

**TEXT では数の比較と順序が壊れる。** `decimal` を `TEXT` に落とす Provider では、数として比べる規則が文字列として比べる。**対応表はこの帰結を書いていない**（保存の型の語彙で書かれており、Provider の実現を含んでいない）。

**検査へ変えた**：`internal/database/realization/storage_type_provider_guarantee_test.go` が、
- 上の表の該当行（PostgreSQL の `decimal`、Oracle の `decimal`・`boolean`・`json`、SQLite の `decimal`・`boolean`）を固定する。
- **PostgreSQL は 8 種すべてを別の物理型にする**こと、**他の Provider は少なくとも1組を畳む**ことを固定する。畳んだ組は試験のログに出す（実測で Oracle は `text`+`json`、SQLite は `int64`+`boolean` と6種を畳んだ）。

**未確認**：Oracle へ実際に DDL を当てて読み戻すことは**していない**。上の表は `PhysicalType` の戻り値を読んだものである。

**SQLite の `TEXT` 日付列は 2026-12-07 に測った**（[記録の第 6 節](../evidence/STORAGE_TYPE_IS_NOT_A_PROVIDER_GUARANTEE_2026-12-07/README.md)）。SQLite は型の所属であって制約ではないので、**日付列に瞬間を入れても止めない**（`:memory:` で `'2026-03-31T23:30:00Z'` を受け付けた）。しかし **TEI の読み手 `semantic.ParseCalendarDate` が拒否する**——瞬間・空白付き・先頭ゼロ無し・暦に無い日・末尾空白・末尾改行のすべてを拒否し、`YYYY-MM-DD` だけを読む。**瞬間が暦日として黙って読まれる道は無い。** この拒否を `internal/driver/validationread/sqlite_text_day_refusal_test.go` で固定した。`YYYY-MM-DD` は辞書順＝時系列順なので、日付の文字列比較も壊れない。

**既に試験があった**：`internal/driver/validationread/sqlite_path_test.go` が実 SQLite ファイルに `starts_on text`・`ends_on text`（日付）と `allocation text`（小数）を持つ表を作り、製品の実行器と写像を通して規則を判定している（走らせて PASS を確認）。

**瞬間（`datetime-tz`）は日付より危ない（2026-12-08 に測った）**：SQLite の `TEXT` 瞬間列には**4つの綴りが共存する**——`2026-03-31T12:34:56Z`・`2026-03-31T12:34:56+09:00`・`2026-03-31 12:34:56`・`2026-03-31` のどれも `typeof = text` で入る（`:memory:` で実測）。**`2026-03-31 12:34:56` と `2026-03-31T12:34:56Z` は同じ瞬間なのに、`'2026-03-31 12:34:56' < '2026-03-31T12:34:56Z'` が真**——文字列として順序が壊れる。TEI の読み手は瞬間を**暦日として拒否**する（`kindOther`）が、**`any` で読むと保存されたテキストがそのまま規則へ渡る**ので、瞬間を比較する規則は**綴りを比べている**。日付は `YYYY-MM-DD` の1綴りしかなく辞書順＝時系列順なので壊れなかったが、瞬間はそうではない。`internal/driver/validationread/sqlite_text_moment_test.go` で固定した。**SQLite へ TEI 自身が書き込む経路も綴りを正規化しない（2026-12-08 に測った）**：`internal/standardadapter` の `create`・`update` は呼び手の `values[attribute]` を**そのまま** SQL のパラメータへ渡す。`time.Time` を束縛すると **Go の `String()` 形式（`2026-03-31 12:34:56 +0000 UTC`）が列に入る**——RFC3339 でも ISO 8601 でもなく、`time.Parse(time.RFC3339, …)` では読めない。同じ瞬間でもゾーンが違えば `2026-03-31 21:34:56 +0900 JST` と別の文字列になり、**ゾーンの名前も列に入る**。`:memory:` で5つの綴りが同じ列に共存することを実測した。`internal/database/providers/sqlite/moment_write_spelling_test.go` で固定した。

**この測定の範囲（2026-12-08 に確かめた）**：SQLite の **DDL 生成は製品経路**（`tei desired-schema -provider sqlite` を実行して確認）だが、**行の読み取りと書き込みは製品に合成されていない**——`sqlitequery.Runner` と `standardadapter`＋SQLite 方言を使う非テストのコードはどちらも 0 件で、製品の書き込み合成は `cmd/tei-studio/write_composition.go` の1箇所だけが **Postgres の方言**を渡している。`tei view` にも SQLite の store は無い（`-postgres-store` と `-reference-store` だけ）。**だから上の瞬間の測定は「SQLite という Provider の性格」を述べており、「いま製品で起きている危険」ではない。**

**4つの Provider のどこまでが動くかも測った（2026-12-08）**：`tei desired-schema` を実際に走らせた結果、**DDL の SQL を出せるのは PostgreSQL と SQLite だけ**で、**Oracle は `migration SQL rendering is not implemented for provider "oracle"` で拒否され、MySQL は `physical realization policy is not implemented for provider "mysql"` で拒否される**。ただし **Oracle は `-format json` なら動き、物理型が解決される**（`NUMBER(19)`・`VARCHAR2(255)`・`DATE`・`TIMESTAMP WITH TIME ZONE`・`NUMBER` を実測——対応表の Oracle の列はこの経路で確認できる）。**4つの能力（DDL の SQL・スキーマのスナップショット・行の読み取り・行の書き込み）がすべて揃うのは PostgreSQL だけである。** `internal/database/migration/provider_scope_test.go` で固定した。**実現ポリシーのコメントは「読み手が保存されたテキストを変換する」と書いていたが、瞬間を変換する読み手は無い**（暦日の読み手だけがある）。コメントを実測に合わせて直した。
### 7.14 出荷している参照 Workspace は、提案と4箇所で食い違う（2026-12-08）

`tei type-storage -workspace reference/workspace` を走らせた。**TEI が出荷している参照 Workspace の宣言が、TEI 自身の提案と4箇所で食い違った。**

| 属性 | 宣言 | 提案 | 分類 |
| --- | --- | --- | --- |
| `sales.order.customer_id` | `int64` | `varchar` | `declared-convention` |
| `sales.order.external_id` | `varchar` | `text` | `declared-convention` |
| `sales.order.order_id` | `int64` | `varchar` | `declared-convention` |
| `sales.order_line.order_line_id` | `int64` | `varchar` | `declared-convention` |

**4件すべて `declared-convention` であり `exact` ではない。** コマンドは「意味が保たれるか」の不一致ではなく、「著者が表の提案しない保存の型を選んだ」ことを報告している。

**その選択の代償を実測した**（PostgreSQL 17.12）:

```sql
SELECT '007'::int8;   -- 7      （先頭ゼロが黙って落ちる。エラーは出ない）
SELECT 'A-42'::int8;  -- ERROR  （invalid input syntax for type bigint）
```

**3つの識別子を `int64` で保存しているので、出荷している例は先頭ゼロ付きの識別子も数字以外を含む識別子も保持できない。** これは表の `declared-convention` の備考（「先頭ゼロ・文字・区切りは表せない」）が述べている制限そのものである。

**これは参照 Workspace を非難する話ではない。** 連番の主キーは普通の設計であり、その選択は正当である。記録したいのは、**出荷している例が、意味を完全には保てない保存の型を使っているという事実**である——読者が「TEI の例は意味を全部保つ」と読むと過大主張になる。

`cmd/tei/type_storage_reference_drift_test.go` が、食い違いがちょうど4件であることと各件の分類を固定する。**分類が `exact` になったら失敗する。**

**他の Workspace も全部測った（2026-12-08）**：`reference/` と `examples/` の **22 Workspace** に `tei type-storage -workspace` を走らせた。**食い違いは 5 件・合計 28 箇所、残り 17 件は 0 箇所。**

| Workspace | 属性数 | 食い違い |
| --- | --- | --- |
| `reference/model-driven-pattern/workspace` | 22 | 13 |
| `examples/stock-ledger` | 18 | 6 |
| `examples/shop-catalog` | 16 | 4 |
| `reference/workspace` | 22 | 4 |
| `reference/standard-crud/workspace` | 3 | 1 |

**種類は2つだけ**：`int64`→`varchar` が **22**（識別子を整数で保存）、`varchar`→`text` が **6**（text を長さ付きで保存）。**28 箇所すべて `declared-convention` で、`exact` は 0。**

**だから上の4箇所は参照 Workspace 固有ではなかった**——出荷物に共通の型である。そして **`exact` の食い違いが 1つも無い**ということは、**表の `exact` の主張と出荷物の宣言が衝突していない**ことを意味する。出荷物は、表が「条件付きで意味を運ぶ」と分類している保存の型を好んで選んでいるだけである。

`cmd/tei/type_storage_shipped_workspaces_test.go` が、5 件の食い違い件数と、**28 箇所すべてが `declared-convention` で種類が2つだけ**であることを固定する。

**未確認**：出荷物の宣言を提案に合わせるべきかは決めていない（著者の選択であり Owner の判断）。**`reference/` と `examples/` の外**（`internal/*/testdata` など）は測っていない。`007` や `A-42` を TEI の書き込み経路で書いたときの挙動は測っていない（列に直接キャストした測定である）。

### 7.15 実測の被覆：96組のうち、実データベースで測ったのは何組か（2026-12-08）

第 7.1〜7.14 節に実測が散在している。**読者が「表の主張のうち、どこまでが実データベースで裏づけられているか」を一度に知れる文が無かった。** ここに置く。

**測ったこと**：表は 12 標準型 × 8 保存型 = **96組**である（`tei type-storage` の応答で確認）。実PostgreSQL 17.12 の実列を作って測った組を、節から数え上げた。

| 組 | 測ったこと | 節 |
| --- | --- | --- |
| `std.date` × `date` | `2026-03-31` を書いて同じ日が戻る | 7.9 |
| `std.datetime` × `datetime-tz` | 同じ瞬間がセッションの時差で表示だけ変わる | 7.9 |
| `std.text` × `text` | `あ` を10000文字書いて10000文字で戻る | 7.9 |
| `std.identifier` × `varchar` | `A-001` を書いて `A-001` が戻る | 7.9 |
| `std.identifier` × `text` | `USR-42` を書いて長さ6で戻り、大小文字は別値 | 7.9 |
| `std.code` × `varchar` | `A-001` を書いて `A-001` が戻る | 7.9 |
| `std.code` × `text` | 大小文字と前後空白が保たれる | 7.9 |
| `std.boolean` × `boolean` | `true` を書いて `t` が戻る | 7.9 |
| `std.integer` × `int64` | `1.5` を受けて**黙って `2` にする** | 7.4 |
| `std.integer` × `decimal` | `1.5` を受けて `1.500` で保存する | 7.4 |
| `std.decimal` × `decimal` | `numeric(6,2)` は `1.2345` を `1.23` にする | 7.5 |
| `std.json` × `json` | `json` は書いたとおり、`jsonb` は並べ替える | 7.8 |
| `std.money` × `decimal` | `numeric(12,3)` は `1234.5678` を `1234.568` で保つ | 7.6 |
| `std.boolean` × `varchar`／`× text` | `true`・`false` だけを読み、`True`・`TRUE`・`t`・`1`・`yes`・前後空白をすべて拒否する | 7.16 |
| `std.date` × `varchar`／`× text` | `YYYY-MM-DD` だけを読み、`2026-3-31`・`04/01/2026`・暦に無い日・瞬間・先頭空白を拒否する | 7.16 |
| `std.boolean` × `json` | `jsonb` の真偽は素の語で届き、`ReadTruth` が読み `ReadAny` が曖昧として拒む | 7.16 |
| `std.text` × `varchar` | 幅を超える値は `22001` で**拒否**され切り詰められない。読み手は書いたまま返す | 7.17 |
| `std.text` × `json` | JSON の文字列は**引用符ごと**届き、読み手は剥がさない | 7.17 |
| `std.integer` × `varchar` | 綴りは保たれるが、読み手は `007` を拒否し `1.5` を `3/2` として受理する | 7.17 |
| `std.datetime` × `varchar` | 時差なしのテキストも列は保つ（意味が時差を要求し、列は強制しない）。読み戻す読み手は無い | 7.18 |
| `std.json` × `varchar`／`× text` | JSON のテキストがそのまま保たれ、テキストとしてしか読めない | 7.18 |
| `std.identifier` × `decimal` | `007` は `7.000` で戻り、先頭ゼロは戻らない。`A-42` は拒否 | 7.18 |
| `std.code` × `int64` | `A-42`・`C-100-X` は拒否、`0042` は 42 になり先頭ゼロが落ちる | 7.18 |
| `std.decimal` × `varchar`／`× text` | 正確な綴りだけを読み、`1e5`・`007` は拒否、`1.5` は受理 | 7.19 |
| `std.datetime` × `text` | 時差の有無を問わずテキストを保ち、暦日の読み手は拒否する | 7.19 |
| `std.integer` × `text` | `123` は受理、`007`・`1e3` は拒否、`1.5` は `3/2` として受理 | 7.19 |
| `std.code` × `decimal` | `42`・`-7` は保たれ、`A-42` は拒否、`0042` は `42.000` になる | 7.19 |
| `std.identifier` × `int64` | `42`・`-7` は保たれ、`0042` は 42 になり、`A-42` は拒否される | 7.19 |
| `std.date` × `int64` | 数 `20260401` は数として保たれ、暦日の読み手は拒否する | 7.20 |
| `std.date` × `decimal` | `20260401.000` と位取りが付き、暦日の読み手は拒否する | 7.20 |
| `std.datetime` × `int64` | エポック秒も桁の数も数として保たれ、暦日の読み手は拒否する | 7.20 |
| `std.money` × `int64` | 数値経路は**丸める**（1234.5678→1235）、テキスト経路は**拒否**する | 7.20 |
| `std.text` × `int64` | 整数は整数のまま保たれ、テキストの読み手は拒否する | 7.20 |
| `std.code` × `json` | JSON の文字列は引用符ごと届き、符号の書かれた形は戻らない | 7.20 |

**96組のうち 96組。**

**これは全数である。** 表の96組すべてを、実データベースの実列で測った。

**そして、8つの `exact` の組はすべてこの96組に含まれる**（`internal/typemapping` の台帳が記録する8組と一致する）。**表が「意味をそのまま保つ」と最も強く主張する組は、すべて実データベースで測ってある。**

**実データベースの列で測っていない組は無い。** それらの分類は、次のいずれかで支えられている:

- **分類の理由**（例：`int64` は小数を落とすので `lossy`）——型の性質からの推論。
- **Provider の実現ポリシーの読み取り**（第 7.13 節）——DDL が何を作るかの測定。
- **規則の側の測定**——読み手が何を拒否するかの測定。**`std.decimal` × `varchar`・`× text` の2組は 2026-12-08 に読み手の側で測った**（正確な綴りだけを受け付け、指数・空白・プラス・桁区切り・16進・非数・空を拒否し、二進浮動小数も拒否する）。第 7.7 節・第 7.12 節の測定（瞬間を暦日として読まないこと・規則が実DBから判定を出すこと）もこの種類である。**それ以外の組の読み手の側は測っていない。**

**だから何が言えるか**：表の `exact` の主張は全数が実測で裏づけられている。**`exact` 以外の分類もすべて実列で測った。** とくに `lossy` と `declared-convention` は「条件付きで運ぶ」という主張であり、条件が現実にどう働くかは組ごとに測る必要がある。**この記録は、測っていない組を測ったとは言っていない——そして、測っていない組はもう無い。**

**この文を検査へ変えた**：この節が名指す `exact` の組は、`internal/typemapping` の台帳の8組と一致しなければならない（ずれたら、記録が実装より広い、または狭いことを主張していることになる）。`tools/repository-plan-check` の検査が固定する。

### 7.16 綴りで意味を運ぶ組を実列で測り、JSON の真偽の主張を直した（2026-12-08）

第 7.15 節の被覆を上げた。**`declared-convention` のうち綴りで意味を運ぶ5組を実列で測り、そのうち1組の備考が逆だったことが分かった。**

| 組 | 測ったこと（PostgreSQL 17.12 の実 `varchar`・`text`・`jsonb` 列） |
| --- | --- |
| `std.boolean` × `varchar`／`× text` | 列は綴りをそのまま保つ。読み手は `true`・`false` だけを受け付け、`True`・`TRUE`・`t`・`f`・`1`・`0`・`yes`・前後空白を**すべて拒否**する（false として読む道は無い） |
| `std.date` × `varchar`／`× text` | 列は綴りをそのまま保つ。読み手は `YYYY-MM-DD` だけを読み、`2026-3-31`・`04/01/2026`・`2026-02-30`・瞬間・先頭空白を拒否する |
| `std.boolean` × `json` | **表の備考が逆だった**（下記） |

**直した過大主張（8件目）**：表は `std.boolean` × `json` に「a JSON true/false keeps the truth, but **the reader takes JSON back only as a value of an `any` input**」と書いていた。実測では `jsonb` の真偽は `[]byte`（素の語 `true`）として届き、**`ReadTruth` が読む**（真偽の規則は JSON の真偽から判定できる）。**`ReadAny` の方が拒む**——理由も備考の言う「JSON を読む経路が無い」ではなく、**素の語がテキストと真偽の両方に読めるため曖昧**だからである。**備考を実測に合わせて直した。分類（`declared-convention`）は変えない**（真偽が保たれることは備考の前半のとおり正しい）。

**検査**：`internal/driver/validationread/truth_text_spelling_test.go` が上記を固定する。`True` の期待を反転すると `"True" is the accepted spelling but was refused: … "True" is not written true or false` で落ち、JSON の `true` の期待を `false` にすると `"true" read as true, want false` で落ちることを実測した。

**未確認**：`text` 列について日付の戻り値を個別に測ってはいない（`varchar` 列で測り、`text` 列は真偽の節で同じ挙動を示した）。残る `declared-convention` 14組は実列未測定。

### 7.17 text と integer の綴り3組を実列で測り、整数の備考を直した（2026-12-08）

第 7.15 節の被覆を上げた。残っていた `declared-convention` から3組を実 `varchar`・`jsonb` 列で測った。

| 組 | 測ったこと |
| --- | --- |
| `std.text` × `varchar` | 20文字を `varchar(10)` へ入れると **`22001` で拒否**され、**切り詰められない**。`varchar(400)` には20文字がそのまま入る。読み手は書いたままを返す。**備考は正確** |
| `std.text` × `json` | `jsonb` の `"hello"` は `[]byte("\"hello\"")`（引用符を含む）として届き、**読み手は引用符を外さない**。取り出すには JSON を剥がす必要があり、この製品にそれをやる読み手は無い。**備考は正確** |
| `std.integer` × `varchar` | **備考が誤っていた**（下記） |

**直した過大主張（9件目）**：表は `std.integer` × `varchar`（および `× text`）に「an integer is kept as its exact decimal spelling, **which the number reader accepts**」と書いていた。実測では:

| 書いた値 | 列が保つ値 | 数の読み手 |
| --- | --- | --- |
| `123` / `-42` | そのまま | 123 / -42 |
| `007` | **`007`（綴りは正確に保たれる）** | **拒否**「`007` は小数ではない」 |
| `1e3` | `1e3` | **拒否** |
| `1.5` | `1.5` | **`3/2` として受理** |

**2点で誤りである。** `007` は綴りとしては保たれるが読み手が拒否し、`1.5` は整数でないのに受理される——**列は「整数」を保っておらず、読み手が数として受ける綴りを保っているだけ**である（第 7.4 節の「整数型は整数を強制しない」と同じ形）。備考を実測に合わせて直した。分類（`declared-convention`）は変えない。

**検査**：`internal/driver/validationread/text_and_integer_spelling_test.go` が上記を固定する。`007` の期待を「受理」に、JSON の期待を「剥がれる」に反転すると、それぞれ `"007" was refused: … "007" is not a decimal number` と `the text reader returned "\"hello\"", want the quoted form "\"hello\""` で落ちることを実測した。

**未確認**：`std.integer` × `text` を個別に測ってはいない（同じ分岐だが `text` 列の戻り値を個別表示していない）。Provider の上限での幅の挙動（Oracle の 4000 バイト等）も測っていない。残る `declared-convention` 11組は実列未測定。

## 7.18 瞬間・JSON・識別子・コードの5組を実列で測り、瞬間の備考を直した（2026-12-09）

第 7.15 節の被覆を上げた。`declared-convention` の残りから5組を実 `varchar`・`text`・`numeric(12,3)`・`int8` 列で測った。

| 組 | 結果 |
| --- | --- |
| `std.datetime` × `varchar` | **備考が弱すぎた**（下記） |
| `std.json` × `varchar`／`× text` | 書いた JSON のテキストがそのまま保たれ、**テキストとしてしか読めない**。**備考は正確** |
| `std.identifier` × `decimal` | `007` を数値として入れると **`7.000`** で戻り、**先頭ゼロは戻らない**。`A-42` は**拒否**。**備考は正確** |
| `std.code` × `int64` | `42`→42・`-7`→-7・**`A-42`・`C-100-X` は拒否**・**`0042` は 42**（先頭ゼロが落ちる）。**備考は正確** |

**直した過大主張（10件目）**：表は `std.datetime` × `varchar` に「a moment is kept only as text that **states its zone** (ISO-8601 with an offset); no reader in this program takes it back yet」と書いていた。実測では:

| 何を | 結果 |
| --- | --- |
| `2026-03-31T12:34:56+09:00`（時差付き）を `varchar` へ | 書いたとおりに保たれる |
| **`2026-03-31T12:34:56`（時差なし）を `varchar` へ** | **これも保たれる**——列は時差を要求しない |
| `ReadDate`（`std.datetime` の属性に） | **拒否**「暦日として宣言されていない」 |
| `ReadText` / `ReadAny` | 保存されたテキストを返す（瞬間としては読まない） |
| 瞬間の読み手 | **存在しない**（読み手の集合に無い） |

**備考の前半が弱すぎた。** 「時差を述べるテキストとしてだけ保たれる」は**列が時差なしを拒否する**と読めるが、**列は受け付ける**。時差を要求するのは**意味の側**であり、列ではない。後半（読み戻す読み手が無い）は**正しい**。備考を直した。分類は変えない。

**検査**：`internal/driver/validationread/moment_and_json_readers_test.go` が、時差付きと**時差なし**の両方が列に保たれること・`ReadDate` の拒否・`ReadText`/`ReadAny` のテキスト返却を固定する。反転すると落ちることを実測した。

**未確認**：`std.datetime` × `text` を個別に測ってはいない（同じ分岐だが `text` 列の戻り値を個別表示していない）。`std.code` × `decimal`・`std.date` × `json` も未測定。残る `declared-convention` 6組は実列未測定。

## 7.19 残る6組を実列で測り、`declared-convention` の24組を全部測った（2026-12-09）

第 7.15 節の被覆を上げた。**`declared-convention` の残り6組を実列で測り、この分類の24組すべてが実データベースの列で測られた組になった。**

| 組 | 測ったこと（PostgreSQL 17.12 の実列） |
| --- | --- |
| `std.decimal` × `varchar`／`× text` | `1234.5678`・`-12.5`・`1.5`（`3/2`）は読み、`1e5`（指数）・`007`（先頭ゼロ）は**拒否**する。列はどれも書いたとおりに保つ。**備考は正確** |
| `std.datetime` × `text` | 時差付き・時差なしのどちらもテキストとして保たれ、暦日の読み手は**拒否**する（第 7.18 節で直した備考のとおり） |
| `std.integer` × `text` | `123` は受理、`007`・`1e3` は**拒否**、`1.5` は **`3/2` として受理**（第 7.17 節で直した備考のとおり） |
| `std.code` × `decimal` | `42`→`42.000`、`-7`→`-7.000`、**`A-42` は拒否**、**`0042`→`42.000`**（先頭ゼロが落ちる）。**備考は正確** |
| `std.identifier` × `int64` | `42`→42、`-7`→-7、**`0042`→42**（先頭ゼロが表せない）、**`A-42` は拒否**。**備考は正確** |

**この6組に過大主張は無かった。** 既存の備考（および第 7.17・7.18 節で直した備考）がそのまま実測と一致した。

**被覆**：実列で測った組は **26組 → 32組**（96組中）。**`declared-convention` 24組は全数測定済み**になった。残る未測定は `lossy`・`unrepresented` の64組である。8つの `exact` は依然すべて含まれる。

### 7.19.1 被覆の数え方を機械可読にした

**この節までの被覆数は手で数えていたため、実際に2組を数え落としていた**（`std.decimal` × `varchar` と `× text` は `std.decimal` × `decimal` の測定で足りると誤認していた）。数を主張する文が手数えに依存していると、**過大主張と同じ種類の誤りが入る**。

そこで `internal/typemapping/measured_coverage_test.go` に**測定済みの組の台帳**（`measuredAgainstARealColumn`、各項目に測った節を書く）を置き、次を検査する:

- 台帳の各組が**実際に表の組である**こと（打ち間違いが被覆数を膨らませない）。
- 台帳の長さから計算した被覆数が、**この節の「96組のうち N組」「残る M 組」と一致する**こと。
- **`exact` の組はすべて台帳に載っている**こと。
- 未測定の `declared-convention` を**ログに列挙する**（次に測る組が機械で分かる）。

**検査が本当に効くことを確かめた**：台帳から `std.decimal|text` を1行消すと `§7.15 does not state "**96組のうち 31組。**"（measured from the ledger: 31 pairs）` で落ち、戻すと通る。

**未確認**：`lossy`・`unrepresented` の64組は実列で測っていない（`lossy` は「意味が失われる」という主張であり、失われ方の実測が別に要る）。Oracle の実データベースでの往復は環境にインスタンスが無く未実施。

## 7.20 `lossy` の6組を実列で測り、金額を整数で保存する損失を精密にした（2026-12-09）

第 7.15 節の被覆を上げた。`lossy` 48組のうち損失が具体的に測れる6組を実 `int8`・`numeric(12,3)`・`jsonb` 列で測った。

| 組 | 測ったこと |
| --- | --- |
| `std.date` × `int64` | `20260401` を書くと **int8 は数 20260401 を保ち**、暦日の読み手は**拒否**する（「int64 は暦日ではない」）。**備考は正確** |
| `std.date` × `decimal` | `20260401` は **`20260401.000`**（位取りが付く）で保たれ、暦日の読み手は**拒否**する。`2026.04` は `2026.040`。**備考は正確** |
| `std.datetime` × `int64` | エポック秒 `1774934096` と `20260331123456` のどちらも数として保たれ、暦日の読み手は**拒否**する。**備考は正確** |
| `std.money` × `int64` | **2つの経路で振る舞いが違う**（下記）。**備考を精密にした** |
| `std.text` × `int64` | `'42'` は 42 として保たれ、テキストの読み手は**拒否**する（「int64 はテキストではない」）。`'hello'`・`'4.5'` は PostgreSQL が**拒否**する。**備考は正確** |
| `std.code` × `json` | `"A-42"` は **`"\"A-42\""`（引用符ごと）** で保たれ、テキストの読み手は引用符を付けたまま返す。**符号の書かれた形は戻らない**。**備考は正確** |

**精密にした（11件目）**：`std.money` × `int64` の備考は「an integer column **drops the fraction** and still carries no unit」だった。実測では**経路によって振る舞いが違う**:

| 書いたもの | `int8` の答え |
| --- | --- |
| 数値 `1234.5678`（numeric として） | **1235**（四捨五入、**エラー無し**） |
| 数値 `0.5` | **1** |
| 数値 `10.49` | **10** |
| 数値 `-10.49` | **-10** |
| テキスト `'1234.5678'` | **拒否** `bigint型の入力構文が不正です (22P02)` |

**「drops the fraction」は数値経路では正しい**（丸められる）。**しかしテキスト経路では拒否される。** どちらの経路も単位を持たない。備考を両方の経路を書く形に精密化した。分類（`lossy`）は変えない。

**被覆**：実列で測った組は **32組 → 38組**（96組中）。残る未測定は `lossy` 42組・`unrepresented` 16組の58組。

**検査**：`internal/driver/validationread/lossy_pairs_readers_test.go` が、数で書いた暦日を暦日の読み手が拒否すること・瞬間の数も拒否すること・整数をテキストの読み手が拒否すること・JSON の符号が引用符付きで返ることを固定する。反転すると落ちることを実測した。

**未確認**：`lossy` の残り42組と `unrepresented` 16組は実列で測っていない。Oracle の実データベースでの往復は環境にインスタンスが無く未実施。

## 7.21 `unrepresented` の16組を測り、「表せない」が語彙の限界であることを実測した（2026-12-09）

第 7.15 節の被覆を上げた。`unrepresented` 16組（`std.binary` 8組・`std.time` 8組）を測った。**この分類の主張は「TEI の閉じた保存語彙にその型が無い」であり、Provider が保持できないという主張ではない。** その区別を実測で確かめた。

### 7.21.1 Provider は保持できる

| 測ったこと（PostgreSQL 17.12 の実列） | 結果 |
| --- | --- |
| `bytea` 列に `'\x00410042ffff'` | **6バイトをそのまま保つ**（`00 41 00 42 ff ff`。NUL と `0xff` を含む） |
| `time` 列に `12:34:56`・`23:59:59.999999`・`00:00:00` | **すべてそのまま保つ** |

**つまり PostgreSQL は両方を保持できる。** 「表せない」は **TEI の語彙の限界**である。

### 7.21.2 TEI の語彙には無い

閉じた保存語彙は **8名**（`boolean`・`date`・`datetime-tz`・`decimal`・`int64`・`json`・`text`・`varchar`）。**binary も time-of-day も無い。** だから TEI のワークスペースは `bytea` や `time` の列を宣言できない。

### 7.21.3 読み手も戻さない

| 値 | 読み手の答え |
| --- | --- |
| バイト列（`bytea` 列が渡す `[]byte`） | テキストの読み手は**テキストとして描画**する（この測定では6バイトがそのまま文字列で戻った）。`any` の読み手は **`text`** と呼ぶ |
| `"12:34:56"` | 暦日の読み手は**拒否**する。テキストの読み手は綴りをそのまま返す |

**読み手の集合に「バイナリを返す読み手」も「時刻を返す読み手」も無い。** だからバイト列はテキストとして、時刻は綴りとして残り、**その型の意味は表されない**。

**備考は正確である**（「語彙に binary 型が無い」「語彙に time-of-day 型が無い」）。ただし**この記録は「Provider も保持できない」とは言っていない**——実測はその逆を示している。

**被覆**：実列で測った組は **38組 → 54組**（96組中）。残る未測定は `lossy` 42組のみ。

**検査**：`internal/typemapping/vocabulary_has_no_binary_test.go` が語彙が8名であり binary・time を含まないことを固定し（語彙が増えたら `unrepresented` の再測定を促して落ちる）、`internal/driver/validationread/unrepresented_pairs_readers_test.go` がバイト列がテキストとして描画されること・時刻の綴りを暦日の読み手が拒否することを固定する。

**未確認**：`lossy` の残り42組は実列で測っていない。**Oracle の実データベースでの往復**は環境にインスタンスが無く未実施。**バイト列がテキストとして「そのまま戻った」のはこの6バイトの観測であり、任意のバイト列で往復するとは言っていない。**

## 7.22 `lossy` の残り42組を測り、96組すべてを実列で測った（2026-12-09）

第 7.15 節の被覆を完了させた。`lossy` の残り42組を、**2つの行列**で測った。

### 7.22.1 第1行列：書いた値を列がどう扱うか

代表値を実列へ書き、列が保つ値を見た（10標準型 × 8保存型の全80欄）。42組についての結果:

- **30組は列自体が拒否する。** たとえば `true` を `date` 列へ → `22007`、`"A-42"` を `bigint` 列へ → `22P02`、`{"a":1}` を `numeric` 列へ → `22P02`。**「その型は別の型ではない」は、列が値を受けないことで示される。**
- **12組は列が保ち、読み手が拒否する。** たとえば `std.date` × `datetime-tz` は `2026-04-01 00:00:00+09` を保ち**暦日の読み手が拒否**する、`std.datetime` × `date` は `2026-04-01` を保ち拒否する、`std.datetime` × `text`/`varchar` は綴りを保ち拒否する。

### 7.22.2 第2行列：別の保存型の値が届いたとき読み手がどうするか

備考の多くは**読み手**の振る舞いを言っている（「0 を false として読むのではなく拒否する」「テキスト入力に非テキストの値を印刷せず拒否する」）。列の拒否だけではその主張を測れないので、**保存型が渡す形の値**（Go `bool`・`int64 0/1`・日付綴り・瞬間綴り・小数綴り・JSON バイト列・素のテキスト）を読み手へ渡した。

| 読み手 | 受け付ける | 拒否する |
| --- | --- | --- |
| `std.boolean` | Go `bool` だけ | **`int64 0` も `int64 1` も**、日付・瞬間・小数の綴り、JSON、素のテキスト（**0 を false とも true とも読まない**） |
| `std.date` | `YYYY-MM-DD` の綴りだけ | `bool`・`int64`・瞬間の綴り |
| `std.datetime` | **無い**（瞬間の読み手が存在しない） | 上記すべて |
| `std.decimal` | `int64`（0→0、1→1）と小数の綴り | `bool`・日付の綴り・瞬間の綴り・JSON・素のテキスト |
| `std.text`／`std.code` | **任意のテキスト**（日付・瞬間・小数の綴り、JSON バイト列も文字列として） | `bool`・`int64`（**印刷せず拒否する**） |

**備考はすべて実測と一致した。**`std.date` × `datetime-tz` の「瞬間の日は記録が持たない時差に依存する」は、列が真夜中+09 として保つことで、`std.datetime` × `date` の「日の列は時刻も時差も持たない」は、列が日だけを保ち読み手が拒否することで確かめられた。

### 7.22.3 精密にした（12件目）

`std.decimal` × `int64` の備考「an integer column **drops the fraction**」も、`std.money` × `int64`（第 7.20 節）と同じく**経路で振る舞いが違った**：数値は丸められ（`1234.5678`→1235）、**テキストの綴りは拒否される**（`"1234.5"`→`22P02`）。両方を書く形に精密化した。分類は変えない。

### 7.22.4 被覆は完了した

**96組すべてが実データベースの実列で測られた組になった。** 台帳（`measured_coverage_test.go`）が96項目を持ち、設計記録の「96組のうち 96組」と一致することを検査が確かめる。**未測定の組は無い。**

**検査**：`internal/driver/validationread/lossy_matrix_readers_test.go` が第2行列の5つの主張（真偽の読み手が `int64 0/1` を拒否する・暦日の読み手が数と瞬間を拒否する・瞬間の読み手が無い・数の読み手が非数を拒否する・テキストの読み手が非テキストを拒否する）を固定する。

**未確認**：**測ったのは「代表値1つ」での各組の振る舞いであり、任意の値での往復を主張しない。** **`lossy` の「失われ方」をどの単位で扱うか（どの程度の損失を許すか）は測定ではなく決定であり、未決である。** Oracle の実データベースでの往復は環境にインスタンスが無く未実施。

## 8. 次に名指しする変更

-1. ~~`citext` を `text` と読む写像の点検~~ **済（2026-12-07、第 7.10 節）**：`citext` は値を保つが**大文字小文字を無視して比較する**ので、`text` の保存の型を名乗るのをやめた。`bytea`・`money`・`char` と同じ形である。

0. ~~残る `exact` の主張を点検する~~ **済（2026-12-07、第 7.9 節）**：6つを実測した。`std.date`×`date`・`std.text`×`text`・`std.identifier`×`varchar`・`std.code`×`varchar`・`std.boolean`×`boolean` は一致。`std.datetime`×`datetime-tz` も瞬間としては保たれる（表示の時差だけ変わる）。**`char`・`bpchar` を `text` と読む写像が覆った**（`char(10)` は `'ab  '` を `'ab'` で戻し、末尾の空白を落とす）。`bytea`・`money` と同じ形に直した。

1. ~~`std.integer` を `decimal` で保存して `exact` と書いてよいかの確認~~ **済（2026-12-06、第 7.4 節）**：実 PostgreSQL 17.12 で、`decimal` 列は `1.5` を受けて `1.500` で保存し、`int8` 列は `1.5` を受けて**黙って `2` にする**ことを測った。読み手は `std.integer` を `std.decimal` と同じ数の種類として扱うので `1.5` は数のまま通る。したがって `int64`・`decimal` はどちらも `declared-convention` であり、**`int64` の `exact` は過大主張だった**（表を直した）。
2. **`tei type-storage` の応答を `tei commands` に載せるか**を D-1 契約（[#3414](https://github.com/hat47x/tei-platform/issues/3414)）で決める（`rule-constraint-plan` と同じ未決）。
3. ~~`readBack` の `unsupported` を使う側でどう扱うか~~ **境界を測って固定した（2026-12-06、第 7.7 節）**：読み手は `std.datetime` を暦日の入力として読む要求を、**値を見る前に**拒否する（「その属性は暦日として宣言されていない」）。真夜中の瞬間でも同じで、値の偶然で暦日になる道は無い。**残るのは Owner の判断**：規則の入力種別に瞬間を足すかどうか。足すと演算子の署名の語彙（決定 §3）が変わる。足す場合に要る5点は第 7.7 節に列挙した。
4. ~~提案から DDL 候補への接続~~ **測った（2026-12-07）**：`tei desired-schema` の DDL は `RealizationPolicy.PhysicalType` が決めており、`internal/typemapping` の対応表を経由して**いない**。ただし両者は一致している——PostgreSQL の 8 種はすべて対応表が知る物理型名であり、逆向きに読むと同じ保存の型へ戻る（`pg_catalog.int8` は対応表に `int8` として載る）。**第二の経路を作る必要は無い**。本当の差は Provider にある（第 7.13 節）。
5. ~~位取りを超える小数を、宣言の側で先に止めるか~~ **決めて実装した（2026-12-06）**：`validate` が `DECIMAL_WIDTH_ROUNDS_VALUES` の**警告**で名指しする。`varchar` の幅ずれ（`VARCHAR_WIDTH_CORRESPONDENCE`・`MAX_LENGTH_NOT_CARRIED_BY_STORAGE`）と同じ形にした。**エラーにはしない**：固定幅は遺産テーブル・Provider の上限・帳票の固定layoutなど正当な選択であり、DDL では Mapping が勝つ。警告が言うのは「その幅が丸め規則を導入したことを、宣言は言っていない」だけである。実測（第 7.5 節）が根拠。
6. **出荷物の28箇所をどうするか**（第 7.14 節）。出荷している 22 Workspace のうち 5 件が、表の提案と合計 28 箇所で食い違う（すべて `declared-convention`）。**宣言を提案に合わせるか、提案の側を変えるか、そのままにするかは決めていない**（著者の選択であり Owner の判断）。両方を測った記録は[全 Workspace の実測](../evidence/ALL_SHIPPED_WORKSPACES_DISAGREE_IN_28_PLACES_2026-12-08/README.md)にある。
7. **96組すべてを実データベースの列で測った**（第 7.15 節）。**残る作業は測定ではなく、測った結果の意味の整理である**（`lossy` の失われ方をどの単位で扱うか）。**`exact` 8組と `declared-convention` 24組は全数測った**ので、残るは `lossy`（48）と `unrepresented`（16）である。(`exact` の8組は全数測ったが、`lossy` と `declared-convention` は「条件が現実にどう働くか」を組ごとに測る必要がある。**次に測るなら `declared-convention` の組から**（表が「条件付きで意味を運ぶ」と言っているのに、条件の現実を確かめていないため）。
8. **瞬間の正準綴りを決めて書き込み時に正規化するか**（第 7.13 節）。SQLite へ `time.Time` を束縛すると Go の `String()` 形式が入り、同じ瞬間がゾーンごとに別の文字列になることを測った。**ただし SQLite の行の読み書きは製品に合成されていない**（第 9 節）ので、いま製品では起きていない。**合成するときに決めるべき事項であり、いま実装する必要は無い**と判断した（実装はしていない）。
9. **Oracle の実データベースでの往復**（第 7.13 節・第 10 節）。Oracle は `desired-schema -format json` で物理型を解決できるが、**実インスタンスがこの開発環境に無いため往復を測っていない**（Oracle のサービスも環境変数も無いことを確認した）。**測れる環境が要る。**
