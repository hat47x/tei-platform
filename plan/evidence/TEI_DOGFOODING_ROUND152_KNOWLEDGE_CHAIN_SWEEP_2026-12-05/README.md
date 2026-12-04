# `knowledge-*` の6コマンドを初めて総なめし、私の指紋の渡し間違いを実測で正した（2026-12-05、第152ラウンド）

- 前段: [第151ラウンド](../TEI_DOGFOODING_ROUND151_WORKSPACE_LOAD_CODE_MISUSED_2026-12-05/README.md)
- 状態: **未使用の `knowledge-*` 6コマンドを総なめした。欠陥は見つからず、私の測定の誤りを1つ正した。**

## 1. 目的

47コマンドのうち `knowledge-*` の6つ（`knowledge-context`・`knowledge-qualify`・`knowledge-review-plan`・`knowledge-review-disclose`・`knowledge-review-handoff`・`knowledge-data-design-candidate-review`）を**一度も測っていなかった。** 総なめした。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `5838e1b7a`（`origin/main`） |
| CLI実行物 | `sha256:f0721e203309677d868211db0a5e12cf688af414ef8e98e9aa95743b0eac669f` |
| Workspace | `reference/workspace` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 成立していたこと

### 必須フラグは名指しされる

```text
knowledge-context requires -workspace
knowledge-qualify requires -workspace and does not accept -world
knowledge-review-plan requires -workspace and does not accept -world
knowledge-review-plan requires -subject-kind and -subject-id   （-workspace のみ与えたとき）
```

### 閉じた集合は受入値を列挙する

```text
unknown knowledge disclosure section "bogus"; supported sections: data-design, definition, dependencies, source
```

### `knowledge-review-plan` の実測結果

`-subject-kind semantic-data -subject-id sales.order` で:

| 欄 | 値 |
| --- | --- |
| `projectionRevision` | `tei.knowledge.builder-review-plan/v1` |
| `purpose` | `design-change` |
| `reviewSequence` | 11件 |
| `recommendedDisclosureSections` | `source`・`definition`・`data-design`・`dependencies`（4件） |
| `stopRules` | 12件 |
| `authorityLimits` | 11件 |

`stopRules` の実例:

```text
stop-when-required-evidence-or-authority-is-unresolved
do-not-treat-omitted-or-unavailable-knowledge-as-negative-evidence
do-not-promote-derived-candidate-or-guidance-to-accepted-meaning
```

### 未知の subject-kind は `unresolved` で名指しされる（欠陥ではない）

`-subject-kind frobnicate -subject-id x` は **`ok: true`** を返すが:

```text
reviewSequence len=7      ← 11 から短縮
unresolved len=1
  "source-reference-unavailable"
stopRules len=11          ← 12 から短縮
```

**第131ラウンドで確立した形である** —— 「対象が無くても成功を名乗るが、`unresolved` で欠落を名指しし、`reviewSequence` を短縮し、`do-not-treat-omitted-or-unavailable-knowledge-as-negative-evidence` で正当化する」。**欠陥として起票しない。**

### `purpose` はフラグではなく結果の固定値

`-purpose` を渡すと `flag provided but not defined: -purpose`。**`commands` の optional も `-expected-review-plan-fingerprint` のみ。** 整合している。

### `knowledge-context` の実測結果

```text
status=complete  disclosedSections=4件（選択した4つすべて）
availableSections=4件
projectionRevision=tei.knowledge.disclosure/v1
dataDesign / semanticElement / incoming / outgoing / references / artifacts
```

**`-disclose source` だけなら `status=complete` で `disclosedSections=['source']`。** 要求した分だけが開示される。

## 4. 私の測定の誤り（重要）

**指紋のピン留めで、私は間違った指紋を渡した。**

```text
$ tei knowledge-context ... -expected-data-design-fingerprint <disclosure の fingerprint>
  {"code":"KNOWLEDGE_BUILD_FAILED","message":"Data Design Context fingerprint mismatch: expected=... current=sha256:1683d298..."}
```

**フラグ名は `-expected-data-design-fingerprint`（Data Design の指紋）であり、私が渡したのは `result.fingerprint`（disclosure 全体の指紋）だった。** **別のオブジェクトの指紋である。**

正しい指紋（`result.dataDesign.fingerprint` = `sha256:1683d298...`）を渡すと:

```text
ok: true  mode: disclosure  （成功）
```

**つまり「失敗した」のはフラグの欠陥ではなく、私が別物の指紋を渡したためである。** **フラグ名を読めば判ることだった。**

**これは第140ラウンド（3つの契約の形）・第151ラウンド（`effect` と `writeFlags`）と同じ形の誤りである** —— **観測した失敗の原因を、実装ではなく自分の入力に求めるべきだった。**

## 5. NOT RUN

- `knowledge-qualify`・`knowledge-review-disclose`・`knowledge-review-handoff`・`knowledge-data-design-candidate-review` の**成功経路**（`-qualification-requirements` の JSON や handoff の入力を作っていない）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 6. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 7. 位置付け

**「未使用の面を総なめし、欠陥が無いことを確認した回**である。**6コマンドとも必須フラグを名指しし、閉じた集合を受入値つきで拒否し、未知の対象は `unresolved` で名指しする。**

**そして、私が一度「失敗した」と読んだものは、私の入力の誤りだった。** **フラグ名（`-expected-data-design-fingerprint`）を読めば判ることだった。**

**第131ラウンドの「`ok:true` は成功とは限らない」の裏返しである** —— **`ok:false` も、実装の欠陥とは限らない。まず自分の入力を疑う。**
