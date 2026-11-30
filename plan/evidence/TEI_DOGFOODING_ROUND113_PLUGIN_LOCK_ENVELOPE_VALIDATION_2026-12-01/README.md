# plugin-lock の失敗・別schema・別mode・trailing envelope を lock として受理する問題を直した（2026-12-01、第113ラウンド）

- 解消: [#6413](https://github.com/hat47x/tei-platform/issues/6413) を**同ラウンドで起票して実装解消**
- 前段: [第112ラウンド](../TEI_DOGFOODING_ROUND112_HANDOFF_ENVELOPE_INPUT_2026-12-01/README.md)
- 状態: **producer の成功 envelope は受理したまま、失敗・別版・誤mode・複数文書を拒否するようになった。**

## 1. 目的

未使用の面 `plugin-lock` / `plugin-inventory` / `plugin-runtime-plan` を使い、**lock を生成して次のコマンドへ渡す経路**を検証した。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `47e9b8129`（`origin/main`） |
| 修正前CLI | `sha256:8ece88a0c403018e6b8e60468a85f5fd7d322ba5e9d443362bb9b19687ffe8c6` |
| 修正後CLI | `sha256:ddb6a4059202334e396116fe6c8f396fe452cf08d051b044b603430aea8d205b` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 再現

正しい `plugin-lock -environment development` の stdout を元に、次の3件を作って `plugin-inventory -plugin-lock` へ渡した。

| 入力 | 修正前の結果 |
| --- | --- |
| `ok:false` + `error` を付けた envelope | **ok:true**、`resolver.resolved:true` |
| `schemaVersion` を `tei.cli.other/v0`、`mode` を `wrong` に変更 | **ok:true**、`resolver.resolved:true` |
| 成功 envelope の後ろに `{}` を追加 | **ok:true**、`resolver.resolved:true` |

**原因は `decodePluginLockFile` が top-level に `result` があるだけで inner lock を展開し、`schemaVersion`・`ok`・`mode`・`error`・trailing document を検証していなかったこと。**

## 4. 修正

bare lock の後方互換を保ちながら、envelope を次で検証してから展開する:

- `schemaVersion == tei.cli.plugin-lock/v0`
- `ok == true`
- `mode` は空または `environment`（producer の2形）
- `error` が無い
- `result` が存在し、non-null
- ファイルはちょうど1つのJSON文書

**unknown top-level field は v0 の追加互換のため許可する。** inner lock の形式検証は既存の `plugin` 側に任せる。envelope のメタデータは authority にならない。

## 5. 実測（修正後）

| ケース | 結果 |
| --- | --- |
| 成功 envelope | **ok:true**、`lockFormatVersion:2` |
| bare lock / mode 無し envelope / additive field | 成功 |
| failed envelope | **INVALID_PLUGIN_LOCK** `must be successful` |
| wrong schema | **INVALID_PLUGIN_LOCK** `schemaVersion must be ...` |
| wrong mode / missing result / null result / error present | **INVALID_PLUGIN_LOCK** |
| trailing JSON | **INVALID_PLUGIN_LOCK** `after top-level value` |

## 6. 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 成功 envelope の検査を無効化 | **FAIL** failed / error present を受理 |
| M2 | top-level と envelope の decode を1値読み取りへ変更 | **FAIL** trailing document を受理 |

**M2 の最初の変異は top-level だけを緩め、後段の `json.Unmarshal(raw, &envelope)` が trailing を拒否したため PASS した。** 壊れた変異ではなく**検査が二重に効いていた**ことを記録し、両段を緩めた動く変異で FAIL を確認した。

## 7. 委任

- **Step 3.7 Flash** に plugin JSON composition を調査させ、shared decoder と3 consumer の分類、既存の raw stdout 試験の範囲を確認した。
- **Step 5 Preview** にも `-diagnose` / `-plugin` の調査を依頼したが、子プロセスの shell 解析拒否により完了しなかった。**事実には使わず、判定は私の実CLI測定による。**

## 8. 回帰確認

| 対象 | 結果 |
| --- | --- |
| `go build ./...` / `go vet ./cmd/tei ./internal/plugin` | clean |
| `./internal/plugin` | ok |
| `./cmd/tei`（full） | ok（249.906秒） |
| CI gate（`--fast`） | 6ステージ PASS |

## 9. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- plugin runtime の実実行（lock の入力形状が対象）。

## 10. 位置付け

**「成功時の組合せ試験はあっても、失敗時の transport metadata を検証していない」問題を見た回**である。#6392 は consumer が producer の成功 envelope を読めない問題だったが、本件は consumer が**失敗 envelope まで成功として読む**問題だった。同じ形の往復でも、**成功と失敗の両方向を測る**必要がある。
