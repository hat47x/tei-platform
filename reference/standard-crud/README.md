# 標準CRUDの負例（`standard-crud`）

- 状態: **合成の負例**。製品機能ではなく、操作面の導出が返す「できない理由」を実際の宣言で固定するための作業領域です。
- 設計: [標準CRUDの導出](../../plan/design/DERIVED_CRUD_OPERATION_DESIGN_2026-11.md) 6章 W6、[操作面の導出](../../plan/design/OPERATION_SURFACE_DESIGN_2026-11.md) 6章

## 何を固定するか

正常に読める作業領域でも、限られた宣言からは導出できない操作があります。この負例は、その「できない理由」が毎回同じ形で出ることを確かめます。宣言を足せば解消する種類の不足と、製品側の宣言が未整備なために解消できない不足を混ぜています。

| 宣言 | 期待する結果 | 何を示すか |
| --- | --- | --- |
| `sales.note` に主キーも候補キーも無い | `read`・`create` が `missing-semantics` | 識別子が無いと一件参照も登録も導けない |
| `sales.order` を sales と archive の両方へ書ける | `create`・`update` が `conflict` | Alias順で保存先を選ばない |
| archive は書込専用 | archive の `list` が `conflict`。sales で一覧と単票を導出 | 書込の曖昧さは読取を妨げない |

## 宣言の構成

sales.order.cancel は applications/ledger/realizations/cancel-order.tei で実現済みです。束縛（binding）の解決と、実行へ進むための前提になります。

```text
reference/standard-crud/workspace/
├─ tei.workspace.yaml
├─ semantic/sales/order.tei          # Order・Note・effect update の能力
├─ applications/ledger/application.tei  # read-write の sales、write の archive
└─ databases/
   ├─ sales-core/                    # managed-here、正本側の保存
   │  ├─ database.tei
   │  └─ persistence/{order,note}.tei
   └─ sales-archive/                 # write 専用の別名が指す保存先
      ├─ database.tei
      └─ persistence/order-archive.tei
```

## 保存先が複数ある Data（archive 構成）は意図した曖昧さ

`sales.order` は `sales_core` と `sales_archive` の二つに書けるため、`create`・`update` が `conflict` になります。これは直すべき不具合ではなく、意図した曖昧さの負例です。根拠は #2611 の判断1（導出せず、曖昧と診断する）です。

Studioと標準の書込みで今できる解決は、書込み先を一つに絞ることだけです（別名を外すか、一つの DB に向ける）。Goの生成（`tei target`）では、一つの標準更新に限り、`-writer <環境>/<別名>/<Mapping ID>` で書込み先を明示できます（作成では使えません）。一つに絞った実行用の形は #8871 の fixture（Studio入口の実PostgreSQL試験が使う実行用ワークスペース）を見てください。宣言で書込み先を選ぶ方法は #2611 の判断2で、未実装です。この作業領域は負例のまま変えません。

## 実行

```sh
go run ./cmd/tei validate -workspace reference/standard-crud/workspace
go test ./internal/operations -run StandardCRDFixture -count=1 -v
```

`validate` は `ok` を返します。**未解決は検証エラーではありません。** 意味としては読めるが、操作として導出できないことを表します。

## 期待する操作面

```text
operations
  ledger.list.sales.note
  ledger.list.sales.order
  ledger.read.sales.order
gaps
  sales.note/create/missing-semantics
  sales.note/read/missing-semantics
  sales.order/create/conflict
  sales.order/list/conflict
  sales.order/update/conflict
```

## 非目標と限界

- この負例は、実データベース接続・実行・画面を含みません。操作面の導出だけを対象にします。
- 未解決は「製品が未完成である」ことの証明ではありません。宣言を足せば解消するものと、製品側の宣言（同時更新・ライフサイクル）が決まっていないために解消できないものを区別して読んでください。
- 参照用作業領域（`reference/workspace`）は変更しません。この負例は独立した作業領域です。
