# `trace` と `inspect-rule-dependencies` を初測定し、ページ分割の保存則が成立していることを確かめた（2026-12-05、第153ラウンド）

- 前段: [第152ラウンド](../TEI_DOGFOODING_ROUND152_KNOWLEDGE_CHAIN_SWEEP_2026-12-05/README.md)
- 状態: **未使用の2コマンドを総なめした。欠陥は見つからず、ページ分割の保存則が成立していることを実測で確かめた。**

## 1. 目的

47コマンドのうち `trace` と `inspect-rule-dependencies` を測っていなかった。**`trace` は `-mode summary|full` と `-limit`/`-offset` を持つページング面であり、ページ分割が壊れていると気づきにくい。** 重点的に測った。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `5838e1b7a`（`origin/main`） |
| CLI実行物 | `sha256:1a426953d0f179444799db21bba4d15d4bfff2c0869ce29aa2dc5f21dc29139a` |
| Workspace | `reference/workspace` |
| 対象 | `scope=current`・`subject-kind=semantic-data`・`subject-id=sales.order` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 成立していたこと

### 必須フラグは名指しされる

```text
trace requires -workspace, -scope, -subject-kind, -subject-id and no -world/positional ...
rule dependencies require a workspace and exact semantic-validation ...
```

`trace -h` は `-direction`（3値）・`-mode`（2値）・`-subject-kind`（13値）を **`values:` として列挙する。** `inspect-rule-dependencies -h` も `-subject-kind` を `values: semantic-validation` と列挙する。

### ページ分割の保存則が成立する（重要な不変条件）

```text
limit=0 -> rows=12 total=12
limit=3 -> rows=3  total=12
limit=8 -> rows=8  total=12
```

**`total` は `-limit` に依らず 12 で一定である。**

### 4ページの和が全体に一致する

```text
offset=0 rows=3 sha=08e7b44ad3b03824
offset=3 rows=3 sha=0f26b4f2b496c071
offset=6 rows=3 sha=7249189127cbaf18
offset=9 rows=3 sha=215e0d459be2be74
rows collected: 12, unique: 12
```

**4ページが互いに異なり（sha がすべて違う）、和が12行＝`total` に一致し、重複が無い。ページ分割が集合を正確に分割している。**

### 境界と拒否が正しい

| 入力 | 結果 |
| --- | --- |
| `-offset 12`（`total` と同じ） | **`ok: true`・`rows=0`・`total=12`**（空ページ。全体は保たれる） |
| `-limit -1` | `INVALID_ARGUMENT`: `offset/limit require nonnegative values and full mode` |
| `-mode summary -limit 3` | 同じ拒否文 |
| `-mode summary -offset 2` | 同じ拒否文 |

**拒否文は「負値」と「summary でのページング」を1文にまとめている。** これは `internal/modelref/trace.go:361` の設計であり、`internal/modelref/trace_request_test.go:102`（`"offset and limit last"`）が順序と文面を固定している。**1文で2条件を伝える点は好みが分かれるが、試験で固定された意図的な設計であり、欠陥ではない。**

### 指紋のピン留めが両方向で正しい

```text
-expected-fingerprint <正しい snapshotFingerprint>  -> ok: true
-expected-fingerprint <偽の値>                       -> ok: false, code=STALE_SNAPSHOT
```

**「同じスナップショットの続きを読む」と「変わったので失敗する」を呼び手が区別できる。**

### `inspect-rule-dependencies` の実測結果

`-subject-kind semantic-validation -subject-id sales.order.lines.line_number_unique` で:

| 欄 | 値 |
| --- | --- |
| `ok` | `true` |
| `reads` | `attribute`・`kind`・`relation`・`rule` |
| `authorityLimits` | 4件 |

**「この規則が何を読むか」を構造化して返す。** 文章ではなく値である。

## 4. NOT RUN

- `trace` の他の13の `subject-kind`（**`semantic-data` のみ測定**）。
- `trace` の `-direction` 3値の比較（**既定 `both` のみ**）。
- `inspect-rule-dependencies` の存在しない subject（**拒否文は未測定**）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 5. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 6. 位置付け

**「ページング面を重点的に測り、保存則が成立していることを確かめた回**である。**`total` が `-limit` に依らず一定で、4ページの和が12行に一致し、重複が無い。** ページングの壊れ方は「1ページ目だけ正しく見える」形で現れるので、**和と重複を数えることが要る。**

**そして今回は欠陥を起票しなかった。** 疑った2つ（拒否文の統合・`summary` と `-limit` の併用）はいずれも**試験で固定された意図的な設計だった。** **第147ラウンド（`README 19` の誤報）と第152ラウンド（指紋の渡し間違い）のあとの回として、疑いを起票に至らせなかったことを記録する。**
