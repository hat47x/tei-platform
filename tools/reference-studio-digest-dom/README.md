# reference-studio-digest-dom

Studio renderer（`cmd/tei-studio/assets/main.js`）の save_collection digest レーンを
**実ブラウザ**で駆動し、結果段落が宣言された業務の答え（`conflict`）を表示することを
DOM で観測する参照ツール（#8364 D5 の Studio renderer 側。生成画面側は #8759）。

- `studio_digest_dom.mjs`: `cmd/tei-studio/assets` を HTTP で配信し、`/wails/runtime.js`
  をスタブ bridge（`Call.ByName`）で置き換える。実 Chrome で
  「入力項目 → 親キー入力 → digest 再取得 → 送信」を操作し、
  `[data-execute-result]` に `conflict` が出ることを観測して JSON を stdout へ出す。
- `studio_digest_dom_test.go`: `TEI_PLAYWRIGHT_ROOT`（`node_modules/playwright-core` を持つ
  ディレクトリ）と `TEI_TEST_BROWSER`（Chrome バイナリ）が揃うときだけ実行。未設定は SKIP。

## 境界
- スタブ bridge は Host ではなく、**権限を一切与えない**。観測するのは「renderer が
  契約の答えを描画するか」だけで、実行権限・意味受理・本番配備ではない。
- 実 PostgreSQL は使わない（digest の衝突は Host の答えをスタブで与えて描画を観測する）。
  実 DB を跨ぐ stale digest の競合・行不変は生成画面側（#8759, `tei-effect-fence-postgres-ci`）が観測する。
- ブラウザ / playwright が無い環境で SKIP を成功と扱わない。

## ローカル実行
```
TEI_PLAYWRIGHT_ROOT=<playwright-core を持つ dir> \
TEI_TEST_BROWSER=<chrome path> \
go test ./tools/reference-studio-digest-dom -run TestStudioRendererShowsTheDeclaredConflictInARealBrowser -v
```
