# status.md が存在しない rea-evidence の candidate mode を案内していた（2026-12-01、第114ラウンド）

- 解消: [#6427](https://github.com/hat47x/tei-platform/issues/6427) を**同ラウンドで起票して docs 修正**
- 追加起票（後に誤りと判明）: [#6429](https://github.com/hat47x/tei-platform/issues/6429)（`external-candidates` の trailing JSON 受入）
- 前段: [第113ラウンド](../TEI_DOGFOODING_ROUND113_PLUGIN_LOCK_ENVELOPE_VALIDATION_2026-12-01/README.md)
- 状態: **公開状態文書と T1-A 作業票を実CLIの入口へ合わせた。**

## 1. 目的

未使用の面 `rea-evidence` / `external-candidates` を使い、REA Evidence の受領から外部候補投影までのCLI経路を検証した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `3ae6b2a1a`（`origin/main`） |
| CLI実行物 | `sha256:e67d106ece032565c1221186c649b745c42c0a80b56ab4ede3a9142004ddba24` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 見つけた文書欠陥

`docs/status.md:16` が `tei rea-evidence -observation-id … -relation-id …`（`mode=candidate`）を外部候補投影のCLI Adapterとして案内していた。

**実CLIではその引数は拒否され、実際の経路は `external-candidates`。**

```text
$ tei rea-evidence -analysis-output <graph.json> \
    -observation-id synthetic-node-selected -relation-id synthetic-relation-selected
INVALID_ARGUMENT: rea-evidence does not accept positional arguments

$ tei external-candidates -evidence-path <graph.json> -tool-version 6.8.0 \
    -observation-id synthetic-node-selected -relation-id synthetic-relation-selected
ok:true
```

**同じ stale claim が `plan/design/REA_T1A_EXTERNAL_OBSERVATION_ADMISSION_2026-11.md` の §2 と §5 D2 にもあった。** `plan/MASTER_PLAN.md` と `REA_ONE_FUNCTION...md` の該当箇所は**旧CIスクリプトの誤りを記録した歴史文書**なので、そのままにした。

## 4. 修正

- `docs/status.md`: Adapter を `tei external-candidates -evidence-path … -tool-version … -observation-id … -relation-id …` に修正し、`rea-evidence` は原本Receiptと派生Request/Viewの検査を担い、候補選択modeを持たないと明記
- `plan/design/REA_T1A...md`: §2 と §5 D2 を実装帰納として修正。当初案と実装の違いを履歴として残した
- `cmd/tei/cli_contract_rea_scope_test.go`: `docs/status.md` に stale claim が無く、実際の Adapter 名があることを検査する回帰テストを追加

## 5. 変異試験

stale claim を status.md に戻すと:

```text
--- FAIL: TestStatusNamesTheActualREACandidateAdapter
docs/status.md still names the nonexistent rea-evidence candidate mode
```

復元後は PASS。

## 6. 追加発見（後に誤りと判明）: trailing JSON の受入差（#6429）

REA Graph fixture の後ろに ` {}` を追加したところ、`rea-evidence` は `mismatch`、`external-candidates` は `ok:true` に見えたため [#6429](https://github.com/hat47x/tei-platform/issues/6429) を起票した。

**しかし再測定で、これは測定スクリプトの誤りだった。** `external-candidates` 用のファイルを作る処理が、trailing を付けたファイルを clean fixture で上書きしていた。正しく Graph fixture に ` {}` を付けて再実行した結果:

```text
external-candidates -> ok:false, EXTERNAL_CANDIDATE_UNUSABLE,
invalid character '{' after top-level value
```

`rea-evidence` と同じく trailing document を拒否する。**#6429 は修正コメントを付けて close した。** 同じ bytes の受入差は存在しなかった。

### 同時に足した回帰試験

「REA 入力の trailing document は両経路とも拒否する」を pin する試験を `internal/externalanalysis/receive_trailing_document_test.go` に追加した。**clean と trailing の両方を読み、digest と byte 数が違うことを確認してから成否を比較する**ため、#6429 を生んだ「consumer 用ファイルを上書きして clean を読む」測定ミスは同じ形では通らない。

変異: `parseDocument` の入力を先頭1文書だけに縮めると FAIL（`a second JSON document was read as a whole receipt`）。

## 7. 委任

- **Step 3.7 Flash** に REA producer/consumer の形状・strict validation・raw stdout 組合せを調査させた。**#6392/#6413 と同種の envelope 誤消費は無い**という結論と、`rea-evidence` stdout を `external-candidates` へ渡すと拒否されることを確認。
- **Step 5 Preview** に `rea-evidence` の request/response validation と diagnostics を調査させた。**反復可能でない単値フラグ（例: `-analysis-output` の重複）が受理される**ことと、unknown provider version が受入版を列挙しないことを指摘。**trailing JSON に関する同エージェントの『rea-evidence は無視する』という記述は実測と食い違い、後段の json.Unmarshal が拒否したため、その記述は採用しなかった。**

## 8. 回帰確認

| 対象 | 結果 |
| --- | --- |
| focused tests | ok |
| CI gate（`--fast`） | 6ステージ PASS |
| `./tools/repository-plan-check` | ok |

## 9. NOT RUN

- #6429 は誤報と判明したため close（修正対象なし）。
- 実REAツール実行、実DB・実Provider・実Host、HTTP・Desktop。

## 10. 位置付け

**「公開文書が実在しないCLI入口を案内する」問題を見た回**である。実CLIで最初の一回が失敗するため、ドッグフーディングの妨げになる。文書を直すだけでなく、**stale claim を戻すと失敗する回帰テスト**を足した。
