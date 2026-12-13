---
manual: destination-order-change-first-change
title: 受注の一変更（初回）の運用手順
application: order_entry
status: current
verified-by: repository-test
verified-at: 2026-12-13
---

# 受注の一変更（初回）の運用手順

[初回の変更](../../../docs/first-change.md)を、運用手順書として読める形にしたものである。参照用の作業領域の写しに、単価が正であるという規則を一つ足し、明細の答えが増えることを確かめる。二回目の手順書（`second-change.ops.md`）と対であり、初回が作る規則と二回目が書き換える規則は別である。この文書は運用の知識資産であり、TEIの意味の正本ではない。

## 表を作り、明細を入れる

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| seed-order-lines | manual:create-tables-and-seed | - | 保存の定義からDDLを出し、受注3件と明細5行を一つのトランザクションで入れる |
```

受注1001に3行、1002に2行が入り、1003は0行である。ここで失敗したら、次の段へ進まずに原因を確認する。

## 作業領域の写しを作る

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| copy-workspace | manual:copy-reference-workspace | - | `reference/workspace`を新しい一時ディレクトリへ写す。参照用は変えない |
```

写しの作成に失敗したら、写しの指定を解除して新しい写しを作り直す。

## 明細を読み、規則の答えを見る

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| read-before-lines | manual:run-tei-view-order-lines | - | 受注1001の明細を`tei view -environment`で読む |
| check-before-quantity | rule:sales.order_line.quantity_positive | - | 数量0の明細が`not-satisfied`になる |
| check-before-unique | rule:sales.order.lines.line_number_unique | - | 明細番号が重なっている受注1001は`not-satisfied`。0行の受注1003は`satisfied` |
```

この段の二つの規則は、参照用の作業領域にすでに宣言されている。したがって`manual-to-design`は未解決を返さない。**未解決が出るのは、初回がこれから作る規則だけ**である。

受注1003で`satisfied`になるのは、明細が0行で反例が無いためであり、データを確かめた結果ではない。`rows`が0行であることを一緒に読む。

## 規則を一つ足す

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| confirm-authoring-language | manual:confirm-authoring-language | - | 写しが`tei.authoring/v1`を宣言していればそのまま使う。欠けていれば足す |
| add-rule-document | manual:add-unit-price-rule-document | - | `edit/unit-price.tei.md`を`semantic/sales/unit-price.tei.md`へ置く |
| add-registration | manual:add-application-registration | - | `uses validation`の行を1行だけ足す。登録先が0件・2件なら三つのSourceに触らずに止まる |
```

この段で初めて、作業領域に新しい意味が入る。編集は`.next`に作ってから入れ替え、失敗したら元のSourceを上書きしない。

## 確かめて、読み直す

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| validate-after-edit | manual:run-tei-validate | - | 写しが`ok`で通る |
| read-after-lines | manual:run-tei-view-order-lines | - | 手順2と同じ受注1001を読み直す |
| check-after-price | rule:sales.order_line.unit_price_positive | - | 単価0の明細にこの規則の答えが増え、`not-satisfied`になる |
```

`check-after-price`が名指す規則は、**この手順が作る規則であり、比較に使う`reference/workspace`には宣言されていない**。したがって`manual-to-design`は`unresolved-rule`を返す。それは手順書の誤記ではなく、**追加の対象そのもの**である（下の「結果の読み方」を参照）。

## Webの画面で同じ答えを見る

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| build-generated-web | manual:build-generated-web | - | 写しから`tei target -reader -build`で生成する |
| verify-generated-binary | manual:verify-generated-binary | - | `binaryDigest`と実行ファイルのSHA-256を照合する。不一致なら起動しない |
| start-generated-web | manual:start-generated-web | - | 検証用DBとループバックで生成アプリを起動する |
| check-generated-1001 | screen:generated-order-reader | - | 受注1001。数量0の行は数量規則だけが不成立、単価0の行は単価規則だけが不成立 |
| check-generated-1002 | screen:generated-order-reader | - | 受注1002。2行とも両方の規則が成立 |
| check-generated-1003 | screen:generated-order-reader | - | 受注1003。`No rows.`を確認。全件性の証明とはしない |
```

確認後は生成アプリを止める。画面が示すのは取得した行の判定だけで、全件取得や明細番号の一意性を保証しない。

## 補足　参照フォームで認証と一意性を確かめる

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| open-form | screen:custom-submit | - | 出荷Webの`/custom-submit`を実Chromeで開く |
| submit-row | ui:selected-row | - | `Selected row`に`0`（受注1001）を入れて送信する |
```

この画面は手書きのReferenceフォームであり、TEIが生成した画面ではない。画面の`completed`やHTTP 200を、DBへの確定の証拠と解釈しない。

## CLIのコマンドだけで移行を適用する

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| generate-migration-version | manual:plan-migration-version | - | 空の検証DBの観測から差分計画を作り、宣言版を書く |
| apply-migration-version | manual:apply-migration-version | - | 表示で確認してから`-apply`で適用し、版の履歴を読む |
```

この段はPOSIXシェル用であり、手順0で作った表があるDBとは別の、空の検証DBを使う。

## 結果の読み方

- `manual-to-design`の`unresolved-rule`のうち、`sales.order_line.unit_price_positive`は**追加の対象**であり、更新の候補点である。手順書の欠陥でも、設計の漏れでもない。
- 二回目の手順書では、同じ位置の未解決が`sales.order_line.unit_price_non_negative`になる。初回後・二回目後で入れ替わることは`internal/opsmanual/change_manual_test.go`が固定する。
- `manual-gap`は、`order_entry`の操作のうちどの手順も扱っていないものを並べる。更新の候補点であり、欠陥判定ではない。
- この手順書の安全な正本は[`docs/first-change.md`](../../../docs/first-change.md)と実行可能な試験であり、この資産は読取り専用の突き合わせにだけ使う。
