# 演算子の行集合例の `presence` セルは、#6221 で既にセル位置へ拒否されていた（2026-12-01、第111ラウンド）

- 解消: [#6198](https://github.com/hat47x/tei-platform/issues/6198) を**実CLIで検証して close**（修正は #6221 が既に統合済み）
- 前段: [第110ラウンド](../TEI_DOGFOODING_ROUND110_DIAGRAM_TITLE_MOJIBAKE_2026-11-29/README.md)
- 状態: **issue は OPEN のままだったが、受入条件は現mainで満たされていた。**

## 1. 目的

目的文の「CLI利用主体で自律的に計画～検証」を、未使用の面 **演算子の行集合例（`<!-- tei: cases of … -->`）** で実行した。#6198 が「presence 入力の無効な本文セルをセル位置で拒否しない」と主張していたので、**現mainで実測した。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `6d94f8cb0`（`origin/main`） |
| CLI実行物 | `sha256:2fd3918dc4b7ca35f185c1dcafe97405e90d35fa3de2fe27a628a124d260c523` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 修正は既に main に入っていた

`883fea73c`（**PR #6221**、`fix(examples): 行集合の例のセルも、宣言した型でセルの位置で拒否する`）が `attachOperatorRowCases` に型別のセル検査を足していた。**issue は OPEN のままだったが、実装は存在した。**

```go
if inputType == semantic.OperatorInputPresence {
    if !semantic.IsOperatorCasePresenceWord(text) {
        return fail(span, fmt.Sprintf(
            "operator %s reads input %q as presence, so its row %d cell %q must be %s or %s",
            operator.ID, name, rowIndex+1, text,
            semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent))
    }
    continue
}
```

**`span` は `table.CellSpans[rowIndex][name]` から取られている。**

## 4. 実CLIで受入条件を測った

| ケース | 結果 |
| --- | --- |
| `present` / `absent` / `not-fetched` / `present` | **ok** |
| 先頭セルを `true` に変更 | **PARSE_ERROR** `operator-cases.tei.md:6:3`、`must be present or absent` |
| 先頭セルを `"absent"` に変更 | **PARSE_ERROR** 同じ `6:3`、`must be present or absent` |
| 空欄 | **ok** |
| `over no rows`（mark に記述） | **ok** |
| **宣言と表を別 source に分けた** | **同じ `6:3` を指す** |
| 結果不一致 | **`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`**（`PARSE_ERROR` とは別） |

**受入条件は満たされていた。**

## 5. 途中で2回、私の再現手順が違っていた

1. **`.tei.md` に `tei.rule-authoring/v0` と `tei.authoring/v1` の両方を選んだ** → `TEI_MD_PARSER_AMBIGUOUS`。**1 source を読める言語は1つだけ**という正しい拒否。
2. **`tei.authoring/v1` だけで operator を `.tei` に書いた** → `expected type, data, capability, ...`。**operator は rule-authoring の構文**であり、authoring の `.tei` には書けない。

**正しい形は `tei.authoring/v1` を選び、operator 宣言も表も `.tei.md` の `tei` fence／mark で別 source に書くこと。** これで受入条件どおりに動いた。

## 6. 任意テキストの診断は1段早い（記録するが起票しない）

`banana` は**表を読む段階で** `input "value" of row 1: "banana" is not a value any type here writes` となり、`present/absent` は案内されない。**理由は署名がまだ無く、任意テキストを型なしで拒否しているため**。

**ただし #6198 が明示した受入条件は `true` と引用付き `"absent"` の2件**であり、その2件は `present/absent` を案内する。**任意テキストの診断改善は別の設計判断**なので、本ラウンドでは起票しない。

## 7. 委任の状況

- **Step 3.7 Flash** に独立レビューを依頼（`--approval-mode auto`）。
- **Step 5 Preview** にも独立レビューを依頼したが、**返った内容は別ツール（repository-dependency-report）のレビューで、#6198 の回答ではなかった**。**委任先の出力は事実として使わず、本ラウンドの判定は私自身の実CLI測定による。**

## 8. NOT RUN

- 修正・正負試験（**修正は不要だった**）。
- `crud-cell`・`rea-*`。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 9. 位置付け

**「issue が OPEN でも、現mainでは既に直っている」ことを実測で判定した回**である。**本文を信じて未解決扱いを続けるのではなく、受入条件を1件ずつCLIで確かめた。** 再現手順を2回間違えたことも、**言語選択と operator 構文の置き場所を学ぶための実測**として記録した。
