# T1-A D2 に残った stale candidate mode を直し、#6427 を完全解消した（2026-12-01、第115ラウンド）

- 解消: [#6427](https://github.com/hat47x/tei-platform/issues/6427)（PR #6430 の follow-up）
- 前段: [第114ラウンド](../TEI_DOGFOODING_ROUND114_REA_CANDIDATE_DOCS_2026-12-01/README.md)
- 状態: **status.md だけでなく T1-A 作業票 §5 D2 まで修正し、両文書を回帰試験で固定した。**

## 1. なぜ follow-up が必要だったか

PR #6430 は `docs/status.md` と T1-A §2 を直したが、**§5 D2 の見出しと本文の stale claim は置換されずに残っていた**。統合後に `git grep 'rea-evidence -observation-id\|mode=candidate'` を実行し、T1-A D2 に2件残っていることを確認した。

**「対象ファイルを1箇所直した」では不十分で、同じ主張の全出現を検索する必要があった。**

## 2. 修正

`plan/design/REA_T1A_EXTERNAL_OBSERVATION_ADMISSION_2026-11.md` §5 D2 を、実装帰納として次の内容に修正:

- 当初案は `rea-evidence` のCandidate投影mode
- 実装は `tei external-candidates -evidence-path … -tool-version … -observation-id … -relation-id …`
- `rea-evidence` は原本Receiptと派生Request/Viewの検査を担い、候補選択modeを持たない

歴史文書の当初案自体は消さず、**実装との差を明記**した。

## 3. 回帰試験

`cmd/tei/cli_contract_rea_scope_test.go` に `TestREAT1AD2NamesTheActualCandidateAdapter` を追加し、T1-A 文書にも stale claim が無く実際の Adapter 名があることを検査する。

## 4. 変異試験

T1-A D2 を stale claim に戻すと:

```text
--- FAIL: TestREAT1AD2NamesTheActualCandidateAdapter
T1-A D2 still names the nonexistent rea-evidence candidate mode
```

復元後は PASS。

## 5. 回帰確認

| 対象 | 結果 |
| --- | --- |
| status.md / T1-A D2 の文書ガード | ok |
| CI gate（`--fast`） | 6ステージ PASS |
| `./tools/repository-plan-check` | ok |

## 6. NOT RUN

- #6429 は再測定で誤報と判明し close（trailing は両コマンドとも拒否）。
- 実REAツール実行、実DB・実Provider・実Host、HTTP・Desktop。

## 7. 位置付け

**「直したつもりの文書に、別節の同じ主張が残っていた」ことを検索で見つけた回**である。status.md 用の回帰試験だけでは T1-A D2 を守れないため、**文書ごとのガードを追加した**。

## 8. 追加訂正: #6429 は測定スクリプトの誤り

第114ラウンドで `external-candidates` が trailing JSON を受理するように見えた件は、**consumer 用ファイルを clean fixture で上書きしていた**ことが原因だった。正しく trailing を付けて再測定すると `EXTERNAL_CANDIDATE_UNUSABLE` となり、`rea-evidence` と同じ結果だった。#6429 に訂正コメントを付けて close した。
