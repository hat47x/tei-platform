# `adoption-plan` は「unsupported command」を返し、専用ハンドラに到達できなかった（2026-12-03、第137ラウンド）

- 解消: [#6814](https://github.com/hat47x/tei-platform/issues/6814) を**同ラウンドで起票して実装解消**
- 前段: [第133ラウンド](../TEI_DOGFOODING_ROUND133_REVIEW_PLAN_VALIDATION_FIXED_2026-12-02/README.md)（第135・136ラウンドの証拠は PR #6805・#6810 上にあり main には未着）
- 状態: **32コマンドの catalogue を総なめし、1つが完全に使えないことを見つけて直した。途中で自分の最初の修正が誤りだったことも実測で判明し、直した。**

## 1. 目的

`tei commands` の32コマンドのうち残りを機械的に総なめした。各コマンドを必要フラグなしで打ち、「何を要求するか」を名指しするかを見る。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `b910333a9`（`origin/main`） |
| 修正前CLI | `sha256:71b1246d2552801ac677cbf1e7cd9d475bbe2b09155b7569bef25a84ec9c4cbc` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 総なめで見つけた欠陥

```text
$ tei commands | grep adoption-plan
  adoption-plan   required=-workspace,-observed

$ tei adoption-plan -workspace reference/workspace
  {"ok":false,"error":{"code":"INVALID_ARGUMENT",
                       "message":"unsupported command adoption-plan"}}
```

**どの引数でも同じ答え。** `-observed` を正しく渡しても、存在しないパスでも、正しい snapshot でも、**すべて `unsupported command adoption-plan`。32コマンドのうち1つが完全に使えない。**

## 4. 原因

`cmd/tei/main.go` の分岐順:

```go
if isResultEnvelopeCommand(command) {   // 736行目 (先に走る)
    code, err := resultCommandJSON(...)   // ← adoption-plan がここで捕まる
}

if command == "adoption-plan" {         // 815行目 (到達不能)
    code, err := adoptionPlanJSON(...)
}
```

`isResultEnvelopeCommand` に `adoption-plan` が入っており、`resultCommandJSON` は共有の `-workspace`/`-world`/`-environment`/`-plugin-lock` 以外に対して末尾で `resultInvalidArgument(..., "unsupported command "+command)` を返す。**専用ハンドラは一度も実行されない。**

**同じ罠は `run-plan` で既に認識されていた**（`main.go` のコメントが「that branch would answer `unsupported command run-plan`」と明記）。**`run-plan` は分岐の前に移されたが、`adoption-plan` は残された。**

## 5. 私の最初の修正は誤りだった（実測で判明）

最初、`isResultEnvelopeCommand` から `adoption-plan` を**外した**。コマンドは動くようになったが、**`TestEveryAdvertisedSchemaVersionIsTheEmittedOne` が落ちた**:

```text
adoption-plan: printed no envelope
```

CLI を直接叩くと:

```text
$ tei adoption-plan -workspace /tmp/absent-ws -json
adoption-plan does not accept -json        （stderr、封筒なし）
```

**`isResultEnvelopeCommand` の一覧は「どの分岐が実行するか」だけでなく、「`-json` と選択フラグの許可リストを封筒で答えるか」も決めていた。** 外すと `-json` が stderr で拒否され、封筒が出なくなる。

**この一覧は「共有フラグ群で足りるコマンド」の集合**であり、`run-plan` は**一覧に残したまま分岐の前へ移されている**（実測: `run-plan -json` も `does not accept -json` を封筒で返す）。

## 6. 正しい修正

**一覧の entry を戻し、dispatch を共有 envelope 分岐の前へ移した**（`run-plan` と同じ扱い）。

```text
  adoption dispatch  : 741行目
  envelope branch    : 748行目
```

## 7. 実測（修正後）

| 入力 | 結果 |
| --- | --- |
| `-workspace` のみ | `adoption-plan requires -workspace and -observed` |
| `-observed /tmp/nope.json` | `adoption-plan: cannot read -observed: open ...: no such file or directory` |
| `-observed {}` | `adoption-plan: -observed schema snapshot declares no database` |
| `-observed {"database":"sales_core"}` | **`ok:true`**・`tei.adoption.plan/v0`・`mappingsWithoutTable` |
| `-workspace ... -json` | **封筒で `adoption-plan does not accept -json`**（stderr ではない） |

**4段の拒否がそれぞれ別の文になり、成功経路が初めて動き、`-json` も封筒で答える。**

## 8. 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `main.go` を出荷時の状態（dispatch が分岐の後ろ）へ戻す | **FAIL** `unsupported command adoption-plan` を検出 |
| M2 | `recipes` を envelope 一覧から落とす | **FAIL** `recipes is no longer served by the shared envelope branch` |

**M1 は最初うまく当たらなかった**（私の変異の当て方が壊れていた）。**`git show HEAD:cmd/tei/main.go` で出荷時そのものへ戻すと確実に落ちた。** 変異が当たらないときは、**変異の作り方を疑う**必要がある。

## 9. 併せて足した試験

`cmd/tei/cli_adoption_plan_routing_test.go`（3ケース、実バイナリを起動して観測）:

1. **`unsupported command` を含まず、`-observed` を名指しする**（封筒・stderr 空・exit 2・schemaVersion 一致）
2. **成功経路**に到達し `tei.adoption.plan/v0` を返す
3. `requirements`・`plugin-lock`・`recipes` が共有分岐に**残っている**

## 10. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- `adoption-plan` の意味論（`mappingsWithoutTable` の判定が実DBの catalog と合うか）。

## 11. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 12. 位置付け

**「ハンドラは試験されているが、ディスパッチは試験されていない」を見つけた回**である。既存4試験がすべて `adoptionPlanJSON` を直接呼んでいたため、**コマンドとして打つ経路は一度も通っていなかった。**

**そして、私の最初の修正は誤りだった。** 一覧から外すと `-json` が壊れる。**既存試験（`TestEveryAdvertisedSchemaVersionIsTheEmittedOne`）がそれを捕まえた。** 修正が正しいかは、**別の試験が落ちないことで確かめる**必要がある。

**「出荷時の状態へ戻す変異」が最初は当たらなかったのも収穫だった。** 変異が当たらないとき、**テストが弱いのか変異が壊れているのか**を切り分けなければならない。`git show HEAD:` で戻すのが確実である。
