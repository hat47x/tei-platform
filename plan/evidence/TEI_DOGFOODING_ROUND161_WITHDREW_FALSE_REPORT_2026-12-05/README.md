# 自分で起票した #7082 を、契約を読み直して取り下げた（2026-12-05、第161ラウンド）

- 取り下げ: [#7082](https://github.com/hat47x/tei-platform/issues/7082)
- 前段: [第160ラウンド](../TEI_DOGFOODING_ROUND160_TWO_FIXES_MERGED_2026-12-05/README.md)
- 状態: **自分の起票が誤りだったことを契約と既存試験で確認し、実装を戻して取り下げた。欠陥は起票していない。**

## 1. 目的

保留中の PR を待つ間に **#7082（`validate -json` が失敗時に `diagnostics: []` を返す）** を実装しようとした。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `beec07f94`（`origin/main`） |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実装したこと（後に撤回）

`internal/operations/validation_report.go` の `Diagnostics` に `omitempty` を付け、失敗時は欄を省く。CLI の失敗経路も `Diagnostics` を nil のままにした。

**実測では意図通りに動いた:**

```text
失敗時: top keys ['error','ok','schemaVersion']   diagnostics present: False
成功時: diagnostics present: True len=4
```

## 4. 既存試験が止めた

私が足した試験は通ったが、**既存の試験が3件落ちた:**

```text
--- FAIL: TestValidateWorkspaceJSONValid
--- FAIL: TestValidateWorkspaceJSONLoadFailure
--- FAIL: TestValidateWorkspaceJSONFingerprintsChangeWithContent
    cli_validation_test.go:22: invalid CLI result: {... Diagnostics:[] ...}
```

`cli_validation_test.go:19` の共有ヘルパー:

```go
if report.SchemaVersion != "tei.cli.validate/v0" || report.Diagnostics == nil {
    t.Fatalf("invalid CLI result: %+v", report)
}
```

**「診断は常に非 nil」を固定していた。** この試験は `e57ab2be7`（"feat(cli): add bounded read-only discovery and JSON validation contract (#1155)"）で入っている。

## 5. 契約を読み直したら、明示されていた

`plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md:95`:

> `validate -json`の失敗JSONは`diagnostics`を**常に空配列として持ち**、`error.code`と`error.message`のみで種別を伝える。

**「失敗時は空配列を必ず持つ」は契約どおりだった。** **欠陥ではなく、私の前提が誤りだった。**

さらに `:155` の表にも:

> | **キーは在り値が `null`** | `omitempty` が無く nil | `ValidationReport.diagnostics`（`"diagnostics": null`） | 欄は在るが値が無い（空集合） |

**「欄は在るが値が無い」を1つの状態として定義している。** 私はこれを「2つの意味の混同」と読んだが、**契約は「失敗時は空、種別は error.code」という一貫した設計を選んでいた。**

## 6. 撤回

- 実装を `git checkout --` で戻した（作業ツリーは clean）
- 私が足した試験を削除した
- **#7082 に取り下げの理由をコメントし、close した**
- 既存3試験が通ることを再確認した: `ok tei/cmd/tei 0.079s`

## 7. 何が誤りだったか

**私は「`diagnostics: []` を『検査して0件』と読む呼び手は誤読する」と考えて起票した。** しかし契約は **「失敗時は空配列を持ち、種別は `error.code` で伝える」** と定めており、**呼び手は `error` を見て分岐する設計**である。

**「両方あるとき、どちらが正か」が未記載だと考えたが、契約は `error.code` が種別を伝えると書いていた。** **該当箇所を読まずに、欄の存在だけを見て判断した。**

## 8. 同族の #7007 との区別

**#7007（`three-element validate` の4欄 null）は別の契約に属する。** そちらは `three-element` の投影であり、**`crud_gaps.go:17` が「`Gaps` は決して null でない」と明記**している。**#7120 の修正はその規則に従うものであり、本件の取り下げとは独立している。**

## 9. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。

## 10. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 11. 位置付け

**「自分の起票が誤りだったことを、契約と既存試験で確認して取り下げた回**である。

**第147ラウンド（`README 19` の誤報）と同じ失敗をした** —— **「疑わしい」だけで起票し、定義を読まなかった。** 違いは、**今回は既存試験が実装変更を止めてくれたこと**である。**試験が無ければ、契約に反する変更を merge していた可能性がある。**

**教訓は2つ:**
1. **疑わしいと思ったら、まず契約の該当行を読む**（第147の反省を実行できていなかった）
2. **実装を変える前に既存試験を走らせる**（今回は走らせたので止まった。順序は正しかったが、契約を先に読めば実装の時間は不要だった）
