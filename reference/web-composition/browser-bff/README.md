# browser-bff：通常ブラウザからの認証・CSRF 受渡し参照

このディレクトリは #1043 の独立参照実証です。製品の起動経路・認証・保存へは結線しません。
`go-host` の既存 `NewHost`、`TokenSessionVerifier`、`NewCSRFIssuer` / `NewCSRFVerifier` を再利用し、
生成画面が **通常のブラウザから** 同じ origin の BFF を経由して明示 operation を送れる最小構成を示します。

## 境界

```text
browser -- HTTPS, one origin --> BFF -- HTTP, internal --> generated UI -- existing --> Host
```

- BFF はサーバ側 session に合成 IdP の ID token と、その session に発行した CSRF token /署名 cookie を保持します。
- BFF は Host 設定の内部 session assertion ヘッダだけをサーバ側 session の ID token で置き換えます。
  ブラウザから来た同名ヘッダは削除します。Host と生成 UI はブラウザから直接到達できない前提です。
- BFF の session cookie と login transaction cookie は生成 UI へ転送しません。ブラウザの CSRF cookie など、
  BFF 自身の認証 cookie 以外は従来どおり生成 UI へ通します。
- BFF は **`X-CSRF-Token` を追加・補完しません**。ブラウザが送った cookie とヘッダをそのまま生成 UI へ通し、
  生成 UI の既存 operation handler が既存 Host へ通します。
- BFF は upstream へ `RoundTrip` を一度だけ実行します。redirect を追わず、失敗した POST を再送しません。
  空ボディの POST も Transport に再送可能と扱われないよう、不透明な空ボディで送ります。
  BFF が返す応答（認証後の proxied HTML / JSON / 結果応答、拒否、redirect）には `Cache-Control: no-store` を付けます。
  これはブラウザ履歴や既に開いたタブの DOM を消す保証ではなく、再取得時に現在の session を使わせるための境界です。
- 生成 UI は BFF が HTML に置く非秘密の `tei-csrf-delivery` marker があるページだけで、
  読み込み時に同じ origin の認証済み token 配信口を GET します。token はメモリだけに保持し、
  操作 POST のヘッダへ入れます。取得できなければ pending を解除し、POST を送りません。
  marker 自体はあるのに内容が空、という設定不備も token 取得失敗として扱い、送信しません。
  marker のない既存生成画面・既存テストは従来どおりです（Host の CSRF 検査は常に必須のまま）。

## 発行・束縛・配信・失効の実際

- `NewCSRFIssuer.Issue(Principal)` の発行は BFF の session 作成ごとに一度です。トークン発行器は
  Principal の 4 欄だけを検査するため、**未認証の口やブラウザから直接呼びません**。
- BFF の session 記録が token と署名 cookie を保持します。複数タブは同じ token を受け取ります。
  login / 再認証 / 権限変更では新しい session と cookie / token を作ります。
- 配信口は `GET /_bff/csrf-token` です。BFF session が必要で、`Cache-Control: no-store`、
  CORS 許可なし、本文は `{ "header": ..., "token": ... }` です。token は HTML へ埋め込みません。
- logout は `POST /_bff/logout`。同じ CSRF 検証に成功したときだけ session を消し、cookie を失効させます。
  **認証されていない拒否応答は Set-Cookie で他 session の cookie を消しません**（強制 logout 防止）。
- BFF session は ID token の `exp` を越えません。期限切れや失効後は次の要求を BFF が拒否します。

### 意図的に保証しないこと

- `NewCSRFIssuer` の署名対象は Principal の 4 欄であり、BFF の login session ID ではありません。
  Host が暗号学的に確かめるのは「現在の要求の Principal に結び付いた token か」までです。
  BFF の cookie 更新で古いタブの token は新しい session で一致しなくなりますが、古い署名 cookie と token を
  新 session の ID token とともに直接提示すれば Host は受理します（同じ Principal の場合）。
  session-instance 束縛や Host 側の server-side 失効は、別の契約拡張です。実 PG 回帰では、BFF logout 後の
  旧 cookie/token を BFF を経由せず直接 Host に渡すと受理されることを既知の境界として明示しています。
- 実 OIDC の Authorization Code 交換、PKCE、nonce、コールバック検証、Discovery/JWKS 更新は
  実装しません。テストの「合成 IdP」は、署名済み ID token をフォームで参照 BFF の login に渡します。
- 参照の login は `GET /_bff/login/start` で一回限りの `state` と HttpOnly の login cookie を発行し、
  `AuthorizeURL` の synthetic IdP へリダイレクトします。`POST /_bff/login` はその IdP の設定済み origin と
  同じ Origin / Referer、state cookie と一致する state、期限内の未使用 transaction を要求します。
  不正な Origin / Referer / state は既存の BFF session を消しません。成功時は新しい session を作り、
  同じブラウザの旧 session をサーバ側で無効にします。これは**合成 IdP の参照用 login 境界**であり、
  本番のログイン入口として公開しません。この合成IdP用 state はOIDCのコードフローのstate/nonceではなく、
  実際のOIDCでは Authorization Code + PKCE、state/nonce の一回限りの照合、callback の検証を別に接続する
  必要があります。
- BFF が proxy 前に返す plain 401/403 は、生成画面 JS の既存「非 JSON は unknown」規則で
  outcome-unknown になります。誤った「書き込み無し」確定は出ませんが、この境界を「送信していない」と
  表示するには結果表示側の分類契約を別に定める必要があります。取得前の token failure は `not-sent` です。
- session 表はメモリ、cookie は合成証明書の HTTPS テスト専用、認証・認可の本番拡張ではありません。
  #9138 の P0 受入条件、Host / 保存経路、#07 の結果分類は変更しません。

## 検証

起動コマンドはなく、入口は下の試験だけです。Go（`go.mod` の版）、Node.js 18以上とnpm、Docker、
Chrome/Chromiumが要ります。HTTPSの証明書は試験が作ります。試験は接続先の `orders` / `order_lines` を
削除して作り直すので、**使い捨てDB以外を指さないでください**。`-v` なしの `ok` は、
ブラウザを実行していなくても出ます。証拠として `browser checks passed` の行を確かめてください。

```bash
(
  set -euo pipefail
  pw=$(mktemp -d); db=''
  trap '[ -z "$db" ] || docker rm -fv "$db" >/dev/null; rm -rf -- "$pw"' EXIT
  export TMPDIR="$pw"
  npm install --prefix "$pw" --ignore-scripts --no-audit --no-fund --no-save --no-package-lock playwright-core@1.56.1
  db=$(docker run -d -e POSTGRES_PASSWORD=local_only -e POSTGRES_DB=tei_fixture -p 127.0.0.1::5432 postgres:16)
  for i in $(seq 60); do docker exec "$db" pg_isready -q -h 127.0.0.1 -U postgres && break; sleep 1; done
  port=$(docker port "$db" 5432/tcp | sed 's/.*://')
  export TEI_TEST_POSTGRES_DSN="postgres://postgres:local_only@127.0.0.1:$port/tei_fixture?sslmode=disable"
  export TEI_TEST_POSTGRES_CONFIRM_ISOLATED=tei_fixture TEI_PLAYWRIGHT_ROOT="$pw"
  export TEI_VIEW_BROWSER_BINARY="${TEI_VIEW_BROWSER_BINARY:-google-chrome}"
  go test ./internal/targetgen -run '^TestTheGeneratedScreenSavesThroughTheReferenceBFFWithBrowserCSRF$' -count=1 -v | tee "$pw/test.log"
  grep -q 'browser checks passed' "$pw/test.log"
)
```

Windows PowerShell 5.1 では、既に使い捨ての `tei_fixture` を指す
`TEI_TEST_POSTGRES_DSN` を設定してから、Dockerを使わず次を実行します
（**このDBの `orders` と `order_lines` は削除されます**）。

```powershell
& {
  $ErrorActionPreference = 'Continue'   # PS 5.1: native stderr (npm, go) must not abort the block
  if (-not $env:TEI_TEST_POSTGRES_DSN) { throw 'Set TEI_TEST_POSTGRES_DSN to a DISPOSABLE database named tei_fixture (orders/order_lines are dropped).' }
  $saved = @{}
  foreach ($n in 'TEI_TEST_POSTGRES_CONFIRM_ISOLATED', 'TEI_PLAYWRIGHT_ROOT') { $saved[$n] = [Environment]::GetEnvironmentVariable($n) }
  $enc = [Console]::OutputEncoding
  $pw = Join-Path ([IO.Path]::GetTempPath()) ('tei-pw-' + [guid]::NewGuid())
  try {
    New-Item -ItemType Directory $pw -ErrorAction Stop | Out-Null
    npm.cmd install --prefix $pw --ignore-scripts --no-audit --no-fund --no-save --no-package-lock playwright-core@1.56.1
    if ($LASTEXITCODE -ne 0) { throw 'npm install failed' }
    $env:TEI_TEST_POSTGRES_CONFIRM_ISOLATED = 'tei_fixture'
    $env:TEI_PLAYWRIGHT_ROOT = $pw
    [Console]::OutputEncoding = New-Object Text.UTF8Encoding $false
    go test ./internal/targetgen -run '^TestTheGeneratedScreenSavesThroughTheReferenceBFFWithBrowserCSRF$' -count=1 -v | Tee-Object -Variable log | Out-Host
    if ($LASTEXITCODE -ne 0) { throw 'go test failed' }
    if (@($log -match 'browser checks passed').Count -eq 0) { throw 'The browser checks did not run (no "browser checks passed" line).' }
  }
  finally {
    [Console]::OutputEncoding = $enc
    foreach ($n in $saved.Keys) { [Environment]::SetEnvironmentVariable($n, $saved[$n]) }
    Remove-Item -Recurse -Force $pw -ErrorAction SilentlyContinue
  }
}
```

Windowsの手順はPowerShell 5.1で実測済みです（PowerShell 7と、Windowsのコンソールでの
Ctrl-Cおよびブロック途中停止は未確認）。LinuxのブロックはSIGINT/SIGTERMで一時ファイルが残り、
`TMPDIR="$pw"` を付けると消えます。`go test` だけを中断すると `orders` / `order_lines` は残り、
次の実行が作り直します。Windowsで `targetgen.test.exe` だけを止めると**生成アプリが動き続けて
ポートを使い続ける**ため、中断後は生成アプリが残っていないかと表を確認してください。

BFF単体の境界試験は CI の `reference-dsl-surface` でも走ります。手元では
`go test ./reference/web-composition/browser-bff -count=1` です。login の Origin / Referer / state、
state の再送・期限、既存 session の維持、BFF cookie を生成 UI へ転送しないこと、並行 logout / token GET、
重複 cookie を含みます。
`TEI_BFF_EXPECT_REREAD_REFRESH=1` は #9339 の成功再読 DOM 更新を取り込んだ**限定結合枝専用**の
追加検査です。この枝には #9339 が入っていないため、設定すると再読更新を待って失敗します。
通常の試験では設定しません。

`internal/targetgen/screen_operation_bff_real_db_test.go` は、実 Host・実生成アプリ・実 PostgreSQL・実 Chrome で、
HTTP の欠落/重複/別 Principal、アカウント切替、logout、期限、別 origin、token 取得失敗、複数タブ、
同一 Principal 再ログイン後の旧タブ、no-store と history 再取得、別接続 DB、Host 単独の既知境界を確認します。
`internal/targetgen/testdata/screen_operation_bff_browser.mjs` は
`extraHTTPHeaders` と `addCookies` を使いません。route の使用は token 配信口を 503 にする負例だけです。
token は HTML や URL に埋め込まず、応答本文の token 配信 JSON だけで返します。

## 他の Workspace / Host 設定へ適用する条件

- BFF のコードに order_entry / sales / 特定 header などの例固有値はありません。配備設定として、
  `Upstream`（生成アプリ origin）、`VerifyToken`（Host と同じ provider/issuer/client/key）、
  `PrincipalID`（Host と同じ写像）、`CSRF.Key`（Host の `csrfKey` を base64url 復号した同じバイト列）、
  `IdentityHeader`（Host の `session.headerName`）、`AuthorizeURL`（合成 IdP の authorize endpoint）を渡します。
  Host が既定の cookie 名・path・purpose・header 名以外を使う場合は `CSRF` の対応値も一致させます。
- ブラウザから到達できる BFF の URL は HTTPS にします（Secure と `__Host-` cookie のため）。
  Host / 生成アプリは内部だけに置き、ブラウザは BFF の外部 origin へだけ接続します。
- BFF は login 画面も OIDC 開始も提供しません。参照では、`/_bff/login/start` が設定した
  `AuthorizeURL` の合成 IdP へ state 付きでリダイレクトし、IdP が署名済み `id_token` と `state` を
  `POST /_bff/login` へ返します。複数コンテキストは別 cookie jar とし、それぞれ同じ login 経路を使います
  （BFF のメモリ session は共存できます）。
- BFF が proxy HTML へ marker を入れるため、生成アプリはこの `screen.go` 変更を含む `targetgen` で
  通常生成し直す必要があります。Host と保存実装は再生成の対象ではありません。
