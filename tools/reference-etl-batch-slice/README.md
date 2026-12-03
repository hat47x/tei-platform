# reference-etl-batch-slice: 副作用のない決定論的Batch（#4410 / W1・W2・W3・W5）

[ETL・Batch設計](../..//plan/design/ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md)の§12「最初の縦断実装」と§14のW1・W2・W3・W5を、**参照実装**として一つに通したものです。固定した小さなTSVを型付きで読み、Filter→Convert→Aggregateを実行し、決定的な出力ファイルと`run.json`・`manifest.json`を書きます。**DB書込み・外部API呼出し・メッセージ送出は行いません。**

このパッケージは**製品パッケージではありません**。ここでのPASSは、製品CLIの受理・業務意味の受理・本番の完全性を意味しません。

## 何を作らないか

- 第二のReader型・第二の型システム（読み取りは`encoding/csv`と`semantic.Data`/`Attribute`の宣言に照合）
- 第二の演算子DSL・第二の集計エンジン（Filter/Convert/Aggregateはこのパッケージの3段に固定）
- 第二のJournal形式（`internal/runlog.File`をそのまま使う）
- 第二のManifest正本（`internal/artifact.NewManifest`の規則を写し、`artifact.NewManifest`が要求するRule/Generatorを持たない出力は`Manifest`の同形値で表す）

## 入力（W1）

`examples/etl-first-slice/input/orders.tsv`（固定・合成データ）。

| 列 | 型宣言 | 規則 |
| --- | --- | --- |
| `order_id` | `std.identifier` | 各行必須・重複は業務キーの重複として拒否 |
| `customer` | `std.identifier` | 集計のGroup Key。空は`rejected` |
| `status` | `std.code` | `accepted`だけをFilterで通す。大文字小文字は区別する |
| `quantity` | `std.integer` | 整数。負値は受け取るが集計では隠さない |
| `unit_price` | `std.decimal` | 十進数。指数表記は拒否 |
| `currency` | `std.code` | `JPY`/`USD`/`EUR`。未宣言は`rejected`（0円へ置換しない） |

**空文字とNULLと未取得を区別します。** TSVの空セルは「値なし（NULL）」として読み、型検査はせず、行の結果を`undecided`にします。空文字列の値はTSVでは表現できないため、`""`とNULLを同じに扱いません。取得できなかった行（Reader失敗）は「0件の成功」ではなく`unavailable`として返します（N-11）。

読取結果は件数だけでなく、**完全性（`complete`/`partial`/`unavailable`）・順序保証（`source-order`）・Source Revision（TSVバイトのSHA-256）**を持ちます。重複・型不一致などを検出した行は、**行番号と理由コードだけ**を残し、セルの値を持ちません。

### 変換表も宣言データです

変換表はGoの定数ではなく、`examples/etl-first-slice/input/rates.tsv`を`etl.rate_row`の宣言から読む**別の入力**です。設計§W1が要求する三つを、Goのソースに埋めずに入力の側で満たすためです。

| 要求 | 充足 |
| --- | --- |
| 変換表の版 | `ratesVersion`は表のバイトと内容から計算する |
| Source digest | `rateSourceRevision`は表のバイトのSHA-256 |
| 業務基準期 | `ratePeriod`（`2026/4`）は**実行の入力**であり、実行時刻から推測しない |

基準期が別の期にある通貨は、その期の値を勝手に代用せず`rate-period`として拒否します。未宣言通貨も0円にはしません。

## 変換（W2）

- **Filter**: `status == "accepted"`。NULLの`status`は三値論理で`undecided`とし、**黙って除外しません**。集計には入れず、行の理由として残します。
- **Convert**: `unit_price`を宣言した変換表でJPYへ直します。変換不能値（未宣言通貨・基準期なしの通貨・不正型）は0や空文字へ置換せず、**拒否**します。
- **Aggregate**: `customer`ごとの`quantity`合計と`amount`合計。**金額は十進固定小数点（scale 3）**で計算し、丸めは最後に一度だけ行います。合計の精度・丸めの時点を出力に宣言します。

落とせない変換は`unsupported`として返します（`unsupported`を成功に丸めない）。

## 出力（W3）

- `order-summary.tsv`: 列順`customer, quantity, amount_jpy`、LF改行、金額はscale 3の十進文字列。内容で決定的。
- `run.json`: runKey・attempt・fenceEpoch・段ごとの状態・件数・出所（入力digest・変換表版）・実行版。試行ごとに変わりうる。
- `manifest.json`: 出力ファイルのSHA-256・member集合・入力Revision。

書き込みは**一時領域へ書いてから最後に公開**し、途中失敗で公開領域へ部分ファイルを残しません。同名の別内容は拒否します。

## 二入口（W5）

同じ関数を直接Go実行（`go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice`）と、CLIの候補入口（`tei batch`、**未採用の候補名**）から呼びます。二入口の比較は五つの列を別々に記録します。

| 比較列 | 直接Go実行 | CLI実行 |
| --- | --- | --- |
| Input | 入力TSVのdigest | 同じdigest |
| Expected | 独立に用意した期待出力 | 同じ期待出力 |
| 実Output | 出力TSVのdigest | 同じdigest |
| 生成Artifact | memberごとのdigest | 同じData output digest。Manifest全体のbyte一致は要求しない |
| 実行版 | 関数を含むBinaryの版 | `cliBuildIdentity` |

**出力digestの一致は、意味の受理でも業務確定でもありません。**

## 実行

```text
go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice \
  -workspace examples/etl-first-slice/workspace \
  -input examples/etl-first-slice/input/orders.tsv \
  -rates examples/etl-first-slice/input/rates.tsv \
  -rate-fiscal-year 2026 -rate-month 4 -rate-base-currency JPY \
  -out <dir> \
  -expected examples/etl-first-slice/expected/order-summary.tsv
```

`-rates`と基準期の三つは必須です。変換表無しの実行を既定にしません。

**`-workspace` は例の作業領域を指します。** 以前ここは `reference/workspace` と書かれていましたが、その作業領域は `etl.order_row` を宣言していないため `Data "etl.order_row" is not defined` で失敗します。読み取る意味は例の作業領域にあります。

```text
go test ./tools/reference-etl-batch-slice -count=1
```

## この版で未実施のこと

- 実DB・REST/OData・メッセージからの取得（`#2622`/`#2542`/`#1656`）
- チャンク・ストリーミング・差分・増分（設計§5の比較のみ）
- 再開・回復・外部Effect（W7、`#4411`）
- EKI・既存Hostへの委任（W8、`#4194`）
- CLIサブコマンド名の正式採用（O-02はOwner判断。候補名`batch`は`acceptedCommands`へ入れない）
- Consumerによる実読取・Pin・複数memberの原子的公開（`#2604`）

## 独立Expected

`examples/etl-first-slice/expected/`の期待値は**実装出力から生成していません**。手計算で固定し、実装がそれに一致することを`expected_test.go`が検査します。負例はN-01・N-02・N-04（入力切断部分）・N-08・N-11を対象にします。
