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
- 実 OIDC の Authorization Code 交換、PKCE、state / nonce、コールバック検証、Discovery/JWKS 更新は
  実装しません。テストの「合成 IdP」は、署名済み ID token をフォームで参照 BFF の login に渡すだけです。
- `/_bff/login` は ID token の署名・claim だけを検証し、login 要求の Origin / Referer / CSRF を検査しません。
  これは別 origin の合成 IdP がフォームで参照 session を開始するための参照専用経路であり、
  本番のログイン入口として公開しません。本番採用の前に login CSRF・Origin 制約・一回だけの login state
  あるいは既存 OIDC の state/nonce へ接続する必要があります。
- BFF が proxy 前に返す plain 401/403 は、生成画面 JS の既存「非 JSON は unknown」規則で
  outcome-unknown になります。誤った「書き込み無し」確定は出ませんが、この境界を「送信していない」と
  表示するには結果表示側の分類契約を別に定める必要があります。取得前の token failure は `not-sent` です。
- session 表はメモリ、cookie は合成証明書の HTTPS テスト専用、認証・認可の本番拡張ではありません。
  #9138 の P0 受入条件、Host / 保存経路、#07 の結果分類は変更しません。

## 検証

対象の実 Postgres 試験は、隔離 DSN と Playwright の root、Chrome を環境変数で指定します。

```text
TEI_TEST_POSTGRES_DSN=... TEI_TEST_POSTGRES_CONFIRM_ISOLATED=tei_fixture
TEI_PLAYWRIGHT_ROOT=... TEI_VIEW_BROWSER_BINARY=...\chrome.exe

go test ./reference/web-composition/browser-bff -count=1
go test ./internal/targetgen -run '^TestTheGeneratedScreenSavesThroughTheReferenceBFFWithBrowserCSRF$' -count=1 -v
```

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
  `IdentityHeader`（Host の `session.headerName`）を渡します。Host が既定の cookie 名・path・purpose・
  header 名以外を使う場合は `CSRF` の対応値も一致させます。
- ブラウザから到達できる BFF の URL は HTTPS にします（Secure と `__Host-` cookie のため）。
  Host / 生成アプリは内部だけに置き、ブラウザは BFF の外部 origin へだけ接続します。
- BFF は login 画面も OIDC 開始も提供しません。参照では、別 origin の合成 IdP が
  `POST /_bff/login` のフォームに署名済み `id_token` と `return_to` を渡します。
  複数コンテキストは別 cookie jar とし、それぞれ同じ login 経路を使います（BFF のメモリ session は共存できます）。
- BFF が proxy HTML へ marker を入れるため、生成アプリはこの `screen.go` 変更を含む `targetgen` で
  通常生成し直す必要があります。Host と保存実装は再生成の対象ではありません。
