# `tei notebook` — 対話的なデータ処理と分析

`tei notebook` は、Markdown の `tei` フェンスで囲んだセルを上から順に実行し、
表・図・数式・DB の読み取りを 1 つのセッションに積み上げる入口です。試行錯誤を
その場で確かめ、最後に再現可能な成果物（HTML・XLSX・マニフェスト）へ昇格できます。

これは**アプリケーションを変更する権限を持たない試行面**です。Workspace を書き換えず、
DB は読み取り専用で開き、成果物の既存ファイルは上書きしません。正式なアプリへの
発展は、既存の `tei target`・`tei view`・アプリケーション宣言の経路で行います。

## すぐ試す

```bash
# セルを 1 つだけ実行する（記録したければ -record を足す）
tei notebook -eval 'x = 2 + 3 * 4; x'

# 文書を実行する（表・数値・図を標準出力へ）
tei notebook -file examples/notebook/orders.md

# 実行結果を 1 つの HTML と XLSX にし、再現用の成果物へまとめる
tei notebook -file examples/notebook/orders.md \
  -html report.html -xlsx data.xlsx -promote promoted

# DB を読む（SQLite のファイルか postgres:// DSN。読み取り専用）
tei notebook -db sales.db -eval 'rows = sql("SELECT region, amount FROM sales"); rows'
```

`tei shell` からも同じコマンドを実行できます（`tei shell` は dispatch 済みの
コマンドをそのまま子プロセスで走らせるため、notebook 専用の別入口は作りません）。

```text
tei> tei notebook -eval 'x = 6 * 7'
x = 42
```

## 文書の形

```markdown
# 売上

説明はそのまま HTML レポートへ残ります。

```tei
orders = load("orders.csv")
big = filter(orders, amount > 50)
by_region = summarize(orders, region, sum(amount) as revenue, count() as n)
by_region
chart(by_region, kind="bar", x="region", y="revenue", title="売上")
```
```

`tei` と `tei-notebook` 以外のフェンスは散文として扱い、実行しません。閉じない
フェンスはエラーです（残りを勝手にコード扱いしません）。

## セルの文法

セルは 1 行 1 文です。改行または `;` が文を区切ります（括弧と文字列の中では区切
りません）。`#` から行末までと、空行は無視します。

### 代入と表示

```
name = expression      # 値を束縛する。表示は "name = ..." の 1 行
expression             # 値を表示する（表は Markdown の表）
```

### 値と演算子

- 数値、`"text"` または `'text'`、`true` / `false`、`null`
- `+ - * / %`、比較 `== != < <= > >=`、論理 `&& || !`
- 型は暗黙変換しません。`1 + "1"` はエラー、`1 == "1"` は `false`、`null` は順序を
  持たないため `<` はエラーです。

### 列の参照

`filter`・`derive`・`summarize` の行スコープ内では、裸の名前がその行の列を指します。
行スコープ外では、裸の名前はセッションの束縛を指します。列名が識別子にならない
場合（空白・日本語・記号）は文字列で渡します。

### 関数

| 関数 | 意味 |
| --- | --- |
| `load(path)` | `.csv` / `.tsv` / `.json` / `.md` を 1 つの表として読む。相対パスはノートブックのディレクトリ基準で、その外は読めない |
| `sql(query)` | `-db` の 1 文だけの読み取りクエリ。`SELECT`/`WITH`/`EXPLAIN` 以外と複数文は拒否 |
| `cli(command, flag...)` | CLI が read-only として広告するコマンドを子プロセスで実行し、JSON 応答の行集合を表にする。許可外のコマンド・旗・書き込み旗は拒否 |
| `filter(t, predicate)` | predicate が `true` の行だけ残す。`null` や非真理はエラー |
| `select(t, col...)` | 列を選ぶ（列名は識別子か文字列） |
| `derive(t, name, expr)` | 行ごとに列を 1 つ足す |
| `sort(t, col[, "asc"\|"desc"])` | 並べ替える。`null` は常に最後 |
| `limit(t, n)` | 先頭 n 行 |
| `summarize(t, key..., agg as name...)` | グループ化と集約。グループ順は初出順 |
| `sum(t,col)` / `avg` / `minOf` / `maxOf` | 列の集約。値が無ければ `null` |
| `count(t)` / `distinctCount(t,col)` | 行数 / 非 null の異なる値の数 |
| `median(t,col)` / `variance(t,col)` / `stddev(t,col)` | 中央値 / 標本分散（n-1） / 標準偏差。値が無ければ null |
| `percentile(t,col,p)` / `correlation(t,xcol,ycol)` | 0〜100 の百分位（線形補間） / Pearson 相関（欠測は対ごとに除外） |
| `chart(t, kind=, x=, y=, series=, title=, width=, height=)` | `bar`・`line`・`pie`・`scatter` の SVG 図 |
| `abs` `round(x[,桁])` `floor` `ceil` `sqrt` `pow` `least` `greatest` | 数式 |
| `len` `concat` `upper` `lower` `trim` | 文字列 |
| `type(v)` / `isNull(v)` | 型名 / null 判定 |
| `expect(actual, expected[, label])` | 期待値と比較し、結果を記録する（不一致は終了コード 1） |
| `assert(truth[, label])` | 真理を要求する（不一致は終了コード 1） |
| `save(value, path)` | `.csv` / `.xlsx` / `.svg` / `.txt` へ書く。既存ファイルは上書きしない |

集約は `sum(amount) as revenue` のように結果名を必ず付けます。名前の無い
`sum(amount)` は、どの列が結果かを読み手が推測することになるため拒否します。

## 出力と成果物

| フラグ | 何をするか |
| --- | --- |
| `-json` | 実行記録を `tei.notebook/v1` として出す。表は列・行の値、図は SVG を保持 |
| `-html <path>` | 散文・セル・結果・図・検証結果を 1 つの HTML にする |
| `-app <path>` | 束縛した表から**単体で動く読み取り専用の分析アプリ**（HTML）を作る。表選択・絞り込み・列ソート・現在の表示の CSV ダウンロードを含み、外部資材を読まない |
| `-ipynb <path>` | 実行したセルを Jupyter nbformat 4 として書く。表は text/markdown、図は image/svg+xml |
| `-xlsx <path>` | 束縛した表を 1 つのワークブックにし、**表ごとに 1 ワークシート**にする。複数表なら `index` シートが題名と表名を示す。値は文字列セル（桁を落とさない） |
| `-pdf <path>` | 束縛した表を reportmedia の 1 つの PDF レポートにする。`-pdf-book` で表紙・目次、`-pdf-landscape` で横長、`-pdf-font <ttf>` で組み込み書体が運べない文字用のフォントを渡す |
| `-record <path>` | `-eval`・`-repl` で試したセルを Markdown ノートブックへ追記する（`-file` 併用は不可） |
| `-promote <dir>` | `notebook.md`・`notebook.ipynb`・`report.html`・`app.html`・`data.xlsx`・`manifest.json` を書く。空でないディレクトリは拒否 |
| `-repl` | ファイル／`-eval` の後に標準入力からセルを読む。空行がセルの終わり、`:quit` で終了 |
| `-keep-going` | 失敗したセルの後も続ける（それでも終了コードは 2） |
| `-title <text>` | レポート題名。省略時は文書の最初の `# ` |

`-promote` の `manifest.json` は、実行したセル、束縛の digest、検証結果、
書き出したファイルの sha256 を持ちます。セルが `load` したデータファイルは
昇格先へ同じ相対名で複製されるので、`notebook.md`・`notebook.ipynb` はそのまま
再実行できます。失敗した実行は昇格を拒否します（失敗を見たいときは `-html`）。
DB の接続先は記録しません（資格情報を成果物へ持ち出さないため）。
`nextSteps` は再生コマンドと、正式アプリへの引渡し（TEI Workspace に表と操作を
宣言して `tei target` で生成する）を文章で示します。notebook 自身は Workspace を
書きません。

## 分析アプリ（`-app`）

`-app <path>` は、束縛した表を埋め込んだ 1 枚の HTML を作ります。表の選択、
全セルへの部分一致絞り込み、列見出しのクリックによるソート、現在の表示の CSV
ダウンロードができます。図も同じページに埋め込みます。外部の CSS・JS・フォントを
読まないので、ファイルを渡すだけでオフラインで開けます。

これは Excel の代替になる**読み取り専用のビュー**であり、TEI のアプリケーション
宣言ではありません。データを書き換えず、ページ自身もファイルを書きません。
正式な TEI アプリへ進める場合は、`manifest.json` の `nextSteps` に従い、表と操作を
Workspace に宣言して `tei target` で生成します。

終了コードは 0=成功かつ検証成功、1=検証の不一致、2=入力・式・書き出しの失敗です。

## Jupyter と対話

`-file` は `.ipynb` も受けます。`code` セルが `tei` セルとして実行され、
`markdown` セルは散文です。`-ipynb` は実行結果を nbformat 4.5 として書き、
表は `text/markdown`、図は `image/svg+xml`、失敗セルは `error` 出力になります。
書き出した `.ipynb` の `load("orders.csv")` は**そのファイルの隣**を探すので、
データも同じ場所に置くか `-promote` を使ってください。
`nPDF は reportmedia の契約に従い、組み込み書体（Helvetica/WinAnsi）が運べない文字を
置換せず拒否します。日本語を含む表は `-pdf-font` に利用条件を満たす TrueType を
渡してください。図（SVG）は PDF 文書の契約にまだ含まれないため描かれません。

`-repl` はファイルや `-eval` の後に、標準入力から追加のセルを読みます。空行が
セルの終わりで、バインドはセル間で保持されます。`:quit` で終了、`:help` で
短い案内を出します。失敗したセルは報告して次のセルへ進み、終了コードは 2 です。

```text
$ tei notebook -repl
x = 2

y = x + 1

y

:quit
x = 2
y = 3
3
```

## CLI の読み取り専用コマンドを表にする
`cli()` は、`tei commands` が read-only として広告するコマンドのうち、
JSON 封筒を返し、書き込み旗を持たず、subcommand を持たないものだけを実行します。
旗はそのコマンドが宣言した集合に限り、位置引数は拒否します。子プロセスの stdout は
16 MiB・60 秒で打ち切ります。

```tei
rows = cli("model catalog", "-workspace", "reference/workspace")
kind = summarize(rows, "subject.kind", count() as n)
kind
```

応答の形は、`columns` と `rows`、オブジェクトの `rows`、オブジェクト配列
（`entries`）を受理します。入れ子のオブジェクトは `subject.kind` のような
ドット列へ 2 段まで展開し、それ以上は JSON 文字列として残します。ドットを含む
列名は文字列で渡します（`summarize(rows, "subject.kind", count() as n)`）。
行集合が無い応答はエラーです（空の表を返しません）。

## セッションの境界

- `-eval` を複数渡すと 1 つのセッションで順に実行します。別のプロセス呼び出しへ
  変数を引き継ぎません。続きは `-record` で文書にし、`-file` で再開します。
- SQLite は `mode=ro`、PostgreSQL は読み取り専用トランザクションで開きます。
- `sql()` の数値演算は試作の float64 です。整数型から数値への取込みは ±(2^53−1) の範囲に限定し、数値文字列から変換した十進値が最短十進表記への往復で変わる場合は表全体を拒否します（変換検査の文字列上限512バイト、指数の絶対値上限1024）。ドライバが返す非有限の浮動小数（NaN、正負の無限大）も表全体を拒否します。数値として解釈できない文字列を保持する既存挙動は変えません。元の数値を保持したい場合は SQL で明示的に TEXT として取得してください。元DBの浮動小数やSQLiteの型変換で既に失われた精度、演算・集計の十進精度は保証しません。
- `sql()` の試作上限は1回あたり接続・取得を含む60秒と100,000行です。超過時はエラーとし、途中までの表を返しません。SQL側で取得範囲を絞ってください。行上限はDB側の処理量や単一セルのサイズ、セッション全体のメモリ使用量を保証するものではありません。
- `load`/`save` はノートブックのディレクトリ（`-eval` だけならカレント）の外へ出られません。
  `..`・絶対パス・外を指す symlink は拒否します。外のデータを読みたいときは、
  そのデータをノートブックのディレクトリへ置いてください。
- `save` と `-html`/`-xlsx`/`-promote` は既存ファイルを上書きしません。`-record`
  だけは追記です。
- GUI のセル実行とノートブックからの Workspace 更新は未実装です。

## 制約と次の増分

このセルの文法は TEI のアプリケーション DSL ではありません。列スコープ・集約・
null の扱いは `reference/tei-dsl-surface`（P0-4）が定める意味に合わせていますが、
語彙を二重に持たないよう、将来は同じ述語・集約の実装へ下ろす必要があります。
未実装の増分は `plan/design/NOTEBOOK_INTERACTIVE_DATA_PROCESSING_2026-12.md` の
「次の作業」に列挙しています。
