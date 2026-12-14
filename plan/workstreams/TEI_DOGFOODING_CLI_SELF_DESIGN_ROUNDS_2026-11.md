# 中盤ラウンド（データ層・知識・版・応答の実測）

2026-11-10〜11-29（第49〜112ラウンド）。このファイルは [TEIドッグフーディング：生成AIがCLIだけでTEI自身の設計を扱えるかの実測と課題](TEI_DOGFOODING_CLI_SELF_DESIGN_2026-11.md) の一部です。状態・担当課題・検証記録はその入口を正とします。ラウンド番号は移しても変えていません。

## 節の索引

各節はこの文書の一番上の見出しです。

- [51. 第49ラウンド（2026-11-10）: データ層のkindがノードにならず、辺が全て落ちる](#51-第49ラウンド2026-11-10-データ層のkindがノードにならず辺が全て落ちる)
- [52. 第50ラウンド（2026-11-10）: データ層のノードを materialize し、未解決を12件から1件にした](#52-第50ラウンド2026-11-10-データ層のノードを-materialize-し未解決を12件から1件にした)
- [53. 第51ラウンド（2026-11-10）: 設計作業をCLIだけで完遂し、`pattern` の種別診断を改善した](#53-第51ラウンド2026-11-10-設計作業をcliだけで完遂しpattern-の種別診断を改善した)
- [54. 第52ラウンド（2026-11-10）: 自分の誤りを訂正し、`invalid canonical id` に文字規則を載せた](#54-第52ラウンド2026-11-10-自分の誤りを訂正しinvalid-canonical-id-に文字規則を載せた)
- [55. 第53ラウンド（2026-11-10）: 閉じた語彙の診断が有効値を挙げるようにした](#55-第53ラウンド2026-11-10-閉じた語彙の診断が有効値を挙げるようにした)
- [56. 第54ラウンド（2026-11-10）: 語彙診断の第2弾と、未検証だった疑問の解消](#56-第54ラウンド2026-11-10-語彙診断の第2弾と未検証だった疑問の解消)
- [57. 第55ラウンド（2026-11-10）: 語彙診断の第3弾、plugin 系統5件](#57-第55ラウンド2026-11-10-語彙診断の第3弾plugin-系統5件)
- [58. 第56ラウンド（2026-11-10）: 語彙診断の第4弾、migration と release plan の6件](#58-第56ラウンド2026-11-10-語彙診断の第4弾migration-と-release-plan-の6件)
- [59. 第57ラウンド（2026-11-10）: 語彙改善後に設計演習を再試行し、release 系の可視性欠陥を検出](#59-第57ラウンド2026-11-10-語彙改善後に設計演習を再試行しrelease-系の可視性欠陥を検出)
- [60. 第58ラウンド（2026-11-10）: #4128 の C 案。`inspect` で migration・database release・solution release を読む](#60-第58ラウンド2026-11-10-4128-の-c-案inspect-で-migrationdatabase-releasesolution-release-を読む)
- [61. 第59ラウンド（2026-11-10）: #4128 の E 案。`model overview` が自分の対象範囲を明示する](#61-第59ラウンド2026-11-10-4128-の-e-案model-overview-が自分の対象範囲を明示する)
- [62. 第60ラウンド（2026-11-10）: 設計演習の第2回。縦の一連を CLI で設計し、application-release の欠落を検出](#62-第60ラウンド2026-11-10-設計演習の第2回縦の一連を-cli-で設計しapplication-release-の欠落を検出)
- [63. 第61ラウンド（2026-11-11）: 構文の配置を教える。パターン種を application 本体に書いたとき](#63-第61ラウンド2026-11-11-構文の配置を教えるパターン種を-application-本体に書いたとき)
- [64. 第62ラウンド（2026-11-11）: 契約クエリを CLI で設計し、診断の言語混在を検出](#64-第62ラウンド2026-11-11-契約クエリを-cli-で設計し診断の言語混在を検出)
- [65. 第63ラウンド（2026-11-11）: 契約ヘッダの版を名指しする](#65-第63ラウンド2026-11-11-契約ヘッダの版を名指しする)
- [66. 第64ラウンド（2026-11-11）: 未束縛の datasource に、書くべき bind を名指しさせる](#66-第64ラウンド2026-11-11-未束縛の-datasource-に書くべき-bind-を名指しさせる)
- [67. 第65ラウンド（2026-11-11）: コマンドパターンを設計し、interaction の形を名指しさせる](#67-第65ラウンド2026-11-11-コマンドパターンを設計しinteraction-の形を名指しさせる)
- [68. 第66ラウンド（2026-11-11）: `cmd/tei` の 10 分上限を、ビルド 1 回化で解消](#68-第66ラウンド2026-11-11-cmdtei-の-10-分上限をビルド-1-回化で解消)
- [69. 第67ラウンド（2026-11-11）: SQLite の sweep が期限切れを返さない断続失敗を、単一文化で解消](#69-第67ラウンド2026-11-11-sqlite-の-sweep-が期限切れを返さない断続失敗を単一文化で解消)
- [70. 第69ラウンド（2026-11-11）: main の壊れた文字列リテラルを直す](#70-第69ラウンド2026-11-11-main-の壊れた文字列リテラルを直す)
- [71. 第68ラウンド（2026-11-11）: 環境を設計し、database・environment を CLI で読めるようにする](#71-第68ラウンド2026-11-11-環境を設計しdatabaseenvironment-を-cli-で読めるようにする)
- [72. 第71ラウンド（2026-11-11）: 永続化マッピングを設計し、persistence-mapping を CLI で読めるようにする](#72-第71ラウンド2026-11-11-永続化マッピングを設計しpersistence-mapping-を-cli-で読めるようにする)
- [73. 第72ラウンド（2026-11-11）: 読まれない TEI ソースを警告する](#73-第72ラウンド2026-11-11-読まれない-tei-ソースを警告する)
- [74. 第73ラウンド（2026-11-11）: 節の無い種でも読めることを `model overview` が言う](#74-第73ラウンド2026-11-11-節の無い種でも読めることを-model-overview-が言う)
- [75. 第74ラウンド（2026-11-11）: 閉じ括弧の後ろに書いた「ブロック内専用の項目」が所属を名指しする](#75-第74ラウンド2026-11-11-閉じ括弧の後ろに書いたブロック内専用の項目が所属を名指しする)
- [76. 第75ラウンド（2026-11-11）: 構文エラーで止まった実行を、テキスト出力も「不完全」と言う](#76-第75ラウンド2026-11-11-構文エラーで止まった実行をテキスト出力も不完全と言う)
- [77. 第76ラウンド（2026-11-11）: main の赤い3テストを緑にする](#77-第76ラウンド2026-11-11-main-の赤い3テストを緑にする)
- [78. 第77ラウンド（2026-11-11）: 実行器はあるのに振り分けが無い `rea-intake` を配線する](#78-第77ラウンド2026-11-11-実行器はあるのに振り分けが無い-rea-intake-を配線する)
- [79. 第78ラウンド（2026-11-12）: 未統合機能の孤児テストが `repository-health` を常時赤にする](#79-第78ラウンド2026-11-12-未統合機能の孤児テストが-repository-health-を常時赤にする)
- [80. 第79ラウンド（2026-11-12）: application の database 要件が bind されていなくても `ok`](#80-第79ラウンド2026-11-12-application-の-database-要件が-bind-されていなくても-ok)
- [81. 第80ラウンド（2026-11-16）: 新しい語彙が試験に現れず plan-check が3件赤](#81-第80ラウンド2026-11-16-新しい語彙が試験に現れず-plan-check-が3件赤)
- [82. 第81ラウンド（2026-11-16）: rea の refactor が fixture を差し替え、production consumer を更新していない](#82-第81ラウンド2026-11-16-rea-の-refactor-が-fixture-を差し替えproduction-consumer-を更新していない)
- [83. 第82ラウンド（2026-11-16）: main の `internal/operations` がコンパイルできない](#83-第82ラウンド2026-11-16-main-の-internaloperations-がコンパイルできない)
- [84. 第83ラウンド（2026-11-16）: 未知の validation kind が有効値を挙げない](#84-第83ラウンド2026-11-16-未知の-validation-kind-が有効値を挙げない)
- [85. 第84ラウンド（2026-11-17）: `.tei.md` の未選択が「何を選べばよいか」を言わない](#85-第84ラウンド2026-11-17-teimd-の未選択が何を選べばよいかを言わない)
- [86. 第85ラウンド（2026-11-17）: CI の gate が main で赤かった（gofmt 25ファイル）](#86-第85ラウンド2026-11-17-ci-の-gate-が-main-で赤かったgofmt-25ファイル)
- [87. 第86ラウンド（2026-11-17）: scoped driver の3テストが、宣言と違う型の引数を渡していた](#87-第86ラウンド2026-11-17-scoped-driver-の3テストが宣言と違う型の引数を渡していた)
- [88. 第87ラウンド（2026-11-17）: rea-intake が候補生成を失い、並行Relationの回帰3件が壊れている](#88-第87ラウンド2026-11-17-rea-intake-が候補生成を失い並行relationの回帰3件が壊れている)
- [89. 第88ラウンド（2026-11-17）: rea-intake の候補生成を戻した（#5248 の案Aを採択）](#89-第88ラウンド2026-11-17-rea-intake-の候補生成を戻した5248-の案aを採択)
- [90. 第89ラウンド（2026-11-17）: manifest の自己矛盾した digest 宣言を直した](#90-第89ラウンド2026-11-17-manifest-の自己矛盾した-digest-宣言を直した)
- [91. 第90ラウンド（2026-11-17）: legacy `.tei` は no-overlap を要求するのに、書く手段が無かった](#91-第90ラウンド2026-11-17-legacy-tei-は-no-overlap-を要求するのに書く手段が無かった)
- [92. 第91ラウンド（2026-11-17）: 「38コマンドが発見面から欠落」は誤報だった](#92-第91ラウンド2026-11-17-38コマンドが発見面から欠落は誤報だった)
- [93. 第92ラウンド（2026-11-17）: 「Function を書きたい」と思ったら、それは著面の語ではなかった](#93-第92ラウンド2026-11-17-function-を書きたいと思ったらそれは著面の語ではなかった)
- [94. 第93ラウンド（2026-11-17）: 「SQL で参照されていない」が、どの書き方なら参照されるかを言わない](#94-第93ラウンド2026-11-17-sql-で参照されていないがどの書き方なら参照されるかを言わない)
- [95. 第94ラウンド（2026-11-17）: `tei view` の引数拒否が、私が実際に渡した引数と食い違っていた](#95-第94ラウンド2026-11-17-tei-view-の引数拒否が私が実際に渡した引数と食い違っていた)
- [96. 第95ラウンド（2026-11-18）: trace と knowledge-context が、同じ capability で違う本数を返す](#96-第95ラウンド2026-11-18-trace-と-knowledge-context-が同じ-capability-で違う本数を返す)
- [97. 第96ラウンド（2026-11-18）: #5426 を解消 — 辺の同一性の限界を、数を返す場所で明文化した](#97-第96ラウンド2026-11-18-5426-を解消--辺の同一性の限界を数を返す場所で明文化した)
- [98. 第97ラウンド（2026-11-18）: business-procedure で自分の capability が解決でき、realization の拒否が有効値を言わない](#98-第97ラウンド2026-11-18-business-procedure-で自分の-capability-が解決できrealization-の拒否が有効値を言わない)
- [99. 第98ラウンド（2026-11-18）: 宣言した Application は本当に実行でき、実行結果は自分の限界を自分で言う](#99-第98ラウンド2026-11-18-宣言した-application-は本当に実行でき実行結果は自分の限界を自分で言う)
- [100. 第99ラウンド（2026-11-18）: 2ファイルの構文エラーは両方reportされ、text と json は5件で一致する](#100-第99ラウンド2026-11-18-2ファイルの構文エラーは両方reportされtext-と-json-は5件で一致する)
- [101. 第100ラウンド（2026-11-18）: `tei requirements` は宣言から導出され、その出所を名指しする](#101-第100ラウンド2026-11-18-tei-requirements-は宣言から導出されその出所を名指しする)
- [102. 第101ラウンド（2026-11-18）: #4178 は既に解消済みで、本文の再現手順は現在の main で成立しない](#102-第101ラウンド2026-11-18-4178-は既に解消済みで本文の再現手順は現在の-main-で成立しない)
- [103. 第102ラウンド（2026-11-18）: semantic/ の根に別の宣言を書くと、配置を言わない](#103-第102ラウンド2026-11-18-semantic-の根に別の宣言を書くと配置を言わない)
- [104. 第103ラウンド（2026-11-18）: model catalog は migration・release を数えるが列挙しない — そして理由を言わない](#104-第103ラウンド2026-11-18-model-catalog-は-migrationrelease-を数えるが列挙しない--そして理由を言わない)
- [105. 第104ラウンド（2026-11-18）: `model search` の受入条件6件を実測し、#5228 を閉じる](#105-第104ラウンド2026-11-18-model-search-の受入条件6件を実測し5228-を閉じる)
- [106. 第105ラウンド（2026-11-18）: `desired-schema` は「マッピングが無い」と「表が無い」を区別しない](#106-第105ラウンド2026-11-18-desired-schema-はマッピングが無いと表が無いを区別しない)
- [107. 第106ラウンド（2026-11-29）: `desired-schema` に `mappingCount` を足し、#5511 の案Aを実装した](#107-第106ラウンド2026-11-29-desired-schema-に-mappingcount-を足し5511-の案aを実装した)
- [108. 第107ラウンド（2026-11-29）: 三要素モデルの列挙値が検査されず、片方は素通りし片方は黙って消える](#108-第107ラウンド2026-11-29-三要素モデルの列挙値が検査されず片方は素通りし片方は黙って消える)
- [109. 第108ラウンド（2026-11-29）: `three-element diff` は属性の中身も関係の種も見ておらず、コメントが「見ている」と嘘をついている](#109-第108ラウンド2026-11-29-three-element-diff-は属性の中身も関係の種も見ておらずコメントが見ていると嘘をついている)
- [110. 第109ラウンド（2026-11-29）: `three-element diff` が属性の中身と関係の種を検出するようになった](#110-第109ラウンド2026-11-29-three-element-diff-が属性の中身と関係の種を検出するようになった)
- [111. 第110ラウンド（2026-11-29）: `three-element-diagram` の既定タイトルが文字化けしたまま出荷され、テストが誰も見ていない](#111-第110ラウンド2026-11-29-three-element-diagram-の既定タイトルが文字化けしたまま出荷されテストが誰も見ていない)
- [112. 第111ラウンド（2026-12-01）: 演算子の行集合例の `presence` セルは、#6221 で既にセル位置へ拒否されていた](#112-第111ラウンド2026-12-01-演算子の行集合例の-presence-セルは6221-で既にセル位置へ拒否されていた)

## 51. 第49ラウンド（2026-11-10）: データ層のkindがノードにならず、辺が全て落ちる

#4001 の解消を試みたが、**着手前の再実測で自分の主張が過大だったことが分かった**。生出力は[第49ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND49_DATA_LAYER_UNMATERIALIZED_2026-11-10/README.md)にある。

### 訂正: `tei world` は既に答えていた

#4001 で私は「CLI で答えられない」と書いた。**`trace` だけを試して一般化したのが誤りだった。**

```text
tei world -workspace reference/workspace
  FOUND: sales.order.total -> sales_core.public.orders.total_amount
  mappings=2 columns=11
```

`persistenceMappings` は列対応を含めて出力される。**「この属性はどの列か」は既に CLI で答えられる。** `trace` が運ばないのは事実なので、Issue は #4068 の依存として残した。

### 根本原因: database 系がノードにならない

`order_entry` は `database sales { target sales_core }` を宣言し、索引も `targets-database` 辺を宣言しているのに、trace には出ない。

```text
total: 14  unresolved: 0
relations: {owns-pattern:5, realizes:3, uses-validation:3, uses-semantic:3}
targets-database present? NO
```

`projectionUnresolved` に `unmaterialized-to:database:sales_core` などがあった。72 subject を走査した結果:

```text
sum of trace.unresolved across them: 0
distinct projectionUnresolved messages: 12
  unmaterialized-from/to database-contract        216 each
  unmaterialized-from/to database                 144 each
  unmaterialized-to    database-contract-query     72
```

**12種の未解決参照が 72 subject すべてで報告され、それでも `trace.unresolved` は 0。**

### 原因は2つ

| 原因 | 内容 |
| --- | --- |
| (a) | `SupportedSubjectKinds` に database 系が無く、索引は database ノードを作らない。端点が無い辺は必ず落ちる |
| (b) | `TraceDirect` は `graph.Edges` を走査するので、投影で落ちた辺を数えられない |

### 影響: 7ラウンド見落としていた

私は第41〜47ラウンドで `unresolved: 0` を見て正常と判断し続けた。実際には12種の未解決が常にあった。**この表示は「正常」ではなく「何も見ていない」だった。** これが #4001 の根本原因を隠していた。

### 起票

[#4068](https://github.com/hat47x/tei-platform/issues/4068)。4案を示し、**B（ノードは作るが subject-kind には加えない）+ D（`unresolved` に投影の取りこぼしを含める）**を推した。A は `trace` の subject-kind が公開契約で、`tools/reference-mcp-readonly-adapter/subject_kind_enum_test.go` が `len(TraceSubjectKinds) != 10` を固定しているため外部ツールも同時に直す必要がある。C（辺を宣言しない）は採るべきでない — 見えないという判断なら `AuthorityLimits` に書くべきで、黙って宣言して落とす現状は誰にも利益がない。

## 52. 第50ラウンド（2026-11-10）: データ層のノードを materialize し、未解決を12件から1件にした

第49ラウンドで起票した [#4068](https://github.com/hat47x/tei-platform/issues/4068) を解消した。生出力は[第50ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND50_DATA_LAYER_MATERIALIZED_2026-11-10/README.md)にある。

### 実装前に読んだこと

| 確認 | 結果 |
| --- | --- |
| 誰かが着手済みでないか | `gh pr list` に該当なし |
| 案 B（ノードのみ、kind には加えない）は可能か | **不可**。`supports_kind_test.go` が「`SupportsSubjectKind` は `FromIndex` が materialize する集合と一致すべき」と明記 |
| kind を増やすと何が固定されているか | `subject_kind_enum_test.go` の `len != 10`、`trace_workspace.go` の拒否メッセージ |
| 公開値は単一情報源か | はい。`commands`・`-h`・MCP adapter は全て `TraceSubjectKinds` を参照 |

案 B は既存の不変条件に反するため採らず、**案 A** を実装した。

### 修正

`projection.go` に `endpointOnlyKinds`（`database`・`database-contract`・`database-contract-query`）を置き、依存リストが名前を挙げている端点を `addEdge` の前に materialize する。`SupportedSubjectKinds` に3種を追加し、固定値（10→13）と拒否メッセージを同時に更新した。**公開値は単一情報源なので `commands` と `-h` は自動で追随した。**

### 結果

| | 修正前 | 修正後 |
| --- | --- | --- |
| `order_entry` outgoing の `total` | 14 | **19** |
| `targets-database` | なし | **2** |
| `requires-contract` | なし | **3** |
| `projectionUnresolved` | 12件 | **1件** |

`trace -subject-kind database -subject-id sales_core` も動くようになった（修正前は `UNSUPPORTED_SUBJECT_KIND`）。残った1件は第42ラウンドで見つけた「存在しない capability への束縛」で、ワークスペース側の不整合。

### 試験と回帰

`data_layer_test.go` の3件。変異2種（端点 materialize の削除／kind 一覧からの削除）が両方落ちることを確認した。`derivedbridge` を import する全11パッケージが ok（`cmd/tei` 165.9s、`reference-shared-acceptance` 80.3s、MCP adapter 33.9s を含む）。

### 残した欠陥

**`trace.unresolved` が投影の取りこぼしを数えられない点は未修正。** 今回は落ちる辺を12→1に減らしただけで、`TraceDirect` が `graph.Edges` しか走査しない構造は変わっていない。「穴を塞いだ」ではなく「**穴を1つに絞った**」と記録する。`inspect` の受理種は12のままで、`trace` と食い違う状態も残る。

## 53. 第51ラウンド（2026-11-10）: 設計作業をCLIだけで完遂し、`pattern` の種別診断を改善した

- 対象: [#4082](https://github.com/hat47x/tei-platform/issues/4082)（起票・本ラウンドで解消）。

第41〜50ラウンドは「モデルにあるが参照グラフに無い」型の追跡に集中した。本ラウンドは**実際の設計作業**に戻り、CLI の診断だけを頼りに新機能を設計できるかを試した。生出力は[第51ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND51_PATTERN_KIND_DIAGNOSTIC_2026-11-10/README.md)にある。

### 設計演習

`security.authenticate` の逆操作（失効）を、`reference/workspace` の複製に追加した。

| # | 操作 | 応答 |
| --- | --- | --- |
| 1 | capability に `std.date-time` | `PARSE_ERROR invalid canonical id`（`file:5:30`） |
| 2 | `std.nonexistent` | `UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE`（参照元を明示） |
| 3 | `std.datetime` | `ok` |
| 4 | `pattern order_entry.revoke { }`（種別なし） | **`PARSE_ERROR unexpected token "{"`** |
| 5 | 種別 `bogus` | `unsupported application pattern kind "bogus"` |
| 6 | 種別 `command` | `ok` |
| 7 | `realize ... with custom go` | `ok` |

設計は完遂でき、グラフに正しく現れた（`security.revoke` の total 6。`realizes`・`capability`・`outcome`×2・`input`×2）。application 側（`owns-pattern`・`realizes`）と pattern 側（`capability`）からも辿れる。

### 摩擦点は語彙の列挙だった

型の診断は `file:line:col` と参照元を出して高品質だった。**`pattern` の種別だけが手がかりを出さなかった。** 位置は正確だが「種別が必要」とも「どんな種別があるか」とも言わず、CLI から種別集合を知る手段も無かった。私は `reference/workspace` を `grep` して `browse`・`record`・`reference`・`command`・`header-detail` を割り出した。

### 修正

`internal/application/model.go` に `PatternKinds` を置き、`Valid()` がそれを読むようにした（診断文と受理集合の単一情報源）。`internal/syntax/application_pattern.go` で、種別なしと不正種別の両方で一覧を出すようにした。

```text
変更前: unexpected token "{"
変更後: pattern order_entry.revoke requires a kind before its body;
        valid kinds are browse, record, reference, command, header-detail
```

受理する構文は変えていない。変異2種（種別チェックの削除／`command` の脱落）が両方落ちることを確認した。`pattern` 種別を参照する**全14パッケージ**が ok（`cmd/tei` 125.7s、`reference-shared-acceptance` 76.8s）。

### 残した問い

- ~~`std` 型の一覧は依然として CLI から引けない~~ → **第52ラウンドで訂正。この記述は誤りだった。**`model catalog` は std 型12件を返し、`inspect -subject-kind semantic -subject-id std` は種類付きで列挙し、`model locate` も引ける。私の探査用ワークスペースがロードに失敗していたため `model catalog` が0件を返し、それを「std が無い」と誤読した。残る欠陥は別で、`invalid canonical id` が文字規則を言わない点（第52ラウンドで修正）。capability・data・interaction の語彙にも同じ問いが残る。

## 54. 第52ラウンド（2026-11-10）: 自分の誤りを訂正し、`invalid canonical id` に文字規則を載せた

第51ラウンドで「`std` 型の一覧は CLI から引けない」と記録した。本ラウンドはその解消に着手する予定だったが、**着手前の再実測でその主張自体が誤りだと分かった**。生出力は[第52ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND52_ID_RULE_AND_CORRECTION_2026-11-10/README.md)にある。

### 訂正: `std` 型は CLI から引ける

| 経路 | 結果 |
| --- | --- |
| `model catalog` | `std.` 始まりの `semantic-type` が **12件** |
| `inspect -subject-kind semantic -subject-id std` | **12件**、各 `kind=primitive` |
| `model locate -subject-kind semantic-type -subject-id std.datetime` | `ok=true` |

**誤った理由**: 第51ラウンドの探査用ワークスペースに解析エラーを残したまま `model catalog` を実行し、0件を得た。それを「std がカタログに無い」と読んだ。実際は**ワークスペースのロード自体が失敗**しており、`inspect` は `WORKSPACE_LOAD_FAILED` と答えていた。空配列だけを見て判断した。

**原文は消さずに残した。** 計画 §53 は打ち消し線＋訂正に置換、証拠 `53-not-done.txt` は原文を保持したまま `CORRECTION` 節を追記、#4082 にも訂正コメントを付けた。

### 残っていた実際の欠陥

`std.date-time` の診断は `invalid canonical id "std.date-time"` で**文字規則を言わない**。著者は「型が無い」のか「文字が不正」なのか区別できない。規則は `core/identity/id.go` の `validCanonicalID` に在るのに、届いていなかった。

```text
変更前: invalid canonical id "std.date-time"
変更後: invalid canonical id "std.date-time"
        (each dot-separated segment must match [a-z][a-z0-9_]*)
```

`ParseLocalName` も同様。既存の `id_equivalence_test.go` がエラー文字列を厳密比較していたため、参照実装側の文面も同時に更新した（固定している主眼は「受理する文字列集合の一致」で、それは不変）。

### 試験

`id_rule_diagnostic_test.go` の3件。特に `TestTheQuotedRuleMatchesTheAcceptedLanguage` は、**診断が引用する規則が実際の受理言語と一致すること**を固定する。変異2種（規則の削除／**誤った規則**への差し替え）が両方落ちることを確認した。後者は「診断が嘘をついても通らない」ことを示す。

`invalid canonical id` を参照する19箇所は `strings.Contains` なので文面追加で壊れない。`core/identity`・`plugin/...`・`syntax`・`workspace`・`operations`・`realization`・`reference-durable-run-golden` がすべて ok。

### 調べたが欠陥ではなかったこと

`attribute Bad-Name type std.text` が `ok` になったので疑ったが、`SymbolToSegment("Bad-Name") == "bad_name"` で、**記号は表示名であり正規化される**仕様だった。起票していない。

### 位置付け

**公開済みの主張を測り直して訂正した回**である。原因は**壊れた探査状態から一般化したこと**で、第43ラウンド（PR の状態だけを見た）・第49ラウンド（`tei world` を試さず一般化した）と同じ型の**3回目**。今回は「解消に着手する前にまず主張を測り直す」を実行したことで、公開後の1ラウンドで捕まえられた。

## 55. 第53ラウンド（2026-11-10）: 閉じた語彙の診断が有効値を挙げるようにした

第52ラウンドで `pattern` の種別を診断で列挙した。同じ型が他の語彙にもあるかを実測し、3件を修正して残り17件を起票した。生出力は[第53ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND53_VOCABULARY_DIAGNOSTICS_2026-11-10/README.md)にある。

### 観測（修正前）

| 語彙 | 診断 | 有効値を挙げるか |
| --- | --- | --- |
| storage type | `has invalid storage type "NUMBERISH"` | **いいえ** |
| nullability | `has invalid nullability "maybe"` | **いいえ** |
| access mode | `has invalid access mode "read-write-nothing"` | **いいえ** |

いずれも `file:line:col` は出るが、有効値が分からないため著者はソースか既存の `.tei` を読む必要があった。

### 修正

各語彙に値のスライス（`persistence.StorageTypes`・`persistence.Nullabilities`・`database.Accesses`）を置き、`Valid()` がそれを読む。診断は `validValues` ヘルパで列挙する。

```text
has invalid storage type "NUMBERISH";
  valid values are int64, varchar, text, datetime-tz, decimal, json
has invalid nullability "maybe"; valid values are required, optional
has invalid access mode "read-write-nothing"; valid values are read, write, read-write
```

試験は3件（診断が値を名指す／語彙リストと `Valid()` の一致×2）。変異2種（診断から一覧を削る／`StorageTypes` から `text` を落とす）が両方落ちることを確認した。`cmd/tei`（233.9s）を含む全対象が ok。

### 残り17件を起票した

[#4094](https://github.com/hat47x/tei-platform/issues/4094)。`internal/validation/validation.go` を実測し、同じ形の診断が17件残ることを記録した（`INVALID_PLUGIN_RUNTIME`・`INVALID_SEMANTIC_RELATION_CARDINALITY`・`INVALID_DATABASE_OWNERSHIP`・`INVALID_ROLLOUT_STRATEGY` など）。

**1ラウンドでまとめて直さなかった理由**: 17件は語彙の定義が `plugin`・`semantic`・`database/release`・`deployment`・`releaseplan` に分散し、それぞれに単一情報源の追加が要る。実測した3件を先に通し、残りを Issue にした。

`INVALID_APPLICATION_RELEASE_DATABASE_ACCESS` は `database.Accesses` を再利用できるため、次に着手するなら最も容易。

## 56. 第54ラウンド（2026-11-10）: 語彙診断の第2弾と、未検証だった疑問の解消

第53ラウンドで残した2つを処理した。生出力は[第54ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND54_VOCABULARY_BATCH2_2026-11-10/README.md)にある。

### 未検証の疑問は「欠陥なし」だった

第52ラウンドで `std` について「引けない」と誤ったため、同じ型の誤りが残っていないかを先に実測した。

| 対象 | 不正な語を書いたときの診断 |
| --- | --- |
| `capability` ブロック | `expected input, output, outcome, effect, or emptyPolicy` |
| `data` ブロック | `expected attribute, relation, candidate-key, or functional-dependency` |
| `interaction` ブロック | `expected item, navigate, or command in interaction` |

**いずれも受理する語を列挙している。** 第51〜53ラウンドで「同じ問いが残る」と書いたのは**過度な一般化**だった。`std` は「型名という値の集合」の話で、ブロック内キーワードとは性質が違う。

### #4094 の第2弾: 4件を修正

| コード | 語彙 | 値 |
| --- | --- | --- |
| `INVALID_APPLICATION_RELEASE_DATABASE_ACCESS` | access mode | read, write, read-write（`database.Accesses` を再利用） |
| `INVALID_DATABASE_OWNERSHIP` | ownership | managed-here, external-observed |
| `INVALID_SEMANTIC_TYPE_KIND` | type kind | primitive, alias |
| `INVALID_SEMANTIC_RELATION_CARDINALITY` | cardinality | one, many |

`database.Ownerships`・`semantic.TypeKinds`・`semantic.Cardinalities` を追加し、各 `Valid()` がそれを読む。

**`INVALID_SEMANTIC_TYPE_KIND` は CLI から到達できない。** `type` の種別は構文（`from` の有無）から導出されるため著者が不正値を書けない。診断文は正しいが CLI では観測できない。この差を明記した。

変異2種（ownership 診断から一覧を削る／`Cardinalities` から `many` を落とす）が両方落ちることを確認した。`cmd/tei`（124.9s）を含む全対象が ok。

### 残り

#4094 の17件のうち4件を直したので**13件**が残る。`plugin`・`migration`・`deployment`・`releaseplan` 側の語彙で、それぞれ単一情報源の新設が要る。

## 57. 第55ラウンド（2026-11-10）: 語彙診断の第3弾、plugin 系統5件

#4094 の残り13件のうち、`plugin` にまとまっている5件を処理した。生出力は[第55ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND55_VOCABULARY_PLUGIN_2026-11-10/README.md)にある。

### 修正した5件

| コード | 語彙 | 値 |
| --- | --- | --- |
| `INVALID_PLUGIN_RUNTIME` | runtime kind | builtin, process |
| `INVALID_PLUGIN_SANDBOX_POLICY` | sandbox policy | none, preferred, required（**または省略**） |
| `INVALID_PLUGIN_CAPABILITY_KIND` | capability kind | 7種すべて |
| `INVALID_PLUGIN_EXTERNAL_SCOPE` | external scope | editor, build, test, runtime, migration |
| `INVALID_PLUGIN_EXTERNAL_KIND` | external kind | toolchain, runtime, language-package, tool |

`plugin.RuntimeKinds`・`SandboxPolicies`・`CapabilityKinds`・`ExternalScopes`・`ExternalKinds` を単一情報源として追加し、各述語がそれを読む。

### sandbox だけ扱いが違う

`SandboxPolicy.Valid()` は**空文字も受理する**（「宣言していない」の意味）。そこで一覧には空を含めず、診断文を `valid values are none, preferred, required (or omit the policy)` とした。空を選択肢として並べると「空を書け」と読めるため。この区別を試験で固定した。

**5件すべて CLI から到達できた。** 前ラウンドの `INVALID_SEMANTIC_TYPE_KIND` と違い、到達不能なものは無い。

変異3種（external scope の一覧削除／`SandboxPolicies` への空の追加／`CapabilityKinds` から1件削除）がすべて落ちることを確認した。`cmd/tei`（195.7s）を含む全対象が ok。

### 残り8件

#4094 は 17→13→8 件。残りは `migration`（2件）・`releaseplan`/`deployment`（4件）と、語彙ではなく構造を検証する `INVALID_PLUGIN_ARTIFACT` 等。

## 58. 第56ラウンド（2026-11-10）: 語彙診断の第4弾、migration と release plan の6件

#4094 の残り8件のうち、`migration` と `releaseplan`/`release` の6件を処理した。生出力は[第56ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND56_VOCABULARY_MIGRATION_RELEASE_2026-11-10/README.md)にある。

### 修正した6件

| コード | 語彙 | 値 |
| --- | --- | --- |
| `INVALID_MIGRATION_RECOVERY` | recovery strategy | forward-fix, explicit-rollback, not-reversible |
| `INVALID_MIGRATION_STEP_KIND` | migration step kind | schema, data, verify |
| `INVALID_DATABASE_RELEASE_DATA_READINESS` | data readiness | ready, preparing, not-ready, unknown |
| `INVALID_SOLUTION_RELEASE_STEP_KIND` | solution step kind | database-release, application-release, application-retire, database-gate |
| `INVALID_SOLUTION_RELEASE_PHASE` | phase | expand, populate, transition, rollout, contract, verify, other |
| `INVALID_ROLLOUT_STRATEGY` | rollout strategy | direct, canary, blue-green, gradual（**または省略**） |

`migration.RecoveryStrategies`・`StepKinds`・`release.DataReadinesses`・`releaseplan.Phases`・`RolloutStrategies`・`StepKinds` を単一情報源として追加。`RolloutStrategy` は空も受理するため、sandbox と同じく一覧に載せず `(or omit the strategy)` とした。

### 到達しない診断が1件あった

`INVALID_MIGRATION_STEP_KIND` は CLI から到達しない。migration の step は `schema`／`data`／`verify` のブロックとして書くため、未知の語は**構文エラーが先に出る**。

```text
migration probe_step3 { ... gibberish sql postgres { ... } }
  -> PARSE_ERROR expected database, parent, recovery, schema, data, or verify
```

著者が不正な step kind を書く経路が無い。診断文は正しいが CLI では観測できない（第54ラウンドの `INVALID_SEMANTIC_TYPE_KIND` と同じ性質）。**6件のうち5件は CLI で確認できた。**

変異3種（phase の一覧削除／`RolloutStrategies` への空の追加／`Phases` から `verify` の脱落）がすべて落ちることを確認した。`cmd/tei`（409.5s）を含む全対象が ok。

### #4094 の状況

起票時の17件は 17→13→8→2 件。残り2件は語彙ではなく構造の検証（`INVALID_PLUGIN_ARTIFACT` 等）で本 Issue の対象外。**語彙系は本ラウンドで完了した。**

## 59. 第57ラウンド（2026-11-10）: 語彙改善後に設計演習を再試行し、release 系の可視性欠陥を検出

第56ラウンドで「次は実際の設計作業を再試行し、改善が効いているかを測る」と書いた。そのとおりに実行した。**今回はソースを読まず、CLI の診断だけを頼りに設計した。** 生出力は[第57ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND57_DESIGN_REEXERCISE_2026-11-10/README.md)にある。

### 設計課題と経過

> `sales_core` に索引を追加する migration、それを含む database release 5.0.0、それを配備する solution release を追加する。

recovery strategy・migration step kind・data readiness・solution step kind/phase/strategy の有効値を知らない状態から始めた。

| Attempt | CLI の応答 |
| --- | --- |
| 1 | `PARSE_ERROR expected schema-fingerprint, includes, provides, or data-readiness` → `includes` だと分かる |
| 2 | `PARSE_ERROR expected "migration"` → `includes migration <id>` の形だと分かる |
| 3 | **5つの語彙エラーが一括で返り、それぞれ有効値を名指し**。加えて `ROLLOUT_POLICY_ON_NON_APPLICATION_STEP`（strategy は application step のみ） |
| 4 | `ok` |

**修正3回で設計が通った。ソースは一度も読んでいない。**

### 改善の効果

| 項目 | 第51ラウンド（改善前） | 本ラウンド（改善後） |
| --- | --- | --- |
| 語彙の入手方法 | `grep` でソースから | **CLI の診断から** |
| 語彙あたりの往復 | 語彙ごとに推測→失敗 | **5語彙を1回で同時に取得** |
| ソース参照 | 必要だった | **不要** |

**語彙診断の改善は、設計作業の往復を実際に減らした。**

### 検出した欠陥: release 系が「モデルを見る」系に出ない

設計は通ったが、追加した3つの成果物を `model` 系で確認できなかった。

| コマンド | migration | database-release | solution-release |
| --- | --- | --- | --- |
| `validate` | 扱う | 扱う | 扱う |
| `world` | **返す** | **返す** | **返す** |
| `model catalog` | 出ない | 出ない | 出ない |
| `model overview` | 出ない | 出ない | 出ない |
| `inspect` / `trace` | `UNSUPPORTED_SUBJECT_KIND` | 同左 | 同左 |

`model overview` は `sectionTotal: 8`（application 2・query 1・semantic 5）を返し、**database・environment・migration・release のセクションが1つも無い。**

**正確には「答えられない」のではない。** `tei world` は3つの問いすべてに答えた（release が含む migration、solution release の step、migration の recovery と step）。**`world` を知っている必要がある**という点が摩擦で、私は JSON を手で解析して確認した。

[#4128](https://github.com/hat47x/tei-platform/issues/4128) として起票した。5案を示し、**C（`inspect` の受理種を広げる）+ E（`overview` の対象範囲を明示する）が最小**と書いた。A（catalog に加える）は catalog の名前空間フィルタ設計に触れるため別判断。

## 60. 第58ラウンド（2026-11-10）: #4128 の C 案。`inspect` で migration・database release・solution release を読む

第57ラウンドで起票した [#4128](https://github.com/hat47x/tei-platform/issues/4128) のうち、**C 案（`inspect` の受理種を広げる）**を実装した。生出力は[第58ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND58_INSPECT_DELIVERY_2026-11-10/README.md)にある。

### 実装

`InspectionSubjectKinds` に3種を追加し、`inspectCanonical` に3つの case を足した。

```go
"migration", "database-release", "solution-release",
```

`commands` と `-h` は単一情報源を読むため、15種に追随している（個別更新は不要）。MCP アダプタの enum ピンは 12→15。

### subject ID の設計判断

当初は `<owner>@<version>`（`sales_core@4.2.0`）にしたが、**`INSPECTION_PROVIDER_INVALID: inconsistent projection` で拒否された**。`ValidateInspectionProjection` は「canonical の最上位 `id` が要求 ID と一致」を要求し、release 構造体の `id` は owner だからである。

**安全不変条件は緩めず、subject を owner にした。** 射影は「その owner の全バージョン」を返す。

```go
type releaseSet struct {
	ID       string               `json:"id"`
	Releases []release.Definition `json:"releases"`
}
```

`id` が要求 ID と一致するので不変条件を満たし、`@` の規約を発明せずに済む。

### 実測

```text
migration        20260826_001  -> ok, id=20260826_001, keys: database,id,recovery,steps
database-release sales_core    -> ok, id=sales_core, versions: 4.0.0,4.1.0,4.2.0
solution-release order_rollout -> ok, id=order_rollout, versions: 2026.8.27
database-release nope_core     -> SUBJECT_NOT_FOUND
```

既存種の回帰なし（`semantic-data:sales.order` は `sourceStatus: indexed` のまま）。

**限界**: 新3種の `sourceStatus` は `not-indexed`。Source Index が migration・release の参照を記録していないため、canonical と fingerprint は返るが source location は返らない。`trace` も同じ根で対象外。

### 試験と変異

4変異のうち **M1（広告したが dispatch 無し）と M3（空集合を成功として返す）は第1版で素通りした**。広告リストと受理述語が同じリストを読むだけ、not-found が1種のみだったため。広告と実宣言の突き合わせ、2種の not-found を足して初めて捕捉。M2（`id` をバージョンにする）と M4（case 名の変更）は当初から捕捉。

`./internal/operations`・`./tools/reference-mcp-readonly-adapter`・`./cmd/tei`（121.5s）が ok。

## 61. 第59ラウンド（2026-11-10）: #4128 の E 案。`model overview` が自分の対象範囲を明示する

第58ラウンドで C 案を実装したのに続き、**E 案（対象範囲の明示）**を実装した。生出力は[第59ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND59_OVERVIEW_SCOPE_2026-11-10/README.md)にある。

### 実装

応答に `sectionScope` を足した。3つとも**計算で出す**ので、説明が実装からずれない。

```go
type ModelSectionScope struct {
	RootsAre        string   `json:"rootsAre"`
	CoveredKinds    []string `json:"coveredKinds"`
	NotCoveredKinds []string `json:"notCoveredKinds"`
}
```

`coveredKinds` は catalog の entries から集め、`notCoveredKinds` は `declaredLayerKinds`（14層）と World の件数から「宣言があるのに catalog が載せていない種」を出す。`-h` にも同じ趣旨を書いた。

### 実測

```text
sectionTotal: 8
rootsAre: catalog-root-entries
coveredKinds: application, application-pattern, query, semantic, semantic-attribute,
              semantic-capability, semantic-data, semantic-relation, semantic-type,
              semantic-validation
notCoveredKinds: plugin, bundle, database, persistence-mapping, migration,
                 migration-provider, application-release, database-release,
                 solution-release, environment, custom-go-binding,
                 header-detail-contract-query-binding, contract-query-executor-binding,
                 contract-query-sql-realization
```

**導出であることの確認**: 配備層を消した写しでは `notCoveredKinds` が14件→3件に縮む。固定文言ではない。

### 恒真な試験を1つ削除した

最初に「2つの一覧が重複しない」試験を書いたが、**変異で壊せない**ことが分かった。`sectionScope` は `covered[layer.kind]` が真なら `continue` するため、被覆済みの種が `notCoveredKinds` に入る経路が構造的に無い。表に `application` を足しても一覧は変わらない。

**反証できない試験は偽の安心を与えるので削除した。** 残した3試験（範囲の明示・根の一致・層の会計）はいずれも変異3種（一覧を空にする／表から migration を落とす／`rootsAre` を偽る）で落ちることを確認した。

`./internal/operations` と `./cmd/tei`（109.6s）が ok。

### #4128 の残り

C（第58ラウンド）・E（本ラウンド）が完了。残りは A（catalog に加える。名前空間フィルタ設計に触れる）・B（overview にセクションを加える）・D（専用コマンド）。

## 62. 第60ラウンド（2026-11-10）: 設計演習の第2回。縦の一連を CLI で設計し、application-release の欠落を検出

目的文は「再びドッグフーディングに戻る」ことを求めている。第58・59ラウンドは道具側だったので、本ラウンドは設計演習に戻り、改善の効果を測った。生出力は[第60ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND60_DESIGN_VERTICAL_2026-11-10/README.md)にある。

### 設計課題と往復

> `returns_intake` を browse パターンで作り、索引 migration、database release、solution release を加え、CLI で読み返す。

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `expected database, uses, or binds` | `semantic` ではなく `uses` |
| 2 | `expected semantic or validation after uses` | `uses semantic <ns>` |
| 3 | `expected database, uses, or binds` | パターンは application 本体に書かない（**置き場所は教えない**） |
| 4 | `browse pattern ... requires query` | browse には query が要る |
| 6 | `SOLUTION_RELEASE_NOT_EXECUTABLE ... application release not found` | application release が要る |
| 7 | `expected source-revision or database` | `datasource` ではなく `database` |

**アプリ層3往復、配備層2往復。8回中7回は CLI の診断だけで進んだ。**

Attempt 3 だけは CLI で詰まった。診断は「そこに書くな」とは言うが「どこに書くか」は言わない。`world` も `inspect` も既存のものしか返さないため、無い構文の置き場所は引けない。**構文の配置を引くコマンドが無い**という穴である（語彙＝値の集合は診断が教えるが、配置は教えない）。

### 読み返し（第58・59ラウンドの検証）

```text
model overview: sectionTotal 8 -> 10
  application returns_intake: セクションに現れる
  query returns_intake.returns_list: セクションに現れる
```

`inspect` は7成果物のうち6つを返した。**`application-release` だけ `UNSUPPORTED_SUBJECT_KIND`。** 今回まさに自分で作った種で、第58ラウンドの取りこぼしだった。

### 修正

`application-release` を追加（subject は application、射影は全バージョン）。受理種は 15→16。

```text
application-release returns_intake -> ok, versions ['1.0.0']
```

**設計した7成果物すべてが CLI で読み返せるようになった。**

変異1種（dispatch を外す）は2つの試験で落ちた。うち `TestEveryAdvertisedKindWithADeclarationResolves` は第58ラウンドで足した**種に依存しない**検査なので、新しい種を足しても試験を書き換えずに捕捉できた。

### 起票しなかった摩擦

`UNBOUND_DATASOURCE` 警告（query の datasource が環境に束縛されていない）は、何が足りないかは言うが何を書けばよいかは言わない。**今回は `ok`（警告のみ）で先に進み、起票もしなかった。** 一度しか踏んでおらず、正しい書き方を特定できていないため。次に踏んだら起票する。

## 63. 第61ラウンド（2026-11-11）: 構文の配置を教える。パターン種を application 本体に書いたとき

第60ラウンドで記録した「構文の配置を引くコマンドが無い」という穴のうち、**実際に踏んだ1点**を測り直して直した。生出力は[第61ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND61_SYNTAX_PLACEMENT_2026-11-11/README.md)にある。

### 修正前の実測

`tei commands` の21コマンドに構文・文法を返すものは無い。そして**パターン5種すべてが、でたらめな語と同じ診断**になった。

```text
browse / record / reference / command / header-detail  -> expected database, uses, or binds
frobnicate                                             -> expected database, uses, or binds
```

**誤った配置と打ち間違いが区別できない。**

### 修正

`internal/syntax/parser.go` の application 本体の `default:` で、語が `application.PatternKinds` に含まれるかを先に見る。

```text
"browse" starts an application pattern, which is not declared in the application body;
declare it as "pattern <application>.<id> browse { ... }" in its own file
```

`application.PatternKinds` は第52ラウンド（#4082）で単一情報源として作ったものなので、パターン解析器が受理する種と取り残されない。**試験もリストを回す**ので、種が増えれば自動で対象になる。

未知の語（`frobnicate`）は汎用メッセージのまま。既存の2つのピン（`internal/syntax/error_test.go`・`internal/workspace/source_diagnostic_test.go`）は無変更で通る。正しい配置も `ok` のまま。

変異3種（分岐を削る／2種だけ書き写す／汎用に戻す）がすべて落ちることを確認した。特にM2は「単一情報源を使わず書き写した」場合を模しており、**3種目で落ちる**。

`./internal/syntax`・`./internal/workspace`・`./cmd/tei`（101.9s）が ok。

### 残った穴

**構文の配置を一般的に引く手段は無いままである。** 直したのは1ケースだけで、「正しい書き方を知らない人が、正しい書き方を知るために間違える必要がある」という構造は残る。

[#4169](https://github.com/hat47x/tei-platform/issues/4169) として起票し、4案を示した。**A（今回の手法を、既存の単一情報源がある場所から順に広げる）**が現実的で、B・C（構文一覧コマンド）はDSL全体の設計判断なので後でよいと書いた。

## 64. 第62ラウンド（2026-11-11）: 契約クエリを CLI で設計し、診断の言語混在を検出

第61ラウンドの続き。#4169 の A 案（配置の誤りを1件ずつ名指しする）を進めるため、**まだ設計したことのない層**として database contract query を CLI だけで設計し、踏む誤りを集めた。生出力は[第62ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND62_LANGUAGE_MIX_2026-11-11/README.md)にある。

### 設計の経過（4往復）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `expected "contract"` | 先頭は `contract` |
| 2 | `unexpected token "{"` | ID の後に版が要る（**何が要るかは言わない**） |
| 3a | `ok` | 版は裸のトークン（`v1`） |
| 3b | `unexpected token "^"` | `^` は requirement 側だけ |
| 3c | `invalid version "version"` | 版の位置の語は版として解釈される（**良い診断**） |
| 4 | `Query signatureではinputまたはresultを指定してください` | `input` か `result` が要る |

**#4169 A 案の次の対象は `unexpected token "{"`。** 版が要ると言えば1往復減る。今回は実装せず材料として記録した。

### 検出: 診断の言語が混在している

Attempt 4 のメッセージだけが日本語だった。同じ `PARSE_ERROR` クラスに英語と日本語が併存している。

非ASCII の文字列リテラル（テスト除く）は **66ファイル / 555件**。`internal/validation` 99件・`internal/syntax` 17件は、そのまま `validate` の診断文になる層である。診断経路の4層（`syntax`・`validation`・`workspace`・`semantic`）で **137件**。

**正確に書いておく限界**: 1回の実行で両言語を同時に観測したわけではない（`validate` は最初の構文エラーで止まる）。555件のどれが CLI に出るかも対応付けていない。「日本語であること」自体が欠陥かは方針の問題である。

[#4174](https://github.com/hat47x/tei-platform/issues/4174) として5案を提示して起票した。**A（利用者に出る診断のみ英語、対象は4層の137件）が最小**と書いた。

**555件の変換は行っていない。** 方針判断であり、オーナーの言語選択に関わるため。

## 65. 第63ラウンド（2026-11-11）: 契約ヘッダの版を名指しする

第62ラウンドで「次の対象は `unexpected token "{"`」と記録したので、その1点を直した。生出力は[第63ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND63_CONTRACT_VERSION_2026-11-11/README.md)にある。

### 修正前

```text
contract sales_core.probe {           -> unexpected token "{"   ← 何が要るか言わない
contract sales_core.probe ^1 {        -> unexpected token "^"
contract sales_core.probe version 1 { -> invalid version "version"
contract sales_core.probe v1 {        -> ok
```

### 修正後

```text
no version / caret version ->
  expected a version after the contract id "sales_core.probe":
  write it as "contract sales_core.probe v4 { ... }"
  (the id and the version are separate tokens)
```

`ParseContract` のヘッダで、版の**前**に次のトークンを見る（`p.peek()` が `TokenIdent` でないとき）。`^` の場合も同じ案内になる。

対照は変わらない（`contract {`・本体の未知語・`read sales.order`）。

### 実装中に作った自分のバグ

**最初の版は `p.expect(TokenIdent)` を呼んだ後で `p.peek()` していた。** `expect` は失敗時にトークンを消費するので、peek が次を見てしまい条件が成立しない。**ビルドは通り、既存の試験も通った。**

CLI で測ると**修正前と同じメッセージが返り**、そこで気づいた。現在の版は `expect` の前に peek する。変異 M2 がこの順序バグを再現し、試験が捕捉する。

**「テストが通った」だけでは見つからず、実物を走らせて初めて分かった**誤りである。

### 試験と変異

4試験（版欠落の案内・不正な版と欠落の区別・対照の不変・範囲が `{` を指す）と変異3種。M1（判定を削る）・M2（順序バグの再現）・M3（不正を欠落と報告）がいずれも落ちる。

`./internal/syntax`・`./internal/workspace`・`./cmd/tei`（302.8s）が ok。

### #4169 の進捗

A 案で直したのは2件（第61ラウンドのパターン配置、本ラウンドの版欠落）。第62ラウンドで弱いと判定した `unexpected token "^"` も本ラウンドで一緒に直った。

## 66. 第64ラウンド（2026-11-11）: 未束縛の datasource に、書くべき bind を名指しさせる

第60ラウンドで踏み、正しい手順を知らなかったため**起票しなかった**摩擦を、手順を確定したうえで解消した。生出力は[第64ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND64_UNBOUND_DATASOURCE_2026-11-11/README.md)にある。

### 手順の確定

警告は再現できた。解消手順は**モデル自身の environment ファイル**から確定した（道具のソースではなく設計対象）。

```tei
database-instance sales_core.dev {
    definition sales_core
    provider postgres
}

bind order_entry.sales -> sales_core.dev
```

`bind <application>.<alias> -> <database-instance>` を environment ブロック**内**に書く。実測で両方向を確認した（足すと `ok`、削ると警告が戻る）。

**途中の自分の誤り**: 閉じ括弧の後ろに追記したら `PARSE_ERROR unexpected trailing token "bind"`。置き場所が問題で、ブロック内に移すと通った（#4169 の配置問題の一例）。

### 修正

警告に、**World から導出した**案内を添える。対象 alias の `TargetDatabase` を引き、environment の `Instances` から定義が一致するものを探す。見つかれば実名を、無ければ `<database-instance>` の形だけを示す。

```text
warning UNBOUND_DATASOURCE  query task67.q datasource sales is not bound in any environment;
  add "bind task67.sales -> sales_core.dev" inside environment development, which already declares that instance
```

**案内のとおりに1行足すと `ok` になる**ことを CLI で実演した。

### fail-closed

**実在しないインスタンスを例示しない。** 別データベースのインスタンスを借りて案内すると、そのとおりに書いた利用者が誤った束縛を作る。3試験（形の提示・実名の優先・**借用しない**）と変異3種で固定した。

変異 M2 は最初ビルドを壊して「失敗しなかった」。書き直して（`_ = target` で一致判定を無効化）初めて意図した変異として落ちた。第61・63ラウンドと同じく、**変異が壊れていることに気づいて直した**。

`./internal/validation` と `./cmd/tei`（310.7s）が ok。

### #4169 の進捗

A 案は3件（第61ラウンドのパターン配置、第63ラウンドの契約の版、本ラウンドの bind）。**いずれも実際に踏んだ誤りから作られている。**

## 67. 第65ラウンド（2026-11-11）: コマンドパターンを設計し、interaction の形を名指しさせる

目的文の「再びドッグフーディングに戻る」を実行した回。まだ触っていない層として command パターンを選んだ。生出力は[第65ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND65_INTERACTION_FORM_2026-11-11/README.md)にある。

### 設計の経過

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `command pattern ... does not accept data` | command は `data` を取らない |
| 2A | `UNKNOWN_APPLICATION_PATTERN_CAPABILITY ... sales.record_return` | 能力を先に宣言する |
| 2B | `unexpected token "command"` | `interaction` を行として書けない（**形は教えない**） |
| 2C | `expected data, relation, query, capability, datasource, contract-query, or interaction` | 本体の語彙は引けた |
| 4 | `expected "namespace"` | 意味ファイルにはヘッダが要る |
| 5〜7 | `ok` | コマンドパターンが解決 |

**`interaction` の形（行かブロックか）だけは CLI で分からなかった。**

### 読み返し

```text
model catalog に returns.accept_return が application-pattern として現れる
inspect -> {"id": "returns.accept_return", "kind": "command", "capability": "sales.record_return"}
```

第58ラウンドで足した `application-pattern` の受理が効いている。

### 修正: `interaction` の形を名指しする

**案内文を2回書き直した。**

| 版 | 出力 | 問題 |
| --- | --- | --- |
| v1 | `for example "interaction { command command }"` | 違反トークンを例に埋め、無意味 |
| v2 | `for example "interaction { command <capability name> }"` | command パターンでは契約が即拒否する例。**往復が1回増える** |
| v3 | record には `"interaction { item <data>.<attribute> }"`、他は「この種は受けられない」 | 種に合った案内 |

v1 と v2 はどちらも **CLI で走らせて初めて気づいた**。案内文は正しさだけでなく、**それに従ったときに通るか**まで確かめる必要がある。

### 変異と回帰

変異3種のうち M1（ブロック形の判定を削る）は**ビルドを壊して「失敗しなかった」**（削除範囲が `default:` に食い込んだ）。第67ラウンドの M2 と同じ類型で、壊れた変異は結果ではないと判断し、M2・M3 を根拠にした。

`./internal/syntax`・`./internal/workspace`・`./cmd/tei` は**単独実行で ok**（`cmd/tei` は 564.8s）。**変異作業と同時実行した `cmd/tei` は 600.1s で FAIL**（`go test` の600秒上限）。機能の失敗ではなく実行環境の競合だが、両方を記録した。**`cmd/tei` の実行時間が上限に近いこと自体が別の課題**である。

### #4169 の進捗

A 案は4件（パターン配置・契約の版・bind・interaction の形）。

## 68. 第66ラウンド（2026-11-11）: `cmd/tei` の 10 分上限を、ビルド 1 回化で解消

第65ラウンドで「`cmd/tei` が単独 564.8s、同時実行で 600.1s の `go test` 上限に達して FAIL」と記録した。機能の失敗ではなく実行時間の問題なので、原因を測って直した。生出力は[第66ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND66_CLI_TEST_TIME_2026-11-11/README.md)にある。

### 測定

`cmd/tei` は 353 テスト・合計 676.2s。上位は自己ビルド系（202.7s・47.5s）と、**`TestMissingRequiredFlagIsAlwaysInvalidArgument` の 61.5s** だった。後者はサブテスト 12 個の和が 74.5s で、**親が 37.3s をサブテスト以外で使っていた**。

原因は `runCLIForClassification` が**ケースごとに `go build` を実行**していたこと。テストの目的は実プロセスの終了コードと JSON を見ることで、バイナリは 1 回作れば足りる。

### 修正

`sync.Once` でテストバイナリごとに 1 回だけビルドし、パスを共有する。

| 対象 | 修正前 | 修正後 |
| --- | --- | --- |
| 当該テスト | 62.6s | **5.3s** |
| `./cmd/tei` 全体 | 564.8s（同時実行で 600.1s FAIL） | **232.9s ok** |

**正直に書く**: `-short` は 306.3s と通常実行（232.9s）より遅く見えるが、`-short` を先に（キャッシュ cold）、通常実行を後に（warm）実行した順序の効果である。**同条件で測っていないので、この大小関係は主張しない。**

### 変異試験をしない理由

**テストコードのみの変更で、製品の振る舞いに影響しない。変異で確かめられる対象がない。** 代わりに `./cmd/tei` 全体（603テスト）が ok であること、`go vet` に指摘がないことを確認した。

### 直さないこと

自己ビルド系（200s+）は設計意図どおりで `-short` がスキップする。CI の実行方法と 600 秒上限も変えていない。**`cmd/tei` には他に 10 箇所の `go build` 呼び出しがあり、それらが 1 テスト 1 ビルドかは未測定**である。

## 69. 第67ラウンド（2026-11-11）: SQLite の sweep が期限切れを返さない断続失敗を、単一文化で解消

第66ラウンドで起票した [#4252](https://github.com/hat47x/tei-platform/issues/4252) を解消した。**起票時の推定が間違っていたことを、実測で訂正した回**である。生出力は[第67ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND67_SWEEP_EXPIRED_2026-11-11/README.md)にある。

### 推定の訂正

起票時、CI のログに `SQLITE_BUSY` があったため「ロック競合」と判断し、4案（busy_timeout／再試行／直列化／WAL）を書いた。

実際に測ると:

| 試行 | 結果 |
| --- | --- |
| 素の `go test` 40回 | **0/40 失敗**（再現しない） |
| `TestParallelClaim` 単独 50回 | ok |
| **`-count=5`（1プロセスで5回）** | **FAIL** |
| `-count=10` を3並列 | **3/3 FAIL** |

しかも失敗していたのは `TestParallelClaim` ではなく **`TestSweepExpired`** だった:

```text
--- FAIL: TestSweepExpired (0.05s)
    lease_test.go:76: SweepExpired len = 0, want 1
```

**`busy_timeout` と `SetMaxOpenConns(1)` は既に設定済み**で、ロック競合は原因ではなかった。

### 原因

`SweepExpired` が 2 文に分かれていた。

```sql
UPDATE claims SET state='expired', updated_at=datetime('now') WHERE ...
SELECT ... WHERE state='expired' AND updated_at = datetime('now')
```

**`datetime('now')` は秒単位**である。文の間で秒が変わると SELECT は 0 行を返し（作業は成功しているのに「何も期限切れでない」と答える）、同じ秒に 2 回目を走らせると前回の行を**もう一度**返す。**時刻を「目印」に使って行を探し直す設計そのもの**が誤りだった。

### 修正

単一の `UPDATE ... RETURNING` にした。返す値は「この文が期限切れにした集合」そのものになり、探し直しが無くなる。`rows.Err()` も確認する。

### 試験と変異

| 試験 | 内容 |
| --- | --- |
| `TestSweepExpiredReportsOnlyWhatItExpired` | 1回目は1件、**同じ秒での2回目は0件** |
| `TestSweepExpiredLeavesActiveClaimsAlone` | 有効な claim は sweep されず `working` のまま |

**旧実装（2文）に戻すと 10 回反復で FAIL する。** 安定性は `-count=5` を 8 回で **0/8 失敗**（修正前は 3/3 失敗）。

### #4252 の運用

**4案はいずれも当てはまらなかった。** 黙って閉じず、**Issue を訂正するコメントを書いてから**修正で閉じる。

## 70. 第69ラウンド（2026-11-11）: main の壊れた文字列リテラルを直す

第68ラウンドの `go vet ./...` が、**自分の変更とは無関係な main の破損**を捕まえた。

### 発見

```text
tools/reference-mcp-readonly-adapter/source_ab_consumer_parity_test.go:122:13:
  string literal not terminated
```

ブランチ元（`12762bdd3`）を**素の状態**で checkout しても同じく落ち、当時の最新 main（`be814895e`）でも壊れていた。

```go
t.Fatalf("%s: actual CLI and MCP consumer documents differ:
CLI=%v
MCP=%v", version, cliDoc, mcpDoc)
```

**Go の文字列リテラルに本物の改行が入っていた。** `\n` ではなく実改行で、リテラルが 122 行目で終端していない。

### 修正

エスケープシーケンスに置き換えた。`gofmt -l .` が空、`go vet` が指摘なし、**`go test ./tools/reference-mcp-readonly-adapter` が ok（67.7s）**。修正前はこのパッケージは**ビルドすらできなかった**。

### 断言しないこと

- **CI がこの状態を検出していたかは確認できなかった。** 最初の問い合わせで誤った workflow 名（`repository-health.yml`）を使い、正しい名前は `tei-repository-health-ci.yml` だと分かったが、再問い合わせの前に切り替えた。
- **壊れたファイルが main に入った経路（`6ea1523cc`）は特定していない。** レビューと CI のどちらがすり抜けたかは分からない。
- 変異試験は無い（構文修復で振る舞いが変わらないため）。gofmt・vet・パッケージの試験で確認した。

## 71. 第68ラウンド（2026-11-11）: 環境を設計し、database・environment を CLI で読めるようにする

まだ触っていない層として environment を選び、CLI の診断だけで staging 環境を設計した。生出力は[第68ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND68_ENVIRONMENT_LAYER_2026-11-11/README.md)にある。

### 設計（1往復）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `DATABASE_PROVIDER_PLUGIN_MISSING environment staging instance sales_core.staging provider postgres has no resolved database-provider plugin` ＋ `MIGRATION_PROVIDER_PLUGIN_MISSING` | 環境は使う provider の plugin を自分で解決する |
| 2 | `ok`（`bundle tei.reference.providers ^1` を追加） | バンドル宣言で解決 |

**診断が instance 名・provider 名・migration tool 名まで名指ししたので、1往復で通った。**

### 読み返しで見つけた欠落

設計は通ったが、`database` も `environment` も CLI で読めなかった。`model catalog` には出ず、`inspect` と `trace` は `UNSUPPORTED_SUBJECT_KIND`、`world` だけが返した。**`model overview` は既に `notCoveredKinds` で「載っていない」と宣言していた**（第59ラウンドの E 案）。宣言と実害が一致していた。

### 修正

`database` と `environment` を `inspect` に追加。受理種 16→**18**。

```text
database     sales_core -> ok  sourceStatus=indexed
environment  staging    -> ok  sourceStatus=indexed
database     nope_core  -> SUBJECT_NOT_FOUND
environment  nope       -> SUBJECT_NOT_FOUND
```

**両方 `indexed`** である（第58ラウンドの配備層は `not-indexed`）。Source Index が既に記録していたため。

### `database-instance` を追加しなかった理由

**World 直下の宣言ではない**（`environment.Environment` の中にあり、ID も環境ごとに閉じている）。単体 kind にすると「どの環境のインスタンスか」が曖昧になる。

### 変異

`environment` の dispatch を外す／`database` の dispatch を外す、の2種が落ちる。**第58ラウンドで足した種非依存の検査が、試験を書き換えずに両方を捕まえた。**

## 72. 第71ラウンド（2026-11-11）: 永続化マッピングを設計し、persistence-mapping を CLI で読めるようにする

まだ触っていない層として persistence を選び、CLI の診断だけでマッピングを設計した。生出力は[第71ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND71_PERSISTENCE_LAYER_2026-11-11/README.md)にある。

### 経過（6往復）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `ok`（**しかし何も起きていない**） | ファイルが読まれていない |
| 2 | `expected "persist"` | `databases/<db>/persistence/` 配下に置く。キーワードは `persist` |
| 3 | `expected "storage"` | `database` の後に `semantic`、列に `storage` と nullability |
| 4 | `PERSISTENCE_UNDECLARED_SEMANTIC_DEPENDENCY` ＋ `UNKNOWN_PERSISTENCE_ATTRIBUTE` ×2 | database の `uses semantic` と、実在する属性 |
| 5 | `DATABASE_CONTRACT_UNDECLARED_SEMANTIC_DEPENDENCY` ＋ `PERSISTENCE_MAPPING_NON_RELATIONAL_DATABASE` | `kind relational` |
| 6 | `ok` | 完成 |

### Attempt 1 の「静かな失敗」

**Attempt 1 は `ok` を返したが、マッピングは World に入っていなかった。** ローダは `databases/<db>/persistence/*.tei` しか読まず、`validate` は「読まなかったファイル」について何も言わない。**配置の誤りが成功として返る。**

**`validate` が通ることは「意図が反映された」ことを意味しない。** 読み返しを必ず行う理由が、ここで実証された。

（**起票していない。** 再現は確定したが、修正が「警告を出す」のか「もっと広い場所を読む」のかを決めていない。第52ラウンドの誤りを避けるため、記録のみ。）

### 読み返しで見つけた欠落と修正

`persistence-mapping` は `model catalog` に出ず、`inspect` / `trace` が `UNSUPPORTED_SUBJECT_KIND`、`model overview` は `notCoveredKinds` に載せていた。

`inspect` に追加し、受理種 18→**19**。

```text
persistence-mapping master_data.intake -> ok  table public.intakes  cols 1  not-indexed
persistence-mapping sales_core.order   -> ok  table public.orders   cols 6
persistence-mapping nope.thing         -> SUBJECT_NOT_FOUND
```

変異1種（dispatch を外す）が落ちる。**種非依存の検査が試験を書き換えずに捕まえた。**

## 73. 第72ラウンド（2026-11-11）: 読まれない TEI ソースを警告する

第71ラウンドで記録した「`ok` を返したが何も起きていない」現象に、**方針を決めてから**手を入れた。生出力は[第72ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND72_UNREAD_SOURCE_2026-11-11/README.md)にある。

### 方針の決定

前ラウンドで迷ったのは「警告を出す」か「もっと広い場所を読む」か。**「警告を出す」を選んだ。**

ローダの読み取り範囲は設計判断（`databases/<db>/persistence/` に置くという規約）であり、**規約を広げると同じマッピングが2箇所に置ける曖昧さ**を生む。一方「読まれていない」ことは事実なので、警告として出すのは安全側である。将来のローダ用にファイルを置く正当な用途があるため **warning に留め、エラーにはしない**。

### 実装

`CheckWorkspaceUnreadSources` を足し、**`markManagedFilesReadByLoader` の後**で呼ぶ。

**順序が本質**である: `ReadByLoader` はマーキング後にしか分からないので、他の managed-file finding と同時には出せない。

条件は `ReadByLoader == false` かつ `Extension == ".tei"` かつ**名前の検証で既に説明されていない**（二重報告を避ける）。

### 実測

```text
誤った場所の persistence マッピング:
  warning WORKSPACE_SOURCE_ROOT managed file "...stray.tei" is a TEI source that
  no loader reads, so its declarations never reach the model; check its location
  (for example a persistence mapping belongs in databases/<database>/persistence/)

正しい場所へ移動: 0 件

reference/workspace: 0 件
リポジトリ内13ワークスペース: 新規警告 0 件（誤検出なし）
```

### 試験と変異

4試験（報告する・読まれたものは報告しない・二重報告しない・非TEIは対象外）と変異3種。

**M1 は最初「通ってしまった」。** 変異を戻すのに `git checkout -- loader.go` を使ったところ、**私の修正そのものも revert された**。気づいて再適用し、変異を作り直した。**壊れた変異に気づくのは3回目**（第61・67・72ラウンド）。

`./internal/workspace` と `./cmd/tei`（514.7s）が ok。

### 前ラウンドとの関係

**「起票しない」判断が正しかった。** 第71ラウンドで方針未決定のまま起票していれば、Issue に未決の問いが残り、実装時に方針が変われば Issue が嘘になる。1ラウンド寝かせて方針を決め、起票せずに直接直した。

## 74. 第73ラウンド（2026-11-11）: 節の無い種でも読めることを `model overview` が言う

目的文の「再びドッグフーディングに戻る」を実行した回。`customer.customer` の永続化マッピングと solution release を CLI だけで設計し、全成果物を `inspect` で読み返した。生出力は[第73ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND73_SCOPE_READABILITY_2026-11-11/README.md)にある。

### 設計（4往復）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `ok` | マッピングは受理（読み返しで `cols=2`） |
| 2 | `SOLUTION_RELEASE_NOT_EXECUTABLE ... database release not found: master_data@2.1.0` | 先に database release が要る |
| 3 | `DATABASE_RELEASE_NOT_MANAGED_HERE ... ownership external-observed` | **`master_data` は外部所有なのでこの作業場所からは release できない** |
| 4 | `ok`（`kind database-gate` ＋ `contract master_data.customer ^2`） | 他チームが release する契約を gate する形が正しい |

**Attempt 3 と 4 が対**である。診断が「外部所有だからできない」と名指しし、正しい代替（他者が release する契約を gate する）は**構文ではなくモデルの規則**だった。

### 見つけた欠落

全成果物は `inspect` で読めた。しかし `model overview` は依然として `database`・`persistence-mapping`・`environment`・`solution-release` を `notCoveredKinds` に並べていた。**応答だけを見た設計者は、自分が足したマッピングが届いたのか、その種が単に節にならないだけなのかを区別できない。**

第59ラウンドで covered 側について直した曖昧さが、not-covered 側に残っていた。

### 修正

`ModelSectionScope` に `readableWithoutSection` を足した。**CLI が広告するのと同じリスト**（`operations.InspectionSubjectKinds`）を読むので、両者の答えがずれない。

```text
reference/workspace:
  readableWithoutSection: database, persistence-mapping, migration,
    application-release, database-release, solution-release, environment  (14中7)
  CLI から読めない種: plugin, bundle, migration-provider, custom-go-binding,
    header-detail-contract-query-binding, contract-query-executor-binding,
    contract-query-sql-realization                                      (14中7)
```

`-h` にも「節が無いことは宣言が無いことを意味しない」と書いた。

### 試験と変異

2試験（not-covered の全種がどちらかの側に会計される・宣言済みの層が readable に入る）と変異2種（空にする／被覆済みの種を混ぜる）が落ちる。

## 75. 第74ラウンド（2026-11-11）: 閉じ括弧の後ろに書いた「ブロック内専用の項目」が所属を名指しする

第64ラウンドで `bind` を environment ブロックの外に書いて `unexpected trailing token "bind"` になった。生出力は[第74ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND74_BLOCK_PLACEMENT_2026-11-11/README.md)にある。

### 自分の探査が壊れていた（警告が教えた）

最初の3つの探査はすべて同じ警告を返した。

```text
warning WORKSPACE_SOURCE_ROOT managed file "... is a TEI source that no loader reads..."
```

**ファイル名を `staging-stray.tei` にしていたため、ローダが読んでいなかった。** ローダは `environments/<id>/environment.tei` という正確な名前を要求する。**第72ラウンドで自分が入れた警告が、その探査の誤りを教えてくれた。**

正しい名前で置き直すと、狙った診断が出た。ブロック内の綴り間違いは**語彙を列挙する良い診断**で、閉じ括弧の後ろの `bind` は `unexpected trailing token "bind"`（置き場所を言わない）だった。

### 修正

`expectEOF` で、既存の `misplacedDeclaration`（トップレベル宣言）の次に**ブロック内専用の項目**を見る。

```go
if blockOnly := blockOnlyEntryHint(t.Text); blockOnly != "" {
	return p.errAt(t, fmt.Sprintf(
		"%q cannot appear after the closing brace of its block; it belongs inside one, for example %s",
		t.Text, blockOnly))
}
```

対象: `bind`・`resource`・`grant`・`lease-policy`・`deployment-executor`・`observation-provider`・`evidence-provider`・`feature`（environment）、`column`・`primary-key`・`index`（persist）。

```text
"bind" cannot appear after the closing brace of its block; it belongs inside one,
for example environment staging { ... ; bind <application>.<alias> -> <database-instance> }
```

**未知の語（`frobnicate`）は汎用メッセージのまま**、トップレベル宣言（`migration`）は既存の「自前のファイルに書く」メッセージのまま。**優先順位を試験で固定した。**

### 試験と変異

3試験と変異2種（ブロック判定を削る・未知の語にもヒントを返す）が落ちる。**M1 は最初アンカーが合わず適用できなかった**（壊れた変異に気づくのは4回目）。

## 76. 第75ラウンド（2026-11-11）: 構文エラーで止まった実行を、テキスト出力も「不完全」と言う

設計演習で「複数の構文エラーがあるとき、どこまで報告されるか」を測った。生出力は[第75ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND75_INCOMPLETE_TEXT_2026-11-11/README.md)にある。

### 測定

2ファイルを壊して `validate` を実行すると、**a の1件だけ**が出る。各ファイルを単独で実行すると両方とも壊れている。

| 実行 | 結果 |
| --- | --- |
| a だけ | `applications/a/application.tei:3:5 PARSE_ERROR` |
| b だけ | `applications/b/application.tei:2:5 PARSE_ERROR` |
| 両方 | **a の1件のみ** |

ローダは最初の構文エラーで止まる（設計）。

### JSON は正直、テキストは黙っていた

JSON は #4178 で既に `incomplete` を出していた。

```json
"incomplete":{"reason":"load-stopped-at-first-syntax-error",
  "detail":"... files other than the one named in stoppedAt were not examined",
  "stoppedAt":"applications/a/application.tei"}
```

**しかしテキスト出力は1行だけで、不完全であることを言わなかった。** 同じ実行が片方では正直で片方では黙っている。

### 修正

`validateWorkspace` の `Direct` 分岐に1行足した。

```text
note	VALIDATION_INCOMPLETE	the run stopped at the first syntax error in applications/a/application.tei; files other than that one were not examined
```

### 試験と変異

3試験（構文で不完全と出る・正常時は出さない・**意味の診断は不完全と表示しない**）と変異2種。

**M2 が重要**である。意味の診断は全ファイルを解析した結果なので、不完全と表示すると**新しい嘘**になる。この区別を試験で固定した。

既存の出力ピン（`TestFormatSourceDiagnosticIncludesPathLineColumn`・`TestValidateWorkspace...`）は無変更で通る。

## 77. 第76ラウンド（2026-11-11）: main の赤い3テストを緑にする

第75ラウンドで「ローカルの plan-check は3件赤だが main でも同じ」と記録した。**その3件を実際に緑にした。** 生出力は[第76ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND76_MAIN_GREEN_2026-11-11/README.md)にある。

| テスト | 件数 | 対応 |
| --- | --- | --- |
| `TestEveryDiagnosticCodeIsMentionedByATest` | 20コード | 到達可能性を確かめる4試験＋健全性の対照 |
| `TestMarkdownRelativeLinksResolve` | 1リンク | **文書が存在しないことを認める**（リンクを外し名前をコード表記で残す） |
| `TestSchemaVersionLiteralsHaveATest` | 13識別子 | 実際にコマンドを走らせて `schemaVersion` を読む |

### 到達可能性を確かめる

`internal/threeelement/model.go` の20コードは、どのテストも**名前を書いていなかった**。文字列を書くだけでは到達可能性を確かめないので、**各コードを実際に発生させる最小モデル**を組んだ。加えて**健全なモデルがそれらを出さないこと**を固定し、誤検出していないことも示した。

### 死んだリンク

```text
plan/design/REA_THREE_ELEMENT_CANDIDATE_INTAKE_2026-11.md
  -> REA_EXTERNAL_EVIDENCE_T0_T1_ADMISSION_2026-11.md
```

`git log --all --diff-filter=A` が空で、**この文書は一度もコミットされていない**。`plan/design/README.md` が #3394 の計画として索引に載せ、本体は書かれていなかった。リンクを外し、名前をコード表記で残して「未作成」と明記した。**テストを緩めるのではなく、主張を正した。**

### 自分の誤り2つ

`ThreeElementModel` のフィールドを `ID` と書いた（正しくは `ModelID`）。`diff` のフラグを `-model`/`-against` と推測した（正しくは `-before`/`-after`）。**どちらも推測で書いて、実行して直した。**

### main の台帳が5ラウンド分巻き戻っていた

このラウンドで **main の計画台帳から第72〜75ラウンドの節と索引行、証拠ディレクトリが消えている**ことに気づいた（製品コードは main に残っており、台帳だけが72節で止まっていた）。`git merge-base --is-ancestor 40a44effe origin/main` は真なので履歴は書き換わっていない。**統合の過程で台帳だけが古い版に戻った**と見られる。本ラウンドで第73〜76節を生存ブランチから復元した。

### 結果

`./tools/repository-plan-check` の**3テストすべてが緑**。製品コードは変えていない（テストを足し、文書の主張を正し、台帳を復元した）。

## 78. 第77ラウンド（2026-11-11）: 実行器はあるのに振り分けが無い `rea-intake` を配線する

第76ラウンドで「未接続」と記録した `rea-intake` の原因を特定して直した。生出力は[第77ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND77_REA_INTAKE_ROUTE_2026-11-11/README.md)にある。

### 原因

`runThreeElementReaIntake` は `cli_three_element_rea.go` に**実装済み**で、テストは12箇所から呼んでいた。**しかし `runThreeElementCommand` の `switch` に `rea-intake` の case が無かった。**

```text
{"error":{"code":"INVALID_ARGUMENT","message":"unknown three-element subcommand \"rea-intake\""}}
```

FAIL はサブテスト込み14件。

### なぜ見落とされたか

**テストが実行器を直接呼んでいた**からである。`runThreeElementReaIntake` を直接叩けば振り分けを通らないので、case が無くても気づかない。**今回 FAIL したのは、テストが `runThreeElementCommand` 経由で呼ぶよう書かれていたから**である。**テストの入口が正しく、実装が遅れていた。**

### 修正と実測

```go
case "rea-intake":
	return runThreeElementReaIntake(args[1:], out)
```

usage 行にも足した。**14件 → 0件**。

### 変異

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | case を削る | FAIL **14件**（修正前と一致） |
| M2 | `validate` へ振る | FAIL `flag provided but not defined: -evidence` |

**M2 が示すのは、case を足すだけでは足りない**こと。**正しい実行器へ振る**必要がある。

### 直していないもの

同じく FAIL していた2件は **`rea-evidence` という未実装コマンド**を参照している（`runReaEvidence` は存在しない）。`rea-intake` と違い**振り分けを足すだけでは直せない**ので範囲外とした。

`gofmt -l .` は main で6ファイル以上を指摘するが、1ファイルだけ直すのは恣意的なので**記録だけした**（`repository-health` は gofmt を実行していない）。

### 第74ラウンドの修正が、**呼び出し側だけ失われていた**

CI が `TestBlockOnlyEntryAfterClosingBraceNamesTheBlock`（第74ラウンドで私が書いた試験）を FAIL と報告した。現在の main を測ると:

```text
internal/syntax/parser.go の blockOnlyEntryHint : 2箇所
  line 2536: コメント
  line 2538: func blockOnlyEntryHint(text string) string
blockOnlyEntryHint(t.Text) の呼び出し            : 0箇所
```

**関数は残り、呼び出しが消えていた。** `expectEOF` への別の編集が分岐を巻き戻した。**試験と呼び出しが同じコミットにあったため、統合時に何も落ちなかった。**

```text
git merge-base --is-ancestor edd661709 origin/main   -> YES
```

統合は成立しており、**その後の編集でその場で巻き戻された**。残ったのは私が足した試験だけで、CI がそれを報告した。

同じ方法で4ラウンド分を点検した。

| ラウンド | 修正 | 状態 |
| --- | --- | --- |
| 72 | `CheckWorkspaceUnreadSources` | **呼ばれている** |
| 73 | `ReadableWithoutSection` | **設定されている** |
| 74 | `blockOnlyEntryHint` | **呼ばれていない（消失）** |
| 75 | `VALIDATION_INCOMPLETE` | **出ている** |

呼び出しを復元した。**試験は呼び出しを外すと落ちる**（`message does not say the entry belongs inside a block`）ので、復元が本質であることを示せている。

**教訓: 「関数が在る」は「機能が動く」ではない。** 定義だけを数える点検は、今回の消失を見逃す。

## 79. 第78ラウンド（2026-11-12）: 未統合機能の孤児テストが `repository-health` を常時赤にする

第77ラウンドで「`rea-evidence` は実装自体が無い」と記録した。**その実装の所在を確定させ、赤の正体を明文化した。** 生出力は[第78ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND78_REA_EVIDENCE_ORPHAN_2026-11-12/README.md)にある。起票は [#4455](https://github.com/hat47x/tei-platform/issues/4455)。

### 実装は「無い」のではなく「未統合」

```text
$ git log --all --diff-filter=A -- cmd/tei/rea_evidence.go
716fb3612 feat(rea): receive one external analysis Evidence and inspect its delivery

$ git merge-base --is-ancestor 716fb3612 origin/main   -> NO
$ git branch -r --contains 716fb3612
  origin/feat/rea-external-evidence-intake-20261111-r2
$ git rev-list --count 716fb3612..origin/main           -> 157
```

**実装はブランチに在り、157コミット分 main から遅れている。** 依存の `internal/externalanalysis`（1,202行）も main に無い。

### なぜこうなったか

`7b0ab6b63` が `rea-evidence` を前提とする**2試験を追加**したが、実装ファイルを**含んでいなかった**（`--name-only` で0件）。**テストだけが先に main に入り、実装は入らなかった。**

### なぜ私が直さないか

| 案 | 内容 | 採否 |
| --- | --- | --- |
| A | 未統合ブランチを取り込む | **所有者の判断**（157コミット分。機能の意味を私が決めてしまう） |
| B | テストを実装が入るまで外す | **所有者の判断**（契約を一時的に外す） |
| C | スタブで `unknown command` を返す | **採らない**（動かないコマンドを動くように見せる） |

**C はドッグフーディングの目的に反する。**

### 位置付け

**「赤が常態化する」危険を名指しした回**である。第76ラウンドで私はこの2件を「main でも同じ」として切り捨てた。**切り捨てが続くと赤が常態化する。** その正体を確定させ、判断を所有者に返した。

なお **plan-check は第76〜77ラウンドの修正で緑になった**（今回は赤ではなかった）。

## 80. 第79ラウンド（2026-11-12）: application の database 要件が bind されていなくても `ok`

目的文の「再びドッグフーディングに戻る」を実行した。2つ目の application `reporting` を CLI だけで設計し、全成果物を読み返した。生出力は[第79ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND79_UNBOUND_DATABASE_2026-11-12/README.md)にある。

### 設計（3往復）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `ok` | `application X { uses semantic Y }` だけでも通る |
| 2 | `ok` | `database` ブロック ＋ `bind` で完結。bind は `environment` の中 |

契約の検査は実在した（`contract ... ^99` → `DATABASE_CONTRACT_VERSION_UNSATISFIED`、存在しない契約 → `UNKNOWN_DATABASE_CONTRACT`）。

### 見つけた穴

`reporting.sales` の `bind` を**全部消して** `validate` を実行した。

```text
$ tei validate -workspace <ws>
ok
```

**application の database 要件がどの environment でも bind されていないのに `ok`。** 既存の `UNBOUND_DATASOURCE` は **query の datasource** だけを見ており、application の `database` ブロックは見ていなかった。`ACTIVE_RELEASE_DATASOURCE_UNBOUND` は**展開済みリリース**の話で、現在の定義には効かない。

### 修正

`UNBOUND_DATABASE_REQUIREMENT`（warning）を足した。名前は既存の `unboundDatasourceHint` を再利用し、**その作業場所が実際に宣言している instance** を名指しする。

### 誤検出を1回出して、絞った

最初の実装は **18ワークスペース中5つで警告**した。調べると**どれも environment を1つも宣言していない**（`environments=0`, `bind lines=0`）。**bind できない作業場所で「bind しろ」と言うのは雑音**である。

```go
warnsAboutBindings := len(w.Environments) > 0
```

この門を足して **0 / 18** になった。**既存の query 側 `UNBOUND_DATASOURCE` はこの門を持たない**（`examples/xtea-lowcode` では1件出る）。差は意図的で、その旨をコードのコメントに書いた。

### 試験と変異

3試験（未 bind を報告・bind 済みは出さない・**environment が無い作業場所では黙る**）と変異2種。

**M1 は最初「壊れた変異」だった**（テキスト削除で構文エラー）。`if false &&` に置き換えて作り直した（**壊れた変異に気づくのは5回目**: 61・67・72・74・79）。

### 位置付け

**「片方だけ見ていた」を揃えた回**である。query の datasource は検査されていたが、application の `database` ブロックは検査されていなかった。**同じ概念（datasource の bind）に2つの入口があり、片方だけ守られていた。**

## 81. 第80ラウンド（2026-11-16）: 新しい語彙が試験に現れず plan-check が3件赤

長い中断のあと再開したので、まず**過去7ラウンドの修正が main に残っているか**を呼び出し側で点検し、そのうえで現在の赤を解消した。生出力は[第80ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND80_COVERAGE_DEBT_2026-11-16/README.md)にある。

### 過去の修正の生存確認（定義ではなく呼び出し側）

| ラウンド | 修正 | 状態 |
| --- | --- | --- |
| 72 | `CheckWorkspaceUnreadSources` | 呼ばれている |
| 73 | `ReadableWithoutSection` | 設定されている |
| 74 | `blockOnlyEntryHint` | 呼ばれている |
| 75 | `VALIDATION_INCOMPLETE` | 出ている |
| 77 | `rea-intake` の振り分け | 配線されている |
| 79 | `UNBOUND_DATABASE_REQUIREMENT` / environment の門 | 出ている |

**7件すべて生存。** 第77ラウンドで学んだ「呼び出し側を数える」点検が効いている。あわせて **#4455（rea-evidence の孤児テスト）は後続の統合で解消済み**だった（`cmd/tei/rea_evidence.go` と `internal/externalanalysis` が main に在る）。

### 見つけた赤（3テスト・11件）

```text
--- FAIL: TestPlanReadmesMentionEveryEntry                    2件
--- FAIL: TestSchemaVersionLiteralsHaveATest                   1件
--- FAIL: TestExportedStringConstantsHaveATestOrAnEntry         8件
```

未記載の設計文書2件、未 named の `tei.externalanalysis.receipt/v0`、未言及の文字列定数8件（`ValidationNoOverlap`・`DataTableColumn` 5件・`RulePredicate` 2件）。

### 修正（試験と索引のみ。製品コードは触っていない）

各定数を**実際の受理・出力を通して**確かめる試験を書いた。列名は実際のヘッダとして受理させ、多語 predicate は著者向け語彙文に現れることを確かめ、receipt は `Receive` を通して名指しする。

### 途中で4回、自分の仮定が外れた

| 誤った仮定 | 実際 |
| --- | --- |
| どの列名も単独で受理される | `attribute` と `type` は**必須** |
| `type` セルは素の名前 | **修飾付き canonical id** |
| `required` は任意の値 | **`yes`/`no`** |
| `RulePredicateOperator` は `valid()` | **多語形の sentinel**。語彙文に現れる |

**推測で書いて落ちて、コードを読んで直した。**

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `dataTableColumns` から `description` を落とす | FAIL `header "description" was rejected` |
| M2 | 語彙文から `not overlapping per <relation>` を落とす | FAIL `does not show ...` |
| M3 | `ValidationNoOverlap` を `Valid()` から外す | FAIL `Valid() = false` |
| M4 | receipt の schema を `v9` に | FAIL `schemaVersion = .../v9` |

**4件すべて捕捉。**

### 位置付け

**検査が正しく働いた回**である。新しい語彙が試験に現れないことを、3つの検査が独立に捕まえた。**私が直したのは「試験が無い」ことだけで、製品コードには触れていない。**

なお **Step Code CLI は未導入・未認証**のため委任は行わず、AGENTS.md の代替規定に従って DSH で実施した。

## 82. 第81ラウンド（2026-11-16）: rea の refactor が fixture を差し替え、production consumer を更新していない

再開後も `repository-health` が赤だったので、**最大の塊（REA 系10テスト）**の原因を特定して直した。生出力は[第81ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND81_REA_FIXTURE_CONSUMER_2026-11-16/README.md)にある。起票は [#5176](https://github.com/hat47x/tei-platform/issues/5176)。

### 3か所の同じエラーを、計測で切り分けた

`LocalREAReader.Read` は3か所で同一の公開エラー `external Evidence is unavailable` を返す。**推測せず計測**した。

```text
STEP 1 host.workspace              ok
STEP 2 ReadSource                  ok bytes=829
STEP 3 ExternalCandidatesFromBytes error: Evidenceにsemantic graphの宣言がありません
```

| 対象 | 値 |
| --- | --- |
| 現在の `rea-6.8.0/analysis.json` | **829 bytes**（`normalized_result` が空） |
| `716fb3612` 時点の同ファイル | **78,000 bytes**（`semantic_graph` あり） |
| テストが固定する digest | `sha256:7ea3780d…` = **旧78KB の digest** |

差し替えたのは `606134e63 refactor(rea): restrict intake to evidence receipts`。**`internal/studiohost` は一切触っていない**（`--stat` で0件）。旧 fixture なら通ることも確認した（`606134e63~1` の testdata → `ok`）。

### 修正方針: refactor を巻き戻さない

`decodeSemanticGraph` は main に残り、`LocalREAReader` は production コードで経路も生きている。**receipt 専用化は `internal/externalanalysis` の意図的な変更**であり、欠陥は**読む側を直さなかったこと**。

したがって **`internal/studiohost` に自前の graph-bearing fixture を持たせ**、3テストの参照先をそこへ変えた。**production コードは変更していない。**

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 参照を receipt 専用 stub に戻す | FAIL `external Evidence is unavailable` |
| M2 | コピーした fixture から `semantic_graph` を削る | FAIL `external Evidence is unavailable` |

**M2 が決定的**である。graph の有無だけが原因で、他の違いではない。

### 直していないもの（別欠陥、#5176）

`testdata/manifest.json` が実ファイルと一致していない（bytes と digest の両方が MISMATCH。**manifest は旧 fixture の digest を宣言したまま bytes だけ新しい**）。**どちらを正とするかは所有者の判断**なので触っていない。

### 位置付け

**「意図的な変更」と「更新漏れ」を分けた回**である。fixture の差し替え自体は正しく、**読む側を直さなかったこと**が欠陥だった。refactor を巻き戻すのではなく、consumer 側に必要な fixture を持たせた。

## 83. 第82ラウンド（2026-11-16）: main の `internal/operations` がコンパイルできない

前ラウンドで起票した [#5191](https://github.com/hat47x/tei-platform/issues/5191) を解消した。生出力は[第82ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND82_OPERATIONS_BUILD_2026-11-16/README.md)にある。

### 実測

```text
$ go vet ./internal/operations
# tei/internal/operations [tei/internal/operations.test]
inspect_markdown_data_table_rule_example_validation_test.go:85:34:
    invalid operation: loaded.RuleExamples[0].Data != dataSubject.ID
    (mismatched types core.CanonicalID and string)
```

導入は `b71f8be10 (#5181)`。**パッケージ内の全テストが実行不能**だった。

### どちらの型に合わせるかを、コードで決めた

推測せず、**同じパッケージの既存の書き方**を探した。

```go
// internal/operations/selected_rule_markdown_evaluator_read_footprint_test.go:239
if rule.ID != core.CanonicalID(subject.ID) ||
```

`RuleExample.Data` は `core.CanonicalID`、`sourceindex.Subject.ID` は `string` なので、**subject 側を canonical に揃える**のが既存の規約に一致する。

### 実測（修正後）

| 対象 | 修正前 | 修正後 |
| --- | --- | --- |
| `go vet ./internal/operations` | **build failed** | 0 errors |
| パッケージのテスト | **0件しか走らない** | 全件走る（FAIL は1件のみ） |
| `TestMarkedDataTableRuleExample...` | 実行不可 | **PASS** |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 元の壊れた比較に戻す | `mismatched types core.CanonicalID and string`（**起票した症状を再現**） |
| M2 | 期待値を `core.CanonicalID("totally.wrong.id")` に変える | FAIL `the example's independent authoring role was not retained` |

**M2 が重要**である。cast は飾りではなく、**この行が実際に Data の同一性を検査している**ことを示す。

### ビルドが通って初めて見えた別の失敗

```text
--- FAIL: TestOrgCaseExplicitPersistenceEnablesReadCandidateOnly
    Query org_view.case_read input case_id has unsupported runtime binding
    for type organization.case_record_id
```

**型ではなく runtime binding の対応表の話**で、独立した欠陥。本ラウンドの範囲外とした。

### 位置付け

**「ビルドできない」を「走る」に戻した回**である。テストの失敗ではなく**コンパイルの失敗**だったので、パッケージ内の全テストが沈黙していた。**型の不一致は1行だが、影響は「そのパッケージが存在しないのと同じ」**だった。

## 84. 第83ラウンド（2026-11-16）: 未知の validation kind が有効値を挙げない

目的文の「再びドッグフーディングに戻る」を実行した。**CLI のフィードバックだけで** semantic validation を設計した。生出力は[第83ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND83_VALIDATION_KIND_VOCABULARY_2026-11-16/README.md)にある。

### 設計の経過（CLI のみ）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `expected attribute, relation, candidate-key, or functional-dependency` | validation は `data` の中ではない |
| 2 | `unsupported semantic validation kind "frobnicate"` | トップレベル宣言。**しかし有効値を言わない** |
| 3 | `invalid canonical id "probe.Thing.id"`（`[a-z][a-z0-9_]*` 付き） | 大文字が駄目 |
| 4 | `SEMANTIC_VALIDATION_POSITIVE_REQUIRES_NUMERIC_ATTRIBUTE` | positive は数値属性を要する |
| 5 | `ok` ＋ 読み返しで `kind: positive` | 完成 |

**Attempt 2 が穴**である。`unsupported` だけでは**5つのうちどれが正しいか分からない**。

### 修正

1. `semantic.ValidationKinds` を足し、`Valid()` がそこを読む（`TypeKinds` と同じ形）。
2. 診断が語彙を列挙する。

```text
unsupported semantic validation kind "frobnicate"; valid values are
positive, relation-unique, operator, not-after, no-overlap
```

**単一の出所**にしたので、kind を足すときに更新する場所は1か所で済む。

### 途中で4回、自分の仮定が外れた

| 誤った仮定 | 実際 |
| --- | --- |
| `validation` は `data` の中 | **トップレベル宣言** |
| パーサの入口は `ParseValidation` | **`ParseSemanticFile`** |
| body は `operator`/`compared` を取る | **`attribute` と `relation` だけ** |
| 全ての kind が同じ body で通る | `relation-unique` は **`relation` を要する** |

**すべて推測で書いて落ちて、コードを読んで直した。**

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 有効値の列挙を削る（修正前の状態） | FAIL `the diagnostic does not name the accepted kinds` |
| M2 | `ValidationKinds` から `not-after` を落とす | FAIL `"not-after" is declared but missing from ValidationKinds` |

### 回帰確認で、自分の誤りを1つ訂正した

`TestTEIValidationDeclarationSelfDescriptionIsOnlyData` が私のブランチで FAIL したので回帰を疑ったが、**単独では plain main・私のブランチの両方で PASS**。**私の `-run` 正規表現が2テストを同時に走らせたため**の見かけの失敗だった。計測し直して訂正した。`TestDiagnosticCodeCoverageOnlyImproves` は plain main でも FAIL（3回連続で確認）。

### 位置付け

**「CLI が語彙を教える」ようにした回**である。設計者は `frobnicate` と書いて `unsupported` と言われ、**5つの候補を推測するしかなかった**。今は候補が並ぶ。**同時に単一の出所を作った**ので、診断と `Valid()` が別々のリストを持って片方だけ更新される drift を M2 が捕まえる。

## 85. 第84ラウンド（2026-11-17）: `.tei.md` の未選択が「何を選べばよいか」を言わない

目的文の「再びドッグフーディングに戻る」を実行し、**`.tei.md`（Markdown 著面）**を CLI だけで設計した。生出力は[第84ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND84_MD_PARSER_GUIDANCE_2026-11-17/README.md)にある。

### 設計の経過（CLI のみ）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `TEI_MD_PARSER_UNBOUND: ... no selected parser is available` | **何を選べばよいかを言わない** |
| 2 | （`languages: tei.rule-authoring/v0` を追加すると前進） | 選択は manifest の `languages:` |
| 3 | `TEI comment marks are not read by this language; only a ```tei fence ...` | HTML コメントではなくフェンス |
| 4 | `"data" ... cannot be declared in a rule authoring source` | 選んだ言語が規則専用 |
| 5 | `ok` | 規則を `.tei.md`、データを `.tei` に |

**Attempt 1 が穴**である。選択肢は2つ（`tei.authoring/v1`・`tei.rule-authoring/v0`）あるのに、**診断はどちらも挙げない**。

### 修正

`admitTEIMarkdownSources` に「利用可能な実装」を渡し、診断が**選択済み**と**利用可能**を名指しするようにした。既存の `TEI_LANGUAGE_UNAVAILABLE` は既に `(available: %s)` を出しており、**その隣人に揃えた**。

```text
TEI_MD_PARSER_UNBOUND: ... Select one of tei.authoring/v1, tei.rule-authoring/v0
by adding a 'languages:' entry to tei.workspace.yaml (for example "tei.authoring/v1")
```

### 併せて見つけた、より深刻な欠陥

検証中に `internal/workspace` が**テストパッケージごとビルドできない**ことに気づいた。

```text
imports tei/internal/workspace from inspect.go: import cycle not allowed in test
FAIL	tei/internal/workspace [setup failed]
```

`internal/workspace/source_read_repro_test.go` が `package workspace`（内部テスト）のまま `internal/operations` を import していた。**`operations` が `workspace` を import するので循環する。**

**この1ファイルが101のテストファイルを全滅させていた。** しかも中身は `fmt.Printf` だけで**アサーションが無い**再現用メモだった。外部テストパッケージ（`workspace_test`）へ移して循環を解消し、**101ファイルが走るようになった**。

**この欠陥は plain main にも存在**（`dcb076699` で確認）。

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 案内文を削る（修正前の状態） | FAIL `does not say how to select a language` ＋ 2言語とも `omits` |
| M2 | テストを `package workspace` に戻す | `import cycle not allowed in test`（**循環が load-bearing である証明**） |

### 位置付け

**「選択肢があるのに、選び方を言わない」を直した回**である。同時に、**1つの雑なテストファイルが101のテストを沈黙させていた**ことを見つけた。どちらも「動いているように見えるが、実は何も検証していない」という同じ形をしている。

## 86. 第85ラウンド（2026-11-17）: CI の gate が main で赤かった（gofmt 25ファイル）

これまで3ラウンド続けて「テストが走らない」種類の欠陥を直したので、**その種類がもう残っていないかを体系的に確認した。** 生出力は[第85ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND85_GOFMT_GATE_2026-11-17/README.md)にある。

### 体系的確認: その種類はもう無い

```text
$ go test -run '^$' ./...
（出力なし）
failing-to-build entries: 0
```

**全パッケージのテストがビルドできる。** 第82〜84ラウンドで直した種類は解消済みである。

### その過程で、CI の gate が main で赤いことを発見

CI が実際に走らせているスクリプトを直接実行した。

```text
$ bash tools/repository-health-check.sh --fast
FAIL  gofmt -l . is empty
FAIL  go vet ./...
```

**`gofmt -l .` が25ファイルで drift（260行、純粋な整形のみ）。** `go vet` は単独で実行すると rc=0 で PASS で、スクリプトの表示は直前の gofmt 失敗に引きずられたもの。**真の失敗は gofmt だけ**だった。

### 修正

25ファイルに `gofmt -w` を適用。

| 対象 | 修正前 | 修正後 |
| --- | --- | --- |
| `gofmt -l .` | **25ファイル** | **0** |
| gate の5ステップ | **2 FAIL** | **5 PASS** |

drift は私の直近のコミットではなく、他の複数のコミットが持ち込んだもの。

### 測り方を間違えて1回やり直した

最初 `go test ./...`（既定 timeout = **10分**）で測り、3パッケージが 600s で FAIL した。**これは CI を再現していない。**

```bash
go test -count=1 -timeout 60m ./...    # CI が実際に走らせる形
```

`tools/repository-health-check.sh` の95行目が `-timeout 60m` を指定している。**既定10分のまま測ったのは私の計器の誤り**で、単独では `reference-plugin-self-build` が **596s で PASS** する。**存在しない欠陥を3件報告するところだった。**

### 位置付け

**「CI が見ている当のものを、CI と同じ flags で測る」をやった回**である。測り方を疑って読み直したことで、本当の赤（gofmt 25ファイル）に到達した。

## 87. 第86ラウンド（2026-11-17）: scoped driver の3テストが、宣言と違う型の引数を渡していた

`repository-health` に残る赤のうち3件が同じ `reference/web-api-contract` に集中していたので、**1つの原因かを確かめた。** 生出力は[第86ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND86_SCOPED_FIXTURE_TYPE_2026-11-17/README.md)にある。

### 3件は同じメッセージで落ちていた

```text
scoped query execution unavailable
```

`scoped_driver_bridge.go` は**意図的に**プロバイダの文字列を外へ出さない設計で、`default:` でこのエラーに潰している。**設計は正しいが、テストからは原因が見えない。** 一時的に `fmt.Errorf("DIAGNOSIS %w", err)` に差し替えて原因を取り出し（**診断後に即座に戻した**）、**2種類の原因が1つのメッセージに隠れていた**ことを確認した。

### 本当の原因: フィクスチャが宣言と違う型を渡していた

クエリは `input from std.datetime` を宣言し、`query_execution.go` は **`time.Time` 以外を拒否する**。

| テスト | 渡していたもの | 正しい形 |
| --- | --- | --- |
| `TestRealDriver...`・`TestScopedProvider...` | 文字列 `"fixture-query-parameter"` | `time.Time` |
| `TestScopedDriverRejects...` | `nil`（入力ごと欠落） | `time.Time` |

**production コードは正しく、フィクスチャが誤っていた。**

### Top の assert が一度も走っていなかった

`TestScopedDriverRejects...` は **Top 上限の検査**が目的だが、`nil` のままだと**入力検査で先に落ち、Top の assert に到達していなかった。** つまり**このテストは何も検証していなかった。**

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 文字列引数に戻す | FAIL `scoped query execution unavailable`（**元の症状を再現**） |
| M2 | Top テストの入力を `nil` に戻す | FAIL `Provider exceeded Top but its result escaped`（**元の症状を再現**） |

### 回帰確認

| 対象 | 結果 |
| --- | --- |
| `./reference/web-api-contract` | **ok**（修正前は3件 FAIL） |
| CI gate（`--fast`） | **6ステップすべて PASS** |
| production コード | **変更なし**（`_test.go` 1ファイルのみ） |

### 位置付け

**「1つのメッセージが2つの原因を隠していた」回**である。3件が同じ文言で落ちていたので同因と見えたが、実際は「型違い」と「入力欠落」の2種類だった。潰す設計は正しいので、**隠れた原因は一時的な計装で取り出してから直した。**

## 88. 第87ラウンド（2026-11-17）: rea-intake が候補生成を失い、並行Relationの回帰3件が壊れている

`repository-health` に残る `TestREAIntake*` 系3件を、前ラウンドと同じ手法（表面のメッセージではなく実体を計測する）で調べた。生出力は[第87ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND87_REA_CANDIDATE_REGRESSION_2026-11-17/README.md)にある。起票は [#5248](https://github.com/hat47x/tei-platform/issues/5248)。

### 実測

3件とも**単独実行で FAIL**（テスト順序依存ではない）。計装すると:

```text
DIAGNOSIS candidate kinds: map[data-element:3] (total=3)
```

fixture には**エッジが2本ある**（`graph.edges=1` ＋ テストが1本追加）のに、候補は `data-element` が3件だけ。**`cross-reference` 候補が1つも生成されていない。**

### いつ壊れたか（二分探索）

```text
3429c7891  test(rea): 保存REA原本の二入口と並行Relation回帰を統合
            -> 3件とも PASS（追加時は緑）
606134e63  refactor(rea): restrict intake to evidence receipts
            -> ここで壊れた
```

### 原因: 実データ由来の候補が固定3件のプレースホルダになった

`606134e63` が `reacandidate.GenerateCandidates` の呼び出しを**削除**し、**固定3件の `data-element`** に置き換えている。

### なぜ私が直さないか

`606134e63` は「**intake を receipt に限定する**」という意図的な設計変更に見え、**テストの要求と真正面から衝突**している。production 自身がこう書いている:

> This legacy CLI has synthetic candidate IDs, not source-backed CandidateSet identities.

つまり実装者は placeholder を認識しており、**テストが追随していない**状態。A（生成を戻す）か B（テストを削除）かは**所有者の判断**である。**C（私が A を実装）はリファクタの設計意図を私が決めてしまう**ので採らない。

### 正確な事実整理

`reacandidate` パッケージは**今も存在**し別経路から使われている。失われたのは **`rea-intake` 経由での**候補生成だけ。よって「候補生成が消えた」ではなく、**`rea-intake` から切り離された**のが正確。

### 位置付け

**「緑だったテストが、意図的な設計変更で赤になった」回**である。壊れたのは事実だが、**直すには「どちらの設計が正か」を決める必要がある**。私は判断を起票して返し、事実（いつ・何が・どう変わり・何が失われたか）を確定させた。

## 89. 第88ラウンド（2026-11-17）: rea-intake の候補生成を戻した（#5248 の案Aを採択）

前ラウンドは A（生成を戻す）/ B（テスト削除）を所有者判断として起票した。**本ラウンドは既定の自律方針に従い、可逆な設計判断として A を選んだ。** 生出力は[第88ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND88_REA_CANDIDATES_RESTORED_2026-11-17/README.md)にある。

### A を選んだ根拠（推測ではなく実測）

1. `reacandidate.DecodeAttemptEvidence` と `GenerateCandidates` は**両方 exported で現存**する。
2. CLI 自身の fixture をそのまま通すと `cross-reference:1, data-element:2` が生成される。
3. リファクタ `606134e63` の削除は**配線だけ**（128行）で、生成器は残っている。
4. 安全コミット `d870611b1` の意図（根拠のない `unchanged`・原本 Byte 露出の阻止）と**衝突しない**。

実 REA 原本（78KB）でも `candidates=14 kinds=map[cross-reference:7 data-element:7]` を確認した。**覆す条件**も記録した: 「rea-intake が候補同一性を持たない」と所有者が決めれば B が正しくなる。

### 修正

| 箇所 | 変更 |
| --- | --- |
| 候補 | 固定3件の `data-element` → `DecodeAttemptEvidence` + `GenerateCandidates` |
| パケット | 手書き map → `BuildReviewPacket` |
| adoption | 固定 record 列 → `PreviewAdoption` |
| 束縛 | 添字で placeholder を書き換え → 外部同一性で候補を引く |
| 拒否コード | `EVIDENCE_INVALID` に潰す → 生成器のコードをそのまま返す |

**`-before` は fail-closed のまま**、`authorityLimits` も維持。

### 途中で2件、自分が壊した

| 症状 | 原因 | 対処 |
| --- | --- | --- |
| `candidateSetFingerprint` が合わない | 既存契約は**生入力の digest** | 生入力 digest を維持し、生成側は別キー `generatedCandidateSetFingerprint` へ |
| `bindings` で panic | 型付き構造体でキーが消えた | map 経由で戻した |

**どちらも変更前は緑だった既存契約なので、潰さず併存させた。**

### 結果

`./cmd/tei` の FAIL が **8 → 1**。残る1件は `TestREADualEntry...` で、`internal/externalanalysis/testdata/rea-6.8.0/analysis.json` が UTF-16LE 原本であることを要求するが、`606134e63` が 829バイトの UTF-8 受領書に置換し、`manifest.json` は今も 520バイト / `7ea3780d…` を宣言している（#5176）。**どちらを正とするかは #5176 の判断**なので触っていない。

### 位置付け

**前ラウンドで「判断が要る」と返したものを、根拠を測ってから自分で決めた回**である。同時に、既存契約を2つ壊したので、どちらも併存させて戻した。

## 90. 第89ラウンド（2026-11-17）: manifest の自己矛盾した digest 宣言を直した

前ラウンドで残った `TestREADualEntryCapturedInputAndIdentityBoundaries` と [#5176](https://github.com/hat47x/tei-platform/issues/5176) に取り組んだ。生出力は[第89ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND89_REA_CAPTURE_FIXTURE_2026-11-17/README.md)にある。

### 最初に試した案（失敗）

捕捉原本（78000バイト）を `analysis.json` に**上書きで戻す**と、`operations` が FAIL 0→1、`cmd/tei` が 2→4 に悪化した。

```text
--- FAIL: TestCapturedREAReceiptCannotSupplyAbsentSemanticGraph
    captured normalized_result={} must not produce a semantic graph
```

**stub は意図的なものだった。** グラフを持たない受領書が fail-closed になることを検査する3テストが、まさに現状を必要としている。

### 次に試した案（動いたが取り下げた）

`captured-delivery.json` を追加し参照先を変えた（変異2件で捕捉）。**しかし main が先に同じ #5176 を別の形で解消していた。**

```text
948efe9b6 test(cli): REA二入口の回帰が自前のcaptured deliveryを読むようにする (#5176)
```

main は回帰テストに**専用の捕捉**（`cmd/tei/testdata/rea-6.8.0/`、78000バイト、`7ea3780d…`、README 付き）を持たせていた。**私の追加分は同一バイト・同一 digest の重複**で読み手がいないため、**重複を作らず main の形に合わせて削除した。**

### 本ラウンドの実質的な成果: manifest の自己矛盾

| エントリ | 宣言（修正前） | 実ファイル |
| --- | --- | --- |
| `rea-6.8.0/analysis.json` | 520バイト / `7ea3780d…` | **829バイト / `6c84cfb3…`** |
| `rea-6.8.0/view.jsonl` | 618バイト / `dd936b0c…` | **929バイト / `561e927d…`** |
| `rea-6.7.0/analysis.json` | 516バイト | **829バイト** |
| `rea-6.7.0/view.jsonl` | 152バイト | **125バイト** |

**520バイトと `7ea3780d…`（78000バイトの digest）を同時に宣言している**という、それ自体で矛盾した状態だった。全エントリを実ファイルに合わせ、スクリプトで全件突き合わせて**不一致 0** を確認した。

### 結果

| 対象 | 変更前 | 変更後 |
| --- | --- | --- |
| `./cmd/tei` の FAIL | **2** | **0** |
| `./internal/operations` / `externalanalysis` / `workspace` | 0 | **0** |
| manifest の不一致 | **4件** | **0件** |
| CI gate | 6 PASS | **6 PASS** |

### 位置付け

**「同じ問題を main が別解で先に解いていた」回**である。私は重複する仕組みを作りかけたが、**main の設計の方が良い**（テストが自分の入力を同梱し README で説明する）と判断して取り下げた。**残ったのは manifest の訂正**で、これは main の変更でも直っていなかった自己矛盾である。

## 91. 第90ラウンド（2026-11-17）: legacy `.tei` は no-overlap を要求するのに、書く手段が無かった

目的文の「再びドッグフーディングに戻る」を実行し、**装備貸出（期間が重ならないこと）**を CLI のフィードバックだけで設計した。生出力は[第90ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND90_LEGACY_SURFACE_DEAD_END_2026-11-17/README.md)にある。

### 設計の経過（CLI のみ）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `ok` | `std.date` はそのまま使える |
| 2 | `expected data, business-date, calendar, states, ...` | `period` は**期間ではなく状態・締め** |
| 3 | `expected attribute or relation` | validation の本体は2語だけ |
| 4 | `predicate "not overlapping" requires "per <relation>"` | 行の出所は推論されない |
| 5 | `expected "to"` → `invalid canonical id "Loan"` → `unexpected token "}"` | `relation <name> to <target> <cardinality>` |
| 6 | `UNKNOWN_SEMANTIC_VALIDATION_RELATION equip.loans` | relation の id は `equip.loan.loans` |
| 7 | **`ok`** ＋ 読み返しで `kind=no-overlap / compared / groupBy / relation` | 完成 |

**診断は毎回正確だった。** 私の前提（`period` が期間、`starts`/`ends` がある）が間違っていた。

### 見つけた穴: 表現できない kind を、できないと言わない

`.tei` の validation 本体は **`attribute` と `relation` の2語しか受け付けない**のに、`no-overlap`・`not-after` は `Compared` を、`operator` は `Operator` を**必須**とする。しかも legacy パーサはそれらを一度も設定しない（実測: `grep 'v.Compared\|v.GroupBy'` が空）。

```text
error SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE_REQUIRED
  no-overlap semantic validation equip.no_ovl requires the attribute that ends the period
```

**「必要だ」と言うが、この面には書く手段が無い。** 5種を受け付けながら表現できるのは2種だけ、という**行き止まり**だった。

### 修正

パース時点で断り、**代わりにどこへ書けばよいかを言う**。語彙一覧（第83ラウンド）はそのまま残るので、**どの kind があるか**と**どれがこの面で書けるか**の両方が分かる。

### 自分のテストが間違っていた

第83ラウンドで私が書いた `TestKnownValidationKindIsAccepted` は「**5種すべてが `.tei` で解析できる**」と主張していた。**それが誤りだった。** 3種は元から表現不能で、パーサが受理して意味層が落としていた。テストを実態に合わせた。

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 拒否を削る | FAIL `kind "no-overlap" was accepted although this surface cannot express it` |
| M2 | 拒否を過剰にする（`positive` も拒否） | FAIL `kind "positive" was refused although this surface can express it` |

### 位置付け

**「要求はするが、書く手段が無い」を見つけた回**である。診断は正しかったが、**その指示に従う方法がその面に存在しなかった**。私はまず自分のテストの誤りを認め、そのうえで**不可能を不可能と言う**ようにした。

## 92. 第91ラウンド（2026-11-17）: 「38コマンドが発見面から欠落」は誤報だった

前ラウンドで残した設計判断（`.tei` は `no-overlap` を表現できない）を踏まえ、**その回避経路が本当に成立しているか**を確かめた。生出力は[第91ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND91_DISCOVERY_SCOPE_FALSE_ALARM_2026-11-17/README.md)にある。

### 確かめたこと（成立していた）

| 段階 | 結果 |
| --- | --- |
| `.tei.md` で `compared`・`group by`・`or open` を宣言 | **`ok`** |
| 読み返し | `kind=no-overlap / compared / groupBy / openEnded=true / relation` が**すべて入る** |
| 評価器 | `validationeval` に **35 subtests PASS**（実 overlap、部分読み、open period、group 付き） |
| 製品からの呼出し | `tools/reference-first-web-target`・`cmd/tei/scenario.go` ほか**実在** |

**`no-overlap` は宣言も評価もできる。** 前ラウンドの「`.tei` では無理」は正しく、回避経路も機能している。

### 誤報: 「38コマンドが発見面から欠落」

`tei commands` と `cli_commands.go` の正準一覧を機械的に突き合わせると `canonical: 56 / discovered: 25 / missing: 38` になり、**38件すべてがバイナリに受理される**ことを確認した。**私はこれを「発見可能性の欠陥」として起票しようとした。**

**しかし範囲は明示されていた。**

```go
Scope: "selected-read-only-commands",
```

設計文書も「**一覧が全コマンドやPlugin実装の完全な登録簿ではない**」と明記し、`TEI_MEANING_TO_CAPABILITY_SKILL_WITNESS_2026-11.md` は**まさにこの状況**を扱って「**不掲載を未実装に昇格させない**」と書いている。

**「欠落」ではなく「宣言された範囲」。** 起票は誤報になるため、**しなかった。**

### 発見面は既に守られていた

`catalogue_accepts_test.go`（#3956 の再発防止）、`cli_discovery_process_test.go`（全コマンドの実プロセス起動）、`cli_discovery_write_flags_test.go`。**すべて PASS。**

### 位置付け

**「計測は正しかったが、解釈が間違っていた」回**である。56 と 25 という数字は事実だが、**その差は欠陥ではなく `Scope` が宣言した範囲**だった。**起票しなかったことが成果**であり、次に同じ数字を見た人が同じ誤りをしないよう記録する。

## 93. 第92ラウンド（2026-11-17）: 「Function を書きたい」と思ったら、それは著面の語ではなかった

目的文の「再びドッグフーディングに戻る」を実行し、**Function（データを読み、規則で判断し、コマンド能力を持つもの）**を CLI だけで設計した。生出力は[第92ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND92_FUNCTION_NOT_A_KEYWORD_2026-11-17/README.md)にある。

### 最初の試行は失敗した

```text
$ tei validate   # function LoanDesk { data equip.loan }
error PARSE_ERROR expected type, data, capability, validation, calendar,
      period, effect-rule, or run-plan
```

**`function` は著面のキーワードではない。** 宣言表に 0 件、実例も 0 件。

### Function の正体

`internal/businessprocedure/model.go:63` より、**Function は「投影が指す既存の正体」の総称**であり、`capability`・`validation`・`application-pattern`・`data` のいずれかへ解決される。**著面の宣言種別ではない**ため、`function ... { }` と書く場所は存在しない。

### 代わりに意図した合成を作った

| 意図 | 実際の宣言 | 読み返し |
| --- | --- | --- |
| データ | `data equip.loan`（`.tei`） | `kind=Loan` |
| 重ならない規則 | `rule ... is not overlapping`（`.tei.md`） | `kind=no-overlap / compared / groupBy / openEnded` |
| 登録という業務行為 | `capability equip.loan_register`（`.tei`） | `inputs=[loan:equip.loan] / outcomes=[created, overlapping] / effect={create, equip.loan}` |

`tei validate` → `ok`、**診断0件**（reference/workspace 由来の既存4警告のみ）。**3主体すべて `inspect` で読み返せた。**

### 診断は綴り違いを区別しない — それは設計だった

`function` と `datta`（`data` の綴り誤り）は同一メッセージになるが、`rule_authoring.go:100` が「**一覧外の語は診断であって近い語の同義語ではない**」と明記しており、**近い語を提案しないのは意図的な方針**である。起票しなかった。

### 自分が2回、計器を間違えた

| 誤り | 実際 |
| --- | --- |
| `-json` の `warnings`/`errors` を数えて「0件」と読んだ | 実体は **`diagnostics[].diagnostic.{code,severity,message}`** の入れ子 |
| 入れ子を知らず「text と json が食い違う」と疑った | 正しく読むと **text 4行 / json 4件で一致** |

入れ子は `TestValidateJSONDiagnosticsKeepNestedDiagnostic` が **v0 契約として固定**しており（#3347）、flat と仮定する読み手を検出するためのテストだった。**私がその仮定をした側だった。**

### 位置付け

**「自分の語彙が間違っていた」回**である。Function を「宣言できるもの」と前提したが、**それは投影が指す先の総称**だった。診断は正しく、私の前提が誤っていた。

## 94. 第93ラウンド（2026-11-17）: 「SQL で参照されていない」が、どの書き方なら参照されるかを言わない

目的文の「再びドッグフーディングに戻る」を実行し、**Application（宣言・クエリ・パターン・環境束縛）**を CLI のフィードバックだけで設計した。生出力は[第93ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND93_SQL_PLACEHOLDER_MESSAGE_2026-11-17/README.md)にある。

### 設計の経過（CLI のみ）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | 無警告 | アプリは `applications/<app>/application.tei` |
| 2 | `UNKNOWN_DATASOURCE_ALIAS sales` | datasource は**アプリ内の `database` ブロック**で宣言する |
| 3 | `UNKNOWN_SQL_DIALECT ""` | `sql postgres file "..."` が要る |
| 4 | `QUERY_INPUT_NOT_REFERENCED borrower` | **SQL がパラメータを参照していない、と警告** |
| 5 | `:borrower` に変えると消える | 名前付きプレースホルダが正解 |
| 6 | `expected plugin, bundle, ...` | environment の `kind` は無い |
| 7 | `expected definition or provider` | `database-instance` は `definition`+`provider` |
| 8 | `DATABASE_PROVIDER_PLUGIN_MISSING` | `bundle tei.reference.providers ^1` が要る |
| 9 | **`ok`**、自分の診断0件 | 完成 |

**診断は毎回正確で、示唆的だった**（`bind ... -> <database-instance>` の例文まで出た）。

### 見つけた穴: 「参照されていない」が、参照の書き方を言わない

`$1`（PostgreSQL の正しい positional placeholder）を書くと警告が出る。実装は**名前付き（`:name`・`$name`・`@name`）しか検出しない**。`$1` は**入力の名前を持たない**ので一致しようがない。しかも driver のコメントが「`:name` を positional へ変換する」と書いており、**`:name` が正規の書き方**であることが分かる。

| 書き方 | 警告 |
| --- | --- |
| `$1` | **1件** |
| `:borrower` | 0件 |
| `$borrower` | 0件 |
| `@borrower` | 0件 |

**警告文は「参照されていない」とだけ言い、正しい書き方を教えない。**

### 修正

警告文が**受け付ける3つの書き方を名指しし、positional は一致しないことを明言**するようにした。**検査の対象範囲は変えていない**（変えたのは説明だけ）。

```text
BEFORE  ... is not referenced in its SQL source
AFTER   ... is not referenced by name in its SQL source; write it as :borrower,
        $borrower or @borrower (a positional placeholder such as $1 is not matched)
```

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 旧文言に戻す | FAIL `the message omits the accepted form ":status"` |
| M2 | 警告を一切出さない | FAIL `a positional placeholder was treated as a reference` |

### 回帰確認

`./internal/validation` ok、`./internal/workspace` ok、`./cmd/tei` ok（467秒）、**CI gate 6ステップ PASS**。

### 位置付け

**「要求はするが、従い方が書いていない」の3例目**である（第90ラウンドの `.tei`、第92ラウンドの `Function` に続く）。今回は**警告文の中に**その欠落があった。**検査を緩めず、説明だけを直した。**

## 95. 第94ラウンド（2026-11-17）: `tei view` の引数拒否が、私が実際に渡した引数と食い違っていた

目的文の「再びドッグフーディングに戻る」を実行し、**宣言した Application が `tei view` で実際に読めるか**を利用者の経路で確かめた。生出力は[第94ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND94_VIEW_ARGFOR_FAILURE_REASONS_2026-11-17/README.md)にある。

### 動いたこと（先に確認）

| 経路 | 結果 |
| --- | --- |
| `view -application loan_desk` | アプリ・semanticUses・パターン・fingerprint |
| `view -pattern ... browse` | data・query・**列一覧**（`1. borrower : std.text`） |
| `-format text/json/html/print` | **4形式すべて rc=0**（html は実際に table を描画） |
| 交差参照 | `APPLICATION_PATTERN_QUERY_APPLICATION_MISMATCH` で**別アプリのクエリを拒否** |

**宣言は本当に読める。** `model overview` の `needsAttention` も、私が入れた不正な結果列を**その subject で捕まえた。**

### 見つけた穴: 拒否メッセージが argv と食い違う

```text
$ tei view -workspace W -application loan_desk -pattern p -execute
error INVALID_ARGUMENT
  view requires exact -workspace and -application, at most one of -pattern,
  -package, or -command, without positional arguments
```

**私は `-workspace` と `-application` を渡し、セレクタを1つだけ渡していた。** メッセージは「私がしていない間違い」を説明していた。本当の理由は `-execute` が `-command` を要求すること。

原因はガードの形で、**約20個の条件が1つの文言を共有**していた。

### 修正

`switch` に分け、**それぞれが悪い flag を名指し**するようにした。**拒否する組合せは変えていない**（変えたのは説明だけ）。`-environment` の複合条件は意味を変えずに統合した。

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 1つの case を旧汎用文言に戻す | FAIL `message does not say "-execute requires -command"` |

**最初の変異は `switch` を壊してビルド不能になった。** 変異が壊れているのは証拠にならないので、組み立て直してビルドが通る形で再実行した。

### 回帰確認

`./cmd/tei` ok（581秒）、`./internal/applicationview` ok、`./internal/validation` ok、**CI gate 6ステップ PASS**。

### 位置付け

**「要求はするが、従い方が書いていない」の4例目**である。今度は**私が既に従っていた**ので、文言が**私の argv と矛盾**した。**拒否の範囲を変えず、理由だけを分けた。**

## 96. 第95ラウンド（2026-11-18）: trace と knowledge-context が、同じ capability で違う本数を返す

目的文の「再びドッグフーディングに戻る」を実行し、**設計の問い面**（`trace`・`knowledge-context`）で「この能力はなぜ在り、何に支えられているか」を訊いた。生出力は[第95ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND95_TRACE_VS_CONTEXT_2026-11-18/README.md)にある。起票は [#5426](https://github.com/hat47x/tei-platform/issues/5426)。

### 動いたこと（先に確認）

`trace` は出典（`semantic/equip/desk.tei` の行・列・artifact fingerprint）を返し、`-mode full` は辺を `relation: input` / `outcome` として並べる。存在しない主体は `SUBJECT_NOT_FOUND`。`knowledge-context` は `outgoing`・`references`・`authorityLimits` 4件を返す。**どちらも読める。**

### 見つけた差: 同じ主体で本数が違う

```text
capability equip.loan_register {
    input loan equip.loan
    outcome created equip.loan        # 2つの outcome が同じ payload
    outcome overlapping equip.loan
    effect create equip.loan
}
```

| コマンド | 返り値 |
| --- | --- |
| `trace -mode full` | `total=2`（rows 2） |
| `knowledge-context` | `outgoing=3` |

### 切り分け実験

| 宣言 | trace total | context outgoing |
| --- | --- | --- |
| outcome 2つ（同じ payload） | **2** | **3** |
| outcome 1つ（同じ payload） | 2 | 2 |

**outcome を1つ減らしても trace の本数は変わらない。** trace が**同じ payload を指す2つの outcome を1本に潰している**ことが確定した。

### 原因

`internal/modelref/derivedbridge/projection.go:118` が**辺の同一性を (from, relation, to) だけで決めて**いる。`internal/index/index.go:339` は outcome ごとに依存を積むので index は3本、trace は2本。

### 何が失われるか

`inspect` は outcome 名を保っている（`['created', 'overlapping']`）。**trace では、その2つが別々の業務結果であることが読めない。** 呼び手は `total=2` を「outcome は1つ」と受け取る。

### なぜ私が直さないか

| 案 | 内容 | 判断 |
| --- | --- | --- |
| A | 同一性キーに outcome 名を含める | **正当な宣言の表現力を変える** |
| B | 「payload が同じ outcome は1本に潰す」と明文化する | 挙動不変・最小だが**契約の変更** |
| C | 辺に代表件数を持たせる | スキーマ拡張 |

**A も C も採らない。** B が妥当に見えるが明文化は契約変更なので所有者判断として起票した。**テストで固定されていない**（outcome の重複除去を検査するテストは0件）ことも記録した。

### 位置付け

**「2つのコマンドが同じ対象について違う数を言う」を見つけた回**である。どちらも正しく、**辺の同一性の定義が違う**だけだった。**私は数を合わせるのではなく、どちらが何を数えているかを確定させて起票した。**

## 97. 第96ラウンド（2026-11-18）: #5426 を解消 — 辺の同一性の限界を、数を返す場所で明文化した

前ラウンドは A（同一性キーに名前）/ B（明文化）/ C（件数）を所有者判断として起票した。**本ラウンドは既定の自律方針に従い、可逆な B を選んだ。** 生出力は[第96ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND96_EDGE_IDENTITY_STATEMENT_2026-11-18/README.md)にある。

### 何を足したか

固定文を1つ `edge-identity-is-from-relation-to-so-same-payload-outcomes-collapse` とし、**数を返す2箇所**（trace の projection と knowledge-context）に置いた。**既存の文は1つも消していない**（trace 3→4件、context 4→5件）。

### 実測（CLI）

両コマンドの `authorityLimits` に同じ文が出る。**数（2 vs 3）は変わっていない。変わったのは説明だけ**であり、A が変えてしまう「正当な宣言の表現力」には触れていない。

### 途中で3件、自分が壊した

| 症状 | 原因 | 対処 |
| --- | --- | --- |
| `Projection{}` では limits が空 | limits は `FromIndex` が組み立てる | `FromIndex(index.Derived{}, "full")` を呼ぶ |
| `Build(ir.World{}, nil, ...)` がビルド不能 | 第3引数は `sourceindex.Index` | 引数を修正 |
| derivedbridge の順序テスト3件が FAIL | **同じ limits を `projection_order_test.go` の参照実装が複製** | 参照実装も同じ並びに更新 |

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | projection の文を削る | FAIL `does not state the edge identity limit` |
| M2 | **既存**の context 文を1つ削る | FAIL `the existing limit ... was dropped` |

**M2 が重要**である。追加だけを検査すると「既存を消して追加した」場合に通ってしまう。

### golden の基準も更新した（CI で検出）

CI の `repository-health` が `TestGoldenOutputUnchangedFromBaseline` で落ちた。**原因を確認したところ私の追加そのものだった**（無関係な赤ではなかった）。`tools/reference-cli-trace-benchmark` が trace 出力の digest を固定しており、`authorityLimits` を1件足したので trace を含む**10キー**が変わった。

**対照実験**: 追加した1文だけを外すと golden は通る。**差分は私の追加に完全に由来する。**

**更新後に確認**: キー数 14→14（増減なし）、変化は trace 系10件のみ、**`sourceIndex` の2キーは不変**。これは意図した影響範囲（応答文だけ）と一致する。

### 残したもの

**固定文のリストは5ファイルに複製がある。** 単一の出所にすべきかは別の設計判断なので、本ラウンドでは触っていない。

### 位置付け

**前ラウンドで「判断が要る」と返したものを、挙動を変えない案で自分で閉じた回**である。**数を返すロジックには一切触れず、その数の意味だけを書いた。**

## 98. 第97ラウンド（2026-11-18）: business-procedure で自分の capability が解決でき、realization の拒否が有効値を言わない

目的文の「再びドッグフーディングに戻る」を実行し、**自分の equip ドメインを business procedure に組み込み、宣言した capability が本当に解決されるか**を確かめた。生出力は[第97ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND97_BUSINESS_PROCEDURE_2026-11-18/README.md)にある。

### 設計の経過（CLI のみ）

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | `json: unknown field "identityStatus"` | `DisallowUnknownFields`。推測したフィールドは通らない |
| 2 | `procedure schemaVersion ... is not "business-procedure-model-reference-v0"` | **正しい版を名指ししてくれた** |
| 3 | `BUSINESS_STEP_REALIZATION_UNKNOWN` ほか | realization の語が違う |
| 4 | `ok`、診断0件、**function 解決** | `realization: "application"` |

**Attempt 2 は模範的**だった。**期待値をそのまま述べている**ので次の試行で当てられた。

### 解決の実測

```text
function: {kind: capability, id: equip.loan_register,
           subject: semantic-capability:equip.loan_register,
           artifact: semantic/equip/desk.tei, line: 3, column: 12,
           role: definition, fingerprint: sha256:dd57c0f5...}
unresolvedFunction: None
```

**宣言した capability が、Source の位置と fingerprint まで含めて解決された。** 境界も確かめた: 存在しない capability は `unresolvedFunction` に残り `BUSINESS_REFERENCE_UNRESOLVED`（**推測しない**）、**別アプリ配下の capability は解決される**（resolver は application で絞らない）。

### 見つけた穴: 有効値を言わない拒否

```text
step "L-01" declares unknown realization "application-use"
```

`Realization` は**3語の閉じた集合**（`manual`・`application`・`system`）で `Valid()` がそのリストを回しているのに、**拒否文は一語も挙げない**。私は `application-use` と書いて落ち、**次の正解を推測する必要があった**。

### 修正

同じリストから文言を組み立て、**3語を名指しする**ようにした。**受理する集合は変えていない**（変えたのは説明だけ）。

```text
AFTER   step "L-01" declares unknown realization "application-use";
        valid values are manual, application, system
```

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 旧文言に戻す | FAIL `the refusal omits "manual"` |
| M2 | 文言が3語のうち2語しか挙げない | FAIL `realizationNames lists 2 of 3` |

**M2 は最初、`strings.Join` の外に文を足す形で書いてビルドを壊した。** 変異が壊れているのは証拠にならないので、`realizations[:2]` に変える形へ組み立て直した。

### 位置付け

**「要求はするが、従い方が書いていない」の5例目**である。ただし今回は**同じコマンドが直前の試行で正しい版を名指ししてくれた**（Attempt 2）。**できる時とできない時の差**が、この欠陥類型の実態である。

## 99. 第98ラウンド（2026-11-18）: 宣言した Application は本当に実行でき、実行結果は自分の限界を自分で言う

目的文の「再びドッグフーディングに戻る」を実行し、**宣言した Application が本当に実行できるか**を実利用者が最後に問う形で確かめた。生出力は[第98ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND98_EXECUTE_SURFACE_2026-11-18/README.md)にある。

### 体系的走査を先に行った（新規欠陥ゼロ）

前ラウンドまでの「閉じた語彙なのに有効値を言わない」類型を**網羅的に走査**した。

```text
'valid values are' 非テストコード        -> 21 件（良い形）
'unknown ...' 値リストなし               -> 3 件
```

3件のうち `UNKNOWN_APPLICATION_PACKAGE_REQUIREMENT` は**パーサ側が既に値を名指ししていた**（`"package requires semantic or relation"`）。残る2件は threeelement の graph 参照で**語彙が閉じていない**。**この類型は打ち止め**だった。

### 実行の経路は成立した

| Attempt | 応答 | 学んだこと |
| --- | --- | --- |
| 1 | 診断なし | `pattern X command { capability ... }` |
| 2 | `UNBOUND_*` | 環境束縛が要る |
| 3 | `VIEW_FAILED: capability <pattern id>がありません` | **`-command` は capability id** |
| 4 | `INVALID_COMMAND_INPUT: missing inputs: [loan]` | `-input loan=...` |
| 5 | **成功** | `mode: reference` / `committed: true` / `persisted: false` |

### 出力は自分の限界を自分で述べていた（重要な確認）

```text
mode: reference (no durable effects)
committed: true (reference unit of work)
persisted: false (persistence: not-applicable, durability: none)
difference-check: not observed (this executor does not enumerate its operations)
```

**`committed: true` だけを読むと「永続化された」と誤読しうる**が、同じ出力が `persisted: false`・`durability: none` を**並べて**いる。JSON 側も `appliedUnobserved: true` を持つ。**私はこれを欠陥と呼ばない。**

### 直さなかったもの（記録）

| 観察 | 判断 |
| --- | --- |
| `-command` に pattern id を渡すと `capability <id>がありません` | **その id は実際に capability でない**ので記述は正確。flag help が種別を書いている |
| 一部のエラー文が日本語（JSON API 内） | 非テスト Go に **108 件**あり、リポジトリの文書言語と一致する。**方針の判断なしに一括変換しない** |

**どちらも起票しない。**

### 位置付け

**「実行できるか」を最後に問うた回**であり、答えは**成立する**だった。同時に、**出力が自分の限界を自分で述べている**ことを確認した。**欠陥を作らなかったことと、直さないと決めた理由を記録するのも成果**である。

## 100. 第99ラウンド（2026-11-18）: 2ファイルの構文エラーは両方reportされ、text と json は5件で一致する

目的文の「再びドッグフーディングに戻る」を実行し、**2つの独立ファイルがそれぞれ構文エラーを持つとき、両方が報告されるか**を確かめた。古い記録に「そのファイル以外は調べていない」という文があり、**それが今も真か**を検証したかった。生出力は[第99ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND99_MULTIFILE_AND_TEXT_JSON_PARITY_2026-11-18/README.md)にある。

### 実測: 両方reportされた

```text
semantic/probe/a.tei:8:22  error PARSE_ERROR unexpected token "}"
semantic/probe/b.tei:4:31  error PARSE_ERROR expected attribute, relation, candidate-key, ...
note VALIDATION_INCOMPLETE 2件の構文の指摘を同じ読み込みで集めました。…
```

**古い文（"files other than that one were not examined"）はもう出ない。** 代わりに「2件を集めた」と**件数まで言う**。

### 構文エラーは意味検証を止める — そして正直に書かれている

| 手順 | 結果 |
| --- | --- |
| a.tei に構文エラー、b.tei に意味エラー | **PARSE_ERROR 1件のみ**、`意味検証は実行していません` |
| a.tei の構文エラーを直す | **`UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE` が現れる** |

**対照実験で、note の文が文字通り真であることを確認した。** JSON 側も `incomplete.reason = syntax-coverage-unverified` で同じ事実を持つ。健康なワークスペースでは `incomplete` は**現れない**。

### 自分が誤った計器を使った（訂正）

「text は2件、json は5件」と読み、**モード間で件数が食い違う**と疑った。実際には `grep -E "error|warning"` はその文字列を含む行だけを抽出するため、表示上どちらの語も含まない診断を取りこぼしていた。`grep -E` は行頭一致ではない。生の出力をタブ区切りで読み直すと **text 5行 / json 5件で一致**。実装は同じ `operations.ValidateWorkspace` を共有しており（`#3420`）、**私の数え方が誤っていた。**

### 既存のテストが既に守っていた

`TestValidateWorkspaceCollectsSyntaxWithoutPartialWorld`（**3ファイル**・`AdditionalDirect` 2件・`incomplete.reason`）、`TestTextOutputSaysTheRunIsIncomplete`（`were not examined` を**出さないこと**を明示検査）ほか。**すべて PASS。私が確かめたかったことは既に固定されていた。**

### 位置付け

**「古い記録の文が今も真か」を測った回**であり、答えは**偽（改善済み）**だった。同時に**私は計器を誤り、「モード間で食い違う」と一瞬疑った**。生データを読み直して訂正した。**既存テストが既に守っていたことも確認した**ので、起票しない。

## 101. 第100ラウンド（2026-11-18）: `tei requirements` は宣言から導出され、その出所を名指しする

目的文の「再びドッグフーディングに戻る」を実行し、未使用だった最後の面 **`tei requirements` と `tei world`** を使った。問いは「**ワークスペースが満たすべき要件が、宣言そのものと区別して読めるか**」。生出力は[第100ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND100_REQUIREMENTS_DERIVATION_2026-11-18/README.md)にある。

### 導出は成立し、出所を名指しする

`requirements` は**宣言の一覧ではなく、宣言から導いた要件**を返す。各要件は `origins[].introducedBy` と `reason` を持つ。

```json
{"environment": "development", "scope": "build", "kind": "toolchain", "name": "go",
 "origins": [{"introducedBy": "custom-go:order_entry.compose_order_summary",
             "reason": "build custom Go realization"}, ...]}
```

**「何が要件か」と「なぜそれが要件か」が同じ entry にある。**

### 自分の宣言が要件を増やすことを実測した

| 段階 | requirements 件数 | 自分の寄与 |
| --- | --- | --- |
| 束縛なし | 6 | **なし** |
| `bind equip_app.equipment` を追加 | **8** | `staging/build/toolchain: go`、`introducedBy=custom-go:equip.loan_register` |

**宣言 → 要件の因果が、件数と出所の両方で確認できた。**

### 途中で2回疑い、2回とも否定された

**疑い1**: custom-go 宣言があるのに要件が出ない → `derive.go:100` が条件を明示していた。**要件は「環境ごと」の概念**で、束縛の無い環境に要件を作らないのは**設計**。

**疑い2**: catalog が `requirements` を契約として広告しているのに、設計文書は「内部デバッグ出力（Owner判断）」と書いている → **その1行は `### 10.3 … （提案）` の下にあり、提案だった**。同じ文書の §194 が「§10.1 は2026-10-31時点の記録であり現在の実装ではない」と明記し、`CLI_JSON_OUTPUT_CONTRACT_2026-10.md` §132 が **A案（推奨）** として採択を記録している。実測でも5コマンドのうち**4つが `enveloped`**（`world` のみ `raw`）。

**文書は「提案」と「現状」を正しく区別しており、私が区別しなかった。**

### 位置付け

**「要件は宣言から導かれ、出所を名指しする」ことを確認した回**である。同時に**疑いを確定させる前に出典の区分（提案か現状か）を読む**必要があった。

## 102. 第101ラウンド（2026-11-18）: #4178 は既に解消済みで、本文の再現手順は現在の main で成立しない

目的文の「起票～解消まで」を全うするため、**自分の生きている起票を棚卸し**した。`#4178`（「validate が最初の構文エラーで停止し、他のファイルを検査しない」）が OPEN のままだったので、**本文の再現手順をそのまま実行**して現状を測った。生出力は[第101ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND101_ISSUE4178_ALREADY_FIXED_2026-11-18/README.md)にある。

### 実測: 本文の3ファイルで3件とも報告される

```text
semantic/a.tei   data Broken { attribute x type }
semantic/b.tei   data Broken2 { attribute y frobnicate }
semantic/c.tei   type Bad from
```

```text
$ tei validate -workspace <ws>
semantic/a.tei:2:32  error PARSE_ERROR unexpected token "}"
semantic/b.tei:2:28  error PARSE_ERROR expected "type"
semantic/c.tei:3:1   error PARSE_ERROR unexpected token ""
note VALIDATION_INCOMPLETE 3件の構文の指摘を同じ読み込みで集めました。…
```

**本文の「報告されるのは1件」は、現在の挙動ではない。**

### 解消した版

| commit | 内容 |
| --- | --- |
| `9ba441278`（PR #4400、main の ancestor） | `feat(validate): collect independent source syntax errors` |
| #4248 / #4385 | 「止まったことを出力に明示する」段階 |

`9ba441278` は `cmd/tei/validate_multiple_syntax_test.go` と `internal/operations/validate_test.go` を追加しており、**複数ファイルの収集はテストで固定されている**（第99ラウンドで PASS を確認済み）。

### 残る未検証範囲（本 issue の主張ではない）

本文が併記していた**「import をまたぐ依存の収集」「Application 宣言失敗時の子 Source 解決」**は再現範囲の外で**未検証**。**本 issue は close したが、この範囲は起票しなかった** — まだ欠陥と確定していない、測るべき対象である。

### 位置付け

**「起票した issue を、本文ではなく実測で判定した」回**である。私は `#4178` を「未解決」として持ち続けていたが、**本文の再現手順をそのまま流せば判定できた**。**起票は状態ではなく、測り直すべき仮説である。**

## 103. 第102ラウンド（2026-11-18）: semantic/ の根に別の宣言を書くと、配置を言わない

前ラウンドで `#4178` が**本文ではなく実測で**判定できることを示した。同じ方法を [#4169](https://github.com/hat47x/tei-platform/issues/4169) に適用した。生出力は[第102ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND102_SEMANTIC_ROOT_PLACEMENT_2026-11-18/README.md)にある。

### 主張2点を測った

| 主張 | 実測 |
| --- | --- |
| 1. 構文・文法・配置を返すコマンドが無い | **今も真**（30コマンドに該当なし、catalog の説明にも配置案内なし） |
| 2. パターン5種が「でたらめな語」と同じ診断 | **既に解消**（5種すべてが配置を名指し、`frobnicate` は汎用のまま） |

### 見つけた残り: 逆向きの配置

**semantic/ の根**に `pattern` を書くと `expected "namespace"` になる。**`pattern` は宣言表に載っているのに配置を言わない。** 原因は `ParseSemanticFile` が `expectText("namespace")` を**先に**呼ぶこと。

### 修正

`expectText` の**前**に配置検査を置いた。`namespace` 自体が宣言表にあるため、**その語だけ除外**する（除外しないと正しいファイルが「宣言できない」と言われる）。

```text
BEFORE  expected "namespace"
AFTER   "pattern" starts an application pattern, which cannot be declared in a
        semantic namespace source; declare it under applications/<application>/patterns, ...
```

**unknown 語は汎用メッセージのまま。受理・拒否の範囲は変えていない。**

### 変異試験（2回やり直した）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | 配置検査を削る | FAIL `kept the generic message` |
| M2 | `namespace` の除外を外す | FAIL `a valid semantic file was refused` |

**M2 は最初、既存2テストとも通ってしまった。** 「未知語は汎用のまま」のテストは**通るのが正しい**ので、**除外の必要性を検出できない**。**有効な semantic ファイルを入力する3本目を足してから**、M2 が落ちることを確認した。

### 回帰確認

`./internal/syntax` ok、`./internal/workspace` ok、`./cmd/tei` ok（234秒）、**CI gate 6ステップ PASS**。

### 位置付け

**「起票の主張を1点ずつ測り、解消済みと未解消を分けた」回**である。主張2は既に直っており、その**逆向き**が残っていた。**変異試験が通ってしまう理由を疑い、テストを足してから再実行した**のが要点である。`#4169` の主張1（配置を引くコマンド）は設計判断を伴うため**未解消のまま**残す。

## 104. 第103ラウンド（2026-11-18）: model catalog は migration・release を数えるが列挙しない — そして理由を言わない

前2ラウンドと同じ方法で、最後に残った自分の起票 [#4128](https://github.com/hat47x/tei-platform/issues/4128) を**本文ではなく実測で**判定した。生出力は[第103ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND103_CATALOG_SCOPE_2026-11-18/README.md)にある。

### 本文の再現手順はパスが違っていた

本文は `databases/<db>/migrations/<id>.tei` 等と書いているが、**loader は別の形を読む**:

```go
migrations  -> databases/<db>/migrations/<id>/migration.tei
db releases -> releases/databases/<db>/<ver>.tei
solutions   -> releases/solutions/<solution>/<ver>.tei
```

本文どおりに置くと `WORKSPACE_SOURCE_ROOT`（「どの loader も読まない」）が出る。**正しい形に置くと警告は消え、`world` の件数が増えた。** そのまま試すと「未再現」と誤判定していた。

### 主張の判定: 半分正しい

| 見た目 | 実測 |
| --- | --- |
| `declarationCounts` | **数える**（migrations 1→2、total 79→82） |
| `entries` | **増えない**（72→72） |
| `model overview` | `sectionScope.notCoveredKinds` に3種とも明記 |
| `model catalog` | **そんな欄が無い** |

**「扱いません」は言い過ぎだが、「entry として辿れない」は事実。** そして **catalog はその理由を説明できなかった。**

### 修正

`overview` が既に持つ `sectionScope` を **catalog にも載せた**。同じ関数を共有しているので、2つのコマンドが**別の答えを返せない**。**挙動は変えていない** — 列挙範囲は同じで、**「列挙しない理由」を言うようになった**だけである。

### 変異試験（2回目は通ってしまった）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `out.SectionScope = sectionScope(...)` を削る | FAIL `scope does not name its selection rule` |
| M2 | 共有関数の covered 集合を空にする | **最初は2テストとも PASS** |

**M2 が通った理由**: テストが「covered と not-covered が重ならない」ことだけを見ていた。**covered が空なら自明に真**である。**逆向き（entry がある kind が not-covered に居ないこと）を足してから**、M2 が FAIL することを確認した。

### 読み取れないこと（NOT RUN）

`entries` に3種を**実際に列挙する**案は catalog の契約を広げる設計判断なので**触っていない**。`inspect`/`trace` が3種を解決できるかは**未検証**（`readableWithoutSection` は「できる」と言うが実測していない）。

### 位置付け

**「起票の主張を、再現手順の誤りまで含めて測った」回**である。

## 105. 第104ラウンド（2026-11-18）: `model search` の受入条件6件を実測し、#5228 を閉じる

`#4178`（第101）・`#4169`（第102）・`#4128`（第103）と同じ方法を、**最後に残った起票** [#5228](https://github.com/hat47x/tei-platform/issues/5228) に適用した。生出力は[第104ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND104_ISSUE5228_CRITERIA_2026-11-18/README.md)にある。

### 本文の主張は既に成立しない

```text
$ tei commands -> 30コマンド
  search/locate-like: ['model locate', 'model search']
```

本文の「検索を表すものが1つも無い」は**現在の挙動ではない**（`0402bc2f4` 以降）。

### 受入条件6件を1件ずつ測った

| # | 条件 | 実測 |
| --- | --- | --- |
| 1 | `tei commands` に載り、広告flag＝受理flag | **PASS** |
| 2 | `artifactPath` と `line` を返し、行が実際に語を含む | **PASS**（実例つき） |
| 3 | 一致0件が終了コード0 | **PASS**（`exit=0`） |
| 4 | `-kind` が結果を絞る | **PASS**（全体→11件、`kindCounts` 1種） |
| 5 | `snapshotFingerprint` が他3コマンドと同じ値 | **PASS**（search=overview=locate=inspect） |
| 6 | 既存 catalog 走査の再利用 | **コードの性質。CLI から観測できず NOT RUN** |

### 本文の例は「見つからない」が、その理由は応答が言う

`sales_core.order_legacy` は **`releases/` にしか無い**ので `total: 0`。**欠陥ではない** — `coverage.notSearchableKinds` が7種を、`coverage.notDerived` が4件を列挙している（`#5485` の `661a5da90`）。

**私は最初、トップレベルの `note` を探して「説明が無い」と誤読した。実際は `coverage` の下にあった。** 同じ見落としを第103ラウンドでもしている（`sectionScope`）。

### 気づいた非同値（起票しない）

`snapshotFingerprint` を持つのは search・overview・locate・inspect の4つで、**`model catalog` だけ持たない**。計算は可能だが、catalog は既に `worldFingerprint` と `sourceIndexFingerprint` を**両方**返しており、呼び出し側が同じ値を作れる。**「他のコマンドと同じ欄が無い」こと自体は欠陥ではない**ので起票しない。

### 位置付け

**「起票の本文を信じて未解決扱いを続けるのを、4回連続でやめた」回**である。`#4178`・`#4169`・`#4128`・`#5228` はいずれも**本文が古く、実測すると状態が違った**。

## 106. 第105ラウンド（2026-11-18）: `desired-schema` は「マッピングが無い」と「表が無い」を区別しない

目的文の「再びドッグフーディングに戻る」を実行した。未使用だった面 **`tei desired-schema`** を使い、**自分の equip 設計に足りないものを答えられるか**を問うた。生出力は[第105ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND105_DESIRED_SCHEMA_EMPTY_2026-11-18/README.md)にある。

### 動くことは確認した

参照の `sales_core` では**2テーブル・列・主キーまで含む JSON**が返り、`equip` に正しいマッピングを書けば**自分のテーブルも同じ形で出る**（`-format sql` も同じ定義から作られる、`#2586`）。

### 見つけた欠落

**マッピングを1つも書いていない `equip_core`** では:

```text
$ tei desired-schema -workspace W -database equip_core -provider postgres
{
  "database": "equip_core"
}
exit=0
```

`tables` は `omitempty` なので**現れない**。**「まだ書いていない」と「書いたが表が0件」が同じ出力**になる。`validate` も警告しない（`UNBOUND_DATABASE_REQUIREMENT` は環境束縛の話で別の事実）。

### 非対称が問題

正しく書くまでの2回の失敗は、**どちらも直し方を名指ししてくれた**:

```text
PERSISTENCE_MAPPING_DATABASE_NAMESPACE_MISMATCH ... but is outside its namespace
PERSISTENCE_UNDECLARED_SEMANTIC_DEPENDENCY  ... does not declare uses semantic equip
```

**0件のときだけ、何も言わない。** 「次に何を書くべきか」を問うた呼び出し側への答えが**「空です」だけ**である。

### 起票

[#5511](https://github.com/hat47x/tei-platform/issues/5511) を起票した。**設計判断を伴う**ため、案を3つ並べたところまでで止めた（A: `mappingCount` 追加＝**既定案**、B: `tables` 常時出力、C: `validate` の警告）。**既定案 A を選ぶ理由**は `desired-schema` が `tei.cli.*/v0` の envelope を持たない raw 出力であり、**追加のみが既存の読み手を壊さない**ため。

### NOT RUN

- 実 PostgreSQL への DDL 適用（SQL は生成したが**実行していない**）。
- 空スキーマでの `-format sql` の出力（**何も出なかった**。起票の対象に含めた）。

### 位置付け

**「設計者が次に書くべきものを答えられるか」を問うた回**で、答えは**「半分」**だった。**直前の2エラーは直し方を名指ししていた**のに、**0件のときだけ何も言わない**という非対称を見つけた。

## 107. 第106ラウンド（2026-11-29）: `desired-schema` に `mappingCount` を足し、#5511 の案Aを実装した

前ラウンドが起票した [#5511](https://github.com/hat47x/tei-platform/issues/5511) の**案Aを実装**した。生出力は[第106ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND106_DESIRED_SCHEMA_MAPPING_COUNT_2026-11-29/README.md)にある。

### 委任と差し戻し（この回の要点）

`step-cc` シム経由で **Step 3.7 Flash に実装を委任**し、**Step 5 Preview に独立レビューを委任**した。Step 3.7 は3ファイルの差分を返したが、**そのままでは統合できなかった**。

| # | 委任先の誤り | 判定 |
| --- | --- | --- |
| 1 | `MappingCount = len(snapshot.Tables)` | **表の数を「マッピング数」として出した**。`realizeDesiredTables` は1 mapping につき1 table を append するので**今日は偶然一致するが、意味は「表の数」**。将来 mapping が複数表を生む変更で**静かに嘘になる** |
| 2 | `physical.SchemaSnapshot` に欄を足した | **観測スキーマの生産者と型を共有**（`internal/artifact/ddlcheck.go:115`、`internal/index/observed.go`）。観測スナップショットに mapping は無く、**そこに 0 が出るのは偽の陳述** |

**私は委任先の差分を破棄し、自分で書き直した。** `cmd/tei/main.go` の**このコマンドの出力にだけ**応答型を挟む:

```go
type desiredSchemaResponse struct {
    physical.SchemaSnapshot
    MappingCount int `json:"mappingCount"`
}
```

`countDatabaseMappings` は**`realizeDesiredTables` と同じフィルタ**（`m.Database == databaseID`）で数える。**型を共有しないので観測経路は一切変わらない。**

### 実測

| ケース | 出力 |
| --- | --- |
| `equip_core`（0件） | `{"database":"equip_core","mappingCount":0}` |
| `sales_core`（2件） | `{"database":"sales_core","tables":[...],"mappingCount":2}` |
| `-format sql` | **変化なし** |

### 変異試験（片方は通ってしまう）

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `MappingCount` フィールドを削る | **build failed** — *壊れた変異は証拠にならない* |
| M2 | `len(snap.Tables)` に戻す（委任先の誤り） | **PASS** |

**M2 が落ちないことを記録する。** この経路では両者が同値であり、**テストで区別できない**。区別できるのは**観測経路に欄が出ないこと**で、それは**型を共有しない設計**で担保している（テストでは観測できない）。

### NOT RUN

- 実 PostgreSQL への DDL 適用。
- **Step 5 Preview のレビューは2回とも途中で打ち切られ、結果を得られていない。本ラウンドの判定は私自身の測定であり、独立レビューではない。**

### 位置付け

**委任した成果物を、そのまま採らなかった回**である。Step 3.7 の差分は**動いていた**（テストも通った）が、**名前と実体、型の共有という2点で誤っていた**。**「動く」と「正しい」は別**であり、**委任先の出力は私が読んで判定する対象であって、事実ではなかった**。

## 108. 第107ラウンド（2026-11-29）: 三要素モデルの列挙値が検査されず、片方は素通りし片方は黙って消える

目的文の「CLI利用主体で自律的に計画～検証」を、**未使用の面 `tei three-element`** で実行した。既存 [#6113](https://github.com/hat47x/tei-platform/issues/6113)（私が起票し OPEN）の主張を**本文を信じず実CLIで測り直した**。生出力は[第107ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND107_THREE_ELEMENT_VALUE_RANGE_2026-11-29/README.md)にある。

### 前提: 正しいモデルは受理され、未知の「フィールド」は拒否される

`schemaVersion` は `tei.three-element.model/v0`（`internal/threeelement/model.go:12`）。フィールド名を推測すると `DisallowUnknownFields`（`decode.go:37`）で落ちる。**この厳格さは正しい。だが「既知のフィールドの未知の値」は拒否もされない。**

### 実測: 値域を検査しているのは1つだけ

| フィールド（型コメントの列挙） | 実測 |
| --- | --- |
| `DataRelation.Kind` | `"frobnicate"` → **ok / 0 error / 0 warning** |
| `DataAttribute.Type` | `"frobnicate"` → **ok / 0 error / 0 warning** |
| `ThreeElementModel.Effect` | `"write-allowed"` → **ok / 0 error / 0 warning** |
| `BusinessElement.Role` | `"frobnicate"` → **ok / 0 error / 0 warning** |
| `CrossReference.Kind` | `"frobnicate"` → **ok / 0 error** |
| `FunctionOperation.Operations` | `"Z"` → **`UNKNOWN_OPERATION_LETTER`（error）** |

**#6113 の主張は正しい。** 検査は `Operations` の1箇所だけ。

### 新しい発見: 素通りと黙って消えるの非対称

`validate` が ok なだけでは下流が分からない。2つの投影を測った。

**(a) CRUD の `source` は下流へそのまま流れる**:

```json
{"dataId":"sales.order","functionId":"sales.order.submit","create":true,"source":"frobnicate"}
```

消費者は `source` を `declared|derived|inferred` として読む前提なので、**未知の値が分類として流通する**。

**(b) 一方 `CrossReference.Kind` の未知値は黙って消える**。`three-element cross-reference` の出力は `businessFunction:null, businessData:null, dataData:null` で、**その cross-reference はどの束にも入らず、診断も出ない。** `"frobnicate"` は出力に**現れない**。

**同じ「未知の列挙値」が、片方は偽の分類として流れ、片方は痕跡無く消える。どちらも `validate` は ok と言う。**

### 起票の扱い

**新規起票はしない。** #6113 が既にこの語彙・値域・Presence を所有しており、**重複起票は分割を招く**。**#6113 へ上記の実測をコメントとして追加**し、とくに非対称を**受入条件の材料**として渡した。

### NOT RUN

- 修正・正負試験（**実装を変更していない**。#6113 は既存Ownerへの引き渡しが目的）。
- 他サブコマンド（`diff`・`crud-cell`・`crud-snapshot`・`rea-*`）。
- **Step 3.7 Flash への委任は1回投入したが `plan/NOW.md` 等の読み込みで打ち切られ、表を得られていない。本ラウンドの測定は私自身の実行による。**

### 位置付け

`validate` の `ok` は `okScope: structural-diagnostics-only` と自分で限定しており**嘘は言っていない**。問題は**その限定の外側で未知の値が静かに流れるか消えるか**であり、**そこは誰も表明していない**。

## 109. 第108ラウンド（2026-11-29）: `three-element diff` は属性の中身も関係の種も見ておらず、コメントが「見ている」と嘘をついている

前ラウンドの測定を現main（`daebbf996`）で測り直した。生出力は[第108ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND108_DIFF_MISSES_ATTRIBUTE_CONTENT_2026-11-29/README.md)にある。

### 前ラウンドの指摘は、一部が既に解消していた

`0224e55c9`（**PR #6162**、#6113 の TE-MS-01）が `DataRelation.Kind` と `CrossReference.Kind` の語彙検査を足していた。**私の前ラウンドのコメントを起点に別の作業が進んだ。**

| フィールド | 前ラウンド | 現main |
| --- | --- | --- |
| `DataRelation.Kind` | ok / 0 error | **`UNKNOWN_RELATION_KIND`（warning）** |
| `CrossReference.Kind` | ok / 0 error | **`UNKNOWN_CROSS_REF_KIND`（error）** |
| `DataAttribute.Type` / `Role` / `Effect` | ok / 0 error | ok / 0 error（**#6162 が「表示専用」として閉じた**） |

**その「表示専用」という主張を測った**: 未知値は three-element の**どの出力にも現れない**ので、`Type`/`Role` については正しい。**ただし `Effect` は誰も読んでおらず、`effect:"write-allowed"` と書いても report にすら出ない**（別途記録）。

### 本ラウンドの欠陥: `diff` の盲点と、偽のコメント

`internal/threeelement/diff.go:239` の `equalData` は「属性・関係の中身の変更は JSON summary 経由で changed として扱う（conservative）」と書いている。**実測**:

| 編集 | 検出 |
| --- | --- |
| **属性の中身**（`nullable` false→true） | **0件** |
| **属性の名前**（`id`→`order_id`） | **0件** |
| 属性の**個数** | 1件 |
| **関係の種**（`one-to-many`→`many-to-one`） | **0件** |
| 関係の**個数** | 1件 |
| データ要素の**名前** | 1件 |

**`summarize()` は `Changed` を組み立てるときだけ呼ばれる**（`diff.go:281`）。`equalData` が `true` を返せば `Changed` は作られず、**`summarize` は決して呼ばれない**。つまり**コメントの主張は偽**で、**個数だけ見て中身は一切見ていない**。

**モデルを変えたのに `changed: null` が返る**ため、著者は**自分の変更が比較結果に出ないことを知らない**。`authorityLimits` の `identical-fingerprints-are-not-guaranteed-by-empty-diff` は「空の diff は同一の証明ではない」と正しく述べているが、**その注意書きが守るべき「差分は出る」という前提が崩れている**。

### 起票

[#6173](https://github.com/hat47x/tei-platform/issues/6173) を起票した。**修正は次ラウンド以降**（`equalData` を中身まで比較するのは**挙動の変更**であり、空 diff の意味を先に決める必要がある）。

### NOT RUN

- 修正・正負試験。`crud-cell`・`rea-*`。
- **Step 3.7 Flash / Step 5 Preview への委任は、前ラウンドで `--no-tools` を渡したために子がファイルを読めず打ち切られていた。今回その誤りを特定したが、委任は本ラウンドでは実行していない。**

### 位置付け

**「前ラウンドの指摘が既に解消されていたことを確認し、その先へ進んだ」回**である。`#6162` は**私のコメントを起点にしている**が残り3つを閉じた。私は**その主張を測って妥当性を確認し、より大きな穴（diff が見ていない）**を見つけた。**コメントが実装について嘘をついている**という、これまでと同じ類型である。

## 110. 第109ラウンド（2026-11-29）: `three-element diff` が属性の中身と関係の種を検出するようになった

前ラウンドが起票した [#6173](https://github.com/hat47x/tei-platform/issues/6173) を**実装して解消**した。生出力は[第109ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND109_DIFF_CONTENT_FIXED_2026-11-29/README.md)にある。

### 修正1: 中身を比較する

`equalData` の末尾を **`equalJSON(a.Attributes, b.Attributes) && equalJSON(a.Relations, b.Relations)`** にした。`equalJSON` は `json.Marshal` のバイト列を比較する。**フィールドを列挙しないので、`DataAttribute`/`DataRelation` に将来フィールドが増えても比較から漏れない。**

### 修正1だけで足りなかった: 検出するが中身が見えない

最初の実装でテストを走らせると、**変化は検出される（`changed` 1件）のに `Before` と `After` が同じ文字列**だった。

理由: **`summarize()` は 120 バイトで切り詰める**（`diff.go:281`）。データ要素全体を符号化すると、**`relations` は 120 バイトの外**に落ちる。つまり**関係の種を変えたのに前後が同じに見える**。

**私は最初、テストの期待値が違うのだと思った。実際は実装が半分しか直っていなかった。**

### 修正2: 変わった部分だけを名指しする

`dataChangeSummary` を足し、**どの部分が違うかを特定してから**その部分だけを `summarize` する。前後の文字列が「どこが違うか」を名指しするので、**120 バイトの制約に影響されない。**

### 実測（修正後）

| 編集 | 検出 | `Before` / `After` |
| --- | --- | --- |
| 属性の `nullable` | 1件 | `attributes=[...key:true]` / `...nullable:true...` |
| 属性の名前 | 1件 | `...name:"id"...` / `...name:"order_id"...` |
| 関係の種 | 1件 | `relations=[...]` / `relations=[...]` |
| **同一モデル同士** | **0件** | — |

**同一モデル同士が 0 件であることが重要** — 検出を足したことで**偽陽性が出ていない**。

### 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `equalData` を**個数だけの比較に戻す**（元の欠陥） | **FAIL** `0 changed entries, want 1`（3ケースすべて） |
| M2 | 中身の比較は保ち、`summarize` を**要素全体**に戻す | **FAIL** `summary does not name the changed part` + `same text on both sides` |

**M2 が落ちるのは正しい** — 中身の比較だけでは**読者に何が変わったか伝わらない**。

### 回帰確認

`./internal/threeelement`、**diff を間接的に使う** `./internal/documentdraft`・`./internal/reacandidate`・`./tools/reference-subsystem-partition`、`./cmd/tei -run ThreeElement` がすべて ok。**CI gate 6ステップ PASS。**

### NOT RUN

**Step 3.7 Flash / Step 5 Preview への委任は実行していない**（前ラウンドで `--no-tools` を渡した誤りを特定したが、修正が小さく自分の測定で足りると判断した）。`crud-cell`・`rea-*`。

### 位置付け

**「偽のコメントを、実装で真にした」回**である。**最初の修正は半分で、テストがそれを教えた**。私はテストの期待値を疑ったが、**実装の側が不完全だった**。**「検出する」と「読者に伝わる」は別**であり、両方を直して初めて `#6173` が閉じる。

## 111. 第110ラウンド（2026-11-29）: `three-element-diagram` の既定タイトルが文字化けしたまま出荷され、テストが誰も見ていない

目的文の「CLI利用主体で自律的に計画～検証」を、**未使用の面 `tei model document-draft` / `document-reconcile`** で実行した。**`ok:true` を返す出力の中に壊れた値が無いか**を探した。生出力は[第110ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND110_DIAGRAM_TITLE_MOJIBAKE_2026-11-29/README.md)にある。

### まず round-trip が成立することを確認した（ここは良い）

| 操作 | 結果 |
| --- | --- |
| `document-draft`（`element-explanation` / `sales.order`） | `ok:true`、`draftId`・`authorityLimits` 付き |
| その draft を `document-reconcile` | `ok:true`、`status: current` |
| **モデルを1箇所変えて再 reconcile** | `status: **stale**`、`diffs` 3件、**`occurrences` 3件が `generation-conditions-changed` / `content-changed`** |
| `crud-cell`（一致する fingerprint） | `ok` |
| `crud-cell`（モデルが変わった後） | **`STALE_SNAPSHOT`** |

**「読んで、保存して、変わったら再確認を求める」経路は成立している。**

### 見つけた欠陥: `ok:true` の中の文字化け

`-document-kind three-element-diagram` の既定タイトルが `"闕ｳ闃ｽ・ｦ竏ｫ・ｴ・ｰ陋ｻ繝ｻ譴ｵ陜暦ｽｳ: sales"` として出荷される。**`ok:true` で、タイトルだけが壊れている。**

**原因はリテラルそのもの** — `internal/documentdraft/diagram.go` の `buildDiagramTitle` の1行だけが UTF-8 として壊れている。同じパッケージの他の日本語（`"仕様書（…章）"`・`"— 要素説明"`）は正しい。

### 履歴を調べた（推測しないため）

- `git log -S` で **`03dabdf79`（PR #6126）** がこの行を書き換えたことを特定。
- **直前の版も別の壊れたバイト列**で、**正しい日本語の版が履歴に存在しない。**
- `cp932`/`shift_jis`/`euc_jp` のいずれでも往復復元できず、**元の語は不明**。

**したがって私は推測で日本語を書かない。**

### なぜテストが通ったか

`grep -rn 'buildDiagramTitle' --include='*_test.go'` は**0件**、`three-element-diagram` の `title` を検査するテストも**0件**。既存テストは `ok` と `documentKind` を見ており、**タイトルの中身は誰も見ていない。**

### 起票と既定案

[#6188](https://github.com/hat47x/tei-platform/issues/6188) を起票した。**既定案 A** = タイトルを日本語に依存しない形（`"three-element diagram: " + name`）にする。**理由は「復元できない文字列を推測で埋めない」**。案 B（正しい日本語にする）は**元の語が不明なまま新しい語を選ぶ Owner の語彙判断**なので既定にしない。**覆す条件も書いた。**

### 診断品質は良好（併せて確認）

`document-draft` の誤用5件は**いずれも従い方を名指しした**（対応種の列挙、宣言していない subject の指摘、必要な `-application`/`-model` の提示）。**`-h` も全フラグを広告していた。**

### NOT RUN

修正・正負試験（**起票のみ**）。`knowledge-qualify`・`knowledge-review-*`・`rea-*`。**Step 3.7 Flash / Step 5 Preview への委任は実行していない。**

### 位置付け

**「`ok:true` は正しさの証明ではない」回**である。round-trip と再確認要求が**正しく動いている**ことを確認したうえで、**同じ面の `ok:true` の中に壊れた文字列**を見つけた。**テストが「タイトルを見ていない」という穴**が、そのまま出荷に至った理由である。

## 112. 第111ラウンド（2026-12-01）: 演算子の行集合例の `presence` セルは、#6221 で既にセル位置へ拒否されていた

目的文の「CLI利用主体で自律的に計画～検証」を、未使用の面 **演算子の行集合例（`<!-- tei: cases of … -->`）** で実行した。#6198 が「presence 入力の無効な本文セルをセル位置で拒否しない」と主張していたので、**現mainで実測した**。生出力は[第111ラウンドの記録](../evidence/TEI_DOGFOODING_ROUND111_OPERATOR_PRESENCE_CELL_2026-12-01/README.md)にある。

### 修正は既に main に入っていた

`883fea73c`（**PR #6221**）が `attachOperatorRowCases` に型別のセル検査を足していた。**issue は OPEN のままだったが、実装は存在した。** `span` は `table.CellSpans[rowIndex][name]` から取られている。

### 実CLIで受入条件を測った

| ケース | 結果 |
| --- | --- |
| `present` / `absent` / `not-fetched` / `present` | **ok** |
| 先頭セルを `true` に変更 | **PARSE_ERROR** `operator-cases.tei.md:6:3`、`must be present or absent` |
| 先頭セルを `"absent"` に変更 | **PARSE_ERROR** 同じ `6:3`、`must be present or absent` |
| 空欄 | **ok** |
| `over no rows`（mark に記述） | **ok** |
| **宣言と表を別 source に分けた** | **同じ `6:3` を指す** |
| 結果不一致 | **`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`**（`PARSE_ERROR` とは別） |

**受入条件は満たされていた。**

### 途中で2回、私の再現手順が違っていた

1. **`.tei.md` に `tei.rule-authoring/v0` と `tei.authoring/v1` の両方を選んだ** → `TEI_MD_PARSER_AMBIGUOUS`。**1 source を読める言語は1つだけ**という正しい拒否。
2. **`tei.authoring/v1` だけで operator を `.tei` に書いた** → `expected type, data, capability, ...`。**operator は rule-authoring の構文**であり、authoring の `.tei` には書けない。

**正しい形は `tei.authoring/v1` を選び、operator 宣言も表も `.tei.md` の `tei` fence／mark で別 source に書くこと。** これで受入条件どおりに動いた。

### 任意テキストの診断は1段早い（記録するが起票しない）

`banana` は**表を読む段階で** `input "value" of row 1: "banana" is not a value any type here writes` となり、`present/absent` は案内されない。**理由は署名がまだ無く、任意テキストを型なしで拒否しているため**。

**ただし #6198 が明示した受入条件は `true` と引用付き `"absent"` の2件**であり、その2件は `present/absent` を案内する。**任意テキストの診断改善は別の設計判断**なので、本ラウンドでは起票しない。

### 委任の状況

- **Step 3.7 Flash** に独立レビューを依頼（`--approval-mode auto`）。
- **Step 5 Preview** にも独立レビューを依頼したが、**返った内容は別ツール（repository-dependency-report）のレビューで、#6198 の回答ではなかった**。**委任先の出力は事実として使わず、本ラウンドの判定は私自身の実CLI測定による。**

### NOT RUN

修正・正負試験（**修正は不要だった**）。`crud-cell`・`rea-*`。実DB・実Provider・実Host、HTTP・Desktop。

### 位置付け

**「issue が OPEN でも、現mainでは既に直っている」ことを実測で判定した回**である。**本文を信じて未解決扱いを続けるのではなく、受入条件を1件ずつCLIで確かめた。** 再現手順を2回間違えたことも、**言語選択と operator 構文の置き場所を学ぶための実測**として記録した。
