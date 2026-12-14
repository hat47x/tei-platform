# `tei dsl -json` とセッション契約の決定案（2026-12）

## 1. 位置づけ

P0-2 の `CROSS_SESSION_CLI_CONVERGENCE_2026-12-13.md` §6 が未決として残した
`tei dsl` の `-json` 応答契約と、#6920 B4 の session server/cache について、
notebook の `-repl`・`tei.notebook/v1` と突き合わせた決定案を記録する。
本書は決定案であり、実装そのものではない。既存の `tei dsl` のテキスト出力と
reference Shell の数値 exit を壊さないことを条件とする。

## 2. 実測した現在

- `tei dsl -decide <rule> -json` は `dsl.Decision` をそのまま JSON で出す。
  フィールドは `rule` / `state` / `reason` / `coverage`。envelope ではない。
- `tei dsl` の `-project`・`-project-native`・`-project-examples` はテキストを出す。
- 終了コードは P0-2 adapter が 0=満足、1=否定（not-satisfied/undecided/refused）、
  2=引数・入力・source error へ写す。reference Shell の 0/1/2/3 は変えない。
- notebook の `-json` は `tei.notebook/v1` で、`ok`・`cells`・`bindings`・
  `assertions` を持つ。失敗セルは `ok:false` と `error` で表す。
- `tei shell` は `:` 行を拒否し、`tei dsl` は `:show` などの DSL 語彙を持つ。
  notebook はセル文法だけで、`:command` を持たない。

## 3. 決定案

### D1 `tei dsl -json` は「raw decision + exit code」を v0 契約として固定する

`tei dsl -decide -json` の既存バイトを壊さないため、当面は envelope を足さない。
代わりに次を契約として文書化し、試験で固定する。

- schema: `tei.cli.dsl/v0`（文書上の版。応答は `dsl.Decision` の JSON）
- 成功時の必須フィールド: `rule`・`state`・`reason`・`coverage`
- `state` の閉集合: `satisfied` / `not-satisfied` / `undecided`
- 失敗（引数・入力・source error）は JSON ではなく stderr と exit 2
- `-project*` はテキスト出力のまま。`-json` を付けた場合は将来 `result.kind` で
  何を出したかを示す（現時点では未実装なので、`-json` と `-project*` の併用は
  拒否するか、無視せずエラーにする）

**理由**: envelope 化は `ok`/`error`/`result` の追加であり、既存の `-json` の
バイトを変える。P0-2 の `commands` v0 は「envelope を約束する台帳」なので、
`tei dsl` を v0 discovery に載せない既存決定（D1）と整合する。envelope 化は
`tei.cli.dsl/v1` として別Issueで行い、v0 を読み続ける移行期間を置く。

**未決として残す**: `-project*` の `-json` 表現（`result.kind` の閉集合）、
`dsl.Decision` の `coverage` が空の場合の表現、複数 rule の `-decide-many` の
JSON 配列化。

### D2 session server/cache は notebook の `-repl` と重複させない

#6920 B4 の session server は「Workspace を一度読み、複数クライアントが同じ
read fingerprint を共有する」ためのものとする。notebook の `-repl` は
**1 プロセス・1 セッションの試行**であり、サーバではない。次を契約とする。

- 状態の寿命: `-repl` はプロセス終了で失われる。永続化は `-record`（文書）と
  `-promote`（成果物）だけ。状態ファイルを暗黙に書かない。
- セッションの同一性: 1 プロセス内のセッションは 1 つ。セルは空行で区切り、
  失敗後も同じセッションを続ける。別プロセスへ変数を引き継がない。
- 将来の session server は、notebook のセル境界ではなく「行 = 1 コマンド」の
  既存 `tei shell` 契約を共有する。セル境界を持ち込む場合は新しい版の契約とし、
  `-repl` の意味を変えない。
- cache の invalidation は read fingerprint で行い、notebook の `cli()` が読んだ
  子プロセスの応答を cache にしない（現状も cache しない）。

## 4. 境界の試験（実施済み）

2026-12-15、統合 branch で実バイナリにより確認した。

- `tei shell -script` が `notebook -eval "x = 6 * 7"` を実行し `x = 42` を返す。
- `tei shell` は `:show rules` を unknown command（exit 2）として拒否する。
- `tei notebook -eval ':show rules'` は `unexpected character ':'`（exit 2）。
- notebook のバインドはプロセスを跨がない（2 回目の `x + 1` は unknown name）。
- exit 0/1/2 は成功・検証不一致・入力不正に対応する。
- `-repl` は 1 プロセス内でバインドを保持し、状態ファイルを書かない。

試験: `cmd/tei/cli_notebook_boundary_test.go`。

## 5. 未決

- `-project*` の JSON 表現と `result.kind` の閉集合
- `-decide-many` の JSON 配列と、複数 rule の失敗集約
- session server のトランスポート（JSON-RPC / stdio）と、notebook の `cli()` が
  同じサーバを使うか（使う場合も `cli()` の許可表は CLI 側に残す）
- `tei dsl -json` を `commands` v1 に載せる時期（v0 discovery の envelope 約束と
  衝突しない形）
