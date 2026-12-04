# 契約は5コマンドの成功応答が `workspace` を持つと書くが、置き場所が揃っていない（2026-12-05、第158ラウンド）

- 起票: [#7107](https://github.com/hat47x/tei-platform/issues/7107)
- 前段: [第157ラウンド](../TEI_DOGFOODING_ROUND157_VALIDATE_DIAGNOSTICS_AMBIGUOUS_2026-12-05/README.md)
- 状態: **契約が名指しする5コマンドの `workspace` 欄の位置を測り、最上位と `result` 内に割れていることを見つけた。あわせて重複 PR を2本 close した。**

## 1. 目的

`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md:83` は **5つのコマンドの成功応答が `workspace` を持つ**と書いている。**その5つが実際に持つか、どこに持つかを測った。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `481904d52`（`origin/main`） |
| CLI実行物 | `sha256:a2fe0a97ef8ab49c21339851bc8a22a7945873db5bf320eb3411ff0e53a28809` |
| Workspace | `reference/workspace` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測

### 契約の記述

```text
2026-11-07から、validate -json・model catalog・inspect・trace・workspace-files の
成功応答は workspace を持つ。name は manifest の workspace:、formatVersion は
manifest の版、manifest.sha256 は manifest のバイトの照合値である。
```

### 実際の位置

| コマンド | `ok` | 最上位 | `result` 内 |
| --- | --- | --- | --- |
| `validate -workspace … -json` | true | **YES** | no |
| `model catalog` | true | no | **YES** |
| `workspace-files` | true | no | **YES** |
| `trace` | true | no | **YES** |
| `inspect` | true | no | **YES** |

**5つとも `ok: true` で成功する。しかし `workspace` の位置は 1 対 4 に割れている。**

### 実測した `validate -json` の最上位の値

```json
{"name": "tei_reference", "formatVersion": 1,
 "manifest": {"path": "tei.workspace.yaml", "sha256": "..."}}
```

## 4. 影響

1. **同じ欄を読む呼び手が、コマンドによって違う深さを見なければならない。** 「5つとも `workspace` を持つ」と読んだ呼び手は `d.workspace` を読んで **4つで `undefined`** を得る。
2. **契約の1文が5つをまとめて名指ししているので、場所が違うことが読み手に伝わらない。**
3. **`validate` だけが最上位に置く理由が、契約に書かれていない。**

## 5. 原因（推定）

**`validate` は `result` を包まない形である**（成功時の最上位キーが `declarationCounts`・`diagnostics`・`ok`・`proposals`・`schemaVersion`・`sourceIndexFingerprint`・`workspace`・`worldFingerprint`）。一方 `model catalog` などは `result` を包む。

**`workspace` が最上位に来るのは `validate` の形の帰結である。契約が形の違う2群を1文でまとめた。**

## 6. 提案（issue に記載）

**(a) 契約の1文を形ごとに分けて書く。**
**(b) 5つすべてが `workspace` を持つことと、その位置を試験で固定する。**
**(c) 形を揃える**（`validate` に `result` を導入する、または他4つが最上位にも置く）**場合は既存の呼び手を壊すので別の判断が要る。**

**私は (a)+(b) を既定案とした。形を変えるのは互換性の判断であり、私が決められない。**

## 7. 併せて: 重複 PR を2本 close した

**#7074（計画文書の §146 重複）と #7097（`three-element` の dispatch 期待値の重複）を close した。** どちらも **#7077（"main の plan-check が指摘する2件（重複した §146 と gofmt の空行）を直す"）が先行して統合**していました。

実測で確認:

```text
main の ## 146. の数: 1     （重複は解消済み）
main の plan-check:   ok (66.378s)
main の gofmt -l .:   空   （clean）
```

**私は #7072 と #7095 を起票し、それぞれ修正 PR を出したが、#7077 が同じ欠陥を先に直していた。** **並行して維持すると計画ファイルで毎回 conflict するので、1本に寄せた。**

**起票自体は有効だった** —— 欠陥の存在を記録し、#7077 がそれを解消した。

## 8. NOT RUN

- 修正と正負試験（本ラウンドは起票のみ）。
- 5コマンドの `workspace` の**中身の一致**（位置のみ測定。`name`・`formatVersion`・`manifest.sha256` が同じ値を返すかは未測定）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 9. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 10. 位置付け

**「契約が名指しした欄が、名指しした通りに揃っているかを測った回**である。**「持つ」という契約の言葉は真だが、「どこに持つか」が書かれていないので、読み手は場所を知る手段を持たない。**

**第144ラウンド（`validate` の4欄 null）・第157ラウンド（`validate -json` の失敗時 `diagnostics: []`）と同じ族** —— **契約が「ある」と言うことと、呼び手が「読める」ことは別である。**

**そして、同じ欠陥に複数のセッションが着手していた。** **先に統合された方が勝ち、私は自分の PR を引っ込めた**（第147ラウンドと同じ判断）。
