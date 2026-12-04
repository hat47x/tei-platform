# `three-element validate` が4欄を null で返し、`errorCount: 0` と矛盾する（2026-12-04、第144ラウンド）

- 起票: [#7007](https://github.com/hat47x/tei-platform/issues/7007)
- 前段: [第136ラウンド](../TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)（第139〜143ラウンドの証拠は PR #6980・#6985・#6993・#6996・#7000 上にあり main には未着）
- 状態: **前ラウンドで見つけた「null 配列」の型を他の投影へ広げて測り、`validate` に4欄の null と `errorCount: 0` の矛盾を見つけた。**

## 1. 目的

前ラウンド（#7003）で `crud-gaps` の `gaps: null` を見つけた。**同じ型の欠陥が他の投影にもあるかを機械的に走査した。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `a2c54bf74`（`origin/main`） |
| CLI実行物 | `sha256:8eaf1d824d6047983409d8f3e009baee5630bbcba543998b522a8199f7ee7705` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 走査結果: three-element の11サブコマンド

| サブコマンド | exit | null 配列 |
| --- | --- | --- |
| **`validate`** | 0 | **`diagnostics`・`unusedData`・`unreferencedFunctions`・`missingBusinessMapping` の4つ** |
| `crud` | 0 | なし |
| `crud-snapshot` | 0 | なし |
| `crud-gaps` | 0 | `gaps`（**#7003 で修正中**） |
| `crud-cell` | 2 | なし（必須フラグを名指し） |
| `cross-reference` | 0 | なし |
| `diff`・`impact`・`merge`・`review-aggregate` | 2 | なし（必須フラグを名指し） |

**必須フラグはすべて名指しされた**（`crud-cell` は4つ、`diff` は2つ、`merge` は3つを列挙）。

## 4. `validate` の実測

```text
ok=true  errorCount=0  warningCount=0  infoCount=0
NULL:  diagnostics / unusedData / unreferencedFunctions / missingBusinessMapping
list:  notCovered (4) / notCoveredReasons (4) / authorityLimits (4)
```

**`errorCount: 0` と `diagnostics: null` が同居している。** 前者は「診断を数えた結果0件」、後者は「診断が無い（あるいは計算していない）」。**読者には区別できない。**

`unusedData`・`unreferencedFunctions`・`missingBusinessMapping` も同じで、**3つは「これが空なら良い状態」という意味を持つ欄である。空と不明を取り違えると「問題なし」と誤読する。**

## 5. 同じ repository の中に、明示された原則がある

`cmd/tei/cli_business_procedure_test.go:158`:

```go
t.Fatal("diagnostics is null; a reader cannot tell 'none' from 'absent'")
```

**「null だと読者は `none` と `absent` を区別できない」** と、その試験は明言している。**この repository は、この性質を既に欠陥として認識している。**

## 6. 他の投影は null を返さない（実測）

```text
workspace-files -workspace ...   null-arrays=0
source-index    -workspace ...   null-arrays=0
requirements    -workspace ...   null-arrays=0
recipes         -workspace ...   null-arrays=0
```

**4つとも null 配列を1つも出さない。`three-element validate` だけが4つ出している。**

## 7. 原因（推定）

`internal/threeelement/validate.go:81-84` の4つのスライスに `omitempty` が無く、`buildReport`（`:203-205`）が `model.UnusedData()` 等の戻り値をそのまま代入している。**それらが「該当なし」のとき nil を返す**ため marshal で `null` になる。

**同じパッケージの `crud_gaps.go:17` には「`Gaps` は決して null でない」と明記されており（#7003）、パッケージ内で扱いが揃っていない。**

## 8. 提案（issue に記載）

**4つの欄を「該当なし」のときに空スライスで返す**（`crud_gaps` と同じ方針へ揃える）。**この性質を試験で固定する**（`cli_business_procedure_test.go:158` と同じ検査を `three-element validate` にも置く）。

**さらに、repository 全体で「投影の配列欄に null を出さない」検査を1つ置くことを提案した。** 今は4つの投影を手で測って差を見つけたが、**同じ差は他の投影にもあり得る。**

## 9. NOT RUN

- 修正と正負試験（本ラウンドは起票のみ）。
- `crud-cell`・`diff`・`merge`・`review-aggregate` の成功経路（それぞれ固有の入力を要する）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 10. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 11. 位置付け

**「1つ見つけた欠陥の型を、他の面へ広げて測った回**である。#7003 の `gaps: null` を機械的な走査に変えたら、`validate` に4欄の null と `errorCount: 0` の矛盾が出た。

**そして、その原則を repository 自身が既に書いていた**（`cli_business_procedure_test.go:158` の「null だと none と absent を区別できない」）。**欠陥は「知られていない」のではなく、「1箇所だけ守られていない」** —— 第123ラウンドの `rea-compare` と同じ形である。

**「他の面は規則を守っているのに、1面だけ外れている」は、規則の存在を確かめた上で差分を測ることで見つかる。**
