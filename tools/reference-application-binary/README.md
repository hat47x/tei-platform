# reference-application-binary

TEIワークスペースからGoコードを生成して単一バイナリを作る参照です。三つのモードがあります。製品の受入ではなく、意味保存の検査を試す参照実装です。

## `-function` モード（Source束縛のread-only Function）

browse Pattern 1つを、Sourceから決まる範囲だけ生成します。

```bash
go run ./tools/reference-application-binary/cmd/tei-application-binary \
  -workspace reference/workspace -application order_entry \
  -function order_entry.recent_orders -target postgres -out /tmp/recent-orders
```

- Sourceは既存の `workspace.Load` と `driver.Resolver` で読みます。別のParserは使いません。
- 生成物は `main.go`、`go.mod`、`manifest.json`、`bin/app`、`receipt.json` です。SQLはSourceのQuery本文を束縛した形で入り、READ ONLYトランザクションで実行します。
- Application が宣言していて生成しなかった Pattern・Validation・Database は、`manifest.json` の `plan.omissions` に理由つきで残ります。
- QueryのDialectが `-target` と違う場合は、ファイルを書く前に `TARGET_DIALECT_UNSUPPORTED` で止まります。
- 入力は `--name=value` だけです。足りない・余分・重複・位置引数は、DBへ接続する前に終了コード2で拒否します。Queryが入力の型を宣言していればその型が権威で、`std.datetime` はRFC 3339として検査し、合わなければDBへ接続する前に終了コード2で拒否します。生成器が検査できない型の宣言は、生成前に `INPUT_TYPE_UNSUPPORTED` で止まります。
- `receipt.json` はmanifestのdigestとBinaryのdigestを対にします。`browsegen.Verify` が古いBinaryを検出します。

主張できる範囲: 「このSource版のQueryを忠実に実現した」まで。業務意味の受理、Environment/Provider束縛、実Grant、行の完全性（0行が不存在を意味するか）は主張しません。

既知の限界:

- `recent_orders` は `input from std.datetime` を宣言しています。宣言のない引数は `text-undeclared` として文字列のまま渡し、`manifest.json` の `inputDeclaration` に `undeclared` と残ります。
- 実PostgreSQL試験は `TEI_TASK9_PG_DSN`（データベース名 `tei_task9_probe`）を指定した場合だけ動きます。Seedは `examples/data-source-workbench/recent_orders_product_seed.sql`、独立Expectedは `testdata/browse_recent_orders_expected.json` です。

## 版とハッシュの値が表すもの

| 表すもの | 旧モード（結果のJSON） | `-function`・`-validations`（`manifest.json`、`receipt.json`） |
| --- | --- | --- |
| Source | `sourceRevision`。`tei model catalog` の `modelRevision` と同じ値 | `sourceRevision`。`-function` は、使ったSQLのSHA-256も加える |
| 生成に使うために読み取った内容 | `modelRevision`。4つのフォルダーから読み取った内容の全部 | `modelDigest`。選んだFunctionのQuery・引数・列、または規則の一覧だけ |
| テンプレート | なし | `templateSha256` |
| バイナリ | `artifactDigest` | `binarySha256`。`manifestSha256` と対になる |

- `sourceRevision` は、管理対象のSource（`.tei` と、そこから参照する `.sql` など）のパスとバイトから作ります。コメントや改行だけの変更でも変わります。`semantic`・`applications`・`databases` の `.tei` に `//` のコメント行を足しただけなら、`modelRevision` と `modelDigest` は変わりません。旧モードは、一番上の `queries/` では `//` の行もQueryの一部として読むので、`modelRevision` が変わります。SQLの中のコメントで変わることもあります。`tei.workspace.yaml` は含みません。
- `sourceRevision` の作り方はモードごとに違い、同じSourceでも値は一致しません。比べるのは、同じモードの値どうしだけにしてください。
- Sourceと読み取った内容の値は、生成器・テンプレート・Goの版を含みません。値が同じでも、再生成を省いてよいことや、配備してよいことにはなりません。
- 旧モードのバイナリが `provenance` で示す `buildArtifactDigest` は、いつも `sha256:PLACEHOLDER` です。バイナリの照合には、結果のJSONの `artifactDigest` を使います。
- 外部のWorkspaceを `imports` で取り込む構成は、取り込んだ中身をSourceの版に含められないので、どのモードも生成前に `WORKSPACE_IMPORTS_NOT_BOUND` で止まります。

## `-function` なしの旧モード

`databases/` のMigrationを抽出して `migrations.go` を生成します。Query・Command・Validationは生成器内の固定内容で、Sourceに依存しません。例外は一番上の `queries/` で、そこに置いたファイルはQueryとして生成物に入ります（`order_entry` で、項目の追加、ApplicationのQueryのSQL、`uses validation` の変更では版の値しか変わらず、`queries/` のSQLの追加では変わることを2026-12-26に確認）。P0-Aの試験はこの旧モードを対象とします。

このモードは `tei.workspace.yaml` の `sources` を見ず、一番上の `semantic`・`applications`・`queries`・`databases` を固定で読みます。その中に `sources` に含まれないファイルがあると、生成物が変わっても `sourceRevision` に出ないので、生成前にファイル名を示して止まります。フォルダー名を、大文字小文字もエラーに出たとおりに `sources` へ足すか、ファイルをこの4つのフォルダーの外へ移してください。生成器が読まないファイル（メモなど）では止まりません。

`-out` には、空のフォルダーを絶対パスで指定してください。生成器は、空かどうかも絶対パスかどうかも確かめません。使えるのは、空のフォルダーに生成し、終了コード0で結果のJSONが出た出力先だけです。どの段階で失敗しても終了コードは2で、結果のJSONは出ません。

| 順 | 処理 | 失敗したときの、前回の生成物 |
| --- | --- | --- |
| 1 | 4つの固定フォルダーを読む | 変わらない |
| 2 | Sourceの版を作り、読んだファイルがすべて含まれるかを確かめる | 変わらない |
| 3 | Migrationの版を扱えるかを確かめる（下の一覧） | 変わらない |
| 4 | 選んだDBの版がすべてSQLiteなら、版を空のDBに流してモデルと比べる（下の説明） | 変わらない |
| 5 | 全部のテンプレートを処理する | 変わらない |
| 6 | Goのファイルを書き、最後に `manifest.json` を書く | 新旧が混ざり、途中で切れたファイルが残ることもある |
| 7 | `go.mod` を書き、ビルドする | Goのファイルは新しくなり、バイナリはふつう前回のまま残る |

- 4で違いがあれば、そこで止まります。比べられないときは止まらず、終了コード0で結果のJSONが出て、`modelNotCompared` が付きます。結果のJSONが出たことは、モデルと一致した証拠になりません。
- 前回のバイナリは、7で失敗した後も起動でき、前回の版を示します。起動できることは、今回の生成が成功した証拠になりません。
- 前回の出力先を使い回すと、残っていたほかの `.go` ファイルも、エラーなしでバイナリに入ります。結果のJSONにも `manifest.json` にも出ません。
- `-out` が相対パスだと、7で必ず失敗します。

生成した `migrate` が宣言どおりに扱えないSQLiteの版があれば、ファイルを書く前にエラーで止まります。

- `schema`・`data`・`verify` のどれかが2つ以上ある版、またはこの順に並んでいない版
- `parent` か `based-on` のある版
- 生成器の読み方がTEI本体と食い違う版（SQLの行が `database` や `recovery` で始まる、手順の見出しの空白が2つ、`migrations/<版>/migration.tei` 以外の場所にある、など）
- Applicationが使わない `database` の版、または版の `database` が2つ以上あるWorkspace
- `BEGIN` や `COMMIT` など、トランザクションを自分で区切る文がある版
- `ATTACH` で別のDBファイルを開く版
- `ownership` が `external-observed` の `database` の版

`tei plan-migration -provider sqlite -write-version` が書く版には `based-on`（計画したときのDBの状態）が付くので、この入口では使えません。`based-on` を確かめてSQLiteの版を適用するコマンドは、まだTEIにありません（`tei migration-apply` はPostgreSQL用です）。行を消しても安全にはならず、DBが計画時と違うことに気づけなくなるだけです。空のDBを新しく作るときは、`tei desired-schema -provider sqlite -format sql` が出すSQLを見て版を書きます。既存のDBを、計画時の状態と照合して変える手段は、SQLiteにはまだありません。

生成器は、SQLiteの版をメモリ上の空のDBに順に流し、できた表をモデル（`persist` の宣言）と比べます。列・型・NULLの可否・主キー・索引・外部キーのどれかが違えば、足りない変更を挙げて止まります。版を足すか、モデルを直してください。モデルに無い表と列、モデルに書けない既定値と `ON UPDATE` は、違いに数えず、標準エラーの `warning:` で1つずつ知らせます（SQLiteが自分で作る `sqlite_sequence` などは除きます）。比べられないとき（版が流れない、1分で終わらない、作るデータが256 MBを超える、など）は止まらず、標準エラーの `warning:` と、標準出力のJSONの `modelNotCompared` で理由を知らせます。この項目があるアプリは、モデルとの一致を確かめていません。

`modelNotCompared` が無くても、次のことは確かめていません。

- `CHECK`、トリガー、生成列であること、外部キーの `DEFERRABLE`、`STRICT`、`WITHOUT ROWID`、`AUTOINCREMENT`、列の `COLLATE` の違い（索引の照合順序の違いは、比べられなかったと知らせます）。どれも、違っていても知らせません。
- 生成したアプリの登録と照会が動くこと。このモードの登録と照会は、モデルではなく固定のSQL（`orders` の `id`・`amount` などの列）を使います。モデルどおりの表でも、列の名前が合わなければ失敗します。固定のSQLに合わせた版は、`persist` の宣言が別の列を求めているWorkspaceでは、違いとして断られます。

SQLiteの手順がない版は生成を止めません。生成した `migrate` が、その版を示して断ります。版はフォルダー名の順に適用します。

`migrate` は、DBが次の状態なら、1つも実行せずに止まります。

| DBの状態 | 直し方 |
| --- | --- |
| 適用済みの版の内容が、アプリの持つ版と違う | 適用済みの版を元に戻し、変更は新しい版に書く |
| 履歴に、アプリが持たない版がある | その版を含むSourceから作ったアプリを使う |
| 適用済みの版より前に、未適用の版がある | どのDBにも適用していない版なら、名前を適用済みの版より後のものに変える |
| 表やビューがあるのに、履歴が空 | 空のDBから始める。既存のDBを引き継ぐ手段はまだない |
| 未適用の版に、データや表を消すか上書きする文、または分類できない文がある | 内容を確かめ、`migrate -allow-destructive <版>` で名指しする。版が複数あれば繰り返す |

最後の行の名指しは、その実行だけに効きます。空のDBから始めるときも、省けるのは最初の版だけです。2つ目からの版には要ります。足りない版が1つでもあれば、最初の版も適用しません。トリガーを作る文にも名指しが要ります。判定は版に書かれた文だけを見るので、DBにすでにあるトリガーや `ON CONFLICT REPLACE` が、普通の `INSERT` で行を消すことまでは分かりません。

開発やCIで作った、ほかに誰も使わない空のDBなら、`migrate -exclusive` で全部の版の名指しを省けます。省いたことは、履歴の `exclusive` と `consent_omitted` の列に残ります。

- 専有しているかは確かめません。ほかのプログラムが使うDBで付けると、途中で書かれた行を後の版が消すことがあります。
- 版が1つでも適用済みか、履歴の無い表があるDBでは、付けても名指しを省けません。途中で失敗した後の再実行も同じです。最初の版が失敗したときだけは、もう一度 `-exclusive` で流せます。
- 前の生成アプリが作った履歴の表には、`-exclusive` を付けなくても、次に版を適用するときに2列が足されます。前からある行は変わらず、2列は空（不明）です。

`migrate` は、版をすべて適用した後に、DBの表・列・索引・一意制約・外部キーを読み、生成のときに版が作った形と比べます（適用する版が無くても比べます）。版の無いアプリでは比べません。

| DBの違い | 結果 |
| --- | --- |
| モデルが名前を挙げた表・列・索引・一意制約・外部キーが、無いか違う | 失敗します。違いを1行ずつ示します |
| モデルにある表に、モデルの列だけを使う索引・一意制約・外部キーが増えている | 失敗します |
| モデルに無い表と列、それを使う索引など。既定値、`ON UPDATE`、生成列か | 失敗にせず、標準エラーの `warning:` で知らせます |

失敗しても、適用した版と履歴はそのまま残ります。DBを直して `migrate` を実行し直してください。`CHECK`、トリガー、ビューは比べません。索引の式と部分索引の条件は中身を比べず、索引が増えたか、部分索引かだけを見ます。式だけの索引は、どの列を使うか分からないので、モデルにある表に増えていれば失敗します。

その差が要るもの（手で足した索引など）なら、モデルと新しい版に書いて、生成し直します。手で足したものは、先にDBから消してください。残したままだと、新しい版が `index ... already exists` などで失敗します。適用済みの版は、流し直しません。

比べるときの履歴は、このアプリの版がすべて同じ定義で並び、ほかの版が無い状態でなければなりません。違えば、比べずに知らせます。

生成のときに版とモデルを比べられなかったアプリは、`migrate` のたびに「比べていない」と標準エラーに知らせます。比べた結果が一致という意味ではありません。

## `-validations` モード（Validationの規則の門）

Application が `uses validation` で宣言した Validation を、宣言順に評価して最初の不成立で止める Go CLI を生成します。DB・Authorization・効果は持ちません。

```bash
go run ./tools/reference-application-binary/cmd/tei-application-binary \
  -workspace reference/workspace -application order_entry -validations -out /tmp/order-entry-validate
/tmp/order-entry-validate/bin/validate validate order_entry < input.json
```

- 入力は標準入力のJSON（`numbers` と `relationKeys`。`reference/driver-scenarios/fixtures/` と同じ形）。
- 終了コード: 0 全て成立、1 不成立、2 引数不正またはJSONでない入力、3 評価を完了できない（値なし・数値でない・キーなし）。評価不能は業務上の不成立にしません。
- 対応する種類は `positive` と `relation-unique` だけです。それ以外の種類を宣言していれば、生成前に `VALIDATION_KIND_UNSUPPORTED` で止まります。
- 未生成の Pattern は `manifest.json` に列挙します。Command の効果は Source に本文がないため `effect-not-in-source` として残し、生成しません。
- 規則の評価は `validationeval` の第二実装です。生成物と既存の Evaluator を同じ入力に流す差分試験（`TestVGGeneratedGateMatchesFixedExpected`）と、手で固定した期待値（`testdata/validation_gate_expected.json`）で照合し、わずかに誤った生成器4種（0を許す、重複を見逃す、短絡しない、評価不能を拒否に畳む）が落ちることを `TestVGMutantsAreCaught` で確認しています。

主張できる範囲: 「宣言された規則を、宣言された順序と3値で評価する」まで。`submit_order` の成立、Authorization、効果、入力データの取得元は範囲外です。

## ビルドのキャッシュ

生成したモジュールのビルドは、`GOCACHE` と `GOMODCACHE` を生成先の下に作ります。生成先と一緒に消え（`-out` が無いときはコマンドが消します）、一時フォルダーには残りません。環境変数 `TEI_APPGEN_SHARED_BUILD_CACHE` を指定したときだけ、その下に作って使い回します。指定は絶対パスです（相対パスは、何も作らずにエラーで止まります）。その場所は指定した側が消します。このパッケージの試験は `TestMain` で作って消します。強制終了や時間切れのときは消えません。
