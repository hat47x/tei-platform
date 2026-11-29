# `three-element-diagram` の既定タイトルが文字化けしたまま出荷され、テストが誰も見ていない（2026-11-29、第110ラウンド）

- 起票: 新規 [#6188](https://github.com/hat47x/tei-platform/issues/6188)
- 前段: [第109ラウンド](../TEI_DOGFOODING_ROUND109_DIFF_CONTENT_FIXED_2026-11-29/README.md)
- 状態: **未使用の面 `model document-draft` を使い、`ok:true` で出荷される壊れた文字列を見つけた。**

## 1. 目的

目的文の「CLI利用主体で自律的に計画～検証」を、**未使用の面 `tei model document-draft` / `document-reconcile`** で実行した。**`ok:true` を返す出力の中に、壊れた値が無いか**を探した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `ceac34e06`（`origin/main`） |
| CLI実行物 | `sha256:516d550c91a24173d78a20b00859f4260bf3d380f68957986acdf5a58daca43f` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. まず round-trip が成立することを確認した（ここは良い）

| 操作 | 結果 |
| --- | --- |
| `document-draft -document-kind element-explanation -subject-kind semantic-data -subject-id sales.order` | `ok:true`、4657 バイト、`draftId` と `authorityLimits` 付き |
| `document-reconcile -draft <その draft>` | `ok:true`、`modelReference.status: current` |
| **モデルを1箇所変えて再 reconcile** | `modelReference.status: **stale**`、`diffs: 3`、**`occurrences` 3件が `generation-conditions-changed` / `content-changed`** |

**「読んで、保存して、変わったら再確認を求める」経路は成立している。** `crud-cell` も `-expected-fingerprint` を渡して一致すれば `ok`、**モデルが変われば `STALE_SNAPSHOT`** を返す（閉じた契約）。

## 4. 見つけた欠陥: `ok:true` の中の文字化け

`-document-kind three-element-diagram` の既定タイトル:

```json
{"ok":true,"result":{"documentKind":"three-element-diagram",
 "title":"闕ｳ闃ｽ・ｦ竏ｫ・ｴ・ｰ陋ｻ繝ｻ譴ｵ陜暦ｽｳ: sales"}}
```

**`ok:true` で、タイトルだけが壊れている。**

**原因はリテラルそのもの** — `internal/documentdraft/diagram.go` の `buildDiagramTitle` の1行だけが UTF-8 として壊れている。同じファイル群の他の日本語（`"仕様書（…章）"`・`"— 要素説明"`）は正しい。

## 5. 履歴を調べた（推測しないため）

- `git log -S'譴ｵ陜暦ｽｳ'` で **`03dabdf79`（PR #6126）** がこの行を書き換えたことが分かった。
- 直前の版も `cat -v` で `M-hM-^MM-3…` という**別の壊れたバイト列**だった。**つまり正しい日本語の版が履歴に存在しない。**
- **復元を試みた**: `cp932`/`shift_jis`/`euc_jp` のいずれでも往復復元できず、**元の語は不明**。

**したがって私は推測で日本語を書かない。**

## 6. なぜテストが通ったか

- `grep -rn 'buildDiagramTitle' --include='*_test.go'` → **0件**。
- `three-element-diagram` の `title` を検査するテスト → **0件**。
- 既存テストは `ok` と `documentKind` を見ており、**タイトルの中身は誰も見ていない**。

## 7. 起票と既定案

[#6188](https://github.com/hat47x/tei-platform/issues/6188) を起票した。**案を3つ並べ、既定案 A を選んだ**（タイトルを日本語に依存しない形 `"three-element diagram: " + name` にする）。**理由は「復元できない文字列を推測で埋めない」**であり、案 B（正しい日本語にする）は**元の語が不明なまま新しい語を選ぶ Owner の語彙判断**になるため既定にしない。

## 8. 併せて確認した `document-draft` の診断品質（良好）

誤用5件はいずれも**従い方を名指しした**: `UNSUPPORTED_SUBJECT_KIND`（対応4種を列挙）、`UNSUPPORTED_DOCUMENT_KIND`（対応5種を列挙）、`RELATION_NOT_FOUND`（どの subject が宣言していないかを言う）、`crud-table requires an exact -application ID`、`three-element-diagram requires an exact model path`。**`-h` も `-model` を含む全フラグを広告していた。**

## 9. NOT RUN

- 修正・正負試験（**起票のみ**）。
- `knowledge-qualify`・`knowledge-review-*`・`rea-*`。
- 実DB・実Provider・実Host、HTTP・Desktop。
- **Step 3.7 Flash / Step 5 Preview への委任は実行していない**（前ラウンドで `--no-tools` の誤りを特定したが、本ラウンドは測定と起票が主で自分の実行で足りる）。

## 10. 位置付け

**「`ok:true` は正しさの証明ではない」回**である。round-trip と再確認要求が**正しく動いている**ことを確認したうえで、**同じ面の `ok:true` の中に壊れた文字列**を見つけた。**テストが「タイトルを見ていない」という穴**が、そのまま出荷に至った理由である。
