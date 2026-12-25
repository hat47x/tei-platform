# 補償は契約から導けない（2026-12-16）

worktree `tei-wt-comp15`、branch `feat/compensation-contract-gap-1216`、base `f2b3bcb35e`。

## 選んだ課題

目的の「通信断や結果不明に対して照会を優先し、**再送や補償の条件を実際の契約から判断**する」のうち、再送は #9048 で契約の宣言から根拠を読むようにした。**補償**は未着手で、公開契約（OpenAPI）は補償・取消を標準で宣言しない。本作業は新しい機構を足さず、**契約と取込みの両方を読んで「補償は導けない」ことを試験で固定**し、消費側が沈黙から取消操作を発明しないようにする。

## 実測（実データ・独立Expected）

| 検査 | 結果 |
| --- | --- |
| 出荷exampleの公開文書が宣言する操作は1件だけ（`POST /supply/answers`）。同じ経路を共有する別操作は無く、取消操作は宣言されていない | PASS |
| 公開文書自身が `unresolved` に「成功時の答えは導出していない」（subject=outcomes, reason=not-derived）と述べる | PASS |
| **取込み側（`operations.ReadExternalContract`）は、その文書自身の未解決を運ばない**（`Unresolved` は空）。取込みの沈黙は「文書が outcome を述べている」証拠にならない | PASS |
| 取込みが運ぶ authority limits は取消・補償を主張せず、`external-contract-is-a-read-only-import`・`a-declared-endpoint-is-not-a-currently-callable-provider`・`a-read-schema-is-not-accepted-meaning` を述べる | PASS |

## 区別の保持

- **API受理・実行・観測・業務確定**: 契約が述べるのは経路・型・状態コードの宣言まで。補償の存在も、取消の実行権限も、業務確定も述べない（`externalEffect=unknown` のまま）。
- **照会優先**: 結果不明は照会（`lookup-not-found`/`lookup-observed`/`lookup-error`）で分け、観測は適用済みと読まない（#8996）。
- **再送と補償**: 再送は契約の冪等ヘッダー宣言で根拠を読む（#9048）。補償は**契約から条件を導けない**ので、実行するか・何を戻すかは消費側の業務判断であり、宣言された `effect-rule` の補償段と消費側の記録で扱う。

## 非主張

- 補償の実行（取消操作の呼出し、effectcommit での補償記録）は未実施。
- 補償条件をTEIの宣言で表す機構（U15周辺）は未決判断。
- 第三者サービス・TLS・実DBは範囲外（相手はローカル `httptest`）。
