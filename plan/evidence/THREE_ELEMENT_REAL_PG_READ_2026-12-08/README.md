# 三要素モデルの宣言写像で実 PostgreSQL から行を読んだ観測（2026-12-08）

## 何を確かめたか

`persistence` 投影が返す写像（`DataElement.table` / `DataAttribute.column`）だけを使い、
`internal/threeelementpg` が実 PostgreSQL 17.12 から行を読み、`check-rows` がその行を
判定できることを、実データベース上で観測した。

**宣言が無いモデルは読まない**ことも同じ観測で確かめた（接続の前に拒む）。

## 観測に使った実データベース

資格情報がこの環境に無い（`pg_hba.conf` は全て `scram-sha-256`、パスワードは
リポジトリへ置かない規約）ため、**使い捨てのクラスタを自分で作って観測した**。
既存のクラスタには触れていない。

```powershell
$pgbin = "C:\Users\yhata\AppData\Local\PostgreSQL\17\bin"
$data  = "D:\GIT\hat47x\.scratch\pg-tei-three-element"
& "$pgbin\initdb.exe" -D $data -U postgres --auth=trust --encoding=UTF8 --no-locale
Start-Process -FilePath "$pgbin\pg_ctl.exe" -ArgumentList @(
  "-D", "`"$data`"", "-o", "`"-p 55433 -c listen_addresses=127.0.0.1`"",
  "-l", "`"$data\server.log`"", "-W", "start") -WindowStyle Hidden
& "$pgbin\createdb.exe" -h 127.0.0.1 -p 55433 -U postgres tei_three_element_e2e
```

`initdb --auth=trust` は**使い捨てのローカルクラスタ**だから成立する。既存クラスタの
認証を変える話ではない。

停止は `pg_ctl -D $data stop`。

## 観測した内容

テーブルは2つ。**キーを強制する表**と、**同じ列を持つが制約を課さない表**。

```sql
create table tei_three_element_orders ("orderId" text primary key, amount_cents numeric);
create table tei_three_element_orders_unconstrained ("orderId" text, amount_cents numeric);
insert into tei_three_element_orders_unconstrained values ('o-1',12.5),('o-1',7),('o-2',null);
```

1つ目は重複を持てないので、読み取りは違反を0件と判定する（**判定は常時オンではない**）。
2つ目は制約が無いので重複とNULLが存在でき、読み取りが両方を見つける。

`tei three-element check-rows -model … -rows-dsn <dsn>` の実測:

```
ok: true | violated: 1 | generatorOutput: False | nulls: ['order.amount']
  order declared-key-is-unique: violated at row(s) [0 1] on orderId=o-1
```

- `generatorOutput: False` — 実DBから読んだ行は生成物ではないので、判定は空ではなく
  そのデータについての証拠になる。
- `violated: 1` — 実表にあった重複キーを見つけた。
- `nulls: ['order.amount']` — 非null許容の欄にあるNULLを名指した。
- 列は宣言された2列だけを読んだ（`select *` ではない）。

宣言の無いモデル（`order-system`）に到達不能な DSN を渡すと:

```
{"ok":false,"error":{"code":"PERSISTENCE_UNMAPPED",
 "message":"the model declares no persistence mapping: no Data element has a table, so there is nothing to read and no name is derived from an identity"}}
```

接続の前に拒むので、メッセージに接続失敗は現れない。

## 独立したExpected

`internal/threeelementpg/rowreader_test.go` の
`TestReadRowsAgainstRealPostgres` が上記を固定する。期待値は実装の出力からではなく、
「実表に置いた重複とNULLを判定が見つけるはず」という意味から書いた。
`TEI_THREE_ELEMENT_PG_DSN` が無い環境では SKIP する（この観測は上のクラスタを
立てたときにだけ実行される）。

## この観測が確かめないこと

- **Owner の意味受理**ではない。列に入っている値が業務の意味で正しいかは判定しない。
- **全テーブルの走査**ではない。宣言写像がある要素だけを読む。
- **行数の網羅**ではない（`LIMIT` で有界なサンプル）。
- 既存クラスタ（`postgresql-x64-17`）に対しては実行していない。資格情報が無いため。
- 関係（relation）の格納先は導出していない（`notCovered` が述べる）。
