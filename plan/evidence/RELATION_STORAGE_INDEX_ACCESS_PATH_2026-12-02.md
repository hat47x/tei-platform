# Relation Storageの補助列に索引を張れなかったのを直し、実DBで測った（#3790・#2586）

- 記録日: 2026-12-02
- 対象: `internal/database/persistence`（Desired Schemaの実現）、`internal/validation`（索引の検査）、`reference/workspace`（明細表の宣言）
- 関連: #3790（開発環境の応答性能）、#2586（実DBからの読取り）、#1177（traceの段別費用）

## 何を確かめたか

到達点「受注の一変更」の読みは、明細を**親キーで絞って**取る。参照Workspaceの明細Queryは
`WHERE order_id = :order_id` であり、`order_id` は`sales.order_line`の属性ではなく、
`relation-storage`が宣言する**Relation所有の補助列**（`sales.order.order_id` → `order_id`）である。

実PostgreSQLに大量データを入れ、この読みを測ったところ、**補助列に索引が無い**ため
2行を読むだけでも明細表の全行走査になっていた。宣言で索引を張ろうとすると拒否された。

```
error  PERSISTENCE_INDEX_UNMAPPED_ATTRIBUTE  persistence mapping sales_core.order_line
       index order_lines_order_idx refers to unmapped attribute sales.order.order_id
```

索引のキーは`ColumnMapping`の属性しか指せず、補助列はそこに無い。**著者が宣言できない費用**であった。

## 実測環境

- Windows 11 / Go 1.27.0 / Intel Core i7-8750H（6コア12スレッド）/ 64 GiB
- PostgreSQL 17.12（使い捨てクラスタ `127.0.0.1:55481`、trust認証）
- データ: 宣言から `tei desired-schema -format sql` で作った表に、**受注118,005件・明細276,005行**。
  受注26264は明細2行、受注130000は明細20,000行
- 比較: **索引を宣言した作業領域**（`index order_lines_order_idx on sales.order.order_id`）と、
  同じ作業領域からその一行を除いたもの。データは同一のSQLで両DBへ投入し、`ANALYZE` 済み

## 実測1: SQLそのもの（psql、明細2行、3回）

| 索引 | 実行時間 | 計画 |
| --- | ---: | --- |
| 無し | 269.8 / 166.8 / 125.2 ms | `Parallel Seq Scan`（276,005行、2,341 buffers） |
| 有り | 424.0（初回）/ 2.8 / 1.6 ms | `Index Scan using order_lines_order_idx`（7 buffers） |

定常状態で **125 ms → 1.6 ms**（約78倍）。初回はディスク読みを含むため両方大きい。示すのは定常値である。

## 実測2: 製品の読み経路（`readEnvironmentRows`、10反復、in-process）

| 明細行数 | 索引なし | 索引あり | 差 |
| ---: | ---: | ---: | --- |
| 2 | 257.7 ms | 135.4 ms | 1.9倍 |
| 20,000 | 2,159 ms | 1,553 ms | 1.4倍 |

2行の読みでは、表の走査（約122 ms）がそのまま差になっている。20,000行では行の運搬が支配的なので差は1.4倍に縮む。

## 何を変えたか

`internal/database/persistence/realize.go` に `accessPathColumnNamesByAttribute` を足した。
索引キーの解決だけが、`ColumnMapping`の属性に加えて**同じMappingのRelation Storage補助列**も
引けるようにする。補助列はこの表の実在する列であり、`relation-storage`が既に名前と型を持っている。

`internal/validation/validation.go` の索引検査も同じ条件で受理する。検査が先に拒否すれば、
宣言はDesired Schemaへ届かないためである。**別のMappingの補助列は受理しない**（その表の列ではない）。

`reference/workspace/.../order-line.tei` へ一行足した。`reference/world.json` と参照Workspaceの
指紋（`internal/workspace/load_listing_fingerprint_test.go`）は、この一行だけを加えて再生成した。
正規化Worldの差分は**新しい索引の8行だけ**である（`git diff reference/world.json`）。

## 試験

- `TestRealizeDesiredIndexesARelationOwnedSupportColumn`：補助列を指す索引が`order_id`列としてDesired Schemaへ届くこと
- `TestRealizeDesiredRefusesAComponentOfAnotherMapping`：別Mappingの補助列は拒否されること
- `TestValidatePersistenceIndexAcceptsSupportColumnButNotUnmappedAttribute`：検査が補助列を受理し、**mappingに無い属性は依然として拒否**すること
- `internal/validation`・`internal/database/persistence`・`internal/workspace`・`internal/database/...`・`cmd/tei`の`view`系・`tools/reference-first-web-target` の実DB試験が通る

## この記録が言わないこと

- 索引の**選択**をTEIが最適化したのではない。著者が宣言した索引を、宣言できるようにしただけである。
- 手元の1ホスト・1データセットでの実測であり、本番規模・同時負荷・書き込み費用は測っていない。
  書き込み側の費用（索引の維持）は測っていない。
- 既存DBへの索引追加はMigrationで行う。破壊的変更の資格は[ADR-0035](../../plan/adr/0035-autonomy-levels-and-verification-packets.md)の範囲で別に扱う。
- 20,000行の読みに残る1.5秒は行の運搬と規則の判定であり、この変更の対象外である。