# 設計資産をフィーチャ単位に分ける

この文書は、TEI の `*.tei.md` が増えたときに、どこから読み、何がどこにあり、何が何に依存するかを保つための入口です。設計判断と未決事項は[設計資産のフィーチャ単位モジュール化](../plan/design/PROJECT_INDEX_AND_FEATURE_MODULES_2026-12.md)にあります。

## いつ使うか

- `semantic/` の文書が数枚を超え、初めての人が最初の一枚を選べない。
- 一つの機能の意味と規則を、複数のディレクトリにまたがって置いている。
- 別の単位の型や規則を読んでいるのに、その依存がどこにも書かれていない。
- ファイルを動かす前に、影響する単位を知りたい。

索引が無い作業領域は**不正ではありません**。一つの `*.tei.md` だけの案件は、そのまま `tei validate` と `tei view` で使えます。索引は、読む道が増えたときに一枚ずつ足します。

## 最小の索引

`semantic/sales/index.tei.md` を置きます。

```markdown
# 販売

受注から出荷までの意味と、その検証規則をまとめる。

<!-- tei: feature sales -->
| item | value |
| --- | --- |
| title | 販売 |
| summary | 受注と出荷の意味、およびその検証規則をまとめる。 |
| entry | order.tei.md |
| entry | rules/validation.tei.md |
```

- ファイル名は必ず `index.tei.md`。`semantic` 配下に置きます。
- 印の直後に、`item` と `value` の 2 列の表を置きます。
- `title` と `summary` は必須です。`entry` は最初に読む文書、`requires` は別の単位への依存です。
- `entry` は索引のあるディレクトリからの相対パスで、自分の所有する文書だけを書きます。**省略できます。** 省略した場合、この単位が所有する文書をパス順に読む既定の順序になり、`derived: true` として投影されます。所有ファイルの列挙を索引へ書き写す必要はありません。

この索引を一枚足すと、`semantic/sales` のファイルは `sales` が所有し、それ以外のファイルは「まだ索引の無いファイル」として残ります。警告は、索引を持つソースルートの中だけに出ます。

## 入れ子にする

```text
semantic/
  index.tei.md                 design
  domain.tei.md                design が所有
  sales/
    index.tei.md               sales
    order.tei.md               sales が所有
    pricing/
      index.tei.md             pricing
      price.tei.md             pricing が所有
```

子の索引を足すと、そのディレクトリのファイルは子が所有します。親の `index.tei.md` は書き換えません。`sales/index.tei.md` に `parent` を書かなければ、`semantic/index.tei.md` が親になります。

## 意味的階層をディレクトリと分ける

```markdown
<!-- tei: feature rules -->
| item | value |
| --- | --- |
| title | 販売規則 |
| summary | 販売の判断に使う規則。 |
| parent | sales |
```

`semantic/rules/index.tei.md` は `semantic/rules` のまま、読み順と依存の木では `sales` の子になります。ファイルを動かす必要はありません。

## 依存を書く

```markdown
| requires | customer |
| requires | customer.customer |
```

- フィーチャ ID（`customer`）は単位への依存です。
- 意味 ID（`customer.customer`）は、その Data などへの依存です。
- 同じ ID がフィーチャと意味の両方にあると、フィーチャとして扱い、警告を出します。フィーチャ ID に一致せず、複数種別の Subject が同じ ID を持つ場合は、参照先を選ばずエラーを出します。観測した参照は残します。
- 存在しない ID はエラーです。宣言した依存がこの Load で観測されなくても、宣言は消さずに警告を出します。

## 読む順を得る

```text
tei project-index -workspace <work-dir>
tei project-index -workspace <work-dir> -format text
tei project-index -workspace <work-dir> -format markdown
```
`-format text` は、端末でそのまま読める入口の一覧です。
```text
設計資産: 3 フィーチャ (indexed)
根: design

読み順:
1. [design] 設計資産 — 深さ0
   販売と顧客の意味をまとめた作業領域の入口。
   索引: semantic/index.tei.md
2. [customer] 顧客 — 深さ1
   顧客の識別子と名前の意味。
   索引: semantic/customer/index.tei.md
   最初に読む: semantic/customer/customer.tei.md
...
参照:
- sales -> customer.customer (subject) 宣言・観測
    根拠: semantic/sales/capability.tei:5
指摘: なし
被覆: 6/6 ファイルを所有
```

JSON の `result.startHere` が、根から子への読み順です。各要素の `summary` を読み、自分の課題に合う最初の単位で止まり、`file` の索引と `entries` の文書を開きます。

`result.features` は単位ごとの所有ファイルと子、`result.references` は依存（`declared` は索引の行、`observed` はこの Load の Source Index）、`result.findings` は直すべき点、`result.coverage` は所有の被覆です。`features[].requires[]` と `references[]` の `kind` は辺の分類（`feature`／`subject`）、追加の `subjectKind` は宛先の種別です。フィーチャ宛てなら `feature`、意味 Subject 宛てなら Source Index が解決した kind（例 `semantic-data`）を示します。型付き参照の結合は、requirement では `(subjectKind, id)`、reference では `(subjectKind, to)` を使います。古い記録に `subjectKind` が無い要求が現在も同じIDの `subject` 辺なら、対象種別を比較できず、その要求IDを記録比較の `unchecked` に示します。従来の `id`／`to` は変わらず、`kind` は辺の分類であり意味Subject同士の同一視には用いません。観測のみのフィーチャ参照も `subjectKind: "feature"` を持ちます。`mode` が `unindexed` のときは、索引がまだ無いだけです。

## 一つの単位を追う

```text
tei project-index -workspace <work-dir> -trace sales
tei project-index -workspace <work-dir> -trace sales -format text
```

`-trace` は、feature ID が指す一つの単位について、根からその単位までの階層、下位単位、最初に読む文書、所有ファイル、`requires`、入ってくる参照と出ていく参照、`startHere` での読み順、読取り経路の索引に付いた findings と索引全体のエラーを返します。重複IDの後続定義など、経路外のエラーも隠しません。エラーの所在は `path` で区別し、すべてが選択したフィーチャの指摘という意味ではありません。全体の木を読まずに「この単位はどこにあり、何を読み、誰が読むか」を確かめる入口です。

```text
フィーチャ: sales (販売)
読み順: 3 番目
索引: semantic/sales/index.tei.md

階層:
[design] 設計資産 (深さ0, root)
  └ [sales] 販売 (深さ1, directory)

最初に読む:
  semantic/sales/order.tei.md

参照:
  -> customer.customer (subject) 宣言・観測
    根拠: semantic/sales/capability.tei:5
```

- `-trace` を省略すると全体を表示します。明示的な空文字は終了コード2で拒否します。
- 未知の feature ID は、空の地図ではなく `PROJECT_INDEX_FEATURE_UNKNOWN`（終了コード1）で返します。存在しない単位を作りません。
- `-trace` と `-format text` の組は、同じ `Trace` を端末向けに書くだけです。第二の計算ではありません。
- `incoming` は選択したフィーチャを宛先とする `kind: feature` の辺だけです。`outgoing` はそのフィーチャを始点とする既存の辺です。
- `declares` は互換のためIDだけを示します。kind を保った結合では `declaredSubjects`（`kind`・`id`）を使います。二つの配列は別々に整列され、順番で対応付けるものではありません。`readers` は各行に `subjectKind` を含む観測読取り箇所です。`requires` に feature と複数の subject が同じIDで候補になると索引ローダーが警告し feature edge を選ぶため、このフィールドから ambiguous subject を特定したとは言いません。**変更範囲はこの Load が読んだ参照だけ**で、散文、生成物、実行時の Consumer は含みません。空は「この投影で読取り箇所を観測していない」という意味で、参照が存在しないことや変更の安全性を示しません。たとえば Relation の対象を確認するときは、フィーチャの `readers` が空でも、型付きの `tei trace` で Relation から対象Dataへの順方向と、Dataから Relation への逆方向を確認できます。
- `.tei.md` に書いた規則が名指す属性・名前付き演算子入力も `readers` に含めます（#8902 の `MarkdownRuleSubjectUsages` を全件へ広げた `AllMarkdownRuleSubjectUsages`）。**この2種は記録された Source Index に入れず、投影のときに Load の結果と合成します。** 印は Markdown の中のトークンで、改名や編集の対象として機械が書き換えられるものではないためです。表・規則が意味を読むことは、その文書を書き換えられる資格ではありません。
- 決定表の `decision of <演算子>`、`after <演算子>`、`derives ... from <規則>` の印も `readers` に含めます。**表が演算子を名指すことは、その表を書き換えられる資格ではありません。**
- 被覆の数字は読み手に合わせて言い分けます。所有・未所有は**索引された root の中だけ**で数えるので、`plugins`・`applications`・`databases` などの root を持つ作業領域では「11/64 ファイルを所有」だけだと 53 ファイルに所有者が無いように読めます。text は `索引された root（semantic）の 11 ファイルをすべて所有（管理対象 64 ファイルのうち 53 は索引の対象外）` と、三つの数の関係を示します。JSON は従来どおり `managedFiles`・`ownedFiles`・`unowned` を返します。
- `-format text` は、大きな単位でも読めるように要約します。**宣言する意味**は Data・型を名前で示し、属性は件数にまとめます（JSON は全IDを保ちます）。**変更範囲**は「この単位の外から読む箇所」を一件ずつ位置つきで示し、同じ単位の中の参照はファイルごとの件数にまとめます。数が多くても、最初に見るのは外からの読取りです。
- 参照は宣言とこの Load の Source Index の観測だけです。実行時に依存が満たされた証明ではありません。

### 生成に入った規則を、公開された記録から確かめる

`-trace <id> -generation <dir>` は、`tei target -out` が書き残した
`input-record.json` と `codegen-manifest.json` を読み、**その生成がどの設計要素を
下げたか**と、そのうち **この単位（またはその下位）が宣言するもの**を示します。

```sh
go run ./cmd/tei target -workspace examples/dispatch-reasons -out /tmp/gen \
  -rule dispatch.shipment.hold_reason_required
go run ./cmd/tei project-index -workspace examples/dispatch-reasons \
  -trace dispatch.shipment -generation /tmp/gen -format text
```

```
生成への入力（公開された生成記録から）:
  記録: /tmp/gen
  対象: go main、sourceRevision: sha256:…、生成物: 5 ファイル
  この単位が宣言する意味のうち、生成に入った規則:
    dispatch.shipment.hold_reason_required — 規則 …（semantic/dispatch/hold-reason-rules.tei.md:17）
```

次の任意オプションは、記録だけを読む従来の動作を変えずに、生成物メンバーの追加証拠を示します。

```sh
go run ./cmd/tei project-index -workspace examples/dispatch-reasons \
  -trace dispatch.shipment -generation /tmp/gen -generation-members -format text
```

- `-generation-members` を指定しない場合に読むのは**生成器が既に書いた記録**だけです。新しい台帳は作りません
  （`publish.ReadPrevious` で読み、記録の検証も既存のものを使います）。
- **「この規則がこのファイルを生んだ」とは言いません。** 入力記録は下げた規則を並べ、
  manifest は書いたファイルを並べますが、両者を結ぶ辺は記録にありません。ファイル名や
  digest から推定すれば創作になります。この二つの記録だけから言えるのは「この生成はこの規則を
  下げた」「この単位（またはその下位）はその規則を宣言する」までです。`scope` の交差は
  規則とFeatureの所属を示し、個別生成ファイルへの対応は示しません。
- JSON の `result.generation.inputRecordDigest` は、manifest がこの束の入力記録へ張った
  digestです。`result.generation.manifestFiles[]` は manifest に記録された束の全メンバー
  （`path`・`sha256`・`writer`・任意の `hook`）で、`files` は従来どおりその件数です。
  `-generation-members` を使わない場合、これらは**束単位**の情報であり、個別規則と個別ファイルの
  因果関係や、出力ファイルの現在のbytesがdigestと一致することは主張しません。旧manifestにinput digestが無い場合、
  `inputRecordDigest` は省略されます。
- `-trace <id> -generation <dir> -generation-members` は追加で、manifestが列挙する各メンバーを読み、
  読み取ったバイト列を記録済みのSHA-256と照合します。すべて一致した場合に限り、JSONの
  `result.generation.memberEvidence.manifestListedBytesMatchedRecordedDigestsWhenRead` が `true` となり（旧manifestで入力記録が無ければ、ファイル照合はできますが規則との照合はありません）、
  `members[]` にパス、ダイジェスト、生成ヘッダーから読み取った `headerIds`、およびヘッダーIDと一致した入力記録上の
  規則の種別・ID（`recordedSubjectsNamedByHeader`）を示します。テキスト形式でも別節に表示します。一つでも読み取り不能、またはダイジェスト不一致なら、
  投影を出力せず `PROJECT_INDEX_GENERATION_FAILED`（終了コード2）で拒否します。`-generation-members` には `-trace` と `-generation` の両方が必要です。
- `memberEvidence` は**読み取り時点**でのmanifest列挙メンバーと記録ダイジェストおよびヘッダーIDの照合です。
  ヘッダーIDが規則を示す証拠は、規則がそのファイルを生成した因果関係の証明ではありません。規則との一致には、生成記録にある規則IDと種別を使います。
  ヘッダー形式はIDの構文や生成主体の認証までは検証せず、読み取った文字列と記録済み規則IDを照合します。ファイル内容はハッシュ照合後に変わり得るため、これも読取り後の現在性の保証ではありません。
  古いSourceや別Workspaceに対する記録のままなら、ヘッダー証拠は履歴として別節に表示しても、現在の単位・下位への所属は未判定のままです。
- 交差は `scope` で区別します。`unit` は対象の単位自身の宣言、`subtree` は**下位**の
  宣言です。親は自身でほとんど意味を宣言しないので、下位を見ないと「この生成は何も
  下げていない」と読めてしまいます。
- 交差が空のときは「この単位もその下位も、この生成が下げた規則に含まれない。生成物が
  意味を読まないことの証明ではない」と述べます。
- 対象言語は Go でも C でも同じ記録形式です。`tei target -target c -out …` の記録でも
  `対象: c tei` として同じ投影が使えます。
- 記録が読めないときは**投影を一切書かずに** `PROJECT_INDEX_GENERATION_FAILED`
  （終了コード2）で拒みます。半分答えた trace は、答えないより悪いためです。
- JSON では `result.generation`（`directory`・`target`・`sourceRevision`・`files`・
  `inputRecordDigest`・`manifestFiles[]`・`rules[]`（`subject`・`artifactPath`・`range`・`role`・`scope`））として出ます。
  `-generation` を渡さない trace の JSON は変わりません。

### 記録が「いまの版」のものかを必ず言う

`input-record.json` は読んだ版（`sourceRevision`）と Workspace の manifest digest を
記録しています。投影はそれを**いまの Load と比べ**、次の三つを言い分けます。

```
版: 現在の Source と同じ版の生成（sourceRevision が一致）
版: **記録は別の版の Source から作られた**（現在: sha256:…）。現在の索引での所属は判定しない
版: manifest の一致を確認できない（記録: sha256:…）
```

`scope` は manifest と Source の両方が一致するときだけ判定します。一致しない場合も、
JSON には生成記録の規則と記録時の位置を残しますが、`scope` は付けず、テキストでは所属を
「未判定」とします。manifest の不一致だけでは、同じ作業領域の manifest が編集されたのか、
別の作業領域から来た記録なのかは分かりません。

JSON は `recordedManifestSha256`・`manifestMatches`・`currentSourceRevision`・
`sourcesMatch` を返します。


この節は変更範囲とは別です。変更範囲は Source の読取りを述べ、こちらは**公開された生成の
入力**を述べます。二つの問いは別なので、同じ欄に混ぜていません。

この投影は「どこから読むか」を答えます。実装済み・検証済み・実行時に依存が満たされることは答えません。それらは `tei validate`、`tei status`、実際の実行と、別の検証根拠で確かめます。

### 操作の面（CRUD）を、同じトレースで両方向に読む

`-trace <id>` は、その単位が宣言する意味を**対象にする操作**（逆方向）と、その単位が
宣言する **Application の操作**（順方向）を、既存の Operation Surface
（`tei operations` と同じ導出）から示します。

```
CRUDと操作（Operation Surface から導出）:
  対象の Application: exception_register・governance_administration
  この単位（またはその下位）が宣言する Data を対象にする操作（逆方向）:
    list governance.approval ← exception_register（由来: derived）
    read governance.approval ← exception_register（由来: derived）
  この単位（またはその下位）が宣言する Application の操作（順方向）:
    なし（この面の導出が対象を名指していない。使用が無いことの証明ではない）
  限界: この投影は Operation Surface の導出であり、実装・実行・自律・Owner受理の証明ではない
```

- **Operation Surface は Workspace から導出**されるので、Data を対象にする操作はこの
  Workspace の canonical ID で照合できます。三要素モデル内の ID とは照合しません。
- 標準部品が追加する操作は順方向に表示されます。対象は標準部品であり、同じ ID の Data が
  あっても逆方向の Data の一覧には含めません。表示は実行権限を与えません。
- 逆方向は「この Data を読む・書くのは誰か」、順方向は「この Application は何を操作するか」。
  別の問いなので、節を分けています。
- 一覧は10件まで。空は「この面の導出が対象を名指していない」であって、
  **使用が無いことの証明ではありません**。
- Application を宣言しない Workspace は「操作の面は空である」と述べます（0件を測定値にしない）。
- JSON は `result.operations`（`applications`・`targeting`・`fromApplication`・
  `authorityLimits`・`notCovered`）です。

### README に差し込む

`-format markdown` は、README にそのまま置ける独立した節を返します。次は
`examples/project-index/nested` の実際の出力で、その README に載っているものと同じです
（`TestTheDocumentedIndexBlockIsTheNestedExampleProjection` が、この節が現在の投影と
一致することを検査します）。

```markdown
<!-- project-index:start -->
## 設計資産の読み順

- [設計資産](semantic/index.tei.md) — 販売と顧客の意味をまとめた作業領域の入口。（読み順 1）
  - [顧客](semantic/customer/index.tei.md) — 顧客の識別子と名前の意味。（読み順 2）
    - 最初に読む: [semantic/customer/customer.tei.md](semantic/customer/customer.tei.md)
  - [販売](semantic/sales/index.tei.md) — 受注と、受注が読む顧客の意味をまとめる。（読み順 3）
    - 最初に読む: [semantic/sales/order.tei.md](semantic/sales/order.tei.md)
<!-- project-index:end -->
```

- 開始・終了マーカーの間だけを丸ごと差し替えられます。周りの散文は触りません。
- リンクは**作業領域のルートからの相対パス**です。README を別のディレクトリへ置く場合は、リンクの基準を読み手が調整してください。
- 見出しは `## 設計資産の読み順` で、README-BDD の BDD 節とは別の見出しです。同じ README に併存させる前提で、BDD の節探索にこの節を BDD として読ませません。
- **節が古くなったことは検査で分かります。** `cmd/tei/project_index_readme_test.go` の `TestEveryIndexBlockInTheExamplesIsTheCurrentProjection` が、`examples/` 配下で `tei.workspace.yaml` と隣り合う README の `project-index:start`／`end` の間を**現在の投影と丸ごと比べ**、ずれていれば作り直すべき内容を示して落ちます。マーカーの無い README は対象外なので、読み順を載せない選択は自由です。
- 生成した節は投影です。索引を直したら同じコマンドで作り直してください。手で書き足した行は検査で落ちます。

`project-index` の指摘は `tei validate` からも見えます。`index.tei.md` が管理対象に無いファイルを `entry` で名指すような**読めない索引は `validate` が error として返し、`ok:false`・終了コード1** になります（`indexFindings`）。重複した `entry` のような助言は warning で、`ok:true` のままです。索引は任意なので、索引の無い作業領域の検証結果は変わりません。

### 変更範囲が長くなったら、位置は JSON に残して要約する

同じ単位の意味を、一つのファイルが何十箇所から読むことがあります（共有規則・共有データ）。
`-format text` は、外からの読取りが**5 件を超えたら**、位置を一件ずつ並べる代わりに
「N 件（M 単位・K ファイルから。位置は JSON の `readers`／`subtreeReaders` にある）」と
数え、単位ごと・ファイルごとの件数を書きます。

```
80 件（1 単位・1 ファイルから。位置は JSON の subtreeReaders にある）
  watch から 80 件
  semantic/watch/reader.tei.md から 80 件
```

読者が最初に要るのは「誰がどこから手を伸ばしているか」と「どれくらいか」であり、
バイト位置の一覧ではありません。位置は JSON に残るので、必要な呼び手は正確な箇所を
取れます。5 件以下は一件ずつ位置つきで示します（小さい範囲ではその方が正確に読めます）。

### 親の単位では、下位の意味が外から読まれるかを示す

親の単位自身のファイルはほとんど意味を宣言しません（規則もデータも子にあります）。
そのため親の **変更範囲（この単位の外から読む箇所）** は空になり、「この下位を変えても
何も起きない」と読めます。そこで子を持つ単位には、**下位を含む変更範囲**を別に示します。

```
下位を含む変更範囲（この単位の下が宣言する意味を、外から読む箇所）:
  下位が宣言する意味: 4 件
  platform.contract.contract_id <- watch (使用) semantic/watch/reader.tei.md:7
```

- 数えるのは**下位（子孫）が宣言する意味**と、それを読む**下位の外**の箇所です。
  下位の中にある読取り箇所はこの一覧には出しません。これは観測箇所による絞り込みであり、変更の影響が下位に限られることを示しません。
- 空のときは「下位の外から読む箇所は観測されていない。未使用の証明ではない」と述べます。
- 自身の変更範囲とは**別の節**です。二つの答えは別の問いに答えているので混ぜません。
- 子を持たない単位（葉）では節ごと出ません。
- JSON は `subtreeDeclares`（件数）と `subtreeReaders`（`subject`・`feature`・
  `artifactPath`・`role`・`range`）を返します（0 件なら `omitempty` で省かれます）。

### 親の単位では、下に何があるかを数字で示す

大きな構成の入口では、`-trace <親のID> -format text` の **下位フィーチャ** が
「この単位の下に N 単位（最大深さ D）、直下 M」と件数を述べ、各子に
「下に何単位あるか」と「最初に読む文書」を添えます。直下が十を超えるときは
十件で切り、残りを `…他 N` と書きます。

一つの根の下に四十の単位がある作業領域では、名前だけを並べた一覧は
読み順の計画になりません（どの子が三単位なのか三十単位なのか分からないためです）。
件数と最初の文書があれば、読者は「まずこの子を読む」を決められます。

### 索引が無いときに、次に置く場所を知る

索引の無い作業領域は正常ですが、大きな設計資産では「索引は任意です」だけでは
次の一歩が分かりません。`-format text` は、索引を置けるディレクトリと
そのファイル数を並べます。

```
索引の候補（`.tei`／`.tei.md` を持つディレクトリ。source root: semantic）:
  semantic/customer（1 件）
  semantic/repair-intake（1 件）
  semantic/sales（3 件）
  semantic/security（2 件）
一つ置くと、そのディレクトリが一つの単位になり、所有と読み順が投影されます。
```

候補は**索引が実際に読まれる root に限ります**。`reference/workspace` の
`applications/order-entry/patterns` に `index.tei.md` を置く実験では、
投影は `unindexed` のままで読まれませんでした。索引は `.tei.md` を読む
authoring の root にだけ置けるので、`.tei.md` を持つ root だけを候補にします
（`.tei` しか無い root では「候補なし」と明示します）。候補は**助言であって
フィーチャではありません**。`index.tei.md` が宣言するまで、そのディレクトリは
単位になりません。JSON の契約は変わりません。


### 記録した地図と比べる

```text
tei project-index -workspace <work-dir> > project-index.json
tei project-index -workspace <work-dir> -recorded project-index.json
```

`-recorded` は、記録した地図と現在の投影を比べ、`status` を `current` か `stale` で返します。差分は `workspace-identity-moved`、`feature-added`、`feature-removed`、`feature-moved`、`parent-changed`、`title-changed`、`summary-changed`、`source-added`、`source-removed`、`entry-added`、`entry-removed`、`entry-modified`、`requires-changed` です。`title-changed`・`summary-changed` は読取り入口の案内変更、`parent-changed` は投影された親IDの変化です。索引ファイルを移動しなくても検出します。`requires` はIDの集合、辺の `kind`（`feature`／`subject`）、さらに両方の記録にある場合は `subjectKind`（意味Subjectの種別）を比較します。同じIDの辺の `kind` が変わった場合、または subject 辺の型付き宛先が変わった場合は、対象IDごとに一件の `requires-changed` を返します。古い記録に `subjectKind` が無い要求が現在も同じIDの `subject` 辺なら、対象種別を比較できず、その要求IDを記録比較の `unchecked` に示します。追加・削除はID集合の差として別に示します。`current` は照合した項目に差がないという意味であり、意味の同値性や並行変更の統合可否は判定しません。

```json
{
  "status": "current",
  "workspace": {"checked": true, "matched": true},
  "recorded": {"features": 3, "managedFiles": 6},
  "current": {"features": 3, "managedFiles": 6},
  "drifts": [],
  "remediation": {"candidates": [], "note": "..."},
  "unchecked": ["source-content-moved: ...", "references: ..."]
}
```

- `status: stale` は成功（終了コード0）です。失敗と現在性の差を混ぜないため、呼び出し側が `status` を見て判断します。
- 記録側に `workspace` が無い場合は `workspace.checked:false` とし、所属を確立したとは書きません。
- 地図は**パスを持ち、バイト指紋を持ちません**。同じパスの中身だけが変わった場合は検出しないため、`source-content-moved` は `unchecked` に残します。バイトの現在性は `tei source-status` が担当します。
- 候補は `refresh-recorded-project-index` だけで、記録の書き換え・Sourceの変更・Consumerの読取りは行いません。

### 並行変更を共通の基点から確認する

分岐前に同じ作業領域から `project-index` と `source-index` の JSON を記録します。各候補と手動統合後の作業領域を、同じ基点の記録とそれぞれ照合します。

```text
tei project-index -workspace <candidate> -recorded <base-project-index.json>
tei source-status -workspace <candidate> -recorded <base-source-index.json>
```

親だけを移した候補では地図に `parent-changed` が出ます。同じパスの設定値だけを変えた候補では地図は `current`、Source の照合は `source-content-moved` です。両方を手で反映した候補では、地図は親の変更を、Source の照合は変更した二つのファイルを示します。地図が `current` でも、Source の変更がないとは限りません。

同じ設定を一方で `0.11`、もう一方で `0.12` に変えた場合も、両方の地図は `current` です。Source の照合では基点の指紋が一致し、同じパスに対する候補の指紋が異なります。これは同じファイルを確認すべき手掛かりであって、指紋だけでは同じ業務項目を変えたかどうかは分かりません。

どちらも二時点の照合であり、三者統合や業務上の競合判定は行いません。`tei three-element merge` の統合案は別入力の三要素モデル JSON に対するもので、Workspace の設計ファイルを統合するものではありません。変更箇所を絞った後は、その宣言・規則と観測済みの参照を読み、対象の業務例を別に検証します。

## 直すときの目安

| 見つけたもの | 意味 | 次にすること |
| --- | --- | --- |
| `FEATURE_INDEX_ENTRY_MISSING` | `entry` のパスが管理対象ファイルに無い | パスを直すか、ファイルを戻す |
| `FEATURE_INDEX_ENTRY_NOT_OWNED` | 別の単位の文書を `entry` に書いている | 自分の所有文書を書く。親子は `parent` で表す |
| `FEATURE_INDEX_PARENT_UNKNOWN` | `parent` の ID が無い | ID を直す。ディレクトリの親に一時的に戻る |
| `FEATURE_INDEX_PARENT_CYCLE` | 親の連鎖が循環している | 一辺を外す。循環は木にできない |
| `FEATURE_INDEX_REQUIRE_UNKNOWN` | `requires` の ID が無い | 意味 ID かフィーチャ ID を確かめる |
| `FEATURE_INDEX_DEPENDENCY_UNDECLARED` | 実際に読んでいるが `requires` が無い | `requires` を足すか、共有単位へ移す |
| `FEATURE_INDEX_DEPENDENCY_UNOBSERVED` | 宣言はあるが、この Load では読まれていない | 宣言を残す。観測はこの Load の事実だけ |
| `FEATURE_INDEX_FILE_UNOWNED` | 索引を持つルートに、所有先の無いファイルがある | そのディレクトリに索引を足すか、所有単位の下へ移す |

警告は「誤り」と「まだ分類していない」を区別しません。メッセージ本文と `path` を読み、意味の誤りか移行の途中かを人が決めます。

## 索引を書くときの注意

- 索引は意味の正本ではありません。Data・Rule・Operator は従来どおり各 Source に書きます。
- 索引の散文と表が食い違うとき、機械が読むのは表だけです。散文は入口の説明として書きます。
- `summary` は「この単位が何のためか」を一文で書きます。ファイル名の言い換えでは、初見者は選べません。
- `entry` の順序は、著者が意図した読み順です。順序を変えると `startHere` も変わります。既定のパス順で足りるときは `entry` を書かず、所有から導出させます。順序自体が設計判断のときだけ書きます。
- 索引を足しても、既存の `*.tei.md` の意味は変わりません。`tei validate` の結果が同じであることを確かめてから次へ進みます。
