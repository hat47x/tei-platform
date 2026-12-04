# reference-stock-movement-slice

第2の業務アプリケーション（[`examples/stock-ledger`](../../examples/stock-ledger/README.md)）の**書込み側の最初の縦切片**である。在庫台帳の読み取り（header-detail・browse・行別Rule）は既に製品CLIで実PostgreSQLから読めている。このツールは、その同じ業務の**書込み**を、製品の正式な effect-commit 境界（`internal/security/effectcommit`）へ通して実DBで確かめる。

- **状態**: 参照ツール。製品の実装ではない。
- 対象: `examples/stock-ledger` の能力 `stock.movement.record`（`effect create stock.movement`）。
- 境界: `internal/security/effectcommit.Runner` と `effectcommit/postgres.NewWithTrustedOwnerRoutine`。**新しい境界・新しいHost・新しいRegistryを作らない。**

## 何を確かめるか

| 軸 | 何を分けるか |
| --- | --- |
| input | 要求が実行前に受理されたか |
| execution | 書込みが既知の結末まで進んだか（完了／技術的失敗／不明） |
| business | 業務が何を決めたか（記録／拒否／未試行／未記録／不明） |

**一つの status に潰さない。** 数量0の拒否（業務の「いいえ」）と、取引がロールバックした技術的失敗（システムの「できなかった」）は別の答えである。

## 業務の規則と所有者のルーチン

規則は在庫台帳の宣言から取り、**所有者のルーチンの中で同じ取引のうちに**判定する。宣言だけでは DB は拒否しない（`tei validate` の `RULE_PHYSICAL_ENFORCEMENT_UNDECLARED` がその差を示す）。このスライスは、判定を実際に効かせる位置を一つに固定する。

| 規則 | ルーチンの中の判定 |
| --- | --- |
| `stock.movement.quantity_positive` | `quantity <= 0` を拒否 |
| 方向は2つ | `direction` が `in` / `out` 以外を拒否（入力の誤り） |
| `stock.movement.moved_on_not_after_counted_on` | `counted_on` があるとき `moved_on > counted_on` を拒否。無いときは受理（一覧の読みは「判定しない」と答える） |

**ルーチンの戻り値は符号付きの信号である。** `> 0` は新しい資源版、`0` は資源の競合、`-1` は業務の拒否、`-2` は入力の誤り。それ以外の負値は契約違反として実行エラーになる。**業務の拒否はすべて `-1`** にし、理由は拒否の側で運ぶ（実測: 3つの規則を `-1`/`-2`/`-3` に割り当てると、3つ目が「入力の誤り」と読まれて Provider が例外にした）。

## 実測（実PostgreSQL 17.12・使い捨てDB）

`TEI_STOCK_MOVEMENT_PG_DSN` を設定して実行する。DSN が無ければ **SKIP** し、SKIP は成功ではない。

```sh
export TEI_STOCK_MOVEMENT_PG_DSN='postgres://<利用者>@127.0.0.1:5432/tei_stock_movement_e2e?sslmode=disable'
go test -count=1 -v ./tools/reference-stock-movement-slice
```

| 事例 | 期待（規則の意味から手で決めた） | 結果 |
| --- | --- | --- |
| 数量 30・基準日内 | 記録 | PASS |
| 数量 0 | 拒否（`positive` は0を許さない）。**行が残らない** | PASS |
| 数量 -5 | 拒否 | PASS |
| 基準日より後の入出庫 | 拒否 | PASS |
| 基準日と同じ日 | 記録 | PASS |
| 基準日なし | 記録（日付の規則は判定しない） | PASS |
| 資源版 | 適用した3件だけを数える（`= 3`） | PASS |
| 同じ要求の再送 | 再書込みせず `replayed`。行数不変 | PASS |
| 記録済みの照会 | 受領を返し、書込みなし | PASS |
| 未記録の照会 | `not-recorded`（失敗ではない） | PASS |

- **負例**: 所有者のルーチンの判定を弱めて（`quantity <= 0` → `quantity < -1000`）実行すると、数量0の事例が `business=recorded` になって **FAIL** する。数量 -5 の事例は行数不一致で FAIL する。**期待が実装の写しでないことを固定した。**
- 記録された数量は、書込み側の報告ではなく**独立した別の読取り**（`quantity::text`）で照合する。

## 実行（CLI として）

```sh
go build -o sms ./tools/reference-stock-movement-slice
TEI_STOCK_MOVEMENT_PG_DSN='...' ./sms -mode record -movement 201 -warehouse 1 \
  -sku SKU-A -quantity 10 -direction in -moved-on 2026-11-01 -counted-on 2026-11-30 \
  -expected-version 0 -confirm-isolated tei_stock_movement_e2e
```

終了コードはこのツールの公開契約であり、TEI CLI のものではない（#5821）。理由は stdout を読む。

| コード | 意味 |
| --- | --- |
| 0 | 記録した |
| 2 | 入力を拒否した（何も実行していない） |
| 3 | 業務が拒否した |
| 4 | 技術的失敗 |
| 5 | 結末が不明（照会してから再送する） |

## していないこと・確かめていないこと

- **製品のCLI・Studio・Webからの書込みではない。** このスライスは `effectcommit.Runner` を直接呼ぶ参照ツールである。
- **在庫の現在高を更新しない。** `stock_items.on_hand` を減らす／増やす処理は無い。入出庫を記録するだけである。現在高への反映は別の後続（`effect rule` の派生・補償）で扱う。
- **本番の権限・認可・耐久性を確かめていない。** 所有者のルーチンは固定フィクスチャで、配備先が設置・検証するもの。`Grant` の実値もこのスライスが渡す。
- **並行実行を確かめていない。** 1接続・逐次のみ。
- **`stock.movement.record` を製品のApplication Pattern（command）として接続していない。** 能力の宣言と実書込みの間に、製品の command 経路を置く作業が残っている。

## 関連

- [#1129](https://github.com/hat47x/tei-platform/issues/1129)（Table lifecycle・副作用規則）、[#5821](https://github.com/hat47x/tei-platform/issues/5821)（CLI入出力契約）、[#2996](https://github.com/hat47x/tei-platform/issues/2996)（Command境界）
- [Command境界の安全設計](../../plan/design/COMMAND_BOUNDARY_SAFETY_2026-11.md)、[効果の規則の設計](../../plan/design/EFFECT_RULE_AUTHORING_DESIGN_2026-11.md)
- 参照: [`tools/reference-order-confirm-slice`](../reference-order-confirm-slice/README.md)（受注確定の同型のスライス）
