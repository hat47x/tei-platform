# 決定表を書いて当てる

この例は、業務の判断を決定表として書き、`tei` がそれを読む・確かめる・当てるまでを、
最小限の作業領域で試すためのものです。必要なのは Go の開発ツールだけで、認証情報、
データベース、外部プラグインは使いません。

**この例で確認するのは「一つの判断を表として書き、検証し、一枚の記録に当てられること」までです。**
実データベースの行に当てる経路、Studio の画面、セルの局所Patchは扱いません。

## 1. 表を読む

リポジトリのルートから実行します。

```sh
go run ./cmd/tei decisions -workspace examples/decision-table
go run ./cmd/tei validate -workspace examples/decision-table
```

`decisions` は表を一覧にします。どの演算子を、どの一致方針（`unique`／`first`）で当てるか、
どの入力を読むか、行ごとの範囲と答えが並びます。

`validate` は `ok` を返します。この表は `within` で「この決定が答える範囲」を述べており、
重複・重なり・抜けが**この表だけで判定できる**形になっているためです。

## 2. 一枚の記録に当てる

```sh
go run ./cmd/tei decide -workspace examples/decision-table \
  -operator sales.shipping_band \
  -values purchase_amount=9000
```

`9,000` は `0 ..< 10000` の行に当たり、答えは `500` です。`30,000` なら `300`、
`60,000` なら `0` になります。

## 3. 表が述べていることを変えて、検証が何を告げるか見る

範囲の境を書き間違えると、`validate` は**重なりを名指しで告げます**。例えば二行目を
`10000 ..< 50000` から `5000 ..< 50000` に変えると、一行目と`5000 ..< 10000`で重なります。

```sh
# 作業領域をコピーして、二行目の始まりを 5000 に変える
cp -R examples/decision-table /tmp/tei-table
# （Windows PowerShell では Copy-Item -Recurse examples/decision-table $env:TEMP\tei-table）
go run ./cmd/tei validate -workspace /tmp/tei-table
```

出力は次の一件です。

```
semantic/sales/shipping-band.tei.md:9:3	warning	DECISION_OVERLAP	row 1 and row 2 both apply to one record; ...
```

**これは警告であって、`validate` の終了コードは 0 のままです。** 表が述べている意味の
食い違いを報告しますが、コマンド全体を失敗にはしません（`ok` が返ります）。どの警告を
失敗とみなすかは呼び出し側の判断です。**表を書いた人が「当たる範囲は重なっていない」と
思っている間に、検証がその食い違いを名指しする**のが、この例で見る最後の点です。

## この例のファイル

| ファイル | 役割 |
| --- | --- |
| `tei.workspace.yaml` | 管理するソースの起点を指定する |
| `semantic/sales/shipping.tei` | 購入額（`purchase_amount`）の意味を定義する |
| `semantic/sales/operators.tei.md` | 決定の演算子 `sales.shipping_band` を定義する |
| `semantic/sales/shipping-band.tei.md` | 決定表そのもの（`<!-- tei: decision of ... -->` の印と表） |

書き方の全体は [決定表を書く・読む・確かめる](../../docs/decision-table-authoring.md) にあります。

## この例のフィーチャ索引

`semantic/sales/index.tei.md` は、この例の三つの設計資産（演算子・決定表・Data）を
一つのフィーチャ `sales.shipping` としてまとめ、読み順を宣言しています。読み順は所有ファイルから導出される既定の順序を使うため、この索引はファイル名を列挙していません。

```sh
go run ./cmd/tei project-index -workspace examples/decision-table
go run ./cmd/tei project-index -workspace examples/decision-table -trace sales.shipping -format text
```

`-trace` は索引と Source Index から、この単位が宣言する意味と、その意味を読む箇所
（変更範囲）を返します。索引は意味の正本ではありません。決定表と演算子の定義は
それぞれの Source にあります。

この例の決定表は `<!-- tei: decision of sales.shipping_band ... -->` の印で演算子を
名指しており、`-trace sales.shipping` の変更範囲に
`sales.shipping_band <- sales.shipping・同じ単位 (使用) semantic/sales/shipping-band.tei.md:6`
として現れます。同じ単位が読んでいるので、変更範囲では「同じ単位」と添えます。

この参照は**読取りの道案内**であり、決定表を書き換える計画の資格ではありません。
印は Markdown のコメントの中にあり、改名や編集の対象として機械が書き換えられる
トークンではないため、記録された Source Index には入れていません。`-trace` が
Load の結果と一緒に合成して表示します。決定表が答えを返すことと、その表を
書き換えられることは別です。

<!-- project-index:start -->
## 設計資産の読み順

- [送料区分](semantic/sales/index.tei.md) — 購入額から送料の区分を決める演算子と決定表。（読み順 1）
  - 最初に読む（所有から導出）: [semantic/sales/operators.tei.md](semantic/sales/operators.tei.md)
  - 最初に読む（所有から導出）: [semantic/sales/shipping-band.tei.md](semantic/sales/shipping-band.tei.md)
  - 最初に読む（所有から導出）: [semantic/sales/shipping.tei](semantic/sales/shipping.tei)
<!-- project-index:end -->
