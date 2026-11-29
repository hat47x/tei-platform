# 三要素モデルの列挙値が検査されず、片方は素通りし片方は黙って消える（2026-11-29、第107ラウンド）

- 起票: 既存 [#6113](https://github.com/hat47x/tei-platform/issues/6113)（私が起票し OPEN）へ**実測を追加した**。新規起票はしない
- 前段: [第106ラウンド](../TEI_DOGFOODING_ROUND106_DESIRED_SCHEMA_MAPPING_COUNT_2026-11-29/README.md)
- 状態: **#6113 の主張を実CLIで再確認し、`validate` が通すだけでなく「下流でどうなるか」の非対称を測った。**

## 1. 目的

目的文の「CLI利用主体で自律的に計画～検証」を、**未使用の面 `tei three-element`** で実行した。#6113 は「モデル語彙の値域が検査されない」と主張している。**本文を信じず、実CLIで測り直した。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `554066f0a`（`origin/main`） |
| CLI実行物 | `sha256:80664417f84429676eb8cf85e425c4ff9a593d07ecac771a45683a8f0af21bba` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 前提: 正しいモデルは受理される

`schemaVersion` は `tei.three-element.model/v0`（`internal/threeelement/model.go:12`）。**フィールド名を推測すると即座に落ちる**（`DisallowUnknownFields`、`decode.go:37`）:

```text
{"error":{"code":"MODEL_LOAD_FAILED","message":"json: unknown field \"kind\""}}
```

**この厳格さは正しい。** 未知のフィールドは黙って捨てられない。**だが「既知のフィールドの未知の値」は捨てられも拒否もされない。**

## 4. 実測: 列挙値の検査状況

| フィールド（型コメントの列挙） | 実測 |
| --- | --- |
| `DataRelation.Kind`（`one-to-many \| many-to-many \| one-to-one \| lookup`） | `"frobnicate"` → **ok / 0 error / 0 warning** |
| `DataAttribute.Type`（コメント無し） | `"frobnicate"` → **ok / 0 error / 0 warning** |
| `ThreeElementModel.Effect`（`read-only`） | `"write-allowed"` → **ok / 0 error / 0 warning** |
| `FunctionOperation.Operations`（`CRUD`） | `"Z"` → **`UNKNOWN_OPERATION_LETTER`（error）** |
| `CrossReference.Kind` / `FromKind` / `ToKind` | `"frobnicate"` → **ok / 0 error**（`UNKNOWN_CROSS_REF_TO` は宛先IDの話で値域ではない） |
| `BusinessElement.Role`（`actor, role, organization`） | `"frobnicate"` → **ok / 0 error / 0 warning** |

**値域を検査しているのは `FunctionOperation.Operations` の1つだけ**（`model.go` の `strings.Contains("CRUD", ...)`）。**#6113 の主張は正しい。**

## 5. 新しい発見: 素通りと黙って消えるの非対称

`validate` が「ok」なだけでは**下流で何が起きるか分からない**。2つの投影を測った。

### (a) CRUD の `source` は**下流へそのまま流れる**

```json
{"dataId":"sales.order","functionId":"sales.order.submit","create":true,"source":"frobnicate"}
```

**`three-element crud` の行に `"source": "frobnicate"` が現れる。** 消費者はこれを**「declared / derived / inferred のいずれか」として読む**前提なので、**未知の値が分類として流通する**。

### (b) 一方、`CrossReference.Kind` の未知値は**黙って消える**

未知 `Kind` の cross-reference を入れたモデルの `three-element cross-reference` は:

```json
{"businessFunction":null,"functionData":[...],"businessData":null,"dataData":null}
```

**その cross-reference はどの束にも入らず、診断も出ない。** `"frobnicate"` は出力に**現れない**。

**同じ「未知の列挙値」が、片方は下流に偽の分類として流れ、片方は痕跡無く消える。** どちらも `validate` は ok と言う。**著者は自分が書いた関係が消えたことに気づけない。**

## 6. 起票の扱い

**新規起票はしない。** #6113 が既にこの語彙・値域・Presence を所有しており、**重複起票は分割を招く**。代わりに **#6113 へ上記の実測をコメントとして追加**し、とくに §5 の非対称を**受入条件の材料**として渡した。

## 7. NOT RUN

- 修正・正負試験（**実装は変更していない**。#6113 は既存Ownerへの引き渡しが目的）。
- `tei three-element` の他サブコマンド（`diff`・`crud-cell`・`crud-snapshot`・`rea-*`）。
- 実DB・実Provider・実Host、HTTP・Desktop。
- Step 3.7 Flash への委任（1回投入したが `plan/NOW.md` 等の読み込みで打ち切られ、**表を得られていない**）。**本ラウンドの測定は私自身の実行による。**

## 8. 位置付け

**「起票の主張を実測で確かめ、さらに一段下流まで測った」回**である。`validate` の `ok` は `okScope: structural-diagnostics-only` と自分で限定している（**嘘は言っていない**）。問題は**その限定の外側で、未知の値が静かに流れるか消えるか**であり、**そこは誰も表明していない**。
