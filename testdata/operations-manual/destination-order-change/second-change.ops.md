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
| rewrite-rule-document | manual:replace-unit-price-document | - | 初回手順で作った使い捨ての作業領域に限り、`edit/rewrite-unit-price.tei.md`へ差し替える。通常の案件は規則と例の箇所だけ編集し、Gitの差分を確認する（`docs/second-change.md` §1） |
| rewrite-registration | manual:rewrite-application-registration | - | `uses validation`の行を1行だけ書き換える |
| select-implementation | manual:add-implementation-selection | - | `tei.workspace.yaml`へ`sales.non_negative`の実装選択を足す |
| validate-after-edit | manual:run-tei-validate | - | 作業領域が`ok`で通る |
```

書き換えは3ファイルで、すべて既存Sourceの書換えである。新しいSourceは作らない。

入れ替えの準備中に失敗した場合は元の3ファイルを変更しない。入れ替えが始まってから失敗した場合は一部だけ書き換わっている可能性があるため、手順を止め、初回手順1〜4で新しいWorkspaceを用意してからやり直す（同じ検証用DBを使い、手順0を繰り返さない）。自動再試行や3ファイルの一括変更は保証しない。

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
| build-generated-web | manual:build-generated-web | - | 書き換え後のWorkspaceから `tei target -reader -build` で生成する |
| verify-generated-binary | manual:verify-generated-binary | - | `binaryDigest` と実行ファイルのSHA-256を照合する。不一致なら起動しない |
| start-generated-web | manual:start-generated-web | - | 検証用DBとループバックで生成アプリを起動し、`serving on` のアドレスと動作の継続を確認する。エラー終了なら画面確認へ進まない。ポート変更時はURLも合わせる |
| check-generated-1001 | screen:generated-order-reader | - | 受注1001。新規則名、単価0はsatisfied、数量0はnot-satisfied |
| check-generated-1002 | screen:generated-order-reader | - | 受注1002。2行とも数量・単価規則が成立 |
| check-generated-1003 | screen:generated-order-reader | - | 受注1003。No rows. を確認。全件性の証明とはしない |
```

初回のサーバーが動いていれば、生成前に停止する。行番号は表示位置であり、主キーはCLIの結果で確認する。確認後は生成アプリを停止する。上の6段は公開手順を写したものであり、この手順書の読取りや既存の検証日付を新しい6段の実行記録とはみなさない。

## 補足　書き換え後の参照フォームを試す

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
