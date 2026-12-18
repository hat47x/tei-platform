# 入れ子のフィーチャ構成（例）

一つの索引から、入れ子のディレクトリ構成へ発展した状態の最小例です。
`semantic/index.tei.md` が入口、`semantic/customer/` と `semantic/sales/` が子の単位です。

```sh
go run ./cmd/tei project-index -workspace examples/project-index/nested
go run ./cmd/tei project-index -workspace examples/project-index/nested -trace customer -format text
```

下の読み順は `tei project-index -format markdown` の出力そのものです。手で書いた
一覧ではないので、索引かファイル構成を変えたら同じコマンドで作り直します。
`cmd/tei/project_index_readme_test.go` が、この節と現在の投影が一致することを検査します。

<!-- project-index:start -->
## 設計資産の読み順

- [設計資産](semantic/index.tei.md) — 販売と顧客の意味をまとめた作業領域の入口。（読み順 1）
  - [顧客](semantic/customer/index.tei.md) — 顧客の識別子と名前の意味。（読み順 2）
    - 最初に読む: [semantic/customer/customer.tei.md](semantic/customer/customer.tei.md)
  - [販売](semantic/sales/index.tei.md) — 受注と、受注が読む顧客の意味をまとめる。（読み順 3）
    - 最初に読む: [semantic/sales/order.tei.md](semantic/sales/order.tei.md)
<!-- project-index:end -->
