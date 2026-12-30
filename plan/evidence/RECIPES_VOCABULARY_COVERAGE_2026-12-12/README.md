# 閉じた語彙が実在の Workspace でどこまで現れるかの実測（2026-12-12）

- 対象: 標準Recipeの構成状態投影（[設計](../../design/STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md)）
- 位置づけ: **実行記録と実測**。語彙の定義を変える判断ではなく、実測と、実測で埋まらない語彙の理由の記録。
- 実行環境: 実HEAD `e3eb9081`、規則 v7、Windows、実CLI（`tei recipes`）
- 生データ: `raw/`（shipped 6 Workspace・実験6ケース。実験ケースは `reference/workspace` の写しへの**一つの宣言変更**だけを行う）

## 1. なぜ測ったか

設計文書は `state` を3語（`usable`・`partial`・`blocked`）、`unreached` の理由を5語（`no-persistence`・`capability-without-effect`・`relation-unresolved`・`missing-semantics`・`unsupported-kind`）の**閉じた語彙**として述べている。ところが shipped の実 Workspace がどの語を実際に出すかは測られていなかった。閉じた語彙のうち実在で出ない語が「条件が厳しいだけ」なのか「そもそも届かない」のかは、読者にとっても設計にとっても別の事実である。

## 2. shipped の実 Workspace の走査

| Workspace | compositions | 観測した `state` | 観測した `unreached` 理由 |
| --- | --- | --- | --- |
| `reference/workspace` | 2 | `usable`×2 | `no-persistence`×2, `capability-without-effect`×1 |
| `examples/stock-ledger` | 5 | `usable`×5 | （なし） |
| `examples/shop-catalog` | 3 | `usable`×3 | （なし） |
| `examples/xtea-lowcode` | 4 | `usable`×4 | （なし） |
| `examples/regulation-governance` | 8 | `usable`×8 | `no-persistence`×2 |
| `examples/first-capability-effect` | 0 | （なし） | `no-persistence`×1 |

**結果**: `state` は `usable` のみ（**`partial`・`blocked` は 0件**）。`unreached` の理由は `no-persistence`（5件）と `capability-without-effect`（1件）のみで、**`relation-unresolved`・`missing-semantics`・`unsupported-kind` は 0件**。

## 3. 実宣言からの到達性（写しへの最小の宣言変更で試す）

各ケースは `reference/workspace` の写しに**一箇所だけ**変更を加えた。期待は宣言の読みから手で決め、出力は生データで残す。

| 語彙 | 試した宣言の変更 | 結果 | 根拠の生データ |
| --- | --- | --- | --- |
| `relation-unresolved` | `reference` pattern が存在しない Relation（`sales.order.missing_relation`）を名指す | **届く** — `order_entry.orphan_reference` が `relation-unresolved` で `unreached` に載り、他の読みは変わらない | `raw/case-c-relation-unresolved.json` |
| `partial` | データベース別名の `access` を `read` から **`write`**（書き込み専用）へ変える（`sales.order_line` の組） | **届く** — `sales.order_line` が `partial`（操作は `create`・`update`、`list` は conflict gap） | `raw/case-f-partial-write-only-alias.json` |
| `partial`（別経路） | 上と同じ `access write` に加え、主キーの無い Persistence mapping を足す | **届く** — `customer.customer` が `partial`（操作は `read` のみ） | `raw/case-g2-partial-one-operation.json` |
| `missing-semantics`（構成の gap として） | 主キーの無い Persistence mapping を足す | **届く（gap として）** — 組に `read:missing-semantics` の gap が付く（`unreached` の理由としては出ない） | `raw/case-b-missing-semantics-gap.json` |
| `missing-semantics`（`unreached` の理由として） | `browse` pattern が `data` を名指さない | **届かない** — ローダーが `browse pattern … requires data` で拒否（終了コード2、`WORKSPACE_LOAD_FAILED`） | `raw/case-d-unreached-missing-semantics-refused.json` |
| `unsupported-kind` | `export` という本規則の語彙外の Pattern kind を宣言 | **届かない** — ローダーが `unsupported application pattern kind "export"; valid kinds are browse, record, reference, command, header-detail` で拒否（終了コード2） | `raw/case-e-unreached-unsupported-kind-refused.json` |
| `blocked` | （書き込み専用別名＋主キー無し mapping でも `read` が導出され `partial` に留まる） | **未観測・実宣言からの到達は確認できていない** — 組は必ず Persistence mapping から作られ、mapping は読み・書きのどちらかの操作を導出するため、操作ゼロの組が見つからない | `raw/case-f`・`raw/case-g2`（いずれも `partial`） |

### この表が示すこと

- **`relation-unresolved`・`partial` は実在の宣言から届く。** `partial` の条件は「`access write`（書き込み専用）の別名の下の Data」であり、`list` の導出が conflict gap で止まるために `list`+`read` が揃わない。
- **`missing-semantics` と `unsupported-kind` は、ローダーが先に拒否するため、読み込み可能な Workspace の `unreached` には現れない。** この2語は投影の語彙としては閉じているが、実在の宣言経路では到達しない（`missing-semantics` は構成の `gaps` の理由としてのみ現れる）。
- **`blocked` は実宣言から届く例を見つけられていない。** 組は必ず1つ以上の操作を導出する経路（読み側か書き側）を通るため、操作ゼロの組を実宣言で作れない。

## 4. この記録が示さないこと

- **語彙を削る判断**。`missing-semantics`・`unsupported-kind`・`blocked` を語彙から外すかは設計の判断であり、本記録は「実在の宣言経路では到達しない」という事実だけを残す。投影は合成の World を直接受けられるため、語彙は API 契約として閉じたまま保ち得る。
- **実行許可・実DB・実Provider・画面・Owner の意味受理**。本記録は宣言を読む投影だけを測る。
- 実験ケースの表名・列名は合成であり、実DBにその表があることの証明ではない。

## 追記（2026-12-13）: 規則v8 で読みが変わる箇所

この記録は規則v7 の観測である。raw は書き換えない。規則v8（宣言だけの操作を carried に数えない、W3-F1、#8608）では、次の三つの読みは raw のままでは言えない。

1. **case-g2 の 
ead が導出されている**: raw では order_entry/customer.customer の 
ead は**宣言だけ**（gaps に「declared pattern ... has no derived read operation」）。v8 では carried 0 となり `blocked` になる。
2. **`blocked` は実宣言から届かない**: v7 の raw だけからは届かなかった。v8 は carried だけを数えるため、keyless mapping ＋ 書き込み専用別名（case-g2）で `blocked` に届く。
3. **case-f の対象は sales.order_line**: raw の対象は **customer.customer** である。

v8 の実 CLI 記録は[規則v8（宣言だけの操作を carried に数えない）の実 CLI 記録](../RECIPES_V8_DERIVED_ONLY_2026-12-13/README.md)を参照。
