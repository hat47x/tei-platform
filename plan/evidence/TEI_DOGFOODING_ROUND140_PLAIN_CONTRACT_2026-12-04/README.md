# 「封筒で答えるはず」という私の前提が誤りだった（3つの契約の形）（2026-12-04、第140ラウンド）

- 判定: **欠陥は見つからなかった。** `decide`/`decisions` は広告された契約どおりに動いていた
- 前段: [第136ラウンド](../TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)（第139ラウンドの証拠は PR #6980 上にあり main には未着）
- 状態: **catalogue は32 → 45 コマンドに増えた。総なめで「封筒なし・出力なし・exit 1」の2件を見つけたが、それは契約どおりだった。**

## 1. 目的

catalogue が32 → 45 に増えたので、**新しく載った11コマンドを総なめした。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `befd5b209`（`origin/main`） |
| CLI | `/tmp/tei150`（同 source からビルド） |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 総なめの結果

| コマンド | 必要フラグなしでの応答 |
| --- | --- |
| `settings-sheets` | `requires -workspace and does not accept -world`（封筒） |
| `messages` | 同（封筒） |
| `graph` | `graph requires -workspace`（封筒） |
| `plugin-package-adoption` | `requires -package`（封筒） |
| `plugin-package-switch` | `requires -current and -target`（封筒） |
| `plugin-catalog-search` | `requires exactly one of -workspace or -world`（封筒） |
| `plugin-package-conformance` | `requires -package`（封筒） |
| `plugin-dependency-closure` | `requires -package`（封筒） |
| **`decide`** | **exit 1・stdout 空・stderr `decide requires -workspace`** |
| **`decisions`** | **exit 1・stdout 空・stderr `decisions requires -workspace`** |

**9件は封筒で名指しした。2件は封筒も stdout も出さず、stderr だけで exit 1。**

## 4. 最初は欠陥と疑った

他の9件と形が違うので、**「この2件は封筒を返すはずなのに返していない」と疑った。** 実測を続けた:

```text
$ tei decide -workspace reference/workspace
  exit=1  stderr: decide requires -operator: the decision to apply, named by its operator

$ tei decisions -workspace reference/workspace
  exit=0  stdout: no decision table is stated

$ tei decisions -workspace reference/workspace -format json
  exit=0  {"decisions": []}
```

**`-format json` では JSON を返す。** つまり「常に封筒」ではなく「要求された形式で答える」コマンドである。

## 5. 契約を確認したら、契約どおりだった

`cmd/tei/cli_contract.go`:

```go
{Name: "decide",    ..., Output: "text; json when -format json",
                    SchemaVersion: "tei.cli.decide/v0",    JSONContract: "plain"},
{Name: "decisions", ..., Output: "text; json when -format json",
                    SchemaVersion: "tei.cli.decisions/v0", JSONContract: "plain"},
```

`tei commands` も同じことを広告している。**契約の種類は3つある:**

| `jsonContract` | 件数 | 意味 |
| --- | --- | --- |
| `enveloped` | **42** | 成功・失敗とも `{schemaVersion, ok, result|error}` の封筒 |
| `plain` | **2**（`decide`・`decisions`） | 既定はテキスト、`-format json` のときだけ JSON。失敗は stderr |
| `raw` | **1**（`world`） | 封筒なしの裸の出力 |

**`decide`/`decisions` は `plain` 契約であり、stderr で exit 1 は契約どおり。** **欠陥ではなく、私の前提（「全コマンドが封筒で答える」）が誤りだった。**

## 6. 教訓

**私は前ラウンドまで「catalogue のコマンドは封筒で答える」という前提で総なめしていた。** 実際には3種類の契約があり、**`jsonContract` を読まずに「形が違う＝欠陥」と判断すると誤報になる。**

**これは第131ラウンドの「`ok:true` は成功とは限らない」と同じ形の誤りである** — **観測した形が期待と違うとき、まず「期待が正しいか」を確認する**必要がある。

## 7. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- `decide` の成功経路（`-operator` に有効な operator を渡す）。**decision table を持つ Workspace が要る**（reference/workspace には無い: `no decision table is stated`）。
- `world` の `raw` 契約の詳細（別ラウンドで扱う）。

## 8. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 9. 位置付け

**「形が違う＝欠陥」と決め込まないことを学んだ回**である。**9件が封筒で2件が stderr だったので、2件を疑った。契約を読むと2件が正しかった。**

**誤報を出さずに済んだのは、`jsonContract` を確認したからである。** 総なめのような機械的検査では、**「全員が同じ形」という前提を置かない**方がよい。
