# `tei notebook` — 対話的データ処理・分析・Excel代替の試行面（2026-12）

## 1. 何を足したか

`tei notebook` を足した。Markdown の `tei` フェンスを 1 セルとして上から実行し、
1 つのセッションに表・数値・図・DB の読み取りを積み上げる。セルは代入・表変換
（filter/select/derive/sort/limit/summarize）・集約・数式・SVG 図・検証・書き出しを
行える。結果はテキスト、`tei.notebook/v1` の JSON、HTML、XLSX、再現用マニフェスト
として取り出せる。

これは**アプリケーションを変更しない試行面**である。Workspace を書かず、DB は
読み取り専用で開き、既存成果物を上書きしない。試行から正式なアプリへの発展は、
既存のアプリケーション宣言・`tei target`・`tei view` の経路が担う。notebook は
その前段の「確かめる」だけを持つ。

## 2. 決めたこと

### 2.1 セルは 1 つの小さな式言語で、アプリ DSL ではない

セルの文法は `internal/notebook` の閉じた語彙である。新しい関数を足すにはコードを
足す必要があり、セルから任意のコマンドやプラグインを呼ぶ経路は無い。これは
「ノートブックが第二の意味の正本になる」ことを避けるための境界で、P0-4 の
`reference/tei-dsl-surface` が定める行スコープ・集約・null の意味に合わせている。

型は暗黙変換しない。`1 + "1"` はエラー、`1 == "1"` は false、null は順序を持たない。
SQL の三値論理を持たない代わりに、行述語が null を返したらエラーにする。空の
集約は 0 ではなく null（「値が無い」と「0 だった」を混ぜない）。グループ順は
初出順で、数値 1 と文字列 "1" は別のキーとして扱う。

科学計算向けに、中央値・標本分散（n-1）・標準偏差・百分位（0〜100、線形補間）・
Pearson 相関を持つ。分散は値が 1 つなら null（広がりが定義されない）、相関は
欠測を対ごとに除き、どちらかの列が定数なら null を返す。どれも非数値の非 null を
黙って捨てずエラーにする。

### 2.2 読み取り専用の境界

- SQLite は DSN `file:<path>?mode=ro` で開く。
- PostgreSQL は 1 クエリごとに読み取り専用トランザクションを張る。
- 文は `SELECT`/`WITH`/`EXPLAIN` のみ、かつ 1 文だけ。字句検査で拒否する。
- `load`/`save` はノートブックのディレクトリ基準。`..` を特別扱いせず OS の
  パス解決に委ねるが、書き出しは既存ファイルを拒否する。

### 2.3 Excel は既存の reportmedia に下ろす

XLSX は `internal/reportmedia` の medium-neutral Document と XLSX renderer を使う。
セル値を文字列セルとして書くのは、小数の桁を表計算ソフトの保存で失わないため。
null は `reportmedia.Null()` として `(null)` に描く。notebook は複数表を
**1 表 1 ワークシート**へ下ろすために `reportmedia.XLSXWorkbook` を足した
（単一 document の既存 `XLSX` はバイトを変えない）。複数表のときは `index`
シートが題名と表名を示す。40 行超の表は印刷時の改ページを宣言し、列見出しは
印刷タイトルとして繰り返す。独自の XLSX writer を足していないので、帳票側と
同じ値を同じ描画で出す。シート名は Excel の規則（31 文字・禁止文字・大文字小文字
を無視した一意性）で正規化する。

### 2.4 試行から成果物への連続

- `-record`: `-eval` のセルを Markdown ノートブックへ追記する。試行を文書にする。
- `-promote <dir>`: `notebook.md`、`notebook.ipynb`、`report.html`、`app.html`、`data.xlsx`（表があれば）、
  `manifest.json` を書く。マニフェストはセル、束縛の digest、検証結果、各ファイルの
  sha256 を持つ。DB の接続先は書かない（資格情報を成果物へ出さない）。`nextSteps` は
  再生コマンドと、正式アプリへの引渡し（TEI Workspace に表と操作を宣言し `tei target`
  で生成する）を文章で示す。notebook 自身は Workspace を書かない。
- `-app <path>`: 束縛した表を埋め込んだ 1 枚の HTML を作る。表選択・絞り込み・列ソート・
  現在の表示の CSV ダウンロード・図の埋め込みを持ち、外部資材を読まない。これは
  Excel 代替の読み取り専用ビューであり、TEI のアプリケーション宣言ではない。
- どの書き出しも既存パスを上書きしない。`-record` だけは追記が目的なので例外。

### 2.5 Jupyter と対話

ノートブックは持ち出せて初めて試行の役に立つので、Markdown と nbformat 4.5 を
同じセルの二つの描画として扱う。`-file` は `.ipynb` を受け、`code` セルだけを
実行する。`-ipynb` は散文・コード・表・図・失敗を保持して書き戻す。
`-repl` は同じセッションへ標準入力からセルを足す。空行がセルの終わりで、
失敗しても次のセルへ進む（人が打ち直せる）。`-record` はその対話を文書にする。


### 2.6 CLI の読み取り専用コマンドを表にする
`cli(command, flag...)` は、CLI が既に広告する read-only・JSON 封筒・書き込み旗
なし・subcommand なしのコマンドだけを子プロセスで実行する。旗は宣言済み集合に
限り、位置引数は拒否し、stdout は 16 MiB・60 秒で打ち切る。notebook 側は
実行を決めず、CLI 入口が渡す runner を呼ぶだけである。応答は `columns`/`rows`、
オブジェクトの `rows`、オブジェクト配列（`entries`）を受理し、最大の行集合を
選ぶ。入れ子は `subject.kind` へ 2 段まで展開する。これで `tei model catalog` の
ような既存の読み取りを、セル内の表として集約・図示できる。


### 2.7 Shell と CLI の入口を増やさない

`tei shell` は dispatch 済みコマンドをそのまま子プロセスで実行するため、
`tei notebook ...` は shell から追加実装なしで動く。実際に
`tei shell -script` で `tei notebook -eval 'x = 6 * 7'` を実行し、`x = 42` と
replay 可能な history を確認した。notebook 専用の二つ目のシェルは作っていない。

## 3. 実装

| ファイル | 役割 |
| --- | --- |
| `internal/notebook/value.go` | 型付き Value、Table、検証、digest |
| `internal/notebook/loader.go` | CSV/TSV/JSON/Markdown 表の読み取り、BOM、型推論 |
| `internal/notebook/expr.go` | 字句解析と再帰下降パーサ（優先順位・文字列・名前付き引数） |
| `internal/notebook/eval.go` | 評価、スコープ、表変換、集約、数式、検証、save |
| `internal/notebook/session.go` | 文分割、代入、実行、Assertion、出力整形 |
| `internal/notebook/sql.go` | SQLite/PostgreSQL の読み取り専用クエリ |
| `internal/notebook/notebook.go` | Markdown フェンスの解析 |
| `internal/notebook/html.go` | 散文・セル・表・図・検証の HTML 描画 |
| `internal/notebook/export.go` | reportmedia 経由の XLSX、CSV、no-clobber 書き込み |
| `internal/notebook/ipynb.go` | nbformat 4.5 の読み書き（source の 2 形式、表は text/markdown、図は SVG、失敗は error 出力） |
| `internal/notebook/app.go` | 束縛した表と図を埋め込む読み取り専用の単体分析アプリ（外部資材なし） |
| `internal/notebook/cli_table.go` | `cli()` と CLI JSON から行集合を抽出する処理 |
| `internal/notebook/dsl_reference.go` | notebook の比較述語を `reference/tei-dsl-surface` の組み込み実装へloweringする adapter（対応形と境界を明示） |
| `cmd/tei/cli_notebook_cli_runner.go` | read-only 許可表、宣言旗の検査、子プロセス実行（上限・timeout） |
| `internal/reportmedia/xlsx_workbook.go` | 複数 Document を 1 ワークブック・複数シートにする加算的 API |
| `internal/notebook/chart.go` | bar/line/pie の決定的 SVG |
| `cmd/tei/cli_notebook.go` | `tei notebook` のフラグ、実行、JSON、成果物 |
| `cmd/tei/cli_notebook_test.go` | 実バイナリでの統合試験 |
| `docs/notebook.md` | 利用者向け文法・境界・制約 |
| `examples/notebook/` | 実行できる例 |

コマンド体系への追加は `acceptedCommands`、`cliCommandPlacements`
（namespace=analysis, verb=run）、`main.go` の早期 dispatch、`ownFlagSetHelpCommands`
の 4 箇所。カタログ順は dispatch 順と一致することを既存試験が検査する。

## 4. 受入（実測）

2026-12-14、worktree `tei-wt-notebook`（base `4e516405c3`）で実行した。

- `go test ./internal/notebook -count=1` — PASS。値・ローダ・式・セッション・
  SQLite 読み取り専用・Markdown 解析・HTML エスケープ・図（bar/line/pie/scatter）・
  XLSX/CSV・nbformat 読み書き・統計（median/分散/stddev/percentile/correlation）の
  試験を含む。
- `go test ./cmd/tei -run 'TestNotebook' -count=1` — PASS。`cli("model catalog")` の
  表化、許可外コマンド（`notebook`・`view`）と未宣言旗の拒否を含む。文書実行、JSON、
  検証不一致の exit 1、式エラーの exit 2、HTML/XLSX の no-clobber、promote の
  マニフェストと digest、record の追記、SQL 書き込み拒否、`-eval` の連続、
  `-keep-going`、help、`.ipynb` の読み書きと再生、`-repl` のセル間バインド・
  エラー継続・record を実バイナリで確認。
- `-app` で束縛した表の HTML を作り、表名・図・CSV ボタンと埋め込み JSON を直接検査。
  セル値 `</script><script>...` が script 要素を閉じないこと、外部資材を参照しないこと、
  データ無しでは書かず、既存パスを上書きしないことを確認。
- `cli("model catalog", "-workspace", "reference/workspace")` を実測し、75 行・8 列の
  表を得て `"subject.kind"` で集約した（application 2 / semantic-attribute 22 など 10 群）。
- `go test ./cmd/tei -run 'TestCommandSystemCoversTheDispatchSurface|TestCommandSystemTypedOutputMatchesDiscovery|TestSharedFlagHelp|TestCommandsAll|TestUnadvertisedHelp' -count=1` — PASS（カタログと help の整合）。
- `go run ./cmd/tei notebook -file examples/notebook/orders.md` — exit 0。
  `big=4`、`total=505`、`by_region` の 3 行、SVG 図、`expect` の true。
- `tei shell -script` 経由で `tei notebook -eval 'x = 6 * 7'` — exit 0、`x = 42`、
  history に replay 可能な 1 行。
- 生成した `data.xlsx` を `archive/zip` で開き、`workbook.xml` のシート名と全シートの
  値を統合試験で確認。さらに独立した表計算ライブラリ（openpyxl）で `index`・`orders`・
  `big`・`by_region` の 4 シートを読み、行数・列数と値を確認した。実 Excel/LibreOffice
  での表示・印刷は未確認。

## 5. 未確認・未実装

- 実 Excel / LibreOffice で開いた表示・印刷・数式の再計算。openpyxl で 4 シートを
  読めることは確認したが、それは「ファイルを解釈できる」受領であり、実 Excel の
  表示・印刷とは別である。
- 実 PostgreSQL に対する `sql()` の実行（読み取り専用トランザクションの経路は
  コードにあるが、実機では未実行）。
- 大きな表（数万行）での描画・XLSX の時間とメモリ。
- GUI のセル実行、セル間の永続プロセス（`-repl` はプロセス内で保持する）。
- notebook セルから既存 CLI コマンド（`browse` 等）の封筒を表として取り込む経路。
- P0-4 の述語・集約実装への lowering。現状は同じ意味を `internal/notebook` に
  実装しており、語彙の正本が二つになり得る。次の統合で一本化する。
- 大きな表でのストリーミング。現状は全行をメモリへ読む。

## 5.1 独立レビューと修正

2026-12-14、Codex CLI（`gpt-6.2-sol`、`--sandbox read-only`）へ差分の独立レビューを
委任した。指摘はすべて親が再現し、次のとおり修正した（レビューは静的で、テストは
親が実行した）。

| 指摘 | 修正 |
| --- | --- |
| 例示用の `tei` フェンスが実行される（外側の `markdown` フェンスを追跡していない・4 スペース字下げを fence と誤認） | すべてのフェンスをブロックとして追跡し、`tei` 以外は丸ごと散文へ。fence は 3 スペースまで、閉じは開きより長くてよい |
| `load`/`save` が `..`・絶対パス・symlink で notebook の外へ出られる | `Root` を導入し、語彙的検査と symlink 解決後の検査の両方で外を拒否（`pathscope.go`） |
| 同時書き込みが no-clobber を破る（check 後 rename） | 一時ファイルを hard link で公開し、link 不可時は `O_EXCL` で作成。CLI も `O_EXCL` |
| PostgreSQL 接続失敗のエラーが DSN のパスワードを含む | DSN とパスワードを redact してからエラーへ。未到達 DSN で漏れない試験を追加 |
| `limit(t, 1e20)` が int 変換で負になり panic | 行数と float のまま比較してから変換。有限・整数を検査 |
| グループキーの `\x1f` 連結衝突、digest の区切り衝突 | 長さ前置のキーと digest フィールドへ変更。制御文字を含む回帰試験を追加 |
| `minOf`/`maxOf` が先頭値で失敗、全 null の `sum` がエラー、空テーブルの無グループ `summarize` が 0 行 | 累積子を `Null()` で初期化。全 null は null。無グループ空テーブルは 1 行（`count()=0`） |
| 文字列 `"+"` を単項演算子と誤認、`1 ""` を EOF と誤認、3 連バックティックの開きに 4 連の閉じを拒否 | 演算子判定を token 種別へ、EOF 判定を token kind へ、閉じ fence を「開き以上」へ |
| 昇格した notebook が `orders.csv` を参照できず再生不能、失敗実行もマニフェストを書く | `load` したファイルを同じ相対名で昇格先へ複製し、再生試験を追加。失敗実行の昇格は拒否し、マニフェストに `ok` を追加 |
| SQLite の URI を未エスケープのパスから組み立てる | `net/url` で `file:` URI を組み立て、`#` を含むファイル名で試験 |

残る未検証は「両ドライバがキーワード検査を通り抜けた書き込みを実際に拒否すること」の
うち PostgreSQL 側である。SQLite は `mode=ro` の実ファイル試験があり、PostgreSQL は
読み取り専用トランザクションを張るが実機での拒否は未実行。§5 に残す。

## 5.2 増分（Jupyter・REPL）の独立レビューと修正

2026-12-14、`-ipynb` と `-repl` の増分（commit `110ba4ee74`）を独立レビューへ出した。
Codex CLI は利用上限に達したため（`You’ve hit your usage limit ... try again at 11:00 PM`）、
既定 route の子エージェントへ読み取り専用レビューを委任した（GPT OSS route は
引き続き利用不可）。指摘は親が再現して修正した。

| 指摘 | 修正 |
| --- | --- |
| 書き出した nbformat 4.5 のセルに必須の `id` が無い | 全セルへ決定的な `tei-N` id を付与。直接 JSON を検査する試験を追加 |
| `-repl` の失敗が `-json` の `ok: true` と矛盾する | `ok` を `run.replFailed` も含めて計算。失敗 REPL の JSON 試験を追加 |
| 成果物を順に書くため、後段の失敗が先に書いたファイルを残して再試行を妨げる | 全成果物を書く前に前提を検査し、`-promote` を先、`-record` を最後へ。`r.html` の残留を検査する試験を追加 |
| `-promote` が途中失敗で半端なディレクトリを残し、再昇格できない | 兄弟の staging ディレクトリへ書き、全ファイル成功後に rename。生成名と衝突する `load`（例 `manifest.json`）は事前拒否。失敗後にディレクトリが残らない試験を追加 |
| 1 MiB 超の REPL 行で、読み途中のセルを実行してしまう | scanner error 時は pending セルを破棄して実行しない。巨大行の試験を追加 |
| 記録・昇格の notebook がセル内の 3 連バックティックで早期に閉じる | セル内の最長バックティック連より 1 長い fence を使う。記録文書を再実行する試験を追加 |
| テストが実装を自分の期待値にしている箇所 | nbformat の `id`、REPL の `ok`、痕跡なし、巨大行、fence 再実行を独立に検査する試験を追加 |

## 6. 委任の記録（能力評価）

- 他セッションとの連携: P0-2 の `tei shell`（dispatch 済みコマンドを子プロセスで
  実行）をそのまま入口に使い、notebook 専用の二つ目のシェルを作らなかった。
  P0-4 の `reference/tei-dsl-surface`（worktree `tei-wt-p04dsl`）が定める行スコープ・
  集約・null の意味を文法の基準にした。コマンド体系は `commandSystemCatalog` と
  `commandCatalog` の既存の宣言を読み、`cli()` の許可表を複製せずそこから導出した。
  別セッションへの直接メッセージではなく、同じ台帳・同じ意味に合わせる形で連携した。

- 要求: 独立作業を GPT OSS（provider=crowllm, model=gpt-oss-120b-uncensored,
  reasoning_effort=high）へ並列委任する。
- 実測: このセッションでは crowllm の明示モデル route が許可されず
  （`child LLM route "crowllm/..." is not allowed for this Session`）、
  `gpt-oss-120b-uncensored` の probe も完了前に失敗した。利用可能な既定 route の
  子エージェントへ切り替えた。
- 図（SVG）: 子エージェントに独立実装を委任。`chart.go` と `chart_test.go` を
  変更し、XML 整形・決定性・棒の高さ・円弧角・エラー・エスケープの試験が PASS。
- XLSX/CSV 書き出し: 子エージェントが完了前に失敗したため、親が引き取り、
  `export.go` と統合試験を実装した。
- レビュー: 上位モデルの Codex CLI（`gpt-6.2-sol`、read-only）へ独立レビューを
  委任した。P1 4 件・P2 5 件の指摘を親が再現して全て修正し、回帰試験を足した
  （§5.1）。

## 7. 次の作業

1. GUI からのセル実行と、`-repl` の履歴を `-record` と往復する試験。
2. `cli()` の許可表を、CLI 側の read-only 宣言が増えるたびに検査で固定する
   （現在は `commandCatalog` を実行時に読むため、宣言変更へ自動で追随する。
   許可外の代表例は統合試験で固定済み）。
3. P0-4 の述語・集約実装への lowering と、二重語彙の解消。
4. 実 Excel/LibreOffice と実 PostgreSQL での受領確認。
5. `cli()` が表化できる応答形の拡張（列がオブジェクト名を持つ封筒など）。
