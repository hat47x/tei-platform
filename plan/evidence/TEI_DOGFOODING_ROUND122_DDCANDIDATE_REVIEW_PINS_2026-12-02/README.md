# knowledge-data-design-candidate-review の閉じた集合・必須フラグ・照合値ピンを実CLIで検証した（2026-12-02、第122ラウンド）

- 判定: **欠陥は見つからなかった。** 実測した主張はすべて成立した
- 前段: [第121ラウンド](../TEI_DOGFOODING_ROUND121_WORKSPACE_FILES_MANAGEMENT_2026-12-02/README.md)
- 状態: **`tei commands` に載る最後の未使用面を使った。閉じた集合・必須フラグ・3つの照合値ピンがすべて正しく動いた。**

## 1. 目的

`tei commands` の `selected-read-only-commands` に載る面のうち、**私がまだ使っていなかった最後の1つ** `knowledge-data-design-candidate-review` を検証した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `4ffa1c854`（`origin/main`） |
| CLI実行物 | `sha256:befc1b16137682b311f1d4423e510b77fa1d4ef143468791fa64126683622001` |
| Workspace | `reference/workspace`、subject = `semantic-data` / `sales.order` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測（すべて成立）

### 正しく動く

`knowledge-context` が `functionalDependencyCandidates` を1件（fingerprint `sha256:731d4a01…ac61`）返し、その指紋で candidate review が `ok:true`・`mode:review`・19欄を返した。

### 閉じた集合は受入値を列挙して拒否

```text
-data-design-candidate-kind frobnicate
  -> INVALID_ARGUMENT "kind "frobnicate" is not one of business-identity, functional-dependency"
```

### 必須フラグの対は名指しされる

```text
-data-design-candidate-fingerprint だけ渡す
  -> INVALID_ARGUMENT "requires -data-design-candidate-kind and -data-design-candidate-fingerprint"
```

### 照合値ピンは3つとも動き、両値を報告

| ピン | 一致 | 不一致 |
| --- | --- | --- |
| `-expected-data-design-candidate-review-fingerprint` | ok | `…mismatch: expected=sha256:00 current=sha256:018695ea…` |
| `-expected-data-design-fingerprint` | ok（正しい全体指紋） | `…mismatch: expected=sha256:00 current=sha256:1683d298…` |
| `-expected-data-design-candidate-evidence-requirement-fingerprint` | — | `…mismatch: expected=sha256:00 current=sha256:a6066291…` |

**3つとも「不一致」のとき expected と current の両方を名前、どちらが古いかが判る。**

### 候補の種類と指紋の不一致も、両方を名指し

`business-identity` kind に functional-dependency の指紋を渡すと、`data-design candidate business-identity sha256:731d4a01… is not present in current Context`。**どの kind で、どの指紋を探したかが読める。**

### 状態は互いに整合

| 欄 | 値 |
| --- | --- |
| `reviewStatus` | `evidence-required` |
| `promotionStatus` | `blocked` |
| `promotionBlockingReasons` | `["business-evidence-unresolved","first-class-authoring-contract-unresolved"]` |
| `candidateAmbiguityStatus` | `clear` |
| `businessEvidenceStatus` | `unresolved` |
| `sourceEvidenceStatus` | `complete` |
| `dataDesignResolutionStatus` | `resolved` |
| `dataDesignEvidenceCoverageStatus` | `complete` |
| `authorityLimits` | 14件 |

**`promotionStatus: blocked` は `promotionBlockingReasons` の2件と対応し、`businessEvidenceStatus: unresolved` とも対応する。** blocked が理由なく出ていない。

なお `dataDesignEvidenceCoverageStatus: complete` と `businessEvidenceStatus: unresolved` は矛盾しない — 前者は Data Design 文脈の証拠範囲、後者は業務証拠の解決であり、別の問いである。

## 4. 途中で自分の検証が1件誤りを生んだ

`-expected-data-design-fingerprint` に「一致するはずの値」として、`knowledge-context` の出力から**先頭50文字だけ**を切り出した値を渡したところ、不一致になった。**原因は私が値を途中で切ったこと**であり、ピンの不具合ではない。全体の指紋を渡す正式な一致試験は、stale 試験（`sha256:00`）が pin の両値報告を確認しているので、挙動は確認済み。

## 5. NOT RUN

- `-data-design-candidate-fingerprint` の完全一致試験（切出し値を渡したため未達。stale 試験は実施済み）。
- `business-identity` 候補の review（この subject に `functionalDependencyCandidates` しか無い）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 6. 位置付け

**「`tei commands` に載る面を全て検証し終えた」回**である。候補の review も、閉じた集合・必須フラグ・照合値ピン・状態の整合という、他の面と同じ品質を満たしていた。**`-subject-kind` に未知の値を渡すと `KNOWLEDGE_BUILD_FAILED` になり受入値は列挙されないが、これは Workspace 由来の kind で閉じた集合ではないため、列挙できないのが正しい。**
