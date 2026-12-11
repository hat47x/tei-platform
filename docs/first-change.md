# はじめての一変更

受注明細を実際のPostgreSQLから読み、設計文書へ新しい規則を追加し、CLIとWebで答えが増えることを確かめる手順である。[いま進めること](../plan/NOW.md)の五段階を試す最初の例であり、既存規則の書換えは扱わない。

手順5では、手順3で編集した作業領域から読取り専用のアプリを生成する。補足の参照フォームは認証や明細番号の一意性も確かめたいときに使う。[自動試験](postgres-local-second-change.md)では、規則の追加後と書換え後にそれぞれ生成した画面を実PostgreSQLとChromeで確認した。初回利用者による手順0〜5の独力完走は未検収である。

## 用意するもの

Go、PostgreSQL（`psql`を含む）、Git、およびGitの履歴を参照できるこのリポジトリの作業コピー。手順5ではPython 3と、生成物をビルドするためのGoモジュールのキャッシュまたは取得環境も使う。補足の参照フォームは`git rev-parse HEAD`を使うため、ZIPを展開しただけのファイル一式では実行できない。**`go`・`psql`・`git`・`awk`は、手順0〜5を実行するシェルから呼び出せることを先に確かめる。**WSLを使う場合、Windows側にインストールしたGoやpsqlはWSL内からは見えないため、WSL内にもGoを入れるか、WSLではなくWindowsのシェルで実行する。以下のコマンドは`awk`を使うPOSIXシェル向けである。Windowsでは、掲載した手順をそのまま実行するにはWSLなどのPOSIXシェルを使う。PowerShellからの個々のCLI呼出しはWindowsの実PostgreSQL 17で確認した記録があるが、手順1・3のシェルブロックや環境変数の指定はPowerShell構文へ置き換える必要がある。以下はSQL出力の文字コードに関する補足であり、PowerShell用の完全な手順ではない。

**Windows PowerShell 5.1の`>`は既定でUTF-16LEで書く。** PowerShellの版によってリダイレクトの挙動は異なる。 そのため手順0の

```powershell
./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql > schema.sql
```

は、`psql`が読む時点で

```text
psql:schema.sql:1: ERROR:  invalid byte sequence for encoding "UTF8": 0xff
```

で止まる。**BOMが付いたUTF-16のファイルをPostgreSQLが拒否する**ためで、CLIやSQLの内容の問題ではない。PowerShellで手順0のSQL出力をUTF-8にする場合の例:

```powershell
& {
    $ErrorActionPreference = 'Stop'
    if ([string]::IsNullOrWhiteSpace($env:TEI_VIEW_PG_DSN)) { throw '検証用DBの接続先を指定してください。' }
    $schema = [System.IO.Path]::GetTempFileName()
    try {
        $sql = ./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql
        if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($sql -join '')) { throw 'DDLを生成できませんでした。' }
        [System.IO.File]::WriteAllText($schema, ($sql -join "`n") + "`n", (New-Object System.Text.UTF8Encoding($false)))
        psql $env:TEI_VIEW_PG_DSN -v ON_ERROR_STOP=1 -1 -f $schema -f testdata/destination-order-change/seed-orders.sql -f testdata/destination-order-change/seed.sql
        if ($LASTEXITCODE -ne 0) { throw '表の作成または初期データの投入に失敗しました。' }
    } finally {
        Remove-Item -LiteralPath $schema
    }
}
```

この例は文字コードの変換を示す。実際にPowerShellで実行するときは他の試行と重ならない一時ファイルを使い、各外部コマンドの終了コード（`$LASTEXITCODE`）を確認して失敗時は次の操作へ進まない。環境変数は `$env:NAME` で扱い、POSIXシェルの構文をそのまま貼り付けない。以降の手順書はPOSIXシェル用である。リポジトリのルートディレクトリで、手順0〜5を同じシェルから順に実行する。試してよい空のデータベースを一つ作り、接続先を環境変数へ入れる。接続先は作業領域へ書かない。

```bash
go build -o tei ./cmd/tei
export TEI_VIEW_PG_DSN='postgres://<利用者>@localhost:5432/<空のデータベース>?sslmode=disable'
```

## 0. 表を作り、明細を入れる

表を作るSQLは、保存の定義から出す。第一Webの受注一覧は親の`orders`表を読むので、受注3件と明細5行をともに投入する。DDLを生成してから、表の作成と初期データの投入を一つのトランザクションで実行する。生成・実行のどちらかが失敗した場合はDBへの変更を確定しない。下のシェルブロックがエラーで終わったら、手順1へ進まず、原因を確認する。SQLの一時ファイルは終了時に削除する。

```bash
(
set -eu
schema_sql="$(mktemp)"
trap 'rm -f "$schema_sql"' 0
./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql > "$schema_sql"
psql "$TEI_VIEW_PG_DSN" -v ON_ERROR_STOP=1 -1 \
  -f "$schema_sql" \
  -f testdata/destination-order-change/seed-orders.sql \
  -f testdata/destination-order-change/seed.sql
)
```

`-format sql`を省くと、同じ定義を列・型・主キーを持つJSONとして返す。どちらも同じ定義から出しているので、列・型・主キーの食い違いは起きない。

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

作業領域のコピー先は毎回新しく作る。以前の試行で編集したファイルを誤って引き継がないためである。作業領域の作成またはコピーに失敗したら、以前の作業領域の指定も解除する。手順2へ進まず、原因を確認してから新しい作業領域を作り直す。以降の手順は同じシェルで実行し、`TEI_FIRST_WORKSPACE`を変更しない。

## 2. 明細を読み、規則の答えを見る

```bash
./tei view -workspace "$TEI_FIRST_WORKSPACE" -application order_entry \
  -pattern order_entry.order_lines -environment development \
  -input order_id=1001 -format json
```

`result.rows`に読んだ3行が、`result.perRow`に行ごとの規則の答えが出る。行は`key`（明細の主キー）で指す。数量が0の明細（`key` 2）は、`sales.order_line.quantity_positive`が`not-satisfied`になる。`result.perRelation`は受注一件の明細すべてに一度尋ねる規則の答えで、明細番号が重なっているので`not-satisfied`になる。

受注1002では、選択したQueryと保存定義の対応に加え、同じ読取トランザクション内で物理表のRLS・継承・種類を確認できた場合に、明細番号の一意が`satisfied`になる。`covers sales.order.lines`という宣言だけでは全件取得を証明できない。行を落とすQueryや全件性を確認できない表では`partial`となり、成立は断定しない。

**受注1003（明細が0行）は`rows`が空で、`result.perRelation`の`sales.order.lines.line_number_unique`は`satisfied`になる。**これは「明細が1行も無いので、重複した明細番号も無い」という意味であり、**データを検証した結果ではない。**空の対象集合に対する一意性は、反例が無いために成立と答える。「行が無い」ことと「一意であることを確かめた」ことを混同しないため、`rows`が0行であることを必ず一緒に読む。

## 3. 規則を一つ足す

単価が正の数であること、という規則を足す。触るファイルは三つである。

```bash
# 登録先を先に検査し、問題がなければ三つの変更を行う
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
  # The copy may already name the authoring language (the reference
  # Workspace does). Stating it twice would make the manifest unreadable,
  # so the line is written only when the copy has no `languages:` section.
  if ! grep -q 'languages:' "$TEI_FIRST_WORKSPACE/tei.workspace.yaml"; then
    printf 'languages:\n  - tei.authoring/v1\n' >> "$TEI_FIRST_WORKSPACE/tei.workspace.yaml"
  fi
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

この手順で行うのは、既存規則の書換えではなく**新しい規則の追加**である。確認するのは、言語の指定、規則を記した設計文書、Applicationの利用登録の3ファイル。言語の指定が既にあれば実際に変更するのは残りの2ファイルである。通常開発との作業量の比較では、確認したファイルと変更したファイルを区別する。既存規則と例だけを書き換える二回目以降の変更は、別の受入として評価する。

ここでは、あらかじめ用意された`unit-price.tei.md`をコピーする。この手順で確かめるのは、規則を追加し、CLIとWeb画面で結果を確認できるかどうかである。DSLを自力で読み解き、規則と例を一から書けるかは、[#2018](https://github.com/hat47x/tei-platform/issues/2018)で別に評価する。

## 4. 確かめて、読み直す

```bash
./tei validate -workspace "$TEI_FIRST_WORKSPACE"
```

`ok`で終わる。参照用の作業領域に残るRelease契約の警告は、今回追加した規則の失敗を意味しない。例の表の`not-satisfied`を`satisfied`へ書き換えてもう一度実行すると、`RULE_EXAMPLE_MISMATCH`で止まる。例と規則が食い違っていることを、文書の段階で見つけている。この失敗を試した場合は、`semantic/sales/unit-price.tei.md` の単価0の例を元の `not-satisfied` に戻し、上の `tei validate` を再実行して `ok` を確認してから先へ進む。二回目の変更も、この検証を通過した作業領域から始める。

手順2と同じコマンドをもう一度打つ。同じ行に対して、単価が0の明細（`key` 3）に`sales.order_line.unit_price_positive: not-satisfied`が増えている。データベースもプログラムも変えていない。

期待する答えの全体は[`testdata/destination-order-change/`](../testdata/destination-order-change/README.md)にある。

## 5. Webの画面で同じ答えを見る

手順3で編集した作業領域から、数量と単価の二つの規則を選んで読取り専用のアプリを生成する。手順4と同じDBを使う。認証のない検証用画面なので、手元の検証用DBだけに接続し、待受先はループバックのままにする。

```bash
(
  set -eu
  : "${TEI_FIRST_WORKSPACE:?}" "${TEI_VIEW_PG_DSN:?}"
  work=$(mktemp -d)
  trap 'rm -rf -- "$work"' 0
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
  "$work/app" -serve
)
```

ブラウザで [受注1001](http://127.0.0.1:8080/?order_id=1001) を開く。3行のうち、数量が0の行では `quantity_positive` だけが、単価が0の行では `unit_price_positive` だけが `not-satisfied` になる。[受注1002](http://127.0.0.1:8080/?order_id=1002) は2行とも両方が `satisfied`、[受注1003](http://127.0.0.1:8080/?order_id=1003) は `No rows.` になる。行番号は検索ごとの表示位置で、明細の主キーは手順4の結果で確認する。画面が示すのは取得した行の判定だけで、全件取得や明細番号の一意性は保証しない。

確認後は端末で Ctrl+C を押す。生成物は一時ディレクトリごと片付け、手順3の編集は残す。`-no-checkout` を指定したため、生成記録にコミットは含まれない。起動前の照合は生成時のバイト列との一致を確かめるもので、発行者の署名を検証するものではない。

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

手順0では`desired-schema -format sql`の出力を`psql`へ流している。これは
**空の観測から作る初回作成**の道であり、既にある表との差分を埋める道では
ない。既存のデータベースを相手にするときは、計画と適用を`tei`の中で
行う。

計画は、そのとき観測したスキーマとの差分から作る。`-actual`には
`db-introspect`が書いた観測を渡す。観測には`-database`でデータベース名を
渡す。渡さないと観測はDSNの物理名（`postgres`など）を名指し、計画が
`schema database mismatch: desired sales_core actual postgres`で止まる。

```bash
./tei db-introspect -provider postgres -dsn "$TEI_VIEW_PG_DSN" \
  -database sales_core -snapshot-out observed.json
./tei plan-migration -workspace "$TEI_FIRST_WORKSPACE" \
  -database sales_core -provider postgres \
  -actual observed.json -version 1 -plan-out plan.json
```

`-plan-out`は必須ではないが、**付けることを勧める**。付けないと計画は
標準出力にしか出ず、シェルのリダイレクトが選んだ符号化で書かれる。Windows
PowerShell 5.1の`>`は既定でUTF-16LEで書くため、次の`migration-apply`が
`INPUT_LOAD_FAILED`で計画を読めない。`-plan-out`は生成側が渡すバイトを
決める。

適用は、計画が名指すデータベースを`-confirm`で言い直してから実行する。
`-apply`を省くと、**何を実行するかを報告するだけで、接続もしない**。

```bash
./tei migration-apply -plan plan.json -confirm sales_core
./tei migration-apply -plan plan.json -confirm sales_core \
  -apply -dsn "$TEI_VIEW_PG_DSN"
```

適用の直前に、`migration-apply`は**同じ接続でスキーマを観測し直し、
観測を踏まえた描画が計画の文と一致することを要求する**。計画を立てた後に
誰かが表を変えていれば、**一文も実行せずに**`MIGRATION_PRECONDITION_FAILED`
で止まる。この検査は緩められない。

`DROP`・`TRUNCATE`・`DELETE`を含む計画は、`-allow-destructive`を明示する
まで拒否される（`MIGRATION_SCOPE_REFUSED`、何も実行しない）。計画だけでは
現在の行がその操作を生き残るか分からないためである。

失敗の語彙は、データベースが変わったかどうかで分かれる。

| コード | 意味 | 変わったか |
| --- | --- | --- |
| `INVALID_ARGUMENT` | 引数の不足・未知 | いいえ |
| `INPUT_LOAD_FAILED` | 計画を読めない | いいえ |
| `INVALID_PLUGIN_LOCK` | 計画が database・ID・provider・realizationを名指していない | いいえ |
| `MIGRATION_SCOPE_REFUSED` | `-confirm`の不一致・非PostgreSQL・破壊的計画に同意が無い | いいえ |
| `MIGRATION_PRECONDITION_FAILED` | 適用直前の再観測が計画と一致しない | **いいえ** |
| `MIGRATION_APPLY_FAILED` | 文の実行が途中で失敗した | **一部の可能性あり** |

**移行の正本は`plan-migration`のDefinitionだけである。**
`desired-schema`のSQLは初回作成の投影であり、適用の経路ではない。Sourceに
宣言した移行の意図は`migration-fingerprint`と`database-reconcile`が読む。
三つの経路が同じ差分区間を別々に計算している事実は残っており、一本化は
未着手である（[CLI_FIRST_INTERFACE_DESIGN §13](../plan/design/CLI_FIRST_INTERFACE_DESIGN.md)）。

実測（2026-12-07、使い捨てPostgreSQL 17）: 空の観測から作った計画の19文を
`migration-apply -apply`で実行し、`information_schema`を直接読んで
`orders`・`order_lines`の2表14列が宣言どおりの型で作られたことを確認した。


## 初回利用者による完走の受入

自動Chrome試験が成功しても、初回利用者が公開手順を実行できることの証明にはならない。初めてTEIを使う検収者が、空の検証用PostgreSQLデータベースと新しい作業領域を使い、このページの手順0〜5を同じシェルで順に進める。開発者によるコマンドの修正や、事前に編集したWorkspace・起動済みWebを使った代行は、完走として数えない。手順の不明点や失敗箇所も記録し、途中で追加の説明が必要になった場合は未完了とする。

受入記録には、使用した版、手順0〜5の実行結果、編集前後で増えたRule、受注1001の主キー2（数量0）と主キー3（単価0）の判定、受注1002の明細とCLIのRelation判定、生成画面で指定した受注IDと画面上の回答を残す。補足の参照フォームを試した場合は、フォームの選択値とRelation判定を別に記録する。SourceやDBの接続情報そのもの、合成Credentialは記録に転記しない。RLSなどの理由で全件取得を確認できなければ、`undecided`を正しい留保として扱い、成立したことにはしない。これは初回利用者の操作性と回答の受入であり、Ownerによる業務意味受理、正式なSource受理、Hostの実行認可を代替しない。

## 補足　この作業領域に、まだ届いていない宣言がある

手順2〜4で読んだり書き足したりするこの作業領域（`reference/workspace`）には、**どのDataにも届いていない宣言**が残っています。手順を進める前に、あるいは終えたあとに、次の読み取り専用コマンドで確かめられます。

`go run ./cmd/tei recipes -workspace reference/workspace`

この読みは、Dataごとの導出の状態（`usable`など）、届かなかった宣言とその理由（`no-persistence`など）、そして**次に一つ書けば何が解消されるか**の提案（`rank`付き）を返します。手順0〜5は編集対象を規則（`*.tei.md`）に限っているため、この提案の宣言（Persistenceの対応など）を書くことは含みません。提案は**実行許可でも業務の優先順位でもなく**、この報告が読んだ範囲での被覆順です。実測（2026-12-11、規則v7）: この作業領域は未解決3件・提案2件・衝突2件を返し、rank 1 の提案（`customer.customer` の persistence）を一枚足すと、`order_entry` と `repair_intake` の二つのApplicationで同時に `customer.customer` が `usable` になります（構成 2→4・未解決 3→1）。記録は[手順書が使う Workspace で、一つの宣言が何を買うかの実測](../plan/evidence/RECIPES_JOURNEY_WORKSPACE_DELTA_2026-12-11/README.md)にあります。この補足は手順0〜5の本文・期待値・合格条件を変えません。

## まだできないこと

- 異なる属性集合を持つ**さらに別の**業務モデル。**列構成・主キー・Query入力が異なるモデルは通った**（`testdata/destination-order-change/alternate-model/`・`cmd/tei/destination_order_alternate_pg_case_test.go`・#5362）。
- 行を落とすQueryや宣言のない束縛から、一意性の「成立」を証明すること。取得範囲が確認できない場合は、理由を残して`undecided`にする。
- `tei recipes` の提案が名指す宣言（Persistenceの対応・効果の宣言など）を、手順書の五段階で書くこと。提案は「一つ書けば何が増えるか」を述べる読み取りであって、適用は別の担当（#5862）である。



