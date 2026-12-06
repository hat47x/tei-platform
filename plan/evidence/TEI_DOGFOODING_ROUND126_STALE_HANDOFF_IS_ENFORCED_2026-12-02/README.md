# 古い引き継ぎは捨てられる（#125 ラウンドの私の誤りを正す）（2026-12-02、第126ラウンド）

- 訂正: **第125ラウンドの「境界4: モデルが変わった後の古いhandoff → ok:true（docs の契約通り）」は誤りでした**
- 前段: [第125ラウンド](../TEI_DOGFOODING_ROUND125_HANDOFF_DISCLOSE_EDGES_2026-12-02/README.md)
- 状態: **古い引き継ぎは `builder review disclosure rejects stale handoff` で拒否され、both の指紋を名指しする。**

## 1. 目的

第125ラウンドの「境界4」の結論を再検証した。前回は `ok:true` を得て「docs の契約通り」と記録したが、別件で改竄検出を測り直した際に不審があったため。

## 2. 誤りの原因（測定ミス）

第125ラウンドの検査は:

```python
s.replace('    attribute amount type std.number
', '', 1)
```

**この文字列は存在しません。** `semantic/sales/order.tei` の該当行は:

```text
    attribute total type std.money
```

つまり **`replace` は no-op で、モデルは一度も変わらなかった。** 古くない引き継ぎに `ok:true` を返すのは**正しい動作**であり、私は「古い引き継ぎが通る」と誤読した。

```text
$ grep -F '    attribute amount type std.number' semantic/sales/order.tei
（不一致 — 存在しない）
```

## 3. 正しい実測（新規 worktree、現 main `92e13f8e67`、CLI `sha256:bfafca794a28862e0e59ade44ed0489a19155ff8b1b4b8cabe31a3c33a73c707`）

正しくモデルを変えて測り直した:

```text
1. fresh handoff（オリジナルのモデルから）
   ok=True status=qualified-for-disclosure

2. 同じ workspace の subject source から attribute を1行削除

3. オリジナルの handoff で disclose
   ok=False
   code=KNOWLEDGE_BUILD_FAILED
   msg= builder review disclosure rejects stale handoff:
        supplied=sha256:ba17416bc868c5072f8c01dc07249da7d0d9fb707404b10b3ca3b796c6c1194a
        current=sha256:596ae787d8561170ba32a3efd1138e0abcc2547b48f101d53fb83f7ede1455ef

4. 変更後のモデルから fresh handoff を作って disclose
   ok=True
```

**「渡された指紋」と「現在の指紋」の両方が名指しされ、古い引き継ぎは拒否される。**

## 4. 訂正する内容

第125ラウンドの README・plan・evidence index の「境界4」を、この実測結果に置き換える。

| 第125ラウンドの誤った記録 | 正しい事実 |
| --- | --- |
| `models changed after the handoff -> ok:true (documented: the handoff fingerprint is not freshness proof)` | `rejects stale handoff: supplied=... current=...` |
| 「docs の契約通り、この観測は欠陥として起票しない」 | **検証は成立していた。誤りは私の測定にあった。** |

**docs（`business-system-design-reading-guide.md:366`）の「引き継ぎの照合値も開示内容の最新性を証明しないため、開示した知識を再利用するときは、開示内容側の照合値を使います」は別の話** — 開示*結果*の指紋の使い方についてであり、*入力*の引き継ぎが古いかどうかの検査とは別である。私はこの2つを混同した。

## 5. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**（gpt-6.1-terra / gpt-6.2-sol、要求ロールを保ったままワーカー差し替え）: 2タスク並列で依頼したが、usage limit に到達し未取得（`try again at 12:41 PM`）。**委任結果は事実として使っていない。**

## 6. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。

## 7. 位置付け

**自分の誤った測定を、後続ラウンドで自力で見つけて正した回**である。同じセッションで4回目の測定ミス（#6429 の clean fixture 上書き、rea-intake のキー数、locate の entries 数、今回の no-op replace）であり、**共通の教訓は「変更が実際に起きたことを、変更後の証拠で確認する」**である。今回は `grep -F` で置換対象の存在を確認することで原因を特定した。

**第125ラウンドの「5つの境界すべて成立」という結論自体は、この訂正によって**より強く**なった。** 境界4も正しく塞がっていた。
