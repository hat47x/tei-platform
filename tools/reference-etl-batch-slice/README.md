# reference-etl-batch-slice: 副作用のない決定論的Batch（#4410 / W1・W2・W3・W5）

[ETL・Batch設計](../..//plan/design/ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md)の§12「最初の縦断実装」と§14のW1・W2・W3・W5を、**参照実装**として一つに通したものです。固定した小さなTSVを型付きで読み、Filter→Convert→Aggregateを実行し、決定的な出力ファイルと`run.json`・`manifest.json`を書きます。**DB書込み・外部API呼出し・メッセージ送出は行いません。**

このパッケージは**製品パッケージではありません**。ここでのPASSは、製品CLIの受理・業務意味の受理・本番の完全性を意味しません。

## 何を作らないか

- 第二のReader型・第二の型システム（読み取りは`encoding/csv`と`semantic.Data`/`Attribute`の宣言に照合）
- 第二の演算子DSL・第二の集計エンジン（Filter/Convert/Aggregateはこのパッケージの3段に固定）
- 第二のJournal形式（`internal/runlog.File`をそのまま使う）
- 第二のManifest正本（`internal/artifact.NewManifest`の規則を写し、`artifact.NewManifest`が要求するRule/Generatorを持たない出力は`Manifest`の同形値で表す）

## 入力（W1）

`examples/etl-first-slice/input/orders.tsv`（固定・合成データ）。

| 列 | 型宣言 | 規則 |
| --- | --- | --- |
| `order_id` | `std.identifier` | 各行必須・重複は業務キーの重複として拒否 |
| `customer` | `std.identifier` | 集計のGroup Key。空は`rejected` |
| `status` | `std.code` | `accepted`だけをFilterで通す。大文字小文字は区別する |
| `quantity` | `std.integer` | 整数。負値は受け取るが集計では隠さない |
| `unit_price` | `std.decimal` | 十進数。指数表記は拒否 |
| `currency` | `std.code` | `JPY`/`USD`/`EUR`。未宣言は`rejected`（0円へ置換しない） |

**空文字とNULLと未取得を区別します。** TSVの空セルは「値なし（NULL）」として読み、型検査はせず、行の結果を`undecided`にします。空文字列の値はTSVでは表現できないため、`""`とNULLを同じに扱いません。取得できなかった行（Reader失敗）は「0件の成功」ではなく`unavailable`として返します（N-11）。

読取結果は件数だけでなく、**完全性（`complete`/`partial`/`unavailable`）・順序保証（`source-order`）・Source Revision（TSVバイトのSHA-256）**を持ちます。重複・型不一致などを検出した行は、**行番号と理由コードだけ**を残し、セルの値を持ちません。

## 実データベース読取（W1の取得源）

`database.go`の`DatabaseSource`が、**実データベースエンジンからの取得**を同じFilter→Convert→Aggregateの流れに接続します。設計の誠実さの規則は次のとおりです。

- **第二のreaderを作らない。** 取得した行はTSVとして整形され、ファイル経路と同じ`Read`に渡ります。ヘッダー照合・型検査・キー重複・finding codeはファイル経路と同一のコードです（設計が禁じる「第二の型システム」を避ける）。
- **業務期と換算表は呼出し側が決める。** データベース読取がrateの適用を決めません。
- **SQLは呼出し側が書く。** 意味モデルが行を記述しますが、SQLがそこから導出されたとは主張しません（`#2622`のData Operations・Provider契約の担当範囲）。

- **セルの整形はcsvの書き手を通る（#4411 W1の取込み境界）。** 文字セルにタブ・LF・引用符が入っていても、行の枠組みは壊れません: 整形は`encoding/csv`のWriter（タブ区切り）が行い、必要なセルだけを引用し、読み戻しはファイル経路と同じ`Read`のcsv.Readerが行います。生の連結では1行が複数行に化け、別の表が同じバイトになる（#4411レビューが実測したSHA-256衝突）ことが、列数エラーでも検出できませんでした。
- **NULLと空文字は同じ欠損セルになる。** これはTSV枠の規約であり、この経路は両者を区別できません。区別が要る用途は構造化セルの直接引渡し（設計判断）であり、この制限は`DatabaseReading`の`unchecked`に名前が残ります。CRLFはcsv.ReaderがLFへ正規化します（改行構造は保持）。
- **複合キーの指紋は単射です。** キーcellを連結するだけでは、cell自身が区切り文字を含む別々の複合キーが衝突しました（`("a<US>b","c")`と`("a","b<US>c")`）。指紋は各部の長さを前に置く形で作られ、第二のエスケープ規約を作らず衝突しません。
試験の状態:

| 取得源 | 試験 | 実行 |
| --- | --- | --- |
| SQLite（実エンジン、使い捨てDB） | `TestARealDatabaseReadProducesTheExpectedSummary`ほか | **常時**（`go test ./...`で毎回） |
| 実PostgreSQL（DSN指定） | `TestTheQualityGateAnswersARealPostgreSQLReadLikeTheOtherPaths` | `TEI_ETL_QUALITY_PG_DSN`＋`TEI_ETL_QUALITY_PG_CONFIRM_ISOLATED`を設定したときのみ。**CIでは `.github/workflows/tei-etl-quality-postgres-ci.yml` がこのDSNを設定して実行する**（このスライスを触るPRで起動し、DSNを設定してもSKIPしたら失敗させる）。ローカル実行は[実PostgreSQLの手順](../../docs/postgres-local-suites.md)に従う |

## 品質ゲート（宣言されたruleの評価、#4410）

読取った行は、Workspaceが`etl.order_row`に宣言した`validation ... positive`を、`internal/semantic/validationeval`の三値評価（`satisfied` / `not-satisfied` / 未決）で通します。ruleはこのパッケージが再宣言せず、Workspaceの宣言をそのまま読みます。

- **宣言されたruleだけを評価する。** 行スコープの種別は読取行に三値で適用します。**`relation-unique`（relationスコープ）も評価する**（[PR #7538](https://github.com/hat47x/tei-platform/pull/7538)）：Readが`ObserveAttribute`で名指された属性の値を、行を除外する前に観測して保持し（読取が自分の理由で拒否した行もrelationには現れるため）、`Coverage`（読取自身のCompletenessから写す）＋`Keys`で`validationeval.Decide`に渡します。答えは`run.json`の`relationQuality`欄に、行スコープの`quality`とは別の欄で持ちます。
  - relationスコープの答えが`not-satisfied`／`undecided`のときも要約を公開しません（行スコープの拒否と同じ規律）。
  - **半端に判定しない。** 解決しないrelation、観測されていない属性のruleは`unchecked`に理由（`relation-does-not-resolve-to-this-data`、`attribute-not-observed-by-this-read`）を名指しします。
  - **部分読取・NULL・未読は`undecided`に区別されます。** 切り詰められた読取は`relation-partially-read`、NULLキーは`relation-key-null`、未読行のキーは`relation-key-not-fetched`。全部を保証できないrelationを`satisfied`と読みません。
- **未知のrule参照は実行前に拒否する。** 宣言より少ないruleで評価すると、ゲートは静かに下がるためです。
- **ゼロや負の数量は`not-satisfied`、空セルは読取側の`undecided`（`cell-absent`）。** 空セルを0として評価しません（N-01）。ゲートは読取が既に名付けた行を二重に報告しません。
- **入力の閉包は別Assertion（inputClosed欄）。** 読取が入力の終端まで消費したかはverdictとは別の欄で報告する（設計§18.5 P0）。壊れた行があってもバイトは全消費ならinputClosed=true・verdictはpartial——両方が同時に真になり得る。閉じていない場合は理由（read-cut-after-row:N等）を名指す。母集団の閉包（主張相対の完全性）は別の未決問題で、uncheckedに名前を残す。
- **ruleに拒否された行があるときは要約を公開しない。** 判定は`partial`になり、`run.json`の`quality`欄がrule別の行数を持ちます。宣言されたruleは「完全」の一部です。

## 変換（W2）

- **Filter**: `status == "accepted"`。NULLの`status`は三値論理で`undecided`とし、**黙って除外しません**。集計には入れず、行の理由として残します。
- **Convert**: `unit_price`を宣言した変換表の版（`rates-v1`）でJPYへ直します。rateは`(currency, rate)`の固定表で、**変換不能な通貨は拒否**し、0や空文字へ置換しません。
- **Aggregate**: `customer`ごとの`quantity`合計と`amount`合計。**金額は十進固定小数点（scale 3）**で計算し、丸めは最後に一度だけ行います。合計の精度・丸めの時点を出力に宣言します。**数量の合計はint64の範囲を検査します。** 行ごとの数量は`convert`が検査しますが、合計は別の値であり、行がすべて収まっていても合計が範囲を超え得ます。超えた合計はwrapさせず`unsupported: quantity-total`として拒否し、要約を公開しません（wrapした合計は別の数であり、和の主張にならないため）。チャンクのmergeも同じ境界を同じ語彙で拒否します。

落とせない変換は`unsupported`として返します（`unsupported`を成功に丸めない）。

## チャンク集計の有資格merge（N-03、設計§5のチャンク行）

`TransformChunked(reading, contract, chunks)`が、行スパンを連続区間に分割して同じfilter→convert→group段を走らせ、部分状態をmergeします（`chunk.go`）。mergeは**無条件に許されず、二つの資格を検査します**。

1. **被覆**：区間は行1から最終行までを隙間なく重複なく覆うこと（`QualifyChunkCoverage`）。隙間・重複・空区間は行番号つきで拒否します。被覆しなかった行は黙って未処理にはなりません。
2. **部分状態はexact**：部分は厳密な有理数の金額と整数の数量を運びます（`ChunkPartial`）。**中間丸めをした部分はmerge資格を持たない**——部分ごとにscaleで丸めてからmergeすると、最後に一度だけ丸めた場合と和がずれます（0.3335を2分割で丸めると0.334+0.334=0.668、exactな和は0.667。`chunk_test.go`が実数で固定）。丸めはmerge後のrenderで一度だけ行われます。

正例は、同じcustomerの行が別chunkに分かれていても、**chunk数を変えた複数の分割で一括Transformと同一のgroups・counts・outcomes**になることです。Runはこの経路を選ばない（実行方式の選択は取得と出力の契約の判断であり、このスライスにチャンク取得源はまだ無い）。`Run`ではなく部品としての試験だけが、この版での状態です。

## Batch意味の宣言と束縛（W4、DSL統合）

このスライスが実装するBatch（Filter→Convert→Aggregate）は、例のWorkspaceで**既存DSLの宣言として**書かれています（`examples/etl-first-slice/workspace/semantic/etl/batch.tei`）。新しいキーワードは足していません。

- 3段は`capability`（`etl.filter_orders`・`etl.convert_to_jpy`・`etl.aggregate_by_customer`）
- 出力は`data etl.order_summary`
- 意味は`run-plan etl.first_slice.batch`（操作順・業務キー・`concurrency singleton`・`resume checkpoint`・`output etl.order_summary`・`autonomy attended`）

参照実装は、Workspaceがこの`run-plan`を宣言しているとき、**読み取り前に**宣言と実装を突き合わせます。

| 突き合わせる欄 | 一致しないときの答え |
| --- | --- |
| 操作と順序（3段・この順） | 何番目の操作が何であるかを名指して拒否 |
| `resume`（`checkpoint`であること） | `-resume`での実行は拒否（新しい実行は許す。`resume`の宣言が無い/`none`なら`batch-declaration:resume-not-declared`を記録） |
| `concurrency`（空か`singleton`） | 他の同時実行を宣言したら拒否 |
| `key`（業務キー） | `etl.order_row.order_id`と一致しなければ拒否（粒度の違う鍵を同じ計画名で運べない） |
| `output`（出力集合の完全一致） | `etl.order_summary`だけを宣言しなければ拒否（余分な出力は名指して拒否） |

突き合わせは**どのデータを読むより前**に行い、宣言不一致は実行の最初の診断になります（操作順が違いうえに変換表も壊れている入力は、宣言の拒否を返します）。一致したときは、**宣言のID・指紋・意味revisionをrun recordへ束縛**します（`declaredPlanId`・`declaredPlanRevision`）。宣言の変更は意味revisionを変えるため、旧宣言で記録したcheckpointは再開判定で`plan-revision`不一致として拒否されます。**宣言が無いWorkspace**は従来どおり固定契約で動き、`batch-declaration:absent`を`unchecked`に残します（宣言を捏造しません）。
## 出力（W3）

- `order-summary.tsv`: 列順`customer, quantity, amount_jpy`、LF改行、金額はscale 3の十進文字列。内容で決定的。
- `run.json`: runKey・attempt・fenceEpoch・段ごとの状態・件数・出所（入力digest・変換表版）・実行版。試行ごとに変わりうる。
- `manifest.json`: 出力ファイルのSHA-256・member集合・入力Revision。

書き込みは**一時領域へ書いてから最後に公開**し、途中失敗で公開領域へ部分ファイルを残しません。同名の別内容は拒否します。

## 二入口（W5）

同じ関数を直接Go実行（`go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice`）と、CLIの候補入口（`tei batch`、**未採用の候補名**）から呼びます。二入口の比較は五つの列を別々に記録します。

| 比較列 | 直接Go実行 | CLI実行 |
| --- | --- | --- |
| Input | 入力TSVのdigest | 同じdigest |
| Expected | 独立に用意した期待出力 | 同じ期待出力 |
| 実Output | 出力TSVのdigest | 同じdigest |
| 生成Artifact | memberごとのdigest | 同じData output digest。Manifest全体のbyte一致は要求しない |
| 実行版 | 関数を含むBinaryの版 | `cliBuildIdentity` |

**出力digestの一致は、意味の受理でも業務確定でもありません。**

**journalは入口ごとではなくrunKeyごとの履歴である（W7、#4411）。** どちらの入口が実行を完了しても、もう一方の入口の-resumeは同じ記録を照合して同じ拒否（run-completed）を返す。両方向（直接Go完了→CLI拒否、CLI完了→直接Go拒否）を試験で固定し、journalを入口ごとに分けた変異で試験が落ちることを確かめた。

## 実行

```text
go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice \
  -workspace examples/etl-first-slice/workspace \
  -input examples/etl-first-slice/input/orders.tsv \
  -out <dir>
```

**再開判定（W7、#4411）も直接Go入口に旗がある**（2026-12-08）：

```text
go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice \
  -workspace examples/etl-first-slice/workspace \
  -input examples/etl-first-slice/input/orders.tsv \
  -expected examples/etl-first-slice/expected/order-summary.tsv \
  -rates examples/etl-first-slice/input/rates.tsv \
  -rate-base-currency JPY -rate-fiscal-year 2026 -rate-month 4 \
  -out <dir> \
  -resume -resume-journal <dir>/run-journal.jsonl
```

- `-resume-journal`を名指すと、公開成功のたびに`run-journal.jsonl`へ追記する（`runlog.File`そのまま）。
- `-resume`と一緒に名指すと、開始前にjournalの最終記録と版を照合する。同一版の完了済み実行は`run-completed`で拒否され、応答は`verdict: refused`・終了コード3・出力ディレクトリには何も書かない。
- `-resume`に`-resume-journal`が無い場合は引数として拒否する（終了コード2）。
- `-resume`なしの実行はjournalに書かず、従来どおり無条件で開始する。

**`-workspace` は例の作業領域を指します。** 2026-12-03 までここは `reference/workspace` と書かれていましたが、その作業領域は `etl.order_row` を宣言していないため `Data "etl.order_row" is not defined` で失敗します。

```text
go test ./tools/reference-etl-batch-slice -count=1
```

## 公開一式の読み戻し（#4411 W7受入の(2)）

`VerifyPublished(dir)`が、公開済みの一式を読み戻し、**run.jsonが記録した入力・rate・規則の由来と、実際にdisk上にあるmember**を照合します（`publication.go`）。検査を別の答えとして返し、一つに畳みません。

| 検査するもの | 実際に照合する情報 |
| --- | --- |
| Manifest自体の整合 | `manifest.json`のdigestがmember一覧と一致するか（`Manifest.Verify`） |
| 実memberの状態 | manifestが挙げる各memberの実ファイルの存在・digest・byte数（欠落・改変は`Problems`に名指し） |
| 世代の一致 | `run.json`と`manifest.json`の`inputRevision`が同じ非空の値か（食い違いは世代混在として名指す） |
| Recordとmanifestの束縛 | `run.json`の`Summary`欄のdigest・byte数がmanifestの同名memberと一致するか |

読み戻しは**Consumerによる実読取ではない**し、`VerifyPublished`の無問題は「この一式を誰かが読んだ」ことを意味しません。manifestの無いディレクトリは公開一式ではなく、読み戻しで一式を捏造しないためエラーとして返します。

**部分公開の昇格を拒否する負例：** 完了済みのsummaryが残る出力先で部分実行を公開しようとすると、`PublishPartial`は`order-summary.tsv`が既に存在することを名指して拒否します（この実行が作っていないsummaryの隣に部分一式を置き、残ったbyteを「この実行の完成結果」として読めるようにしない）。また、先頭memberが既存と同byteで通った後、後続memberが衝突した公開は**何も書かず**に拒否され、旧attemptの一式がbyte一致で残ります。

**journalとの照合（W6受入表の「実行由来」行）：** `VerifyPublishedJournal(dir, journal)`が、公開一式のrun.jsonと、実行が追記したjournalを`JournalRecord`と同じ写像で突き合わせます。run keyがjournalに在ること、セット自身のattemptのstatus・fence・plan/source revisionが一致すること、そしてjournalの最終記録がセットより先のattemptに進んでいないことを別々に答え、食い違い・履歴の不在・経過（セットは古いsnapshot）を`Problems`に名指します。journalは実行版（build identity）を運ばないので、実行版の対応はrun.json自身の`Identity`欄が名指すものであり、この照合では比べません（列の形は`#1130`の担当）。

## この版で未実施のこと

- REST/OData・メッセージからの取得（`#1656`/`#2542`）。実DB読取は**実装済み**（上の「実データベース読取」の節）で、実PostgreSQL DSNゲート試験は`.github/workflows/tei-etl-quality-postgres-ci.yml`がCIで実行する
- ストリーミング・差分・増分（設計§5の比較のみ）。チャンクは**有資格merge（N-03）が部品として実装済み**（試験だけ。`Run`は方式を選ばない——チャンク取得源が無いため）
- 再開・回復の**残り**（W7、`#4411`）：**`-resume-journal`による級つきの再開判定は実装済み**（`-resume`がjournalの最終記録と版を照合し、不一致は`CHECKPOINT_*`の条件つきで拒否する。実装は`journal.go`と`resume.go`、CLIの`tei batch -resume`）。**判定の精度（#4411受入の(1)）：** 必須の版（plan/source revision）は片側だけでも両側空欄でも一致扱いにしない。journalが運ばない入力digest・出力世代は両側が値を持つときだけ比較し、比べられない条件は`ResumeDecision.NotCompared`として名指す（「出力が不要」と「出力を観測していない」を区別する。revision列の形は`#1130`の担当）。**回復規則との接続：** journalの記録が`runlog.Record.Unresolved`（効果が適用されたか分からないまま終わった操作）を持つとき、判定は級の宣言に関わらず`unresolved-steps`で拒否しlookup firstを要求する——`internal/execution.RunPlan`の回復規則の耐久状態を、この判定が迂回しない。入口からの再開はfencingの証明がない限り`attempt-fence`で拒否され、出力・journalともに何も書かない（`#4194` W8）。**失敗回復の照会（Receipt lookup）は実行経路へ接続済み：** journalの記録が`unresolved`を持つとき、Runは`DecideResumeWithLookup`を通り、呼出し側が`Request.EffectLookup`で供給した観測で未解決ステップを解決する。観測が`applied`／`not-applied`なら再開は進み（EffectReportedとして`run.json`の`resumeEffectState`に残る）、`unknown`は丸めず拒否する（N-07）。観測を供給しない場合は従来どおり`unresolved-steps`で拒否する。非冪等外部作用とCommit結果不明の照会は外部のreceipt（`#1174`）であり、このsliceは観測を持たない——**残るのは外部Effectの委任（W8、`#4194`）と外部receiptの正本化（`#1174`）**
- EKI・既存Hostへの委任（W8、`#4194`）
- CLIサブコマンド名の正式採用（O-02はOwner判断。候補名`batch`は`acceptedCommands`へ入れない）
- Consumerによる実読取・Pin・複数memberの原子的公開（`#2604`）

## 独立Expected

`examples/etl-first-slice/expected/`の期待値は**実装出力から生成していません**。手計算で固定し、実装がそれに一致することを`expected_test.go`が検査します。負例はN-01・N-02・N-04（入力切断部分）・N-08・N-11を対象にします。
