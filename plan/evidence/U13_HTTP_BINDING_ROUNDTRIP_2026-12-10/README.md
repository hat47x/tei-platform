"""Record the U13 round-trip evidence in the dogfooding evidence directory.

The evidence directory is the sanctioned place for verification records
(plan/evidence). The round trip ran the shipped CLI on a synthetic workspace:
tei validate ok, tei operation-api derived the path. The reference workspace's
submit capability declares no effect, so its update operation honestly stays
not-derived — that finding is part of the record.
"""

import io

P = "plan/evidence/U13_HTTP_BINDING_ROUNDTRIP_2026-12-10/README.md"
io.open(P, "w", encoding="utf-8", newline="\n").write(
    """# U13 http-api結合の往復実測（2026-12-10）

保証境界 §7 U13 の候補判断A（interaction `command <capability>` への `bind http-api`）を実装した3コミット（ef2e3d088・39129bbb4・bf956aa43）の往復実測。

## 合成Workspaceでの往復（出荷CLI）

`reference/workspace` を複製し、`submit-order.tei` に `bind http-api` を、`sales.order.submit` に `effect update sales.order` を宣言した作業領域で出荷CLIを実行した。

| コマンド | 結果 |
| --- | --- |
| `tei validate` | **ok**（exit 0。既存の警告3件は変更前からある歴史的契約の警告） |
| `tei operation-api`（update操作） | `x-tei-transport.binding = "http-api"`、`paths = {"/orders/{order_id}/submit": {post …}}`、`operationId = order_entry.update.sales.order` |

`secret` を宣言しない結合では `security` は `not-derived` を維持した（空の要求は「認証不要」と読めるため）。

## 参照Workspaceは据え置いた

参照Workspaceの `sales.order.submit` は **effect を宣言していない**。surface の標準CRUDは effect から操作を導出するため、update操作の `binding` は空であり、`operation-api` は **not-derived のままが正** だった。

合成Workspaceの往復は、実装した検査（構文の拒否・World検査・導出）が **出荷CLIの経路で** 通ることを実測する。参照Workspaceへ effect を足すのは意味の変更であり、所有者の検収対象として据え置く。

## 実装の所在

| 受入条件 | 実装 |
| --- | --- |
| 重複経路・未宣言capability・入口語彙外をSource位置付きで拒否 | `internal/syntax/application_pattern.go` `parseCommandBinding`、`internal/validation/application_pattern.go` `validateCommandPatternInteraction`・`duplicateBindingRoutes` |
| `no_invented_behaviour_test.go` が導出後も通る | `TestNoProjectionInventsConnectionBehaviour` 全サブテストPASS（operation-api・application-apiを含む） |
| Workspaceでの往復 | 上表の合成Workspace（この記録の対象） |
| 合成Workspaceの `tei validate` | 上表 ok |

## 検査（負例）

| 検査 | 落ちるもの |
| --- | --- |
| `TestParseCommandBindingRejectsAnUnknownEntry` | 語彙外の入口 |
| `TestParseCommandBindingRejectsAnEntryWithoutATransport` | gui-formなど結合を持たない入口 |
| `TestParseCommandBindingRejectsDuplicateEntries` | 同一入口の二重結合 |
| `TestParseCommandBindingRejectsAnUnknownMethod` / `BodyFormat` | 閉じた動詞・形式の外 |
| `TestParseCommandBindingRequiresARouteAndAMethod` | 経路・動詞の欠落 |
| `TestValidateCommandPatternRejectsAnEntryWithoutATransport`（validation） | World水準の入口検査 |
| `TestValidateCommandPatternRejectsADuplicateRoute` | アプリ内の経路重複 |
| `TestValidateCommandPatternRejectsAnUnknownSecret` | 未宣言のsecret名 |
| `TestValidateCommandPatternStillRefusesScreenInteraction` | command Patternのscreen要素 |
""")
print("evidence recorded")

## CLI_JSON_OUTPUT_CONTRACT の追従は不要（2026-12-10実測）

設計文書の受入条件に「`CLI_JSON_OUTPUT_CONTRACT` の追従」がある。[`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md`](../../design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md) を確認した結果:

- **`operation-api`・`application-api` は契約の表の対象外**（同文書の末尾に明記。`tei.commands` に載る投影ではない）
- 結合で欄が増える **`interaction command` のJSON** は、World水準の生成物（`reference/world.json`）にしか出ない。参照Workspaceは結合を宣言しないため基準記録は変わらない（`reference-golden` は #8209・#8236・#8267 の統合CIで通過）

**結論: 契約表の追従は不要。** 結合を宣言するWorkspaceが `world.json` を出す運用に入る段階で、`tei.commands` の対象になるかを改めて判断する。
