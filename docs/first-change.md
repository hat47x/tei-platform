# はじめての一変更

受注明細を実際のPostgreSQLから読み、設計文書へ新しい規則を追加し、CLIとWebで答えが増えることを確かめる手順である。[いま進めること](../plan/NOW.md)の五段階を試す最初の例であり、既存規則の書換えは扱わない。

手順5では、手順3で編集した作業領域から読取り専用のアプリを生成する。補足の参照フォームは認証や明細番号の一意性も確かめたいときに使う。[自動試験](postgres-local-second-change.md)では、規則の追加後と書換え後にそれぞれ生成した画面を実PostgreSQLとChromeで確認した。初回利用者による手順0〜5の独力完走は未検収である。

**この手順は読取り専用で、保存操作は含まない。** 生成アプリで一行を保存し、実DBの結果を独立に確かめる経路は、[ドキュメント案内](README.md)の「生成アプリで一行を保存し、独立検収まで追う」から[受入 #9138](https://github.com/hat47x/tei-platform/issues/9138)へ進む。採用契約・正式入口・検収状態は #9138 の最新の記録で確かめ、未採用の候補を採用済みと読まない。

この手順は、運用手順書としても読める形に写してある（[first-change.ops.md](../testdata/operations-manual/destination-order-change/first-change.ops.md)）。設計と突き合わせるには `tei operations-manual -root testdata/operations-manual/destination-order-change -workspace <作業領域の所在>` を使い、生成AIには応答の `result.context` だけを渡す（[読み方](operations-manual.md)）。写しは読取り専用の知識資産であり、**この手順と実行可能な試験が安全な正本**である。写しは操作やQueryを名指さないため、生成シナリオは0件になる。それは欠陥ではない。

## 用意するもの

Go（`go.mod`の`go`行以上の版。`GOTOOLCHAIN=local`では足りないと失敗し、既定の`auto`でも自動取得にネットワークが要る。詳しくは[getting-started.md](getting-started.md)）、PostgreSQL（`psql`を含む）、Git、およびGitの履歴を参照できるこのリポジトリの作業コピー。**POSIXシェルの節はここから先であり、`awk`・`mktemp`はPOSIXでの前提である。** PowerShell 5.1だけで通す場合は、これらの外部コマンドは要らず、代わりに PowerShell のコマンドレットと.NET API を使う（手順ごとの置き換えの要点は下の各節に書く）。手順5では`tei target -build`が`go`を呼ぶため、手順5を実行するシェルでも`go`がPATHに無いと`TARGET_BUILD_FAILED`で止まる。手順5では生成物をビルドするためのGoモジュールのキャッシュまたは取得環境も使う。補足の参照フォームは`git rev-parse HEAD`を使うため、ZIPを展開しただけのファイル一式では実行できない。**`go`・`psql`・`git`・`awk`・`mktemp`は、手順0〜5を実行するシェルから呼び出せることを先に確かめる。**`python3`は手順5の照合だけで使う。手順5を掲載どおりに実行するには、同じPOSIXシェルから `python3 -c 'print(1)'` が成功することも確認する。WindowsのMicrosoft Storeのスタブなど、Pythonを実行できない場合は、実際に利用できるPython 3をその環境に用意してから進む。後述のPowerShellによる照合例は、別途保持した生成物を確認するための参考であり、POSIXブロックの一部をそのまま置き換える手順ではない。WSLを使う場合、Windows側にインストールしたGoやpsqlはWSL内からは見えないため、WSL内にもGoを入れるか、WSLではなくWindowsのシェルで実行する。以下のコマンドは`awk`を使うPOSIXシェル向けである。Windowsでは、掲載した手順をそのまま実行するにはWSLなどのPOSIXシェルを使う。PowerShellからの個々のCLI呼出しはWindowsの実PostgreSQL 17で確認した記録があるが、手順1・3のシェルブロックや環境変数の指定はPowerShell構文へ置き換える必要がある。以下はSQL出力の文字コードに関する補足であり、PowerShell用の完全な手順ではない。

**WindowsでWSLを使わない場合も、手順0〜5はPowerShell 5.1だけで通せる。** 各POSIXブロックをPowerShell構文へ置き換えてよい（WSLは必須ではない）。手順1の写しの作り方と、写しが `tei.workspace.yaml` を直下に持つことの確認は手順1に、生成の途中で `mkdir …\Temp\tei-observe-target-…: Access is denied` のようなTEMPへの書き込み拒否が出た場合の対処はこの節で示す。**200行を超える手順を初めて通す場合は、まず手順1の写しが正しい形で作れているかを確かめる。** ここを誤ると手順2以降がすべて `WORKSPACE_LOAD_FAILED` で止まり、DBや規則の問題に見える。

**TEMPが書き込み不可の環境では、生成・ビルドが `Access is denied` で止まる。** **通常のファイル作成がTEMPで通っても、生成器がTEMPへ作る一時ディレクトリの作成は拒否される場合がある**（同じTEMPでも操作によって成否が分かれる）。拒否されたパスの種類（`…\Temp\…` か `.tei-target-build-…` か）で直す場所を判断する。 その場合は次のように、一時ディレクトリを自分が書ける場所へ移してから手順5を再実行する。生成物そのものの問題ではない。**手順0の `GetTempFileName` を使う例も、この設定を先に行うと一時ファイルを書ける。** 手順0の例は、書込みを許可された場所を `TMP` / `TEMP` に指定した状態で実行する。

```powershell
# 自分が書ける場所ならどこでもよい（後の手順で決める作業領域とは独立）
$env:TEMP = Join-Path (Get-Location) 'tei-tmp'
$env:TMP = $env:TEMP
New-Item -ItemType Directory -Force -Path $env:TEMP | Out-Null
```

**手順0で書き込む前に接続先を確かめる（POSIX・PowerShell共通）。** 接続文字列を設定したら、POSIXでは `psql -X -d "${TEI_VIEW_PG_DSN:?検証用DBの接続先を設定してください}" -c 'SELECT current_database(), inet_server_addr(), inet_server_port(), system_identifier FROM pg_control_system();'` を実行する。PowerShellでは `$env:TEI_VIEW_PG_DSN` が未設定・空・空白だけでないことを確認してから、`psql -X -d $env:TEI_VIEW_PG_DSN -c 'SELECT current_database(), inet_server_addr(), inet_server_port(), system_identifier FROM pg_control_system();'` を実行する。返ったDB名を、**自分が今回作った使い捨てDBの名前**と照合する。別のサーバーにも同名のDBがあり得るため、接続先のホストとポートも確認する（Unixソケット接続ではアドレスとポートは表示されない）。コンテナやポート転送を経由すると、表示されるのはサーバー側から見たアドレスとポートであり、接続文字列の値とは一致しない。その場合は、コンテナや転送の設定で対応を確かめる。`system_identifier` はデータベースクラスターを初期化したときに決まる値で、DB名・アドレス・ポートがすべて同じ別のサーバーも見分けられる（物理コピーで作ったサーバーは元と同じ値になる）。接続に失敗した場合や、接続先が違う・特定できない場合は、手順0を実行せず、接続文字列を直してこの照会をやり直す。この照会は表を作成しない。セットアップ自体による接続先の自動照合ではないため、接続文字列を変更したら再確認する。

**Windows PowerShell 5.1の`>`は既定でUTF-16LEで書く。** PowerShellの版によってリダイレクトの挙動は異なる。 そのため手順0の

```powershell
./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql > schema.sql
```

は、`psql`が読む時点で

```text
psql:schema.sql:1: ERROR:  invalid byte sequence for encoding "UTF8": 0xff
```

で止まる。**BOMが付いたUTF-16のファイルをPostgreSQLが拒否する**ためで、CLIやSQLの内容の問題ではない。同じ理由で、**手順2・4の読み取り結果や手順5の照合結果を `>` でファイルへ残すとUTF-16LEになり、厳密なUTF-8のJSONとして読み直せない**。記録を残すときは `[System.IO.File]::WriteAllText($path, $json, [System.Text.UTF8Encoding]::new($false))` のようにBOM無しUTF-8で書く（PowerShellの版によっては `Out-File -Encoding utf8` でもよいが、BOMの有無を確認する）。**日本語を含む `.ps1` はUTF-8 BOM付きで保存する。** PowerShell 5.1はBOM無しのUTF-8スクリプトをANSIとして読むため、`@'…'@` の中の日本語や `throw` のメッセージが化け、構文や照合が食い違う。**記録を `Add-Content` や `>>` で追記する場合も、既定のエンコーディングは環境依存で、UTF-8の記録にANSIの行が混ざると読めなくなる。`Add-Content -Encoding utf8` のように文字コードを指定するか、全体をUTF-8で書き直す。** PowerShellで手順0のSQL出力をUTF-8にする場合の例:

```powershell
& {
    $ErrorActionPreference = 'Stop'
    if ([string]::IsNullOrWhiteSpace($env:TEI_VIEW_PG_DSN)) { throw '検証用DBの接続先を指定してください。' }
    $schema = [System.IO.Path]::GetTempFileName()
    try {
        $sql = ./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql
        if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($sql -join '')) { throw 'DDLを生成できませんでした。' }
        [System.IO.File]::WriteAllText($schema, ($sql -join "`n") + "`n", (New-Object System.Text.UTF8Encoding($false)))
        psql -X -d $env:TEI_VIEW_PG_DSN -v ON_ERROR_STOP=1 -1 -f $schema -f testdata/destination-order-change/seed-orders.sql -f testdata/destination-order-change/seed.sql
        if ($LASTEXITCODE -ne 0) { throw '表の作成または初期データの投入に失敗しました。' }
    } finally {
        Remove-Item -LiteralPath $schema
    }
}
```

この例は**手順0全体のPowerShellによる置き換え**である。DDLの生成、UTF-8での一時ファイル書き出し、`psql` の単一トランザクション実行、失敗時の後始末までを含み、文字コードの変換だけの例ではない。実際に実行するときは他の試行と重ならない一時ファイルを使い、各外部コマンドの終了コード（`$LASTEXITCODE`）を確認して失敗時は次の操作へ進まない。環境変数は `$env:NAME` で扱い、POSIXシェルの構文をそのまま貼り付けない。以降の手順書はPOSIXシェル用である。リポジトリのルートディレクトリで、手順0〜5を同じシェルから順に実行する。試してよい空のデータベースを一つ作り、接続先を環境変数へ入れる。接続先は作業領域へ書かない。**作業用の `tei` はリポジトリ直下に置くと未追跡ファイルとして現れる。** 終了後に削除するか、作業用ディレクトリへ `-o` で出力する。追跡されているファイルは変更しない。**以降の `./tei` は、この作業用の `tei` のパスに読み替えてよい**（名前は固定ではない）。

```bash
go build -o tei ./cmd/tei
export TEI_VIEW_PG_DSN='postgres://<利用者>@localhost:5432/<空のデータベース>?sslmode=disable'
```

PowerShellでは、出力名に `.exe` を付ける。付けないと `./tei` を実行できず、手順0の例は `DDLを生成できませんでした。` で止まる。`tei.exe` を作れば、以降の `./tei` はそのまま使える。

```powershell
go build -o tei.exe ./cmd/tei
$env:TEI_VIEW_PG_DSN = 'postgres://<利用者>@localhost:5432/<空のデータベース>?sslmode=disable'
```

## 0. 表を作り、明細を入れる

`TEI_VIEW_PG_DSN` が空だと `psql` が `PGDATABASE` などの既定の接続先を使うことがあるため、表を作ってよい空の検証用DBの名前まで指定する。`psql` の起動設定で接続先やエラー時の動作が変わらないよう、`-X` で起動ファイルを読み込まず、`-d` で接続先を渡す。

表を作るSQLは、保存の定義から出す。第一Webの受注一覧は親の`orders`表を読むので、受注3件と明細5行をともに投入する。DDLを生成してから、表の作成と初期データの投入を一つのトランザクションで実行する。生成・実行のどちらかが失敗した場合はDBへの変更を確定しない。下のシェルブロックがエラーで終わったら、手順1へ進まず、原因を確認する。通信切断などで確定したか分からない場合は、指定した検証用DBの表とデータを確認し、同じ手順を無条件に再実行しない。このブロックが作ったSQLの一時ファイルは終了時に削除される。SQLを確認用に残したい場合は、`desired-schema` を別に実行して、作業用ディレクトリに保存する。DBへの投入をやり直す必要はない。

```bash
(
set -eu
case "${TEI_VIEW_PG_DSN-}" in
  *[![:space:]]*) ;;
  *) printf '%s\n' 'TEI_VIEW_PG_DSN に検証用DBの接続先を指定してください。' >&2; exit 1 ;;
esac
schema_sql="$(mktemp)"
trap 'rm -f "$schema_sql"' 0
./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql > "$schema_sql"
psql -X -d "$TEI_VIEW_PG_DSN" -v ON_ERROR_STOP=1 -1 \
  -f "$schema_sql" \
  -f testdata/destination-order-change/seed-orders.sql \
  -f testdata/destination-order-change/seed.sql
)
```

`-format sql`を省くと、同じ定義を列・型・主キーを持つJSONとして返す。どちらも同じ定義から出しているので、列・型・主キーの食い違いは起きない。

**同じ検証用DBに対してこのブロックをもう一度実行すると、表が既にあるため止まる。** 出力は `psql:… ERROR:  リレーション"order_lines"はすでに存在します` で、`psql` の終了コードは 3 である。`-1` で一つのトランザクションにしているので、**その再実行はDBを部分的に変えずに巻き戻る**。続けるには、次のどちらかを選ぶ。

- 新しい使い捨てDBを作り、`TEI_VIEW_PG_DSN` をそのDBへ変えて、手順0からやり直す（手順書は表を自動で消さない）。
- 同じDBを使い続けたい場合は、自分で表を削除してから再実行する。削除は手順書のコマンドではなく、利用者の操作である（`drop table …` の対象と順序は自分のDBで確認する）。

いずれの場合も、手順1〜5は手順0が成功したDBに対してだけ続ける。

**`-database` や `-provider` を間違えると、選べる値の一覧が返る。** `-database` では `unknown database …; declared databases: …` と、作業領域が宣言しているデータベースが返る。`-provider` では `unsupported concrete database provider …; supported providers: …` と、この `tei` が扱える実装が返る（`generic` は種類であって実装ではないため一覧に入らない）。参照用の作業領域が宣言しているデータベースは `master_data` と `sales_core` で、この手順が使うのは `sales_core`、`-provider` は `postgres` である。どちらも手順の値は参照用の作業領域のものである。

**桁数は定義側に書く。** 保存の定義に`storage decimal(12,3)`と書けば、SQLは`numeric(12,3)`になる。書かなければ`numeric`になり、桁数は付かない。手で書いていた頃のSQLは桁数を持っていたので、同じ表にするには定義へ桁数を足す。

書いた桁数が実際にその列として作られ、その列から読んだ行で規則の答えが変わらないことは、CIでも確かめている。`TestDeclaredDecimalPrecisionSurvivesToTheDatabaseAndBack`が写しの定義へ桁数を足し、作られた列の桁数を`information_schema`から読み、`seed.sql`の行を同じ`tei view`で読んで独立した期待と照合する（`quantity`の0は`0.000`で入るが、答えは`not-satisfied`のまま）。

受注1001に3行、1002に2行が入る。1003には明細がない。

## 1. 作業領域の写しを作る

参照用の作業領域は変えない。写しで試す。

```bash
if TEI_FIRST_WORKSPACE="$(mktemp -d)" &&
   [ -n "$TEI_FIRST_WORKSPACE" ] &&
   cp -R reference/workspace/. "$TEI_FIRST_WORKSPACE/"; then
  export TEI_FIRST_WORKSPACE
else
  unset TEI_FIRST_WORKSPACE
  printf '作業領域の作成に失敗しました。手順2へ進まず、原因を確認してください。\n' >&2
  false
fi
```

作業領域のコピー先は毎回新しく作る。以前の試行で編集したファイルを誤って引き継がないためである。**写しの置き場所は、TEMPの下でも、自分で決めた作業場所でもよい。** TEMPを移した場合は移した先に置く。作業領域の作成またはコピーに失敗したら、以前の作業領域の指定も解除する。手順2へ進まず、原因を確認してから新しい作業領域を作り直す。以降の手順は同じシェルで実行し、`TEI_FIRST_WORKSPACE`を変更しない。

**WindowsのPowerShell 5.1には `mktemp -d` と `cp -R …/.` が無い。** 次のように写す。`Copy-Item` は「コピー元のディレクトリ」を渡すと*そのディレクトリごと*入れ子にするため、`reference\workspace` を**中身**として写すには、`Copy-Item -Recurse` の後に中身を移すか、`robocopy`（終了コードは0〜7が成功。終了コード1は「コピーした」であり失敗ではない）を使う。

```powershell
$ErrorActionPreference = 'Stop'
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$work = Join-Path $env:TEMP "tei-first-workspace-$stamp"
if (Test-Path $work) { throw "コピー先が既にあります: $work" }
New-Item -ItemType Directory -Path $work | Out-Null
robocopy 'reference\workspace' $work /E /NFL /NDL /NJH /NJS /NC /NS /NP | Out-Null
if ($LASTEXITCODE -gt 7) { throw "作業領域のコピーに失敗しました: exit $LASTEXITCODE" }
if (-not (Test-Path (Join-Path $work 'tei.workspace.yaml'))) {
    throw "写しに tei.workspace.yaml がありません（コピー先の作り方を確認してください）: $work"
}
$env:TEI_FIRST_WORKSPACE = $work
$env:TEI_FIRST_WORKSPACE
```

**`tei.workspace.yaml` が写しの直下に無いと、手順2は `WORKSPACE_LOAD_FAILED`（`TEI workspace manifest not found`）で止まる。** その場合は、`-workspace` に渡したパスが写しの*親*になっている（入れ子になった）可能性を先に疑う。手順0の何かではなく、写しの作り方の問題である。

## 2. 明細を読み、規則の答えを見る

```bash
./tei view -workspace "$TEI_FIRST_WORKSPACE" -application order_entry \
  -pattern order_entry.order_lines -environment development \
  -input order_id=1001 -format json
```

受注1001の結果を確認したら、上のコマンドの `-input order_id=1001` だけを `-input order_id=1002`、次に `-input order_id=1003` に替えて実行する。受注ごとに、`result.rows` の `key`（明細の主キー）、`result.perRow`（行ごとの答え）、`result.coverage`（取得範囲）、`result.perRelation`（明細全体の答え）、`result.rowCount`（この読みが返した行数）を記録する。次の表はこの検証用データを全件読めた場合の期待である。**`result.rowCount` が期待と違うときは、作業領域や規則ではなく検証用DBを先に疑う。** 手順0を飛ばした、別のDBへ接続した、初期データを入れる前のDBを見ている、のいずれかである。`rows 0` は「その受注に明細がない」と「DBに明細がない」の両方で出るので、手順2の期待表（受注1001は3行）と突き合わせて区別する。**受注1003のように明細が無い場合は、`key` は記録せず、`rowCount=0` と `result.coverage`・`result.perRelation` を記録する。**`-format text` は同じ行数を `rows N` と表示し、0行のときは `note this read returned no row` でその旨を述べる。

**`result.perRow` の形は、行の`key`を鍵にしたオブジェクトである。** 行の配列の各要素に答えが付く形ではない。受注1001なら `{"1": {"sales.order_line.quantity_positive": "satisfied", …}, "2": {…}, "3": {…}}` のように、`rowCount` 件の鍵を持つ。`result.rows` の `key` と `result.perRow` の鍵は同じ明細主キーである。

**各段を独立したシェル（PowerShellの別プロセスなど）で実行する場合は、各段の先頭で `TEI_VIEW_PG_DSN` を設定し直す。** ここでの「段」は、`tei` を呼ぶコマンドごとではなく、この手順書の章（手順0、1、…）を指す。同じ章の中の複数コマンドは、その章の先頭で一度設定すればよい。 環境変数は前のプロセスから引き継がれない。読みや検査が `VIEW_EXECUTION_FAILED`（`TEI_VIEW_PG_DSN must be set outside the Workspace`）で止まったら、DBや作業領域ではなく、その段のシェルに接続先が無いことを先に疑う。

**`TEI_FIRST_WORKSPACE` も同じくプロセスをまたいで残らない。** 別のプロセスで続ける段では、手順1で作った**同じ作業領域の絶対パス**を `TEI_FIRST_WORKSPACE` に設定し直し、その直下に `tei.workspace.yaml` があることを確かめる。これは再試行の再開であり、初期化のやり直しではない。前の段の値が無いことを理由に、作業領域の新しい写しを黙って作らない（新しい写しには、それまでの規則追加が入っていない）。パスも分からない場合は、写しを作った場所（`TEMP` の下か、自分で決めた作業場所）を確認して同じ写しを見つける。見つからなければ、途中までの編集内容を捨てるかどうかを決めてから、手順1からやり直す。

**`-application`・`-pattern`・`-environment` のIDを間違えると、選べる値の一覧が返る。** `-pattern` では `application pattern …が見つかりません; application order_entry のpattern: …` と、そのApplicationが宣言しているpatternが返り、一覧から `order_entry.order_lines` を選び直す。`-application` では `application …が見つかりません; 宣言されているapplication: …`、`-environment` では `environment … is not declared; declared environments: …` と、workspaceが宣言している値が返る。どれも作業領域の宣言から取る値であり、手順書のこの値は参照用の作業領域のものである。

| 受注 | 明細の主キー | 数量が正か（`sales.order_line.quantity_positive`） | 明細番号が一意か（`sales.order.lines.line_number_unique`） |
| --- | --- | --- | --- |
| 1001 | 1・2・3 | 数量0の主キー2だけ `not-satisfied` | 明細番号2が重なるため `not-satisfied` |
| 1002 | 4・5 | 2行とも `satisfied` | `satisfied` |
| 1003 | なし | 行ごとの答えはない | 重複する明細がないため `satisfied` |

**この表は2つの規則だけを書いているが、`result.perRow` には参照用の作業領域が宣言している `sales.order_line.line_number_positive` の答えも並ぶ。** 手順2で記録するのは表の2つでよい。手順4の `expected-after.json` の `perLine` には3つとも入っているため、照合では増えたキーを答えの食い違いと読み違えないこと。

**0行と表示されても、明細がないとは限らない。** `result.coverage` が `complete` なら、受注1003の明細は空で、一意性の反例はない。`partial` なら、見えない行に重複があるかもしれない。重複が見つからなければ、0行でも一意性は `undecided` となる。`result.perRelationUndecided` の理由も記録する。逆に、受注1001のように重複を実際に読めた場合は、部分取得でも `not-satisfied` と判断できる。

`covers sales.order.lines` という宣言だけでは全件取得を証明できない。選択したQueryと保存定義の対応に加え、同じ読取トランザクション内で物理表のRLS・継承・種類を確認する。

## 3. 規則を一つ足す

単価が正の数であること、という規則を足す。確認するファイルは、**作業領域の中身の三つ**（言語の指定、規則の文書、Applicationの利用登録）である（作業領域の写しそのものは数えない）。参照用作業領域では言語の指定が既にあるため、変更するのは規則の文書とApplicationの利用登録の二つである。

```bash
# 登録先を先に検査し、問題がなければ規則と登録を追加し、必要な場合だけ言語も指定する
(
  set -eu
  application="$TEI_FIRST_WORKSPACE/applications/order-entry/application.tei"
  next="$application.next"
  settings="$TEI_FIRST_WORKSPACE/tei.workspace.yaml"
  rule="$TEI_FIRST_WORKSPACE/semantic/sales/unit-price.tei.md"
  # 作業領域の外を指す配置先があれば、Sourceに触る前に止める
  if [ -L "$TEI_FIRST_WORKSPACE" ]; then
    printf '作業領域の入口がシンボリックリンクです。新しい作業領域を使ってください。\n' >&2
    exit 1
  fi
  for dir in "$TEI_FIRST_WORKSPACE/applications" "$TEI_FIRST_WORKSPACE/applications/order-entry" \
             "$TEI_FIRST_WORKSPACE/semantic" "$TEI_FIRST_WORKSPACE/semantic/sales"; do
    if [ ! -d "$dir" ] || [ -L "$dir" ]; then
      printf 'Sourceの配置先を確認できません。新しい作業領域を使ってください。\n' >&2
      exit 1
    fi
  done
  if [ ! -f "$application" ] || [ ! -r "$application" ] || [ -L "$application" ]; then
    printf 'Applicationの元ファイルを確認できません。新しい作業領域を使ってください。\n' >&2
    exit 1
  fi
  # 一つでも既存の編集物があれば、三つのSourceに触る前に止める
  if [ ! -f "$settings" ] || [ ! -r "$settings" ] || [ -L "$settings" ]; then
    printf '言語設定の元ファイルを確認できません。新しい作業領域を使ってください。\n' >&2
    exit 1
  fi
  # The reference Workspace may already name the authoring language. That is
  # not this guide's edit. What the copy must not already hold is the rule the
  # guide adds, so the guard below refuses a Workspace this guide already edited,
  # and the language line is written only when the copy lacks it (see below).
  if [ -e "$rule" ] || [ -L "$rule" ]; then
    printf '追加する規則ファイルが既に存在します。上書きしません。\n' >&2
    exit 1
  fi
  if [ -e "$next" ] || [ -L "$next" ]; then
    printf 'Applicationの作業途中ファイルが残っています。上書き・削除しません。\n' >&2
    exit 1
  fi
  trap 'rm -f "$next"' 0
  awk '{
    print
    if ($0 == "    uses validation sales.order_line.quantity_positive") {
      found++
      print "    uses validation sales.order_line.unit_price_positive"
    }
    if ($0 == "    uses validation sales.order_line.unit_price_positive")
      already++
  } END {
    if (found != 1) {
      printf "規則の登録先が%d件です（1件必要）。Applicationは変更しません。\n", found > "/dev/stderr"
      exit 1
    }
    if (already != 0) {
      printf "追加する規則は既に%d件登録されています。Applicationは変更しません。\n", already > "/dev/stderr"
      exit 1
    }
  }' "$application" > "$next"
  # 登録先が一意と分かってから、言語・規則・Applicationを変更する
  # The Workspace reader trims indentation. A comment mentioning the key
  # is not a declaration, and a failed read is not evidence of absence.
  status=0
  grep -E '^[[:space:]]*languages:' "$settings" > /dev/null || status=$?
  case "$status" in
    0) ;;
    1)
      # Keep the new section separate even if the last line lacks a newline.
      last=$(tail -c 1 "$settings")
      if [ -n "$last" ]; then printf '\n' >> "$TEI_FIRST_WORKSPACE/tei.workspace.yaml"; fi
      printf 'languages:\n  - tei.authoring/v1\n' >> "$TEI_FIRST_WORKSPACE/tei.workspace.yaml"
      ;;
    *)
      printf '言語設定を検査できません。作業領域を確認してください。\n' >&2
      exit "$status"
      ;;
  esac
  cp testdata/destination-order-change/edit/unit-price.tei.md "$TEI_FIRST_WORKSPACE/semantic/sales/"
  mv "$next" "$application"
)
```

置いた設計文書は、規則一行と例の表でできている。

````markdown
```tei
namespace sales

rule sales.order_line.unit_price_positive:
  sales.order_line.unit_price is positive
```

<!-- tei: example of sales.order_line -->
| unitPrice | sales.order_line.unit_price_positive |
| --- | --- |
| 100 | satisfied |
| 0 | not-satisfied |
````

Applicationへの登録先が見つからない、複数ある、または追加する規則が既に登録されている場合は、元の`application.tei`を上書きせずにエラーで止まる。言語設定がすでにある場合はそのまま使う。規則ファイルが存在する、前回の`.next`が残っている場合に加え、作業領域の入口・配置先のディレクトリ・Applicationの元ファイルがシンボリックリンクなどで確認できない場合も、**どのSourceも上書き・削除せずに停止する**。登録先の検査に失敗したときは、三つのSourceを変更しない。今回作成した`.next`は失敗時に削除するが、書込み途中の別のエラーまで三ファイル一括で巻き戻すものではない。手順3のシェルブロックがエラーで終わったら手順4へ進まず、新しい作業領域を作り直して試す。

**このブロックをPowerShellへ置き換える場合、検査は次の3つである。** 言語宣言の検査は**行単位**で行う（`^[ \t]*languages:` を複数行として探す。ファイル全体を1行として照合しない）。 (1) 作業領域の入口と配置先はリンクではない既存のディレクトリで、`tei.workspace.yaml` と `applications/order-entry/application.tei` はリンクではない読取り可能な既存ファイルである。追加先の `semantic/sales/unit-price.tei.md` と `application.tei.next` は存在しない（リンクも不可）。コピー元はリポジトリ側の `testdata/destination-order-change/edit/unit-price.tei.md` であり、追加先と取り違えない。(2) Applicationに `uses validation sales.order_line.quantity_positive` が**ちょうど1件**ある。(3) 追加する `uses validation sales.order_line.unit_price_positive` が**0件**である。三つを満たした後に、`unit-price.tei.md` を `semantic/sales/` へ写し、Applicationへ1行を挿入する（`uses validation sales.order_line.quantity_positive` の行の直後）。**`Join-Path` は引数を2つ以上渡す。** **`[System.IO.File]::Copy` は絶対パスで渡す**（.NETはPowerShellの現在地を使わないため、`testdata/...` の相対パスで失敗する）。検査の言い回しや失敗時のメッセージは問わないが、**検査を通した後にだけ書き換える**という順序は保つ。**`.next` と `mv` による一時ファイルの作り方は、途中で失敗しても元を壊さないためのPOSIXの書き方であり、PowerShellで再現しなくてよい。** **言語宣言の確認も検査の一部である。** 既にあれば何も追記せず、無ければ追記する（参照用の作業領域は既にあるため、追記は起きない）。

この手順で行うのは、既存規則の書換えではなく**新しい規則の追加**である。確認するのは、言語の指定、規則を記した設計文書、Applicationの利用登録の3ファイル。言語の指定が既にあれば実際に変更するのは残りの2ファイルである。通常開発との作業量の比較では、確認したファイルと変更したファイルを区別する。既存規則と例だけを書き換える二回目以降の変更は、別の受入として評価する。

ここでは、あらかじめ用意された`unit-price.tei.md`をコピーする。この手順で確かめるのは、規則を追加し、CLIとWeb画面で結果を確認できるかどうかである。DSLを自力で読み解き、規則と例を一から書けるかは、[#2018](https://github.com/hat47x/tei-platform/issues/2018)で別に評価する。その比較で何をどう測るかは[受注の一変更を比較するための測定手順](first-change-measurement-protocol.md)に結果より先に固定してある。

追加する前に、**手順2で読んだ答えの規則が、どのファイルの何行目に書かれているかを確かめられる**。`./tei source-index -workspace "$TEI_FIRST_WORKSPACE" -subject-kind semantic-validation -subject-id sales.order_line.quantity_positive` は、`semantic/sales/validation.tei` を指し、その規則が書かれた行（`line`）と桁（`column`）を返す。返る行を開くと `validation sales.order_line.quantity_positive positive {` があり、答えの元になった文がある。規則のIDしか分からないときに、原文へ辿る手段はこれである。今回追加する`unit-price.tei.md`も、既存の規則と同じ`semantic/sales/`の下に置く。

置いた後も同じ手段で確かめられる。`sales.order_line.unit_price_positive` を `-subject-id` に渡すと、`semantic/sales/unit-price.tei.md` の8行目を指す。そこが `rule sales.order_line.unit_price_positive:` の行であり、**置いた場所と、`tei validate` が読む場所が同じである**ことを、覚えではなく返り値で確かめられる。**上に引用した抜粋は、ファイル先頭の見出しと空行を省いている。** ファイル全体では、規則の行は抜粋の1行目ではなく**8行目**にある（`source-index` の返り値と突き合わせて確かめる）。

## 4. 確かめて、読み直す

```bash
./tei validate -workspace "$TEI_FIRST_WORKSPACE"
```

`ok`で終わる。参照用の作業領域に残るRelease契約の警告は、今回追加した規則の失敗を意味しない。**警告が先に出ても、最後が `ok` で終了コード0なら合格である。** 手順2の時点では期待ファイルとの機械的な照合は不要である（表と突き合わせて記録する。**手順2の読みは、手順4の照合のときに `expected-before.json` と突き合わせる**）。例の表の`not-satisfied`を`satisfied`へ書き換えてもう一度実行すると、`RULE_EXAMPLE_MISMATCH`で止まる。例と規則が食い違っていることを、文書の段階で見つけている。この失敗を試した場合は、`semantic/sales/unit-price.tei.md` の単価0の例を元の `not-satisfied` に戻し、上の `tei validate` を再実行して `ok` を確認してから先へ進む。二回目の変更も、この検証を通過した作業領域から始める。

手順2と同じように受注1001・1002・1003を一件ずつ読み直す。変更前と同じ主キーで照合すると、追加した規則 `sales.order_line.unit_price_positive` は受注1001の単価0の明細（`key` 3）だけが `not-satisfied` で、ほかの4行は `satisfied` となる。受注1003には行ごとの答えは増えない。数量の判定と明細番号の一意性は変わらない。データベースもプログラムも変えていない。

実際に記録した結果を、手書きの期待値（[追加前](../testdata/destination-order-change/expected-before.json)・[追加後](../testdata/destination-order-change/expected-after.json)）と照合する。期待値の `perLine` はCLIの `perRow`、`perOrder` は `perRelation` に対応する（[期待の読み方](../testdata/destination-order-change/README.md#期待の読み方)）。**手順2の読みは `expected-before.json`、手順4の読み直しは `expected-after.json` と照合する。** 追加した規則の答えは後者にだけ入っている。**照合は意味で行う。** `perRow`・`perLine` は入れ子のオブジェクトであり、鍵の順序・空白・整形は問わない。鍵の集合と値が一致すればよい（文字列としての一致を求めない）。 **その受注で期待に入っている鍵の集合と、読んだ `perRow` の鍵の集合は一致させる。** 期待に無い鍵が出ていれば、それは答えの食い違いであり、無視しない（参照用の作業領域が宣言する規則の数と、期待ファイルの数は揃っている）。

**手順4の照合は、既存のREADME駆動BDDで行う。** 作業用のMarkdownに「振る舞い仕様（README駆動BDD）」の節を作り、`argv` に上の読み直しコマンド、`expect.stdoutJSONSubset` に `result.perRow.<明細の主キー>.<規則ID>` の期待を書いて、`go run ./tools/readme-bdd -readme <そのMarkdown>` を実行する。`argv` の先頭にはパス区切りを置けない（readme-bdd が実行を許すのは `go`・`node`・`python`・`python3` のいずれかで始まる場合だけ）。この読み直しは `["go","run","./cmd/tei","view",…]` のように書く。節とケースの書き方は[stock-ledgerのREADME](../examples/stock-ledger/README.md)の「振る舞い仕様（README駆動BDD）」節を見本にする。一致なら終了コード0、食い違えば終了コード1で、食い違ったパスと期待・実際の値を表示する。**自前の比較に置き換える場合は、不一致のときに終了コード非0を返すこと。** 一致しても不一致でも0を返す比較では、合否を判定できない。期待の値は期待ファイルの `perLine`・`perOrder` から転記する（転記そのものが、独立した期待を書く作業になる）。`stdoutJSONSubset` は**部分一致**であり、名指したパスだけを照合する。名指さないフィールドの一致は保証しないため、その受注の鍵の集合と値は上のように書き出して照合する。`stdoutJSONSubset` は部分一致なので、余剰の鍵は検出できない。鍵集合の一致まで機械で確かめる場合は、`argv` に `python3` などを置き、余剰・欠落のときに終了コード非0を返す比較を別のケースとして追加する。子プロセスが既定のTEMPやGoのビルドキャッシュへ書けない環境では、手順0のTEMP退避に加えて `GOCACHE` も書き込める場所へ向ける。

## 5. Webの画面で同じ答えを見る

手順3で編集した作業領域から、数量と単価の二つの規則を選んで読取り専用のアプリを生成する。手順4と同じDBを使う。認証のない検証用画面なので、手元の検証用DBだけに接続し、待受先はループバックのままにする。

下のコマンドは `-reader` に長いIDを渡す。**このIDは手で組み立てるものではなく、作業領域が宣言している読取りの一覧から取る。** `./tei target-readers -workspace "$TEI_FIRST_WORKSPACE"` は、宣言されているreaderごとに `id`・`query`・`database`・`inputs`・`attributes` を返す。参照用の作業領域では2件が返り、そのうち入力が `order_id` だけのものが `sales_core/sales_core.order_line/find_by_order/sql/postgres` である（もう1件は `order_id` に加えて読む日 `ordered_on` も入力に取る `…/find_by_order_from_day/…`）。**下の `-reader` の値と同じIDが一覧に出ていることを確かめてから実行する。** 作業領域を変えた場合も、同じコマンドで一覧を取り、使うreaderを選ぶ。 **`-reader` のIDを間違えると、`… is not declared by this Workspace; declared readers: …` と宣言されているreaderの一覧が返る。**

**`-rule` のIDを間違えると、`Rule … is not declared in the Workspace; declared Rules: …` と、workspaceが宣言している規則の一覧が返る。** 下の `-rule` の値は手順2・4で答えに出た規則IDと同じであり、規則のIDしか分からないときは手順3の `source-index` で原文の位置へ辿れる。

```bash
(
  set -eu
  : "${TEI_FIRST_WORKSPACE:?}" "${TEI_VIEW_PG_DSN:?}"
  work=$(mktemp -d)
  trap 'rm -rf -- "$work"' 0
  trap 'exit 130' INT
  ./tei target -workspace "$TEI_FIRST_WORKSPACE" -out "$work/out" \
    -module example.com/firstchange -build -no-checkout \
    -reader sales_core/sales_core.order_line/find_by_order/sql/postgres \
    -rule sales.order_line.quantity_positive \
    -rule sales.order_line.unit_price_positive > "$work/build.json" || { cat "$work/build.json" >&2; exit 1; }
  python3 - "$work" <<'PY'
import hashlib, json, pathlib, sys
root = pathlib.Path(sys.argv[1])
expected = json.loads((root / "build.json").read_text())["result"]["binaryDigest"]
data = (root / "out" / "target-app").read_bytes()
if "sha256:" + hashlib.sha256(data).hexdigest() != expected:
    sys.exit("target-app digest mismatch")
app = root / "app"
app.write_bytes(data)
app.chmod(0o700)
PY
  export TEI_TARGET_PG_DSN="$TEI_VIEW_PG_DSN"
  export TEI_TARGET_ADDR=127.0.0.1:8080
  record="${work}-record"
  mkdir "$record"
  cp "$work/build.json" "$work/out/build-closure.json" "$record/"
  echo "受入記録の保存先（この試行の結果）: $record"
  echo "受入記録の元（終了時に消える）: $work"
  "$work/app" -serve
)
```

**前の試行で起動した自分のアプリが、まだ同じポートで待ち受けている場合がある。** 端末を閉じた、または別プロセスとして起動したまま止め忘れたときである。このとき上の起動は `serving on` を出さずに終了コード1で止まる（待受に失敗したことを、案内を出さないことで示す）。ポートの持ち主を確認するには、PowerShellで次を実行する。

```powershell
$p = Get-NetTCPConnection -LocalPort 8080 -State Listen -ErrorAction SilentlyContinue
if ($p) {
    $owner = Get-CimInstance Win32_Process -Filter "ProcessId=$($p.OwningProcess)"
    $owner | Select-Object ProcessId, CommandLine
}
```

`CommandLine` が**この手順で生成した `$work` 配下の実行ファイル**を指しているときだけ、`Stop-Process -Id $p.OwningProcess` で止めてから起動し直す。指していないときは、そのアプリは自分が起動したものではないので止めない。上の注意どおり `TEI_TARGET_ADDR` を別のポートへ変え、URLも合わせる。プロセス一覧を `CommandLine` で全件走査すると実行環境によって不安定になるため、待受ポートから持ち主を取る。

起動した端末に `serving on 127.0.0.1:8080` と表示され、アプリが動き続けていることを確かめてから、ブラウザを開く。エラーで終了したときは、別のアプリが同じポートで動いていることもあるため、ブラウザを開かず原因を確認する。8080 が使用中なら、既存のアプリを止めず、上の起動用コードブロック内で設定している `TEI_TARGET_ADDR` を別の空いているループバックのポートに変更して再実行し、以下の URL も表示されたアドレスに合わせる。Windows でも同じ確認を行う。待受の案内は DB の読取りや規則の判定が成功したことまでは示さない。

ブラウザで [受注1001](http://127.0.0.1:8080/?order_id=1001) を開く。 **ブラウザを使えない環境では、同じURLをHTTPで取得し、応答コードと本文の見出し・行の答えを確認してよい**（画面の見出し先頭列が明細の主キーであることも確かめる）。3行のうち、数量が0の行では `quantity_positive` だけが、単価が0の行では `unit_price_positive` だけが `not-satisfied` になる。[受注1002](http://127.0.0.1:8080/?order_id=1002) は2行とも両方が `satisfied`、[受注1003](http://127.0.0.1:8080/?order_id=1003) は `No rows.` になる。**表の最初の列は明細の主キー（`sales.order_line.order_line_id`）で、その次の `row number` は検索ごとの表示位置である。** 受注1001では主キー1・2・3が表示位置1・2・3と一致するため区別がつかないが、受注1002では主キー4・5が表示位置1・2になる。手順4の `key` と同じ数が最初の列に出ていることを確かめれば、CLIと画面が同じ行を読んでいることが分かる。主キーを読めなかった行は、その列に `not read` または `NULL` と出る（値の有無と、そもそも読めたかは別である）。画面が示すのは取得した行の判定だけで、全件取得や明細番号の一意性は保証しない。

**画面が行ではなくエラーを返すときは、状態コードが原因の種類を分けている。** 503 は行を読む前に止まった（TEI_TARGET_PG_DSN が空、接続先が解釈できない、接続できない、または `TEI_TARGET_PG_DATABASE` と違う名前のDBへつながった）。502 はDBへは届いたが読み取りが失敗した（表や列が無い、SQLが拒否された）。本文には
`needs a PostgreSQL connection in TEI_TARGET_PG_DSN` のような対処の分かる文が入るので、まずその文を読む。状態コードだけで判断せず、本文が名指す原因を確かめる。

**表の形が同じ別のDBへつないだ場合は、エラーにならず、そのDBの行に対する答えが出る。** 画面の `database: sales_core` は作業領域が宣言した論理名で、実際の接続先ではない。取り違えを止めるには、起動前に `TEI_TARGET_PG_DATABASE` へ、手順0で確かめた物理DBの名前（`current_database()` の値）を設定する。名前が違うDBへつながると、画面は503と `refusing to read another database's rows` を返し、行を読まない。照合するのは名前だけなので、別のサーバーにある同名のDBは区別しない。`TEI_TARGET_PG_DATABASE` を設定しなければ照合しない。`tei view` はこの変数を使わない。

確認後は端末で Ctrl+C を押す。`$work` と一時ディレクトリは片付けるが、「受入記録の保存先」と手順3の編集は残す。`-no-checkout` を指定したため、生成記録にコミットは含まれない（代わりに何かを記録へ入れる必要はない）。起動前の照合は生成時のバイト列との一致を確かめるもので、発行者の署名を検証するものではない。

**Windowsで `-serve` を別プロセスとして起動した場合は、Ctrl+C の代わりにそのプロセスを停止する。** 下の例の最後の起動行を `$proc = Start-Process -FilePath "$work\app.exe" -ArgumentList '-serve' -PassThru -ErrorAction Stop` に置き換える。同じ PowerShell で、確認後に `if (-not $proc.HasExited) { Stop-Process -InputObject $proc }` を実行し、自分が起動したプロセスだけを止める。`out` や `app.exe` を残すか消すかは手順の成否に影響しない（次の生成では `-out` に新しい名前を使う）。

**Windowsで手順5を実行する場合の二点。** 生成される実行ファイルは Windows でも名前が `target-app` で、**拡張子 `.exe` が付かないため、その名前のままでは起動できない**（`app.exe` などの名前で写してから起動する）。中身は Windows の実行形式（先頭が `MZ`）だが、PowerShell からは拡張子なしの名前では起動できないため、照合したバイト列を `app.exe` などの名前で写してから起動する。上の POSIX ブロックの `"$work/app" -serve` はそのままでは貼り付けられない。

PowerShellでは、次のように生成し、応答を `build.json` に保存する。

```powershell
$work = Join-Path $env:TEMP "tei-first-target-$(Get-Date -Format 'yyyyMMdd-HHmmss')"
New-Item -ItemType Directory -Path $work | Out-Null
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8  # 日本語のパスなどが build.json に入っても壊れないようにする
$json = ./tei target -workspace $env:TEI_FIRST_WORKSPACE -out "$work\out" `
    -module example.com/firstchange -build -no-checkout `
    -reader sales_core/sales_core.order_line/find_by_order/sql/postgres `
    -rule sales.order_line.quantity_positive `
    -rule sales.order_line.unit_price_positive
if ($LASTEXITCODE -ne 0) { throw ($json -join "`n") }
[System.IO.File]::WriteAllText("$work\build.json", ($json -join "`n"), (New-Object System.Text.UTF8Encoding($false)))
$record = "$work-record"
New-Item -ItemType Directory -Path $record | Out-Null
Copy-Item "$work\build.json", "$work\out\build-closure.json" $record
Write-Output "受入記録の保存先（この試行の結果）: $record"
```

この照合例は、別途生成した `build.json` と `out/target-app` が残っているディレクトリを、PowerShellの `$work` に設定した状態で使う。上のPOSIXブロックは終了時に `trap` で一時ディレクトリを削除するため、Pythonの照合に失敗した後、その一時ディレクトリをこの例で使い直すことはできない。

**このPowerShellの例は、POSIXブロックのPythonによる照合と同じ検査である**（`build.json` の `binaryDigest` と `out/target-app` の SHA-256 を照合し、一致したバイト列を起動用の名前で写す）。片方だけ実行すればよい。

```powershell
# 別途保持した生成物を PowerShell で照合する例
$expected = (Get-Content "$work\build.json" -Raw -Encoding UTF8 | ConvertFrom-Json).result.binaryDigest
$bytes = [System.IO.File]::ReadAllBytes("$work\out\target-app")
$sha = [System.Security.Cryptography.SHA256]::Create()
$actual = 'sha256:' + (($sha.ComputeHash($bytes) | ForEach-Object { $_.ToString('x2') }) -join '')
if ($actual -ne $expected) { throw 'target-app digest mismatch' }
[System.IO.File]::WriteAllBytes("$work\app.exe", $bytes)
$env:TEI_TARGET_PG_DSN = $env:TEI_VIEW_PG_DSN
$env:TEI_TARGET_ADDR = '127.0.0.1:8080'
& "$work\app.exe" -serve
```

また、`-build` は**2種類**の一時ディレクトリを使う。**（1）`-out` の親**に `.tei-target-build-*` を作る（生成器のビルド。`cmd/tei/cli_target.go` の `MkdirTemp(filepath.Dir(out), …)`）。**（2）TEMP** に `tei-observe-target-*` を作る（ビルド先の観測。`internal/targetgen/build.go` の `MkdirTemp("", …)`）。**どちらの作成が拒否されても `TARGET_BUILD_FAILED` で止まる。** 拒否されたパスで直す場所が変わる。**パスに `…\Temp\tei-observe-target-…` が出ていれば TEMP の書込み許可**の問題であり、`TMP`/`TEMP` を書ける場所へ移して再実行する。**パスに `.tei-target-build-…` が出ていれば `-out` の親の書込み許可**の問題であり、`-out` に**絶対パス**を渡す（空文字にすると親がドライブ直下になる）。どちらも宣言や規則の不具合ではない。

**初回生成では、書き込める親ディレクトリを用意し、`-out` にはその直下のまだ存在しないパスを指定する。** 上の例なら `$work` は作り、`$work/out` は作らない。生成はそこへ `codegen-manifest.json` を書いて初めて「自分の世代」だと分かるようにする。先に `mkdir` などで出力先を作ってから実行すると、中身の有無に関わらず `TARGET_PUBLISH_FAILED`（`output directory holds no generation manifest`）で止まる。拒む理由は「この場所が前回の生成物かどうかを判定できない」ためで、**エラーの文章に対処（存在しない出力先を使うか、正当な生成記録のある既存出力先を使う）が書かれている。** `codegen-manifest.json` を手作業で作って拒否を回避しない。前回の生成物が未編集なら、既存の出力先へ通常どおり再生成できる。生成後に編集したファイルがある場合は差分を確認し、別の出力先を使うか、その編集を上書きしてよいと明示的に判断した場合に限って `-replace` を付ける。上のブロックでは `mktemp -d` が作った作業用ディレクトリの下に `out` を作るため、`out` 自身は存在しない。

実測（2026-12-14、Windows・実PostgreSQL 17.12）: `TMP` を作業領域へ移すと生成とビルドが通り、`binaryDigest` は一致した。起動した画面の受注1001は3行で、数量0の行は `quantity_positive` のみ、単価0の行は `unit_price_positive` のみが `not-satisfied`、受注1002は2行とも両方 `satisfied`、受注1003は `No rows.` だった。これは開発者による手順の動作確認であり、**[初回利用者による完走の受入](#初回利用者による完走の受入)ではない**。 **なお、`go build` 自体は TEMP を使うため、TEMP の移動が要る場合と、`-out` の親の許可が要る場合がある。**


## 補足　参照フォームで認証と一意性を確かめる

手順5のサーバーを止めてから、こちらを起動する。手順3で規則を追加した作業領域（`TEI_FIRST_WORKSPACE`）を第一Web Targetにも渡し、実PostgreSQLの同じ明細に対する判定を画面で見る。元の`reference/workspace`を渡すと、編集前の規則しか表示されない。この画面は手書きのReferenceフォームであり、TEIによって画面自体が生成されたわけではない。実PostgreSQLから読み取った明細について、追加したRuleの回答がWeb画面に表示されるところまでを確認する。
CLIと同じ定義・接続先を使うが、各HTTP要求は別の読取であり、同じDBスナップショットで実行されたという意味ではない。接続文字列は**環境変数**から渡し、作業領域へ書かない。

```bash
export TEI_WEB_READ_PG_DSN="$TEI_VIEW_PG_DSN"
go run ./tools/reference-first-web-target \
  -serve-read-from-db \
  -workspace "$TEI_FIRST_WORKSPACE" -application order_entry \
  -baseline-id B -baseline-revision "$(git rev-parse HEAD)" \
  -target-revision "$(git rev-parse HEAD)" \
  -listen 127.0.0.1:8080
```

作業領域に検証エラーがあると、起動は診断を表示して `WORKSPACE_INVALID` で止まる。

ブラウザで `http://127.0.0.1:8080/custom-submit` を開く。`Login ID` には `legacy-order-editor`、`Credential` には参照用の合成値 `editor-secret`、`Browse from` には `2026-09-01T00:00:00Z`、`Selected row` には `0` を入力して送信する。**明細の行ごとの答え**が出る。これらはローカルの参照実装を検査するための合成ログイン情報であり、本番用の認証情報ではない。

このフォームの送信は、明細の読取とRule評価だけでなく、認証・Validation・認可を含む参照用の処理を実行する。**受注1001はValidationの不成立で停止するため、受注確定Commandには進まない。** 受注1002のように条件を満たす場合だけCommandとその後のObservationまで進む。ただし、この手順で起動するWebには業務書込み用のStoreが渡されないため、**受注確定とそのObservationは合成状態で行われ、PostgreSQLの受注ステータスは変わらない**。明細とRuleの回答は実PostgreSQLから取得した結果である。画面の`completed`やHTTP 200を、実DBへの受注確定・Commit・Receiptの証拠と解釈しない。

- 受注1001の3行では、`sales.order_line.quantity_positive`は**数量0の明細（主キー2）だけ**が`not-satisfied`となる。手順3で追加した`sales.order_line.unit_price_positive`は、**単価0の明細（主キー3）だけ**が`not-satisfied`となる。
- `sales.order.lines.line_number_unique`は、受注1001の明細番号2が重複しているので**`not-satisfied`**となる。取得範囲が確定していなくても、実際に観測した重複は一意性を否定できる。受注1002を確かめるには、同じフォームの`Selected row`を`1`にして送信する。CLIと第一Webはそれぞれ自分が実行したQueryについて、同じ読取トランザクション内で保存定義との対応と物理表のRLS・継承・種類を確認する。確認できた場合、画面にも**`satisfied`**が出る（[#5571](https://github.com/hat47x/tei-platform/pull/5571)）。確認できなければ`undecided`と理由を表示する。画面に二行見えるというだけでは全件取得の根拠にならない。
- 画面は選択した受注・実行したContract Query・行数をReadの情報として示す。行数や表示位置が回答と合わなければ描画を拒否するが、**表示したIDだけで、別のReadからの混入がすべて排除されたとは言えない**。
- **`Selected row` を `2`（受注1003、明細0行）にして送信すると、`No order-line rows.` と `line_number_unique satisfied` が表示され、同時にExecution Errorが出る（手元の実測ではHTTP 422）。** 明細が1行も無いので行ごとの正の規則（`quantity_positive`・`unit_price_positive`）は評価できず、画面は `cannot evaluate positive validation ... over an empty order-line collection` と表示する。**空の集合を「全て満たされた」と読ませない判断**であり、宣言が0件のときの `ErrApplicationValidationSelectionNotDeclared` と同じ原則に沿う（ただし前者は実行時の行が0行、後者はApplicationの宣言が0件で、対象が違う）。Relation全体の一意が `satisfied` と出るのは、重複が無いことの確認ではなく、**対象が空であること**による。両方を同時に読むことで、空の受注が「合格」でも「不合格」でもないことが分かる。

`-serve-read-from-db` を付けたのに `TEI_WEB_READ_PG_DSN` が無い場合は、
起動が `WEB_READ_DATABASE_UNCONFIGURED` で止まる（合成の行へ黙って落ちない）。

CIでは、規則変更前後の行別Rule回答を実PostgreSQLとChromeで業務主キーごとの独立した期待値へ照合する（[#5492](https://github.com/hat47x/tei-platform/pull/5492)・[#5588](https://github.com/hat47x/tei-platform/pull/5588)）。第一Webも実際の読取トランザクションで全件性を確認できる場合だけ一意性を成立とし、RLSで確認できないときは保留する（[#5571](https://github.com/hat47x/tei-platform/pull/5571)・[#5583](https://github.com/hat47x/tei-platform/pull/5583)）。出荷用Web入口を実ビルド・別OSプロセスで使う検査は[#5602](https://github.com/hat47x/tei-platform/pull/5602)、参照フォームの`go run`で同じ実DBとChromeを使う検査は[#5633](https://github.com/hat47x/tei-platform/pull/5633)で追加した。加えて、実PostgreSQLを使う公開手順のE2Eでは、製品の`GET /custom-submit`を実Chromeで開き、四つの入力欄に値を入れ、表示されたSubmitボタンを押して受注1001／1002を照合する（[#5642](https://github.com/hat47x/tei-platform/pull/5642)）。出荷相当のWebバイナリと公開した`go run`の両方で確かめ、判定は独立した期待値に照合する。これはブラウザーの**自動操作**であり、初回利用者自身が手順0〜5を完走したことではない。試験で使う認可は参照用の合成ファイルであり、本番認可ではない。

さらに[#5715](https://github.com/hat47x/tei-platform/pull/5715)・[#5719](https://github.com/hat47x/tei-platform/pull/5719)では、この試行の終了時に実PostgreSQLの受注3件（受注ID・顧客ID・受注日時・状態・金額）と明細5行（明細ID・受注ID・明細番号・品目・数量・単価）を、あらかじめ定めたSeedの値と独立SQLで照合した。**確認できたのは、検査対象の2表が終了時点でSeedと一致することだけ**である。途中の変更と復元、DB全体への副作用、実際の受注確定やCommit・Receiptを確かめたものではない。


## 6. CLIのコマンドだけで移行を適用する

`migration-apply` は、作業領域に宣言した移行版（`-workspace -version`）と、観測から作った差分計画（`-plan`）を受け付ける。一回の実行ではどちらか一方を指定する。ここでは空の検証DB向けに宣言版を生成・適用する。既存DBで使う版の配布方法と、生成した `migrate` への一本化は [ADR-0049](../plan/adr/0049-native-versioned-migration-and-deployment-scope.md) で検討している。

### 作業領域に移行版を作って適用する

この例はPOSIXシェル用で、リポジトリのルートから実行する。ビルド済みの `./tei` と、表のない使い捨てのPostgreSQLデータベースを用意する。手順0で作成した表があるDBとは別に、接続文字列を `TEI_MIGRATION_DEMO_DSN` に設定する。

観測では `-database sales_core` で作業領域の論理DB名を指定する。PostgreSQLでは省略すると観測のDBラベルは `postgres` になり、`sales_core` を対象とする計画に渡すと名前が一致せずに止まる。

```bash
(
set -eu
: "${TEI_MIGRATION_DEMO_DSN:?空の検証DBの接続先を設定してください}"
migration_demo="$(mktemp -d)"
mkdir "$migration_demo/workspace"
cp -R reference/workspace/. "$migration_demo/workspace/"

./tei db-introspect -provider postgres -dsn "$TEI_MIGRATION_DEMO_DSN" \
  -database sales_core -snapshot-out "$migration_demo/observed.json"
./tei plan-migration -workspace "$migration_demo/workspace" \
  -database sales_core -provider postgres -actual "$migration_demo/observed.json" \
  -version 20261212_001 -write-version

export TEI_DATABASE_CREDENTIAL="$TEI_MIGRATION_DEMO_DSN"
./tei migration-apply -workspace "$migration_demo/workspace" \
  -version 20261212_001 -instance sales_core.dev
./tei migration-apply -workspace "$migration_demo/workspace" \
  -version 20261212_001 -instance sales_core.dev -apply
printf '移行版の保存先: %s\n' "$migration_demo/workspace/databases/sales-core/migrations/20261212_001/migration.tei"
)
```

最初の `migration-apply` は宣言の検査と実行予定の表示を行う。二回目の `-apply` は選んだインスタンスの環境宣言から接続変数を解決し、DB内で親版と履歴、`based-on` に記した観測の指紋を照合する。適用が成功すると `public.tei_migration_history` にこの版を記録する。宣言した版がすべて適用済みになると、DBをモデルと比べる。いま `plan-migration` を実行しても変更が出なければ成功で、出るときは `MIGRATION_MODEL_DIFFERS` で終わる。このとき版は適用済みのままなので、足りない変更を次の版に書くか、モデルを直す。接続が切れたときや、1つの表を複数の `persist` に分けていてモデルを組み立てられないときは、比べられなかったことを `MIGRATION_MODEL_NOT_COMPARED` で示す。このときも版は適用済みである。同じ版は二度適用できないので、直した後は `db-introspect` で観測し直し、`plan-migration` で変更が出ないことを確かめる。未適用の版が残っていれば比べず、その版を `model.pending` に示す。確定（COMMIT）の応答を失ったときは、履歴を読み直して適用されたかを確かめる。それでも確かめられなければ、結果は `applied: null`・`commitOutcome: "unknown"` になる。版は適用済みかもしれないので、もう一度適用する前に、接続先と `public.tei_migration_history` を確かめる。開始時の状態が違うDBでは停止する。作業領域に無い版、適用後に内容が変わった版、失敗した版が履歴にあるDBでも、何も適用せずに停止し、その版を示す。改行コード（LFとCRLF）だけの違いも、内容が変わった版とみなす。`based-on` のない手書きの版は、表があるのに履歴のないDBには適用しない。そのDBに手書きの版を最初に適用するときは、`db-introspect -database <DB> -snapshot-out observed.json` で観測し、内容を確かめてから、`migration-fingerprint -workspace <作業領域> -database <DB> -actual observed.json` が出す `based-on` の行を版に書く。`parent` も `based-on` もない版は、版名の文字順で前の版が未適用のとき、または後の版が適用済みのときも適用しない。生成した版は表示された保存先で確認できる。試行ごとの作業領域は、それぞれ固有の一時ディレクトリに残る。

適用を確定する瞬間に接続が切れると、適用されたかどうかを確かめられないことがある。このとき結果は `applied` が `null`、`commitOutcome` が `unknown` になる。版は適用済みのことも、未適用のこともある。もう一度適用する前に、適用先のDBの `public.tei_migration_history` にその版があるかを確かめる。

ここで使う出荷例の開発環境は `TEI_DATABASE_CREDENTIAL` を宣言している。本番用の資格情報はこの試行に含めない。既存の参照版 `20260826_001` は、このコマンド列では選択しない。空のDBには生成した初版を指定する。旧版の履歴があるDBでは、その版の指紋を維持したうえで後続版を作る。参照例の開発用・本番用の注入先分離と旧版からの配布手順は [#7154](https://github.com/hat47x/tei-platform/issues/7154) で検討している。

**この段の値も、打ち間違えると選べる値の一覧が返る。** `-database` と `-provider` は `unknown database …; declared databases: …`／`unsupported concrete database provider …; supported providers: …`、`-version` は `the Workspace declares no migration …; declared migrations: …`、`-instance` は `no database-instance named …; declared database-instances: …` と、それぞれ宣言・実装されている値を名指す。参照用の作業領域では移行版が `20260826_001` と `20261212_001`、`sales_core` のインスタンスが `sales_core.dev (development)` と `sales_core.prod (production)` である。

### JSONの差分計画を確認する

観測を `-actual` に渡し、`plan-migration -plan-out plan.json` でJSONの差分計画をファイルに書ける。`-plan-out` を使うと、PowerShell 5.1のリダイレクトによるUTF-16LEへの変換を防げる。`migration-apply -plan plan.json -confirm sales_core` は実行予定を表示する。実行する場合は `-apply -dsn "$TEI_MIGRATION_DEMO_DSN"` を付ける。`-confirm` が照合するのは差分計画に記された論理DB名なので、実行前にDSNの接続先も確認する。

データを失う可能性がある文か、そうでないと判定できない文（トリガー・ルール・関数・拡張の作成など）を含む計画には、表示だけの場合も、その計画の版IDを `-allow-destructive <版ID>` で指定する必要がある。実行時は再観測からSQLを組み立て、計画と食い違えば `MIGRATION_PRECONDITION_FAILED` で止まる。JSON計画の文は順に実行するため、途中で失敗した場合は一部の文が反映され得る。再実行の前にDBを確認する。

使い捨てのPostgreSQLで、空の観測から作ったJSON計画を適用して受注・明細表ができることと、宣言版の生成・適用で受注データと版の履歴を確認できることを試験している。[実DB試験の再現手順](postgres-local-suites.md#空のdbで受注の初版を確かめる)

## 初回利用者による完走の受入

自動Chrome試験が成功しても、初回利用者が公開手順を実行できることの証明にはならない。初めてTEIを使う検収者が、空の検証用PostgreSQLデータベースと新しい作業領域を使い、このページの手順0〜5を同じシェルで順に進める。開発者によるコマンドの修正や、事前に編集したWorkspace・起動済みWebを使った代行は、完走として数えない。手順の不明点や失敗箇所も記録し、途中で追加の説明が必要になった場合は未完了とする。

受入記録には、使用した版、手順0〜5の実行結果、編集前後で増えたRule、受注1001の主キー2（数量0）と主キー3（単価0）の判定、受注1002の明細とCLIのRelation判定、生成画面で指定した受注IDと画面上の回答を残す。補足の参照フォームを試した場合は、フォームの選択値とRelation判定を別に記録する。Sourceの本文、DBの接続文字列とパスワード、合成Credentialは記録に転記しない（手順0の照会で得た接続先の値は残す）。受入記録の保存先には `build.json`・`out/build-closure.json`・CLI/HTTPの検証結果だけを置き、`$work` 全体・一時ファイル・生成した実行ファイルは写さない。RLSなどの理由で全件取得を確認できなければ、`undecided`を正しい留保として扱い、成立したことにはしない。これは初回利用者の操作性と回答の受入であり、Ownerによる業務意味受理、正式なSource受理、Hostの実行認可を代替しない。

**別のPCで同じ候補を確かめ直せるように、次の値も残す。** 手順5のPOSIXブロックは、アプリを起動する前に `build.json` と `out/build-closure.json` を `$work` とは別の「受入記録の保存先」へコピーする（`$work` は終了時に消えるが、この保存先は消えない）。**アプリを止める前に** CLI/HTTPの結果も同じ保存先へ追記する。止めた後に生成し直したものは別の実行の記録であり、確かめたアプリの記録にはならない。

- リポジトリの `git rev-parse HEAD` と、未コミットの変更の有無（`git status --short`）。作業領域の写しがGitの外にあると、`-no-checkout` を外しても生成記録にコミットは入らない。
- 編集後の作業領域一式。
- `build.json` の `inputRecordDigest` と `binaryDigest`、`build-closure.json`（Goの版・OS・CPUを含む）、PostgreSQLの版。

**これらは同じ試行の一組として記録する。** 手順0の接続先証拠（`current_database()`、`inet_server_addr()`、`inet_server_port()`、`system_identifier`）、手順5で起動したアプリのCLI（`-read`）とHTTPの検証結果、その試行の `build.json` の `inputRecordDigest`・`binaryDigest`、`out/build-closure.json` を対応づけて残す。接続先・作業領域・規則を変えて実行し直したら別の試行とし、後から生成し直した値で前の組を補わない。

CLIとHTTPの結果は、アプリを止めずに、別の端末から同じ実行ファイルと同じアドレスで取る（POSIXの例）。結果は手順5が表示した「受入記録の保存先」へ書き、`$work` が消えた後も残す。

```bash
work='<「受入記録の元」に表示されたパス>'
export TEI_TARGET_PG_DSN='<手順0で確かめた接続先>'
export TEI_TARGET_PG_DATABASE='<手順0の current_database() の値>'  # 別の名前のDBなら読まずに失敗する
record='<手順5が表示した「受入記録の保存先」のパス>'
for id in 1001 1002 1003; do
  "$work/app" -read "order_id=$id" > "$record/read-$id.txt" || echo "CLIの読取りに失敗: $id" >&2
  curl -fsS "http://127.0.0.1:8080/read?order_id=$id" > "$record/http-$id.json" || echo "HTTPの読取りに失敗: $id" >&2
done
```

PowerShellでは、別のウィンドウで次を実行する（`$work` は手順5と同じパス、`$record` は手順5が表示した保存先）。

```powershell
$work = '<手順5の $work のパス>'
$env:TEI_TARGET_PG_DSN = '<手順0で確かめた接続先>'
$env:TEI_TARGET_PG_DATABASE = '<手順0の current_database() の値>'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$record = '<手順5が表示した「受入記録の保存先」のパス>'
foreach ($id in 1001, 1002, 1003) {
    $out = & "$work\app.exe" -read "order_id=$id"
    if ($LASTEXITCODE -ne 0) { Write-Warning "CLIの読取りに失敗: $id" }
    [System.IO.File]::WriteAllText("$record\read-$id.txt", ($out -join "`n"))
    Invoke-WebRequest -UseBasicParsing "http://127.0.0.1:8080/read?order_id=$id" -OutFile "$record\http-$id.json"
}
```

`read-*.txt` の先頭の数は表示位置で、明細の主キーではない。受注1003は明細がないため、`read-1003.txt` は空、`http-1003.json` は `[]` になる。

別のPCの結果と比べるときは、リポジトリのコミットと `inputRecordDigest` の両方を比べる。`inputRecordDigest` は、改行コードまで同じ作業領域と、同じ規則・読取りの指定から生成すると、Goの版やOSが違っても一致する。ただしTEIの版は区別せず、版が違って生成コードが変わっても同じ値になることがある。`binaryDigest` は、Goの版やOSが違うと、同じ候補でも変わる。作業領域がGitの中にある場合は、`-no-checkout` を外すと記録にコミットが入り `inputRecordDigest` も変わるため、指定をそろえる。

## 補足　この作業領域に、まだ届いていない宣言がある

手順2〜4で読んだり書き足したりするこの作業領域（`reference/workspace`）には、**どのDataにも届いていない宣言**が残っています。手順を進める前に、あるいは終えたあとに、次の読み取り専用コマンドで確かめられます。

`go run ./cmd/tei recipes -workspace reference/workspace`

この読みは、Dataごとの導出の状態（`usable`など）、届かなかった宣言とその理由（`no-persistence`など）、そして**次に一つ書けば何が解消されるか**の提案（`rank`付き）を返します。手順0〜5は編集対象を規則（`*.tei.md`）に限っているため、この提案の宣言（Persistenceの対応など）を書くことは含みません。提案は**実行許可でも業務の優先順位でもなく**、この報告が読んだ範囲での被覆順です。実測（2026-12-11、規則v7）: この作業領域は未解決3件・提案2件・衝突2件を返し、rank 1 の提案（`customer.customer` の persistence）を一枚足すと、`order_entry` と `repair_intake` の二つのApplicationで同時に `customer.customer` が `usable` になります（構成 2→4・未解決 3→1）。記録は[手順書が使う Workspace で、一つの宣言が何を買うかの実測](../plan/evidence/RECIPES_JOURNEY_WORKSPACE_DELTA_2026-12-11/README.md)にあります。この補足は手順0〜5の本文・期待値・合格条件を変えません。

## まだできないこと

- 異なる属性集合を持つ**さらに別の**業務モデル。**列構成・主キー・Query入力が異なるモデルは通った**（`testdata/destination-order-change/alternate-model/`・`cmd/tei/destination_order_alternate_pg_case_test.go`・#5362）。
- 行を落とすQueryや宣言のない束縛から、一意性の「成立」を証明すること。取得範囲が確認できない場合は、理由を残して`undecided`にする。
- `tei recipes` の提案が名指す宣言（Persistenceの対応・効果の宣言など）を、手順書の五段階で書くこと。提案は「一つ書けば何が増えるか」を述べる読み取りであって、適用は別の担当（#5862）である。


