# 私の3つの PR を赤くしているのは、#6981 が直す「6つの定数」だけだった（2026-12-04、第142ラウンド）

- 前段: [第136ラウンド](../TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)（第139〜141ラウンドの証拠は PR #6980・#6985・#6993 上にあり main には未着）
- 状態: **3つの docs PR の `repository-health` 失敗は、別セッションの #6981 が直す6つの定数と完全一致した。私の変更とは無関係。**

## 1. 目的

私の3つの docs PR（#6980・#6985・#6993）が `repository-health` で赤い。**自分の変更を疑う前に、main が同じように赤いか、そして失敗の中身が何かを測った。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `befd5b209`（`origin/main`） |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測

### main も赤い

```text
$ go test ./tools/repository-plan-check   # clean main を detach して実行
--- FAIL: TestExportedStringConstantsHaveATestOrAnEntry (2.34s)
FAIL
```

**main で赤い。私の変更のせいではない。**

### 失敗の中身は6つの定数

CI の `repository-health` ログ（run `47338249929`）から:

```text
internal/settingsenv/resolve.go/FailureDuplicate is a declared word that no test mentions
internal/settingsenv/resolve.go/FailureMissingRequired is a declared word that no test mentions
internal/settingsenv/resolve.go/FailureSecretStatedNonSecretly is a declared word that no test mentions
internal/settingsenv/resolve.go/FailureUndeclared is a declared word that no test mentions
internal/syntax/message_table_authoring.go/MessageColumnKind is a declared word that no test mentions
internal/syntax/message_table_authoring.go/MessageColumnText is a declared word that no test mentions
```

**計測値: `declared word that no test mentions` 6件、`has no test that mentions it`（診断コード側）0件。**

### #6981 の差分と完全一致

[#6981](https://github.com/hat47x/tei-platform/pull/6981)（"main で未カバーだった設定の失敗語彙とメッセージ列の語を、生成されることごと固定する"）の差分が名指す6つ:

```text
FailureDuplicate
FailureMissingRequired
FailureSecretStatedNonSecretly
FailureUndeclared
MessageColumnKind
MessageColumnText
```

**CI が挙げた6つと1件も違わない。** **別セッションが既に対応中の同じ欠陥である。**

## 4. 判断

**私は #6981 と同じ作業をしない**（第140ラウンドと同じ判断）。理由:

1. **失敗の中身が完全一致している**（6対6）。
2. **#6981 は OPEN で、既にその6つを固定する試験を書いている。**
3. **同じ欠陥に2つの PR を出すと、片方が conflict し、片方が close される**（#6781 と #6800 で実際に起きた）。

**代わりに、私の3つの docs PR を main に追随させ、`repository-health` 以外が緑であることを確認した。**

## 5. 3つの PR を同期した

| PR | 内容 | 同期 | リンク検査 |
| --- | --- | --- | --- |
| [#6980](https://github.com/hat47x/tei-platform/pull/6980) | 第139ラウンド（収束の記録） | **conflict なし** | ok / ok |
| [#6985](https://github.com/hat47x/tei-platform/pull/6985) | 第140ラウンド（3つの契約の形） | **conflict なし** | ok / ok |
| [#6993](https://github.com/hat47x/tei-platform/pull/6993) | 第141ラウンド（#6948 の修復検証） | **conflict なし** | ok / ok |

**3つとも `origin/main` の2コミット後ろだったが、`merge --no-edit` で conflict なく取り込めた。** docs のみなので、`plan/evidence/README.md` の索引行が互いに離れており衝突しない。

### CI の現状

| PR | 結果 |
| --- | --- |
| #6980 | 1 pass / 1 pending |
| #6985 | 1 pass / 1 pending |
| #6993 | 1 pass / 1 pending |

**pending の1つが `repository-health`**（#6981 が入るまで赤のまま）。**残りは緑。**

## 6. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- #6981 の merge 後の再検証（**未着**）。
- 6つの定数への到達試験を私が書くこと（**#6981 が担う**）。

## 7. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 8. 位置付け

**「赤い中身が何かを読んでから、直すかどうかを決めた回**である。**6対6の完全一致を確認したので、同じ作業をしなかった。**

**赤いことを「自分の責任」とも「main の責任」とも決め込まず、失敗の中身（6つの定数名）まで読んだのが要点である。** 「main で赤いから放置」では #6981 が入った後に私の PR が緑になるのを待つだけで終わる。**「中身が同じだから任せる」は、相手が既に動いていることを確認した上での判断である。**
