# 規則の書換え前後に生成した画面を手元で検査する

[初回の規則追加](first-change.md)と[二回目の書換え](second-change.md)を、同じ作業領域と使い捨てのPostgreSQLで試す。掲載したコマンドからアプリを2回生成し、受注1001〜1003をChromeで開く。補足の参照フォームも別に検査する。対象は [postgres-suites](../.github/workflows/tei-postgres-unrun-suites-ci.yml) の `TestSecondChangeGuideRewritesTheRuleEndToEnd` である。

## 実行環境

LinuxまたはWSLで、Gitの作業コピーのルートからBashで実行する。Windows版のGoではこの試験はスキップされる。Linux側でGo（[go.mod](../go.mod)の版）、Git、Docker、psql、Python 3、Node.js、npm、OpenSSL、awk、setsid、kill、ChromeまたはChromiumを使えるようにする。PostgreSQLのイメージ、Goモジュール、Playwrightの取得が必要になる。

新しいコンテナだけを使う。試験は `tei_destination_order_e2e` 内の受注と明細の表を作り直す。既存DBの接続先に差し替えない。別の採用試験用のDBや接続設定は不要である。

## 実行

Chromeの実行ファイル名が `google-chrome` と異なる場合は、先に `TEI_VIEW_BROWSER_BINARY` にLinux側の実行ファイルの絶対パスを設定する。コンテナのポートはループバックに自動割当する。

```bash
(
  set -euo pipefail
  export TEI_VIEW_BROWSER_BINARY="${TEI_VIEW_BROWSER_BINARY:-google-chrome}"
  command -v "$TEI_VIEW_BROWSER_BINARY" >/dev/null
  work=$(mktemp -d)
  db=''
  cleanup() {
    if [[ -n "$db" ]]; then docker rm -f "$db" >/dev/null; fi
    rm -rf -- "$work"
  }
  trap cleanup EXIT
  export TEI_GUIDE_PLAYWRIGHT_ROOT="$work/browser"
  npm install --prefix "$TEI_GUIDE_PLAYWRIGHT_ROOT" --ignore-scripts \
    --no-audit --no-fund --no-save --no-package-lock playwright-core@1.56.1
  pw=$(openssl rand -hex 16)
  db=$(docker run --rm -d -p 127.0.0.1::5432 -e POSTGRES_PASSWORD="$pw" postgres:16)
  for i in {1..60}; do
    if docker exec "$db" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
    sleep 1
  done
  docker exec "$db" createdb -U postgres tei_destination_order_e2e
  port=$(docker port "$db" 5432/tcp | cut -d: -f2)
  export TEI_WEB_READ_PG_CONFIRM_ISOLATED=tei_destination_order_e2e
  export TEI_WEB_READ_PG_DSN="postgres://postgres:$pw@127.0.0.1:$port/tei_destination_order_e2e?sslmode=disable"
  export TEI_VIEW_PG_DSN="$TEI_WEB_READ_PG_DSN"
  name=TestSecondChangeGuideRewritesTheRuleEndToEnd
  go test -count=1 -v -timeout 10m -run "^$name$" ./tools/reference-first-web-target | tee "$work/result"
  for part in '' /generated-before /generated-after; do
    grep -Eq "^[[:space:]]*--- PASS: $name$part \\(" "$work/result" || {
      echo "合格記録がありません $name$part" >&2
      exit 1
    }
  done
)
```

## 読み方

親試験と `generated-before`、`generated-after` の3件すべてに `PASS` が必要である。終了コードだけを見ると、試験がスキップされても成功に見える。受注1001では単価0の判定だけが不成立から成立に変わり、数量0は不成立のままになる。受注1002は両規則が全行で成立し、1003は空表示になる。

試験は終了時にコンテナと一時ファイルを片付ける。記録には版、試験名、判定結果を残し、接続情報は含めない。初回利用者自身の完走は[別の受入](first-change.md#初回利用者による完走の受入)で確認する。
