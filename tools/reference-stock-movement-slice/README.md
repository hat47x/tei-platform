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

## 引当（reservation）：同時引当の排他と待ち（Issue #6085）

第3の書込み経路である。引当を確保する能力（`stock.reservation.place`）と解放する能力（`stock.reservation.release`）は、**同じ資源（`stock.reservation`）に対する別々の能力**である。境界の権限は能力ごと、所有者の適用関数は資源ごとに1つなので、資源の中で `payload` の `kind` が操作を名指す。

**待ちの方針（在庫不足でも受注を成立させる）**: 空き（現在高 − 引当）が要求数以上なら `reserved` を増やして `placed`、足りなければ受注を拒否せず `waiting`（引当待ち）として記録する。どちらになったかは、書込みの報告ではなく**引当を読む側**が `state` で知る。

**排他の単位は配備の選択**（`stock_config` の1行。要求ごとの業務データではないので payload は運ばない）:

| 単位 | 空きの計算 | ロック | 結果の違い |
| --- | --- | --- | --- |
| `row`（既定） | その倉庫の行（`on_hand − reserved`） | 在庫行の `FOR UPDATE` | 空の倉庫宛の受注は **waiting** |
| `product` | 商品全体の合計（全倉庫） | 商品の取引アドバイザリロック | **全量を単一の在庫行から確保できるときだけ placed**（最も空きの大きい行、同順は倉庫昇順）。1行で足りなければ **waiting で全行不変**——部分確保の placed は誤った成功（#8276 で修正） |

**待ちの消化は受付順**（reservation_id 昇順）で、空きが足りない引当に当たったら**そこで止める**（後の小さい引当を追い越さない——受付順の公正）。消化は入荷の**同じ取引の中**で行う（effect rule `stock.movement.fulfills_waiting`、`in-transaction`・`on-failure reject`）。

**実測（実PostgreSQL 17.12・使い捨てDB）:**

| 事例 | 期待（規則の意味と Seed から手で決めた） | 結果 |
| --- | --- | --- |
| 残り1個へ2件の同時引当 | **placed は高々1件**、他方は waiting。`reserved` と `on_hand` は負にならない | PASS |
| 待ち2件に在庫1個入荷 | 受付順どおり**最初の引当だけ placed**、2件目は waiting（追い越しなし）。入荷と消化は同じ取引 | PASS |
| 行単位：空倉庫宛の同時引当 | **waiting**（自分の行に確保する在庫がない）。繋ぎのある倉庫宛は placed | PASS |
| 商品単位：同じ2件 | **両方 placed**。空倉庫宛の引当は繋ぎのある倉庫の在庫から確保され、その引当は繋ぎの倉庫を名指す | PASS |
| 解放 | placed なら `reserved` を戻し、waiting なら列から外す。どちらも `cancelled`。未知・二重解放は拒否 | PASS |

- **負例**: 空きの計算から `reserved` を外す（二重引当を許す）と、同時引当の事例が `placed=2, want exactly 1` で **FAIL** する。排他が測定対象であることを固定した。
- **実装で踏んだ契約**: 境界の適用関数は資源ごとに1つなので、`payload` の `kind` が place / release を名指す。また資源の版は資源ごとに1つなので、**同時提出は一方が競合になり、呼ぶ側が版を読み直して再提出する**（試験の `placeWithRetry` がその呼ぶ側の作法を行う）。業務の答えは常に表の読みから照合する。

## 引当のライフサイクルを閉じる：出荷が消費し、解放が待ちを繰り上げる

#6085 の決着（place・waiting・placed・release）に続き、ライフサイクルの残り2面を足す。**受注側（別セッションの受注確定スライスが扱う確定）と在庫側の鎖の継ぎ目**がここで閉じる。

**(A) 出荷が引当を消費する。** 出荷（out の出入庫）がどの引当を出荷したかを名指すと（`movement` の `reservationId`）、**同じ取引の中**で現在高と引当を一緒に減らし、引当を `fulfilled` にする。goods が出たのに hold が残る状態、またはその逆を作らない。宣言は effect rule `stock.movement.consumes_reservation`（`in-transaction`・via `stock.reservation.consume`・`on-failure reject`）。出荷は引当の全量を一度に出す（部分出荷は宣言していない）。数量の不一致・waiting な引当の出荷は業務拒否で、出荷も一緒に戻る。

**(B) 解放が待ちを繰り上げる。** 解放で空きが生まれたら、**同じ取引の中**で入荷と同じ受付順（`reservation_id` 昇順）・追い越しなしの消化を行う（effect rule `stock.reservation.release.fulfills_waiting`）。解放で生まれた空きが次の入荷まで待つ状態を作らない。

**実測（実PostgreSQL 17.12・使い捨てDB）:**

| 事例 | 期待（規則の意味と Seed から手で決めた） | 結果 |
| --- | --- | --- |
| 引当49（placed）を解放 | `cancelled`。生まれた空きで**待ちの 502 が同じ取引で placed**（受付順）。`reserved` は 50→2 | PASS |
| 引当10（placed）の出荷（movement が名指す） | `fulfilled`。**on_hand 100→90 と reserved 10→0 が一緒に動く** | PASS |
| 同じ引当を再度出荷 | 業務拒否（state は fulfilled）。**出荷の行も残らない** | PASS |

- **負例（消費）**: 消費が hold を減らさず fulfilled だけにすると、出荷の事例が `reserved="10", want 0` で **FAIL** する。
- **負例（繰り上げ）**: 解放が待ちの列をスキップすると、解放の事例が **FAIL** する。
- 消費の宣言により、出入庫の表に任意の `reservation_id` 列が加わった（persistence・生成DDL・スライスの fixture が追随）。

## 確定後に動く派生（after-commit）を実測する

in-transaction の規則（現在高の更新・待ちの消化・引当の消費）に続き、**確定の後に別の取引で動く派生**を業務例として実測する。在庫行の投影 `lastMovementOn`（この行に最後に記録された入出庫の日付）は、原子性に関わらない値なので、確定の後に遅れて動いてよい。

```tei
capability stock.stock_item.project_last_movement {
    input movement stock.movement
    outcome projected stock.stock_item
    outcome refused stock.stock_item
    effect update stock.stock_item
}

effect-rule stock.movement.projects_last_movement {
    on capability stock.movement.record
    stage after-commit
    effect update stock.stock_item
    via capability stock.stock_item.project_last_movement
}
```

**実測（実PostgreSQL 17.12・使い捨てDB）**——製品の `execution.RunEffect`・effectlog journal・独立した観測をそのまま通す:

| 事例 | 期待 | 結果 |
| --- | --- | --- |
| 記録を確定した後に派生を実行 | journal の受領に `Succeeded` と `Observed` が両方立つ。**投影の値は観測側が独立に導出した値**（この倉庫×SKUに記録された最新の入出庫日）と一致する | PASS |
| 派生ができないとき（未知の在庫行） | **記録の確定は戻らない**。journal に失敗が記録され、投影の値は古いまま残る（遅れる） | PASS |
| 無人実行の前提条件 | 観測なしでは after-commit の効果は「観測できない」として**実行が止まる**。観測を渡すと進む（`execution.EffectPreconditions` を実測） | PASS |

- **派生の規則は Workspace から読む**。試験が自分で規則を組み立てると、自分の写しを測ることになる。
- 観測は「書込み側の報告」ではない: journal の受領と、独立した読み取りで導出した期待の一致の両方が立って初めて `Observed` になる。

## 引当の数量整合性を閉じる（#8276 再レビューの受入）

独立レビューが、#6085 の決着に残っていた4つの不具合を指摘した。すべて所有者のルーチンと実DB試験を整合させて閉じた。

**(1) 部分確保の誤った成功をなくす。** 商品単位の引当は、**全量を単一の在庫行から確保できるときだけ placed**（最も空きの大きい行、同順は倉庫昇順）。1行で足りなければ **waiting で全行不変**。分割確保（1件の引当が複数の倉庫行にまたがる）は明示的に非対応である——またがった引当は、単一の記録からは解放も消費もできない（倉庫別の配賦表が必要になる）。以前の実装は3だけ確保して placed を返す誤った成功をしていた。

**(2) 確保した倉庫を正しく名指す。** 以前は `MIN(warehouse_id)` を記録したため、実際に確保した倉庫と別の倉庫を名指し、解放が在庫のない倉庫から全量を減算して負の残高を作り得た。修正後は**確保した行**を名指す。

**(3) fulfilled の解放を拒否する。** fulfilled の hold は出荷と一緒に消えている。解放すると存在しない hold を減算して負の残高を作る。以前は cancelled だけを拒否していた。

**(4) 排他の粒度は、試験でロック自体の効力を観測する。** 2つの専用接続を使う。片方の手動取引が粒度の名指すロックを取り、もう片方の接続の引当が**進むか（ロックが守らない）待つか（守る）**を `pg_stat_activity` のロック待ちで観測する。replay や資源版の競合は介さない。

| 粒度 | 別倉庫宛の引当 | 同じ行宛の引当 |
| --- | --- | --- |
| `row` | **待たずに進む**（別の行） | 在庫行のロックで**待つ** |
| `product` | 商品のロックで**待つ**（同じSKUなら倉庫が違っても） | 待つ |

**保存則（独立SQLで全スキーマを確認）**: 各在庫行の `reserved` は、その行を名指す placed 引当の合計と一致する。`on_hand`・`reserved` は負にならない。placed 引当は実在する在庫行を名指す。

**待ちの消化の局所性（仕様として記録）**: 入荷と解放後の消化は**倉庫＋SKUに局所**する。入荷した倉庫の待ちだけを消化する。商品単位の在庫融通（他倉庫の入荷で待ちを消化する）は別の業務判断である。

**実測（実PostgreSQL 17.12・使い捨てDB）:**

| 事例 | 期待 | 結果 |
| --- | --- | --- |
| 商品単位、A=2・B=1、要求5 | **waiting で全行不変**（部分確保の placed は返さない） | PASS |
| 商品単位、A=0・B=5、要求3 | placed。**引当は B を名指す**（MIN ではなく確保した行） | PASS |
| その解放 | B からのみ減算。**負の残高を作らない** | PASS |
| fulfilled の解放 | **業務拒否**。状態は fulfilled のまま | PASS |
| 行単位：別倉庫宛の同時引当 | ロックの守らない範囲なので**待たずに進む**（pg_stat_activity で観測） | PASS |
| 行単位：同じ行宛 | 在庫行のロックで**待つ**（pg_stat_activity で観測） | PASS |
| 商品単位：別倉庫宛でも同じSKU | 商品のロックで**待つ** | PASS |
| 保存則（reserved=placed合計・非負・実在する行） | 全スキーマの独立SQLで **0件** | PASS |

- **負例**: 以前の分割＋MIN の実装に戻すと、「部分確保の placed は返さない」の事例が `is "placed", want waiting (no partial hold)` で **FAIL** する。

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
- **補償（compensation）は未実測。** after-commit の派生（投影）は上の節で実測した。記録=":成功"だが後続が失敗したときの補償（取り消し記録）は、製品の `CompensationsFor` と RunPlan の機構があるが、業務例ではまだ実測していない。
- **出荷は引当の全量を一度に出す。** 部分出荷（引当の一部だけ出荷し、残りを placed に保つ）は宣言していない。
- **本番の権限・認可・耐久性を確かめていない。** 所有者のルーチンは固定フィクスチャで、配備先が設置・検証するもの。`Grant` の実値もこのスライスが渡す。
- **並行実行は引当で実測済み。** 残り1個への同時引当を2接続で同時提出し、排他の単位ごとの結果を独立した読取りで確かめた（「引当（reservation）」の節）。入出庫・棚卸の経路は1接続・逐次のままである。
- **製品の Application Pattern（command）への接続は宣言済み。** `stock_ledger.record_movement`（command Pattern）と `realize stock.movement.record with custom go` が Workspace にあり（PR #7244）、契約の試験（`capability_contract_test.go`）が宣言と書込みの一致を確かめる。実書込み自体はこのスライスが Runner を直接呼ぶ参照実装である。

## 関連

- [#1129](https://github.com/hat47x/tei-platform/issues/1129)（Table lifecycle・副作用規則）、[#5821](https://github.com/hat47x/tei-platform/issues/5821)（CLI入出力契約）、[#2996](https://github.com/hat47x/tei-platform/issues/2996)（Command境界）
- [Command境界の安全設計](../../plan/design/COMMAND_BOUNDARY_SAFETY_2026-11.md)、[効果の規則の設計](../../plan/design/EFFECT_RULE_AUTHORING_DESIGN_2026-11.md)
- 参照: [`tools/reference-order-confirm-slice`](../reference-order-confirm-slice/README.md)（受注確定の同型のスライス）
