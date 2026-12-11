# 二回目の変更E2Eをローカルで再実行する（使い捨てPostgreSQL 17.x）

`TestSecondChangeGuideRewritesTheRuleEndToEnd` と、それが依存する
`TestTheShippedExampleAdoptsItsOwnTablesFromTheDatabase`（xtea採用）は、
使い捨ての実PostgreSQLが要る。CIのpostgres-suitesと同じ試験を手元で通す手順。

## 1. 使い捨てサーバーを用意する

```powershell
$bin = "C:\Users\yhata\AppData\Local\PostgreSQL\17\bin"
& "$bin\initdb.exe" -D D:\GIT\hat47x\.scratch\pg-secondcycle -U postgres --auth=trust -E UTF8
Start-Process -FilePath "$bin\postgres.exe" `
  -ArgumentList @('-D','D:\GIT\hat47x\.scratch\pg-secondcycle','-p','55434','-c','listen_addresses=127.0.0.1') `
  -RedirectStandardError D:\GIT\hat47x\.scratch\pg-err.log `
  -RedirectStandardOutput D:\GIT\hat47x\.scratch\pg-out.log -WindowStyle Hidden
```

**ポートは、別のセッションが使っていないものを選ぶ。** 55433はWSL2の
ポート転送（`--mode 1 --vm-id ...` のプロセス）が握っていることがあり、
その状態で接続すると `received invalid response to SSL negotiation` で
外のサーバーに届かない。

## 2. 試験用のDBを作る

```powershell
$pg = "$bin\psql.exe"
& $pg -h 127.0.0.1 -p 55434 -U postgres -d postgres -v ON_ERROR_STOP=1 `
  -c "CREATE DATABASE tei_destination_order_e2e" `
  -c "CREATE DATABASE tei_three_element_e2e"
```

## 3. 二回目の変更のE2E

```powershell
cd <worktree>
$env:TEI_ADOPTION_EXAMPLE_PG_DSN = 'postgres://postgres@127.0.0.1:55434/tei_three_element_e2e?sslmode=disable'
$env:TEI_ADOPTION_EXAMPLE_PG_CONFIRM_ISOLATED = 'tei_three_element_e2e'
go test -count=1 -timeout 300s ./cmd/tei `
  -run '^TestTheShippedExampleAdoptsItsOwnTablesFromTheDatabase$'
```

## 4. 二回目の変更のE2E（本体）

```powershell
$env:TEI_WEB_READ_PG_DSN = 'postgres://postgres@127.0.0.1:55434/tei_destination_order_e2e?sslmode=disable'
$env:TEI_WEB_READ_PG_CONFIRM_ISOLATED = 'tei_destination_order_e2e'
$env:TEI_VIEW_PG_DSN = $env:TEI_WEB_READ_PG_DSN
go test -count=1 -timeout 900s ./tools/reference-first-web-target `
  -run '^TestSecondChangeGuideRewritesTheRuleEndToEnd$'
```

`TEI_VIEW_PG_DSN` を忘れると、手順書 step 2 の `./tei view` が
`TEI_VIEW_PG_DSN must be set outside the Workspace` で止まる（試験はその応答を
失敗として示す）。Chromeの節は `TEI_VIEW_BROWSER_BINARY` が無ければSKIPする。

## 5. 片付け

```powershell
Get-Process postgres | Where-Object { try { (Get-CimInstance Win32_Process -Filter "ProcessId=$($_.Id)").CommandLine -match 'pg-secondcycle' } catch { $false } } | Stop-Process -Force
```

- **SKIP は合格ではない。** DSNが空のままだと該当試験はSKIPして終了コード0で
  終わるため、`--run` に名指した試験の `--- PASS` を必ず確認する。
- 使い捨てDBへのDDL・DROPは試験が自分で行う。手動でDBを消す必要はない。
