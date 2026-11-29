# `three-element diff` が属性の中身と関係の種を検出するようになった（2026-11-29、第109ラウンド）

- 解消: [#6173](https://github.com/hat47x/tei-platform/issues/6173) を**実装して解消**（前ラウンドが起票）
- 前段: [第108ラウンド](../TEI_DOGFOODING_ROUND108_DIFF_MISSES_ATTRIBUTE_CONTENT_2026-11-29/README.md)
- 状態: **偽のコメントを実装で裏づけた。ただし最初の修正は「検出するが中身が見えない」だった。**

## 1. 目的

前ラウンドが起票した `#6173` を実装した。`internal/threeelement/diff.go:239` の `equalData` が**個数だけ比較し、中身は比較していない**のに、コメントが「中身の変更は summary 経由で changed として扱う」と書いていた。**コメントを真にするのが本ラウンドの目的。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `53e359e4e`（`origin/main`） |
| CLI実行物 | `sha256:43ca52c5d81b49bb683ba8b28911afee5b00fad438b0e295df609a006beb1f9d` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 修正1: 中身を比較する

`equalData` の末尾を **`equalJSON(a.Attributes, b.Attributes) && equalJSON(a.Relations, b.Relations)`** にした。`equalJSON` は `json.Marshal` のバイト列を比較する。**フィールドを列挙しないので、`DataAttribute`/`DataRelation` に将来フィールドが増えても比較から漏れない。**

**これはコメントが約束していたこと（「summary 経由で扱う」）を、summary に頼らず実現している。**

## 4. 修正1だけで足りなかった: 検出するが中身が見えない

最初の実装でテストを走らせると、**変化は検出される（`changed` が1件）のに `Before` と `After` が同じ文字列**だった。

理由: **`summarize()` は 120 バイトで切り詰める**（`diff.go:281-287`）。データ要素全体を符号化すると、**`attributes` までは入るが `relations` は 120 バイトの外**に落ちる。つまり**関係の種を変えたのに、前後が同じに見える**。

**私は最初、テストの期待値が違うのだと思った。** 実際は**実装が半分しか直っていなかった**。

## 5. 修正2: 変わった部分だけを名指しする

`dataChangeSummary` を足し、**どの部分が違うかを特定してから**その部分だけを `summarize` する。

```go
case !equalJSON(before.Attributes, after.Attributes):
    return "attributes=" + summarize(before.Attributes), ...
default:
    return "relations=" + summarize(before.Relations), ...
```

**前後の文字列が「どこが違うか」を名指しするようになった**ので、120 バイトの制約に影響されない。

## 6. 実測（修正後）

| 編集 | 検出 | `Before` / `After` |
| --- | --- | --- |
| 属性の `nullable` false→true | 1件 | `attributes=[...key:true]` / `attributes=[...nullable:true...]` |
| 属性の名前 `id`→`order_id` | 1件 | `attributes=[...name:"id"...]` / `...name:"order_id"...` |
| 関係の種 `one-to-many`→`many-to-one` | 1件 | `relations=[...]` / `relations=[...]` |
| **同一モデル同士** | **0件** | — |

**同一モデル同士が 0 件であることが重要** — 検出を足したことで**偽陽性が出ていない**。

## 7. 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `equalData` を**個数だけの比較に戻す**（元の欠陥） | **FAIL** `0 changed entries, want 1`（3ケースすべて） |
| M2 | 中身の比較は保ち、`summarize` を**要素全体**に戻す | **FAIL** `summary does not name the changed part` + `same text on both sides` |

**M2 が落ちるのは正しい** — 中身の比較だけでは**読者に何が変わったか伝わらない**。

## 8. 回帰確認

| 対象 | 結果 |
| --- | --- |
| `./internal/threeelement` | ok |
| `./internal/documentdraft` / `./internal/reacandidate` / `./tools/reference-subsystem-partition` | ok |
| `./cmd/tei -run ThreeElement` | ok |
| CI gate（`--fast`） | **6ステップすべて PASS** |

**`documentdraft`・`reacandidate`・`subsystem-partition` は diff を間接的に使うパッケージ**なので、回帰を見るために選んだ（一律実行ではない）。

## 9. NOT RUN

- **Step 3.7 Flash / Step 5 Preview への委任は実行していない。** 前ラウンドで `--no-tools` を渡した誤りを特定したが、本ラウンドは**修正が小さく、自分の測定で足りる**と判断した（委任の並列化は次ラウンドの課題）。
- `crud-cell`・`rea-*` の各サブコマンド。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 10. 位置付け

**「偽のコメントを、実装で真にした」回**である。**最初の修正は半分で、テストがそれを教えた**。私はテストの期待値を疑ったが、**実装の側が不完全だった**。**「検出する」と「読者に伝わる」は別**であり、両方を直して初めて `#6173` が閉じる。
