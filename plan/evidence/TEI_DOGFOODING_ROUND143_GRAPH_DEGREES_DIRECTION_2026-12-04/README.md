# `graph -graph-op degrees` が `-direction` を受けけて応答に書きながら両方向を数える（2026-12-04、第143ラウンド）

- 起票: [#6999](https://github.com/hat47x/tei-platform/issues/6999)
- 前段: [第136ラウンド](../TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)（第139〜142ラウンドの証拠は PR #6980・#6985・#6993・#6996 上にあり main には未着）
- 状態: **未使用の `graph` 面（5つの figure と4つの operation）を初めて総なめし、1つの欠陥を起票した。**

## 1. 目的

未使用の面 `graph` を使った。`tei commands` で `-workspace` と `exactly one of -figure or -graph-op` を要求すると広告されている。**5つの figure と4つの operation を持つ、今まで測っていない大きな面である。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `454d8b584`（`origin/main`） |
| CLI実行物 | `sha256:26d0ff125fd8733e46817629bcb04f7bf2f58fcf2a63ec01235e12d0a57e69f5` |
| Workspace | `reference/workspace` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 先に確認した「成立していた」こと

### 必須フラグは名指しされる

```text
graph requires -workspace            （-workspace なし）
graph requires -figure or -graph-op  （-workspace のみ）
graph -graph-op neighborhood requires -from
```

### 閉じた集合は受入値を列挙する

```text
graph requires -figure to be one of network, hierarchy, matrix, table, sequence
```

### 5つの figure はすべて同じ source 指紋を持ち、figure と losses で区別される

| figure | graphFingerprint | nodes | edges | losses |
| --- | --- | --- | --- | --- |
| network | `sha256:f391023f...` | 81 | 107 | 0 |
| hierarchy | 同 | 81 | 65 | 42 |
| matrix | 同 | 81 | 22 | 85 |
| table | 同 | 81 | 0 | 107 |
| sequence | 同 | 81 | 106 | 1 |

**`graphFingerprint` は全 figure で同一**（source のグラフを指す）。**`figure` と `losses` が「この図が何を描けないか」を区別する。**

### 各 figure は「描けないもの」を名指しする

| figure | 代表的な loss |
| --- | --- |
| network | （なし） |
| hierarchy | `second-parent` — "the hierarchy already shows another..." |
| matrix | `relation-not-in-matrix` — "the matrix shows relation..." |
| table | `edge-not-drawable` — "a table draws rows, not edges" |
| sequence | `parallel-edge` — "the sequence already moves from re..." |

**`authorityLimits` に `losses-name-what-the-figure-cannot-show` があり、実装がそれを守っている。**

### 辺の保存則が全 figure で成立する（重要な不変条件）

```text
network    drawn=107  losses=0    sum=107  MATCHES
hierarchy  drawn=65   losses=42   sum=107  MATCHES
matrix     drawn=22   losses=85   sum=107  MATCHES
table      drawn=0    losses=107  sum=107  MATCHES
sequence   drawn=106  losses=1    sum=107  MATCHES
```

**どの figure でも「描いた辺＋描けなかった辺」が source の107本に一致する。** 黙って辺を落とす figure は無い。

### 次数の不変条件も成立する

```text
sum(in)=107  sum(out)=107  selfLoops=0
sum(in)+sum(out)+2*selfLoops = 214 = 2*edges(107)   MATCHES
```

**有向グラフの次数和が 2E に一致する。** 数え落としが無い。

## 4. 見つけた欠陥

### `-direction` を受けけて応答に書きながら、degrees は両方向を数える

```text
$ tei graph -workspace reference/workspace -graph-op degrees -direction incoming
  exit=0
  reported direction = "incoming"
  sum(in)  = 107
  sum(out) = 107          ← incoming なのに out も満額

$ ... -direction outgoing
  reported direction = "outgoing"
  sum(in)  = 107
  sum(out) = 107          ← outgoing なのに in も満額
```

**3つの direction で数値が完全に同じで、`direction` の文字列だけが変わる。**

### 原因

`internal/modelref/graphops.go:477`:

```go
func (a Adjacency) Degrees() []Degree {
    for _, walk := range a.out[key] { degree.Out++ ... }
    for _, walk := range a.in[key]  { degree.In++  ... }
}
```

**シグネチャに direction が無い。常に両方向を数える。**

一方 `cmd/tei/cli_graph.go:248` は**全 operation について無条件に** `Direction: direction` を応答へ入れている。`-direction` を実際に使うのは `neighborhood`・`reachable`・`paths` だけ（`cli_graph.go:266`・`274`・`281` で引数として渡している）。

### 影響

1. **`direction: "incoming"` を読んだ呼び手は「in の数だけが意味を持つ」と受け取る。** 実際には out も満額入っており、incoming の結果として読むと誤る。
2. **同じフラグが operation によって効く／効かないことが、応答から判別できない。**
3. **`authorityLimits` の `walk-result-is-not-a-view-of-the-whole-graph` も、degrees には噛み合わない**（degrees はまさに全グラフの次数）。

### 提案（issue に記載）

**(a) `degrees` は `-direction` を拒否する**（受け付けないフラグは `INVALID_ARGUMENT` で名指しし、応答からも `direction` を落とす）。
**(b) `degrees` に direction を実装する**（`incoming` なら `Out` を 0 にする）。

**私は (a) を既定案とした。** 次数は in と out の両方を見るのが自然で、direction で片方に絞る用途が見つかっていない。**受け付けないなら拒否する方が、黙って無視するより正直である。**

## 5. NOT RUN

- 修正と正負試験（本ラウンドは起票のみ）。
- `graph -edit`（PR #6976 が別セッションで提案中。**私の測定対象には入れていない**）。
- `neighborhood`・`reachable`・`paths` の意味論（`-direction` が効くことだけ確認）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 6. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 7. 位置付け

**「大きな未使用面を初めて総なめし、保存則が成立していることを確認したうえで、1つの『応答が主張と食い違う』欠陥を見つけた回**である。

**5つの figure が辺の保存則を満たすことは、この面の設計が「黙って落とさない」ことを示している。** その同じ面で `degrees` が「方向付きの結果です」と書きながら両方向を返していたのは、**数値の正しさと応答の正直さが別の問いである**ことの実例である。

**前ラウンドの「契約を読む」（第140ラウンド）の続きでもある。** 第140では**私の前提**が誤っていた。今回は**応答の自己記述**が事実と食い違っていた。**どちらも「読んで確かめる」で解ける。**
