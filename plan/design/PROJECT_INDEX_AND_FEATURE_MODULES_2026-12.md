# 設計資産のフィーチャ単位モジュール化と `index.tei.md`

## 1. 役割と正本との関係

この文書は、TEI の設計資産（`*.tei.md`）を**フィーチャ単位**に分割し、各単位の `index.tei.md` から階層・読み順・所有・参照をたどる構成の設計を定めます。対象は設計資産の構成そのものであり、Data・Rule・Operator の意味を定義し直す文書ではありません。意味の正本は従来どおり各 Source と World にあります。

この文書が決めること:

- `index.tei.md` の v0 形式と、そこから何を読み、何を読みないか
- フィーチャの物理階層と、宣言による意味的階層の関係
- ファイル所有と参照（宣言・観測）の扱い
- 単一の `*.tei.md` から大規模な作業領域まで、同じ規約で段階的に拡張する道
- 初見者が「どこから読むか」を機械可読に得る投影 `tei project-index`

この文書が決めないこと:

- 意味の受理、Build、実行、運用の状態
- 既存作業領域の全面移行や、ファイルの自動移動
- 索引の自動生成・自動更新（v0 では読取り専用の投影だけを持つ）
- Studio／Web 画面への表示

**現在の状態**: 形式・読取り・投影・CLI 登録・回帰試験を #9047 のstack branchで実装し、PR head `d6bfc2774e05b90651ea67b02d211b65415ad49f` の必要CI（repository-healthを含む）が成功しています（[PR checks](https://github.com/hat47x/tei-platform/pull/9047)、[repository-health実行](https://github.com/hat47x/tei-platform/actions/runs/50253256403)）。このheadには `workspace.ReadStandardDeclarations` へのcurrent-main API適応も含みます。PR #9047 はまだopenで、先行PRとのstack統合と人による初回利用者検収は未実施です。実案件の大規模作業領域での観測、およびStudio／Web画面へのProject Index表示も未実施です。

## 2. なぜ必要か

TEI の設計資産は、最初は一つの `*.tei.md` で足ります。しかし案件が育つと、次の失敗が起きます。

1. **入口がなくなる** — ファイル名は分かるが、最初にどれを開くか、どこまでが一つの機能かが分からない。
2. **同じ階層を二重に維持する** — フォルダ構成と文書内の目次が別々に更新され、どちらが現在か分からない。
3. **参照が切れる** — 別の単位の型や規則を読んでいるのに、その依存がどこにも書かれていない。移動や改名のときに影響範囲を数えられない。
4. **一部だけ索引化する** — 索引を導入した瞬間に、索引の無いファイルが「違反」として大量に出る。移行が止まる。
5. **投影を正本と誤認する** — 一覧や図が現在の意味の証明であるかのように読まれる。

この設計は、5 を明示的に避けます。`index.tei.md` は**入口と関係の宣言**であり、意味の受理でも、ファイルの現在性の証明でもありません。索引が無い作業領域は不正ではなく、`unindexed` という正常な状態です。

## 3. 用語

| 用語 | 意味 |
| --- | --- |
| フィーチャ | 設計資産の一まとまり。ディレクトリと `index.tei.md` で識別する。 |
| 索引 | `index.tei.md` に書かれた一件のフィーチャ宣言。 |
| 所有 | フィーチャのディレクトリ直下（入れ子フィーチャのディレクトリを除く）にある管理対象ファイルが、そのフィーチャに属すること。 |
| 物理階層 | 最も近い祖先の索引が親になる関係。ファイルを動かさずに得られる。 |
| 意味的階層 | `parent` 行で別のフィーチャを親に指定した関係。ディレクトリをまたげる。 |
| 宣言参照 | `requires` 行に書かれた参照。フィーチャ ID または意味 ID。 |
| 観測参照 | Source Index が実際に読んだ、単位をまたぐ使用。この Load の観測であり、意味受理ではない。 |
| 初見者投影 | `startHere`。ルートから子へ、読み順に並べた入口の列。 |

**フィーチャ ID** は `[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*` の形です（`sales`、`sales.pricing` など）。単一セグメントも許します。業務上の正本識別子に `tei.` 接頭辞を付けない規則は、フィーチャ ID にも同じく適用しません。

## 4. 構成規約

### 4.1 ファイル名と置き場所

- 索引のファイル名は**必ず** `index.tei.md`。別名の文書に `feature` の印を置くと Load は拒否します。索引の所在を検索に頼らせないためです。
- v0 では、索引は `semantic` ソースルート配下に置きます。`semantic` は `tei.authoring/v1` の実装が読む唯一のルートであり、索引も同じ Reader で読めるためです。他のルートの索引化は、そのルートに authoring 言語を束縛する別の設計判断になります。
- 一つのディレクトリに索引は一つ。一つのフィーチャ ID に索引は一つ。
- 索引ファイル自身も、そのフィーチャが所有します。

### 4.2 所有の規則

フィーチャ `F` のディレクトリを `D` とします。`D` の下にある管理対象ファイルのうち、**より深いフィーチャのディレクトリに入っていないもの**が `F` の所有です。

```text
semantic/index.tei.md              design が所有
semantic/domain.tei.md             design が所有
semantic/sales/index.tei.md        sales が所有
semantic/sales/order.tei.md        sales が所有
semantic/sales/pricing/index.tei.md  pricing が所有
semantic/sales/pricing/price.tei.md  pricing が所有
```

`sales` は `pricing` のファイルを所有しません。子の索引を足すことは、所有を一段深くするだけで、親の索引を書き換えません。この性質が、段階的な分割を安全にします。

### 4.3 単一ファイルからの拡張段階

| 段階 | 作業領域の状態 | 投影 |
| --- | --- | --- |
| S0 | `semantic/x/index.tei.md` が無い。`*.tei.md` が一つ以上ある。 | `unindexed`。フィーチャツリーは空。警告なし。 |
| S1 | 一つの索引。そのディレクトリのファイルを所有。 | 一つの根。`startHere` は一件。 |
| S2 | 入れ子の索引。物理階層。 | 親→子の順。所有は最も深い索引。 |
| S3 | 複数の根、または `parent` による意味的階層。 | 森。`startHere` は根から pre-order。 |

S0 を正常とすることは、索引の導入が「全ファイルを一度に分類する作業」ではないことを意味します。S1 の索引を一枚足すと、そのディレクトリだけが所有され、他のファイルは索引の無いルートとして残ります。`unowned` の警告は、**索引を持つソースルートの中**だけに出します。索引の無いルートのファイルを警告にしないのは、段階移行を止めないためです。

## 5. `index.tei.md` v0

### 5.1 完全な例

```markdown
# 販売

受注から出荷までの意味と、その検証規則をまとめる。
この文書は入口であり、意味の定義は各 Source が持つ。

<!-- tei: feature sales -->
| item | value |
| --- | --- |
| title | 販売 |
| summary | 受注と出荷の意味、およびその検証規則をまとめる。 |
| parent | commerce |
| entry | order.tei.md |
| entry | rules/validation.tei.md |
| requires | customer.customer |
| requires | sales.order_line.unit_price |
```

印の直後に表を置きます。表は普通の Markdown 表なので、ツール無しでもそのまま読めます。印 `<!-- tei: feature ... -->` は、表を定義として読むためのものです。

### 5.2 表の規約

| item | 回数 | 値 |
| --- | --- | --- |
| `title` | 1（必須） | 人が読むフィーチャ名。空でない。 |
| `summary` | 1（必須） | 何のための単位か。初見者が自分に関係あるかを判断できる文。空でない。 |
| `parent` | 0 または 1 | 別のフィーチャ ID。 |
| `entry` | 0 以上 | 索引ディレクトリからの相対パス。最初に読む文書。0 行なら、所有する文書をパス順に読む既定の順序を投影が導出し、`derived: true` を付ける。 |
| `requires` | 0 以上 | フィーチャ ID または意味 ID。 |

拒否するもの:

- 表のヘッダが `item` と `value` の 2 列でない
- `feature` 以外の印の語、または ID 以外の余分な語
- 未知の item、空の value
- `title`・`summary`・`parent` の重複、`title`・`summary` の欠落
- `entry` の絶対パス、バックスラッシュ、空のパス区間、`..` によるフィーチャディレクトリの外への移動
- 不正な canonical ID（大文字、先頭数字、`..`、末尾の `.`）

`entry` の `..` を拒否する理由は、親や子のフィーチャを指す経路と、自分の所有文書を指す経路を混ぜないためです。親子はフィーチャツリーで表し、`entry` は自分の所有文書だけを並べます。

### 5.3 散文

表の外の散文は自由です。何を書くかは規約で固定しませんが、初見者向けには次の順を推奨します。

1. この単位が何か（`title` と重複しない説明）
2. どこから読むか（表の `entry` と対応する文）
3. 何を読まないか（境界）
4. 他の単位との関係（`requires` と対応する文）

表と散文が食い違うとき、機械が読むのは表だけです。散文は意味の主張ではなく、入口の説明として扱います。

## 6. 階層の解決

1. `parent` が書かれていて、その ID の索引が存在するなら、**宣言された親**を使う（`parentSource: declared`）。ディレクトリをまたげる。
2. `parent` が書かれていないなら、**最も近い祖先の索引**を親にする（`parentSource: directory`）。
3. `parent` が書かれているが存在しないなら、エラーを報告し、ディレクトリの親へフォールバックする。木は見えるが、宣言は誤りとして残る。
4. 自分自身を親にするとエラー。親の連鎖に循環があると、循環を成す一辺を切ってエラーを報告する。残った鎖は有効な木として投影する。
5. 親の無いフィーチャは根。複数の根を許す。複数の業務領域を一つの作業領域に置くときに、無理に一つの根へ押し込まない。

`parent` の明示は**意味的階層**であり、物理的な移動を要求しません。たとえば `semantic/rules` の索引が `parent = sales` と書けば、ファイルは `semantic/rules` のまま、読み順と依存の木では `sales` の子になります。

## 7. 参照管理

### 7.1 宣言参照

`requires` は二種類を同じ行で書けます。

- **フィーチャ ID**（例 `requires | customer`）— 単位への依存。
- **意味 ID**（例 `requires | customer.customer`）— 特定の Data・型などへの依存。

同じ ID がフィーチャにも意味にも存在する場合は、フィーチャ参照として解決し、`FEATURE_INDEX_REQUIRE_AMBIGUOUS` を警告します。フィーチャ ID に一致せず、同じ ID を持つ複数種別の Subject が存在する場合は、同じ診断コードのエラーを出し、宣言された参照先を選びません。観測参照は種別を含む既存 Subject で照合し、残します。どちらを指すかを著者が決められるよう、ID の付け方を分けるのが望ましいです。

存在しない ID はエラーです。宣言した依存が実際には読まれていなくても、宣言は消しません。観測が無いことを警告として併記します。

### 7.2 観測参照

Source Index から、ファイルの所有フィーチャと、参照先の意味を宣言しているフィーチャを求めます。利用側と宣言側が異なるフィーチャなら、単位をまたぐ観測参照です。

- 宣言されたフィーチャ依存があり、観測参照もある → 一致。`references` に `declared: true, observed: true`。
- 観測参照があるが、宣言されていない → `FEATURE_INDEX_DEPENDENCY_UNDECLARED`（警告）。索引に依存を足すか、共有単位へ移す候補。観測辺は `declared: false, observed: true` として `references` にも載せ、読み手が警告文だけから依存を推測しなくてよいようにする。
- 宣言されたフィーチャ依存があるが、観測参照がない → `FEATURE_INDEX_DEPENDENCY_UNOBSERVED`（警告）。宣言は残す。この Load の観測だけである旨をメッセージに書く。
- 意味 ID の `requires` があるが、その単位のファイルから読まれていない → `FEATURE_INDEX_REQUIRE_UNOBSERVED`（警告）。

観測は**この Load の Source Index**に限ります。実行時の利用、外部 Consumer、過去の版での利用は含みません。したがって「観測されない」は「使われていない」の証明ではありません。

### 7.3 所有と被覆

- 索引のあるソースルートで、どのフィーチャにも属さない管理対象ファイル → `FEATURE_INDEX_FILE_UNOWNED`（警告）。
- 索引の無いソースルートのファイル → 警告にしない（段階移行）。
- `coverage` は管理対象ファイル数・所有ファイル数・所有外の一覧を返す。設計の完全性の指標ではない。

## 8. 初見者のトレーサビリティ

`startHere` は、根から子へ pre-order で並んだ入口の列です。各要素は次を持ちます。

- `id`、`title`、`summary` — 自分に関係ある単位かを判断する。
- `file` — 索引のパス。散文と全体像を読む。
- `depth` — 階層の深さ。根は 0。
- `entries` — 最初に開く文書と、解決済みのパス。

読み方は次の順です。

1. `startHere` を上から読み、`summary` が自分の課題に合う最初の単位で止まる。
2. `file` を開き、散文で境界を確認する。
3. `entries` を上から開く。`entry` の順序が著者の意図した読み順。
4. 別の単位の話が出たら、`requires` と `references` をたどる。宣言と観測のどちらがあるかを見る。

この投影は「どこから読むか」を答えます。次は答えません。

- その単位が実装済みか、検証済みか
- 索引の内容が現在の Source と一致するか（Source Index の照合は別の読み）
- 宣言された依存が実行時に満たされるか

## 9. CLI `tei project-index`

```text
tei project-index -workspace <root>
tei project-index -workspace <root> -trace <feature-id>
```

- 読み取り専用。索引を書かない、Source を変えない、権限を与えない。
- `-world` と位置引数は拒否する。
- `-format json`（既定）は封筒、`-format text` は §8 の読み順を端末向けに書く。テキストも同じ Load・同じ Source Index・同じ `projectindex.Build` の投影であり、第二の計算ではない。
- `-trace <feature-id>` は、同じ `Index` から一つの単位の経路を返す。`feature`、根からの `path`、`children`、`incoming`／`outgoing`、`readingOrder`（`startHere` での1始まり。含まれない場合はJSONで省略し `inStartHere:false`）、経路上の `findings` と索引全体のエラー を含む。未知の ID は空の木ではなく `PROJECT_INDEX_FEATURE_UNKNOWN`（終了コード1）で返す。
- `-json` は既存の封筒コマンドと同じ綴りとして受け、`-format json` と同じ結果を返す。
- `incoming` は宛先が選択したフィーチャIDで `kind: feature` の既存辺だけを返す。`outgoing` は選択したフィーチャを始点とする既存辺を返す。`-trace` は Source Index から `declares`（IDのみの互換一覧。重複IDを含み得る）・型付き`declaredSubjects`（kind・ID。二配列は独立に整列するため位置で結合しない）・`readers`（各readerに`subjectKind`とIDがある）。**変更範囲はこの Load が読んだ参照に限り、散文・生成物・実行時 Consumer を含まない。空は未使用ではなく未観測である。** 決定表の `decision of`・`after`・`derives ... from` は `Result.AllDecisionSubjectUsages` が返す道案内として、`.tei.md` の規則が名指す属性・名前付き入力は `Result.AllMarkdownRuleSubjectUsages`（#8902 の `MarkdownRuleSubjectUsages` を全件へ広げたもの）が返す道案内として、それぞれ合成する。これらは Markdown コメント中のトークンであり、改名・編集の対象として書き換えられるものではないため、記録された Source Index には入れない（`Result.MarkdownRuleSubjectUsages` と同じ扱い）。
- `coverage` は所有・未所有を**索引された root の中だけ**で数える。ほかの root（plugins・applications・databases・environments など）を持つ作業領域では `ownedFiles` と `managedFiles` の差が「所有者の無いファイル」ではないため、`-format text` は索引対象の件数と対象外の件数を分けて示す。JSON の3つの値は変えない。
- 索引の無い作業領域の `-format text` は、索引を置けるディレクトリとファイル数を候補として示す。候補は**索引が実際に読まれる root（`.tei.md` を読む authoring の root）に限る**。`reference/workspace` の `applications/order-entry/patterns` に置いた索引が読まれず `unindexed` のままだった実測に基づく。候補は助言であり、フィーチャではない（JSON の契約は変えない）。
- 変更範囲（自身・下位とも）で外からの読取りが**5 件を超える**ときは、位置を一件ずつ並べず「N 件（M 単位・K ファイルから。位置は JSON にある）」と数え、単位ごと・ファイルごとの件数を書く。共有規則・共有データを一つのファイルが何十箇所から読む場合に、テキストが壁になるため。5 件以下は一件ずつ位置つきで示す（小さい範囲ではその方が正確に読める）。全位置は JSON に残す。
- 子を持つ単位には**下位を含む変更範囲**を別に示す。自身のファイルはほとんど意味を宣言しないため、親の `readers` だけでは「この下位を変えても何も起きない」と読める。`subtreeDeclares` は子孫が宣言する意味の件数、`subtreeReaders` はそれを**下位の外から**読む箇所である（下位内の読取り箇所はこの一覧では省く。この分類は変更の影響範囲を確定しない）。自身の変更範囲とは別の節にし、答えを混ぜない。子を持たない単位では出さない。
- 親の単位の `-format text` は、**下位フィーチャ**に「この単位の下に N 単位（最大深さ D）、直下 M」と各子の下位件数・最初に読む文書を出す。直下が十を超えるときは十件で切り、残りを `…他 N` と書く。四十の子を持つ根で名前だけを並べると、どの子が三単位か三十単位か分からず読み順の計画にならないため。件数は投影が返した同一の地図から数え、Workspace を二度歩かない。
- `-format text` の変更範囲は、**この単位の外から読む箇所**を一件ずつ位置つきで示し、**同じ単位の中の参照**はファイルごとの件数へまとめる。大きな単位では属性・内部参照が数十件になり、そのまま並べると「外から読まれているか」という最初の問いが埋もれるためである。`declares` も Data・型を名前で示し属性は件数にまとめる。全ID・全位置は JSON に残す。
- `-format markdown` は、README に差し込める独立節を `<!-- project-index:start -->` と `<!-- project-index:end -->` で囲んで返す。リンクは作業領域ルート基準。README-BDD の BDD 節とは別の見出しであり、同ファイルに併存させる。`cmd/tei/project_index_readme_test.go` の `TestEveryIndexBlockInTheExamplesIsTheCurrentProjection` が、`examples/` 配下で `tei.workspace.yaml` と隣り合う README の節を現在の投影と丸ごと比べる（#8817 の実装そのものではなく、README に載せた読み順が投影からずれないことの結合）。マーカーの無い README は対象外。
- `-recorded <map.json>` は、`tei project-index` が書いた封筒または `result` を読み、現在の投影と比べる。`status` は `current` か `stale`、差分は `workspace-identity-moved`・`feature-*`・`entry-*`・`requires-changed`・`source-*`。`requires-changed` は、同じIDの辺分類（`kind`）か、両方の記録に存在する subject 辺の `subjectKind` の変更を ID ごとに報告する。古い記録に `subjectKind` が無い要求が現在も同じIDのsubject辺なら、辺分類は照合するが対象Subject種別は推測せず、その要求を `unchecked` に列挙する。`status: stale` も終了コード0で、現在性の差をプロセスの失敗と混ぜない。地図はパスを持ちバイト指紋を持たないため、同一パスの内容変更は `unchecked` に残し、バイトの現在性は `tei source-status` が担当する。
- 封筒は `schemaVersion: tei.cli.project-index/v0`、`ok`、`result`。`-trace` の `mode` は `trace`。
- 全体投影の `result.mode` は `indexed` または `unindexed`。一単位投影では封筒の `mode` が `trace` となり、`result.mode` は持たない。
- `result.features` は索引のファイル順。各要素は `id`、`title`、`summary`、`file`、`dir`、`parent`、`parentSource`、`depth`、`entries`、`requires`、`files`、`children`。`entries` の各要素は `path` と、`entry` 行由来なら `declaredEntry: true`、所有から導出したなら `derived: true` を持つ。`requires[]` の `kind` は辺の分類（`feature`／`subject`）、`subjectKind` は宛先種別（`feature`、または Source Index が解決した意味 Subject kind）を示す。
- `result.references` は依存辺の一覧。`kind` は `feature` または `subject`、`subjectKind` は `requires[]` と同じ宛先種別である。これらの `subjectKind` は加算的な JSON 欄で、従来の `id`／`to` を変えない。古い記録では省略され得て、その場合は未知として扱い、対象を推測しない。`declared: false, observed: true` は、`requires` に無いがこの Load で観測した単位依存であり、警告と対で載る。その参照にも `subjectKind: "feature"` を出す。
- `result.findings` は `code`、`severity`、`message`、`path`、任意の `range`。エラーを先に、パスと位置で安定に並べる。
- `result.coverage` は `indexedRoots`、`managedFiles`、`ownedFiles`、`unowned`。
- `result.startHere` は §8 の入口列。
- `workspace` は読んだ作業領域の識別子。

終了コード:

- `0` — 投影できた。`unindexed` も 0。警告だけの `indexed` も 0。
- `1` — `-trace` が指す feature ID が地図に無い。
- `2` — 引数違反、または作業領域の Load 失敗・Source Index 構築失敗。

`findings` にエラーがある場合も投影自体は返します。木を見て直せるようにするためです。エラーの有無で終了コードを変えるのは、呼び出し側の契約を別に決める必要があります（v0 では `ok: true` のまま）。

## 10. 検査

実装した検査（このブランチで実行）:

| 対象 | 検査 |
| --- | --- |
| 表の読み取り | `internal/syntax` の `TestFeatureIndex*`。必須項目、重複、未知 item、ID、entry の絶対パス、`..`、バックスラッシュ、空区間、ヘッダ。 |
| Load への接続 | `internal/workspace` の `TestLoad*Feature*`。索引の収集、`index.tei.md` 以外の拒否、一文件二索引の拒否、World を変えないこと。 |
| 木・参照・被覆 | `internal/projectindex` の各試験。S0〜S3、所有、宣言 parent、親不明、循環、entry、参照の宣言・観測、被覆、同名衝突、100 フィーチャ深さ 10 の決定性。 |
| CLI | `cmd/tei` の `TestProjectIndex*`、`TestDiscoverySchemaVersionsMatchActualResponses`、コマンド宣言と実行の契約試験。 |
| 常設の例 | `testdata/project-index/` の `single-file`（未索引）、`one-feature`（一枚）、`nested`（親子と観測参照）。CLI 試験が `nested` の `startHere` と `references` を固定する。 |
| 端末向けの入口 | `-format text`。`startHere`、参照、指摘、被覆を同じ投影から書く。 |
| 一単位の追跡 | `internal/projectindex` の `TraceFeature` 試験（経路・子・読み順・未知ID）。`cmd/tei` の `TestProjectIndexTrace*` が `nested` の `sales` 経路、design の子、text 表示、未知IDの終了コード1、非canonical IDの終了コード2、常設例の経路を固定する。 |
| 段階的な例 | `examples/project-index/` の `single-file`（未索引）、`one-feature`（一枚）、`nested`（親子と観測参照）を並べ、初見者が差分を読める。`cmd/tei` の試験が常設例の `sales` 経路を固定する。 |
| Operation Surfaceの標準部品連携 | `TestProjectIndexOperationsIncludeStandardFunctionsOnlyOnApplicationSide` がworkspaceの宣言部品を同じLoadから投影し、`TestProjectIndexOperationsUseStandardDeclarationsFromTheSameLoad` がLoad後に原文を変えてもOperation SurfaceがLoad時snapshotを使うことを固定する。ReadStandardDeclarations errorはtraceを途中出力せずWorkspace load failureで拒む。 |
| 生成束のJSON投影 | `-trace -generation` のfixture試験が入力記録digestとmanifest file list（path・digest・writer・hook・順序）を固定し、旧manifestのinput無しはdigestを省略する一方で記録file listを保持する。規則とファイルの因果辺を主張しない。text出力は既存のファイル件数を保つ。 |
| README 向けの節 | `-format markdown`。マーカー、固定見出し、workspace 相対リンクを `TestProjectIndexMarkdown*` が固定する。 |
| 記録との照合 | `-recorded`。`TestProjectIndexRecorded*` と `TestCompareProjectIndexes*` が current、feature-added、feature-moved、entry-modified、source-added、foreign snapshot、unchecked を固定する。加えて `kind`（辺分類）と `subjectKind`（意味Subjectの種別）の差分、旧JSONで `subjectKind` が省かれた場合の unchecked、削除・再分類後に不要な unchecked を出さないことを固定する。導出した読み順は著者の`entry`変更として二重計上しない（`TestDerivedEntriesDoNotCountAsAuthoredReadingOrderChanges`）。 |
| 型付きreaderの安定性 | `TestTraceKeepsCrossKindSubjectsWithTheSameID` が同じIDを持つ異種Subjectを分離し、`TestTraceReaderOrderingIsIndependentOfSourceOrderIncludingTies` が逆順・重複を含むSource Indexでも `readers` と `subtreeReaders` の順序・重複排除を固定する。 |
| 成長 | `TestProjectIndexGrowsOneFileIntoAFeatureTree` が同じ作業領域で S0（索引なし）→S1（一枚）→S2（入れ子）→S3（二段目の入れ子）を実際に Load し、各段の所有と読み順を固定する。 |
| 局所理解 | `plan/evidence/PROJECT_INDEX_LOCAL_UNDERSTANDING_2026-12-15/` に、実CLI出力だけを根拠にした6問の評価と、そこから直した表示を記録する。 |
| 死宣言ラチェット | `tools/reference-declared-mechanism-wiring` の基準を `internal/syntax: 61→62` に更新した。新しい `ParseFeatureIndexTable` は `loadAuthoringMarkdown` から呼ばれるが、その呼出元は authoring Provider の関数値であり、解析器は関数値をたどらない。これは配線済みの宣言を「死」と数える偽陽性であり、基準更新は判断の記録であって未使用の主張ではない。 |

実測（2026-12-15、Windows、`go build` した単一バイナリ、生成した 100 フィーチャ・深さ10の作業領域＝`index.tei.md` 100枚、他ファイルなし）:

- JSON: 3回で 2329 ms（初回、プロセス起動とディスクキャッシュを含む）、405 ms、542 ms。出力 81,643 バイト。
- text: 437 ms、16,486 バイト。markdown: 434 ms、13,235 バイト。
- 生成器は使い捨ての `.scratch` スクリプトで、作業領域はリポジトリへ加えていない。したがって再現には同形の生成が必要であり、この数値は製品の性能保証ではない。大規模作業領域でのメモリ・最大深さ・I/O の限界は未測定。

未実施（この文書を最初に書いた時点）:

- README-BDD (#8817) の実装との結合試験。
- 既存作業領域の索引化移行と、索引の更新（移動・改名・追加の追随）を提案として返すこと。
- 100フィーチャを超える作業領域のメモリ・最大深さ・I/O の限界測定。
- Studio／Web への表示。

### 変更範囲を足した後の規模測定（2026-12-16）

241 単位・722 管理ファイル・semantic 480 ファイル（各単位が `model.tei` と、属性を2つ読む
`rules.tei.md` を持つ）を作り、`tei` の実バイナリで測った。値は2回の中央的な実測。

| コマンド | 出力 | 時間 |
| --- | --- | --- |
| `validate`（Load のみ） | 10 B | 1.3 s |
| `project-index -trace mid0 -format json`（Load＋Source Index＋Build＋道案内の合成） | 26.8 KB | 1.7–2.0 s |
| `project-index -format json`（全体の投影） | 1.22 MB | 6.5–6.6 s |

**道案内の合成そのものは支配的でない。** 変更範囲を作る `-trace` は 1.7–2.0 s で、
全体の投影 6.5 s より速い。差は主に全体の JSON（1.22 MB）の組み立てと符号化にある。
Load が 1.3 s なので、Source Index と Build と合成を合わせた増分は 0.4–0.7 s である。

以前の設計 §10 は 100 フィーチャで 405–542 ms と記録していたが、その測定は1単位1ファイルで
規則を持たない形だった。今回の形は単位ごとに `.tei.md` の規則を持つので、同じ「100」でも
比較できない。**規模の費用は Load と Source Index が支配し**、変更範囲はその上に小さく乗る、
というのが今回分かったことである。より大きな構成を扱うときは、まず Load と Source Index の
費用を見るのが順序として正しい。

## 11. 隣接テーマとの接点

- **Operation Surface との接続** — `-trace` は既存の `operations.DeriveOperationSurface` を Application ごとに導出し、単位が宣言する Data を対象にする操作（逆方向）と、単位が宣言する Application の操作（順方向）を示す（`result.operations`）。この面は **Workspace から導出**されるので対象は Workspace の canonical な Data ID であり、三要素モデルのモデル内 ID とは違って対応宣言を要しない。実装・実行・自律・Owner受理は述べない（surface の `authorityLimits` をそのまま載せる）。
- **README-BDD (#8817)** — README の BDD 節を探索・検査する。`-format markdown` は `## 設計資産の読み順` という別の見出しをマーカーで囲んで返すため、同じ README に併存できる。PR #8817 は `main` に統合済みで、`cmd/tei/project_index_readme_test.go` の `TestEveryIndexBlockInTheExamplesIsTheCurrentProjection` が、README のマーカー内を現在の投影と照合する（生成節を BDD 節として読ませないことの結合試験ではない）。`project-index` 側は BDD ケースの生成・検査を担当しない。
- **source-index currentness** — バイトの現在性は `tei source-status` が持つ。`project-index -recorded` はフィーチャ地図のパス・entry・requires・所有の差だけを比較し、同一パスの内容変更は `unchecked` に残す。`source-status` の `workspace-identity-moved`・`source-added`・`source-removed` の語を再利用し、feature / entry / requires の語だけを足す。
- **`tei validate` との接続** — 索引の指摘は `WorkspaceValidation.IndexFindings` として同じ検証結果に載り、`validate -json` の `indexFindings` と text の `INDEX_*` 行になる。**error（管理対象に無いファイルを entry が名指す・所有しないファイルを entry にする等）は `ok:false`・終了コード1**、warning（重複 entry・宣言の無い requires・同名衝突）は `ok:true` のままにする。索引の無い作業領域では投影を作らず欄も出さない。投影は `ValidateWorkspace` が既に作った Source Index から組み立てるので、検証と投影が参照について食い違わない。
- **System・Subsystem・Application・Workspace との関係** — フィーチャ索引は**新しい階層概念ではない**。所有と読み順の索引であり、置き場所は既存の `tei.workspace.yaml` の `sources` とディレクトリである。公開側の製品要求・採用済みADR・`docs/architecture.md` は、System・Subsystem を新しいコア概念として定義していない（業務上の論理サブシステムは Data と Function の責務の対応として論じられ、Application は既存の宣言要素である）。したがって `index.tei.md` の feature は Application・Workspace・Data namespace・AEL component のいずれとも同一視せず、その代替にもならない。フィーチャ ID と業務上の正本識別子が同じ綴りになり得るため、§7.1 の同名衝突の扱い（フィーチャ優先と警告）を維持する。**新しい階層概念・管理台帳・ID体系を追加しない**ことがこの節の結論である。
- **生成成果物への個別追跡（未実装）** — `-trace -generation` は `input-record.json` の設計要素と、同じ公開生成束の `codegen-manifest.json` に記録されたファイル一覧を示します。manifest の `input` digest は input record 全体を束へ結び、`manifestFiles[]` は束の出力メンバーを一覧する情報です。これらは Rule／Subject ごとにどの `ManifestFile` が関係するかを示しません。生成器内で `record.TraceLine`（生成symbol・Subject・ファイル・行範囲）が得られる経路はありますが、Publish は共通 manifest/input-record のみを書き、Manifest の各 `ManifestFile` に TraceLine を結んで保存する契約ではなく、C/他のwriterも含む全生成先の来歴にはなりません。従って現在は、規則→個別生成ファイルの対応を答えられず、ファイル名・writer・digest から推測もしません。これを追加するには、Go/C 等の生成器、Publish、読取側を通す版付き per-file provenance 契約と各Writerの検証が必要です。
- **AEL (#8805)** — AEL はリポジトリの構成分界・依存方向・規約・検証条件を宣言して検査する。`project-index` のフィーチャは作業領域の設計単位であり、AEL の `components`（リポジトリのパス区分）とは別の識別子体系である。v0 では相互参照を実装せず、AEL の検査が `index.tei.md` を意味の正本として読むことも、`project-index` が AEL の component ID を feature ID として解釈することもしない。将来の接点は、設計単位とリポジトリ区分の対応を明示的な別の宣言にした場合だけ検討する。

## 12. 未決事項と次の段階

1. **意味 ID とフィーチャ ID の名前空間** — v0 は同名時にフィーチャ優先と警告で回避する。長期的には接頭辞か別の識別子体系を決める必要がある。
2. **複数ソースルートの索引** — v0 は `semantic` だけ。`applications`・`databases` を同じ規約で索引化するには、各ルートの authoring 言語束縛を先に決める。
3. **索引の更新** — ファイル移動・改名・追加のときに `entry` と `files` を自動で追随させるか。v0 は読取り専用で、`FEATURE_INDEX_ENTRY_MISSING` を報告するだけ。
4. **宣言参照の厳格化** — `FEATURE_INDEX_DEPENDENCY_UNDECLARED` を警告からエラーへ上げる条件。段階移行の間は警告が妥当。
5. **`startHere` の人向け表示** — JSON の pre-order を、Markdown の目次や CLI の text へ投影する。散文との対応を壊さない形が要る。
6. **索引の意味的正しさ** — `summary` が単位の実際の境界と合っているかは機械では判定できない。Owner の確認と、Source Index の被覆を別の証拠として扱う。

次の最小段階は、索引の更新（移動・改名・追加の追随）を提案として返すことと、100フィーチャ超の限界測定です。README-BDD (#8817) との接点は §11 のとおり統合済みで、READMEの読み順ブロックを投影と照合しています。`-format text`、`-trace <feature-id>`、`testdata/project-index` と `examples/project-index` の段階的な例、`-format markdown`、`-recorded` は実装に含めました。いずれも新しい意味正本や第二の索引を作りません。

### Trace の静的到達性検査

`cmd/tei/project_index_trace.go` は `projectindex.Build` の戻り値を `index` に束縛し、`index.TraceFeature(id)` を実際に呼ぶ。既存の declared-mechanism-wiring 検査はレシーバーの型を追跡しないため、この別パッケージのメソッド呼出しを到達として数えない（run 49331678497）。その観測限界として `internal/projectindex` の基準を 1 とする。
2026-12-16 の決定表道案内（#8944、run 49588834093）でも同じ限界が現れる。道案内を作る2種（決定表・`.tei.md` の規則）を消費者ごとに別々に組み立てていたため、決定表だけを合成して規則を落とす取りこぼしが起きた。そこで `Result.NavigationReferencesFor(subject)` と `Result.AllNavigationReferences()` を**唯一の定義**とし、2種の道案内を常に一緒に返すようにした（`internal/workspace/decision_usages.go`）。`cmd/tei/project_index_trace.go` は `AllNavigationReferences()` を、`internal/operations/trace.go` は `NavigationReferencesFor(subject)` を呼ぶ。これらは別パッケージの値に対するメソッド呼出しで、AST 検査は到達として数えない。製品経路に接続され、`TestDecisionSubjectUsages*`・`TestAllMarkdownRuleSubjectUsages*`・`TestProjectIndexTraceCountsADecisionTableAsAReader`・`TestProjectIndexTraceCountsARulesAttributeTokensAsReaders` が挙動を固定するため、`internal/workspace` の基準を 32 から 37 に更新する。種類ごとの4つの accessor は合成関数から呼ばれ、直接の消費者を持たない（それも同じ AST 限界で数えられる）。検査器・他 package の基準・製品処理は変更しない。CLI の Trace 回帰試験は維持し、未使用宣言を追加で許容する判断ではない。

2026-12-15 の変更範囲投影（#8868、run 49442754956）では、製品 CLI が `index.TraceFeatureWithSources(id, sources)` を呼び、同メソッドが `idx.TraceFeature(id)` を呼ぶ。現行 AST 検査はこのレシーバー経由の二つの辺を解決できない。既存の `TraceFeature` と追加の `TraceFeatureWithSources` はともに製品経路に接続されているため、当該 package の基準を 1 から 2 に更新する。変更範囲の CLI 回帰試験を保持し、他の package の基準・検査器・製品処理は変更しない。型付き到達性検査の改善は #6105 の横断課題とし、新 HEAD の正規 CI による検収を要する。
