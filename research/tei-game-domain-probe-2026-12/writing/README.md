# 執筆ワークフローへのTEI適用probe（異ジャンル実証）

[Cultural Substrate Weaving](https://github.com/hat47x/cultural-substrate-weaving) の受け渡し記録を、ゲーム領域と同じ三つ組（TEI宣言・規則・独立期待値）で読めるかを確かめるread-onlyの試作です。
研究上の整理は[ゲームデザイン研究とTEIの対応整理](../../../plan/research/GAME_DESIGN_RESEARCH_CORRESPONDENCE_2026-12.md)にあります。

## このprobeがすること

- 執筆ワークフローの受け渡し記録（入力・実行・断片・作者の決定）をTEI宣言で読む。
- 帰属ラベルと決定種別の列挙を実データと照合し、集合外を`Finding`として報告する。
- ordinal の区間規則を、fixtureの5件に対して判定する。

**fixtureの性格を限定します。** `cswprobe/testdata/handoff_v0.json` は、先行probeが
執筆ワークフローの構造を写すために作った**合成の記録**です（`model_ref` が
`synthetic-proposal-model`、`author_ref` が `author:synthetic` と、文書自身が明示しています）。
実在の執筆セッションの記録ではありません。**「実在ワークフローの受け渡し記録」というより、
「実在ワークフローの区別を写した合成fixture」です。**

**宣言は先行probeの縮小版です。** 先行probe（`research/tei-cross-domain-probe-2026-11/csw/`）が
持つ `bodyRef`・`rationaleSha256`・relation key の指定を省いています。本文の所在と
根拠のハッシュは運用上重要なので、**この省略は本probeの限界であり、統一すべきではありません**。

## このprobeがしないこと

- SKILL.mdの執筆手順を変更しない。断片の本文を型に入れない。執筆の意味を分類しない。
- 仮説・問い・比較結果を固定のカテゴリにしない。
- 製品の意味DSLを変更しない。

## 構成

| パス | 内容 |
| --- | --- |
| `workspace/` | `StudyInput`・`StudyRun`・`CandidateFragment`・`AuthorDecision` の宣言と、ordinal の区間規則＋例の表 |
| `cswprobe/handoff.go` | 受け渡し記録の読み取り、列挙外の報告、区間外の報告 |
| `cswprobe/testdata/handoff_v0.json` | 実在ワークフローの受け渡し記録（2入力・2実行・5断片・2決定） |

## 実行

```bash
go test ./research/tei-game-domain-probe-2026-12/writing/...
go run ./cmd/tei validate -workspace research/tei-game-domain-probe-2026-12/writing/workspace -json
```

## この実証が示すこと

三つ組はゲーム固有のパターンではなく、**識別子・列挙・関係・規則・独立期待値**という構造であれば、記録の種類が違っても成立します。ゲーム領域と執筆領域で共通なのは構造であり、項目名ではありません。

## 未実施

SKILL.mdの執筆セッションへの適用、著者による意味受理、3種目以上のジャンル実証、実ゲームプレイ観測です。