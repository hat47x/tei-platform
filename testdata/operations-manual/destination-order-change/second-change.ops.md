---
manual: destination-order-change-second-change
title: 受注の一変更（二回目）の運用手順
application: order_entry
status: current
verified-by: repository-test
verified-at: 2026-12-09
---

# 受注の一変更（二回目）の運用手順

[二回目の変更](../../../docs/second-change.md)を、運用手順書として読める形にしたものである。初回の手順が足した`sales.order_line.unit_price_positive`を、宣言Operatorと実装選択による「負でない」規則へ書き換える。この文書は運用の知識資産であり、TEIの意味の正本ではない。

## 書き換え前の答えを読む

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| read-before-lines | manual:run-tei-view-order-lines | - | 受注1001の明細を`tei view -environment`で読む |
| check-before-price | rule:sales.order_line.unit_price_positive | - | 単価0の明細が`not-satisfied`になる |
```

初回の手順を終えた作業領域を使う。`manual:`の結果を、下の`note`と「手順書のどこから」で読み解く。

## 規則と例を書き換える

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| rewrite-rule-document | manual:replace-unit-price-document | - | `edit/rewrite-unit-price.tei.md`へ差し替える |
| rewrite-registration | manual:rewrite-application-registration | - | `uses validation`の行を1行だけ書き換える |
| select-implementation | manual:add-implementation-selection | - | `tei.workspace.yaml`へ`sales.non_negative`の実装選択を足す |
| validate-after-edit | manual:run-tei-validate | - | 作業領域が`ok`で通る |
```

書き換えは3ファイルで、すべて既存Sourceの書換えである。新しいファイルは作らない。

## 書き換え後の答えを読む

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| read-after-lines | manual:run-tei-view-order-lines | - | 同じ受注1001を読み直す |
| check-after-price | rule:sales.order_line.unit_price_non_negative | - | 単価0の明細が`satisfied`になる |
```

`check-after-price`が名指す規則は、この手順で作る規則であり、**比較に使う`reference/workspace`には宣言されていない**。したがって`manual-to-design`は`unresolved-rule`を返す。それは手順書の誤記ではなく、**書換えの対象そのもの**である（下の「結果の読み方」を参照）。

## Webの画面で同じ答えを見る

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| open-form | screen:custom-submit | - | 出荷Webの`/custom-submit`を実Chromeで開く |
| submit-row | ui:selected-row | - | `Selected row`に`0`（受注1001）を入れて送信する |
```

画面の`completed`やHTTP 200を、DBへの確定の証拠と解釈しない。

## 結果の読み方

- `manual-to-design`の`unresolved-rule`のうち、`sales.order_line.unit_price_non_negative`は**書換えの対象**であり、更新の候補点である。手順書の欠陥でも、設計の漏れでもない。
- `manual-gap`は、`order_entry`の操作のうちどの手順も扱っていないものを並べる。更新の候補点であり、欠陥判定ではない。
- この手順書の安全な正本は[`docs/second-change.md`](../../../docs/second-change.md)と実行可能な試験であり、この資産は読取り専用の突き合わせにだけ使う。
