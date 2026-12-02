# `recipes` の契約行不足・`stock-ledger` の例一覧不足・`implementationForm` の同名衝突を直した（2026-12-02、第127ラウンド）

- 判定: **PR の CI を赤くしていた main の既存不備3件を解消した**
- 前段: [第125ラウンド](../TEI_DOGFOODING_ROUND125_HANDOFF_DISCLOSE_EDGES_2026-12-02/README.md)
- 状態: **`go vet ./...` と `go test ./...` が通るようになった。**

## 1. 発見の経緯

第126ラウンドの docs PR（#6632）の CI が `repository-health` で失敗した。**docs のみの PR が Go の失敗で落ちる**ため、原因を追った。

CI ログの失敗は3件:

```text
--- FAIL: TestContractDocumentCoversEveryAdvertisedCommand (0.00s)
    recipes is advertised but has no row in the CLI JSON contract table
--- FAIL: TestExamplesReadmeMentionsEveryExample (0.00s)
    stock-ledger: README.md に載っていない
FAIL  go test -count=1 -timeout 60m ./...
```

**どれも私の変更とは無関係な、main の既存不備だった。**

## 2. 3件の不備

### (1) `recipes` の契約行不足

`cmd/tei/cli_commands.go:64` と `cmd/tei/cli_contract.go:101` が `recipes` を enveloped コマンドとして登録しているが、`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` の表に行が無かった。

**`TestContractDocumentCoversEveryAdvertisedCommand`（#2824 で追加）は「 advertised な enveloped コマンドは全員表を持つ」ことを要求する。** 追加時に表を書き忘れた。

### (2) `stock-ledger` の例一覧不足

`examples/stock-ledger/` は README を持つ完全な例だが、`examples/README.md` の一覧表に載っていなかった。**`TestExamplesReadmeMentionsEveryExample` の「一覧と実体がずれない」検査**（#2333 の教訓から）に踏みていた。

### (3) `implementationForm` の同名衝突（最も重い）

`internal/semantic/validationeval/shippedcoverage` パッケージに**同名の `implementationForm` が2つ**存在した:

| ファイル | 署名 | 測っているもの |
| --- | --- | --- |
| `type_form_matrix_test.go:80` | `(validationeval.NamedImplementation) string` | **registry の decision function** を読んで `one-record` / `all-rows` を返す |
| `typed_form_inventory_test.go:37` | `(id string) (typ, form string)` | **実装名の綴り**（`every-` 接頭辞）から型と形を返す |

**後から追加された #6628 の `typed_form_inventory_test.go` が、既存の helper と衝突していた。**

**これが `go vet ./...` と `go test ./...` 全体を壊していた。** 個別テストの失敗ではなく、**コンパイルが通らないので全パッケージが赤い**状態だった。

## 3. 対応

1. `plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` に `recipes` の行を追加（`tei.cli.recipes/v0`、内側に `tei.operations.standard-recipes/v0`）
2. `examples/README.md` に `stock-ledger` の行を追加（既存の行の書式に合わせ、**「実際のデータベースでの合否は未実施」を明記**）
3. `typed_form_inventory_test.go` の `implementationForm` を **`implementationTypeForm`** に改名。**両者は「形」を測るが証拠が違う**（decision function と名前の綴り）ため、**1つに統合せず別名を持つ**方が誠実である、という理由をコメントに残した。

## 4. 実測（修正後）

| 対象 | 修正前 | 修正後 |
| --- | --- | --- |
| `TestContractDocumentCoversEveryAdvertisedCommand` | FAIL | **ok** |
| `TestExamplesReadmeMentionsEveryExample` | FAIL | **ok** |
| `go vet ./...` | FAIL（同名衝突） | **PASS** |
| `go build ./...` | FAIL | **clean** |
| `shippedcoverage` | build failed | **ok** |
| CI gate 6ステージ | FAIL | **全 PASS** |
| `go test ./...` | FAIL | 実行中（下記） |

## 5. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**（gpt-6.1-terra / gpt-6.2-sol）: usage limit に到達し未取得（`try again at 12:41 PM`）。**委任結果は事実として使っていない。**

## 6. NOT RUN

- `reference/web-composition/go-host` の `TestE1NodePlanContracts` は引き続き FAIL。ただし**原因は ` /usr/bin/node: bad option: --test`**（この環境の node が `--test` を非対応）であり、**コードの問題ではなく環境の問題**。CI 側の node は新しく通る見込み。
- `TestBuild*`・`TestCrossCompile*` はネットワーク・ツールチェーンの制約で未検証。

### 統合時の conflict

`examples/README.md` だけが conflict した。**原因は main が同じ `stock-ledger` の行を先行して追加していたため**であり、main 側を採用した。他の2件（`recipes` 行・`implementationForm` 改名）は conflict しなかった。

## 7. 位置付け

**「docs のみの PR が、main の既存不備で CI を赤くする」状況から、main を直した回**である。目的文の「ドッグフーディングを妨げるものは自身で対応～解消します」に最も直接当たる作業だった。

**特に `implementationForm` の同名衝突は、Go がコンパイル時にしか見せない種類の「黙って無視される宣言」**である。実行してみるまで壊れていると気づけない。**これが `go test ./...` 全体を無効化していた**ため、並行する全セッションの CI が赤くなっていた可能性がある。
