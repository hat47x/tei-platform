既存の規則とその例を書き換える二回目以降の変更を、初回と同じ五つの確かめで通す手順である。
[初回の手順](first-change.md)が終わった作業領域を入力にする。既存規則の書換えは、初回の追加とは別の受入として確かめる（[いま進めること](../plan/NOW.md)）。

書き換える題材は、初回で追加した`sales.order_line.unit_price_positive`（単価は正）である。これを「単価は負でない」へ書き換え、単価0の明細の答えを`not-satisfied`から`satisfied`へ変える。

## この手順が前提とするもの

- [初回の手順](first-change.md)の0〜4を終えた作業領域（`TEI_FIRST_WORKSPACE`に位置を入れておく）。そこには、初回で追加した`semantic/sales/unit-price.tei.md`と、Applicationの登録行がある。
- [初回の手順](first-change.md)と同じ「用意するもの」（`./tei`、実PostgreSQL、DSN）。DB接続の秘密は環境変数から読み、作業領域へ書かない。

書き換えで触るファイルは3つである。すべて**既存のSourceの書換え**であり、新しいファイルは作らない。

| ファイル | 変更 |
| --- | --- |
| `semantic/sales/unit-price.tei.md` | 規則と例の差し替え（正→負でない。例の0の答えも書き換える） |
| `applications/order-entry/application.tei` | 登録行の書き換え（`uses validation`の行を1行だけ書き換える） |
| `tei.workspace.yaml` | 実装の選択を1行ずつ追記（`implementations:`の末尾） |

初回は言語宣言を足したが、二回目では既に登録済みなので触らない。この3つは、初回の3ファイルと**別の受入として**数える。

## 1. 規則と例を書き換える

次のシェルブロックは、初回手順で作った使い捨ての作業領域に対する再現用です。規則文書を例のファイル全体で置き換えるため、独自の規則やメモを書き足した文書には使わないでください。通常の案件では、エディターで上の3箇所（規則と例、Applicationの利用登録、manifestの既存`implementations:`節）だけを変更し、Gitの差分を確認してから手順2・3へ進みます。manifestの末尾への追記は、この例では`implementations:`が最後にあるため成立します。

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

`ok`で終わる。規則と例、実装の選択が食い違っていれば、ここで止まる。

## 3. 書き換え後の答えを読み直す

```bash
./tei view -workspace "$TEI_FIRST_WORKSPACE" -application order_entry \
  -pattern order_entry.order_lines -environment development \
  -input order_id=1001 -format json
```

初回の手順の読み直しと同じコマンドを、書き換え後の作業領域でそのまま実行する。単価0の明細（`key` 3）が、`sales.order_line.unit_price_non_negative`として`satisfied`になる。規則の名前が変わったので、答えの鍵も`unit_price_positive`から`unit_price_non_negative`に変わる。**古い鍵の答えが残っていれば、それは古い規則がまだ使われているということである。**

書き換え後の全体の答えは、[`testdata/destination-order-change/expected-rewrite-after.json`](../testdata/destination-order-change/README.md)にある。初回の`expected-after.json`と並べて読むと、変わったのは単価の規則の名前と、単価0の明細1行の答えだけである。数量の規則と明細番号の規則は、この書き換えでは触れていないので答えも変わらない。

## 4. Webの画面で同じ答えを見る

```bash
export TEI_WEB_READ_PG_DSN="$TEI_VIEW_PG_DSN"
go run ./tools/reference-first-web-target \
  -serve-read-from-db \
  -workspace "$TEI_FIRST_WORKSPACE" -application order_entry \
  -baseline-id B -baseline-revision "$(git rev-parse HEAD)" \
  -target-revision "$(git rev-parse HEAD)" \
  -listen 127.0.0.1:8080
```

初回の手順の画面と同じ出荷Webに、**書き換え後の作業領域**を渡す。ブラウザで `http://127.0.0.1:8080/custom-submit` を開き、初回と同じ値（`Login ID`は`legacy-order-editor`、`Credential`は`editor-secret`、`Browse from`は`2026-09-01T00:00:00Z`、`Selected row`は`0`）を入れて送信する。明細の行ごとの答えが書き換え後のものになり、単価0の明細も`satisfied`と表示される。`Selected row`を`1`（受注1002）にすると、単価の規則の名前が書き換わっていること以外、初回の画面と同じ答えになる。

作業領域に検査エラーがあれば、起動の診断を表示して `WORKSPACE_INVALID` で止まる。画面の`completed`やHTTP 200を、DBへの確定の証拠と解釈しない（初回の手順と同じ）。

## 初回追加と書き換えを混同しない

| 問い | 初回（[first-change](first-change.md)） | この手順（書き換え） |
| --- | --- | --- |
| 作業の種類 | 新しい規則と例の**追加** | 既存の規則と例の**書換え** |
| 触るファイル | 3つ（言語宣言を含む。言語は初回で足す） | 3つ（言語宣言は触らない） |
| 答えの変わり方 | 答えの**鍵が増える** | 答えの**鍵が書き変わり**、1行の答えが変わる |
| 確かめ方 | `expected-before.json`／`expected-after.json` | `expected-after.json`（出発点）／`expected-rewrite-after.json` |

初回の追加を、書き換えの代わりに使わない。既存規則の値だけを書き換える試験を初回追加の代わりにしないのは[初回の手順](first-change.md)と同じで、逆に、この手順の書き換えを初回の追加として数えない。**二つの作業量を混ぜない**——比較は[#2018](https://github.com/hat47x/tei-platform/issues/2018)が、初回と二回目以降を分けて受け取る。

この手順が確かめるのは、書き換えが規則・例・実装の選択・Applicationの登録に正しく届き、CLIと出荷Webが書き換え後の答えを返すことまでである。**0を許すという業務上の判断が正しいか（Ownerの意味の受理）は、この手順が確かめない。** 例の`0 | satisfied`は実装との照合であり、業務の受け取りを決めるものではない。

## まだできないこと

- 既存規則の書換えを、複数の規則へ一度に適用する手順。この手順は1件だけを書き換える。
- 答えの鍵が変わる変更の移行（旧鍵を読んでいる利用者の案内）。鍵の書き換わりは表示するが、移行の手順は持たない。
- 実装の選択を変えずに種別だけを書き換える経路。0を許す規則には、この手順のとおりOperatorの宣言と実装の選択が要る。
- Ownerによる業務意味の受理、正式なBuild Intent・依存閉包の検収。
