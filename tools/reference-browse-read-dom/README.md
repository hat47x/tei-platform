# 一覧ページを実ブラウザで観測する（CI用）

`tei view -environment -format html` が返す一覧（`browse`）ページを、実ブラウザで開いて**DOMで**観測する小さなAdapterです。Go側の試験（`cmd/tei/browse_read_dom_test.go`）が、使い捨てPostgreSQL・製品CLI・独立Expectedを所有し、このAdapterは「実際の画面に何が出ているか」だけを答えます。

**これは製品の実行経路ではありません。** 観測するのは、CLIが書き出したHTMLファイル（`file://`）か、生成したアプリが配信する頁（`http://`）です。どちらもブラウザに描かせてDOMを読むだけで、このアダプタはサーバを立てません。認証・認可・配信は扱いません。

## 何を答えるか

| 欄 | 意味 |
| --- | --- |
| `innerWidth` / `scrollWidth` | 端末幅と、文書が実際に取っている幅。ページ全体が横に伸びていないかを測る |
| `hasWrapper` / `overflowX` / `wrapperScrollWidth` | 答えの表が自分の枠の中で横スクロールしているか |
| `narrowRuleApplied` | 狭い幅のためのCSSが効いているか |
| `metaViewport` | device-width の宣言 |
| `coverageText` | 被覆の判定と理由が画面に出ているか |
| `notAskedText` | 尋ねなかった規則が画面に並んでいるか |
| `headers` / `rows` | 表の見出しと、行の業務キー・答え（DOMのテキスト） |
| `pageErrors` | ページが投げたスクリプトのエラー |

**値を推測しません。** 見つからない要素は `null` を返し、Go側の試験が落ちます。

## 使い方

```
node browse_read_dom.mjs <chrome-path> <file-or-http-url> <playwright-root> <width> <height>
```

`playwright-root` は `node_modules/playwright-core` を持つディレクトリです。CI では次のように固定版を入れます（ライフサイクルスクリプトは実行しない）。

```bash
npm install --prefix "$RUNNER_TEMP/browse-read-playwright" \
  --no-audit --no-fund --ignore-scripts --no-save --no-package-lock \
  playwright-core@1.56.1
```

`playwright-core` が無い、ブラウザが無い、ページを開けない場合は**エラーで終わります**。空の結果を返して合格に見せることはしません。

## 対照（負例）

同じ一覧ページから `div.scroll` を外すと、実測で `document.scrollWidth` が端末幅を超え、このAdapterの値を使ってGo側が落ちます。**計測が壊れたページを実際に検出できる**ことを確かめてあります。
