# TEI DSL Surface — 括弧省略Clojure系Surface・構造マクロ・型付き操作・Shellのread-only Reference

- 状態: **実装候補（Reference）。意味受理・製品CLI・実Provider・Workspace Loadへ接続していない。**
- 親: [#4359](https://github.com/hat47x/tei-platform/issues/4359)（DSL構文）、
  [#2619](https://github.com/hat47x/tei-platform/issues/2619)（Everything is Data）、
  [#2620](https://github.com/hat47x/tei-platform/issues/2620)（Role・自己記述）。
- 比較資料: [#4361](https://github.com/hat47x/tei-platform/issues/4361)の四表層比較、Musubi試作の
  grammar candidate（`musubi-dsl/docs/TEI_GRAMMAR_CANDIDATES.md`）と MUS-03。
- 実行: Repository rootで `go test ./reference/tei-dsl-surface`。
- 受入状況の一覧: [受入チェックリスト](../../plan/evidence/P0_4_DSL_SURFACE_2026-12-13/ACCEPTANCE_CHECKLIST.md)。

## 節の索引

- [何を確かめるか](#何を確かめるか)
- [五つの基本概念](#五つの基本概念)
- [統合デモ（1 Sourceで全表層）](#統合デモ1-sourceで全表層)
- [属性型の語彙（製品stdlibとの一致）](#属性型の語彙製品stdlibとの一致)
- [製品射影可能性の境界（観測。判断はしない）](#製品射影可能性の境界観測判断はしない)
- [診断コードの分類（`docs/adding-an-operator.md`の規則）](#診断コードの分類docsadding-an-operatormdの規則)
- [既存`reference/dsl-language-plugin`（#988）との関係](#既存referencedsl-language-plugin988との関係)
- [Musubi式DSLとの写像（#4361 / MUS-03の比較材料）](#musubi式dslとの写像4361--mus-03の比較材料)
- [表層（同じCarrierの三つの綴り）](#表層同じcarrierの三つの綴り)
- [既存製品Parserとの照合（限定）](#既存製品parserとの照合限定)
- [例示表をデータとして照合する（Everything is Data の一例）](#例示表をデータとして照合するeverything-is-data-の一例)
- [Markdown定義regionの読み取り（既存Scannerの再利用）](#markdown定義regionの読み取り既存scannerの再利用)
- [Roleの形状検査](#roleの形状検査)
- [追加Sourceの読み込み（`:load`）](#追加sourceの読み込みload)
- [CSV行集合（`:rows-csv`）](#csv行集合rows-csv)
- [行集合の型検査（`:check-rows`）](#行集合の型検査check-rows)
- [参照検査（`:check-references`）](#参照検査check-references)
- [宣言順と複数Source](#宣言順と複数source)
- [製品CLI `tei dsl`（read-only観測路）](#製品cli-tei-dslread-only観測路)
- [Data item table（`tei: data`）の読取](#data-item-tabletei-dataの読取)
- [製品Workspaceを直接読む（`LoadWorkspace`）](#製品workspaceを直接読むloadworkspace)
- [Scope（`per <relation>`）](#scopeper-relation)
- [演算の宣言と実装の選択（`implement`）](#演算の宣言と実装の選択implement)
- [製品grammarへの射影（round-trip）](#製品grammarへの射影round-trip)
- [製品Workspace Loaderとの同値（限定）](#製品workspace-loaderとの同値限定)
- [既存製品Rule-authoring Surfaceとの同一Source照合](#既存製品rule-authoring-surfaceとの同一source照合)
- [既存Language provider境界への接続](#既存language-provider境界への接続)
- [型付きデータ操作と判定](#型付きデータ操作と判定)
- [Shell](#shell)
- [Explanation（初見のレビュー面）](#explanation初見のレビュー面)
- [実行結果（2026-12-13、このworktree）](#実行結果2026-12-13このworktree)
- [今回扱わないこと](#今回扱わないこと)
- [担当への引渡し](#担当への引渡し)

## 何を確かめるか

一つの宣言Carrier（**headとkey/value行**）と、五つの基本概念だけで、

1. 宣言的記述（data / type / relation / operator / rule / map）、
2. 型付きデータ操作（positive / relation-unique / 宣言済みoperator）、
3. Roleの投影（同じCarrierがdata・relation・operator・rule・rule-subjectとして使われる）、
4. 写像（alias → canonical ID。未対応は推測せず拒否）、
5. Shell（同じ読取・同じ評価をread-onlyで見る）、

を表現できることを、実装から独立した期待値と、既存製品Parserとの照合で示す。

新しい意味正本・第二Resolver・第二Hostは作らない。中間表現は既存の
`internal/semantic.Namespace` であり、本Referenceの出力は**候補**である。受理は
`internal/sourceacceptance` / Shared Acceptanceの責務のまま。

## 五つの基本概念

| 概念 | 実装 | 説明 |
| --- | --- | --- |
| Form | `form.go`, `reader.go` | symbol / string / number / truth / nil と list・vector・map。行＝1 Form、深い行＝子。`:` は語の区切りであり keyword 記号ではない。 |
| Declaration | `lower.go` の `decl` | head＋同一行の引数＋インデントしたkey/value行。*すべての*宣言がこの同じCarrier。 |
| Application | `ops.go` | `operator + inputs + bindings + typed arguments`。宣言は実行許可ではない。実装の選択は参照実装表にある場合だけ。 |
| Role | `lower.go` の `RoleBinding` | Carrierに付いた用途（data/relation/type/operator/rule/mapping/rule-subject）。投影であり、権限・受理ではない。 |
| Mapping | `lower.go` の `map` と `ResolveRef` | alias → canonical ID の明示写像。書かれたcanonical ID以外は解決しない。 |

これ以外の語彙（条件式の自由文法、汎用Rule Engine、第二Parser Registry、Host）は追加しない。

### 広範な要求と使う概念（このReferenceで実際に通した要求）

| 要求 | 使う概念 | 証拠 |
| --- | --- | --- |
| 数量が正である | rule（positive） | `sales.order_line.quantity_positive` |
| 明細番号が明細の中で一意 | rule＋relation（relation-unique） | `sales.order.lines.line_number_unique` |
| 単価が負でない（宣言した演算） | operator＋takes＋rule | `sales.order_line.unit_price_non_negative` |
| 会員IDが重複しない | 同じrule＋relationを別Domainで | `club.group.members.member_id_unique` |
| 名前が空でない（text型） | 同じoperator形をtextで | `club.member.name_non_empty` |
| 別名で同じ対象を指す | map | `TestAliasMappingLowersToTheSameCanonicalAttribute` |
| 同じDataを規則の対象にも使う | Role（rule-subject） | `TestLowerRecordsRolesFromOneCarrier` |
| 表層の違いを吸収する | 同じCarrier＋macro | `TestThreeSurfacesLowerToSameCandidate` |
| 判定を対話的に再現する | Shell＋同じ評価 | `fixtures/shell.script` |
| Markdown定義regionから読む | 既存Scanner＋同じReader | `markdown_test.go`（製品fixture 2件） |
| マクロが複数種の宣言を生成する | macro template（data＋operator＋rule） | `TestMacroGeneratesMultipleDeclarationKinds` |
| 関係全体を一度に問う | `of each row`＋Tri＋Coverage合成 | `expected.scopes.json`、`TestRowScopedEmptyRelationUsesTheFoldIdentity` |
| 合計・件数と明示NULL Policy | `sum_at_most`／`count_at_most`＋`absent as zero` | `expected.aggregates.json` |
| グループごとの集約 | `for each <attribute>`／`group-by` | `expected.groups.json` |
| 平均・最小・最大・distinct | `mean_at_most`／`min_at_least`／`max_at_most`／`distinct_at_most` | `expected.aggregates2.json` |
| 製品grammarへの射影 | `ProjectNativeTEI`（Type/Data/Relation）＋`ProjectMarkdown`（Operator/Rule）＋`ProjectExamples`（例示表）。製品Loaderでnamespace/例が一致 | `project_test.go`, `project_full_test.go`, `project_examples_test.go` |
| 契約と実装の分離 | `implement <operator> use <implementation>`。未選択は拒否、製品manifest選択を表現、実装名を製品builtinと照合 | `select_test.go`, `alignment_test.go`, `manifest_test.go` |
| Scope（`per`） | 行を読む関係の明示。target検査、未宣言は評価時拒否、射影で製品ReaderがScopeとして読む | `scope_test.go` |
| 製品Workspaceの直接読取 | `workspace.Load`のNamespace/選択/例示表からread-onlyビュー。`:check-examples`で製品例を再計算 | `workspace.go`, `workspace_test.go` |
| Data item table | 製品`ParseDataTable`→`data`形式へ。運べない列は拒否、製品LoaderとData/Validations一致 | `data_table.go`, `data_table_test.go` |
| 製品CLI `tei dsl` | read-only観測路。lowering／Workspace／Shell／射影を同一コードで実行 | `cmd/tei/cli_dsl.go`, `cli_dsl_test.go` |
| 宣言順・複数Source | 規則より先にType/Data/Relation/Operatorをlowering。別Sourceのoperator/relationも解決 | `order_test.go` |
| Role形状検査 | `ValidateRoles`でroleごとの最小形（example含む）、`:check-roles`で診断 | `roles.go`, `roles_test.go` |
| 参照検査 | `ValidateReferences`で同namespaceのrelation targetを検査、`:check-references` | `references.go`, `references_test.go` |
| 行集合の型検査 | `ValidateRows`でdata/属性/値型を検査、`:check-rows` | `rows_validate.go`, `rows_validate_test.go` |
| CSV行集合 | `LoadRowsCSVFile`で宣言型のセルを読む、`:rows-csv` | `csv_rows.go`, `csv_rows_test.go` |

三つのrule種別（positive・relation-unique・operator）と二つのDomain、三つの表層、
一つのShellが、追加の意味型を要求していない。

### 行スコープ演算（`of each row`）

`of each row` を持つ入力があるoperatorは、行ごとではなく**関係全体を一度に**問う。
答えは三値（Yes／No／Maybe）で、`refutes on some rows`／`confirms on some rows`と
Coverageの合成は製品`validationeval/row_scope.go`の`decideRowScoped`を写している。

- `refutes on some rows`は部分読みでも反例でnot-satisfiedを確定する。反例が読まれた位置に
  依存せず、未読/欠落行が反例を隠さない（製品の`every-at-most`と同じ。
  `TestEveryAtMostKeepsCounterexampleRegardlessOfRowOrder`）。
- `confirms on some rows`は部分読みでもwitnessでsatisfiedを確定する（`TestRowScoped...`参照）。
- どちらも無い場合、部分読みではundecided（`rows-partially-read`）。
- 空関係はfoldのidentityに従う（every＝satisfied、some＝not-satisfied）。「未読」と区別する。
- 行スコープ規則は**`per <relation>`で関係を明示**する。scopeが無い場合は`E_RULE_SCOPE`
  （属性の接頭辞から読む関係を推測しない）。
- 定数束縛は**全行に同じ値を書く**（製品row-scopeと同じ）。列の未返却は
  `value-not-read-at-row-N`、nullは`value-absent-at-row-N`として区別する。
- `absent as`はsubject（第1入力）では宣言に、後続入力では規則の割当てに書く
  （`TestRowScopedAbsentMappingBelongsToTheInput`）。

実装済みの参照実装名（製品名）: `tei.number.every-at-most`・`tei.number.every-within`・
`tei.number.some-above`・`tei.number.some-below`・`tei.number.some-outside`・
`tei.text.every-non-empty`・`tei.any.every-same-as`・`tei.any.every-different-from`・
`tei.any.some-same-as`・`tei.any.some-different-from`（＋Reference固有の集約名）。
`fixtures/scopes.demo.dsl` と `expected.scopes.json` の3行集合（complete／complete-ok／partial）が
独立Expectedである。

存在量化子（#7154の製品実装と同じ意味）: `some-above`は∃x. x > limit、`some-below`は
∃x. x < floor（境界ちょうどはwitnessでない）、`some-outside`は∃x. x < low ∨ x > high。
witnessは読まれた位置に依存せず未読/欠落行に隠されない。空関係は「some row」を反例とする
（not-satisfied）。`some-outside`のlow > highは行比較前に`E_OPERATION`で拒否する
（`TestSomeAboveWitnessDecidesAndEmptyRefutes`・`TestSomeAboveUnreadDoesNotHideWitness`・
`TestSomeAbovePartialReadWithWitnessConfirms`・`TestSomeBelowIsStrict`・
`TestSomeOutsideWitnessAndWrongRange`）。同じ意味は`fixtures/existentials.demo.dsl`＋`rows.existentials.json`／`rows.existentials.partial.json`＋`expected.existentials*.json`としても独立Expectedで固定する（`TestExistentialsFromFixtures`・`TestExistentialsPartialFromFixtures`。completeとpartialでwitness確定・部分読みundecidedを対比）。

**製品registry語彙の分類**: 製品`BuiltinImplementations`の全47名は、本Referenceが
**製品`BuiltinImplementations`の全47名を運ぶ**（`referenceOperators`／`rowReferenceOperators`／`presenceReferenceOperators`。number・text・truth・presence・any・day族の単一／行スコープ／存在dualを含む）。運ばない名は0である
（day/presence/truth族と残りの片面形）に分類される。新規builtinが未分類だと
`TestProductBuiltinVocabularyIsClassified`がFAILし、運ぶか範囲外として分類するかを
強制する（最小Referenceの境界を黙って漂移させない）。

### presence（値の有無）と型付き述語
`takes value: presence`のoperatorは**値そのものではなく有無**を問う。`tei.presence.is-absent`／
`is-present`は専用のpresence経路で判定する: 値あり＝present、空セル（`null`）＝absent という**読み**、
未読（列が返らない）はundecided（`value-not-read-at-row-N`）。値パスの「欠落はundecided」とは
異なる（`TestPresenceIsAbsentDecidesThreeStates`）。行スコープの`tei.presence.every-present`／
`every-absent`は全行の有無を畳む: 値行／空セル行が答え、未読行はundecided、空関係は成立
（`TestPresenceEveryDecidesRows`）。text族は`tei.text.same-as`（2 textの等値）・`every-same-as`・
`some-different-from`・`some-empty`を製品意味で運び、行単位比較（列の並べ替えで別の組を比較しない）を
`TestTextSameAsDecidesTwoTexts`・`TestTextEverySameAsAndSomeDifferent`・`TestTextSomeEmptyAndUnread`が固定する。
any族は`tei.any.same-as`／`different-from`を運び、**読まれた型ごと**の等値（number 5とtext "5"は別値）を
`TestAnySameAsComparesTypedValues`・`TestAnyDifferentFromIsTheDual`が固定する。行形の
`every-different-from`／`some-different-from`（∀x.x≠other／∃x.x≠other、未読undecided、空関係はevery成立・some反例）は
`TestAnyEveryDifferentFrom`・`TestAnySomeDifferentFrom`が固定する。

**全48出荷builtinは、それぞれの名前を本文に持つ試験で固定されている**
（2026-12-14に47/47で確認し、2026-12-22に`tei.text.blank`を追加。名前つき試験が無かった`any.every-different-from`／
`any.some-different-from`を補った）。
空白だけのtextは`tei.text.blank`が判定する。空文字とU+0020だけを空白とし、タブ・改行・全角空白は値とみなす
（`TestTextBlankReadsOnlySpacesAsBlank`）。
text長は`tei.text.at-most-length`を運び、**1文字＝1 Unicodeコードポイント**（絵文字は1、`"25"`は2、
空textは0）で数え、整数でないlimitは`E_OPERATION`で拒否する
（`TestTextAtMostLengthCountsCodePoints`・`TestTextAtMostLengthRefusesFractionalLimit`）。
number単面形は`tei.number.at-most`（value <= limit）・`at-least`（value >= floor）・
`non-zero`（value != 0）を運び、境界を含む比較と符号非依存を
`TestNumberAtMostAndAtLeastIncludeTheBound`・`TestNumberNonZero`が固定する。number行スコープ形は
`every-non-negative`／`every-non-zero`／`every-at-least`／`some-negative`／`some-zero`を運び、
境界・空関係（every成立／some反例）・witness確定を
`TestNumberEveryNonNegativeAndNonZero`・`TestNumberEveryAtLeastIncludesTheFloor`・
`TestNumberSomeNegativeAndZero`が固定する。presence／truthの存在dualは
`some-present`・`some-absent`・`truth.some-is-true`・`truth.some-is-false`を運び、witness確定・witnessなし・
未読undecided・空関係の反例を`TestPresenceSomePresentAndAbsent`・`TestTruthSomeIsTrueAndFalse`が固定する。day族は
`before`（厳密）・`not-before`／`not-after`（等号を含む）・行スコープ`every-not-before`／
`every-not-after`／`some-before`／`some-after`を運び、**日付を日付として**（`parseCalendarDay`で検査し
文字列比較に落とさない）比較する。未読はundecided、不正な日付は`E_TYPE`。
`absent as open`は**方向依存**に実装する（下限は最早日、上限は最末日）。行スコープでは
被演算入力の写像は**規則のbindingに`or open`**を書き、宣言の写像は主語にだけ効く
（`TestOpenDayBoundsConstrainNothing`）。truthの`absent as false`は単一・行スコープとも実装
（`TestAbsentFalseTruth`）。
同じ意味は`fixtures/days.demo.dsl`＋`rows.days.json`＋`expected.days.json`としても独立Expectedで固定する
（`TestDaysFromFixtures`。単一レコードの反例行と、行スコープの成立／反例／witnessを1つの行集合に載せる）。truthの肯定形`is-true`／
`every-is-true`も同じ三状態で逆の問いに答える（`TestTruthIsTrueAndEveryIsTrue`）。presence／truth族は
`fixtures/values.demo.dsl`＋`rows.values.json`＋`expected.values.json`でも独立Expectedで固定し、
行集合に値・absent（null）・unreadの3状態を載せる（`TestValuesFromFixtures`）。

### 集約（sum／count）と明示NULL Policy

- `tei.number.sum_at_most` は行のamountを合計し、関係のlimitと比較する。`absent as zero`を
  宣言した入力だけが欠落を0として数える。写像のない欠落は**undecided**（0を勝手に補わない）。
- `tei.number.count_at_most` は読んだ行数を数える。部分読みの件数は下限であり、limit超過は
  反例として確定、以下はCoverageまたは宣言Policyで確定する。
- limitは同じ関係の全行が同じ値を述べることを要求する。異なるlimitは
  `E_OPERATION`（異なる問いを一つに混ぜない）。
- これらは**Reference内の参照実装**であり、製品で検証済みのoperatorではない
  （#988のOwner判断前）。製品のshipped operator名・実装選択へ接続した主張はしない。
- `fixtures/aggregates.demo.dsl` と `expected.aggregates.json` の3行集合が独立Expectedである。

### 平均・最小・最大・distinct

同じ行スコープ合成を使う集約:

- `tei.number.mean_at_most`（合計／読んだ行数）
- `tei.number.min_at_least`／`tei.number.max_at_most`（数値のfoldと限界の比較）
- `tei.any.distinct_at_most`（値の種類数を数え、種類は読まれた型ごとに区別）

いずれも明示NULL Policyは同じ: `absent as zero`を宣言した入力だけが欠落を0として数え、
写像のない欠落は**undecided**。空関係はfold identityでsatisfied（件数0を含む）。
limitは全行で同一でなければならない。これらも**Reference内の参照実装**であり、
製品で検証済みのoperatorではない（#988 Owner判断前）。

`fixtures/aggregates2.demo.dsl` と `expected.aggregates2.json` の3行集合
（complete-ok／complete-over／null）が独立Expectedである。

### グループ化（`for each <attribute>`）

同じ行スコープ演算を**グループごと**に問える。製品Rule-authoringの
`... for each <attribute>` と、構造化表記 `group-by <attribute>` は同じ宣言へloweringされ、
`TestStructuredGroupByLowersTheSame` がcanonical候補の一致を固定する。

- 行は属性値でグループ分けされ、operatorは各グループに対して一度ずつ評価される。
- グループの答えは`TriAnd`で結合する。部分読みの確定・未確定はグループ化しない場合と同じ
  合成規則（`refutes`／`confirms`／Coverage）に従う。
- グループキーが未読・nullの行はどのグループにも属さず、答えは高々Maybe
  （`group-key-not-read-at-row-N`／`group-key-absent-at-row-N`）。既知グループの反例が
  あれば`refutes on some rows`で確定できる。
- `fixtures/groups.demo.dsl` と `expected.groups.json`（4行集合）が独立Expectedである。

### 型付き操作の範囲（このReferenceが実行まで示すもの）

| 操作 | 形 | 証拠（手書きExpected） |
| --- | --- | --- |
| 数値が正 | `is positive` | `expected.json`（not-satisfied） |
| 一意 | `is unique per <relation>` | `expected.json`、`expected.members.json` |
| 定数付き複数入力operator | `is sales.within low: 0 high: 100` | `expected.within.json`（not-satisfied） |
| text型operator | `takes value: text`（`club.non_empty`） | `expected.members.json`（空文字は値） |
| 日付の比較とif present | `is not after <attr> if present` | `expected.period.json`（欠落はundecided） |
| `of each row` と `absent as zero` | `takes value: number of each row absent as zero` | `expected.stock.json`（両方の行集合） |

範囲読み取りのPolicyも明示する。rowsは `{"coverage":"partial","rows":[...]}` を書ける。
部分読み取りでは、`refutes on some rows` を宣言したoperatorの反例だけがnot-satisfiedを確定し、
宣言のない規則（positive等）の反例は `counterexample-in-partial-read` のundecidedに留まる
（製品の完全性条件を勝手に緩めない）。`confirms on some rows` は逆に、部分読み取りの
witnessでsatisfiedを確定できる。

**coverage語彙の境界**: 本Referenceの行集合coverageは`complete`／`partial`のみ。
製品の第3の名`unestablished`（#8748。realization/mappingの欠落・重複で読取範囲そのものが
確立しない資格）は行集合のcoverageではなく、本Referenceは名指さない。`unestablished`を
行集合coverageとして渡すと`E_ROWS_COVERAGE`で拒否する
（`TestReferenceCoverageVocabularyBoundary`が製品定数と照合して固定）。

## 統合デモ（1 Sourceで全表層）

`fixtures/integration.demo.dsl`は**1つのSource**で、値を持つ型（`type values`）・マクロ生成Data・
Relation・**6族のoperator**（number単面形／text長／truth predicate／day比較／presence行スコープ／
number行スコープ）・それを読む6 ruleを宣言する。同じtyped rowsで、
各要求族が成立し、各反例でnot-satisfiedになり、未読でundecidedになる
（`TestIntegrationSourceCoversEverySurface`）。
さらに同じSourceはShellの`:show`群・`:digest`で答え、native＋authoringへ射影して
製品Workspaceとして再読し、同じruleを同じ行で判定する（1つの意味・複数の表層）。

## 属性型の語彙（製品stdlibとの一致）

属性の`<type>`は製品が知る型でなければならない。製品`stdlib.SemanticNamespace`の型は
`std.binary/boolean/code/date/datetime/decimal/identifier/integer/json/money/text/time`の12種のみで、
**`std.truth`・`std.any`は存在しない**（truth演算子の入力種は`truth`だが、属性型は`std.boolean`；
any入力の属性型は`std.json`）。
`TestFixtureAttributeTypesAreProductTypes`が`fixtures/*.dsl`の属性型を検査し、製品stdlib型か
同一sourceで宣言した型だけを許す。この一致が無いと射影Workspaceは製品`tei validate`で
`UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE`により拒否される（CLI印字射影のvalidateテストが検出した実バグ）。

## 製品射影可能性の境界（観測。判断はしない）

`ProjectabilityBoundaries(w)`は、参照が受理するが**製品rule-authoringが拒否する**宣言・演算を
列挙する（意味は変えない読み取り専用の観測）。

| 診断 | 条件 | 関連する判断 |
| --- | --- | --- |
| `E_PRODUCT_RULE_ROW_FLAG` | operatorが`refutes/confirms on some rows`を述べるが全行読み入力を持たない | D5 |
| `E_PRODUCT_NAMESPACE` | operator/type宣言のidがsource namespaceに属さない | D6 |

`TestProjectabilityBoundariesAreReported`が`sales.partial`（refutes）と`aggregates`（namespace）で
各診断を、`TestCleanSourceHasNoProjectabilityBoundary`が`concepts`で**0件**を固定する。
Shellの`:check-projectability`とCLIの`tei dsl -check-projectability`は同じ観測を返す（境界があれば`product boundary <code>: ...`を
出力して`ShellFalse`、無ければ`ok projectability`。`TestShellReportsProjectabilityBoundary`）。
名前は`E_PRODUCT_*`として「製品側の境界観測」であり、参照の意味の失敗ではないと区別する。

## 診断コードの分類（`docs/adding-an-operator.md`の規則）

新しい診断コードには、それを発生させる試験が要る。`TestDiagnosticCatalogueIsClassified`は
非テストsource内の全`E_*`コードを列挙し、`diagnosticCases`（`diagnostics_catalogue_test.go`）か
`producedDiagnosticCases`（`diagnostics_produced_test.go`）の**case実発生**、または
`diagnosticNotYetExercised`（未作成理由つき）に分類されていないコードがあればFAILする。
**文字列の言及だけでは分類にならない**（2026-12-14に強化）。
`TestDiagnosticCasesProduceTheirCode`と`TestProducedDiagnosticCasesProduceTheirCode`は、
各caseが実際にそのコードを発生させることをサブテストで確認する。
現在の実測: **93コード全てが実発生caseで固定**（67+26件）、未作成0件。新しいコードを足すと
ガードが未分類として拒否する。

## 既存`reference/dsl-language-plugin`（#988）との関係

- `reference/dsl-language-plugin`は**製品Parser**（`syntax.NewParser.ParseSemanticFile`）を
  Provider callbackとして呼ぶ最小片（main上）。本Surfaceは製品Parserを再実装せず、
  独立の**構文候補**として自前loweringを持ち、宣言レベルでは
  `TestDeclarationsAgreeWithTheProductParser`（one-concept）と
  `TestIntegrationDeclarationsAgreeWithTheProductParser`（マクロ生成Dataを含む統合fixture）が、
  **製品Parserの読取結果と一致**することを固定する（二つ目の意味正本ではない）。
- 規則レベルは`TestLoweredRulesMatchTheProductWorkspaceLoader`等が製品Loaderとの同値を固定する。
- 他セッションの`tools/reference-dsl-shell`はmainに存在せず（未mergeのローカルbranchのみ）、
  本worktreeからは相互利用できない（**UNVERIFIED**）。

## Musubi式DSLとの写像（#4361 / MUS-03の比較材料）

- 比較対象: `musubi-dsl/docs/OPERATOR_REUSE_MAPPING.md`（Musubi側はAUTHOR-REPORTED）。
  ここで確かめるのは「対応する参照実装が本Referenceに実在し、名前が製品語彙と矛盾しない」ことだけ。
  採用・受理の主張はしない。
- 写像（`TestMusubiOperationMapIsCarried`）: sum→`tei.number.sum-at-most`、mean→`mean-at-most`、
  min→`min-at-least`、max→`max-at-most`、count→`count-at-most`、count distinct→
  `tei.any.distinct-at-most`。列参照・リテラル・算術は演算子ではなく属性参照／定数束縛／
  複数入力operatorで表す（既存テスト群が評価を固定）。
- **G-1（最大の意味差）を実証**: Musubiの集約はNULLを暗黙に除外するが、TEIは明示Policy。
  同じ行（3, 欠落, 5）で、`absent as zero`を書けば合計8で成立、書かなければ
  `value-absent-at-row-2`のundecidedのまま（`TestMusubiNullExclusionRequiresExplicitPolicy`）。
  写像時は「null除外を明示的に書く」形へ変換する必要があることを、実装で示す。
- 集約名は**Reference固有**（製品builtinではない）ことを`TestMusubiAggregatesAreReferenceOnlyNames`が固定する。
  Musubi写像表は集約（sum/mean/min/max/count/distinct）に「検証済みの既存TEI Operator対応なし」と記すが、
  本Referenceはその意味を**参照固有名**で示すだけで、製品対応を主張しない。
- **worked example**: `fixtures/musubi.example.dsl`＋`rows.musubi.json`＋`expected.musubi.json`が、
  1つのRelationでsum/mean/count-distinct/non-emptyを同時に判定し、null行を1つ含む。
  `sum_at_most`は`absent as zero`で**Musubiのnull除外を明示的に再現**（3+5+0=8≤8成立）、
  `mean_at_most`は同じnullで**undecided（value-absent-at-row-3 / partial）**のまま。
  = G-1をworked exampleとして固定する（`TestMusubiExampleFromFixtures`）。

## 表層（同じCarrierの三つの綴り）

```
data OrderLine                    ; インデントのみ
  attribute quantity std.decimal
  attribute unitPrice std.money
```

```
(data OrderLine (attribute quantity std.decimal) (attribute unitPrice std.money))   ; 括弧
```

```
macro defline                     ; 構造マクロ
  params target
  template
    data $target
      attribute quantity std.decimal
      attribute unitPrice std.money
defline OrderLine
```

`fixtures/surfaces/{indented,parenthesized,macro}.dsl` は
`TestThreeSurfacesLowerToSameCandidate` で**byte一致のcanonical候補**になる。

括弧グループ（角括弧）は物理行を跨いでもよい（丸括弧の綴りは1行で書く）。開き括弧が行末にある場合、閉じ行までの内容を
子ブロックとして展開する（`TestMultiLineBracketGroupLowersLikeIndentation`）。
グループは入れ子にでき、内側のグループは1段深い子ブロックになる
（`TestMultiLineBracketNestedGroupExpands`）。閉じ括弧の後にトークンがある行は
`E_MULTILINE_CLOSE`、閉じないまま終わるSourceは`E_UNCLOSED`で拒否する。
文字列・コメント内の括弧は数えない。

マクロは再帰展開し、テンプレート内の別マクロ呼び出しも展開する。生成された全Formは
最初の呼び出し位置のspanを継承する（`TestMacroExpansionInheritsCallSitePosition`・
`TestMacroInsideMacroExpands`）。直接・相互の循環は32巡後に`E_MACRO_RECURSION`で拒否する
（`TestRecursiveMacroIsRefused`）。循環が無くても各段が複数呼び出しを生成する鎖は
指数的に増えるため、生成Formが4096を超えた時点で`E_MACRO_EXPLOSION`で拒否する
（`TestMacroExpansionFormLimitIsRefused`）。2回のマクロ呼び出しが同じ宣言を生成した場合は
`E_DUPLICATE_ID`で拒否する（`TestMacroGeneratedDuplicateIsRefused`）。

## 既存製品Parserとの照合（限定）

`fixtures/sales.order.dsl` は `reference/workspace/semantic/sales/order.tei` と同じ宣言を
新表層で書いたもの、`fixtures/sales.validation.dsl` は `validation.tei` の三規則を
新表層で書いたものである。

- `TestLowerMatchesProductParserForOrderFixture` は、製品の `syntax.NewParser(...).ParseSemanticFile()`
  が返す `types` / `data` と、本Referenceのlowering結果が**同じJSON**になることを確認する。
- `TestLowerMatchesProductParserForValidationFixture` は、複数Source（order＋validation）を
  一つのnamespaceへmergeしたときの `validations` が製品Parserの結果と同じになることを確認する。

これは**候補生成の同値**であり、受理・Workspace Load・Provider Read・生成Targetの合格ではない。

## 例示表をデータとして照合する（Everything is Data の一例）

`ReadExamples` は `syntax.ScanTEIMarkdownDocument` と `syntax.ParseRuleExampleTable`（製品の
既存実装）で `<!-- tei: example of <data> -->` の表を読み、`CheckExamples` が同じ型付き
評価器で期待を再計算する。表は**データ**であり、権限でも受理でもない。

- 列名は宣言済みDataのattributeへ対応付ける。型は宣言から決め、セルの見た目では推測しない
  （`std.text`の列は`001`でもtextのまま）。
- 空セルは「値が無い」であり、0でも空文字でもない。
- 行ごとの期待はその1レコードに対して、`expecting <rule> <answer>`は表全体に対して問う。
- 不一致は`mismatch`としてrule・行・expected・got・reasonを出し、Sourceを読んだ場合は
  authored期待セルの`file:line:column`も付ける。読み込み済み製品Workspaceは、Loaderが持つ
  example mark位置・期待セル位置を使う。表のmarkは`product-loader` locatorとして、Dataのcanonical citationとは別に扱う。インメモリ期待値に出所が無ければ創作しない。

`fixtures/examples/order-examples.tei.md`（3 checks一致）、
`order-examples-wrong.tei.md`（1件不一致）、`order-examples-allrows.tei.md`（全行期待）で
`TestExamplesMatchTheTypedEvaluator` 等が固定する。Shellの`:check <examples.md>`は
明示ファイルを、`:check-examples`は読み込み済みの例示表（file source／Workspace）を再計算する。
`:check <examples.md>`は、例表が1つも無いファイルを「this source carries no example tables」で拒否し、
期待値を1つも述べない例表（製品パーサが`the example states no expected answer`で拒否する）も
成功として扱わない。どちらも`ok 0 checks`を出さない
（`TestShellCheckRefusesAFileWithNoExampleTables`・`TestShellCheckRefusesAnItemOnlyExampleTable`）。
`:show examples`は読み込み順（製品Workspaceでは文書の宣言順）に表を並べ、表ごとの
`data`・行数・期待数・**Source file:line:column**・**rules=<その表が答えるrule ID>**を表示する
（`TestShellShowsExamplesInSourceOrder`・`TestShellExampleCountsMatchIndependentExpected`・
`TestShellExamplesListCoveredRules`・`TestShellExamplesRulesFromTypedExpectations`）。表が1つ以上あるときは末尾に
`example-total tables=... rows=... expectations=...`を出す（`TestShellExamplesTotal`）。製品Loaderが解決済みのtyped rowsは`typed=N`で示す（`TestShellExamplesShowTypedRows`・`TestShellExamplesTypedRowsCount`）。表が無い
Workspaceは何も出さず、totalも出さない（`TestShellExamplesWithoutTablesPrintsNoTotal`）。

セルは宣言された型で読む: 数値、`true`/`false`、日付（YYYY-MM-DD）、引用されたtext
（`""`は「空のtextを持つ」、空セルは「値を持たない」）。どの型の列でも、引用しない`not-fetched`は
「読んでいない」であり、`ProjectExamples`も同じ語で書き戻す（`TestExampleNotFetchedCellIsUnread`）。製品Workspaceの例示表も引用textを
unquoteし、`""`と空セルを区別する（`TestProjectExamplesKeepEmptyTextAndAbsentApart`・
`TestProjectExamplesFromProductWorkspace`）。
`ProjectExamples`は同じ型で書き戻し、`TestProjectExamplesFormatsTypedCells`が製品Loaderの
再読・2 checks一致まで確認する。
0=全一致、1=不一致、3=拒否を返す。

## Markdown定義regionの読み取り（既存Scannerの再利用）

`ReadMarkdown` は `syntax.ScanTEIMarkdownDocument` と `syntax.MaskMarkdownRegion`（製品の既存実装）で
`*.tei.md` の定義regionだけを取り出し、同じReaderへ渡す。Markdown走査器・Source選択は
新設しない。Fence外の文章・表はマスクされ、宣言として読まれない。

`markdown_test.go` は、製品 `syntax.ParseRuleAuthoringMarkdown` と同じfixture

- `testdata/model-test-cases/workspace/semantic/cases/rules.tei.md`（6 rule／6 operator、
  date/text/presence/truthの入力と参照束縛 `cutoff: cases.order_line.ordered_on`）
- `testdata/model-test-cases/contradiction/semantic/probe/rules.tei.md`（2 rule／2 operator）

を本Surfaceでも読み、operatorのID・入力名/型、ruleのID・subject・operator・入力割当てが
一致することを確認する。CLIは `-file` に `.md` を渡すと同じ経路を使う。

境界: Workspace ManifestのSource選択、regionの採用判断、例示表（`tei: example`）の
読み取りは行わない。製品Scannerが受け付けない旧形式（`<!-- tei: example -->` を含むfixture）は
`E_MARKDOWN_SCAN` で拒否する（2026-12-13観測）。

**製品parser・Studioとの境界**: 本Surfaceの文法（`macro`／`map`／`implement`等の頭）は
製品parserの`topLevelDeclarations`表に無く、#4169が生成する`docs/syntax-reference.md`の
対象でもない（`TestDSLHeadsAreNotProductTopLevelDeclarations`が表と生成文書の両方で固定）。
製品`workspace.Load`は`.dsl`を読まないため、`.dsl`だけのWorkspaceはnamespaceを宣言しない
（`TestProductLoaderDoesNotReadDSLFiles`）。Studio一巡（#4583）の入力でもない。
これらを製品側へ接続するにはD2のOwner判断（#6105/#1251）が前提である。

## Roleの形状検査

RoleBindingは「宣言が同じCarrierをどの用途で使ったか」の投影である。用途ごとに最低限の形があり、
`ValidateRoles(w)` が完成したWorkspaceのbindingを検査する（loweringが読込み中に強制するのと同じ最小）。

- data: attributeを持つ。operator: takesを持つ。rule: predicate行またはattribute＋isを持つ。
- implementation: `use:<impl>`が1つ。mapping: `alias:<name>`が1つ。rule-subject: `by:<rule>`が1つ。
- example: `rule:<rule>`の期待を1つ以上持つ。例示表はDataを記録として使う**用途**であり、
  行は定義でも検証済みの結果でもない。`LowerMarkdown`とCLIのMarkdown読取は`ReadExamples`の
  表をAttachし、`LoadWorkspace`は製品の例示表から`example` roleを、validationから
  `rule`／`rule-subject` roleを付ける。`ProjectExamples`で書き戻して製品Loaderで
  読み直しても、example roleのsubjectと期待は変わらない
  （`TestProjectedExamplesKeepTheExampleRole`）。
- subjectがcanonical IDでない場合は`E_ROLE_SUBJECT`、形が欠ける場合は`E_ROLE_SHAPE`。
- Shellの`:check-roles`が `ok N role binding(s)`（exit 0）または違反一覧（exit 1）を出す。
  形状検査は**権限・受理の検査ではない**。

## 追加Sourceの読み込み（`:load`）

`:load <file>...` は、file-lowered Workspaceの**展開済みForm列**に新しいSourceのFormを追加し、
全Sourceをまとめてloweringし直す（複数fileは順に追加）。`Workspace.Forms` を持たない
`LoadWorkspace` のビューでは拒否する（製品Workspaceは変更しない）。同じ宣言を二度読むと
`E_DUPLICATE_ID`で拒否され、既にAttachした例示表は再lowering後も保持される
（`TestShellLoad*`）。

## CSV行集合（`:rows-csv`）

`LoadRowsCSVFile(w, data, path, coverage)` はCSVの1行を1record、ヘッダを**canonical属性ID**として読む。
`coverage`は`""`／`complete`／`partial`のみ受理し、省略時は**complete**として記録する
（JSONの配列形式・coverage省略オブジェクトもcomplete）。`partial`の行集合は部分読みとして
`:check-rows`・判定のCoverage合成へ渡る。セルは宣言型で読み、数値・`true`/`false`・日付・textを区別する。数値列の`three`は
`E_ROW_TYPE`、未知のヘッダは`E_ROW_ATTRIBUTE`、ヘッダの重複・セル数不一致は`E_ROW_CSV`。
空セルは「値を持たない」。CSVでは空textと空セルが同じ表記になるため、`""`の区別は
例示表（`tei: example`）の担当である。

- ヘッダは**canonical属性IDそのもの**で、前後の空白・大文字を正規化しない
  （` sales.order_line.quantity`や`Sales.Order_Line.Quantity`は`E_ROW_CSV`）。
- truth列の`1`は`E_ROW_TYPE`、number列の`true`も`E_ROW_TYPE`。
- 空セルは欠落、`\N`は**未読**（readerが列を返さなかった）。未読は`unread`として
  `:rows-absent`に現れ、判定では`value-not-read-at-row-N`のundecidedになる（一件形の
  operator/positive/not-afterも同じ。`TestLoadRowsCSVFileReadsUnreadCell`・
  `TestOneConceptUnreadCSVIsUndecided`）。既知の反例は未読行に隠されず、行順にも依存しない
（`TestOneRecordUnreadDoesNotHideCounterexample`）。欠落は未読と違い、最初の欠落行でundecidedに止まる
（`fixtures/expected.period.json`の`value-absent-at-row-2`・`TestAbsentStopsAtTheFirstAbsentRow`）。
`if present`は欠落をその行の成立として読み、後の反例でnot-satisfiedになる
（`TestIfPresentTreatsAbsentAsSatisfied`）。
- Shellの`:rows-csv <data> <file> [coverage]`が行集合を読み、`:check-rows`で宣言と照合できる。
  `:rows`はCSVの`partial`を`coverage=partial form=csv`として表示する
  （`TestShellRowsCSVShowsPartialCoverage`）。
- `TestLoadRowsCSVFileReadsDeclaredTypes`／`...RefusesAnUnknownHeader`／`...RefusesANonNumber`／
  `TestShellRowsCSV`。

## 行集合の型検査（`:check-rows`）

`ValidateRows(w, rows)` は呼び出し側が渡した行集合を宣言に照らして検査する。

- 行集合のdata IDが未宣言 → `E_ROW_DATA`。coverageがcomplete/partial以外 → `E_ROWS_COVERAGE`。
- 行の属性IDがそのDataに無い → `E_ROW_ATTRIBUTE`。
- 値の型が属性の宣言と違う → `E_ROW_TYPE`（dateはtextとして届いてもよい、
  `std.any`は書き方が型を決めるため任意。ただし**未知のValueKind**は拒否）。
- truth列にnumberを書いた場合も`E_ROW_TYPE`。
- 欠落セルは許す（規則が読み方を決める）。検査は行の受理・判定・記録ではない。
- Shellの`:check-rows [data]`は省略時に読み込み済み**全Set**を検査し、Data指定時はそのDataだけを
  検査する（`TestShellCheckRowsChecksEveryLoadedSet`）。

## 参照検査（`:check-references`）

`ValidateReferences(w)` はRelationのtargetと属性の型参照を検査する。同じnamespaceのtargetが
宣言済みDataでなければ`E_RELATION_TARGET`、同じnamespaceの型参照が宣言済みTypeでなければ
`E_TYPE_UNKNOWN`。`std.*`は標準型名前空間でありWorkspaceごとの宣言を要求しない。
**別namespaceへの参照は検査しない**（宣言が呼び出し側の渡していないSourceにあり得る）。
規則のsubject検査は製品Loaderに委ねる — rules-onlyのSourceは正当な部分ビューであり、
Dataの欠落を本Surfaceが捏造しない。

- loweringは部分Sourceを許すため、この検査を自動では走らせない。完成したWorkspaceに対して
  Shellの`:check-references`で実行する（正常は `ok references`、違反は一覧＋exit 1）。
- `TestValidateReferencesAcceptsFullFixtures`／`...FindsUnknownRelationTarget`／
  `...LeavesRulesToTheProductLoader`／`TestShellCheckReferences`。

## 宣言順と複数Source

loweringは**規則より先に**Type・Data（Attribute・Relation）・Operatorを読み、その後に規則を読む。
規則が同じSourceの後方、または一緒に読む別Sourceで宣言されたoperator・relationを名指しても、
宣言順に依存せず同じ候補になる（`TestRuleBeforeItsDeclarationsLowersTheSame`・
`TestCrossSourceRuleAndDefinitionsLowerTheSame`）。複数Sourceは`-file`の繰り返しで
同じnamespaceへmergeされ、namespaceが食い違う場合は`E_NAMESPACE`。

限界: 読むSourceの集合は呼び出し側が決める。Workspace manifestのSource選択や、
読んでいないSourceの宣言解決は行わない。

## 製品CLI `tei dsl`（read-only観測路）

`cmd/tei/cli_dsl.go` が本Surfaceを **`tei dsl`** として公開する。製品の入力・受理・
Provider選択を追加する経路ではなく、Sourceのlowering／Workspaceの読取／Shellの実行を
そのまま観測するread-onlyコマンドである。

```
tei dsl -file <source> [-rows <json>] -decide <rule> [-json]   # 0/1/2/3 はShellと同じ（standaloneも-json対応）
tei dsl -file <source> -project | -project-native             # grammarへの射影
tei dsl -workspace <dir> [-namespace <id>] -script <file>     # :check-examples 等
```

- `TestDslCommand*` が `-decide`のnot-satisfied=1、射影=0、製品Workspace例の
  `ok 4 checks`=0、不正引数=2を固定する。製品Binaryの実測でも同結果（`Build済みtei.exe`）。
- `tei commands`のread-only discovery catalogueには**含めない**。catalogueは
  `tei.cli.discovery/v0` のJSON契約（enveloped/plain）で発見可能性を約束する台帳であり、
  `tei dsl`はテキストの観測路である。`tei dsl -h` はコマンド自身のusageを出す。
- 受理・Grant・Provider・Artifact・Stage1→Stage2へは接続しない。Referenceの候補を
  観測する入口であり、Owner判断（#1251/#6105）を先取りしない。
- catalogue掲載可否・`.dsl`の製品Source化・`per`運搬・Data表拡張の選択肢と受入条件は
  [判断材料](../../plan/design/DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md)に整理した。

## Data item table（`tei: data`）の読取

製品の`<!-- tei: data <Name> in <namespace> -->`表を `syntax.ParseDataTable` で読み、
`data`形式へ書き直して同じloweringへ通す（`ReadDataTables`）。新しい表Parserは作らない。

- 表のnamespace宣言とData/Attributeを同じcandidateへ。`attribute`・`type`・`required`・
  `display`・`description`の5列すべてを反映し、行の`attribute`名からIDを導出する
  （製品Loaderと同じ導出）。
- `value`／`max-length`／`immutable`／`role`はData表の列に無いため、表からは生じない。
  native `data`宣言でしか書かない（属性の全optionはnative射影 `ProjectNativeTEI` が書く）。
- `TestDataTableSourceLowersToTheSameNamespaceAsTheProductLoader` は同一Sourceを製品
  `workspace.Load`でも読み、Data/ValidationsのJSONが一致することを確認する。
- 同じDataをregionで二重宣言した場合は`E_DUPLICATE_ID`。
- Data表はRelationを持たない（Relationはnative `data`宣言の担当）。

## 製品Workspaceを直接読む（`LoadWorkspace`）

`LoadWorkspace(root, namespace)` は製品の `workspace.Load` をそのまま呼び、読み込まれた
`semantic.Namespace`・manifestの実装選択・例示表（`RuleExamples`）から本Surfaceの
読み取り専用ビューを作る。2つ目のParserもSource読取も追加しない。

- 規則は製品の`semantic.Validation`から再構成し、subject束縛（製品はcandidateに含めない）を
  operator署名の第1入力として復元する。named入力は`Validation.Inputs`の値（参照・数値・
  引用文字列）から復元する。
- 例示表は製品の`RuleExample`（型付きitemと行）をそのまま`TypedRows`にし、`:check-examples`で
  同じ評価器が期待を再計算する。
- Roleは製品意味から名指せる最小形（rule kind・rule-subject・example）だけを作り、
  data/type/attribute roleを推測しない（`TestLoadWorkspaceRolesAreMinimalByDesign`・`TestShellWorkspaceRoleTableShape`・`TestShellWorkspaceRolesView`）。\nfile loweringと製品Loaderの`roles` digestは同等ではなく、`:digest roles`を相互比較に使わない\n（`TestShellRolesDigestProductAndFileAreNotEquivalent`）。
- `example-agreement`（native kindの規則）: **ok 4 checks**。`example-unchecked`（実装未選択の
  operator規則）: `E_NO_IMPLEMENTATION`で拒否（製品の`RULE_EXAMPLE_NOT_CHECKED`と同じ事実）。
- `TestProjectedWorkspaceExamplesAreCheckedByTheShell` は、DSL→射影→製品Workspace→
  `LoadWorkspace`→`:check-examples`（ok 2 checks）の**完全な往復**を固定する。
- CLIは `-workspace <dir> [-namespace <id>]` で製品Workspaceを読み、`:check-examples`を実行できる。

## Scope（`per <relation>`）

規則が読む行の関係を、属性の接頭辞から推測せず明示できる。製品Rule-authoringの
`... per <relation>` と、構造化表記 `per <relation>` は同じ宣言へloweringされる
（`TestStructuredPerLowersTheSameAsTheSuffix`）。

- relationのtargetがsubject Dataになり、属性はそのtargetに属することを検査する。
- 宣言されていないrelationをscopeにした場合、targetは推測せず空のまま。評価時に
  `E_RULE_RELATION`で拒否する（`TestUnknownScopeRelationIsRefused`）。
- relation-uniqueが示すrelationとscopeが食い違う場合は`E_RULE_SCOPE`。
- 射影は`per <relation>`を書き戻し、製品ReaderがScopeとして読むことを
  `TestScopeRelationIsRecordedAndProjected`で確認する。
- 行スコープ演算・`for each`グループ・`per` Scopeは別の概念: それぞれ「全行の読み」、
  「属性値での分割」、「行を読む関係の明示」である。

## 演算の宣言と実装の選択（`implement`）

Operatorの**契約**と**実装の選択**を別の宣言にする。評価器は選択された実装だけを呼ぶ。

```
operator sales.amount_limit
  takes value: number of each row
  takes limit: number
implement sales.amount_limit use tei.number.every_at_most
```

- 選択が無いoperatorは`E_NO_IMPLEMENTATION`（宣言だけを実行許可にしない）。同じ名前の
  実装が存在していても、選択が無ければ問えない（`TestUnselectedOperatorIsRefusedEvenIfAnImplementationSharesItsName`）。
- 別名のoperatorが汎用実装を選べる（`TestSelectionMapsACustomOperatorToAGenericImplementation`）。
- 選択先が参照実装に無い場合も`E_NO_IMPLEMENTATION`、選択が未宣言operatorを指す場合は
  `E_IMPLEMENT_OPERATOR`、二重選択は`E_DUPLICATE_IMPLEMENTATION`。
- 選択はRole `implementation`として`roles`に投影される。**:show implementations** が
  選択と未選択operatorを**operator ID順**で表示する
  （`TestShellShowsImplementationsSortedByOperator`・`TestShellShowsUnselectedOperator`・`TestShellImplementationsFullTable`）。
- 実装名はcanonical IDと違い**ハイフンを含められる**（製品の`tei.number.non-negative`等）。
  `TestReferenceImplementationNamesMatchProductBuiltins` が、本Referenceが使う製品由来の
  実装名（`tei.number.non-negative`／`tei.number.within`／`tei.number.every-at-most`／
  `tei.text.non-empty`等）を `validationeval.BuiltinImplementations()` と照合する。
- 製品の選択Resolverの語彙（`TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE`／
  `..._AMBIGUOUS`）と同じ3事実（未提供・重複・正常）を`TestProductSelectionVocabularyMatchesTheReference`
  で確認する。参照実装の集合はReference内で固定であり、選択は受理・実行権限・Provider選択ではない。
- 本Reference固有の集約実装（`tei.number.sum-at-most`等）は製品builtinに存在しないため、
  選択しても製品側では`UNAVAILABLE`になる（同じ境界の反対側の事実）。
- 製品Workspace manifestの選択（`Result.OperatorImplementations`）は`implement`宣言として
  そのまま表せる。`TestManifestSelectionsAreRepresentableInTheDSL` が、manifestの6組と
  DSLへ書き込んだ選択のmapが一致することを確認する。
- 選択された実装をプログラムが持たない場合は、行が0件でも`E_NO_IMPLEMENTATION`で拒否する
  （実装の欠落はプログラムの性質であり、関係の性質ではない）。未宣言operatorへの選択は
  `E_IMPLEMENT_OPERATOR`。

## 製品grammarへの射影（round-trip）

DSLの候補は、製品Workspaceが読む**3種類の本文**へ書き戻せる。

- `ProjectNativeTEI`: Type・Data・Attribute・Relationを native `.tei` 文法で書く。
- `ProjectMarkdown`: Operator・Ruleを `tei.authoring/v1` のMarkdown本文で書く。
- `ProjectExamples`: 例示表を `<!-- tei: example of <data> -->` のMarkdownへ書く。

`TestFullDslSourceProjectsIntoAProductWorkspace` は、`sales.order.dsl`＋`sales.validation.dsl`
をlowerし、2ファイルを一時Workspaceへ置いて `workspace.Load`。得られる`sales` namespaceの
Types／Data（属性・Relation・key含む）／Validationsが本Surfaceの候補と**同じ**になる
（順序はIDで正規化して比較）。これで `DSL → 候補 → 製品Workspace → 製品Loader` の往復が成立する。

- `TestProjectedSourceIsReadByTheProductLoader`: 製品fixtureのrules.tei.mdから作った
  Markdown射影をnative Dataと一緒に読み、**元の製品Loader結果とnamespace全体がJSON一致**。
- `TestProjectionRoundTripsThroughOurReader`: Markdown射影を本SurfaceのReaderで読み戻しても
  Operator/Validationが変わらない。
- `TestProjectionRefusesGroupedRule`: `for each`のグループ規則は製品grammarに対応が無いため
  `E_PROJECT_GROUPED` で拒否する（別の意味で読ませない）。
- 書き戻せない宣言は拒否する: 名前から導出されるIDが変わるType/Data/Attribute/Relation、
  `on-delete` Relation。属性のdescription/display/value/max-length/immutable/roleは
  native射影が書き、`TestAttributeModifiersRoundTripThroughTheProductLoader`で製品Loaderと一致する。
- CLI（製品`tei dsl`とstandalone）: `-project`（Markdown）・`-project-native`（native `.tei`）・`-project-examples`
  （例示表）が本文を標準出力へ出す。
- `TestProjectedExamplesAreCheckedByTheProductLoader`: 例示表を書き戻し、製品Workspaceへ置いて
  `workspace.Load`→`LoadWorkspace`→`:check-examples`（3 checks一致、mismatch fixtureは不一致）。
  `expecting`の全行期待は、全行を読むoperatorの規則に限る。1 recordの規則に書くと製品Readerが
  拒否するため、`E_PROJECT_EXAMPLE_EXPECTING`で射影を拒否する。
- 全行期待を行スコープ規則へ書き戻すことはできる（製品Readerも受理）。ただし製品Loaderが
  `per`を`semantic.Validation`へ運ばないため、再読後の`CheckExamples`は`E_RULE_SCOPE`
  （D3の既知ギャップ。`TestProjectExamplesAllRowsForARowScopedRule`）。

## 製品Workspace Loaderとの同値（限定）

`testdata/model-test-cases/` の3つのWorkspace fixture（`workspace`・`contradiction`・
`example-unchecked`）で、製品 `workspace.Load(root)` が返す `World.Semantics` のnamespaceと、
本Surfaceが同じrule-authoring Sourceから作る `semantic.Namespace` を比較する
（`TestLoweredRulesMatchTheProductWorkspaceLoader`・`TestSecondDomainMatchesTheProductWorkspaceLoader`・
`TestExampleSourceMatchesTheProductWorkspaceLoader`）。

- `Operators`: ID・入力（名前/型/`of each row`/`absent as`）・`refutes/confirms`が一致。
- `Validations`: 同じIDの候補がJSONで一致（kind・attribute・operator・named input割当て）。
- **subject束縛の所在**: 製品Loaderは`semantic.Validation.Inputs`にsubjectを含めない
  （rule本文で繰り返していないため）。本Surfaceもcandidateでは含めず、評価器用の
  `RuleDecl.Inputs`にだけ完全な束縛を保持する。`TestSubjectBindingLivesInTheEvaluatorNotTheCandidate`
  が固定する。
- native `.tei` の`validation`宣言は本SurfaceのSource外なので比較から除き、余分が
  既知のnative宣言だけであることを確認する（`workspace` の1件が該当し、他2 fixtureは余分なし）。
- `contradiction` は別namespace `probe` のmoney金額と2つの定数範囲、`example-unchecked` は
  例示表を伴うSource。3 fixtureともOperators/Validationsが一致する。

これは**同一Sourceに対する候補生成の同値**であり、意味受理・現在Grant・実Provider Read・
生成Targetの合格ではない。

## 既存製品Rule-authoring Surfaceとの同一Source照合

`fixtures/product.rules.dsl` は、製品 `syntax.ParseRuleAuthoringFile` が読むのと同じ本文である。

```
operator sales.within:
  takes value: number
  takes low: number
  takes high: number
  refutes on some rows

rule sales.order_line.quantity_in_range:
  sales.order_line.quantity is sales.within low: 0 high: 100
```

`TestSameSourceIsReadByTheProductRuleAuthoringSurface` は、同じ文字列を製品Parserと本Surfaceへ
渡し、operatorのID・input（名前・型・`of each row`・`absent as`）・`refutes/confirms`と、
ruleのID・subject・predicate種別・operator参照・scope・入力割当てが一致することを確認する。
製品は入力割当てにsubjectを含めないため、本Surfaceが最初のinputとしてsubjectを明示する差だけを
`TestSurfaceAddsTheSubjectBindingTheProductOmits` で固定している。

本Surfaceの語彙は製品Rule-authoringと次の点で同じである: `takes <name>: <type>`、
`of each row`、`absent as <name>`、`refutes on some rows`、`confirms on some rows`、
`is positive`、`is unique per <relation>`、`is not after <attribute> [if present]`、
`is <operator> low: 0 high: 100`（定数束縛）。受理・解決は行わない。

operator宣言は少なくとも1つのinputを必要とし、複数inputは全て名前付き、同名inputの重複は
`E_OPERATOR_SHAPE`で拒否する（`TestOperatorWithoutInputIsRefused`・
`TestOperatorDuplicateInputNameIsRefused`）。input種別は`number`・`date`・`text`・`truth`・
`any`・`presence`で、未知語は`E_OPERATOR_INPUT_TYPE`で拒否する
（`TestOperatorInputKindsAreAccepted`・`TestOperatorInputKindIsRefused`）。

## 既存Language provider境界への接続

`provider_test.go` は、本Surfaceのparserを `reference/dsl-language-plugin` の
`Provider[semantic.Namespace]` として登録し、既存の exact pin 選択
（`Resolve` / `ParseSelected`）経由で同じ候補が返ることを確認する。pin不一致は
`ErrProviderMissing`、同一pinの二重Providerは`ErrProviderAmbiguous`で拒否される。
これは**選択境界の接続**であり、pinの発行・依存解決・受理・Runtime Lockではない。

## 型付きデータ操作と判定

`fixtures/sales.demo.dsl` は data・relation・operator・rule を一つのSourceに置く。
`fixtures/rows.json` の三行に対し、`fixtures/expected.json` は実装から独立に手で書いた期待である。

| rule | 答え | 理由 |
| --- | --- | --- |
| `sales.order_line.quantity_positive` | not-satisfied | 3行目の quantity が -5（counterexample-at-row-3） |
| `sales.order.lines.line_number_unique` | not-satisfied | 3行目が2行目と同じ line_number=2 |
| `sales.order_line.unit_price_non_negative` | undecided（coverage partial） | 3行目の unit_price が null（value-absent-at-row-3） |

- 三値は satisfied / not-satisfied / undecided。読んだ行が0件のときは「witnessも
  counterexampleも無い」のでundecided（`no-rows`）、rows自体が未読なら `rows-not-read`。
  一意と行スコープ演算は関係全体を問うので、全部読んで0件なら答えが決まる。
- 一意の規則は、製品`validationeval/reading.go`の`decideRelationUnique`と同じ順で答える
  （`TestUniqueAnswersAsTheProductDoes`）。
  1. 読めた値に重複があれば、部分読み・未読・nullがあってもnot-satisfied。
  2. 未読の値があり、ほかにも行があればundecided（`value-not-read-at-row-N`）。
  3. 部分読みならundecided（`rows-partially-read`）。
  4. nullが2行以上ならundecided（`value-absent-at-row-N`）。1行だけなら、ほかの行と重ならない。
  5. どれでもなければsatisfied。

  数はfloat64で持つので、違う値でも同じと読むことがある（2の53乗を超える整数、桁の多い小数。`0.1`と`0.10000000000000001`は同じになる）。製品は桁を落とさず比べる。
- 宣言されたoperatorに参照実装が無い場合は `E_NO_IMPLEMENTATION` で拒否する。
  宣言だけを実行許可にしない。
- 型（number/text/truth/date/any）はoperator宣言と行の値の両方で照合し、不一致は
  `E_TYPE` で拒否する。文字列"5"を数値5として読まない。

### 別Domain（同じ五概念で足りるか）

`fixtures/members.demo.dsl` は会員・所属の要求を、同じdata/relation/operator/rule/mapで書く。
`fixtures/rows.members.json` の四行（member_id 1/1/2/3、name "Ann"/""/null/"Bob"）に対し、
`fixtures/expected.members.json` は手書きの期待である。

| rule | 答え | 理由 |
| --- | --- | --- |
| `club.group.members.member_id_unique` | not-satisfied | 2行目が1行目と同じ member_id=1 |
| `club.member.name_non_empty` | not-satisfied | 2行目の name が空文字（値であって欠落ではない） |

`null` の3行目は欠落であり `value-absent` として扱う。空文字と欠落を同じにしない。
`TestDecideSecondDomainMatchesIndependentExpected` が両方を照合する。

## Shell

`cmd/tei-dsl-shell` は同じReader・同じlowering・同じ評価を使うread-onlyの入口である。
`-file` に `*.tei.md` を渡すと、Markdown定義regionを既存Scannerで切り出して読む。
`-script` が無いときは**セッション**（標準入力から1行ずつ）として動く。`:quit`まで継続し、
拒否されたコマンドは`error: ...`を出して次の行へ進む。`-script`では拒否で停止する。
`:rows <file>` は行集合をセッションへ読み込み、以降の`:decide`はその行を使う
（`:rows`単独は読み込み済みのData・件数・Coverageを表示）。

```bash
cd reference/tei-dsl-surface
go run ./cmd/tei-dsl-shell \
  -file fixtures/sales.demo.dsl \
  -rows fixtures/rows.json \
  -script fixtures/shell.script
```

コマンド: `:show rules|roles|operators|implementations|data|types|mappings|namespace|examples`、`:why <rule>`、`:check-roles`、`:check-references`、`:check-rows [data]`、`:rows [file]`、`:rows-csv <data> <file> [coverage]`、`:rows-absent <data>`、`:rows-add <file>`、`:load <file>...`、
`:decide <rule> [rows-file]`、`:decide-many <rule>...`、`:check <examples.md>`、`:check-examples`、`:digest [namespace|roles|examples|rows|all|session]`、`:quit`。
`:help`は`shellHelpCommands`から生成し、`:digest`の対象まで含む現行一覧を表示する
（`TestShellHelpListsEveryCommand`が欠落を検査）。
**少数の概念で広範な要求**: `fixtures/concepts.demo.dsl`は1つのSourceでtype values・属性修飾・\nper-record predicate・複数入力operator（定数束縛）・行スコープuniversal・存在量化子・集約の\n7要求族を同じcarrierで表し、`expected.concepts.json`の手書きExpectedで判定する\n（`TestFewConceptsCoverBroadRequirements`・`TestFewConceptsDeclarations`）。\n1つのSourceがtype values・マクロ生成Data・Relation・Operator選択・Ruleを同時に表し、
同じtyped rowsで判定できることを`TestOneSourceDemonstratesTheBasicConcepts`が確認する。同じ内容の
`fixtures/one-concept.dsl`と`fixtures/one-concept.rows.json`をCLIから読み、`satisfied`を実測できる
（`TestOneConceptFixtureDecidesSatisfied`）。同じfixtureが`:show types/data/rules/roles`・`:decide`・`:digest all`にも答え、
記述と判定が同じloweringから来ることを`TestOneConceptFixtureTour`が確認する。同じfixtureは
native＋rule-authoringへ射影し、製品Workspaceとして再読して`satisfied`を返す
（`TestOneConceptFixtureProjectsIntoAProductWorkspace`）。射影済みの
`fixtures/workspace-one-concept`も製品Loaderで読め、CLIの`-workspace`から`satisfied`を実測できる
（`TestOneConceptWorkspaceFixtureDecidesSatisfied`）。`fixtures/one-concept.script`を
`:show types/data/rules`・`:decide`・`:digest all`として実行し、CLIの`-script`から同じ結果を得る
（`TestOneConceptWorkspaceScriptTour`）。同じtyped rowsは`fixtures/one-concept.rows.csv`としても読め、
`satisfied`を返す（`TestOneConceptCSVRowsDecideSatisfied`）。Shellの`:rows-csv`から読み込んでも
同じruleが`satisfied`になる（`TestShellOneConceptCSVRowsCommand`）。
Shellの記述出力は`fixtures/concepts.script`＋`fixtures/expected.concepts.shell.txt`としても固定し、\n同じscriptの出力を全行比較する（`TestShellObservationsMatchTheExpectedOutput`。fixtureと期待文は同時に更新する）。
判定路も別scriptで固定する: `fixtures/concepts.rows.script`＋`expected.concepts.rows.shell.txt`が
`:rows`（行集合の読取）・`:check-rows`・`:decide`（反例/証拠の2判定）・`:why`（2 ruleの宣言とbinding）・
`:check-references`・`:check-roles`・`:digest session`の出力を全行比較し、
exitは`ShellFalse`（not-satisfiedを含むため）を要求する（`TestShellRowsAndDecisionsMatchTheExpectedOutput`）。\n1つの読み込み済みWorkspaceに対し`:show`群・`:why`・`:rows`・`:check-rows`・`:decide`・`:digest`が
すべて答えることを`TestShellTourUsesTheCommonFoundation`が確認する（共通基盤の一巡）。
`:show roles`はbinding一覧を**subject→role順**に並べて表示し（同一Workspaceで常に同じ順）、
その後にrole別の`role-count`（`data`/`operator`/`rule`/`example`等）を表示する
（`TestShellShowsRolesInSortedOrder`・`TestShellRoleCountsMatchIndependentExpected`が全role-count表を
独立Expectedで照合、`TestShellExampleRoleCountMatchesTables`が例示表数とexample role数を照合）。
`:show namespace`はlowering済み`semantic.Namespace`の**canonical JSON**をそのまま出す
（要約へ再描画しない。`TestShellShowsNamespaceAsCanonicalJSON`・
`TestShellNamespaceOutputMatchesCanonicalJSON`が`CanonicalJSON()`と同一bytes、
`TestShellNamespaceJSONMatchesIndependentExpected`がData/Validations/Operators、`TestShellNamespaceJSONTypeAndOperatorCounts`がtypes/operatorsの独立Expectedを固定）。
`:show rules`はrule一覧を**宣言順**で表示し（subject/attribute/relation/operator/**compared**/if-present/**scope**/group-by/**source**）、
`rule-input`（name/value/absent-as/if-present）と`rule-kind`（positive/relation-unique/operator）別の件数・totalを出す
（`TestShellShowsRulesInDeclarationOrder`・`TestShellRulesShowScope`・`TestShellRulesShowComparedAndIfPresent`・`TestShellRulesShowInputBindings`・`TestShellRulesShowAttributeInputRef`・`TestShellWhyAndRulesAgreeOnBindings`・
`TestShellRuleKindCountsMatchIndependentExpected`）。
`:why` は規則のsubject/operator/選択実装/scope/group-byと入力束縛を1行ずつ表示する。
operator規則では`rows-reason=`（per-record／every-row／refutes-on-some-rows／confirms-on-some-rows）も示す。
分類は`:show operators`の`rows-reason`と同じで、両者の一致を
`TestShellOperatorReasonMatchesWhyReason`が検査する。
`:show mappings` は`map`で宣言したalias→canonicalを**宣言順**で表示する（写像は推測せず、
明示されたものだけ。`TestShellShowsMappingsInDeclarationOrder`・`TestShellMappingsFullTable`）。aliasが無い場合は`no mappings`を出す（`TestShellMappingsWithoutAliases`）。
`map`のtargetはcanonical IDのみで、非canonicalのalias名は`E_MAP_TARGET`で拒否する
（`TestAliasCannotTargetANonCanonicalName`・`TestDuplicateAliasIsRefused`。alias名はlowercaseの\nlocal nameのみで、`Qty`等は`E_MAP_ALIAS`で拒否する（`TestAliasMustBeLowerLocalName`）。
参照はcanonical IDか宣言済みaliasのみ受理する。canonicalの形をした語（例`qty`）はcanonical参照と
して扱い、宣言されていないalias（例`Qty`）は`E_UNMAPPED`で拒否する
（`TestUndeclaredAliasIsRefused`）。
`:show data`はDataと属性の型を**宣言順**で表示し、Data行にdescription/display/script、属性ごとの**型連鎖**
（`attribute <id> type=... chain=...`）と宣言された修飾（description/display/value/
max-length/immutable/role）を示す。連鎖の独立Expectedは
`TestShellDataTypeChainsMatchIndependentExpected`、修飾は`TestShellShowsAttributeOptions`が固定する。
Data行は`data <id> symbol=<Symbol> attributes=<id:type,...>`で属性一覧を示し
（`TestShellDataLineMatchesIndependentExpected`・`TestShellDataAttributesKeepDeclarationOrder`）、Dataレベルのdescription/display/scriptは
`TestShellShowsDataDescriptionAndProjection`・`TestShellShowsDataScript`が表示・native射影・
製品Loader往復を固定する。
Relation（`relation <id> target=... cardinality=... keys=...`）とCandidate key
（`key <id> attributes=...`）も同じDataの下に示す。candidate-keyは`field`行を受け、未宣言または
重複したfieldは`E_CANDIDATE_KEY_FIELD`で拒否する（`TestCandidateKeyFieldMustBeDeclared`・
`TestCandidateKeyFieldMustBeUnique`）。native射影ではcanonical attribute IDとして書き、
製品Loaderで保持される（`TestShellShowsCandidateKey`・`TestProjectNativeTEIWritesCandidateKey`）。
候補キー・FD・Relationは宣言順で表示する（`TestShellDataBusinessRulesKeepDeclarationOrder`・`TestShellRelationsKeepDeclarationOrder`）。
同じSymbolの候補キーは`E_DUPLICATE_ID`で拒否する（`TestCandidateKeySymbolMustBeUnique`）。
候補キーとFDは同じID名前空間を共有し、衝突は`E_DUPLICATE_ID`（`TestBusinessRuleIDsShareOneNamespace`）。

**relation keyの修飾**: `key <source> -> <target>`の各端は、alias・修飾済みcanonical IDは
そのまま、裸のlocal symbolは**その端を所有するData**で修飾する（sourceは所属Data、targetは
target Data）。製品native文法は修飾済みIDを要求し、単一segmentのkey端はunknown attributeとして
拒否されるため、lowering時に修飾する（`TestOneConceptRelationKeysAreCanonical`）。keyの両端は
同じ意味型identityを共有する必要があり、one-concept fixtureは`Line.line_id`と`Pair.id`を
ともに`demo.code`に揃える（`TestOneConceptKeyEndpointsShareType`）。この射影は製品
`tei validate -workspace fixtures/workspace-one-concept`を通過する（ok/exit 0実測）。
functional-dependencyも`determinant`/`dependent`をloweringし、
`functional-dependency <id> determinants=... dependents=...`として表示・native射影し、
製品Loaderで保持される（`TestShellShowsFunctionalDependency`）。determinantがdependentより後に
来る順序、未宣言のdeterminant/dependentは`E_FUNCTIONAL_DEPENDENCY_SHAPE`で拒否する
（`TestFunctionalDependencyDeterminantsPrecedeDependents`・`TestFunctionalDependencyAttributeMustBeDeclared`・`TestFunctionalDependencyDeterminantMustBeUnique`・`TestFunctionalDependencyDependentMustBeUnique`）。
determinant/dependentのどちらかが無いFDは`E_FUNCTIONAL_DEPENDENCY_SHAPE`で拒否する
（`TestFunctionalDependencyNeedsDeterminantAndDependent`）。
`:show operators`は入力ごとの位置・型・`of each row`・`absent as`を示し
（`TestShellOperatorsShowInputTypes`・`TestShellOperatorsShowAbsentMapping`・`TestShellOperatorsShowRefutesAndConfirms`・`TestShellOperatorsSummaryAgreesWithInputDetails`・`TestShellOperatorsInputPositions`）、`TestShellRulesShowSource`がSource位置を確認する。**行読みの理由**
（`per-record`／`every-row`／`refutes-on-some-rows`／`confirms-on-some-rows`）、
`:show types`はtype宣言を**宣言順**で表示し（ID順に並べ替えない）、kind/underlyingと
**underlying連鎖**（`sales.alias->sales.base->std.text`）、任意の`values=`を示す
（`TestShellTypeChainsMatchIndependentExpected`が全typeのchain表を独立Expectedで照合、
`TestShellShowsTypeValuesAndNativeProjection`・`TestShellTypesValuesFullTable`がvaluesの表示とnative/製品Loader往復を固定）。underlyingが循環しても\n停止し`cycle`を付ける（`TestShellTypeChainCycleIsBounded`）。
`values`の各値は引用符付きのtextで、裸の語は`E_TYPE_VALUE`で拒否する
（`TestTypeValuesMustBeQuoted`）。
`:check-examples`は読み込み済みの例示表（`-workspace`またはMarkdown file source）を再計算する。不一致では、期待セルの`file:line:column`を出す。
`:rows` は読み込み済み行集合ごとに `count`・`coverage`・**absentセル数**・**unreadセル数**・
**form**（array／coverage／csv）を表示する（`TestShellRowsSummaryMatchesIndependentExpected`・
`TestShellRowsSummaryUnreadCount`）。JSONの`null`は欠落、`{"unread": true}`は未読として区別する。
未読はJSONセル`{"unread": true}`で明示でき、その列は`unread`として数え、判定では
`value-not-read-at-row-N`のundecidedになる（`TestRowScopedExplicitUnreadIsUndecided`）。`:rows-add <file>` は行集合を既存の`Rows`へ**追加**する。既に読み込み済みのDataを含む場合は
置き換えず拒否する（`TestShellRowsAddMergesWithoutReplacing`）。
`:rows-absent <data>` は行ごとの欠落属性IDと未読属性IDを
`row <n> absent=<ids> unread=<ids>`で示す（`TestShellRowsAbsentMatchesIndependentExpected`・
`TestShellRowsAbsentSeparatesAbsentAndUnread`が両者を別fieldとして照合）。
`:digest [namespace|roles|examples|rows|all|session]` は対象を明示して`sha256:<hex> target=<target>`を出す。
namespaceは宣言のみ、rolesはRole投影、examplesは例示表、rowsは読み込み済み行集合、allは
namespace・roles・examplesの三つ、sessionはallにrowsを加えたセッション全体。対象省略時はnamespace。
行集合を読み込んでもallのdigestは変わらず、sessionのdigestだけが変わる
（`TestShellDigestAllExcludesRows`）。namespaceは宣言のみを答え、例示のAttachや行集合の読込では
変化しない（`TestShellDigestNamespaceIgnoresExamplesAndRows`）。
対象が違えば同じWorkspaceでもdigestは異なる（`TestShellDigestTargetsAreDistinct`）。例示表をAttachするとexamplesのdigestが変わり、例示のRoleが加わるためrolesのdigestも変わる（`TestShellExamplesDigestTracksAttachedExamples`）。セルだけを変えるとexamplesのdigestは変わるが、Roleがセルを名指さないためrolesとnamespaceのdigestは変わらない（`TestShellExamplesDigestSeparatesCellChanges`）。role digestはexample roleのSource位置を除いて計算する（`TestShellRolesDigestProductAndFileAreNotEquivalent`）。exampleのmark位置はnavigationであり、意味roleのidentityではない。examples digestはtyped rowsへ正規化し、\nfile Rowsと製品Loader TypedRowsが同じ例示なら同じdigestになる（行番号は意味に含めない。\n`TestShellExamplesDigestTypedAndRawAgree`）。
`:decide` は一件の判定JSONを出す。`:decide-many <rule>...` は読み込み済み行に対して複数ruleの
判定を1行ずつ出し、**最も重い終了コード**（3拒否 > 2 undecided > 1 not-satisfied > 0 satisfied）を返す。
`:check` は例示表の期待を再計算し、一致なら `ok N checks`、
不一致なら `mismatch ...` を出して終了コード1を返す。終了コードは 0=satisfied／全一致、
1=not-satisfied／不一致、2=undecided、3=拒否・コマンドエラー。スクリプトは最も重い結果を返し、
3で停止する。宣言行そのもの（`:command` 以外）は受け付けない。ShellはSourceの第二の入力元にならない。

## Explanation（初見のレビュー面）

`ExplainSource`・`ExplainWorkspace`・`ExplainForms` は、lowered Workspace から
**読めば分かる説明**を1つの構造にまとめる。文法の追加も意味の第二正本もない。
すべての欄は既存機構が既に持っているもの——reader forms、RoleBinding、RuleDecl、
`Implementations`、型の `values`/underlying、マクロ展開のtrace、診断——を集めた。

- **Reader forms**: 著者が書いた通りのトップレベル form（macro展開の前）と行・列。
  `macro` 宣言と呼び出しは著者が書いたものとして残る。
- **Rules**: rule ごとに subject・規則の種類（`kind`）・operator・選択済み implementation・scope・入力束縛。
  Operator 規則で実装が未選択なら `(not selected)`、`relation-unique` などの組み込み規則で
  Operator の選択自体が不要なら `(not applicable)` と表示する。ID は canonical 参照で示す。
  入力束縛とは別に、宣言済みの Operator 入力署名と規則の割当（JSON の `operatorInputs`）を対で示す。`declared absence` はOperator署名の契約、`assignment absence` と `if-present` はその規則の条件であり、空欄は未宣言・未割当・通常の必須条件を表す。
  型、行ごとの読取範囲、宣言と規則それぞれの欠損時の読み替え、束縛先を分けて示す。これはOperatorの宣言と規則の割当であり、実行時に読んだ値の型や判定結果ではない。
- **Macro expansions**: 呼び出し行・列から、どの macro がどの宣言を何回目に生成したか。
  `data Line` のように展開直後の先頭シンボルも示す（Markdown と JSON の `line`/`col`、JSON の `firstSymbol`）。著者が直せる位置は call 行・列であり、生成位置を別の著者位置のようには表示しない。これは
  名前解決前の表記であり、canonical ID や同一性の根拠ではない。
  生成 form は呼び出し位置の span を継承するため、レビュアーが編集すべき箇所は
  著者の書いた行で示される。`ExplainWorkspace` は `Workspace.AuthoredForms`
  （macro展開前の forms。`Lower` が新たに保持する）から trace を再計算する。
- **Types**: `values` と underlying の chain。循環は `cycle` を付ける。
- **Diagnostics**: 拒否された Source も説明する。診断にはファイル（既知の場合）と行・列があるので、
  レビュアーは拒否箇所をパケットだけで突き止められる。
- **Example position origins**: example mark は `reader` または Product Loader の
  `product-loader` として表示し、canonical Data citation（`source-index`）と混同しない。

`Markdown()` はこの構造を1つの Markdown パケットに整形する。末尾の
「What to check before accepting」は、レビュアーが確認すべき問いの雛形である
（規則の意味・macro 生成物・canonical ID）。この面は**評価基準そのもの**——
初見の専門家が生成AIの作成した記述を理解し、誤りを発見し、修正を指示できること——
を支えるためのものであり、表現の短さや新文法は目的としない。

Shell の `:explain [file]` と製品 CLI の `tei dsl -explain [-json]` がこの面への
入口である。`-explain` は `-decide`/`-project` より先に答え、拒否された Source も
診断付きで出力して exit 1 を返す。`-file` の Reader が拒否した場合も、説明面は
その file path と既知の行・列を診断に載せる。表セルの区切り文字とHTMLメタ文字は診断欄で
エスケープする。拒否された入力を部分的に lowering して意味ダイジェストを出すことはしない。ファイルを開けない場合は従来どおり入出力エラーを返す。
Shell の `:explain fixtures/data-table.tei.md` は Markdown の Data 表も読み、
Data 名の原文位置を示す。不正な型セルは診断欄でその行・列を示し、コマンドを拒否する。

**canonical citation は製品の Source Index を引用する（第二の意味正本にしない）**: 製品 Workspace を
読んだ場合、説明面は製品の正本である `internal/sourceindex` から artifact の
workspace 相対パス・そのバイトの fingerprint・index が記録した byte range・
index が付けた role を**引用**する。example mark のナビゲーション位置は Product Loader locator として分け、citation の range と読み替えない。

- index が subject を持っていれば引用する。**無ければ近似せず absent と書く。**
  説明面が第二の index になることを避けるためである。
- usage 数は引用に載る。定義を編集する前に「どこから読まれているか」を示すためである。
- `Explanation.VerifyProvenance(read)` は引用を bytes と照合する。artifact の
  fingerprint が変われば `STALE_FINGERPRINT`、range が内容に収まらなければ
  `STALE_RANGE`、読めなければ `UNREADABLE_ARTIFACT`。**Source が変わったパケットを
  古いまま信じない**ためのガードで、Source が誤っているとは言わない。index 自身の
  検証規則（`Range.Validate`・`Fingerprint`）をそのまま使う。

**CLI では `-explain -json` で書いたパケットを `-explain -verify -packet <file>` で
後から照合する。** CLI は起動ごとに index も bytes も読み直すため、「書いた時点の
パケット」と「今の Workspace」を比べられるのはこの経路だけである。Shell の
`:explain -verify` は同一セッション内で照合する。**引用の artifact パスが絶対パスや
Workspace 外を指す場合は拒否する**（読まない）。Chrome/path の escape は findings であり、
追うための licence ではない。
- Surface 自身が Source を読んだ経路（`-file`）では、行・列は Surface が読んだ
  authored position のまま。パケットは `citations` 欄と declaration の `positionSource` で出典を明示する
  （`reader`=自分で読んだ／`product-loader`=製品 Loader の example mark／`source-index`=製品の index citation）。正常な forms/declarations には
  path を含めないため、**複数 `-file` を一つに Lower した説明面は file ごとの位置を区別できない**。
  複数ファイルの位置が必要なら `LowerSource(path, bytes)` を各ファイルに適用し、別々の Workspace の
  source refs を使う。`ExplainForms` に複数 Reader 結果を連結して渡すと file identity は失われる。
  診断に `file` があることを正常な form の file identity と読み替えない。

**operator は contract と implementation を一緒に表示する**。実装だけを見せても
contract だけを見せても、業務の意味が実現と合っているか判断できないためである。
選択が無い operator は `(not selected)` と名指す。

### 表記を選ぶときの境界

| 表記 | 読み手が先に確認できること | 意味と出典の扱い |
| --- | --- | --- |
| 括弧付き／括弧省略の Clojure/Glojure 系表記 | 規則の対象と名前付き入力。入れ子が紛らわしいときは括弧で境界を示せる | TEI DSL の同じ Reader Form と Role へ落とす。別言語として扱わない |
| 構造マクロ | 繰り返す宣言をまとめられるが、呼び出しだけでは生成物が見えない | 展開結果を通常の宣言として型検査し、説明面で呼び出し位置へ戻れるようにする |
| Markdown 表 | 項目・型・行を横に比較できる | 既存の表パーサーで Data 宣言に変換し、Data 名・項目名・型はそれぞれ原文の位置を引き継ぐ。不正な Data 表は黙って無視せず、診断を返す |
| Graph | Relation の向きや規則が参照する範囲を確認しやすい | 図の配置や矢印に意味を足さない。宣言済み Relation の ID・方向・出典を示す射影の候補 |
| 中置数式／KaTeX | 数量と上限など、比較の左右を認識しやすい | 中置の入力構文は追加しない。KaTeX は表示候補であり、固定 TeX 例 1 件の出力観測のみ（任意式の変換器・製品描画・意味保存は未検証） |

`-explain` は、既知の `tei.number.at-most` / `tei.number.at-least` を使い、
両辺が属性参照である単一レコードの比較に限り、中置の読み方を添える。
たとえば `demo.ticket.qty <= demo.ticket.cap` と表示する。JSON では同じ規則の
`comparison` 欄に入る。規則 ID、Operator、名前付き束縛、Source は従来の欄に残る。
比較表示は**値が存在する場合の読み方**であり、欠損、読取範囲、判定結果を表さない。
定数、行スコープ、欠損時の読み替え、未知の実装は従来の束縛表示だけに留める。
Go の試験と CLI 出力の確認は、Lean 4 の証明や実業務 Host の判定観測とは別である。

Markdown 本文の表示用数式（KaTeX 向けの記法を含む）と `math` フェンスは、
TEI DSL の規則を宣言しない。数式を定義フェンスの前に追加しても意味ダイジェストは
変わらず、説明面の行番号は移動後の原文を指す。この境界を参照 Reader の試験で
確認した。KaTeX エンジンによる描画の確認ではない。

図から規則へ戻る場合は、説明面に別の Graph を作らず、既存の `tei graph` と
`tei source-index` を使う。次は受注明細番号の一意性を確認する例である。

```text
tei graph -workspace reference/workspace -graph-op neighborhood -subject-kind semantic-relation -subject-id sales.order.lines -direction both -depth 1
tei dsl -workspace reference/workspace -namespace sales -explain -json
tei source-index -workspace reference/workspace -subject-kind semantic-relation -subject-id sales.order.lines
```

Graph の `relation` 辺で `sales.order.lines.line_number_unique` → `sales.order.lines`、
`targets` 辺で `sales.order.lines` → `sales.order_line` を確認する。次に同じ規則 ID
で説明面の `rules` を引き、`relation` が `sales.order.lines` であること、対象属性
`sales.order_line.line_number`、規則の引用を確認する。JSON の `relation` は規則が参照する
正規モデル上の Relation であり、TEI DSL の `per` 由来の `scopeRelation` とは区別する。
Markdown の scope 欄は、`per` がない場合にも規則が参照する Relation を表示する。
Relation 自体の編集位置は最後のコマンドで確認する。近傍は深さ 1 の候補モデルの
観測であり、全体図でも、行を読んだ結果でも、業務上の受理でもない。図の配置・色・
ラベルではなく、型付き ID と辺の向きで突き合わせる。

**実測例（`tei dsl -workspace reference/workspace -namespace sales -explain -verify`）**:
全 citation が bytes と一致することを確認。`:explain -verify` が関連する
`TestShellExplainVerify*`（fresh bytes の確認・stale artifact の報告・未index
パケットの拒否・root 無しの拒否・escape path の拒否）と、
CLI の `TestDslCommandVerifyAWrittenPacketFindsStaleCitations`（書いたパケットを
後から照合し、host path を拒否する）で固定している。

## 実行結果（2026-12-13、このworktree）

- `go test ./reference/tei-dsl-surface/...` — PASS（reader/lowering/macro/ops/shell/equivalence/refusal）。
- `... -decide sales.order_line.quantity_positive`（`fixtures/rows.json`）— not-satisfied、exit 1。
  同じruleを `fixtures/rows.satisfied.json` で — satisfied、exit 0。
- 詳細と未実行の範囲は `plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md`。

## 今回扱わないこと

- 意味の受理、Owner判断、Shared Acceptance、`adoption` / `modelcases` への接続
- Workspace ManifestのSource選択、Source Index、byte spanの逆写像（`workspace.Load`は
  read-onlyビューで使用）
- 実Provider・実DB・実Target生成・`targetgen`、セルフビルド、Stage1→Stage2
- 製品`tei` CLIのdiscovery catalogue掲載・受理・Grant・Provider選択への接続、
  MCP/Web/Studioへの公開（`tei dsl`はread-only観測路）
- Node実装（Musubi試作）の移植完了・恒久runtime化。本Referenceは文法と操作の写像を
  Goで示す最小片であり、Read Footprint・独立Expectedの全件移植ではない
- 複数行に跨る括弧グループは入れ子も展開する。閉じ括弧後のトークンは拒否。
- 行集合のCSV/実DB読取（本ReferenceのrowsはJSON fixtureのみ）
- 行スコープ規則の`per`運搬（製品`semantic.Validation`が未運搬。`E_RULE_SCOPE`を明示）、
  行スコープ集約のスカラScope（複数関係にまたがる参照・集約の外側）は未実装。
  数値集約（`every_at_most`・`sum_at_most`・`count_at_most`・`mean_at_most`・
  `min_at_least`・`max_at_most`）と`distinct_at_most`、`for each`グループ化は実装済み。
- `required-if` / `not overlapping` / `or open` のpredicate
- 射影はType・Data・Relation・Operator・Ruleを書くが、`immutable`／`role`属性と
  `on-delete` Relationは拒否する。`for each`のグループ規則は製品Markdown grammarに対応が
  無く、Markdown射影を拒否する。
- 参照実装の集合は固定（`rowReferenceOperators`／`referenceOperators`）であり、製品Providerの
  選択・実装登録・実行権限へは接続しない。`implement`は選択の宣言面だけを示す。
- Data item tableの5列（attribute/type/required/display/description）はすべて対応。
  Relationとdata-level description/display/scriptはData表に無く、native `data`宣言の担当。
- Scopeは1つのrelationのtargetに限る。複数関係にまたがるjoin・別targetからの属性参照は
  未実装（属性がtargetに属さない場合は拒否する）。
- 製品manifestの選択は**読み込まない**。manifest→DSLの表現可能性と語彙の照合までであり、
  Workspace manifestを本Surfaceが解釈する経路はない。
- 製品Workspaceの直接読取は、製品Loaderが読み込んだ範囲に限る。row-scope規則の`per`scopeは
  製品`semantic.Validation`側にまだ運ばれていないため、そのままでは再構成できない
  （未宣言scopeとして`E_RULE_SCOPE`になる）。Data item table等の他Languageは製品Loaderの担当。
- 製品Workspace Loaderとの同値は `testdata/model-test-cases` の3 fixtureに限定される。
  他Workspace・他Language・native `.tei` の全宣言へ一般化した同値は示していない。
- **今回扱わないこと**（詳細）: 製品`tei dsl`はread-only観測路であり、`tei commands`の
  discovery catalogue・受理・Grant・Provider選択・Artifact・Stage1→Stage2へは接続しない。
  製品入口への正式統合・採用はOwner判断（#1251/#6105）に残す。
- 文字列定数の引用符綴り（本Surfaceは引用符を外したtextを持つ。数値・真偽は同一）

## 担当への引渡し

- 文法候補・写像・gapは #4359 / #4361、Markdown Readerは #2621、
  Operatorの意味契約は #988 / #2620、独立Expectedは #2514 / #1180。
- 本Referenceの結果を受理・実行権限・製品E2Eへ昇格させない。
