# notebook の権限境界（`cli()`・`sql()`）決定（2026-12）

## 1. 目的

notebook の `cli()` は CLI の子プロセスを起動でき、`sql()` は DB を開ける。
どちらも権限を広げる入口に見えるため、認可（grant/authz）との関係を一箇所に決める。
本書は実装済みの境界と、将来の grant 連携で守る条件を記録する。

## 2. 実測した現在の境界

`cli()` の許可表は `commandCatalog()` から導出し、次の**すべて**を満たすコマンドだけを
子プロセスで実行する（`cmd/tei/cli_notebook_cli_runner.go`）。

1. `effect == "read-only"`
2. `jsonContract == "enveloped"`
3. `writeFlags` が空
4. `subcommands` が空

旗はコマンドが宣言した `RequiredFlags`/`OptionalFlags` に限り、位置引数は拒否する。
子プロセスの stdout は 16 MiB、実行は 60 秒で打ち切る。
`notebook` 自身は catalog の read-only 入口ではないため、`cli("notebook", ...)` は拒否される。

`sql()` は `-db` の DSN だけを開き、SQLite は `mode=ro`、PostgreSQL は読み取り専用
トランザクションで 1 文だけを実行する。SQL の字句検査で `SELECT`/`WITH`/`EXPLAIN`
以外と複数文を拒否する。DSN は失敗時のエラーで redaction される。

## 3. 決定

### D1 grant は `cli()` の許可を広げない

`-grant-env`・`-store-dsn`・`-store-confirm` を持つ `run-plan -execute` のような
書き込み系は `writeFlags` を持ち、許可表から除外される。grant を発行しても
`cli()` の許可表は変わらない。**grant は「read-only の許可表を write に広げる」
ためには使わない。** 正式な書き込みは `tei run-plan` 等を直接 CLI で実行し、
notebook はその結果を読むだけにする。

### D2 子プロセスは環境を継承するが、notebook は grant を合成しない

`cli()` は `os.Executable()` を通常の環境で起動する。notebook が
`TEI_*` の grant 環境変数を組み立てたり、grant ファイルを書いたりしない。
子プロセス自身の認可判断（存在する場合）はそのコマンドの契約に従う。
notebook の `-json` は子プロセスの応答をそのまま表に変換するだけである。

### D3 `sql()` に grant 経路を持たせない

`sql()` の権限は DSN の指定と読み取り専用モードだけである。grant を渡す旗を
追加しない。DB の認可は DB 側のユーザー権限で行う。notebook は DSN を成果物へ
記録しない（`-promote` の manifest に接続先を書かない）。

### D4 新しい plugin コマンドは宣言に自動で追随する

許可表は固定リストではなく catalog から毎回導出する。新しい plugin コマンドが
read-only・enveloped・書き込み旗なし・subcommand なしで宣言されれば `cli()` から
呼べる。逆に一つでも満たさなければ呼べない。この追随は catalog の変更だけで
起こり、notebook 側のリスト更新を必要としない。

### D5 観測は `-json` transcript とする

`-json` はセル・文・束縛・表・図・検証結果を出す。実行時間や子プロセスの
所要時間は現時点で含めない（再現性のある成果物と、環境依存の計測を混ぜない）。
観測を足す場合は `tei.notebook/v1` の追加フィールドとして設計し、既存フィールドの
意味を変えない。

## 4. 試験（実測済み）

- `TestNotebookCLIRunnerRefusesUnlistedCommands`: `notebook` と `view`
  （`-operation-log`/`-lifecycle-state` の書き込み旗を持つ）を拒否。
- `TestNotebookCLIRunnerRefusesAnUndeclaredFlag`: 宣言外の `-json` を拒否。
- `TestNotebookCLIBridgesAReadOnlyCommand`: `model catalog` を実行し表化。
- 追加予定: `model`（subcommand を持つ親）の拒否、grant 環境を与えても
  書き込み系が許可されないことの確認。

## 5. 未決

- CLI に grant を要求する read-only コマンドが将来現れた場合の扱い
  （子プロセスへ grant を渡すのではなく、notebook 側で明示拒否する案が有力）。
- 子プロセスの実行時間・終了コード・stderr を `-json` に含めるか。
- plugin catalog の read-only 宣言が誤っている場合の検査（宣言と実装の一致）。
