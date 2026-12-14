# 記録した Source Index と現在の設計情報の照合

- 状態: 実装済みの現行基線（`tei source-status`。合成Workspaceと参照用の作業領域で確認。実Consumerの読取りは未観測）
- 対応課題: なし（この読み取りは照合と候補だけで、再索引・消費者の再評価・意味の受理を決めない）
- 関連: [`SOURCE_REVISION_CORRESPONDENCE_AND_CONSUMER_IMPACT_2026-11.md`](SOURCE_REVISION_CORRESPONDENCE_AND_CONSUMER_IMPACT_2026-11.md)、[`ARTIFACT_INPUT_CONTRACT_2026-11.md`](ARTIFACT_INPUT_CONTRACT_2026-11.md)
- 役割: 呼び手が以前に記録した Source Index の snapshot と、現在の Workspace が持つ管理対象 Source のバイト列を、読み取り専用で比べる。新しい索引・新しい保存先・Consumer は作らない。

## 解く問題

`tei source-index` は管理対象 Source ごとの path と byte 指紋、Workspace の同一性を返す。設計者・Generator・Consumer はその結果を記録して後で参照するが、記録した後に Source が変われば、記録は現在の設計情報と食い違う。従来、その食い違いを製品の入口から読む方法は無く、`inspect -expected-fingerprint` は主体単位の snapshot で止まり、`tei source-index` は現在を返すだけだった。

## 現在の結論

1. **記録の形式は既存の出力を使う。** `tei source-index` の封筒（`schemaVersion`・`mode`・`result`）か、その `result` オブジェクト（`artifacts`・`references`・`workspace`）を読む。新しい記録形式を作らない。`mode=subject` の応答は全体の索引ではないため拒否する。
2. **Workspace の同一性をファイルより先に比べる。** 記録が Workspace の同一性を持つ場合、現在の Workspace と一致しなければ `workspace-identity-moved` を一つ返し、ファイルごとの比較をしない。別 Workspace の snapshot と現在の Source を比べると、Workspace 間の違いがすべて片方の Source 変更として出る。記録が同一性を持たない場合はファイル比較を行い、「どの Workspace の記録かは確立していない」を `unchecked` に書く。
3. **path ごとの byte 指紋で比べる。** 現在にだけある path は `source-added`、記録にだけある path は `source-removed`、同じ path で指紋が違う場合は `source-content-moved`。References は比較しない（バイトの変化は指紋に出ており、References は同じバイトから導かれる）。`modelRevision` は記録側・現在側それぞれ `sourceindex.ModelRevision` から導いて要約に載せる。
4. **候補は記録の更新だけ。** ファイル差ごとに `refresh-recorded-source-index`（現在の Source を読み直して記録を更新する）を返す。Workspace の不一致はこの Workspace の Source に対する行為を導けないので `notDerived`。全差に一つの結末を与える。
5. **候補は実行ではない。** この読み取りは記録を書き換えず、Consumer の再評価も行わない。古い snapshot に基づく draft・位置・判定は、記録を更新しただけでは更新されない。

## CLI と JSON

`tei source-status -workspace <dir> -recorded <file>` は封筒付き JSON を返す。

- `result.status` — `current` か `stale`。
- `result.workspace` — 記録側・現在側の同一性（`present`・`name`・`manifestSha256`）、`checked`（記録が同一性を持つか）、`matched`。
- `result.recorded`／`result.current` — `artifacts` 件数と `modelRevision`。
- `result.drifts[]` — `workspace-identity-moved`・`source-added`・`source-removed`・`source-content-moved`。path と両側の指紋を載せる。
- `result.remediation` — 候補 `refresh-recorded-source-index` と、未導出の理由、`note`、`unchecked`。
- 終了コード: `0` は比較を作れたこと（`current` は記録と現在の Source が一致したことだけを言う）、`2` は引数エラー・読めない／索引でない記録・Workspace の読み込み失敗。

## 検証

| 確かめたこと | 場所 |
| --- | --- |
| 同じ Workspace の記録と現在が一致し、同一性・ModelRevision・件数が一致すること | `cmd/tei/cli_source_status_test.go` |
| Source の1バイト変更を path・両指紋つきの `source-content-moved` として返し、更新候補を一つ返すこと | 同上 |
| 追加・削除された Source を `source-added`／`source-removed` として返すこと | 同上 |
| 別 Workspace の記録をファイル比較せず `workspace-identity-moved` とし、候補を導かないこと | 同上 |
| 同一性を持たない記録をファイル比較し、所属未確立を `unchecked` に述べること | 同上 |
| `mode=subject`・配列・null・二文書・workspace外path・索引でない記録を拒否すること | 同上 |
| ヘルプ・引数拒否・catalog の署名 | 同上 |

**合成Workspace（Workspace名・settings表・追加の設定表）と、参照用の Workspaceから `tei source-index` の実出力を記録して使った。** 実Consumerがその snapshot を使ったかは観測していない。

## 結論を出していない範囲

- **Consumer がどの Source revision を実際に使ったかは観測していない。** 記録と現在の一致は、Consumer の読取り・生成・受理の証明ではない。
- **複数ファイルの読み取りは原子的ではない。** 読み取りの途中でファイルが変わると、現在側の指紋は一つの時点のものではない。
- **References・主体の位置は比較していない。** 位置の変化はバイト指紋の変化として現れるが、位置に依存する draft・判断の再評価はこの読み取りの範囲外である。
- 再索引・Consumerの再評価・Generatorの再生成・意味の受理は別の資格であり、この読み取りはそれらを実行しない。
