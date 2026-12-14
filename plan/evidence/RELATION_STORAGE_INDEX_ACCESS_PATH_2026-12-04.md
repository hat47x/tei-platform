# Relation Storageの補助列に索引を張れなかったのを直した（#6955・#6871）

- 記録日: 2026-12-04
- 対象: `internal/database/persistence`（Desired Schemaの実現）、`internal/validation`（索引の検査）、`internal/decisiontable`（決定表の評価器）
- 関連: #3790（開発環境の応答性能）、#2586（実DBからの読取り）、#6871（固定Worldの依存除外）、#6955（API専用ビルドの依存検査）

## 何を確かめたか

到達点「受注の一変更」の明細読みは、明細を**親キーで絞って**取る。参照Workspaceの明細Queryは
`WHERE order_id = :order_id` であり、`order_id` は `sales.order_line` の属性ではなく、
`relation-storage` が宣言する **Relation所有の補助列**（`sales.order.order_id` → `order_id`）である。

実PostgreSQLに大量データを入れ、この読みを測ったところ、**補助列に索引が無い**ため
2行を読むだけでも明細表の全行走査になっていた。宣言で索引を張ろうとすると拒否された。

```
error  PERSISTENCE_INDEX_UNMAPPED_ATTRIBUTE  persistence mapping sales_core.order_line
       index order_lines_order_idx refers to unmapped attribute sales.order.order_id
```

索引のキーは `ColumnMapping` の属性しか指せず、補助列はそこに無い。**著者が宣言できない費用**であった。

## 実測環境

- Windows 11 / Go 1.27.0 / Intel Core i7-8750H（6コア12スレッド）/ 64 GiB
- PostgreSQL 17.12（使い捨てクラスタ `127.0.0.1:55481`、trust認証）
- データ: 宣言から `tei desired-schema -format sql` で作った表に、**受注118,005件・明細276,005行**
- 測り方: `psql` の `\timing` と `EXPLAIN (ANALYZE, BUFFERS)`、Goの `go test -benchmem`
  （壁時計は他エージェントの負荷で数倍振れるため、負荷非依存の指標も併用する）

## 実測1: SQLそのもの（明細2行、3回）

| 索引 | 実行時間 | 計画 |
| --- | ---: | --- |
| 無し | 269.8 / 166.8 / 125.2 ms | `Parallel Seq Scan`（276,005行、2,341 buffers） |
| 有り | 424.0（初回）/ 2.8 / 1.6 ms | `Index Scan using order_lines_order_idx`（7 buffers） |

定常状態で **125 ms → 1.6 ms**（約78倍）。初回はディスク読みを含むため両方大きい。示すのは定常値である。

## 実測2: 製品の読み経路（`readEnvironmentRows`、in-process）

| 明細行数 | 索引なし | 索引あり | 差 |
| ---: | ---: | ---: | ---: |
| 2 | 257.7 ms | 135.4 ms | 1.9倍 |
| 20,000 | 2,159 ms | 1,553 ms | 1.4倍 |

2行の読みでは表の走査（約122 ms）がそのまま差になっている。20,000行では行の運搬が支配的なので差は縮む。

## 何を変えたか

### 1. 補助列を索引キーにできるにした（#6955 の一部）

- `internal/database/persistence/realize.go`: `accessPathColumnNamesByAttribute` を足し、
  索引キーの解決だけが、意味の列に加えて**同じMappingのRelation Storage補助列**も引けるようにした。
  別関数に分け、二種の列を一つの名前空間へ融合しない。
- `internal/validation/validation.go`: 索引検査も同じ条件で受理する。検査が先に拒否すれば
  宣言はDesired Schemaへ届かない。**別のMappingの補助列は受理しない**。
- `reference/workspace/.../order-line.tei`: `index order_lines_order_idx on sales.order.order_id` を一行追加。

### 2. 決定表の評価器を葉のpackageへ出した（#6871）

固定World APIは `tei/internal/workspace`・`tei/internal/syntax` を**直接も間接にも**取り込まない
ことを要求する（`tools/reference-first-web-two-unit-e1/build_frozen_json_api.sh` が `go list -deps` で検査する）。
`internal/driver/validationread/decision.go` が決定表の型と `ApplyDecisionTable` のために
`workspace` を import していたため、**1本の辺**が `frozen-world-api` と `chrome-browser-replay` を赤にしていた。

`internal/decisiontable` を新設し、決定表の評価（`ApplyDecisionTable`・`ApplyDecisionTableToRecords`・
`DecisionInference`・`DecisionRecord`・`DecisionInputValue`・`DecisionBatch`）と、その入力型
（`DecisionTable`・`DecisionInput`・`DecisionTableRow`・`DecisionCellValue`）を移した。
このpackageは `core`・`semantic`・`math/big` だけに依存する。

決定表の語彙（`DecisionHitPolicy`・`DecisionCellKind`・`DecisionRange`・`DecisionAnswerKind` と各定数）も
`internal/decisiontable` へ移し、`internal/syntax` は**型エイリアス**として残した。
これらは文字列と数値範囲だけで構文解析の振る舞いを持たないため、固定World側から見ても
「ビルド専用の構文package」ではない。定義の正本は1つのままである。

## 検証（実測）

- **固定Worldの依存閉包**: `go list -deps -tags=tei_order_only,tei_api_only,tei_frozen_world
  ./tools/reference-first-web-target` に `tei/internal/workspace`・`tei/internal/syntax` が **0件**
  （修正前は両方）。
- **固定World APIのビルド**: `go build -trimpath -tags=tei_order_only,tei_api_only,tei_frozen_world` が成功。
  `go tool nm` でも該当シンボルは **0件**。
- **決定表の意味が変わっていないこと**: 評価器（`internal/workspace/decision_inference.go` の本体と
  `internal/decisiontable/inference.go`）を**バイト単位で同一**であることを比較して確認。
  `internal/workspace` の決定表試験は変更なしで通る。
- `internal/driver/...`・`internal/syntax`・`internal/workspace`・実DB試験がすべて PASS。
- `go build ./...` 成功。

## この記録が言わないこと

- 索引の**選択**をTEIが最適化したのではない。著者が宣言した索引を、宣言できるようにしただけである。
- 手元の1ホスト・1データセットでの実測であり、本番規模・同時負荷・書き込み側の索引維持費用は
  測っていない。
- 既存DBへの索引追加はMigrationで行う。破壊的変更の資格は
  [ADR-0035](../../plan/adr/0035-autonomy-levels-and-verification-packets.md)の範囲で別に扱う。
- 固定World APIが決定表を実行時に評価できるようになったわけではない。この変更は
  「固定Worldビルドが設計時のLoaderを持ち込まない」という依存境界だけを直す。
