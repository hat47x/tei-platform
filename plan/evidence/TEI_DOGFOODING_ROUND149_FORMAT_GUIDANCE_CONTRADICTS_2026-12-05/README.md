# `view -format bogus` が案内した値を、案内した本人が拒否する（2026-12-05、第149ラウンド）

- 起票: [#7043](https://github.com/hat47x/tei-platform/issues/7043)
- 前段: [第136ラウンド](../TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)（第139〜148ラウンドの証拠は PR #7042 上にあり main には未着）
- 状態: **42の enveloped コマンドの schemaVersion が全部一致することを確認したうえで、`-format` の案内の矛盾を見つけた。**

## 1. 目的

**(a)** 42の enveloped コマンドすべてが、広告した `schemaVersion` を実際に出すかを機械的に照合した。
**(b)** 閉じた集合の案内が、実際に受け付ける値と一致するかを確かめた。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `c16fc28b1`（`origin/main`） |
| CLI実行物 | `sha256:d9e91e044a5412c7b02894ab6abc096d82848a787c6cfcebb3e6e96f2298022c` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. (a) schemaVersion の照合 — 42/42 一致

`tei commands` の `jsonContract: enveloped` 42件それぞれを、**その広告どおりの呼び方**で起動し、返る封筒の `schemaVersion` を比べた。

```text
matched=42 mismatched=0
```

**最初の実行では2件（`version`・`validate`）が `NOJSON` になった。** どちらも `Output: "text; json when -json"` と書かれており、**既定はテキストで `-json` のときだけ封筒**である。私の probe が `-json` を付けていなかったのが原因で、**欠陥ではない。**

**教訓: 「広告された schemaVersion」を測るときは、「広告された呼び方」で打たなければならない。**

## 4. (b) 閉じた集合の案内 — 矛盾を発見

`-application order_entry` に対して:

| 入力 | exit | 応答 |
| --- | --- | --- |
| `-format text` | 0 | 成功 |
| `-format json` | 0 | 成功 |
| `-format html` | 2 | **`view -application supports -format text or json`** |
| `-format print` | 2 | 同上 |
| `-format xlsx` | 2 | 同上 |
| `-format pdf` | 2 | 同上 |
| `-format bogus` | 2 | **`view -format must be one of text, json, html, print, xlsx, pdf`** |

**`bogus` の案内は6値を並べ、そのうち4つ（html・print・xlsx・pdf）は実際にはこの経路で拒否される。**

### 3箇所が独立に値を書いている

1. `tei commands` の `-format` 記述 — **文脈依存**で書かれている（`text|json for -application alone or -package; text|json|html for -environment with -pattern (print, xlsx and pdf rejected); ...`）
2. `must be one of text, json, html, print, xlsx, pdf` — **全体集合**
3. `view -application supports -format text or json` — **その文脈の部分集合**

**1 は正しい。2 が文脈を見ておらず、2段目の検証で必ず落ちる値を案内してしまう。**

### 影響

**`bogus` を打った呼び手は「html も使える」と受け取り、次に `html` を打って拒否される。2回続けて拒否される。**

## 5. 提案（issue に記載）

**`-format bogus` の案内を、その文脈で実際に使える値の集合にする**（`-application` のみなら `must be one of text, json`）。

**併せて、`commands` の記述と各文脈の拒否文が同じ集合を指すことを試験で固定する。** 今は3箇所が独立に値を書いており、**1つ直しても他が追随する保証が無い。**

## 6. NOT RUN

- 修正と正負試験（本ラウンドは起票のみ）。
- `-environment`・record・header-detail・browse の各文脈での `-format` 集合（**`-application` のみ測定**）。
- `crud` の `-kind`（**そのようなフラグは無く `flag provided but not defined` が返った**ため、別の語彙を使う）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 7. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 8. 位置付け

**「案内が、案内した本人に拒否される」という自己矛盾を見つけた回**である。

**これは第123ラウンドの `rea-compare`（同じ欠陥が1文に統合されていた）や第144ラウンドの `validate`（null が none と absent を混同）と同じ族**である —— **読者に「できる」と言いながら、実際にはできない。** ただし今回は**値の列挙そのものが嘘**であり、より直接的である。

**そして (a) では、私の probe が「広告された呼び方」を守っていなかったために2件を誤って `NOJSON` と報告した。** **測り方の前提（既定はテキスト）を、広告から読むべきだった。**
