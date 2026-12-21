# 到達点「受注の一変更」の入力と期待

[いま進めること](../../plan/NOW.md)の到達点を確かめるための入力と、実装から独立した期待である。期待は規則の意味から手で書いた。実装の出力から作り直さない。

| ファイル | 内容 |
| --- | --- |
| `seed-orders.sql` | 第一Webの一覧Queryが実DBから読む親受注1001〜1003。初回手順0で明細より先に投入する |
| `seed.sql` | 受注明細5行。親受注と同じDBに投入し、業務主キーで照合する |
| `edit/unit-price.tei.md` | 手順3で足す設計文書。規則一つと、近くの例 |
| `edit/rewrite-unit-price.tei.md` | [二回目の手順](../../docs/second-change.md)で既存の設計文書と差し替える内容。規則を正から負でないへ書き換え、例の0の答えも書き換える |
| `edit/README.md` | 手順3で作業領域へ加える三つの変更 |
| `expected-before.json` | 変更の前に、受注ごと・行ごとに出る規則の答え |
| `expected-after.json` | 変更の後の答え。二回目の手順の出発点でもある |
| `expected-rewrite-after.json` | 二回目の手順（既存規則の書換え）の後の答え。正の規則の鍵が`unit_price_non_negative`に変わり、単価0の明細が`satisfied`になる |
| `verify/first-change.json`, `verify/second-change.json` | `tei target -build -verify`が作るアプリケーションへ、境界の入力（数量0、単価0、負の値、nullと未取得）を一件ずつ尋ねる質問と、規則の文面から手で決めた答え。初回後は`unit_price_positive`、二回目後は`unit_price_non_negative`を固定する（[試験](../../cmd/tei/destination_order_change_verify_test.go)） |
| `workload.json` | 初回と二回目の**比較用の記録**（変更するSource、手順書全体のbashブロック数・`./tei `を含む行数、手書き期待の件数）。記載数は初回の別の移行手順（手順6）を含むため、手順0〜5の実行回数ではない。`tools/reference-first-web-target/change_workload_test.go` が記載数・期待件数・対象Sourceの変更を照合する。deltaの値の変化と回答キーの入替の区別はJSONのnoteを参照（deltaは試験の照合対象外）。所要時間・人的工数・費用は含まない |

## 状態

- **動く**：[#5300](https://github.com/hat47x/tei-platform/pull/5300)で、通常の`tei view -environment`が宣言済みのQueryを実PostgreSQLで実行し、受注1001／1002／1003の行ごとのRule結果を返す。専用CIは変更前後の6ケースをこのディレクトリの独立した期待と照合する。手順3・4の設計変更と例の診断は`cmd/tei/destination_order_change_test.go`で検証済み。実DB試験も、**同じ作業領域を`tei validate`してから明細を読み直す**。
- **試験だけ**：[#5271](https://github.com/hat47x/tei-platform/pull/5271)の内部PostgreSQL試験は、別の3／3／1行のデータで状態付きReaderを検査している。製品CLIの6ケースと別の試験であり、実DBを使わない実行ではPostgreSQLのテストはスキップされる。
- **動く（実PostgreSQLで確認）**：参照WorkspaceのQuery束縛には`covers sales.order.lines`を宣言し、実行したQueryと関係の保存を照合する。それに加えて、同じ読取トランザクションで物理表の種類・継承・RLSを確認できたときだけ、CLIと第一WebはRelationの全件性を認める（[#5571](https://github.com/hat47x/tei-platform/pull/5571)）。宣言やSQLの一致だけでは`coverage: complete`にならない。行を落とすQueryや全件性を確認できない表では`partial`に留め、受注1002の一意性を安易に`satisfied`へ昇格させない。非所有者ロールが重複行を一つ見られなくなる実DB負例でも、Webの判定は`undecided`を維持する（[#5583](https://github.com/hat47x/tei-platform/pull/5583)）。`alternate-model/`も、変更後のQuery・保存定義・実読取の資格をそれぞれ検証する。
- **動く（診断用の実経路）**：第一WebのHTTP画面と実Chrome DOMで規則追加の前後を主キーと独立Expectedで照合した（[#5492](https://github.com/hat47x/tei-platform/pull/5492)）。さらに[#5633](https://github.com/hat47x/tei-platform/pull/5633)では公開手順5の実`go run`（待受ポートだけCI用に変更）を実DBと接続し、[#5642](https://github.com/hat47x/tei-platform/pull/5642)では出荷Webの可視フォーム4項目を実Chromeで自動入力・送信して受注1001／1002を確認した。初回利用者自身の手順0〜5の完走、正式なSource受理、本番認可・配備は未検収。
- **動く（実PostgreSQLで確認、既存規則の書換え）**：[二回目の手順](../../docs/second-change.md)は、初回で追加した規則と例を書き換える別の受入である。手順書のshellブロックをそのまま実行して、`semantic/sales/unit-price.tei.md`の差し替え・Applicationの登録行の書換え・manifestの実装選択の追記の3ファイルを通し、`tei validate`と実PostgreSQLのCLI再読取が`expected-after.json`（出発点）と`expected-rewrite-after.json`（書換え後）と一致することを、[2026-12-09に使い捨ての実PostgreSQLで確認した](../../docs/second-change.md)（書き換え済みの作業領域の再実行は手順書が拒否することも含む）。書き換え後の単価0の明細は`unit_price_non_negative`として`satisfied`になり、古い鍵の答えは残らない。[手順書の自動検査](../../docs/postgres-local-second-change.md)では、二つの生成画面を実Chromeで開き、書換え前後の期待値と照合する。参照フォームは別に検査する。初回利用者自身による完走は未検収。

## 期待の読み方

期待のファイルでは、`perLine`が行ごとに尋ねる規則の答えで、明細の`order_line_id`で行を指す。`perOrder`は受注一件の明細すべてに一度尋ねる規則の答えである。`tei view -environment`の結果では、同じものが`perRow`と`perRelation`という一般の名前で返り、行は`rows[].key`（永続化の定義が宣言する主キー）で指す。明細のない受注1003では、行ごとの答えは0個になる。明細番号の一意を「成立」と判断できるのは、宣言とQueryの対応に加え、**その読取で**必要な行を取得できたと確認できる場合だけである。物理表のRLSなどで見えない行の可能性が残れば`undecided`と理由を返す。一方、実際に読めた行同士に重複があれば、部分取得であっても`not-satisfied`と判断できる。**読むべき受注自体が存在しない場合は、この期待の対象にならない。** `tei view` は存在しない受注でも行0件・`coverage: complete`・関係全体の規則 `satisfied` を返し、明細0行の受注1003と区別できない（2026-12-18に実PostgreSQLで確認）。0行の結果を「規則が満たされた」と読み替えず、受注の存在は別に確かめる。

## 初回利用者へ引き渡す条件

このディレクトリは、[現在の優先順位](../../plan/NOW.md)で定めた**初回の規則追加**に使う。以前の「全件取得宣言の実装」「CLIから生成Webへの受渡し」は、現在のmainでは実PostgreSQLと第一Webを使った限定的な製品試験が進んでいるため、ここで新規実装の前提として要求しない。実行済みの範囲と残る受入条件は`plan/NOW.md`を正本として確認する。

次は、初回利用者が公開手順0〜5を一続きで実行できるかを確かめる。新しい`unit_price_positive`の規則と例を追加し、言語宣言を確認し、参照用作業領域では規則文書・Applicationの利用登録の**2ファイルの初回変更**として検収する。既存規則の値だけを書き換える試験を初回追加の代わりにしない。`tei validate`、実PostgreSQLの同じ明細に対するCLI再読取、追加後に生成した画面の表示を確かめる。CLIは追加前後の `expected-before.json` と `expected-after.json`、生成画面は追加後の数量・単価の判定を `expected-after.json` と照合する。生成画面の行番号は主キーではない。初回利用者自身の完走は、自動試験の成功とは別に確認する。失敗した操作があれば[#1119](https://github.com/hat47x/tei-platform/issues/1119)へ引き渡し、実際の製品コマンドの結果を直す最小差分を優先する。

初回変更が済んだ後の**既存規則と例の書換え**は、[二回目の手順](../../docs/second-change.md)が別の受入として確かめる。参照用作業領域の初回2ファイルと書換え3ファイルを混ぜて数えず、比較は[#2018](https://github.com/hat47x/tei-platform/issues/2018)が初回と二回目以降を分けて受け取る。初回と二回目の手順は、運用手順書の形でも[`first-change.ops.md`](../operations-manual/destination-order-change/first-change.ops.md)と[`second-change.ops.md`](../operations-manual/destination-order-change/second-change.ops.md)へ写してある（`first-change.ops.md`と`second-change.ops.md`、[読み方](../../docs/operations-manual.md)）。二つは対であり、変更前・初回後・二回目後で未解決になる規則が入れ替わる。

受注1001・1002・1003の明細件数は、この`seed.sql`でそれぞれ**3・2・0行**である。受注1001の明細ID 2と3は、同じ`line_number=2`を持つ異なる実体なので、`perLine`のキーには明細の`order_line_id`を使う。行番号や表示順で二つを合併してはならない。PR #5271の内部PostgreSQL試験が使った3・3・1行の別データを、この到達点の期待へ流用しない。

Relation全体の一意性には、実行したQueryと同じ読取トランザクションで確認した取得範囲の根拠が要る。`CoverageComplete`という入力や`covers`の宣言、返却行数だけを全件性の証拠にしない。RLS等で確認できない範囲があれば`undecided`と理由を保持する。同じ親受注・Query・件数でも、CLIとWebの別々の読取が同一Snapshotだったとは言えない。Receiptや業務上の意味受理も別である。

DB接続の秘密は環境変数から読み、Workspace・JSON結果・試験記録へ書かない。手順3・4で`unit_price_positive`を追加した後も、**同じ`seed.sql`の行**を読み直し、`expected-after.json`で差を確かめる。実Query、Rule判断、CLI受領、生成Webの表示を、それぞれ完了した範囲だけ「動く」と記録する。
