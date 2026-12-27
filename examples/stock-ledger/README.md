# 在庫台帳（stock-ledger）の業務モデル

`examples/stock-ledger` は、受注とは別の業務を、TEIの既存の標準機構だけで実DBから読める形にする第2の業務アプリケーションである。

## 業務

倉庫の在庫を扱う。

- 倉庫 `warehouse` は、在庫行と入出庫の記録を持つ。
- 在庫行 `stock item` は、倉庫にある SKU ごとの現在の手持ち `on_hand` と引当 `reserved` を持つ。
- 入出庫 `movement` は、入庫・出庫を一件ずつ記録する。既存の記録は書き換えない。訂正は逆方向の記録で表す。
- 棚卸 `stock count` は、ある基準日の実地数量を記録する。

## 規則

| 規則 | 意味 | 判定の単位 |
| --- | --- | --- |
| `stock.stock_item.on_hand_non_negative` | 手持ちは負でない（0 は許す） | 行 |
| `stock.movement.quantity_positive` | 入出庫の数量は正（0 は許さない） | 行 |
| `stock.warehouse.stock.sku_unique` | 一つの倉庫の中で SKU は重複しない | 関係全体 |
| `stock.stock_count.counted_quantity_non_negative` | 棚卸の実地数量は負でない（0 は空の棚という事実で受理） | 行 |

`on_hand_non_negative` は、`positive` 述語ではなく、**宣言した Operator** `stock.non_negative` と、その実装 `tei.number.non-negative` の選択で表現する。`positive` は「0 より大きい」であり、手持ち 0 を不成立にしてしまうため使わない。

```tei
namespace stock

operator stock.non_negative:
  takes value: number

rule stock.stock_item.on_hand_non_negative:
  stock.stock_item.on_hand is stock.non_negative
```

`tei.workspace.yaml` の `implementations:` が、この Operator に `tei.number.non-negative` を選ぶ。実装の選択は Workspace 側の判断であり、規則の意味は Operator の宣言に書く。

## 二つの Application

同じ `stock.warehouse` の関係を、**答える規則の集合によって二つの Application に分ける**。

- `stock_ledger` — 在庫行（`stock.warehouse.stock`）を読み、手持ちの規則と SKU の一意を答える。
- `stock_movements` — 入出庫（`stock.warehouse.movements`）を読み、数量の規則を答える。


**これは製品の制約から来ている。** `tei validate` は、Application が使う規則が、その Application のすべての header-detail Binding の関係から答えられることを要求する（`HEADER_DETAIL_BINDING_RULE_OTHER_RELATION`）。一つの Application に両方の関係を入れると、どちらかの規則が他方の関係では答えられないと判定される。規則の対象関係ごとに Application を分けるのが、現在の標準機構での正しい形である。

## 一覧（browse）と明細（header-detail）

棚卸も同じ形で読める。\stock_ledger.stock_counts_list\ は \stock.stock_count\ の一覧で、\stock_ledger.stock_counts\（\ORDER BY counted_on, stock_count_id\）を倉庫ごとに読む。実PostgreSQLの受入は \cmd/tei\ の DSN ゲート試験（\TestStockCountListReadsRealPostgresThroughTheProductCLI\）が確かめる：Seed の棚卸 201（SKU-A、135）と 202（SKU-B、0）が同日のID順に返り、coverage は \partial\、入出庫と在庫行の規則は otAsked\ に理由付きで出る。棚卸の無い倉庫は空の一覧を返し、関係全体の主張はしない。

同じ入出庫を、二つの Pattern 種別で読む。

| Pattern | 種別 | 入力 | 被覆 | 答える規則 |
| --- | --- | --- | --- | --- |
| `stock_ledger.warehouse_movements` | header-detail | 倉庫1件 | `complete` | 関係の明細行の規則 |
| `stock_ledger.warehouse_movements_list` | browse | 倉庫1件 | **常に `partial`** | 返した頁の行の規則 |

**一覧は「関係の全行」を主張しない。** browse Query は `WHERE` と `ORDER BY` を著者が書き、この読み取りはその SQL を関係の保存定義と照合しない。だから `coverage: partial` とその理由を返す。関係全体の規則（`relation-unique` など）は尋ねず、`notAsked` に理由を付す。頁に反例が無いことを「関係が満たす」と読ませないためである。

`stock_ledger` の Application は在庫行の規則（`stock.stock_item.on_hand_non_negative`・`stock.warehouse.stock.sku_unique`）も `uses` しているが、一覧が返す行は入出庫であり、それらの属性は入出庫の項目ではない。**これらの規則も `notAsked` に理由付きで出る。** Application の規則を全部答えようとして別の Data の行に答えを付けることはしない。

一覧の実例:

```json
{"application":"stock_ledger","pattern":"stock_ledger.warehouse_movements_list","coverage":"partial",
 "rows":[{"key":"101"},{"key":"102"},{"key":"104"},{"key":"103"}],
 "perRow":{"102":{"stock.movement.quantity_positive":"not-satisfied"}, ...},
 "notAsked":{"stock.stock_item.on_hand_non_negative":"...not an item of stock.movement..."}}
```

## 現在高は入出庫と一緒に動く

在庫の現在高 `on_hand` は、入出庫の記録と**同じ取引の中**で更新される、と宣言している。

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

**的能力が二つある理由。** 一つの能力が持てる effect は一つ（`effect create stock.movement` だけ）なので、「記録する」と「現在高を動かす」は一つの能力の二つの effect としては書けない。二つ目は能力として宣言し、effect-rule が「記録が成立したときに、どの能力を介して」を宣言する。

**`stage in-transaction` は読み方である。** 効果-commit 境界の `RunEffect` は `after-commit` と `compensation` だけを扱い、`in-transaction` は拒否する（`which the transaction already covers`）。つまりこの規則は、**能力自身の実装が同じ取引の中で行う**ことを宣言するもので、製品が後から適用するものではない。宣言は次の2つの投影で読める。

- `tei operations -workspace examples/stock-ledger -application stock_ledger` → `stock_ledger.create.stock.movement` が `effectRules: ["stock.movement.records_on_hand", "stock.movement.fulfills_waiting", "stock.movement.consumes_reservation", "stock.movement.projects_last_movement"]` を持つ（2026-12-15に実CLIで実測。記録・引当待ちの消化・引当の消費・最終移動の投影の四つ）。
- `tei integration-surface -workspace examples/stock-ledger` → `stage: in-transaction`・`viaCapability: stock.stock_item.apply_movement`・`onFailure: reject` を持つ接続として出る。宛先・認証・再試行は `not-derived` のままである（規則は「何が・いつ・どの能力を介して」だけを述べ、宛先を決めない）。
- `tei data-linkage -workspace examples/stock-ledger` → 別名 `stock` が `stock.movement`・`stock.stock_item` の2つのDataに届き、**選ばれているProviderとそれを選んだenvironment**を返す。`host`・`reachable` は `not-derived` のままである（宣言は格納先とProviderを述べるが、そのinstanceを提供するhostも到達性も述べていない）。

**実PostgreSQLで確かめた書込み**は [`tools/reference-stock-movement-slice`](../../tools/reference-stock-movement-slice/README.md) にある。記録と現在高の更新は同じトランザクションで行われ、片方だけが残ることはない。引出が在庫を超えるときと、在庫にないSKUの入出庫のときは**記録も現在高も残らない**（拒否が全体を取り消す）。

**していないこと。** 現在の実装は原子的な更新である。記録の後で別取引で現在高を動かす派生と、記録は成功したが現在高の更新に失敗したときの補償（取り消し記録）は実装していない。

## 物理

同じ `stock_core` データベースに4表を持つ。

| 表 | 主キー | 備考 |
| --- | --- | --- |
| `public.stock_warehouses` | `warehouse_id` | |
| `public.stock_items` | `stock_item_id` | 倉庫の列は Relation Storage が持つ |
| `public.stock_movements` | `movement_id` | 倉庫の列は Relation Storage が持つ |
| `public.stock_counts` | `stock_count_id` | |

`stock.warehouse.stock` と `stock.warehouse.movements` の親キー列（`warehouse_id`）は、Persistence Mapping ではなく Relation Storage が持つ。これは参照Workspaceの `sales.order.lines` と同じ形である。

## 関係の一意を物理制約で強制する

`stock.warehouse.stock.sku_unique`（倉庫の中で SKU が一意）は、**親キー付きの複合一意制約**（`warehouse_id` と `sku`）でデータベースが強制する。Persistence Mapping の `unique stock_items_warehouse_sku_key` がそれを宣言し、`tei desired-schema` の DDL に `UNIQUE ("warehouse_id", "sku")` が出る。`tei validate` はこの規則に `RULE_PHYSICAL_ENFORCEMENT_UNDECLARED` を出さない。同じ倉庫に同じ SKU を入れると `23505`（重複キー）で拒否され、別の倉庫の同じ SKU は通る（2026-12-18に実PostgreSQLで確認）。

以前は、SKU 単独の一意制約では別倉庫の正しいデータを拒否してしまうため強制できず、`warehouse_id` を併せた複合一意も「規則の属性と完全一致しない」として強制と認められなかった。親キー付きの複合一意を強制として扱う変更（`a55a8ec5c9`）の後、この規則は強制済みになっている。`stock_ledger_cli_cycle_real_db_test.go` は制約を外すと重複が保存でき、答えが変わることも確かめている（規則の宣言だけでは強制されないという限界の観測）。参照Workspaceの `sales.order.lines.line_number_unique` は物理制約が無く、`tei validate` が `RULE_PHYSICAL_ENFORCEMENT_UNDECLARED` を出す（こちらは未強制のまま）。

## 受入

`testdata/stock-ledger/` の Seed と独立 Expected を使う。

- `cmd/tei/stock_ledger_pg_test.go` が、使い捨て PostgreSQL に `desired-schema` の DDL と Seed を投入し、`tei view -environment` の行別三値・関係全体の答え・Coverage を `expected.json` と照合する。
- DSN 未設定なら SKIP する。**SKIP は成功ではない。** CI では DSN を設定して実行し、SKIP が残っていないことを確かめる。

### 手元で実行する

このディレクトリには**この例だけを動かす単体のコマンドがありません**。受入は `cmd/tei` の試験として書かれています。動かすには、次の三つを用意します。

1. **捨ててよい PostgreSQL のデータベースを一つ**。名前は `tei_stock_ledger_e2e` にします。試験はこの名前以外を受け付けません。
2. `TEI_VIEW_PG_DSN` にその接続文字列。
3. `TEI_VIEW_PG_CONFIRM_ISOLATED` に**同じデータベース名**。名前を二か所で突き合わせるのは、既存のデータベースへ誤って書き込む事故を防ぐためです。

```bash
createdb tei_stock_ledger_e2e
export TEI_VIEW_PG_DSN='postgres://<利用者>@localhost:5432/tei_stock_ledger_e2e?sslmode=disable'
export TEI_VIEW_PG_CONFIRM_ISOLATED=tei_stock_ledger_e2e
go test ./cmd/tei -run TestStockLedgerReadsRealPostgresThroughTheProductCLI -count=1 -v
```

WindowsのPowerShellでは、変数の入れ方が変わります。

```powershell
$env:TEI_VIEW_PG_DSN = 'postgres://<利用者>@localhost:5432/tei_stock_ledger_e2e?sslmode=disable'
$env:TEI_VIEW_PG_CONFIRM_ISOLATED = 'tei_stock_ledger_e2e'
go test ./cmd/tei -run TestStockLedgerReadsRealPostgresThroughTheProductCLI -count=1 -v
```

DSNを設定しない場合、試験は `TEI_VIEW_PG_DSN is unset; the stock ledger real PostgreSQL read was not run` で **SKIP** します（実測）。`ok` と出ても、実DBの読み取りは行われていません。

DDLとSeedだけを手で流したい場合は、`desired-schema` の出力を `psql` へ渡します。CLIの使い方は[TEIを動かす](../../docs/getting-started.md)の「PostgreSQLで期待状態と実際の状態を比較する」を参照してください。

### CLIだけで一巡する

この例を題材に、業務アプリの変更を `tei` のコマンドだけで最後まで通す受入が [`cmd/tei/stock_ledger_cli_cycle_real_db_test.go`](../../cmd/tei/stock_ledger_cli_cycle_real_db_test.go) にある。`TestStockLedgerSixStageCycleThroughTheProductCLI` は、[#7154](https://github.com/hat47x/tei-platform/issues/7154) が挙げた活動（モデル、検査、DB移行、生成、実行、確認）に加えて、変更と再生成までを同じ試行で確かめる。

1. 例の作業領域を一時ディレクトリへ写し、移行用の秘密を環境から受け取る宣言を足す（リポジトリの例は変更しない）。
2. `tei validate` が通る。
3. `tei db-introspect` と `tei plan-migration -version -write-version` が空のDBへの移行宣言を書き、`tei migration-apply` がそれを適用する。適用後に五つの表と履歴行を、コマンドの報告ではなく `information_schema` と履歴の表から独立に確かめる。
4. `tei view -environment` が実DBから明細を読み、Seedから手で決めた三値と一致する。
5. `tei target -build` が生成したバイナリの `-serve` が、同じ実DBの行に `/read` と画面で答える。画面の列・行・答えは1セルずつ独立した期待と照合する。画面の coverage は、宣言SQLとrelation storageの照合（共有判定）と同一トランザクションの物理検査（plain table・RLSなし・列一致）が通ったときだけ `complete` になり、RLSを一時的に有効にすると `partial` と理由へ戻ることも同じ受入で確かめる。生成の入口も両方確かめる: `tei target -plan` は読み取り専用で、`build` と `execution-verification` を `not-run` と名指し、manifest もバイナリも書かない。`tei target -build -verify` はSeedから手で決めた3ケース（on_hand 120／0／-15）をこの試行でビルドした実行ファイルに問い、全ケース一致のときだけ公開する。
6. 規則を一つ足して Application に登録し、`tei validate` と `tei view` がそれを受け、再生成したバイナリが新しい規則にも答える。新しい規則に反例が要るため、二回目の試行だけ在庫行の引当を負の値にして渡す。これは試験入力のデータ変更であり、設計の変更ではない。続けて、宣言した2入力 Operator の規則を上限と下限の両方で足す（「引当は手持ちを超えない」= `at-most`、「手持ちは引当以上」= `at-least`）。比較する二つの値と答えが生成画面の同じ行に出ることを裏表で確かめる。
7. 読取りQueryの並び順を一つ変えて再生成し、生成された reader が変わって、返る行の順も変わることを確かめる。規則だけでなく Query の Source が生成物に効いていることの確認である。
9. 関係全体の規則も、-rule で名指して生成する。倉庫内SKU一意（`stock.warehouse.stock.sku_unique`）は生成アプリの `/relations` と画面の「relation as a whole」表で答えと理由を出し、coverage が complete のときだけ「no two rows share the key」を満たすと読む。受入は三つの答えを画面のセルまで照合する: Seedは一意なので **satisfied**、物理一意制約を一時的に外して同一倉庫へ重複SKUを1行足すと **not-satisfied**（制約定義はカタログから読み戻して正確に復元する）、RLSを一時的に有効にして読み取りを partial にすると **undecided `relation-partially-read`**。受入ではさらに、readerを明示して `-rule` を省略した既定選択が同じrelation規則を選択に含め、`skippedRules` に残さないことを固定する。加えて行集合比較（`tei.number.every-at-most`／`some-above`）を関係規則として足し、`/relations` と画面の関係表、そして `tei view` の `perRelation` が、倉庫1（120・0・-15 → every=not-satisfied／some=satisfied）と倉庫2（40・75 → every=satisfied／some=not-satisfied）で同じ答えを返すことを照合する。
8. DBも変わる業務変更として、在庫行へ発注点を足す。空でないDBに対して `db-introspect`・`plan-migration -version ... -write-version`・`migration-apply` で**移行の2版目**を作って適用し、`information_schema` と履歴から列と2版を独立に観測する。その後、宣言Queryと規則を足して再生成し、発注点がNULLの行では比較が `undecided` になることを画面のセルまで照合する。

同じデータベースで実行する。`TEI_DATABASE_CREDENTIAL` へは同じ接続文字列を渡し、宣言された秘密の注入先として使う。

```bash
export TEI_DATABASE_CREDENTIAL="$TEI_VIEW_PG_DSN"
go test ./cmd/tei -run TestStockLedgerSixStageCycleThroughTheProductCLI -count=1 -v
```

この受入が示すのは、出荷CLIだけでこれらの段が順に通ることである。Ownerによる業務意味の受理、本番配備、生成物の運用、実Chromeでの表示は示さない。Seedの投入は試験入力であり、開発手順の一部ではない。

## 使っていない標準機構（発見した不足）

- ~~**一覧（browse Pattern）の実DB読み取り**~~ **解消。** `tei view -environment` が browse Pattern も読むようになった（PR #6817）。`stock_ledger.warehouse_movements_list` がその実例である。一覧の被覆は常に `partial` で、関係全体の規則は尋ねない。
- **Application を跨いだ規則の答え**: 一つの Application が複数の関係を持つと、規則の対象関係が揃わない限り `validate` が拒否する。現在は関係ごとに Application を分ける必要がある。
- **棚卸（stock_count）の記録と訂正**: 宣言だけがあって使われていなかった。棚卸を記録する能力（`stock.stock_count.record`）と、現在高を訂正する能力（`stock.stock_item.adjust_to_count`）、両者をつなぐ effect rule（`stock.stock_count.adjusts_on_hand`、`in-transaction`・`on-failure reject`）を足した。実PostgreSQLで確かめた書込みは [`tools/reference-stock-movement-slice`](../../tools/reference-stock-movement-slice/README.md) の「棚卸（stock count）も同じ形で書ける」にある。**訂正は同じ取引の中で行われる**: 棚卸を記録すれば現在高は実地に揃い、拒否されれば記録も現在高も残らない。実測では、数量97の棚卸で現在高が 100→97、数量0の棚卸で 97→0 に動くことを、独立した読み取りで確かめた。
- **引当（reserved）を動かす能力を足した（Issue #6085 の決着）**: `stock.reservation.place`（確保）・`stock.reservation.release`（解放）を宣言し、`stock.reservation` を Data として持つ。**待ちの方針**: 在庫不足でも受注を成立させる——空きが足りない引当は `waiting`（引当待ち）として記録され、拒否されない。**排他の単位は配備の選択**（`stock_config` の1行で切り替える）: `row` なら空きはその倉庫の行そのもの（`FOR UPDATE`）、`product` なら商品全体が一つの繋ぎで（取引スコープのアドバイザリロック）、**全量を単一の在庫行から確保できるときだけ placed**（最も空きの大きい行、同順は倉庫昇順）。1行で足りなければ **waiting で全行不変**——部分確保の placed は誤った成功であり、分割確保は明示的に非対応である（1件の引当が複数の行にまたがると、単一の記録から解放も消費もできない。#8276 の再レビューで修正）。待ちの消化は**倉庫＋SKUに局所**する（入荷した倉庫の待ちだけを消化する。商品単位の在庫融通は別の業務判断）。**待ちの消化は受付順**（reservation_id 昇順）で、空きが足りない引当に当たったらそこで止める（後の小さい引当を追い越さない）。消化は入荷の**同じ取引の中**で行う（effect rule `stock.movement.fulfills_waiting`、`in-transaction`・`on-failure reject`）。実PostgreSQLでの同時実行の実測は [`tools/reference-stock-movement-slice`](../../tools/reference-stock-movement-slice/README.md) の「引当（reservation）」にある。

**確定後に動く派生も足した**: 在庫行の投影 `lastMovementOn`（この行に最後に記録された入出庫の日付）は、原子性に関わらない値なので、`stage after-commit` で宣言する——記録の確定の後に別の取引で写り、派生が失敗しても記録の確定は戻らない（製品の effectlog の受領に失敗が記録され、独立した観測が可視性を確かめる。実測は [`tools/reference-stock-movement-slice`](../../tools/reference-stock-movement-slice/README.md) の「確定後に動く派生」にある）。

**ライフサイクルの残り2面（#6085 の後に足した）**: 出荷が引当を消費する（`movement` がどの引当を出荷したかを名指すと、現在高と引当を同じ取引で一緒に減らし `fulfilled` にする——`effect rule stock.movement.consumes_reservation`）と、解放が待ちを繰り上げる（解放で生まれた空きを、同じ取引の中で受付順の待ちに渡す——`effect rule stock.reservation.release.fulfills_waiting`）。**受注側（確定）と在庫側の鎖の継ぎ目はここで閉じる**: 受注が確定して引当を置き、出荷がその引当を消費するとき、両側の帳票は一枚の取引の中で一致する。受注側の application とこの台帳を横断 effect rule でつなぐ作業は、この継ぎ目に接続する位置として残してある。

## 振る舞い仕様（README駆動BDD）

S1〜S4 は実DBを使わず、在庫台帳の宣言とCLIの投影を確かめる。S5 は[使い捨てPostgreSQLの前提](#手元で実行する)が揃った場合に、既存の受入試験を名指しして実行する。前提がなければ S5 は `NOT RUN` となり、実DBの読み取りは未確認のまま残る。方法と限界は[README駆動BDD](../../docs/readme-driven-bdd.md)を参照する。

S5 の合格は製品CLIによる読み取りの証拠であり、生成物の起動を示さない。生成・ビルド・起動・HTTP応答は、同じ在庫台帳の[CLI一巡受入](#cliだけで一巡する)が別に確かめる。

```bash
go run ./tools/readme-bdd -readme examples/stock-ledger/README.md
```

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| S1 | 在庫台帳の宣言は製品の検証を通る | `tei validate` の成功契約（2026-12-15に実測: 終了コード0・末尾`ok`） |
| S2 | 入出庫の記録は、記録・現在高・引当待ち・引当消費・最終移動の四つのeffect ruleを介し、業務キーと前提条件を持つ | `tei operations` の実測（2026-12-15。本README §現在高は入出庫と一緒に動く・§使っていない標準機構の記述） |
| S3 | 現在高の更新は `in-transaction`・`stock.stock_item.apply_movement` 経由・`on-failure reject` であり、宛先・認証・再試行を発明しない | `tei integration-surface` の実測（2026-12-15: `records_on_hand` 接続と `not-derived` の配送欄） |
| S4 | 別名 `stock` は入出庫と在庫行の2 Data・2表に届き、Providerは`postgres`/`development`、hostと到達性は`not-derived`である | `tei data-linkage` の実測（2026-12-15。本README §現在高は入出庫と一緒に動く） |
| S5 | 倉庫を指定した入出庫明細は実DBの対象行を完全被覆し、数量・日付の答えを返す。基準日が欠ける場合は、その項目を理由として未決定を返す | [Seed](../../testdata/stock-ledger/seed.sql) と [独立Expected](../../testdata/stock-ledger/expected.json) を使う [既存の実DB受入](../../cmd/tei/stock_ledger_pg_test.go) |

S5 を実行する場合は、使い捨てDBの2変数に加え、`TEI_README_BDD_STOCK_LEDGER` を空でない値（例: `1`）に設定する。試験はスキーマを作成・削除するので、共有DBや本番DBでは実行しない。環境変数があっても接続できなければ失敗する。Go の終了コードだけでは試験なし・SKIP を区別できないため、試験と入出庫の副試験の合格行も照合する。

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "S5-postgres-warehouse-movements",
  "constraint": "S5",
  "kind": "normal",
  "cwd": ".",
  "requires": {
    "env": ["TEI_README_BDD_STOCK_LEDGER", "TEI_VIEW_PG_DSN", "TEI_VIEW_PG_CONFIRM_ISOLATED"],
    "reason": "使い捨てPostgreSQLで在庫台帳の実DB受入を実行する"
  },
  "argv": ["go", "test", "./cmd/tei", "-count=1", "-v", "-run", "^TestStockLedgerReadsRealPostgresThroughTheProductCLI$/^movements_per_warehouse$"],
  "timeoutSeconds": 600,
  "expect": {
    "exitCode": 0,
    "stdoutContains": [
      "--- PASS: TestStockLedgerReadsRealPostgresThroughTheProductCLI (",
      "--- PASS: TestStockLedgerReadsRealPostgresThroughTheProductCLI/movements_per_warehouse ("
    ]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "S1-ledger-validates",
  "constraint": "S1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "validate", "-workspace", "examples/stock-ledger"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutEndsWith": "ok"
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "S2-record-operation-effects",
  "constraint": "S2",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "operations", "-workspace", "examples/stock-ledger", "-application", "stock_ledger"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "schemaVersion": "tei.operations.operation-surface/v0",
      "effect": "read-only",
      "application": "stock_ledger"
    },
    "stdoutJSONArrayContains": [
      {
        "path": "operations",
        "match": {
          "id": "stock_ledger.create.stock.movement",
          "kind": "create",
          "target": "stock.movement",
          "origin": "overridden",
          "overriddenBy": "stock_ledger.record_movement",
          "binding": "stock.movement.record",
          "autonomy": "attended",
          "effects": ["create:stock.movement"],
          "preconditions": ["stock.movement.moved_on_not_after_counted_on", "stock.movement.quantity_positive"],
          "effectRules": [
            "stock.movement.records_on_hand",
            "stock.movement.fulfills_waiting",
            "stock.movement.consumes_reservation",
            "stock.movement.projects_last_movement"
          ]
        }
      }
    ]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "S3-on-hand-in-transaction",
  "constraint": "S3",
  "kind": "boundary",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "integration-surface", "-workspace", "examples/stock-ledger"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "schemaVersion": "tei.operations.integration-surface/v0",
      "effect": "read-only"
    },
    "stdoutJSONArrayContains": [
      {
        "path": "connections",
        "match": {
          "ruleId": "stock.movement.records_on_hand",
          "trigger": "stock.movement.record",
          "stage": "in-transaction",
          "effectKind": "update",
          "effectData": "stock.stock_item",
          "viaCapability": "stock.stock_item.apply_movement",
          "onFailure": "reject",
          "delivery": {
            "destination": "not-derived",
            "messageFormat": "not-derived",
            "authentication": "not-derived",
            "retry": "not-derived",
            "idempotencyKey": "not-derived",
            "deliveryReceipt": "not-derived"
          }
        }
      }
    ]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "S4-data-linkage-declared",
  "constraint": "S4",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "data-linkage", "-workspace", "examples/stock-ledger"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutJSONSubset": {
      "schemaVersion": "tei.operations.data-linkage/v0",
      "effect": "read-only"
    },
    "stdoutJSONArrayContains": [
      {
        "path": "links",
        "match": {
          "data": "stock.movement",
          "table": "public.stock_movements",
          "targetDatabase": "stock_core",
          "access": "read-write",
          "provider": {
            "selected": "postgres",
            "environment": "development",
            "host": "not-derived",
            "reachable": "not-derived"
          }
        }
      },
      {
        "path": "links",
        "match": {
          "data": "stock.stock_item",
          "table": "public.stock_items",
          "targetDatabase": "stock_core",
          "access": "read-write",
          "provider": {
            "selected": "postgres",
            "environment": "development",
            "host": "not-derived",
            "reachable": "not-derived"
          }
        }
      }
    ]
  }
}
```

## この例のフィーチャ索引

`semantic/stock/index.tei.md` は、この例の四つの設計資産（在庫の記録と三つの規則）を
一つのフィーチャ `stock` としてまとめ、読み順を `entry` で宣言しています。

```sh
go run ./cmd/tei project-index -workspace examples/stock-ledger
go run ./cmd/tei project-index -workspace examples/stock-ledger -trace stock -format text
```

この作業領域は `semantic` のほかに `plugins`・`applications`・`databases`・`environments`
も読みますが、フィーチャ索引が読むのは `semantic` だけです。`-format text` の被覆は
その区別を数字で示します。

```
被覆: 索引された root（semantic）の 5 ファイルをすべて所有（管理対象 42 ファイルのうち 37 は索引の対象外）
```

索引は意味の正本ではありません。規則の定義はそれぞれの Source にあり、
`tei validate` の答えは索引を足しても変わりません。

<!-- project-index:start -->
## 設計資産の読み順

- [在庫](semantic/stock/index.tei.md) — 在庫の記録と、在庫数・移動日について述べる三つの規則。（読み順 1）
  - 最初に読む: [semantic/stock/stock.tei](semantic/stock/stock.tei)
  - 最初に読む: [semantic/stock/count-rules.tei.md](semantic/stock/count-rules.tei.md)
  - 最初に読む: [semantic/stock/on-hand-rules.tei.md](semantic/stock/on-hand-rules.tei.md)
  - 最初に読む: [semantic/stock/movement-date-rules.tei.md](semantic/stock/movement-date-rules.tei.md)
<!-- project-index:end -->
