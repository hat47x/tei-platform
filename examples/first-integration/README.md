# 最初の外部接続を宣言する例

この例は、`effect-rule` が**何を、いつ、どの能力を介して**起こすかを宣言し、`tei integration-surface` がそれを外部接続の意図として読むところまでを、一つの最小の作業領域で確かめるためのものです。

**宣言を読めることと、実際に外部へ送ることは別です。** この例は外部へ何も送りません。宛先・本文形式・認証・再試行・冪等キー・配信確認は宣言に無く、投影はそれを `not-derived` として明示します。

## 何を確かめられるか

1. `tei validate -workspace examples/first-integration` が `ok` を返す。構文と意味の参照が通っている。
2. `tei integration-surface -workspace examples/first-integration` が**2件の接続**を返す。同じトリガ能力に2つの規則があり、どちらも潰れずに並ぶ。
3. 各接続が、トリガ能力・段階・効果・委譲先・失敗時の扱いを持つ。
4. **接続の作法は `not-derived`** である。宛先も認証も再試行も、宣言から導かない。

## 構成

| ファイル | 内容 |
| --- | --- |
| `tei.workspace.yaml` | 管理するソースの起点 |
| `semantic/warehouse/pick.tei` | `warehouse.pick`・`warehouse.stock` の2 Data、3つの能力、2つの `effect-rule` |
| `applications/stock-desk/application.tei` | アプリケーション `stock_desk` と、使う意味名前空間 `warehouse` |

宣言された接続は次の2つです。

| 規則 | トリガ | 段階 | 効果 | 委譲先 | 失敗時 |
| --- | --- | --- | --- | --- | --- |
| `warehouse.pick.moves_stock` | `warehouse.pick.confirm` | `after-commit` | `update warehouse.stock` | `warehouse.stock.consume` | `compensate` |
| `warehouse.pick.records_movement` | `warehouse.pick.confirm` | `after-commit` | `create warehouse.stock` | `warehouse.movement.record` | （宣言なし） |

## 実行する

リポジトリのルートから実行します。

```sh
go run ./cmd/tei validate -workspace examples/first-integration
go run ./cmd/tei integration-surface -workspace examples/first-integration
```

`integration-surface` は読取り専用の投影です。結果の `authorityLimits` が、この答えが実行権限でも外部の受領でもないことを表明します。

## この例が示さないこと

- 実際の送信・受信（outbox／Webhook）。**未実装**です。
- 宛先・認証・再試行・冪等キー・配信確認の宣言。**未決定**です（[保証境界](../../plan/design/MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md) U14）。
- 外部効果が成立したことの観測。ローカルの確定は外部の受領ではありません。
