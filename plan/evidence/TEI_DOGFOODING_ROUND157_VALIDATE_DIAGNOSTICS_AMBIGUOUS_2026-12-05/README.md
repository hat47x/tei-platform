# `validate -json` が失敗時に `"diagnostics": []` を返し、「検査して0件」と「検査が走らなかった」を区別できない（2026-12-05、第157ラウンド）

- 起票: [#7082](https://github.com/hat47x/tei-platform/issues/7082)
- 解消済み: [#7053](https://github.com/hat47x/tei-platform/issues/7053)（PR [#7063](https://github.com/hat47x/tei-platform/pull/7063) が merge された）
- 前段: [第156ラウンド](../TEI_DOGFOODING_ROUND156_FLAG_CATALOGUE_PARITY_2026-12-05/README.md)
- 状態: **#7053 の修正が main で効いていることを実測で確かめ、閉じた。あわせて `validate -json` の失敗時の形に曖昧さを見つけて起票した。**

## 1. 目的

**(a)** #7053（`INPUT_LOAD_FAILED` の導入）が merge 後の main で効いているかを実測する。
**(b)** `validate -json` の成功時と失敗時の応答を突き合わせる。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `704b14763`（`origin/main`、#7063 merge 後） |
| CLI実行物 | `sha256:38429fef70cdd7911d3becd26d96e9ebeaf0bbfef8047603c96ee2b4e3543fe4` |
| Workspace | `reference/workspace`（成功時）／`/nonexistent/ws`（失敗時） |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. (a) #7053 は解消していた（実測）

```text
$ tei plugin-version-compatibility -package /nonexistent/x.sb1
  code=INPUT_LOAD_FAILED

$ tei model catalog -workspace /nonexistent/ws
  code=WORKSPACE_LOAD_FAILED
```

**両方向が正しい。** 名前付きの入力ファイルは `INPUT_LOAD_FAILED`、Workspace は `WORKSPACE_LOAD_FAILED`。**issue を閉じた。**

## 4. (b) `validate -json` の形

### 成功時

```text
exit=0
top keys: declarationCounts, diagnostics, ok, proposals, schemaVersion,
          sourceIndexFingerprint, workspace, worldFingerprint
ok: True
diagnostics len: 4
error present: False
```

### 失敗時

```text
exit=2
top keys: diagnostics, error, ok, schemaVersion
diagnostics: []              <- 空配列
error code: WORKSPACE_LOAD_FAILED
```

**同じ欄 `diagnostics` が、成功時は「4件の診断」、失敗時は「空」を意味する。**

## 5. 何が問題か

1. **`diagnostics: []` を「診断が無い（クリーン）」と読む呼び手は、Workspace の読み込みに失敗したことを「問題なし」と誤読する。** 実際には検査は1件も走っていない。
2. **`error` の存在で分岐すれば救われるが、`diagnostics` だけを見る呼び手は救われない。** **「両方あるとき、どちらが正か」が文書化されていない。**
3. **`ok: false` と `diagnostics: []` が同居する。** `ok: false` は「検査して問題が見つかった」とも「検査できなかった」とも読める。

**第144ラウンドで `three-element validate` の同種の問題（`errorCount: 0` と `diagnostics: null` の同居）を起票した。こちらは `validate`（Workspace 検証）であり、同じ形が別のコマンドにもある。**

## 6. 文書と試験の状態（どちらも根拠が無い）

**文書**: `plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` の `validate -workspace -json` の行は**成功時の欄しか書いていない**（`declarationCounts`・`sourceRootFindings`）。**失敗時に `diagnostics` が空配列で現れること、「空は検査未実行を意味し得る」ことが書かれていない。**

**試験**: **失敗時の `diagnostics` の形を固定する試験が見つからない。** `cmd/tei/cli_validation_test.go:113` は成功時の `len(report.Diagnostics)` を見ているのみ。

**つまり「失敗時に空配列を出す」ことは、文書にも試験にも支えられていない。**

## 7. 提案（issue に記載）

**(a) 検査が走らなかったときは `diagnostics` を省く**（`omitempty`）。「欄が無い＝検査していない」「空配列＝検査して0件」とする。**`three-element validate` で提案したのと同じ方針。**
**(b) `diagnosticsComputed: false` のような明示の欄を足す。**
**(c) 文書に「失敗時は `diagnostics` を読まない」と書く。**

**私は (a) を既定案とした。** **「空配列」と「欄が無い」を区別できる JSON の性質を使うのが最も安い。**

## 8. NOT RUN

- 修正と正負試験（本ラウンドは起票のみ）。
- **#7007（`three-element validate`）との統合**（同じ族だが修正対象が違う。**両方を直すときに方針を揃える必要がある**）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 9. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 10. 位置付け

**「直したものを実測で確かめて閉じ、その同じ面で次の曖昧さを見つけた回**である。

**#7053 は `WORKSPACE_LOAD_FAILED` の意味のずれだった。今回は `diagnostics` の「空」の意味のずれである。** **どちらも「同じ値が2つの意味を持つ」形** —— **第131ラウンドの「`ok:true` は成功とは限らない」以来、この族を繰り返し見つけている。**

**そして、今回は「文書にも試験にも支えられていない」ことを確かめた。** **実装がそう動いているだけ、という状態は、直すべき根拠になる。**
