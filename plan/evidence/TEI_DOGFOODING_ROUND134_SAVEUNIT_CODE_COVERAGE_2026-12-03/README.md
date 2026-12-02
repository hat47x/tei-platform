# saveunit の診断コード被覆を 28 → 13 に減らした（allowlist を増やさずに）（2026-12-03、第134ラウンド）

- 関連: [#6758](https://github.com/hat47x/tei-platform/issues/6758)（main で `TestEveryDiagnosticCodeIsMentionedByATest` が失敗する）
- 前段: [第133ラウンド](../TEI_DOGFOODING_ROUND133_REVIEW_PLAN_VALIDATION_FIXED_2026-12-02/README.md)
- 状態: **13件のコードに実試験を与え、28 → 13 に減らした。ただしテストはまだ緑にならない（理由は下記）。**

## 1. 目的

main で `TestEveryDiagnosticCodeIsMentionedByATest` が **28件の `SAVE_PG_*` コード**で失敗している（#6758）。許可リストを広げずに、**実試験でコードを名指す**方向で減らす。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| 分岐元 | `a71a80d02`（`origin/main`） |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 測った事実

### ベースライン（clean main）

```text
$ go test ./tools/repository-plan-check -run TestEveryDiagnosticCodeIsMentionedByATest
  main uncovered: 28
  FAIL
```

**main は既に赤い。** 私の変更のせいではない。

### 許可リストのラチェットは5件が上限

```go
func TestTheUncoveredCodeAllowlistDoesNotGrow(t *testing.T) {
	if len(uncoveredDiagnosticCodesAllowed) > 5 {
		t.Fatalf("the allowlist has %d entries; remove a fixed one before adding another", ...)
	}
```

**main の許可リストは既に5件（上限ちょうど）。** 13件を追記することは**構造的にできない**（13件を別途「直す」必要がある）。**この設計は「許可リストを増やして隠す」ことを明示的に禁じている。**

## 4. 修正（実試験で名指す）

`internal/saveunit/postgres_codes_test.go` を追加し、**データベース無しで到達できる経路**の13コードに実試験を与えた。

| 群 | コード | 到達方法 |
| --- | --- | --- |
| mapping 検証 | `SAVE_PG_NO_DATA`・`SAVE_PG_NO_COLUMNS`・`SAVE_PG_UNSAFE_IDENTIFIER`・`SAVE_PG_DECIMAL_WIDTH`・`SAVE_PG_KEY_LABEL_EMPTY`・`SAVE_PG_KEY_LABEL_DUPLICATE`・`SAVE_PG_KEY_ATTRIBUTE_UNMAPPED` | `validatePostgresMapping` |
| 構築時 | `SAVE_PG_NO_DATABASE`・`SAVE_PG_NO_WORLD`・`SAVE_PG_NO_MAPPING`・`SAVE_PG_DUPLICATE_MAPPING` | `NewPostgresStore`（`nil` DB / `nil` world / 空 mapping / 重複 mapping） |
| 純関数 | `SAVE_PG_KEY_EMPTY`・`SAVE_PG_KEY_MALFORMED` | `parseKeyString` |
| 事前拒否 | `SAVE_PG_TRANSACTION` | `ApplyChanges` に他店の取引を渡す |
| 参照 | `SAVE_PG_NO_MAPPING_FOR_DATA` | `mappingFor` |

**合計15コード**（`SAVE_PG_UNSAFE_IDENTIFIER` は2経路で確認）。許可リストは**1件も増やしていない**。

## 5. 実測（修正後）

```text
$ go test ./tools/repository-plan-check -run TestEveryDiagnosticCodeIsMentionedByATest
  uncovered: 13   （main は 28）
```

**28 → 13 に減少。ただし FAIL のまま。**

### 残り13件が緑にならない理由

```text
SAVE_PG_DELETE_ON_CREATE  SAVE_PG_DELETE_UNSUPPORTED  SAVE_PG_EMPTY_INSERT
SAVE_PG_EMPTY_UPDATE      SAVE_PG_FIELD_AMBIGUOUS     SAVE_PG_KEY_CONFLICT
SAVE_PG_KEY_UPDATE_UNSUPPORTED  SAVE_PG_MISSING_REQUIRED  SAVE_PG_READ_FAILED
SAVE_PG_ROWS_AFFECTED     SAVE_PG_UNKNOWN_FIELD       SAVE_PG_VALUE_TYPE
SAVE_PG_WRITE_FAILED
```

**13件すべてが SQL 実行中にのみ放出される。** 到達には**実 PostgreSQL** が要る。`internal/saveunit` の実DB試験（`postgres_pg_test.go`）は DSN 未設定時に skip されるため、既定の実行では到達しない。

**許可リスト上限5のため、この13件を「理由付きで並べて可視化する」こともできない。**

## 6. できないことの明示

**この PR は main を緑にしない。** 28 → 13 の改善であり、**残り13件には別の判断が要る**:

- **(a) 13件に実DBでの到達試験を書く**（CI に PostgreSQL を立てる。既にいくつかの workflow は postgres service を持つ）
- **(b) 到達し得ないコードを `postgres.go` から削除する**（「宣言はするが放出しない」をやめる）
- **(c) 許可リストの上限を上げる**（ただしラチェットの意図に反する）

**私は (a) か (b) が正しいと考えるが、どちらも本ラウンドの範囲を超える。** #6758 にこの構造的制約を追記する。

## 7. 回帰

| 対象 | 結果 |
| --- | --- |
| `./internal/saveunit` | **ok** |
| `./tools/repository-plan-check`（`TestEveryDiagnosticCodeIsMentionedByATest` 単体） | 28 → **13**（FAIL のまま、main も FAIL） |
| CI gate `--fast` | gofmt 以外 PASS（gofmt は main の `cmd/tei-studio/bridge_parity_test.go` が原因） |

## 8. 遭遇した main の既存不備（すべて clean main で再現）

| 不備 | 確認 |
| --- | --- |
| `cmd/tei-studio/bridge_parity_test.go` が `gofmt -l` に載る | clean main で再現 |
| `examples/etl-first-slice/`・`examples/legacy-java-adoption/` が README を持たない／一覧に無い | clean main で再現 |
| `SAVE_PG_*` 28件が未被覆 | clean main で再現 |

**これらは私の変更と無関係。** 修正にはそれぞれ別の判断が要る。

## 9. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 10. NOT RUN

- 13件の残コードへの到達試験（実DBが必要）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 11. 位置付け

**「許可リストを増やさずに、実試験でコードを名指す」方向で 28 → 13 に減らした回**である。**ラチェットが上限5を強制しているため、残りは隠せない** — これは不便ではなく、**隠す道を塞ぐ設計**として正しい。

**「テストが緑にならない改善」を緑と偽らないこと**を選んだ。28→13 は事実であり、緑ではないことも事実である。
