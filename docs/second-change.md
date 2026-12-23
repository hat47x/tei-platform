既存の規則とその例を書き換える二回目以降の変更を、初回と同じ五つの確かめで通す手順である。
[初回の手順](first-change.md)が終わった作業領域を入力にする。既存規則の書換えは、初回の追加とは別の受入として確かめる（[いま進めること](../plan/NOW.md)）。

書き換える題材は、初回で追加した`sales.order_line.unit_price_positive`（単価は正）である。これを「単価は負でない」へ書き換え、単価0の明細の答えを`not-satisfied`から`satisfied`へ変える。

この手順も、運用手順書として読める形に写してある（[second-change.ops.md](../testdata/operations-manual/destination-order-change/second-change.ops.md)）。`tei operations-manual` は初回の変更を終えた状態と二回目の変更を終えた状態をそれぞれ比べ、未解決になる規則が入れ替わることを示す（[読み方](operations-manual.md)）。写しは読取り専用の知識資産であり、**この手順と実行可能な試験が安全な正本**である。

## この手順が前提とするもの

- [初回の手順](first-change.md)の0〜4を終えた作業領域（`TEI_FIRST_WORKSPACE`に位置を入れておく）。そこには、初回で追加した`semantic/sales/unit-price.tei.md`と、Applicationの登録行がある。
- [初回の手順](first-change.md)と同じ「用意するもの」（`./tei`（[getting-started.md](getting-started.md)の手順でビルドしたCLI）、実PostgreSQL、DSN）。DB接続の秘密は環境変数から読み、作業領域へ書かない。

**この手順を初回とは別のシェル（別プロセス）で始める場合は、初回で使った同じ作業領域の絶対パスを `TEI_FIRST_WORKSPACE` に、同じ検証用DBの接続先を `TEI_VIEW_PG_DSN` に設定し直す。** 両方とも前のプロセスから引き継がれない。写しの直下に `tei.workspace.yaml` があること、初回で追加した `semantic/sales/unit-price.tei.md` とApplicationの登録行があることを確かめる。無い場合は、初回の変更が終わっていない写しを見ているか、新しい写しを作ってしまっている。**この段階で新しい写しを作らない**（作り直すと初回の追加が失われ、この手順の前提が満たされない）。再設定の詳しい手順は[初回の手順](first-change.md)の手順1・手順2の注記にある。

書き換えで触るファイルは3つである。すべて**既存のSourceの書換え**であり、新しいファイルは作らない。

| ファイル | 変更 |
| --- | --- |
| `semantic/sales/unit-price.tei.md` | 規則と例の差し替え（正→負でない。例の0の答えも書き換える） |
| `applications/order-entry/application.tei` | 登録行の書き換え（`uses validation`の行を1行だけ書き換える） |
| `tei.workspace.yaml` | 実装の選択を1行ずつ追記（`implementations:`の末尾） |

参照用の作業領域には言語宣言がある。初回は規則の文書とApplicationの2ファイルを変更し、今回はその2ファイルに加え、非負演算子の実装を選ぶために `tei.workspace.yaml` も変更する（言語宣言の追記ではなく、実装の選択の追記である）。**言語宣言が無い作業領域を扱う場合だけ、`tei.workspace.yaml` の末尾へ `languages:` 節を追記する。既にあれば触らない。**

変更前に単価を使う規則を探すなら、初回を終えた作業領域で `./tei source-index -workspace "$TEI_FIRST_WORKSPACE" -subject-kind semantic-attribute -subject-id sales.order_line.unit_price` を実行する。
`result.references` の `definition` は項目の定義、`usage` は規則で使っている位置を示す。この例では `semantic/sales/unit-price.tei.md` の9行目が該当し、手順1の後に同じ照会をすると15行目を指す。場所の確認は読取り専用であり、他に直す箇所がないことや、一括改名できることは意味しない。

## 1. 規則と例を書き換える

次のシェルブロックは、初回手順で作った使い捨ての作業領域に対する再現用です。規則文書を例のファイル全体で置き換えるため、独自の規則やメモを書き足した文書には使わないでください。通常の案件では、エディターで上の3箇所（規則と例、Applicationの利用登録、manifestの既存`implementations:`節）だけを変更し、Gitの差分を確認してから手順2・3へ進みます。manifestの末尾への追記は、この例では`implementations:`が最後にあるため成立します。**追記するのは `operator:` と `use:` の2行である**（1行目だけを足すと、実装の選択が揃わない）。

**WindowsのPowerShellには `grep`・`awk`・`cp`・`mv`・`[ -L ]` が無い。** POSIXブロックはPowerShell構文へ置き換えてよい（WSLは必須ではない）。手順1の写しの作り方と、書き込みできないTEMPの扱いは[初回の手順](first-change.md)の「用意するもの」と手順1にある。**日本語のリテラルを含むスクリプトをファイルに書くときは、UTF-8でBOM付きとして保存する**（PowerShell 5.1はBOM無しのUTF-8をANSIとして読み、記号や括弧の位置で構文エラーになる）。BOMを避けたい場合は、置換の対象と検査をASCIIだけで書く。

```bash
(
  ws="${TEI_FIRST_WORKSPACE:?初回手順で作った作業領域の位置をTEI_FIRST_WORKSPACEに入れておくこと}"
  application="$ws/applications/order-entry/application.tei"
  settings="$ws/tei.workspace.yaml"
  rule="$ws/semantic/sales/unit-price.tei.md"

  if [ -L "$ws" ]; then
    printf '作業領域の入口がシンボリックリンクです。新しい作業領域を使ってください。\n' >&2
    exit 1
  fi
  for dir in "$ws/applications" "$ws/applications/order-entry" \
             "$ws/semantic" "$ws/semantic/sales"; do
    if [ ! -d "$dir" ] || [ -L "$dir" ]; then
      printf '作業領域の所在を確かめられません。初回手順で作った作業領域を使ってください。\n' >&2
      exit 1
    fi
  done
  for file in "$application" "$settings" "$rule"; do
    if [ ! -f "$file" ] || [ ! -r "$file" ] || [ -L "$file" ]; then
      printf '書き換える対象のファイルを確かめられません。初回手順を終えた作業領域を使ってください。\n' >&2
      exit 1
    fi
  done
  # 書き換え済みの作業領域は、ここで止まる。同じ書き換えを繰り返さない。
  # 「規則が無い」より先に見るのは、書き換え済みの作業領域にこそ
  # 「初回の規則が無い」からである。診断を先に、正しい方へ向ける。
  if grep -q 'operator sales.non_negative:' "$rule" || grep -q 'operator: sales.non_negative' "$settings"; then
    printf 'この作業領域はすでに書き換えられています。書き換えを繰り返しません。\n' >&2
    exit 1
  fi
  # 書き換えの対象は、初回が追加した規則である。無ければ初回からやり直す。
  if ! grep -q 'rule sales.order_line.unit_price_positive:' "$rule"; then
    printf '初回手順で追加した規則がありません。先に初回の手順を終えてください。\n' >&2
    exit 1
  fi
  for staged in "$application.second-next" "$settings.second-next" "$rule.second-next"; do
    if [ -e "$staged" ] || [ -L "$staged" ]; then
      printf '作業途中のファイルが残っています。取り除いてからやり直してください。\n' >&2
      exit 1
    fi
  done
  trap 'rm -f "$application.second-next" "$settings.second-next" "$rule.second-next"' 0
  # 3つの変更を、まず作業途中のファイルに写す。このコマンドはリポジトリの
  # 根で実行する（testdataの経路を基準にする）。どれかが失敗したら、
  # 作業領域は書き換え前のまま止まる。
  cp testdata/destination-order-change/edit/rewrite-unit-price.tei.md "$rule.second-next" || exit 1
  # Applicationの登録行を、正確に1行だけ書き換える。0件や2件では書き換えない。
  awk '{
    if ($0 == "    uses validation sales.order_line.unit_price_positive") {
      print "    uses validation sales.order_line.unit_price_non_negative"
      found++
    } else {
      print
    }
  } END {
    if (found != 1) {
      printf "書き換える登録行が%d件でした。1件でなければApplicationは変更しません。\n", found > "/dev/stderr"
      exit 1
    }
  }' "$application" > "$application.second-next" || exit 1
  # 実装の選択を、manifestのimplementationsの末尾へ足す。規則の意味は宣言に、
  # 実装の選択は作業領域に書く（examples/stock-ledgerと同じ分担）。
  cp "$settings" "$settings.second-next" || exit 1
  printf '  - operator: sales.non_negative\n    use: tei.number.non-negative\n' >> "$settings.second-next" || exit 1
  # 全部そろってから、3つを入れ替える。失敗後の置換は行わない。
  if ! mv "$application.second-next" "$application" ||
     ! mv "$settings.second-next" "$settings" ||
     ! mv "$rule.second-next" "$rule"; then
    printf 'ファイルの入れ替えに失敗しました。一部が書き換わっている可能性があります。手順2へ進まず、新しい作業領域で初回手順1〜4からやり直してください。\n' >&2
    exit 1
  fi
)
```

差し替えた設計文書は、規則1行と例の表でできている。

````markdown
```tei
namespace sales

operator sales.non_negative:
  takes value: number

rule sales.order_line.unit_price_non_negative:
  sales.order_line.unit_price is sales.non_negative
```

<!-- tei: example of sales.order_line -->
| unitPrice | sales.order_line.unit_price_non_negative |
| --- | --- |
| 100 | satisfied |
| 0 | satisfied |
| -15 | not-satisfied |
````

正→負でないは、種別の言葉の書き換えでは表せない。`positive`という種別は「0より大きい」であり、「0以上」の種別は出荷していない。0を許す規則は、**Operatorの宣言と実装の選択**で表す。例の表は0の答えを`satisfied`へ書き換え、負の行を`not-satisfied`として加える。例が古いままだと、`tei validate`が規則と例の食い違いを診断する。

書き換えは3つの変更をすべて`.second-next`に写してから入れ替える。入れ替えの準備中に失敗した場合（Applicationの登録行が0件・2件など）は、元の3ファイルを変更しない。入れ替えが始まってから失敗した場合は、**一部だけ書き換わっている可能性がある**。その場で停止してエラーを返すが、既に入れ替えたファイルは元に戻さない。手順2へ進まず、初回手順1〜4で新しい作業領域を用意してからやり直す（同じ検証用DBを使い、手順0を繰り返さない）。`.second-next`は通常の終了時に後片付けする（`trap`）。書き換え済みの作業領域は、この手順が上書きしない。

## 2. 検査する

```bash
./tei validate -workspace "$TEI_FIRST_WORKSPACE"
```

`ok`で終わる。規則と例、実装の選択が食い違っていれば、ここで止まる。**`ok`より前に警告が出ても合格である。** 警告は終了コード0で、参照用の作業領域に残る`DATABASE_RELEASE_CONTRACT_NOT_CURRENT`などの警告は、この書換えの失敗を意味しない。食い違いは`RULE_EXAMPLE_MISMATCH`のようなエラーとして止まる。

## 3. 書き換え後の答えを読み直す

```bash
./tei view -workspace "$TEI_FIRST_WORKSPACE" -application order_entry \
  -pattern order_entry.order_lines -environment development \
  -input order_id=1001 -format json
```

初回の手順の読み直しと同じコマンドを、書き換え後の作業領域でそのまま実行する。単価0の明細（`key` 3、`key`は`result.rows`の明細主キー`sales.order_line.order_line_id`）が、`sales.order_line.unit_price_non_negative`として`satisfied`になる。規則の名前が変わったので、答えの鍵も`unit_price_positive`から`unit_price_non_negative`に変わる。**古い鍵の答えが残っていれば、それは古い規則がまだ使われているということである。**

同じことをSource側でも確かめられる。書き換え後の作業領域で `./tei source-index -workspace "$TEI_FIRST_WORKSPACE" -subject-kind semantic-validation -subject-id sales.order_line.unit_price_positive` は `SUBJECT_NOT_FOUND` で終わり、古い規則がもう存在しないことを述べる。新しいID `sales.order_line.unit_price_non_negative` を渡すと `semantic/sales/unit-price.tei.md` を指し、その規則を書いた行（14行目、`rule sales.order_line.unit_price_non_negative:` の行）を返す。答えの鍵とSourceの両方で、書き換えが着いたことを確かめられる。

書き換え後の全体の答えは、[`testdata/destination-order-change/expected-rewrite-after.json`](../testdata/destination-order-change/README.md)にある。初回の`expected-after.json`と並べて読むと、変わったのは単価の規則の名前と、単価0の明細1行の答えだけである。数量の規則と明細番号の規則は、この書き換えでは触れていないので答えも変わらない。

## 4. Webの画面で同じ答えを見る

初回のサーバーが動いていれば Ctrl+C で止める。書き換えた作業領域からアプリを作り直す。初回と同じ読取りと数量の規則を使い、単価の規則だけを `unit_price_non_negative` に替える。認証のない検証用画面なので、検証用DBとループバックの待受先を使う。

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
    -rule sales.order_line.unit_price_non_negative > "$work/build.json" || { cat "$work/build.json" >&2; exit 1; }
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

初回の[手順5](first-change.md#5-webの画面で同じ答えを見る)と同様に、起動した端末の `serving on` のアドレスとアプリが動き続けていることを確かめる。エラーで終了したらブラウザを開かない。ポートを変更する場合は、上のコードブロック内の `TEI_TARGET_ADDR` と以下の URL を合わせる。**前の試行のアプリが同じポートに残っている場合の確認と停止は、初回の[手順5のWindowsの注意](first-change.md#5-webの画面で同じ答えを見る)にある。** 自分が起動したものでないプロセスは止めない。

[受注1001](http://127.0.0.1:8080/?order_id=1001) を開き、単価の列の判定見出しが `sales.order_line.unit_price_non_negative` になったことを確認する。単価0の行は `satisfied` に変わり、数量0の行の数量判定は `not-satisfied` のままになる。[受注1002](http://127.0.0.1:8080/?order_id=1002) は2行とも両規則が成立し、[受注1003](http://127.0.0.1:8080/?order_id=1003) は `No rows.` になる。行番号は表示位置を表す。主キーは手順3の結果で確認する。

受入記録を残す場合は、アプリを止める前に、手順4の起動時に表示される「受入記録の保存先」と「受入記録の元」を使って[初回の記録ブロック](first-change.md#初回利用者による完走の受入)を実行する。規則を書き換えて生成し直したため、初回の記録とは別の試行として残す。

確認後は Ctrl+C で止める。`$work` と一時ディレクトリは削除されるが、「受入記録の保存先」は残る。初回と同様に生成物のダイジェストを照合し、生成記録にコミットは含めない。

**Windowsで実行する場合**は、初回の手順5に書いた二点の注意がそのまま当てはまる（生成される実行ファイルに `.exe` が付かないこと、`-build` が使う一時ディレクトリの書込み許可）。正本は[初回の手順5](first-change.md#5-webの画面で同じ答えを見る)に置き、ここには複製しない。

## 補足　書き換え後の参照フォームを試す

生成した画面とは別に、認証を含む参照フォームでも判定を確かめられる。

```bash
export TEI_WEB_READ_PG_DSN="$TEI_VIEW_PG_DSN"
go run ./tools/reference-first-web-target \
  -serve-read-from-db \
  -workspace "$TEI_FIRST_WORKSPACE" -application order_entry \
  -baseline-id B -baseline-revision "$(git rev-parse HEAD)" \
  -target-revision "$(git rev-parse HEAD)" \
  -listen 127.0.0.1:8080
```

初回の補足と同じ参照フォームに、**書き換え後の作業領域**を渡す。ブラウザで `http://127.0.0.1:8080/custom-submit` を開き、初回と同じ値（`Login ID`は`legacy-order-editor`、`Credential`は`editor-secret`、`Browse from`は`2026-09-01T00:00:00Z`、`Selected row`は`0`）を入れて送信する。明細の行ごとの答えが書き換え後のものになり、単価0の明細も`satisfied`と表示される。`Selected row`を`1`（受注1002）にすると、単価の規則の名前が書き換わっていること以外、初回の画面と同じ答えになる。

作業領域に検査エラーがあれば、起動の診断を表示して `WORKSPACE_INVALID` で止まる。画面の`completed`やHTTP 200を、DBへの確定の証拠と解釈しない（初回の手順と同じ）。

## 初回追加と書き換えを混同しない

| 問い | 初回（[first-change](first-change.md)） | この手順（書き換え） |
| --- | --- | --- |
| 作業の種類 | 新しい規則と例の**追加** | 既存の規則と例の**書換え** |
| 触るファイル | 2つ（規則の文書とApplication） | 3つ（左の2つと実装の選択） |
| 答えの変わり方 | 答えの**鍵が増える** | 答えの**鍵が書き変わり**、1行の答えが変わる |
| 確かめ方 | `expected-before.json`／`expected-after.json` | `expected-after.json`（出発点）／`expected-rewrite-after.json` |

初回の追加を、書き換えの代わりに使わない。既存規則の値だけを書き換える試験を初回追加の代わりにしないのは[初回の手順](first-change.md)と同じで、逆に、この手順の書き換えを初回の追加として数えない。**二つの作業量を混ぜない**——比較は[#2018](https://github.com/hat47x/tei-platform/issues/2018)が、初回と二回目以降を分けて受け取る。

この手順が確かめるのは、書き換えが規則・例・実装の選択・Applicationの登録に正しく届き、CLIと生成画面が書き換え後の答えを返すことまでである。**0を許すという業務上の判断が正しいか（Ownerの意味の受理）は、この手順が確かめない。** 例の`0 | satisfied`は実装との照合であり、業務の受け取りを決めるものではない。

## まだできないこと

- 既存規則の書換えを、複数の規則へ一度に適用する手順。この手順は1件だけを書き換える。
- 答えの鍵が変わる変更の移行（旧鍵を読んでいる利用者の案内）。鍵の書き換わりは表示するが、移行の手順は持たない。
- 実装の選択を変えずに種別だけを書き換える経路。0を許す規則には、この手順のとおりOperatorの宣言と実装の選択が要る。
- Ownerによる業務意味の受理、正式なBuild Intent・依存閉包の検収。
