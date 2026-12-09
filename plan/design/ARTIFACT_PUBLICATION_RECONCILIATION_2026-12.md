# 公開した設計成果物と現在の宣言の照合

- 状態: 実装済みの現行基線（`internal/artifact`・`tei artifact-status`。合成の公開物と参照用の作業領域で確認。実配布先のConsumer観測は未検証）
- 対応課題: なし（この読み取りは提案と照合だけを行い、公開・配布・採用を決めない）
- 関連: ADR-0045（生成器と生成物のライフサイクル設計の提案）、[`DERIVED_DESIGN_ARTIFACTS_DESIGN_2026-11.md`](DERIVED_DESIGN_ARTIFACTS_DESIGN_2026-11.md)、[`ARTIFACT_INPUT_CONTRACT_2026-11.md`](ARTIFACT_INPUT_CONTRACT_2026-11.md)
- 役割: ある時点で公開した設計成果物（`tei artifacts -out`）と、現在の宣言から導出した成果物を読み取り専用で比べ、差と修正候補を返す。新しい保存先・公開経路・Consumerは作らない。

## 解く問題

`tei artifacts` は成果物・manifest・evidence を一つのディレクトリへ公開する。公開した後、宣言（Source と意味）が変われば、公開物は現在の宣言と食い違う。従来、その食い違いを読む製品の入口は無かった。`tei artifacts -check` は同じ実行の中で導出した一式の内部整合を見るだけで、以前に公開した一式との差は見ない。

このため、公開物が現在の宣言からずれていることを、運用者はディレクトリと現在の生成結果を手で比べるか、Consumer の表示から推測するしかなかった。

## 現在の結論

1. **比べるのは二つの一式。** 公開物の `manifest.json` と、いま宣言から導出した一式の manifest。どちらも `Manifest.Verify` を通ったものだけを比べる。検証できない manifest は比較を拒否する。
2. **差は種類ごとに一つずつ返す。** 入力版の移動、公開されていない成果物、公開物にしかない成果物、同じ導出同一性での内容移動、完備性・整合所見の差、ファイル名の衝突、公開ディレクトリのファイル欠落・内容差・余剰ファイルを区別する。
3. **完備性と整合所見は「差」として比べる。** 両側が同じ incomplete／同じ所見なら差ではない。同じ事実を差として報告すると、一致している公開物を stale と呼び、直せない再公開を提案することになる。両側の値は `published`／`current` の要約に残す。
4. **公開ディレクトリも読む。** 現在の導出が名指す各ファイルをバイトで比べ、導出が名指さないファイルを余剰として返す。`manifest.json` と `evidence.json` は公開の付帯物であり、成果物の余剰として数えない。
5. **修正候補は再公開だけ。** 現在の一式が公開可能（整合所見0件・manifestが完全・ファイル名衝突なし）なときだけ、`republish-artifact-set` を候補として返す。公開できない一式では、その理由を差ごとに返す。逆操作・部分公開・Consumer の更新は発明しない。
6. **候補は実行ではない。** この読み取りは何も書かず、公開もしない。再公開は既存の `tei artifacts` の仕事であり、成功・Consumer の受領・意味の受理はこの読み取りの主張ではない。

## 差の種類

| 種類 | 意味 |
| --- | --- |
| `input-revision-moved` | 公開物と現在の導出が別の入力版から作られている |
| `artifact-not-published` | 現在の宣言が作る成果物が公開 manifest に無い |
| `published-artifact-not-produced` | 公開 manifest にある成果物を現在の宣言が作らない |
| `artifact-digest-moved` | 同じ導出同一性（種別・規則・版・規則指紋）で成果物の digest が違う |
| `published-set-incomplete` | 公開物と現在の導出で manifest の完全性が違う |
| `published-set-inconsistent` | 公開 manifest と現在の一式で整合所見の集合が違う |
| `current-file-name-collision` | 現在の宣言の二つの成果物が同じ出力ファイル名を要求する（公開が拒否される） |
| `published-file-missing` | 現在の導出が名指すファイルが公開ディレクトリに無い |
| `published-file-moved` | 公開ディレクトリのファイルの中身が現在の成果物と違う |
| `unexpected-published-file` | 公開ディレクトリに、現在の導出が名指さないファイルがある |

## CLI と JSON

`tei artifact-status -workspace <dir> -application <id> -published <dir>` は封筒付き JSON を返す。

- `result.comparison` — `application`・`status`（`current`／`stale`）・`published`／`current` の要約（`manifestDigest`・`inputRevision`・`entries`・`complete`・`findings`）・`drifts[]`・`files`（`compared`・`matched`・`missing`・`moved`・`unexpected`）・`note`。
- `result.remediation` — `candidates[]`（`driftKind`・`subject`・`kind` (`republish-artifact-set`)・`why`・`caveats[]`）、`notDerived[]`（`driftKind`・`subject`・`reason`）、`note`、`unchecked[]`。
- 差は `candidates` か `notDerived` のどちらか一方にちょうど一度現れる。
- 終了コード: `0` は比較を作れたこと（`status: current` は比較した二式が一致したことだけを言う）、`2` は引数エラー・読めない／検証できない公開 manifest、`1` は成果物導出の失敗。

## 検証

| 確かめたこと | 場所 |
| --- | --- |
| 一致する公開物に差を作らないこと、ファイルを1件ずつ比べること | `internal/artifact/reconcile_test.go` |
| 内容が変わった成果物を digest 移動とファイル移動の両方で返すこと | 同上 |
| 追加された成果物・廃止された成果物を、manifest の差とファイルの差（欠落・余剰）に分けること | 同上 |
| 入力版の移動、公開物の不完全・不整合を返すこと | 同上 |
| 両側が同じ incomplete／同じ所見のときに差としないこと（要約には残すこと） | 同上 |
| 検証できない公開 manifest を比較せず拒否すること、ファイル名衝突を候補にしないこと | 同上 |
| 差ごとに候補か候補を導けない理由のどちらか一方がちょうど一度返ること | 同上 |
| 比較が公開ディレクトリを書き換えないこと | 同上 |
| CLI の引数拒否・未知／読めない公開物・ヘルプ・封筒・catalog の署名 | `cmd/tei/cli_artifact_status_test.go` |

**参照用の作業領域 `reference/standard-crud/workspace` の `ledger` を実際に `tei artifacts -out` で公開し、同じ宣言で読み、ファイルを変異させて読み、余剰ファイルを置いて読む経路を確認した。** 公開 manifest を壊した場合は `INVALID_ARGUMENT` で拒否する。

## 結論を出していない範囲

- **Consumer が何を読んでいるかは観測していない。** 公開ディレクトリは Consumer の配信元とは限らず、Consumer が既に複製したファイルは再公開で変わらない。
- **再公開の成立は確かめていない。** この読み取りは公開を実行も検証もしない。候補の適用は既存の `tei artifacts` の実行と、その結果の別の観測である。
- **公開物・Consumer・意味の受理は別の資格である。** `status: current` は二つの manifest とファイルが一致したことであり、公開の正しさ・意味の受理・配備の健全性ではない。
- 実配布先・実 Consumer・外部の監視基盤との継続的な照合はこの機構の範囲外である。
