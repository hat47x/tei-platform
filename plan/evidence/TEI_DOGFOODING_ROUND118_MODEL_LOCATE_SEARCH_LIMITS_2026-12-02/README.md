# model locate / model search の制限・診断・網羅性の主張を実CLIで検証した（2026-12-02、第118ラウンド）

- 判定: **欠陥は見つからなかった。** 実測した主張はすべて成立した
- 前段: [第117ラウンド](../TEI_DOGFOODING_ROUND117_REA_INTAKE_OUTPUT_OVERWRITE_2026-12-02/README.md)
- 状態: **`model locate` と `model search` の limit・offset・truncated・kind 網羅の主張を確認。1件の測定ミスを自己記録。**

## 1. 目的

未使用の面 `model locate` / `model search` を使い、**help と doc が主張している制限・網羅性の性質**を実CLIで検証した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `51868296b`（`origin/main`） |
| CLI実行物 | `sha256:73e3e3ee0903f7cccc8600c7c6af04f279f4e8fc8496c9ed416ca47ca4914f6a` |
| Workspace | `reference/workspace` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 主張はすべて成立した

### model locate

| 主張（help/doc） | 実測 | 判定 |
| --- | --- | --- |
| `-limit` は各 list の最大件数 | limit=1 → children entries=1 / siblings entries=1 | **成立** |
| `-limit` 範囲外は拒否 | `-limit 0` → `INVALID_ARGUMENT`「must be between 1 and 500」 | **成立** |
| 既定は50 | limit field=50 | **成立** |
| 打ち切りは `omitted` で判別できる | limit=1 → total=9 omitted=8 / total=8 omitted=7 | **成立** |
| `-expected-fingerprint` 一致で通る | 一致 → ok | **成立** |
| `-expected-fingerprint` 不一致で fail | `sha256:00` → `STALE_SNAPSHOT` | **成立** |
| 未知 kind は拒否 | `frobnicate` → `SUBJECT_NOT_FOUND` | 成立（kind の一覧は案内しない） |

### model search

| 主張（help） | 実測 | 判定 |
| --- | --- | --- |
| `-limit` は hits の最大件数 | limit=1 → hits=1 | **成立** |
| `total` は limit に影響されない | limit=1/2/default すべて total=53 | **成立** |
| `subjectCount` は limit に影響されない | すべて subjects=24 | **成立** |
| `-offset` は最後を超えると clamp | offset=99999 → offset=53, hits=0 | **成立** |
| `truncated` は paging 打ち切りではない | limit=1 で omitted=52 のとき truncated=false | **成立（doc 明記どおり）** |
| 検索できない7 kind は0件で返る | migration/application-release/database-release/solution-release/database/environment/persistence-mapping すべて total=0 hits=0 | **成立** |
| 未知 kind は受入集合を列挙して拒否 | `frobnicate` → `INVALID_ARGUMENT`＋全 kind を列挙 | **成立** |

## 4. 測定ミス（自己記録）

**最初 `-limit 1` が「効いていない」と誤って記録した。** `children` / `siblings` は `total`・`omitted`・`entries`・`kindCounts` を持つ**オブジェクト**だが、件数を数えるのに `len(r['children'])`（= JSON キー数 4）を使っていた。

正しく `entries` を数えると limit=1 で entries=1・omitted=8 となり、**limit は正しく効いていた**。

**これは本セッションで3回目の同classの測定ミスである。**（#6429 の clean fixture 上書き、rea-intake のキー数、今回の entries 数。）**共通の教訓: 「件数」を測るときは、その欄がスカラーかオブジェクトかを確認してから数える。**

## 5. なぜ欠陥が見つからなかったか

この2コマンドは**すでに複数ラウンドで検証済み**の面である（#5228・#4128 など）。今回选んだのは「help が主張する制限と網羅性」という性質で、**実装が主張を満たしていることを確認する**のが目的であった。満たしていた。

## 6. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- `-limit` の上限 500 付近の実測（500 で omitted=0 を確認済み）。

## 7. 位置付け

**「欠陥が見つからなかった」ラウンドも記録する。** 価値は「見つけたこと」ではなく「主張を実測で確認したこと」にある。ただし測定ミスを1件自己記録したため、**次回から件数を測る前に欄の形を確認する**。
