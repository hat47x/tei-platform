# 公開ショップのカタログ（shop-catalog）

`examples/shop-catalog` は、**公開カタログ**という业务的アプリケーションである。参照Workspace（受注入力）と
在庫台帳に続く、业务アプリケーションの例である。

客が商品一覧を見る場面を表す。_ECサイトや一般公開Webサイトの入口に当たる。_

## 節の索引

各節はこの文書の一番上の見出しです。

- [業務](#業務)
- [規則](#規則)
- [一覧（browse）](#一覧browse)
- [物理](#物理)
- [受入](#受入)
- [注文の確定（shop.order.submit）](#注文の確定shopordersubmit)
- [注文履歴の一覧（shop.order.history）](#注文履歴の一覧shoporderhistory)
- [商品の単票照会（shop_catalog.product_detail）](#商品の単票照会shop_catalogproduct_detail)
- [一覧の頁送り（after と page_size）](#一覧の頁送りafter-と-page_size)
- [在庫の有無の告知（orderable）](#在庫の有無の告知orderable)
- [商品名の検索（q）](#商品名の検索q)
- [分類の一覧（categories）](#分類の一覧categories)
- [注文明細の規則の例表（order-rules）](#注文明細の規則の例表order-rules)
- [確かめていないこと（この例で分かること）](#確かめていないことこの例で分かること)
- [設計資産の読み順](#設計資産の読み順)

## 業務

- 商品 `Product` は、商品コード・名称・価格・在庫・分類を持つ。
- 掲載しています（`listed`）商品だけが一覧に出る。**掲載でない商品は公開しない。**
- 一覧は分類で絞れる。分類を渡さなければ「絞りなし」になる（省略できる入力 `optional`）。
- 価格は0以上、在庫は0以上でなければならない。0は有效な値である（0円・品切れ）。

## 規則

| 規則 | 意味 | 判定の単位 |
| --- | --- | --- |
| `shop.product.price_non_negative` | 価格は0以上 | 行 |
| `shop.product.stock_non_negative` | 在庫は0以上 | 行 |

どちらも宣言した Operator `shop.non_negative` と、その実装 `tei.number.non-negative` の選択で表す。
`positive` は「0より大きい」であり、価格0 synapseも在庫0も不成立にしてしまうため使わない。

## 一覧（browse）

| Pattern | 読むもの | 入力 |
| --- | --- | --- |
| `shop_catalog.catalog` | 掲載中の商品 | `category`（`std.identifier`、省略可。渡さなければ絞りなし） |

一覧の応答は **行だけ**ではなく、**Queryが選んだ列**も持つ（`columns`）。商品コード・名称・価格・在庫が
画面に出ることを、受入で確認する。

## 物理

`shop_core` データベースの `public.products` 一表。

| 列 | 型 | 備考 |
| --- | --- | --- |
| `product_id` | bigint | 主キー |
| `code` | varchar | 商品コード（一意） |
| `name` | varchar | 商品名 |
| `price` | numeric | 価格 |
| `stock` | bigint | 在庫数 |
| `category` | varchar | 分類 |
| `listed` | boolean | 掲載中か |

## 受入

`testdata/shop-catalog/` の Seed と独立 Expected を使う。

- `cmd/tei/shop_catalog_pg_test.go` が、使い捨てPostgreSQLに `desired-schema` のDDLとSeedを入れ、
  `tei view -environment` の一覧をJSONとHTMLで読み、**掲載中の商品だけ**・**分類別の絞り**・
  **行ごとの規則の答え**・**画面に出る列の値**を照合する。独立ExpectedはSeedとQueryのSQLから手で決めた。
- DSN未設定ならSKIPする。**SKIPは成功ではない。**

### 手元で実行する

1. **捨ててよいPostgreSQLのデータベースを一つ**。名前は `tei_shop_catalog_e2e`。
2. `TEI_VIEW_PG_DSN` にその接続文字列。
3. `TEI_VIEW_PG_CONFIRM_ISOLATED` に**同じデータベース名**。

```sh
export TEI_VIEW_PG_DSN='postgres://tei:<password>@localhost:5432/tei_shop_catalog_e2e?sslmode=disable'
export TEI_VIEW_PG_CONFIRM_ISOLATED='tei_shop_catalog_e2e'
go test ./cmd/tei -run '^TestShopCatalogReadsRealPostgresThroughTheProductCLI$' -count=1 -v
```

## 注文の確定（shop.order.submit）

客が商品を買う操作を、capability `shop.order.submit` として宣言した。

- 結末は `submitted` と `refused`。効果は `shop.order` の **create**。
- 明細の数量は正である（`shop.order.quantity_positive`）。
- 参照実行（`tei view -command -execute`）は、計画が整い、参照executorの確定を
  報告する。ただし **保存はしない**（`persisted:false`・`persistence:not-applicable`・
  `durability:none`）。実DBへの書込みは、effect-commit 境界（`internal/security/effectcommit`
  とそのPostgreSQL参照アダプタ）を通す別の段であり、この例はまだ主張しない。
- 受入は `cmd/tei/shop_order_submit_test.go` が、宣言から導出される計画（capability・
  結末・効果・入力の不足）と、参照実行の応答を独立Expectedで照合する。

## 注文履歴の一覧（shop.order.history）

客が置いた注文を振り返る一覧を足した。各注文と、明細から SQL 側で集計した
件数と合計額を、注文時刻の新しい順に返す。

- `since` は省略できる入力（optional）である。渡さなければ「時刻で絞らない」。
  渡すときは、その時刻以降の注文だけになる。
- 明細の集計は SQL 側で評価する（採用済みの方針）。行の重複を起こす結合は無い。
- 受入は `cmd/tei/shop_order_history_pg_test.go` が、Seed から手で決めた
  行（注文番号・件数・合計）と、省略の有無両方の並び順を独立Expectedで照合する。
- PostgreSQL は、比較だけに使われる NULL の parameter の型を推定できないため、
  このQueryのSQLは `CAST(:since AS timestamptz)` と書く。**CAST は省略できる
  入力を使う Query の作法の一部である。**

## 商品の単票照会（shop_catalog.product_detail）

客が一覧から選んだ商品を、商品コードで1つ読む照会を足した。

- 掲載されている商品だけを返す。非掲載の商品は、一覧と同じく単票でも
  見せない（客が URL を直打ちしても読めない）。
- 受入は `cmd/tei/shop_product_detail_pg_test.go` が、Seed から手で決めた
  商品（P-101：価格1200・在庫3・DRINK）を照合し、非掲載の P-104 と
  知らないコード P-999 が **0行** になることを確かめる。
- Query が読まない属性（`listed`）は、応答の fields に **not-fetched** の
  印付きで現れる。値として無いのではなく、読んでいないことを区別する印である。

## 一覧の頁送り（after と page_size）

一覧の頁送りを、Queryの入力として足した。

- `after` は前の頁で最後に見えた商品コードであり、渡すとそのコードの
  **次から**を読む（コード順の頁送りを安定させる等しくない比較）。
- `page_size` は1頁の行数であり、渡さなければ全行を返す（LIMIT なし）。
- どちらも省略できる入力（optional）であり、既存の「分類を渡さなければ
  絞りなし」の意味論と同じである。
- 受入は `cmd/tei/shop_catalog_pager_pg_test.go` が、2行の頁・続きの頁・
  頁送りの全体（どのコードも二度出ない）を独立Expectedで照合する。
- LIMIT に省略できる入力を渡すときは、`LIMIT (SELECT CAST(:page_size AS bigint))`
  と書く（値が NULL のとき PostgreSQL は全行を返す。単独の `LIMIT :page_size`
  では NULL の型が推定できない）。

## 在庫の有無の告知（orderable）

客が注文できるかの告知を、一覧と単票の両方に足した。

- `orderable` は在庫が正かどうかを SQL 側で読む（採用済みの方針）。
  **保存する列ではなく、読むときに SQL が作る値**である（persistence mapping
  には置かない）。
- 在庫 0 の商品（P-102）は、一覧には出るが注文できない、と告知される。
  非掲載の商品（P-104）は一覧にも単票にも出ないので、告知も出ない。
- 受入は `cmd/tei/shop_catalog_orderable_pg_test.go` が、在庫あり・在庫なし・
  一覧の全行の告知を独立Expectedで照合する。
- 応答の fields に真偽値（`true`/`false`）が現れる。読まない属性の
  not-fetched とは別のものである。

## 商品名の検索（q）

名前の一部で商品を探す入力を、一覧に足した。

- `q` は商品名の部分一致である。大文字小文字を同一視する（ILIKE）。
- `%` と `_` は SQL の LIKE が持つまさにそのパターンとして読む。
  QueryのSQLは呼び出し側が書いたパターンを SQL に渡す（解釈し直さない）。
- `q` は省略できる入力（optional）であり、渡さなければ「絞りなし」。
  空文字も「絞りなし」として読まれる。
- 受入は `cmd/tei/shop_catalog_search_pg_test.go` が、名前に含まれる語・
  含まれない語・分類との重ねがけ・空の語を独立Expectedで照合する。
- 検索語の型は `std.identifier` である。CLI が束縛できる標準型の種類は
  現状この3種（identifier・integer・日付時刻）であり、自由なテキストは
  この型で渡す。

## 分類の一覧（categories）

一覧の絞り込みで客が選べる値の選択肢を、分類の一覧として足した。

- 掲載されている商品が持つ分類を、重複なく、分類名順に返す。
  非掲載の商品の分類は選択肢に現れない。
- browse 読み取りは行を一意に並べるため、各行が商品の鍵を持つ必要がある。
  分類ごとに最小の商品番号をその行の鍵にする（`min(product_id)` と
  `GROUP BY category`）。**鍵なしの DISTINCT は browse 読み取りでは
  返せない**（Contract Query が鍵の属性を要求する）。
- 受入は `cmd/tei/shop_category_list_pg_test.go` が、DRINK と STATIONERY の
  2行が名前順で出ることを独立Expectedで照合する。

## 注文明細の規則の例表（order-rules）

注文の確定（#7400）に伴う規則の上承りを、例表で束ねた
（`semantic/shop/order-rules.tei.md`）。

- 数量は正である（1個から）。0や負の個数の明細は受け付けない。
- 空の数量は **undecided** になる。満たされないと決めるには、別の規則が
  要る。これは規則の例表の最後の行が固定する。
- `tei validate` は例表の各行の答えを、宣言した規則の判定と照合する。
  例表の答えが宣言と違えば受理しない。

## 確かめていないこと（この例で分かること）

- **「絞りなし」は入力の省略（`optional`）で表す。** Queryの入力に `optional` を書くと、
  呼び出し側が渡さなかった入力はSQL NULLとして束縛され、Query自身のSQLが
  「値が無いこと」の意味（`:category IS NULL` は絞りなし）を決める。既定値は
  SQLに書く（native SQLが正本であるため、別の既定値の宣言は作らない）。
  以前はこの宣言が無く、分類 `ALL` を「絞りなし」の値として置くしかなかった。
- **会員本人に限定した一覧ではない。** 公開カタログは誰でも読める。主体で絞る読み取りの境界は
  別の項（標準Web APIの担当）で決める。
- **合计金額（数量×単価の和）は、この例には無い。** 導出値の集約はSQL側で評価する方針が採用済みだが、
  この例は集約の規則を扱わない。
- 注文の確定、カート、在庫の引当は、この例には無い。
- 実ブラウザでの目視確認はしていない。HTMLの内容（列名と値）是文字列で照合しているだけである。

<!-- project-index:start -->
## 設計資産の読み順

- [商品と受注](semantic/shop/index.tei.md) — 商品と受注の記録の形、および価格と受注について述べる二つの規則。（読み順 1）
  - 最初に読む: [semantic/shop/product.tei](semantic/shop/product.tei)
  - 最初に読む: [semantic/shop/order.tei](semantic/shop/order.tei)
  - 最初に読む: [semantic/shop/catalog-rules.tei.md](semantic/shop/catalog-rules.tei.md)
  - 最初に読む: [semantic/shop/order-rules.tei.md](semantic/shop/order-rules.tei.md)
<!-- project-index:end -->
