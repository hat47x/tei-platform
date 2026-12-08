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
| `stock.stock_item.on_hand_non_negative` | 在庫の現在高が負になる引出を拒否（引出は在庫のないSKU・量を越えたとき） |
| 在庫を維持する | 記録した倉庫・SKUの在庫行が存在しないときは拒否（行を作らない） |

## 現在高（on_hand）も動く：in-transaction の effect rule

在庫台帳は、入出庫の記録と**在庫の現在高の更新を同じ取引の中**で行うと宣言している。

```tei
capability stock.movement.record {
    input movement stock.movement
    outcome recorded stock.movement
    outcome refused stock.movement
    effect create stock.movement
}

capability stock.stock_item.apply_movement {
    input movement stock.movement
    outcome applied stock.stock_item
    outcome refused stock.stock_item
    effect update stock.stock_item
}

effect-rule stock.movement.records_on_hand {
    on capability stock.movement.record
    stage in-transaction
    effect update stock.stock_item
    via capability stock.stock_item.apply_movement
    on-failure reject
}
```

**なぜ能力が二つあるか。** 一つの能力が持てる effect は一つ（`effect create stock.movement` だけ）なので、「記録する」と「現在高を動かす」を一つの能力の二つの effect としては書けない。二つ目は能力として宣言し、effect-rule が「記録が成立したときに、どの能力を介して」を宣言する。

**`stage in-transaction` は読み方である。** 効果-commit 境界の `RunEffect` は `after-commit` と `compensation` だけを扱い、`in-transaction` は**拒否する**（`which the transaction already covers`）。つまり `in-transaction` の規則は、**能力自身の実装が同じ取引の中で行う**ことを宣言するもので、製品が後から適用するものではない。このスライスの所有者の処理は、記録の行と現在高の更新を**同じ `pgx.Tx` の中**で行っている。片方だけが残ることは（トランザクションがロールバックするので）ない。

**宣言が実際に読めることを確かめている。**

```
$ tei operations -workspace examples/stock-ledger -application stock_ledger
  stock_ledger.create.stock.movement | effectRules= ["stock.movement.records_on_hand"] | binding= stock.movement.record

$ tei integration-surface -workspace examples/stock-ledger
  connections: [{"ruleId":"stock.movement.records_on_hand","stage":"in-transaction",
                 "effectKind":"update","effectData":"stock.stock_item",
                 "viaCapability":"stock.stock_item.apply_movement","onFailure":"reject",
                 "delivery":{"destination":"not-derived", ...}}]
```

`internal/operations/stock_ledger_example_test.go` が、この2つの投影を固定する。

**ルーチンの戻り値は符号付きの信号である。** `> 0` は新しい資源版、`0` は資源の競合、`-1` は業務の拒否、`-2` は入力の誤り。それ以外の負値は契約違反として実行エラーになる。**業務の拒否はすべて `-1`** にし、理由は拒否の側で運ぶ（実測: 3つの規則を `-1`/`-2`/`-3` に割り当てると、3つ目が「入力の誤り」と読まれて Provider が例外にした）。

## 実測（実PostgreSQL 17.12・使い捨てDB）

`TEI_STOCK_MOVEMENT_PG_DSN` を設定して実行する。DSN が無ければ **SKIP** し、SKIP は成功ではない。

```sh
export TEI_STOCK_MOVEMENT_PG_DSN='postgres://<利用者>@127.0.0.1:5432/tei_stock_movement_e2e?sslmode=disable'
go test -count=1 -v ./tools/reference-stock-movement-slice
```

| 事例 | 期待（規則の意味から手で決めた） | 結果 |
| --- | --- | --- |
| 数量 30・基準日内 | 記録。現在高 100→**130** | PASS |
| 数量 0 | 拒否（`positive` は0を許さない）。**行も現在高も残らない** | PASS |
| 数量 -5 | 拒否。現在高は 130 のまま | PASS |
| 基準日より後の入出庫 | 拒否。現在高は 130 のまま | PASS |
| 基準日と同じ日 | 記録。現在高 130→**145** | PASS |
| 基準日なし | 記録（日付の規則は判定しない）。現在高 80→**85** | PASS |
| 在庫を超える引出 | 拒否。現在高は 50 のまま。**記録も残らない** | PASS |
| 在庫にないSKUの入出庫 | 拒否。**在庫行を作らない** | PASS |
| 資源版 | 適用した3件だけを数える（`= 3`） | PASS |
| 同じ要求の再送 | 再書込みせず `replayed`。行数・現在高とも不変 | PASS |
| 記録済みの照会 | 受領を返し、書込みなし | PASS |
| 未記録の照会 | `not-recorded`（失敗ではない） | PASS |

- **負例**: 所有者のルーチンの判定を弱めて（`quantity <= 0` → `quantity < -1000`）実行すると、数量0の事例が `business=recorded` になって **FAIL** する。数量 -5 の事例は行数不一致で FAIL する。
- **負例（現在高）**: 引出の符号を反転させて（`CASE WHEN 'in' THEN q ELSE -q END` → `q`）実行すると、在庫を超える引出が `business=recorded` になり、行数と資源版も **FAIL** する。**現在高の期待が実装の写しでないことを固定した。**
- 記録された数量は、書込み側の報告ではなく**独立した別の読取り**（`quantity::text`）で照合する。

## 棚卸（stock count）も同じ形で書ける

第2の書込み経路である。在庫台帳が宣言する `stock.stock_count.record` を、同じ effect-commit 境界へ通す。

```tei
capability stock.stock_count.record {
    input count stock.stock_count
    outcome recorded stock.stock_count
    outcome refused stock.stock_count
    effect create stock.stock_count
}

capability stock.stock_item.adjust_to_count {
    input count stock.stock_count
    outcome adjusted stock.stock_item
    outcome refused stock.stock_item
    effect update stock.stock_item
}

effect-rule stock.stock_count.adjusts_on_hand {
    on capability stock.stock_count.record
    stage in-transaction
    effect update stock.stock_item
    via capability stock.stock_item.adjust_to_count
    on-failure reject
}
```

**記録と訂正を分けた理由。** 棚卸は「何を測ったか」を記録する行為である。実地数量が現在高と同じとは限らず、差異があれば現在高を実地に合わせるのは**棚卸の結果として後から決めること**である。だから記録する能力（`stock.stock_count.record`）と訂正する能力（`stock.stock_item.adjust_to_count`）を分け、effect rule が「記録が成立したときに、どの能力を介して訂正するか」を宣言する。

**訂正は同じ取引の中で行われる。** effect rule が `in-transaction` を宣言しているので、記録だけして現在高を動かさない実装は宣言に反する。このスライスの所有者の処理は、棚卸の行の挿入と現在高の実地数量への更新を**同じ `pgx.Tx` の中**で行っている。棚卸を記録すれば現在高は実地に揃い、拒否されれば両方とも残らない。

**実測（実PostgreSQL 17.12・使い捨てDB）:**

| 事例 | 期待（規則の意味から手で決めた） | 結果 |
| --- | --- | --- |
| 数量97の棚卸 | 記録。**現在高は 100→97 に訂正される** | PASS |
| 数量0の棚卸 | 記録（**空の棚も事実である**）。現在高は 97→**0** に訂正される | PASS |
| 数量-3の棚卸 | 拒否（負の数は測定ではない）。**行も現在高も残らない** | PASS |
| 在庫にないSKUの棚卸 | 拒否。**行を作らない** | PASS |
| 同じ棚卸の再送 | 再書込みせず `replayed`。行数不変 | PASS |

- **負例（判定）**: ルーチンの判定を弱めて（`v_counted < 0` → `v_counted <= 0`）実行すると、数量0の棚卸が `business=refused` になり **FAIL** する。
- **負例（訂正）**: 現在高の訂正を省いて実行すると、`after recording the count the on hand of 1/SKU-A is 100, want 97` で **FAIL** する。**宣言（in-transaction の訂正）と実装が一致していることを、独立した読み取りで固定した。**
- **実装で踏んだ契約**: 所有者のルーチンは `search_path` を `pg_catalog, pg_temp` に固定するため、**同じスキーマ内の関数を呼ぶときもスキーマ名で修飾しなければならない**。修飾せずに呼ぶと `function apply_stock_count(...) does not exist` で実行エラーになった（実測）。この固定は境界の契約そのものであり、修飾するのが正しい。

## 宣言と実書込みは同じ能力を指している（縦断）

スライスが呼ぶ能力は、在庫台帳が宣言する能力と**名前も effect も**同じでなければならない。ずれても他の試験は通ってしまう（どれも Workspace を読まないため）ので、`capability_contract_test.go` が読む。

| 読めるもの | 期待 |
| --- | --- |
| `stock.movement.record` の宣言 | `effect create stock.movement` |
| command Pattern | `stock_ledger.record_movement` が `stock.movement.record` を指す |
| custom-go binding | `stock_ledger` → `stock.movement.record` がある（Host が実装を供給する口） |
| effect rule | `stock.movement.records_on_hand` が `in-transaction`・`via stock.stock_item.apply_movement`・`on-failure reject` |

**負例**: Workspace の能力名を書き換えると、この試験は `the Workspace does not declare capability stock.movement.record` で **FAIL** する。宣言と書込みがつながっていることを固定している。

## 縦断の到哪里か（dynamics）

```
宣言    stock.movement.record（能力）
        └ effect-rule stock.movement.records_on_hand（in-transaction）
          └ via capability stock.stock_item.apply_movement
投影    tei operations      → create.stock.movement が effectRules を持つ
        tei integration-surface → stage / via / on-failure を持つ接続
        tei view             → command Pattern の capability・入力・outcomes・effect
書込み  tools/reference-stock-movement-slice
        └ effectcommit.Runner → apply_owner_effect（記録と現在高を同じ取引で）
```

**途切れているのは1箇所だけ**: 製品CLIの `view -execute` は**参照モード**で、書込み先がない（実測: `persisted: false`・`persistence: not-applicable`・`authorizationMode: reference-allow-all`）。実DBへの書込みは、**Host が `realize X with custom go` に対して供給するアダプター**が行う。だからこのスライスは、そのアダプター役として `effectcommit.Runner` を直接呼ぶ。

**派生（別取引での更新）と補償（成功後の取り消し）は実装していない。** 現在の実装は原子的な更新である。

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
- **在庫の現在高の更新は、所有者の処理が行う。** 製品CLI・Studioが `in-transaction` の effect rule を適用する経路は無い（`RunEffect` は `after-commit`／`compensation` だけを扱い、`in-transaction` は拒否する）。宣言は読め、投影もされるが、実行は能力の実装が同じ取引の中で行う——このスライスの所有者の処理がそうしている。
- **派生と補償の両方ではない。** 現在の実装は「記録と現在高を同じ取引で書き、失敗すれば両方とも戻す」**原子的な更新**である。`after-commit` のように記録の後で別取引で現在高を動かす派生や、記録=":成功"だが現在高の更新が失敗したときの補償（取り消し記録）は実装していない。
- **本番の権限・認可・耐久性を確かめていない。** 所有者のルーチンは固定フィクスチャで、配備先が設置・検証するもの。`Grant` の実値もこのスライスが渡す。
- **並行実行を確かめていない。** 1接続・逐次のみ。
- **製品の Application Pattern（command）への接続は宣言済み。** `stock_ledger.record_movement`（command Pattern）と `realize stock.movement.record with custom go` が Workspace にあり（PR #7244）、契約の試験（`capability_contract_test.go`）が宣言と書込みの一致を確かめる。実書込み自体はこのスライスが Runner を直接呼ぶ参照実装である。

## 関連

- [#1129](https://github.com/hat47x/tei-platform/issues/1129)（Table lifecycle・副作用規則）、[#5821](https://github.com/hat47x/tei-platform/issues/5821)（CLI入出力契約）、[#2996](https://github.com/hat47x/tei-platform/issues/2996)（Command境界）
- [Command境界の安全設計](../../plan/design/COMMAND_BOUNDARY_SAFETY_2026-11.md)、[効果の規則の設計](../../plan/design/EFFECT_RULE_AUTHORING_DESIGN_2026-11.md)
- 参照: [`tools/reference-order-confirm-slice`](../reference-order-confirm-slice/README.md)（受注確定の同型のスライス）
