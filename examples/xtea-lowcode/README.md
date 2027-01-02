# X-TEAローコード知見の受容例

X-TEAのローコード知見から受容した表現を、小さな作業領域で確認するための例です。設計は[受容アーキテクチャ](../../plan/design/XTEA_LOWCODE_RECEPTION_ARCHITECTURE_2026-11.md)、知識の出典は[知識目録](../../plan/research/XTEA_LOWCODE_KNOWLEDGE_INVENTORY_2026-11.md)、受容条件は[受容要件](../../requirements/XTEA_LOWCODE_RECEPTION_REQUIREMENTS_2026-11.md)を参照してください。

## 構成

- `semantic/sales/order.tei`: 受注・明細・支払、作成・削除・`submit_order`能力、`sales.month`期間、`sales.fiscal`暦（年度開始4月・週開始月曜・休日Data）、`sales.month`の20日締め、受注の候補キー、明細から受注への`on-delete cascade`、支払から受注への`on-delete restrict`とkey対応。
- `semantic/customer/customer.tei`: 顧客。
- `semantic/master/standard.tei`: 標準業務のData。休日、税率（適用期間の両端・端数処理）、為替（率の種類・会計年度・月順序）、採番（規則識別・桁・接頭辞・検査数字・桁あふれ）、利用者設定（設定の鍵・値・利用者）。属性は列名ではなく`role`で結合先を示す。
- `applications/order-entry/`: 一覧、単票、参照、見出し明細、command、hook、Package、作成・削除のcommand。
- `applications/order-entry/queries/`: 一覧の問い合わせとSQL。
- `databases/sales-core/`: 参照先データベース。

## 確認

```bash
go run ./cmd/tei validate -workspace examples/xtea-lowcode

# 上の一覧に `hook` とある宣言を、イベントとして読む。
# `order_entry.order_record` の `before-update` が、何を運ぶか（`produces`）・
# どの能力を介すか（`uses`）・何を読み決めるか（`reads`）を返す。
# channel・宛先・本文形式・配信確認は `not-derived` である。
go run ./cmd/tei event-envelope \
  -workspace examples/xtea-lowcode \
  -application order_entry

go run ./cmd/tei view \
  -workspace examples/xtea-lowcode \
  -application order_entry \
  -pattern order_entry.order_record \
  -format text

go run ./cmd/tei view \
  -workspace examples/xtea-lowcode \
  -application order_entry \
  -pattern order_entry.order_record \
  -command sales.submit_order \
  -input order=1001 \
  -format text

go run ./cmd/tei view \
  -workspace examples/xtea-lowcode \
  -application order_entry \
  -package order_entry.list_to_record \
  -format text
```

`validate`は3つの警告を返します（2026-12-09実測）。`UNBOUND_DATASOURCE`は、この例が環境へのデータベース束縛を持たないためです。`HEADER_DETAIL_PATTERN_BINDING_REQUIRED`は、`order_lines`のheader-detail Patternを読むために必要なContract Query bindingを、まだ書いていないためです。Patternは構造を述べ、bindingがその構造を実現するので、実現が無い間はエラーではなく警告になります（文が名指すのは、書くべきbindingです）。

`ON_DELETE_NOT_CARRIED_BY_STORAGE`は1件です。`databases/sales-core/persistence/`の写像は`sales.order_line.order`の外部キーに`on-delete cascade`を述べ、DDLは`ON DELETE CASCADE`句を出して実際に強制します（実PostgreSQLで確認済み）。一方、意味モデルの`sales.order.lines`は`preserve`を述べますが、**強制する外部キーはpreserveを運べません**——キーの存在検査は親の削除を拒否するのであって、参照する行を残すのではない。この警告はその不一致を名指すもので、cascadeとpreserveのどちらを例が本意とするかを書き手が決めるべき文を指しています。

**`covers sales.order.lines`のcoverage主張をこの例にも足すかどうか（2026-12-10実測と判断）**: coverage主張には、関係の保存宣言（`relation-storage`）と、Contract Query・SQL realization・binding・環境束縛が必要です。ただし**この例は`sales.order_line.order_id`を属性として持ち、同じ列を関係保存の成分としても主張できない**（検証が`INVALID_PERSISTENCE_RELATION_STORAGE`で拒む。実測）。参照ワークスペースは`order_id`を属性に持たず、組を関係のkeyだけで運ぶため、そちらでは成立します。寄せる場合は影響が4ファイルに及びます: 意味モデルから`orderId`属性を外し（`line-create` Patternのitem・inputと`create_line`のinputが消える）、写像から`order_id`列と外部キー宣言を外し、親の`relation lines`にキー対応を足す——しかし**外部キー宣言そのものが消える**ため、この例が実演している「宣言した`on-delete cascade`がDDLに運ばれDBで強制される」（`TestTheShippedExampleRunsDeclarationToDDLToWriteToReadToRowCheck`）が観測できなくなります。**判断: 寄せない。** この例の価値は「宣言したon-deleteが実DBで強制されることの実演」にあり、現在の形に依存します。coverage主張の`complete`は、書込み経路を持たない参照ワークスペースで届いています（main）。

### 期間の閉塞

`sales.month`は20日締めで、月を前半（`sales.month#1`）と後半（`sales.month#2`）に分けます。閉じた側を変更できるのは、訂正能力`sales.correct_order`だけです。どちらの側かは、業務日付`order_date`で決まります。

```bash
printf '{"sales.month#1":"closed","sales.month#2":"open"}' > /tmp/xtea-periods.json

go run ./cmd/tei view \
  -workspace examples/xtea-lowcode \
  -application order_entry \
  -pattern order_entry.order_create \
  -command sales.create_order \
  -input order_id=1001 -input status=open -input order_date=2026-12-09 \
  -execute \
  -period-state /tmp/xtea-periods.json \
  -format text
```

`COMMAND_PERIOD_CORRECTION_REQUIRED`で拒否されます。`order_date=2026-12-25`にすると開いた側なので通ります。

`sales.submit_order`は`order_date`の入力を持たないため、`-execute`は`COMMAND_PERIOD_SCOPE_UNKNOWN`で止まります。

## 範囲

- 表示・Command計画・Package投影の参照例です。
- 実データベース、実Provider、認可、receiptは含みません。
- `view -command -execute`は参照Executorを使うため、この例の`update`効果は記録済みデータがない状態では成功しません。応答の`committed`は参照用の取引Commit呼出し、`persisted`は常に`false`、`durability`は`none`です。
- 標準業務のDataは宣言と結合の例であり、税率・為替・採番の行データは含みません。`internal/taxrate`・`internal/currencyrate`・`internal/numbering`の`Resolve`で役割を解決するところまでを例で確かめられます。`view -application order_entry`は、宣言された標準業務Dataを`standardBusiness`（種別・Data・属性）として投影します。
- 受容判断は仮承認であり、最終採否は別途です。
## Studioで開く（任意）

Studioのサーバービルドから、この作業領域を読み取り専用で開けます。

```bash
cd cmd/tei-studio
CGO_ENABLED=0 go build -mod=readonly -tags server -o tei-studio-server .
./tei-studio-server -workspace ../../examples/xtea-lowcode -port 43123
```

別ターミナルで`http://127.0.0.1:43123/`を開きます。単票ビュー、Command計画、参照実行、Packageビューを確認できます。

Studioはloopback限定の読取り専用Hostであり、接続者認証・業務操作の認可・利用者間の分離を提供しません。詳細は[Studio README](../../cmd/tei-studio/README.md)を参照してください。
server buildと`/health`の確認記録は[Studioサーバー起動確認](../../plan/evidence/XTEA_LOWCODE_EXAMPLE_STUDIO_SMOKE_2026-11.md)にあります。画面表示・Wails RPC・Desktop WebViewは未確認です。



