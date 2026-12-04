# 宣言一つで機能が一つ増えることの実測（`tei recipes`、2026-12-03）

- 対象: 標準Recipeの構成状態投影（[設計](../../design/STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md)）
- 位置づけ: **実行記録**。Ownerの意味受理・製品受入ではない。
- 実行環境: Windows、Go 1.27.0、latest main `b910333a93` の worktree
- 対応: [#1127](https://github.com/hat47x/tei-platform/issues/1127)、[#3796](https://github.com/hat47x/tei-platform/issues/3796)

## 1. 何を測ったか

標準化の目的は「**少量の宣言から実用的な機能を構築できること**」である。この記録は、その主張を一つの形で測る。**参照Workspaceへ宣言を一つだけ足し、`tei recipes` の応答が何から何へ変わるか**を、足す前と後で比べる。

対象は `repair_intake` にした。このApplicationは `repair_intake.customer_reference` を宣言しているが、名指す `customer.customer` にpersistence mappingが無いため、`tei recipes` は次のように答えていた（規則v2）。

```json
"compositions": [],
"unreached": [{ "pattern": "repair_intake.customer_reference", "reason": "no-persistence" }],
"summary": { "compositions": 0, "usable": 0, "unreached": 1, "operations": 0 }
```

## 2. 足した宣言

`databases/master-data/persistence/customer.tei` を一つだけ足した。内容は既存の `sales-core/persistence/order.tei` と同じ形である。

```text
persist master_data.customer {
    database master_data
    semantic customer.customer
    table public.customer

    column customer.customer.customer_id -> customer_id storage int64 required
    column customer.customer.name -> name storage varchar required

    primary-key customer.customer.customer_id
}
```

**意味の宣言も、Patternの宣言も、Applicationの宣言も変えていない。** 足したのは物理の対応（persistence mapping）一つだけである。

## 3. 何が変わったか

| | 足す前 | 足した後 |
| --- | --- | --- |
| `compositions` | 0 | 1（`customer.customer`） |
| `state` | — | `usable` |
| `operations` | 0 | 2（`list`・`read`） |
| `unreached` | 1（`no-persistence`） | 0 |

足した後に現れた操作IDは次の2つで、これは `tei operation-contract` へそのまま渡せる。

```text
repair_intake.list.customer.customer
repair_intake.read.customer.customer
```

元の宣言 `repair_intake.customer_reference` は、`unreached` から `declarations` へ移った（`via: relation`、`subject: customer.customer`）。**宣言は消えていない。届く先ができただけである。**

`validate` の結果は `ok` で、既存のwarning（`sales.order_line` の物理一意制約の未宣言など）は変化していない。この追加は他のDataへ影響していない。

## 4. この観測が示すこと

- **宣言一つが機能一つ（この場合は一つのDataの読み取り機能）に対応する。** 物理の対応を一つ書くと、そのDataを読む標準操作が導出され、`usable` になった。
- **`unreached` は次の一手を指す欄として働く。** `no-persistence` という理由がそのまま「何を書けば届くか」を示しており、書いた後にその欄から消えた。
- **投影は前後で同じ規則を使っている。** 変わったのは入力の宣言だけで、`tei recipes` の規則（v2）も操作面の導出規則も変えていない。

## 5. この観測が示さないこと

- **実行できること。** `usable` は「`list` と `read` が導出された」以上の意味を持たない。実DB・実Provider・権限・画面は未検証である。
- **このpersistence mappingが正しいこと。** 表名・列名・型は、この記録のための合成である。実際の `public.customer` の定義と照合していない。
- **意味の受理。** 追加したのは物理の対応であり、`customer.customer` の意味や `repair_intake` の業務上の正しさをOwnerが受理したわけではない。
- **記述量の比較。** この記録は宣言の行数を測っていない。省記述性の比較は別の観点である。

## 6. 再現手順

同じことを手元で確かめる手順である。`<dir>` は作業用の空ディレクトリ。

```sh
# 1. 参照Workspaceを複製する（正本は書き換えない）
cp -r reference/workspace <dir>/ws

# 2. 足す前の状態を見る
go run ./cmd/tei recipes -workspace <dir>/ws -application repair_intake
#    compositions: 0, unreached: 1 (no-persistence)

# 3. 宣言を一つ足す（上の §2 の内容を
#    <dir>/ws/databases/master-data/persistence/customer.tei に置く）

# 4. 足した後の状態を見る
go run ./cmd/tei recipes -workspace <dir>/ws -application repair_intake
#    compositions: 1 (customer.customer, usable), operations: 2, unreached: 0

# 5. validateが通ることを確かめる
go run ./cmd/tei validate -workspace <dir>/ws
```

機械で固定した同じ観測は `internal/operations/recipe_test.go` の `TestStandardRecipesOneDeclarationBuysOneFunction` にある。この試験は参照Workspaceを一時ディレクトリへ複製し、同じ一つの宣言を足して、上と同じ前後の値と操作IDを照合する。期待値は宣言の組から書いており、実行出力から逆算していない。
