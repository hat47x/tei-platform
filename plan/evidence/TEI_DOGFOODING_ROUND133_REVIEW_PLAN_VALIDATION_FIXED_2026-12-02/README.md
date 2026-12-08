# review-plan がモデルの validate 失敗を unresolved として名指しするようになった（2026-12-02、第133ラウンド）

- 解消: [#6713](https://github.com/hat47x/tei-platform/issues/6713)（前ラウンドで起票）を**同セッション内で実装解消**
- 前段: [第132ラウンド](../TEI_DOGFOODING_ROUND132_REVIEW_PLAN_VALIDATION_BLIND_2026-12-02/README.md)
- 状態: **壊れたモデルの計画は `unresolved: ["model-validation-has-errors"]` を持ち、照合値が動き、古いピンが拒否される。**

## 1. 目的

前ラウンドで起票した #6713 を実装解消する。**「subject が無い」は検出されるが「subject はあるが中身が壊れている」は検出されない**という非対称を直す。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| 分岐元 | `ebd658e57`（`origin/main`） |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 修正

### (1) `Context` に validation の要約を載せる

`internal/knowledgecontext/context.go`:

```go
Validation *ValidationSummary `json:"validation,omitempty"`

type ValidationSummary struct {
    ErrorCount int      `json:"errorCount"`
    Codes      []string `json:"codes,omitempty"`
}
```

`Build` が `validation.Validate(w)`（**CLIの `validate` と同じ関数**）を呼び、error があれば要約を記録する。**warning は載せない** — warning は subject を使えなくしないし、件数が無関係な理由で動く。

### (2) 計画がそれを `unresolved` へ畳む

`internal/knowledgecontext/builder_review.go`:

```go
if ctx.Validation != nil && ctx.Validation.ErrorCount > 0 {
    unresolved = append(unresolved, "model-validation-has-errors")
}
```

**既存の停止規則 `stop-when-required-evidence-or-authority-is-unresolved` がそのまま効く**ように、新しい語を既存の `unresolved` の仕組みへ入れた。新しい停止規則を足していない。

## 4. 実測（修正後）

### 壊れたモデルの計画

```text
unresolved=["model-validation-has-errors"]
fp=sha256:44c18600f1fb30d59598c8e1a3ff9857536290959487773a12ab22c2fef69a30
```

### 古いピンが拒否される

```text
exit=1
Builder Review Plan fingerprint mismatch:
expected=sha256:36d7178b0bf180e84140f7f52d5ef0475f1a2824eaeab3a5250b619a2f46b440
current=sha256:44c18600f1fb30d59598c8e1a3ff9857536290959487773a12ab22c2fef69a30
```

**前ラウンドでは `exit=0` で通っていた**ケースが、いま拒否される。

### knowledge-context も要約を運ぶ

```text
validation={"errorCount": 5,
 "codes": ["HEADER_DETAIL_BINDING_SOURCE_ATTRIBUTE_OUTSIDE_RELATION_SOURCE",
           "HEADER_DETAIL_BINDING_SOURCE_ATTRIBUTE_OUTSIDE_RELATION_SOURCE",
           "UNKNOWN_PERSISTENCE_ATTRIBUTE",
           "UNKNOWN_PERSISTENCE_RELATION_STORAGE_SOURCE_ATTRIBUTE",
           "UNKNOWN_QUERY_RESULT_ATTRIBUTE"]}
```

**5件の error がコード名で並ぶ。**

### 健全なモデルは静かなまま

`reference/workspace` では `validation` 欄が**現れず**、計画の `unresolved` は `null`、照合値も変わらない（`sha256:36d7178b...`）。**既存の証拠と比較できる。**

## 5. 既存の設計と衝突しないことの確認

既存試験 `TestBuilderReviewPlanFingerprintTracksRoutingNotKnowledgeContent` は、**知識の内容が変わっても照合値は動かない**ことを固定している（`DataDesign.Data` を変えても同じ）。一方 **`unresolved` の語が変われば照合値が動く**ことも同じ試験が固定している。

**今回の修正は、まさにその認められた経路（`unresolved` の語）を使っている。** 知識の内容を照合値へ混ぜていない。

## 6. 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | validation を `unresolved` へ畳まない（**出荷時の状態**） | **FAIL** `a broken model produced a plan with no unresolved entry`・`validation errors did not move the plan fingerprint` |
| M2 | `ErrorCount == 0` でも畳む | **FAIL** `a model with &{0 []} validation summary was reported broken` |

## 7. 併せて足した試験

`internal/knowledgecontext/builder_review_validation_test.go`（3ケース）:

1. 壊れたモデルの計画が `model-validation-has-errors` を名指し、**停止規則が残っている**こと
2. 健全なモデル（`nil` と `ErrorCount: 0`）が静かなままであること
3. **validation の状態が照合値を動かす**こと

## 7A. 遭遇した main の既存失敗（起票）

sync 後の `./tools/repository-plan-check` が FAIL した。**自分の変更を疑ったが、main `b8e59fad9` を clean に checkout しても同じく FAIL した。**

```text
--- FAIL: TestEveryDiagnosticCodeIsMentionedByATest (69.12s)
    SAVE_PG_DECIMAL_WIDTH has no test that mentions it; declared in saveunit/postgres.go
    ... 28件
```

28件すべてが `internal/saveunit/postgres.go` の `SAVE_PG_*`。**`SAVE_PG_DECIMAL_WIDTH` は宣言以外に1件も参照が無く**（`total_refs=1`）、到達試験が無い。許可リスト `uncoveredDiagnosticCodesAllowed` にも載っていない。

**これは私の変更とは無関係な main の既存失敗であり、すべての PR の `plan-check` を赤くする。** [#6758](https://github.com/hat47x/tei-platform/issues/6758) に起票し、提案（許可リストへ理由付きで追記／到達試験を足す）を書いた。**本ラウンドの修正はこの失敗と独立に検証済み**（`./internal/knowledgecontext`・`./internal/validation`・`./cmd/tei` full 892.683秒・CI gate 6ステージ）。

## 8. 回帰

| 対象 | 結果 |
| --- | --- |
| `go build ./...` / `go vet ./...` | clean |
| `./internal/knowledgecontext` | ok |
| `./internal/validation` | ok |
| `./cmd/tei`（full） | ok（892.683秒） |

## 9. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- `knowledge-review-handoff` / `disclose` がこの新しい `unresolved` をどう扱うか（**未検証**。handoff は `qualified-for-disclosure` を要求するので、壊れたモデルでは handoff が作れなくなる可能性がある。**次ラウンドで確認する**）。

## 10. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 11. 位置付け

**前ラウンドで起票した欠陥を、同じセッション内で実装解消した回**である。**新しい停止規則を足さず、既存の `unresolved` の仕組みへ語を1つ足すだけで済ませた**のは、既存の設計が既に正しい形をしていたからである。

**「既存試験が何を固定しているかを読んでから直した」**のも要点だった。`TestBuilderReviewPlanFingerprintTracksRoutingNotKnowledgeContent` が「内容ではなく経路を映す」と明示していたため、**知識の内容を照合値へ混ぜずに済んだ。**
