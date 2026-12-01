# business-procedure が出荷 fixture を誤ったコードで拒否していた（2026-12-02、第120ラウンド）

- 解消: 新規 Issue を起票し、同ラウンドで実装解消
- 前段: [第119ラウンド](../TEI_DOGFOODING_ROUND119_SCENARIO_HELP_2026-12-02/README.md)
- 状態: **README と CLI 契約が約束していた `PROCEDURE_SCHEMA_UNSUPPORTED` が出るようになった。**

## 1. 目的

未使用の面 `business-procedure` を使い、出荷されている procedure fixture を全部読み、主張どおりに拒否するかを検証した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `027da09da`（`origin/main`） |
| 修正前CLI | `sha256:38c9c7fafd456e72a74f6dbc1d0b218d41cf2845966ea970bd06ef2e32ca9b00` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 先に確認した「成立していた」経路

| 主張（help / README） | 実測 | 判定 |
| --- | --- | --- |
| 手作業Stepは actor と instruction を保つ | `manualSteps` 3件、`manualInstruction` を保持 | **成立** |
| 承認と差戻しは別分岐 | `branches` 2件（approval / rejection） | **成立** |
| 契機は自動実行ではない | `trigger.invocation: false` | **成立** |
| 未解決の参照は推測しない | `BUSINESS_REFERENCE_UNRESOLVED`、該当 step の `function` は **`null`**（類似で埋めない） | **成立** |

## 4. 見つけた欠陥

`reference/business-system-design/` の fixture 4件のうち **2件が `PROCEDURE_LOAD_FAILED` で拒否**された。

```text
order-entry-business-procedure.json        FAIL PROCEDURE_LOAD_FAILED
                                           json: unknown field "identityStatus"
order-entry-follow-up-procedure.json       FAIL PROCEDURE_LOAD_FAILED
                                           json: unknown field "identityStatus"
```

**しかし README (`reference/business-system-design/README.md:172`) と CLI JSON 契約 (`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md:41`) はどちらも `PROCEDURE_SCHEMA_UNSUPPORTED` を約束していた。**

### 原因

`cmd/tei/cli_business_procedure.go` はこういう順序だった:

```go
fixture, err := readBusinessProcedureFixture(args.procedure)   // 厳密 decode が先
if err != nil { return failBusinessProcedure("PROCEDURE_LOAD_FAILED", ...) }
if fixture.SchemaVersion != ... { return failBusinessProcedure("PROCEDURE_SCHEMA_UNSUPPORTED", ...) }
```

**スキーマ検査は厳密 decode の後**にあった。未知 schema の文書は「この schema にフィールドが無いメンバー」で先に落ちるため、`PROCEDURE_SCHEMA_UNSUPPORTED` に到達しなかった。

### なぜ既存試験は通ったか

`cli_business_procedure_test.go:217` の "schema" ケースは

```json
{"schemaVersion":"business-procedure-model-reference-v1","artifactRole":"reference-authoring-fixture"}
```

と**未知フィールドを持たない**ため、厳密 decode が成功しスキーマ検査に到達していた。**出荷 fixture は unknown member を持つので、この形では再現しなかった。**

## 5. 修正

1. `internal/businessprocedure` に `ErrUnsupportedFixtureSchema` を追加
2. `readBusinessProcedureFixture` は**厳密 decode の前に**スキーマだけを容認的に読む。ただし**ファイルがちょうど1つのJSON文書のときだけ**（`trailingErr == io.EOF`）
3. caller は sentinel を `PROCEDURE_SCHEMA_UNSUPPORTED` にマップ

## 6. 実測（修正後）

| 入力 | 結果 |
| --- | --- |
| `order-entry-business-procedure.json` | `PROCEDURE_SCHEMA_UNSUPPORTED`、両 schema を名指し |
| `order-entry-follow-up-procedure.json` | 同じ |
| `order-entry-procedure-reference-set.json` | 同じ |
| `order-acceptance-business-procedure.json`（対応 schema） | ok・steps 7・診断0 |
| 対応 schema 内のメンバー誤字 | `PROCEDURE_LOAD_FAILED` `unknown field "manualInsturction"`（**厳密さは弱めていない**） |
| 2つ目のJSON文書 | `PROCEDURE_LOAD_FAILED`（**schema  shortcut が隠さない**） |
| artifactRole 不正 | `PROCEDURE_ARTIFACT_ROLE_UNSUPPORTED` |
| 読めないパス | `PROCEDURE_LOAD_FAILED` |

## 7. 途中で自分の修正が1件の回帰を作った

最初の実装では、shortcut を**全ファイル**に適用したため、**2つ目のJSON文書を持つファイルが `PROCEDURE_SCHEMA_UNSUPPORTED` に変わった**（従来は `PROCEDURE_LOAD_FAILED`「more than one JSON document」）。

5つの拒否経路を全部実測する検証を書いていたから見つかった。**shortcut を「ちょうど1文書」に限定**して両方の拒否が生きるようにした。

## 8. 変異試験（2件、どちらも FAIL）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | shortcut を無効化（厳密 decode 先に戻す） | 最初 build failed（`envelope` 未使用）→ **`false &&` 条件にして FAIL** |
| M2 | caller の sentinel マップを削除 | **FAIL** `PROCEDURE_LOAD_FAILED` になる |

## 9. 回帰確認

| 対象 | 結果 |
| --- | --- |
| `./internal/businessprocedure` | ok |
| `./cmd/tei`（full） | 実行中 |
| business-procedure 全試験（既存 + 新規2ケース） | ok |
| CI gate（`--fast`） | PR作成前に実行 |

## 10. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- `consumer-impact`・`release-graph`・`migration-fingerprint` など他面。

## 11. 位置付け

**「約束したエラーコードが出ていない」問題を見つけた回**である。実装にはコードも試験もあったが、**順序が違っていた**ため、出荷 fixture では現れなかった。**試験のフィクスチャが実物より薄い**（unknown member を持たない）ことが、この種の見落しを生む。
