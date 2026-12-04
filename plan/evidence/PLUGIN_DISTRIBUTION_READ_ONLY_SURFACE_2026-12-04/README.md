# プラグイン配布の読取り専用面を、実バイト列で通す（2026-12-04）

- 対象: [docs/plugins.md](../../../docs/plugins.md) が案内する五つの入口と、[管理契約 §11](../../design/PLUGIN_MANAGEMENT_CONTRACT_2026-11.md) が定める分担
- 位置づけ: **実CLIの観測**。合成試験ではなく、材料化した実バイト列を製品CLIへ渡した結果である
- 観測した版: `860d3a2ffe`（`origin/main` `554b0cab2d` を土台に、下記2件の修正を加えた作業tree）

## 何を確かめたか

外部作者が作ったプラグインを利用者が受け取る流れを、**材料化 → 検証 → 導入可否 → 切替差分 → 適合性 → 依存閉包 → 探索**の順で実際に通した。パッケージは `evidencegen`（証跡専用の小さなプログラム）で `plugin.MaterializePluginPackage` を呼んで作り、製品CLIには手書きJSONを渡していない。

```text
$ go build -o tei-evidence.exe ./cmd/tei
$ ./evidencegen.exe evidence-run/packages/candidate-1.0.0.json tei.runtime.candidate 1.0.0
wrote evidence-run/packages/candidate-1.0.0.json (449 bytes)
```

## 観測した結果

| 入口 | 観測 | 生データ |
| --- | --- | --- |
| `plugin-package-verify` | `verified:true`、`bytesDigest:sha256:578032b3…`、`definitionFingerprint:1c4def43…`、`notEstablished[]` に8項目 | [`raw/01-verify.json`](raw/01-verify.json) |
| `plugin-package-adoption` | `adoption.adoptable:true`、`selection.selected:true`、`notChecked[]` に `provider-binding-coverage` と `workspace-declaration` | [`raw/02-adoption.json`](raw/02-adoption.json) |
| `plugin-package-switch` | `switchable:true`、`SWITCH_RESTART_REQUIRED`（blocking でない）、`SWITCH_REGENERATION_REQUIRED`（同） | [`raw/03-switch.json`](raw/03-switch.json) |
| `plugin-package-conformance` | `conformant:true`、4段すべて `passed`、`firstFailure` 空 | [`raw/04-conformance.json`](raw/04-conformance.json) |
| `plugin-dependency-closure` | `closure.complete:true`、`nodes:[]`（依存を宣言しないパッケージなので空） | [`raw/05-closure.json`](raw/05-closure.json) |
| `plugin-catalog-search`（条件あり） | `totalMatched:0`、`matches:[]` | [`raw/06-search-empty.json`](raw/06-search-empty.json) |
| `plugin-catalog-search`（条件なし） | `catalogSize:1`（seedのみ。candidateはまだWorkspaceに宣言されていない） | [`raw/07-search-all.json`](raw/07-search-all.json) |

**整合性の確認**: `plugin-package-verify` が返した `bytesDigest` と `definitionFingerprint` は、`plugin-package-adoption`・`plugin-package-switch` の内側の `verification` が返した値と一致している。同じバイト列が同じ指紋として読まれている。

## この実行で見つけて直した欠陥（2件）

証跡を取る目的の一つは、試験が通っていても実CLIの出力が契約と食い違う穴を見つけることである。次の2件は**この実行で初めて現れた**。

### 1. 一致0件の `matches` が `null` になっていた

`plugin-catalog-search` で条件に合うプラグインが無いとき、`matches` が `[]` ではなく `null` で返っていた。`matches[]` を読む呼び手は、空配列と「欄が無い」を区別できない。

**原因**: 一致を集める `var matched []CatalogSearchEntry` が0件のとき nil のまま `out.Matches = matched` へ入り、`encoding/json` が nil スライスを `null` にする。

**修正**: 0件のとき明示的に空スライスを入れる（[`internal/plugin/catalog_search.go`](../../../internal/plugin/catalog_search.go)）。回帰試験は `TestSearchCatalogEmptyMatchesMarshalAsAnArray` が `matches` の JSON が `[]` であることを、文字列ではなく再復号した値で固定する。

### 2. `query` の反響がGoの欄名で出ていた

同じコマンドの `query` が `{"ID":"","CapabilityKind":"observation-provider","CompatibleMajor":0,…}` のように**Goの欄名**と**設定していない零値**を並べて返していた。周りの欄はすべて camelCase なので、呼び手から見て同じ応答の中で名前の流儀が二つあった。

**原因**: `CatalogSearchInput` に JSON タグが無かった。

**修正**: 各欄に camelCase のタグと `omitempty` を付け、設定した条件だけが返るようにした。回帰試験は `TestSearchCatalogQueryEchoUsesTheContractKeys` が、設定した1件だけが返ること、キーが `capabilityKind` であること、Go の欄名が混ざらないことを固定する。

## 確かめていないこと

- **公開・署名・意味的な適合・Consumerの採用・実行権限・導入は、どの入口も判定していない。** 各入口の `notEstablished[]` がその天井を毎回列挙する。この証跡はその列挙が実CLIで出ていることまでを確かめたにすぎない。
- **製品CLIにはパッケージを材料化する入口が無い。** この証跡は `evidencegen` で `plugin.MaterializePluginPackage` を直接呼んでバイト列を作った。作者が自分のパッケージを作る経路（`self-build`）と、この材料化の入口は別である。
- 遠隔のRegistry・公開索引からの発見は行っていない。
- 実PostgreSQL・実Provider・実Studioは使っていない。この面は宣言とバイト列だけを読む。

## 再実行

[`run.sh`](run.sh) に同じ順序を置いた。パスはこの実行時のものである。
