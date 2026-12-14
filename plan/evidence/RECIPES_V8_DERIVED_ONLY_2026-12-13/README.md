# 規則v8（宣言だけの操作を carried に数えない）の実 CLI 記録（2026-12-13）

- 対象: 標準Recipeの構成状態投影（[設計](../../../plan/design/STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md)）
- 位置づけ: **実行記録と実測**。規則v7 の raw は書き換えず、v8 の読みを別の記録として残す。語彙を削る判断はしない。
- 実行環境: Windows、実CLI（`go build ./cmd/tei` した実行物の `tei recipes`）、規則 v8。
- 生データ: `raw/`（`case-b`・`case-f`・`case-g2` の v8 出力と、shipped 6 Workspace の v8 出力）

## 1. 何を確かめたか

規則v8 は、`operations`/`operationIds` と `state` を **carried（`origin` が `derived` または `overridden`）だけ**で作る。`origin=declared` の操作は `declarations` と `gaps` に残り、数えない。これにより、v7 で「宣言だけの操作」を数えて `usable`/`partial` と読んでいた組が、v8 で `partial`/`blocked` に変わる。

v7 の条件（[閉じた語彙の実測](../RECIPES_VOCABULARY_COVERAGE_2026-12-12/README.md)）と同じ写しを作り、v8 で採取し直した。写しは `reference/workspace` の複製に次の宣言変更を加えたもので、raw は v7 と同様に**変更後の出力だけ**を残す。

| ケース | 写しへの変更 |
| --- | --- |
| `case-b` | `master_data.customer` の persistence mapping を足す（**primary-key なし**） |
| `case-f` | `master_data.customer` の persistence mapping を足す（primary-key あり）＋ `order_entry` の `master` 別名を `access write` にする |
| `case-g2` | `case-f` の変更のうち primary-key を外す（**keyless mapping ＋ 書き込み専用別名**） |

## 2. 予測と実測

予測は v7 の raw から「宣言だけの操作」を引いて手で書いた。#8608 の着手時に示された予測と、v8 の実 CLI 応答を照合する。

| ケース | v7（旧 raw） | v8 予測 | v8 実測 | 一致 |
| --- | --- | --- | --- | --- |
| `case-b` | operations 12・usable 4・partial 0・blocked 0 | operations 10・usable 2・partial 2・blocked 0 | **operations 10・usable 2・partial 2・blocked 0** | 一致 |
| `case-f` | operations 13・usable 3・partial 1・blocked 0 | operations 12・usable 3・partial 1・blocked 0 | **operations 12・usable 3・partial 1・blocked 0** | 一致 |
| `case-g2` | operations 11・usable 3・partial 1・blocked 0 | operations 9・usable 2・partial 1・blocked 1 | **operations 9・usable 2・partial 1・blocked 1** | 一致 |

`compositions` 4・`unreached` 1・`proposals` 1・`replacements`・`conflicts` は、3ケースとも v7 と v8 で同じである（変えたのは carried の数え方だけで、宣言の写しは変えていない）。

v8 で観測した組（`raw/case-*-v8.json`）:

- `case-b`: `order_entry/customer.customer` = `partial`（`list` のみ）、`repair_intake/customer.customer` = `partial`（`list` のみ）。v7 では宣言だけの `read` を数えて `usable` と読んでいた。
- `case-f`: `order_entry/customer.customer` = `partial`（`create`・`update`）、`repair_intake/customer.customer` = `usable`（`list`・`read`、どちらも derived）。v7 の `read` は宣言だけだったので数えない。
- `case-g2`: `order_entry/customer.customer` = **`blocked`**（carried 0）、`repair_intake/customer.customer` = `partial`（`list` のみ）。v7 では宣言だけの `read` を数えて `partial` と読んでいた。

## 3. shipped の Workspace は変わらない

shipped 6 Workspace（`reference/workspace`・`examples/stock-ledger`・`examples/shop-catalog`・`examples/xtea-lowcode`・`examples/regulation-governance`・`examples/first-capability-effect`）の v8 応答は、v7 の raw と **`summary` が一致**した（`raw/*-v8.json`）。shipped の組は carried だけで状態が決まっており、宣言だけの操作に依存していない。

## 4. v7 の README にあった誤った読み（この記録での訂正）

v7 の記録（[閉じた語彙の実測](../RECIPES_VOCABULARY_COVERAGE_2026-12-12/README.md)）には、raw からは言えない読みが三つあった。raw は書き換えず、ここで区別する。

1. **「`case-g2` の `read` が導出されている」**: raw では `order_entry/customer.customer` の `read` は**宣言だけ**（`gaps` に「declared pattern ... has no derived read operation」）。v8 では carried 0 なので `blocked` になる。
2. **「`blocked` は実宣言から届かない」**: v7 の raw だけからは届かなかった。v8 は carried だけを数えるため、**keyless mapping ＋ 書き込み専用別名**（`case-g2`）で `blocked` に届く。
3. **「`case-f` の対象は `sales.order_line`」**: raw の対象は **`customer.customer`** である（`case-f` の組は `order_entry/customer.customer` が `partial`）。

## 5. この記録が示さないこと

- 実行許可・実Provider・実DB・実画面・Ownerの意味受理。ここで測ったのは宣言を読む投影の応答だけである。
- 写しの表名・列名は合成であり、実DBにその表があることの証明ではない。
- リポジトリ外の Workspace が宣言だけの操作に依存しているか。v8 で状態が変わるのは、その依存がある組に限られる。
