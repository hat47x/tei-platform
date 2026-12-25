# P0-4 DSL Surface Reference — 実行記録（2026-12-13）

- **位置づけ**: Referenceの限定実行記録。意味受理・製品CLI・実Provider・Workspace Load・
  self-buildの合格ではない。PASS / NOT RUN / UNVERIFIEDを本文で区別する。
- **対象**: `reference/tei-dsl-surface/`（新規、`feat/p0-4-dsl-surface`）。
- **base**: `origin/main` `8d14b26204`（2026-12-14にrebase）。
  本記録の実行時点でこのworktreeの変更は新規Reference・cmd/teiの`tei dsl`・本記録のみ。
- **親／参照**: #4359、#2619、#2620、#4361、Musubi試作のMUS-03。
- **実行環境**: Windows / `go version go1.27.0 windows/amd64`。

## 0. 現在地の総括（2026-12-14、Round 255）

**実証済み（このworktreeで測った事実）**
- reference test: **413 PASS / 0 FAIL**（`go test ./reference/tei-dsl-surface/...`）。
  `go test ./reference/... -timeout 20m`は**exit 0**。
- 製品が出荷する**全47演算子**の意味を参照が実装（carried47 / not-carried0）。
  `TestProductBuiltinVocabularyIsClassified`が新規未分類builtinを検知する。
- **少数の基本概念で広範な要求**: 1 Sourceで型values・属性修飾・positive・複数入力operator・
  行スコープuniversal・存在量化子・集約の7要求族（`concepts.demo.dsl`）、および型・マクロ・
  Relation・6族operator・Shell・射影を1 Sourceに束ねる統合デモ（`integration.demo.dsl`）。
- **共通基盤（1つの意味・複数の表層）**: 同じloweringからDSL→native `.tei`＋authoring
  Markdown＋例示表へ射影し、製品`workspace.Load`で再読、製品`tei validate`を**ok/exit 0**で通過、
  製品CLI `tei dsl -workspace`の判定が同じ`satisfied`（cmd/teiの2テストが製品suiteで守る）。
- **構文**: 括弧省略（indentation／括弧形／複数行入れ子）・構造マクロ（再帰展開・循環/爆発ガード）・
  宣言的記述・型付き操作（JSON/CSV・absent/unread区別）・Shell全コマンド。
- **Musubi写像**（#4361/MUS-03の比較材料）: 6演算の写像先が実在し、**G-1**（Musubiの暗黙NULL除外
  vs TEIの明示Policy）を同一行・2宣言で実証（`absent as zero`で成立／無指定でundecided）。
- **cmd/tei**: 必須PASSコア（Dsl契約・約0.7s）PASS。全件は814sで実行完走するが環境依存FAIL
  （browserツールチェーン不在・grant宣言不在。clean base再現の既存失敗）＝**NOT COMPLETED**。

**Owner判断または環境が前提（先取りしない・未達）**
- D1（catalogue掲載のJSON契約）／D2（`.dsl`の製品Source化・#6105/#1251）／D3（`per`運搬）／
  D4（Data表のRelationと属性修飾）。判断材料は
  `plan/design/DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md`。
- スカラScopeの意味（製品設計に定義が無いため**意味決定待ち**）。
- 意味受理・`Grant`・Provider選択・実PostgreSQL Read・`targetgen`・Stage1→Stage2・
  Studio/MCP/Web公開。
- Musubi試作の全移植（本Referenceは最小片であり、全fixture・全試験の移植ではない）。
- `tei dsl`の観測路を`tei view`経路へ接続する実DB受入（DSN・環境・Owner合意）。

**委任の状況**: 指示の`crowllm`（`gpt-oss-120b-uncensored`, high）は**このセッションでは
利用が許可されていない**（`LLM provider "crowllm" is not allowed for this Session`。4回確認）。
そのため本ラウンドまでの実装・検証・統合は全て親エージェントが実施した。並列委任は未実施
（NOT RUN）。代替としてCodex CLI（`gpt-6.2-astra`, read-only）で独立レビューを試みたが、
ChatGPT利用上限（"You\u2019ve hit your usage limit"）で**開始前に失敗**した（exit 1）。
外部レビューは**NOT RUN**。代わりに、**全47 builtinが名前つき試験で言及される**ことを
機械確認した（47/47）。

## 1. 実装した範囲

| 項目 | 実装 | 証拠 |
| --- | --- | --- |
| 括弧省略Clojure系Reader | 行＝Form、インデント＝子、`()`/`[]`/`{}`は任意、`:`は語区切り、byte span/行/列 | `reader.go`, `reader_test.go` |
| 宣言Carrier | head＋同一行引数＋key/value行。data/type/relation/operator/rule/mapが同じ形 | `lower.go` |
| 候補Lowering | 既存`internal/semantic.Namespace`（Data/Attribute/Relation/Operator/Validation/Type）へ | `lower_test.go` の製品Parser照合 |
| 構造マクロ | params＋template。再帰展開（テンプレート内の別マクロも）、生成Formが呼び出し位置spanを継承、循環は32巡で拒否 | `macro.go`, `macro_test.go` |
| 型付きデータ操作 | positive / relation-unique / not-after（date）/ 宣言operator（定数束縛含む）。三値＋coverage | `ops.go`, `policy_test.go` |
| 範囲読み取りPolicy | rowsの`coverage: partial/complete`。`refutes on some rows`のみ反例で確定、`confirms`はwitnessで確定 | `ops.go`, `policy_test.go` |
| 製品Rule-authoring互換 | `takes ... of each row absent as ...`、`refutes/confirms on some rows`、`is positive|unique per|not after ... if present|<op> low: 0 high: 100` | `product_parity_test.go` |
| Markdown region | 製品Scannerで`*.tei.md`の定義regionを読む。新しいMarkdown走査器なし | `markdown.go`, `markdown_test.go` |
| 例示表をデータとして | 製品Table parser＋同じ評価器で期待を再計算。空セルは欠落、型は宣言から | `examples.go`, `examples_test.go` |
| 行スコープ（`of each row`） | 関係全体を一度に問う三値＋Coverage合成。空関係のidentity、定数束縛拒否 | `scopes.go`, `scopes_test.go` |
| 集約（sum/count） | `absent as zero`の明示Policy、件数の下限、全行同一limitの要求 | `aggregates_test.go`, `expected.aggregates.json` |
| 平均・最小・最大・distinct | `mean_at_most`/`min_at_least`/`max_at_most`/`distinct_at_most`。空関係identity | `aggregates2_test.go`, `expected.aggregates2.json` |
| グループ化（for each） | 属性値で分割し、グループごとの三値をTriAndで結合。キー未読はMaybe | `groups_test.go`, `expected.groups.json` |
| 製品Loaderとの同値 | `workspace.Load`の`semantic.Namespace`とOperators/Validationsを比較。subject束縛の所在を確定 | `loader_parity_test.go` |
| 射影（write path） | `ProjectNativeTEI`＋`ProjectMarkdown`＋`ProjectExamples`。製品Loaderでnamespace/例が一致 | `project.go`, `project_native.go`, `project_examples.go`, `project_test.go`, `project_full_test.go`, `project_examples_test.go` |
| 契約と実装の選択 | `implement <operator> use <implementation>`。未選択は拒否、manifest選択を表現、実装名を製品builtinと照合 | `select_test.go`, `alignment_test.go`, `manifest_test.go` |
| Scope（per） | 行を読む関係の明示。target検査、未宣言は評価時拒否、射影で製品ReaderがScopeとして読む | `scope_test.go` |
| 製品Workspaceの直接読取 | `workspace.Load`のNamespace/選択/例示表からread-onlyビュー。`:check-examples` | `workspace.go`, `workspace_test.go` |
| Data item table | 製品`ParseDataTable`→`data`形式へ。運べない列は拒否、製品Loaderと一致 | `data_table.go`, `data_table_test.go` |
| 製品CLI `tei dsl` | read-only観測路。`cmd/tei`から同一コードを公開 | `cmd/tei/cli_dsl.go`, `cli_dsl_test.go` |
| 宣言順・複数Source | 規則より先にType/Data/Relation/Operatorをlowering、別Sourceも解決 | `order_test.go` |
| Role形状検査 | `ValidateRoles`でroleごとの最小形（example含む）、`:check-roles`で診断 | `roles.go`, `roles_test.go` |
| 参照検査 | `ValidateReferences`で同namespaceのrelation target、`:check-references` | `references.go`, `references_test.go` |
| 行集合検査 | `ValidateRows`でdata/属性/値型、`:check-rows` | `rows_validate.go`, `rows_validate_test.go` |
| CSV行集合 | `LoadRowsCSVFile`（宣言型セル・coverage）、`:rows-csv` | `csv_rows.go`, `csv_rows_test.go` |
| Role投影 | data/relation/type/operator/rule/mapping/rule-subject。権限ではない | `lower_test.go`, `shell_test.go` |
| 写像 | `map alias as canonical`。未対応参照は`E_UNMAPPED` | `refusal_test.go` |
| Shell | `:show rules|roles|operators|implementations|data|types|mappings|namespace|examples`, `:why`, `:check-roles`, `:check-references`, `:check-rows [data]`, `:rows`, `:rows-csv`, `:load`, `:decide`, `:decide-many`, `:check`, `:check-examples`, `:digest [namespace|roles|examples|rows|all|session]`, `:quit`。セッション／script／`-workspace` |
| 追加Source | `Workspace.Forms`へ追加して再lowering。`LoadWorkspace`ビューでは拒否 | `TestShellLoadAddsASource` | `shell.go`, `shell_test.go`, `cmd/tei-dsl-shell` |

## 2. PASS（同一worktreeで実行）

### 2.1 Go試験

```bash
cd D:/GIT/hat47x/tei-wt-p04dsl
go test ./reference/tei-dsl-surface/... -count=1
```

結果: `ok tei/reference/tei-dsl-surface` / `cmd/tei-dsl-shell [no test files]`。
`--- PASS` は413件、`--- FAIL` は0件（2026-12-13〜14のこのworktree、`reference/tei-dsl-surface`）。
`cmd/tei`の契約試験（AcceptedCommandsMatchDispatch／SharedFlagNames／CommandCatalog／
DslCommand）も成功。試験名（`-v`で確認）:

- Reader: インデントの子、span/行/列、`:`区切り、literal/vector/map、コメント、
  未閉グループ、余分な閉じ括弧、tabインデント、トップレベルインデント、CRLF、決定性。
  物理行を跨ぐ括弧グループ（data/ruleの子ブロックへ展開）、入れ子グループの展開、
  閉じ括弧後のトークン`E_MULTILINE_CLOSE`、未閉`E_UNCLOSED`、文字列/コメント内括弧の無視。
- Lowering: **製品Parser照合**（order.teiのtypes/data、order＋validationのvalidationsが
  同じJSON）、宣言順非依存、Role投影。
- 選択境界: `reference/dsl-language-plugin` の `Provider[semantic.Namespace]` と
  `ParseSelected` に本Surfaceのparserを渡し、直接loweringと同じ候補・pin不一致・
  二重Provider拒否を確認。pin発行・依存解決・受理ではない。
- Macro: 呼び出し位置の継承、パラメータ置換、引数個数の拒否、テンプレート内の別マクロの
  再帰展開、直接・相互循環の`E_MACRO_RECURSION`、生成Form 4096超の
  `E_MACRO_EXPLOSION`、重複マクロの拒否。
- Ops: 独立Expectedとの一致（not-satisfied / not-satisfied / undecided）、rows未読、
  0行、実装なしoperatorの拒否、型不一致の拒否、非canonicalキー・構造セルの拒否。
- 範囲読み取り: `coverage: partial` の明示、`refutes on some rows` の反例確定、
  宣言のないpositiveの反例は undecided、`confirms` はwitnessで確定。
- 定数・型: `sales.within low: 0 high: 100`、text型operator、dateの`not after ... if present`、
  `of each row absent as zero`（nullは0として読む）、日付形式と範囲逆転の拒否。
- 製品Rule-authoring照合: 同一Sourceを `syntax.ParseRuleAuthoringFile` と本Surfaceへ渡し、
  operator/ruleのID・input名/型/`of each row`/`absent as`/flags・subject・predicate種別・
  operator参照・scope・入力割当てを比較。subject束縛の明示差も固定。
- Markdown region: 製品fixture 2件を製品Scanner経由で読み、rule/operator構造を比較。
  fence外の表は宣言へ漏れず、regionの無いMarkdownは拒否。
- 例示表: 製品Table parserで表をデータとして読み、3 checks一致・1件mismatch・全行期待・
  型が宣言に従うこと（`001`がtextのまま）を照合。空セルは欠落、`""`は空text。
  引用textの読み戻し・`ProjectExamples`の型付き書式・製品Loader再読（2 checks）を
  `TestProjectExamplesFormatsTypedCells`が固定。`:show examples`が表のメタデータを表示。
- 構造マクロ: data＋operator＋ruleを一つのマクロから生成し、明示宣言と同じcanonical候補・
  呼び出し位置継承を確認（`TestMacroGeneratesMultipleDeclarationKinds`）。
- 演算宣言: 1つ以上のinput、複数inputは全員named、同名inputの重複拒否、
  `refutes`と`confirms`の同時宣言拒否。input種別number/date/text/truth/any/presenceの受理と
  未知語の`E_OPERATOR_INPUT_TYPE`（`TestOperatorInputKindsAreAccepted`等）。
- 行スコープ: every/anyの量化、存在量化子some-above/some-below/some-outside（#7154の製品意味と照合、witness行順非依存・空関係反例・境界厳密・不正range拒否）、部分読みの反例・witness確定（行順非依存の7ケース）、未読列のUndecided、
  空関係のfold identity、定数束縛（全行へ同じ値）、`per <relation>`の必須化、
  subject宣言/後続割当ての`absent as`の区別。
- 集約: `sum_at_most`の`absent as zero`（写像なしはundecided）と`count_at_most`の
  下限としての部分読み、全行同一limitの要求（`E_OPERATION`）。
- 追加集約: `mean_at_most`／`min_at_least`／`max_at_most`／`distinct_at_most`の
  独立Expectedと空関係identity（`TestMoreAggregatesEmptyRelationIdentities`）。
- グループ化: `for each <attribute>`／`group-by` の同値なlowering、グループ単位の
  反例確定・部分読み・キー未読。
- Shell: `:help`のコマンド一覧を`shellHelpCommands`から生成しdriftを検査。1つのSourceでtype values・属性修飾・positive・複数入力operator・行スコープuniversal・存在量化子・集約の7要求族を表し手書きExpectedで判定する概念デモ（`TestFewConceptsCoverBroadRequirements`）と、1つのSourceでtype values・マクロ生成Data・Relation・Operator選択・Ruleを表し同じtyped rowsで判定する一概念デモと、1つのWorkspaceで`:show`群・`:why`・`:rows`・`:check-rows`・`:decide`・`:digest`が動く共通基盤tour（`TestShellTourUsesTheCommonFoundation`）、`:show mappings`の
  宣言順、`data`／`types`（標準データ構造・属性型連鎖・属性修飾（description/display/value/max-length/immutable/role）・type values・Relation target/cardinality/keys・Candidate key attributes・Functional dependency determinants/dependents・Data description/display/script・宣言順の表示）、`:show roles`の
  role別`role-count`（独立Expected・example role数は表数）、`:show rules`（宣言順・compared/if-present・入力割当・scope/group-by・Source位置付き一覧と`rule-kind`集計の独立Expected）、`:show operators`（入力ごとの位置・
  of each row・absent as・行読み理由）、`:show implementations`（operator ID順・選択済み/未選択の全表）、`:show namespace`の
  canonical JSON、`:rows`（セッションへの行集合読み込みと`count`/
  `coverage`/`absent`/`form`表示）、`:rows-absent`（行ごとの欠落/未読属性ID・独立Expected）、`:rows-add`（既存Rowsへの追加）、`:show examples`の
  読み込み順とSource行、`:why`（規則subject/operator/選択実装/scope/入力束縛/行読み理由）、
  `:decide-many`（複数ruleと最も重い終了コード）、`:digest`の対象（namespace／roles／examples／
  rows／all／session）の明示、`:load`（file-lowered Workspaceへの追加Source・複数file対応）、セッション
  （`Run`）とscript（`RunScript`）の差（拒否時の継続／停止）。`:show roles`はsubject→role順で安定。`:show operators`と`:why`の`rows-reason`は同じ分類である。
- 製品Loader: `workspace.Load`の`semantic.Namespace`とOperators/Validationsが3 fixture
  （cases/probe/example付き）で一致し、subject束縛はcandidateに含めず評価器側だけに保持する。
- 射影: Type/Data/Relation/Operator/Ruleを製品の2文法へ書き戻し、製品Loaderで読み戻した
  namespace全体（Data・属性・Relation含む）が元と一致する。`for each`規則は
  `E_PROJECT_GROUPED`で拒否。
- 契約/実装分離: `implement`の選択が無いoperatorは評価せず、別名operator→汎用実装、
  unprovided実装・未宣言operator・二重選択を拒否する。manifest選択のDSL表現と
  製品builtin名・Resolver語彙を照合。
- Scope: `per <relation>`の接尾辞/構造化行が同値、target検査、未知scopeの拒否、
  射影を製品ReaderがScopeとして読む。
- 製品Workspace直接読取: 製品LoaderのNamespace/選択/例示表からビューを作り、
  `:check-examples`が製品例を再計算。DSL→射影→製品Workspace→Shellの往復を含む。
- Data item table: 製品表の5列→data形式→製品LoaderとData/Validations一致、属性の全optionは
  native射影で往復。
- 製品CLI: `tei dsl`としてread-only観測路を公開し、Shellの終了コードと射影を製品Binaryで実測。
- 宣言順・複数Source: 規則より先にType/Data/Relation/Operatorをloweringし、規則が後方
  または別Sourceのoperator/relationを名指しても同じ候補になる（Two-phase lowering）。
  別Sourceを先に読んだmergeも1 Sourceと同じ結果・同じ判定。
- Role形状: `ValidateRoles`がroleごとの最小形（data=attribute、operator=takes、
  rule=predicate/attribute+is、implementation=use:1つ、example=rule:1つ以上）を検査し、
  `:check-roles`が診断する。半形・非canonical subjectを拒否する合成試験つき。
  `LoadWorkspace`は製品例示表からexample roleとrule/rule-subject roleを付ける。
  `LowerMarkdown`とCLIのMarkdown読取も例示表をAttachし、file sourceでも
  `:check-examples`と`:show roles`が同じように働く。`ProjectExamples`→製品Loader→
  `LoadWorkspace`の再読でexample roleのsubject/期待が保たれる
  （`TestProjectedExamplesKeepTheExampleRole`）。権限・受理の検査ではない。
- 参照検査: `ValidateReferences`が同namespaceのrelation targetと属性の型参照を検査し、
  `:check-references`が診断する。`std.*`は標準型として許可。別namespace参照とrules-onlyの
  部分Sourceは推測しない（製品Loaderの担当）。loweringは部分Sourceを許すため自動では走らせない。
- 行集合検査: `ValidateRows`がdata/属性IDの存在・coverage・値型（number/text/truth/date/any）を検査し、
  `:check-rows [data]`が診断する（省略時は全Set、指定時はそのDataのみ・全Set検査の独立Expected付き）。CSVは`LoadRowsCSVFile`がヘッダのcanonical属性IDと宣言型でセルを読み、
  `:rows-csv`で読み込む（空セルは欠落、`three`は`E_ROW_TYPE`、未知ヘッダは`E_ROW_ATTRIBUTE`）。
  `coverage`はcomplete/partialを受理し、省略時はcompleteとして記録する（partialは判定の
  Coverage合成へ渡る）。ヘッダはcanonical属性IDそのもの（前後空白・大文字の正規化は
  `E_ROW_CSV`）。number列の`true`とtruth列の`1`は`E_ROW_TYPE`、`\\N`は未読。未知のValueKind（合成値）も
  `E_ROW_TYPE`。
- Shell: script transcript（判定JSON 4件、roles、quit）、宣言行の拒否、未知コマンド、
  `:show namespace` とcanonical JSONの一致、digestの再現性、既定rowsの利用、
  `:show operators`、`:check`（ok／mismatch）。
- Equivalence: インデント／括弧／マクロの三表層が**同じcanonical候補**、macro定義が
  候補とRoleへ漏れない。
- Refusal: 未対応参照、alias写像の同値、重複ID、未知宣言、attribute無しdata、
  input無しoperator、未知input種別、`is`無しrule、未宣言operator、relation target外の
  attribute、namespace矛盾。

### 2.2 製品Rule-authoring Surfaceとの同一Source

`fixtures/product.rules.dsl` の本文は、製品 `syntax.ParseRuleAuthoringFile` が読む
rule-authoring Sourceと同じである。`TestSameSourceIsReadByTheProductRuleAuthoringSurface`
が両Readerの構造（operatorのinputs・`of each row`・`absent as`・flags、ruleのsubject・
predicate・operator・scope・入力割当て）を比較し、
`TestSubjectBindingLivesInTheEvaluatorNotTheCandidate` がsubject束縛の所在を固定する。
受理・意味解決はこの比較に含めない。Workspace Loaderの`semantic.Validation`変換との比較は
§2.6に分ける。

### 2.3 Markdown定義region（既存Scannerの再利用）

`*.tei.md` は製品の `syntax.ScanTEIMarkdown` と `syntax.MaskMarkdownRegion` で
定義regionだけを取り出し、同じReaderで読む（`markdown.go`）。新しいMarkdown走査器は
作らない。`TestMarkdownDefinitionRegionIsRead` は
`testdata/model-test-cases/workspace/semantic/cases/rules.tei.md` を製品
`syntax.ParseRuleAuthoringMarkdown` と本Surfaceの双方で読み、6 rule／6 operatorのID・
入力名/型・subject・operator・入力割当て（`cutoff: cases.order_line.ordered_on`）を比較する。
`TestMarkdownDefinitionRegionReadsTwoOperators` は contradiction fixture（2 rule／2 operator）。
Fence外の例示表が宣言へ漏れないこと、`tei` regionの無いMarkdownは
`E_MARKDOWN_SCAN` で拒否することも固定した。CLIは `-file` に `.md` を渡すと同じ経路を使う。
### 2.4 例示表をデータとして照合する

`<!-- tei: example of <data> -->` の表を、製品の `syntax.ScanTEIMarkdownDocument` と
`syntax.ParseRuleExampleTable` で読み（`examples.go`）、同じ型付き評価器で期待を再計算する。
新規Markdown表Scannerは作らない。`fixtures/examples/order-examples.tei.md` の3 checks
（satisfied／not-satisfied／空セルundecided）がすべて一致し、`order-examples-wrong.tei.md` は
1件のmismatch（row=1 expected=not-satisfied got=satisfied）、`order-examples-allrows.tei.md` は
`expecting` の全行期待を一致させる。`TestExamplesMatchTheTypedEvaluator`、
`TestExamplesReportAMismatch`、`TestExamplesAllRowsExpectation`、
`TestExampleCellTypeFollowsTheDeclaration` が固定する。Shellの `:check` は
`ok 3 checks`（exit 0）と `mismatch 1 of 1 checks`（exit 1）を実測した。
### 2.5 行スコープ演算（of each row）

`of each row` を持つ入力があるoperatorは関係全体を一度に問う。三値（Yes/No/Maybe）と
`refutes/confirms on some rows`・Coverageの合成を製品 `validationeval/row_scope.go` の
`decideRowScoped` に合わせ、`scopes.go` に実装した。`fixtures/scopes.demo.dsl` と
`expected.scopes.json` の3行集合（complete／complete-ok／partial）で、every/anyの量化、
部分読みの反例確定・witness確定、未読列のUndecidedを照合する。空関係はfoldのidentity
（every＝satisfied、some＝not-satisfied）に従い、`TestRowScopedEmptyRelationUsesTheFoldIdentity`
が固定する。行スコープ規則は`per <relation>`を必須とし（`TestRowScopedRuleWithoutScopeIsRefused`）、
定数束縛は全行に同じ値を書く（`TestRowScopedOperatorAcceptsAConstantBinding`）。`absent as`は
subjectでは宣言、後続入力では規則の割当てに書く（`TestRowScopedAbsentMappingBelongsToTheInput`）。
ReaderはUTF-8 BOMを無視する（`TestReadIgnoresUTF8BOM`）。

集約とグループ化: `sum_at_most`／`count_at_most` は `absent as zero` の明示写像だけを0として数え、
写像のない欠落はundecided。`for each <attribute>` と `group-by` の2表記は同じ宣言へloweringされ
（`TestStructuredGroupByLowersTheSame`）、`expected.groups.json` の4行集合でグループ単位の
反例確定・部分読み・グループキー未読を照合する。全行同一limitの要求は `E_OPERATION`。
Shellの`:show mappings`は明示`map`のalias→canonicalだけを表示する（`TestShellShowsMappings`）。

### 2.6 製品Workspace Loaderとの同値（限定）

`testdata/model-test-cases/` の3 Workspace（`workspace`・`contradiction`・`example-unchecked`）を
製品 `workspace.Load(root)` で読み、`World.Semantics` のnamespaceと、本Surfaceが同じ
rule-authoring Sourceから作る `semantic.Namespace` を比較する。

- `workspace`（namespace `cases`）: 6 operator・6 validationが一致。native `.tei` の
  `validation cases.order_line.quantity_positive` はSource外なので余分として除外し、
  それが唯一の余分であることを確認。
- `contradiction`（namespace `probe`）: money金額と2つの定数範囲。2 operator・2 validationが一致。
- `example-unchecked`（namespace `cases`）: 例示表を伴うSource。1 operator・1 validationが一致。

**subject束縛の所在**も実測で確定した: 製品Loaderは`semantic.Validation.Inputs`に
subjectを含めない。本Surfaceもcandidateでは含めず、評価器用の`RuleDecl.Inputs`にだけ
完全な束縛を保つ（`TestSubjectBindingLivesInTheEvaluatorNotTheCandidate`）。
これは同一Sourceの**候補生成**の同値であり、意味受理・Grant・実Readではない。

### 2.7 製品grammarへの射影（round-trip）

DSL候補を製品Workspaceの本文へ書き戻す: `ProjectNativeTEI` はType・Data・
Attribute・Relationをnative `.tei`、`ProjectMarkdown` はOperator・Ruleを
`tei.authoring/v1` Markdown、`ProjectExamples` は例示表を`tei: example` Markdownで書く。

- `TestFullDslSourceProjectsIntoAProductWorkspace`: `sales.order.dsl`＋`sales.validation.dsl`
  をlowerし、2ファイルを一時Workspaceへ置いて `workspace.Load`。得られる`sales` namespaceの
  Types／Data（属性・Relation・key含む）／Validationsが本Surfaceの候補と一致（順序はIDで正規化）。
  これで `DSL → 候補 → 製品Workspace → 製品Loader` の往復が成立する。
- `TestProjectedSourceIsReadByTheProductLoader`: 製品fixtureから作ったMarkdown射影をnative Dataと
  共に読み、`cases` namespace（native `quantity_positive`を含む全体）が元の製品Loader結果と一致。
- `TestProjectionRoundTripsThroughOurReader` は読み戻し、`TestProjectionRefusesGroupedRule` は
  `for each`規則の`E_PROJECT_GROUPED`拒否を固定する。
- 書き戻せない宣言は拒否する（IDが変わる名前、`on-delete` Relation）。属性のdescription/
  display/value/max-length/immutable/roleはnative射影が書き、
  `TestAttributeModifiersRoundTripThroughTheProductLoader`が製品LoaderとData JSON一致を固定。
- 例示表: `ProjectExamples`で`tei: example`へ書き戻し、製品Workspace→`LoadWorkspace`→
  `:check-examples`で3 checks一致（mismatch fixtureは1件不一致）。全行`expecting`は全行operator
  の規則に限り、1 record規則へ書くと`E_PROJECT_EXAMPLE_EXPECTING`で拒否。
  製品Loaderで読み直したexample roleのsubject/期待も元と同じ（`TestProjectedExamplesKeepTheExampleRole`）。
  行スコープ規則の全行期待は射影・製品Reader受理まで成功するが、製品Loaderが`per`を運ばないため
  再読後の判定は`E_RULE_SCOPE`（`TestProjectExamplesAllRowsForARowScopedRule`、D3ギャップ）。
CLIは `-project`（Markdown）・`-project-native`（native `.tei`）・`-project-examples`（例示表）で本文を出す。

### 2.8 契約と実装の選択（implement）

Operatorの契約と実装の選択を別宣言にした。`implement <operator> use <implementation>` を
宣言し、評価器は選択された実装だけを呼ぶ。

- 選択が無いoperatorは`E_NO_IMPLEMENTATION`（同じ名前の参照実装が存在しても問えない）。
- 別名operatorが汎用実装を選べる（`TestSelectionMapsACustomOperatorToAGenericImplementation`）。
- 選択先が参照実装に無い場合`E_NO_IMPLEMENTATION`、未宣言operatorを指す場合
  `E_IMPLEMENT_OPERATOR`、二重選択は`E_DUPLICATE_IMPLEMENTATION`。
- `:show implementations`が選択と未選択operatorを表示する（`TestShellShowsImplementations`）。
- fixtureの評価対象operatorには`implement`を追加し、選択なしでは評価しないことを固定した。
- 実装名はcanonical IDと違いハイフンを含められる。本Referenceが使う製品由来名
  （`tei.number.non-negative`／`tei.number.within`／`tei.number.every-at-most`／
  `tei.text.non-empty`等）は`validationeval.BuiltinImplementations()`に実在し、
  `TestReferenceImplementationNamesMatchProductBuiltins`が照合する。
- 製品選択Resolverの語彙（`TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE`／`_AMBIGUOUS`）と
  同じ3事実を`TestProductSelectionVocabularyMatchesTheReference`が確認する。Reference固有の
  `tei.number.sum-at-most`等は製品側で`UNAVAILABLE`になる（同じ境界の反対側）。
- 製品Workspace manifestの選択（`Result.OperatorImplementations`）は`implement`宣言として
  representable。`TestManifestSelectionsAreRepresentableInTheDSL`がmanifestの6組とDSLへ
  書き込んだ選択のmapを比較する。選択された実装をプログラムが持たない場合は0行でも（参照は全47出荷builtinを運ぶため、名前は製品にも参照にも無い`tei.example.not-provided`で示す）
  `E_NO_IMPLEMENTATION`（`TestSelectedImplementationTheReferenceDoesNotProvideIsRefusedAtEvaluation`）、
  未宣言operatorへの選択は`E_IMPLEMENT_OPERATOR`。
- 参照実装の集合はReference内で固定であり、選択は受理・実行権限・Provider選択ではない。

### 2.9 Scope（per relation）

規則が読む行の関係を`per <relation>`で明示できる。製品Rule-authoringの接尾辞と構造化
`per`行は同じ宣言へloweringされ（`TestStructuredPerLowersTheSameAsTheSuffix`）、relationの
targetがsubject Dataになる。属性がtargetに属さない場合は拒否、未宣言relationはtargetを
推測せず評価時に`E_RULE_RELATION`（`TestUnknownScopeRelationIsRefused`）。
`TestScopeRelationIsRecordedAndProjected`は射影の`per`を製品`ParseRuleAuthoringFile`が
Scopeとして読むことを確認する。行スコープ演算・`for each`グループ・`per` Scopeは別概念である。

### 2.10 Data item table（tei: data）の読取

製品の`<!-- tei: data <Name> in <namespace> -->`表を`syntax.ParseDataTable`で読み、
`data`形式へ書き直して同じloweringへ通す。新しい表Parserは作らない。
`attribute`/`type`/`required`/`display`/`description`の**5列すべて**を反映し、
`TestDataTableDisplayAndDescriptionAreLowered`がdisplay/descriptionを固定する。
`value`/`max-length`/`immutable`/`role`はData表の列に無くnative `data`宣言の担当。

`TestDataTableSourceLowersToTheSameNamespaceAsTheProductLoader`は同一Sourceを製品
`workspace.Load`でも読み、Data/ValidationsのJSON一致を確認する。同じDataの二重宣言は
`E_DUPLICATE_ID`。Data表はRelationを持たない。
CLI実測: `:show data`が`sales.order_line`の2属性を表示（exit 0）。

### 2.11 製品Workspaceの直接読取（LoadWorkspace）

`LoadWorkspace(root, namespace)` は製品 `workspace.Load` を呼び、`semantic.Namespace`・
manifestの実装選択・`RuleExamples`から読み取り専用ビューを作る。2つ目のParser/Source読取は
追加しない。規則は`semantic.Validation`から再構成し、製品がcandidateに含めないsubject束縛を
第1入力として復元する。

- `example-agreement`（native kindの規則）: `:check-examples`が**ok 4 checks**（CLI実測）。
  `LoadWorkspace`は例示表から`example` roleを、validationから`rule`／`rule-subject` roleを付ける。
- `example-unchecked`（operator実装未選択）: `E_NO_IMPLEMENTATION`で拒否（製品の
  `RULE_EXAMPLE_NOT_CHECKED`と同じ事実）。
- `TestProjectedWorkspaceExamplesAreCheckedByTheShell`: DSL→射影→製品Workspace→
  `LoadWorkspace`→`:check-examples`（ok 2 checks）の完全な往復。
- CLI: `-workspace <dir> -namespace <id>`、Shell `:check-examples`。
- 制約: row-scope規則の`per`scopeは製品`semantic.Validation`にまだ運ばれておらず、
  そのままでは`E_RULE_SCOPE`。Data item table等の他Languageは製品Loaderの担当。

### 2.12 製品CLI `tei dsl`（read-only観測路）

`cmd/tei/cli_dsl.go` が本Surfaceを `tei dsl` として公開する。製品の入力・受理・Provider選択を
追加する経路ではなく、Sourceのlowering／Workspaceの読取／Shell／射影を同一コードで観測する
read-onlyコマンドである。

- `-file`＋`-decide`、`-project`／`-project-native`、`-workspace`＋`-script`（`:check-examples`等）。
- 終了コードはShellと同じ 0/1/2/3。`TestDslCommand*` が not-satisfied=1、射影=0、
  example-agreementの`ok 4 checks`=0、不正引数=2を固定する。
- 製品Binary（`go build ./cmd/tei`）でも同結果を実測:
  `tei dsl -file fixtures/sales.demo.dsl -rows rows.json -decide ...` → not-satisfied / exit 1、
  `tei dsl -workspace ...example-agreement -namespace cases`＋`:check-examples` → ok 4 checks / exit 0。
- `tei commands`のdiscovery catalogueには含めない（selected read-only台帳とは別）。
  `TestDslIsAdvertisedButOutsideTheDiscoveryCatalogue`がusage line掲載とcatalogue不在を固定。
  受理・Grant・Provider・Artifact・Stage1→Stage2へは接続しない。
- catalogue掲載・`.dsl`の製品Source化・`per`運搬・Data表拡張の選択肢と受入条件は
  [`plan/design/DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md`](../../design/DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md)
  に判断材料として整理した（採用ではない）。

### 2.13 別Domainでの表現

`fixtures/members.demo.dsl`（会員・所属）は、salesと同じdata/relation/operator/ruleの
Carrierだけで、`relation-unique` と text 型operator `club.non_empty` を表す。
`fixtures/expected.members.json` は手書き期待で、2規則とも not-satisfied
（member_id重複、name空文字）。`null` は欠落として `value-absent`、空文字は値として
counterexampleにする。`TestDecideSecondDomainMatchesIndependentExpected` が照合する。

### 2.14 独立Expected

`fixtures/rows.json` の三行（quantity 3/7/-5、line_number 1/2/2、unit_price 100/0/null）から、
`fixtures/expected.json` を実装出力ではなく手で書いた。`TestDecideMatchesIndependentExpected`
と`TestShellScriptTranscript`が、その期待と実装の判定JSONを照合する。

### 2.15 CLI（read-only）

```bash
go build -o .scratch/dslshell.exe ./reference/tei-dsl-surface/cmd/tei-dsl-shell
cd reference/tei-dsl-surface
../../.scratch/dslshell.exe -file fixtures/sales.demo.dsl \
  -rows fixtures/rows.json -decide sales.order_line.quantity_positive
# => not-satisfied counterexample-at-row-3 complete / exit 1

../../.scratch/dslshell.exe -file fixtures/sales.within.dsl \
  -rows fixtures/rows.json -decide sales.order_line.quantity_in_range
# => not-satisfied counterexample-at-row-3 complete / exit 1

../../.scratch/dslshell.exe -file fixtures/sales.partial.dsl \
  -rows fixtures/rows.partial.json -decide sales.order_line.quantity_positive
# => undecided counterexample-in-partial-read-at-row-2 partial / exit 2

../../.scratch/dslshell.exe -file fixtures/sales.partial.dsl \
  -rows fixtures/rows.partial.json -decide sales.order_line.quantity_in_range
# => not-satisfied counterexample-at-row-2 partial / exit 1（refutes on some rows）

../../.scratch/dslshell.exe -file fixtures/stock.demo.dsl \
  -rows fixtures/rows.stock.satisfied.json -decide stock.stock_item.on_hand_at_most
# => satisfied all-rows-hold complete / exit 0（nullはabsent as zeroで0）

# PowerShell: ':show rules' | ..\..\.scratch\dslshell.exe -file ..\..\testdata\model-test-cases\workspace\semantic\cases\rules.tei.md
# => Markdown定義regionから6 ruleを表示 / exit 0

':check fixtures/examples/order-examples.tei.md' | ../../.scratch/dslshell.exe \
  -file fixtures/examples/order-examples.tei.md
# => ok 3 checks / exit 0

':check fixtures/examples/order-examples-wrong.tei.md' | ../../.scratch/dslshell.exe \
  -file fixtures/examples/order-examples-wrong.tei.md
# => mismatch rule=sales.order_line.quantity_positive row=1 expected=not-satisfied got=satisfied reason=all-rows-hold
#    mismatch 1 of 1 checks / exit 1

../../.scratch/dslshell.exe -file fixtures/scopes.demo.dsl \
  -rows fixtures/rows.scopes.json -decide sales.order_line.quantities_at_most
# => not-satisfied counterexample-in-rows complete / exit 1

../../.scratch/dslshell.exe -file fixtures/scopes.demo.dsl \
  -rows fixtures/rows.scopes.json -decide sales.order_line.keys_some_same
# => satisfied witness-in-rows complete / exit 0

../../.scratch/dslshell.exe -file fixtures/scopes.demo.dsl \
  -rows fixtures/rows.scopes.partial.json -decide sales.order_line.keys_same
# => undecided rows-partially-read partial / exit 2

../../.scratch/dslshell.exe -file fixtures/aggregates.demo.dsl \
  -rows fixtures/rows.aggregates.json -decide sales.order_line.total_at_most
# => satisfied rows-hold complete / exit 0（nullはabsent as zeroで0）

../../.scratch/dslshell.exe -file fixtures/aggregates.demo.dsl \
  -rows fixtures/rows.aggregates.over.json -decide sales.order_line.total_at_most
# => not-satisfied counterexample-in-rows complete / exit 1

../../.scratch/dslshell.exe -file fixtures/aggregates.demo.dsl \
  -rows fixtures/rows.aggregates.partial.json -decide sales.order_line.count_at_most
# => undecided rows-partially-read partial / exit 2

../../.scratch/dslshell.exe -file fixtures/groups.demo.dsl \
  -rows fixtures/rows.groups.over.json -decide sales.order_line.total_at_most
# => not-satisfied counterexample-in-rows complete / exit 1

../../.scratch/dslshell.exe -file fixtures/groups.demo.dsl \
  -rows fixtures/rows.groups.partial.json -decide sales.order_line.count_at_most
# => undecided rows-partially-read partial / exit 2

../../.scratch/dslshell.exe -file fixtures/aggregates2.demo.dsl \
  -rows fixtures/rows.aggregates2.over.json -decide sales.order_line.mean_at_most
# => not-satisfied counterexample-in-rows complete / exit 1

../../.scratch/dslshell.exe -file fixtures/aggregates2.demo.dsl \
  -rows fixtures/rows.aggregates2.null.json -decide sales.order_line.min_at_least
# => undecided value-absent-at-row-3 partial / exit 2

../../.scratch/dslshell.exe -file fixtures/aggregates2.demo.dsl \
  -rows fixtures/rows.aggregates2.json -decide sales.order_line.distinct_at_most
# => satisfied rows-hold complete / exit 0

# PowerShell session（-scriptなし）:
# @(':rows fixtures/rows.json',':decide sales.order_line.quantity_positive',':quit') |
#   ..\..\.scratch\dslshell.exe -file fixtures/sales.demo.dsl
# => loaded 1 row set(s) / 判定JSON / bye / exit 1
# @(':explode',':show data') | ..\..\.scratch\dslshell.exe -file fixtures/sales.demo.dsl
# => error: unknown shell command ":explode" のあと data 行を表示 / exit 3

../../.scratch/dslshell.exe -file fixtures/sales.validation.dsl -project
# => namespace sales と3 ruleのtei.authoring/v1本文 / exit 0

../../.scratch/dslshell.exe -file fixtures/sales.order.dsl -project-native
# => namespace sales + 3 type + data Order/OrderLineのnative .tei / exit 0

# PowerShell: ':show implementations' | ..\..\.scratch\dslshell.exe -file fixtures/sales.demo.dsl
# => implement sales.non_negative use tei.number.non-negative / exit 0

':check-examples' | ./.scratch/dslshell.exe -workspace testdata/model-test-cases/example-agreement -namespace cases
# => ok 4 checks / exit 0

':check-examples' | ./.scratch/dslshell.exe -workspace testdata/model-test-cases/example-unchecked -namespace cases
# => error: E_EXAMPLE_DECIDE: E_NO_IMPLEMENTATION ... / exit 3

':show data' | ./.scratch/dslshell.exe -file reference/tei-dsl-surface/fixtures/data-table.tei.md
# => data sales.order_line symbol=OrderLine attributes=... / exit 0
# 製品CLI（Build済み .scratch/tei.exe）:
# ./.scratch/tei.exe dsl -file reference/tei-dsl-surface/fixtures/sales.demo.dsl \
#   -rows reference/tei-dsl-surface/fixtures/rows.json -decide sales.order_line.quantity_positive
# => not-satisfied counterexample-at-row-3 complete / exit 1
# ':check-examples' | ./.scratch/tei.exe dsl -workspace testdata/model-test-cases/example-agreement -namespace cases
# => ok 4 checks / exit 0
# ./.scratch/tei.exe dsl -file .../sales.demo.dsl -rows .../rows.json -decide sales.order_line.quantity_positive -json`n# => {"rule":"sales.order_line.quantity_positive","state":"not-satisfied",...} / exit 1`n# ./.scratch/tei.exe dsl -file reference/tei-dsl-surface/fixtures/sales.order.dsl -project-native
# => namespace sales ... / exit 0
# ':why sales.order_line.quantities_at_most' | ./.scratch/tei.exe dsl -file .../scopes.demo.dsl
# => operator=tei.number.every_at_most implementation=tei.number.every-at-most scope=sales.order.lines / exit 0
# standalone: ./.scratch/dslshell.exe -file reference/tei-dsl-surface/fixtures/sales.demo.dsl -rows reference/tei-dsl-surface/fixtures/rows.json -decide sales.order_line.quantity_positive -json`n# => {"rule":...,"state":"not-satisfied",...} / exit 1`n# standalone: ./.scratch/dslshell.exe -file reference/tei-dsl-surface/fixtures/examples/order-examples.tei.md -project-examples`n# => <!-- tei: example of sales.order_line --> ... / exit 0`n# product:   ./.scratch/tei.exe dsl -file reference/tei-dsl-surface/fixtures/examples/order-examples.tei.md -project-examples
# => <!-- tei: example of sales.order_line --> ... / exit 0
# ':check-examples' | ./.scratch/tei.exe dsl -file reference/tei-dsl-surface/fixtures/examples/order-examples.tei.md
# => ok 3 checks / exit 0（file sourceでも例示表をAttach）
```

`go run` は子プロセスの終了コードをそのまま返さない（この環境ではundecidedも1になった）ため、
終了コードの証拠はBuild済みBinaryで取得した。`-script` 内のrowsパスはカレントディレクトリ
基準であり、この実行は `reference/tei-dsl-surface` で行った。`tei dsl`は製品Binaryの
read-only観測路であり、受理・Grant・Provider選択へは接続しない。

### 2.16 静的検査と参照パッケージ全体

```bash
gofmt -l reference/tei-dsl-surface cmd/tei   # 出力なし
go vet ./reference/tei-dsl-surface/... ./cmd/tei
go test ./reference/... -count=1 -timeout 20m   # exit 0（既存referenceパッケージを含む）
go test ./cmd/tei -run 'TestDslCommand|TestAcceptedCommandsMatchDispatch|TestSharedFlagNamesFollowTheDispatchTable|TestCommandCatalogReadOnlyDiscovery' -count=1  # ok
go build ./cmd/tei                           # 成功（Build済みBinaryでtei dslを実測）
```

**上流build failureの修復（#8748）**: `#8693`のcoverage型移行で消えた`HeaderDetailCoverage.Coverage`を、`origin/main` `50922954a`の#8748が復元した（complete/partial/unestablishedの分類を含む）。本branchはrebase時に同等のローカルfixをskipし、重複を残さない。`go build ./cmd/tei`成功、`go test ./cmd/tei -run 'TestDsl|TestAcceptedCommandsMatchDispatch|TestSharedFlagNamesFollowTheDispatchTable|TestCommandCatalogReadOnlyDiscovery'` PASS、`go test ./internal/driver ./internal/targetgen` PASS。`cmd/tei`の`TestDslDecideJSONStaysBareUntilD1`はD1案のenvelopeが未実装であることを固定する。\n`cmd/tei`全件は既存suiteの負荷依存timeoutで**NOT COMPLETED**（`-short`は1200秒でtimeout、環境依存FAILは既知）。
`go test ./reference/...` の既定timeout（パッケージ10分）では、負荷時に既存
`tei/reference/tei-md-graph-reader`が**10分timeoutでFAIL**した。同package単独では35秒でPASSし、
`-timeout 20m`の全体実行もexit 0だった。これは本Surfaceの変更に起因しない既存packageの
負荷依存挙動として記録する。

`cmd/tei`の**全件**は既定10分timeoutで終わらず（NOT COMPLETED）、`-short`でも791秒後に
環境依存の失敗（例: 外部ツールの`FileNotFoundError`、grant宣言の警告）を含んでFAILした。
**clean baseでの比較**: 今回の変更を含まない`origin/main` `c9b69bffa9`のworktreeでも
`go test ./cmd/tei -short` が515秒後に同じ症状（`FileNotFoundError`・grant警告）でFAILした。
したがって全件FAILは今回の`tei dsl`追加に起因しない（**既存の環境依存**）。今回追加した
`TestDslCommand*`と契約試験はPASS。`tei/reference/tei-dsl-surface`は約2.0s。

### 2.17 射影Workspaceの製品validate通過（項目4進展）

```bash
./.scratch/tei.exe validate -workspace reference/tei-dsl-surface/fixtures/workspace-one-concept
# => ok / exit 0
```

製品`tei validate`経路が射影one-concept Workspaceで2つの実バグを検出し、修正した:
1. relation keyの裸local symbol（`key line_id -> id`）が未修飾で保存され、製品が
   UNKNOWN_SEMANTIC_RELATION_KEY_SOURCE/TARGET_ATTRIBUTEで拒否。`lowerRelation`へ
   `keyEndpoint`修飾を追加（sourceは所属Data、targetはtarget Dataで修飾）。
2. key両端の型不一致（std.integer→demo.code）を製品がSEMANTIC_RELATION_KEY_TYPE_MISMATCHで
   拒否。fixtureの`Line.line_id`を`demo.code`に揃えた。
回帰は`TestOneConceptRelationKeysAreCanonical`・`TestOneConceptKeyEndpointsShareType`が固定。製品suite側でも`cmd/tei`の`TestProjectedOneConceptWorkspaceValidates`が`validateWorkspace`でexit 0を、`TestDslWorkspaceDecidesProjectedOneConcept`が`tei dsl -workspace`で`satisfied`/exit 0を、`TestDslProjectNativeIsReadableByTheProductParser`が`-project-native`の印字を製品Parserが読めデータ2件（demo.line/demo.ticket）を含むことを固定し、製品の受理・観測路変更を製品自身のsuiteで検知する。

### 2.18 cmd/tei完走手順と負荷依存timeoutの切り分け（項目5）

`cmd/tei`は1956個のtest関数を持ち、実DB・プロセス起動・browserを伴う。全件の完走は
環境と負荷に依存するため、**確実に完走する必須PASSコア**と**全件実行の手順**を分けて記録する。

**必須PASSコア（本Surfaceの契約・確実に完走）**:
```bash
go test ./cmd/tei -run 'TestDsl|TestAcceptedCommandsMatchDispatch|TestSharedFlagNamesFollowTheDispatchTable|TestCommandCatalogReadOnlyDiscovery' -count=1
# => ok tei/cmd/tei 0.682s（実行）。初回compile込みで約32s。
```
このコアはDB・プロセス起動を伴わず、本SurfaceのCLI契約（read-only観測路・exit code・
catalogue境界・flag契約）を固定する。毎ラウンドの検証はこのコアを必須PASSとする。

**全件実行の手順（環境依存・NOT COMPLETEDを成功としない）**:
```bash
go test ./cmd/tei -count=1 -timeout 25m
```
- 既定のper-package timeout（10m）は負荷依存で、`tei-md-graph-reader`等が10mでFAILした
  観測がある（単独では35sでPASS。本Surface変更に起因しない）。全件は`-timeout 25m`以上を要する。
- `-short`でも1200sでtimeoutし、環境依存の失敗（外部ツール`FileNotFoundError`・grant宣言警告）
  を含む。これらはclean base（`origin/main`）でも再現する既存の環境依存失敗であり、
  本Surfaceの変更に起因しない（Round 92/106で切り分け済み）。
- 実PostgreSQL試験はDSNゲートで、DSN無しではSKIPする（`docs/postgres-local-suites.md`）。
  実DB完走は使い捨てDB・DSN・必須PASS名指しに従う。
- **全件実測（2026-12-14、base `4db6fe144b`）**: `go test ./cmd/tei -count=1 -timeout 25m`は
  **814.756sで実行完走**（timeoutではない）したが**FAIL**。失敗は環境依存:
  `graph_real_workspace_screen_test.go:216`の実browser検査が`placement-browser.py`の
  subprocessで`FileNotFoundError: [WinError 2]`（renderer/browserツールチェーン不在）、
  および`-grant-declaration`不在の警告（`TestIssueGrant*`）。これらはclean baseでも再現する
  既存の環境依存失敗で、本Surfaceの変更に起因しない。**実行は完走するがPASSは環境ゲート**
  （browserツールチェーン・grant宣言・実DB DSN）であり、本環境では全件PASSを主張しない。
  確実に緑なのは上記の必須PASSコアである。

### 2.19 一概念デモのEnd-to-End再検証（2026-12-14、base `918470bcfa`で再確認）

少数の基本概念（type values・マクロ生成Data・Relation・Operator選択・Rule）を1つのSourceで
表し、同じtyped rowsで判定する一概念デモを、製品CLIとstandaloneの両経路で再実測した:

```bash
tei validate -workspace fixtures/workspace-one-concept            # => ok / exit 0
tei dsl -file fixtures/one-concept.dsl -rows fixtures/one-concept.rows.json -decide demo.pair.qty_positive -json
# => {"rule":"demo.pair.qty_positive","state":"satisfied","reason":"all-rows-hold","coverage":"complete"} / exit 0
tei dsl -workspace fixtures/workspace-one-concept -namespace demo -rows ... -script fixtures/one-concept.script
# => satisfied＋sha256:... target=all / exit 0
tei-dsl-shell -file fixtures/one-concept.dsl -rows fixtures/one-concept.rows.json -decide demo.pair.qty_positive
# => satisfied all-rows-hold complete / exit 0
tei-dsl-shell -file fixtures/one-concept.dsl -script <:rows-csv demo.pair fixtures/one-concept.rows.csv + :decide>
# => satisfied / exit 0（CSV経路）
```

JSON行・CSV行の両方で同じ`satisfied`。製品validate・製品CLI観測路・standaloneが同じ意味を返す。
注: `-rows`フラグはJSON専用（CSVはShellの`:rows-csv`で読む）。BOM付きscriptの先頭行は
`only :commands are accepted`で拒否される（Shellの厳格なコマンド受理は正しい挙動）。


### 2.20 全fixtureの製品validate（横断）

`TestEveryReferenceFixtureProjectsToAValidWorkspace`（cmd/tei）は`fixtures/*.dsl`の全件を
ReferenceのProject*でnative＋authoringへ射影し、製品`validateWorkspace`へ渡す。
**妥当するfixture**はexit 0を要求し、**境界として拒否されるfixture**は拒否理由の文字列を
要求する（黙ってskipしない）。実測の内訳:

| 拒否理由（製品） | fixture | 意味 |
| --- | --- | --- |
| `E_PROJECT_GROUPED` | groups | `for each`は製品rule-authoringにscopeが無い |
| `TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE` | concepts/musubi/stock | 参照固有またはfixture固有の実装名を製品が運ばない |
| `must belong to the declared namespace` | aggregates/aggregates2/scopes | `tei.*`operator宣言を`sales`source内に置く形を製品が拒否 |
| `declares no rule` | csv/sales.order | 製品rule-authoringはrule1件以上を要求 |
| `refutes on some rows` | sales.partial/product.rules | 製品はall-row入力を要求。**参照はper-recordでも許す**（意味差・要判断） |
| `UNKNOWN_SEMANTIC_VALIDATION_ATTRIBUTE` | sales.validation | rules-only fixtureが自sourceの属性/関係を宣言しない |

これらは**製品側の境界**として記録する。うち2件は意味判断を要する: (a) `refutes on some rows`の
適用範囲（参照がper-recordで許す点）、(b) `tei.*`namespace operator宣言を参照が許す点。
どちらも製品の規則に参照を合わせるか、参照の範囲として明示するかをOwner判断に置く（先取りしない）。

### 2.21 AEL check（2026-12-15、AGENTS.md更新に従う）

`go run ./cmd/tei ael check -root . -format text` を変更後に実行した。
結果: `packages=595 components=5 rules=11 findings=0 errors=0 warnings=0`、
`scope: roots=cmd,core,internal,plugins,tools files=6265 build-tagged-skipped=88 nested-modules=2`、
`status: clean`（exit 0）。宣言は`ael/tei.ael.json`。
本Surfaceの追加（`reference/tei-dsl-surface`・`cmd/tei/cli_dsl*.go`）はAELの構成・依存・規約・制約に反しない。


### 2.22 差分ゼロ確認の1コマンド（2026-12-15 実測）

同じworktreeで次を順に実行する（1つのコマンド列として流せる）。結果はこの記録の数値と一致すること。

```powershell
git fetch origin main --quiet
git rebase origin/main
go build ./cmd/tei
go run ./cmd/tei ael check -root . -format text
go test ./reference/tei-dsl-surface/... -count=1
go test ./cmd/tei -run "TestDsl|TestEveryReferenceFixture" -count=1
go test ./reference/... -count=1 -timeout 25m
go test ./tools/repository-plan-check -count=1
git status -sb
```

実測（2026-12-15、定期再測定を含む）: rebase=up-to-date、build=exit 0、AEL=`status: clean`、
reference=`ok tei/reference/tei-dsl-surface`、cmd横断=`ok tei/cmd/tei`、全体reference=**exit 0**、
repository-plan-check=**exit 0**（計画索引・節の索引・相対リンク・plan到達性を含む）、
`git status -sb`はクリーン。**注**: この環境では`pwsh`を子プロセスとして起動できないため、
上記は1つのシェル内で順に実行し、各段のexitと最終行を読む（スクリプトファイルは残さない）。
### 2.23 リポジトリ索引と計画整合（2026-12-15 実測）

`go test ./tools/repository-plan-check -count=1` を実行し、本worktreeの文書追加が計画整合ガードに違反していた点を修正した。

- 違反（修正前）: `plan/design/README.md`が本Surfaceの設計文書5件を未掲載、
  `plan/evidence/README.md`が`P0_4_DSL_SURFACE_2026-13-13`ディレクトリを未掲載、
  `reference/README.md`が`tei-dsl-surface/`を未掲載、`reference/tei-dsl-surface/README.md`が
  節の索引（32節）を持たず、evidence内の相対リンク`../design/...`が存在しなかった。
- 修正: 5文書+evidenceディレクトリ+referenceサブディレクトリを各索引へ登録、READMEに節の索引を追加、
  相対リンクを`../../design/...`へ修正。
- 再実行: `go test ./tools/repository-plan-check -count=1` は**exit 0**（68秒）。
- **注**: `go run ./tools/repository-workspace-layout`は本worktreeに存在せず**NOT RUN**
  （AGENTS.mdが参照するツールが上流にまだ無い）。
### 2.24 `tei view` の実行境界（2026-12-15 実測）

NOWの到達点（ステップ1・5）が本worktreeで閉じられるかを測るため、射影した
`fixtures/workspace-one-concept`に`tei view`を実行した。

- `tei view -workspace <fixture>` → `{"schemaVersion":"tei.cli.view/v0","ok":false,"error":{"code":"INVALID_ARGUMENT","message":"view requires -workspace and -application"}}`（exit 2）。
- `tei view -workspace <fixture> -application demo` → `{"code":"VIEW_FAILED","message":"application demoがありません"}`（exit 1）。
  射影WorkspaceはSemantic（Data/型/規則）までを持ち、**Application宣言を持たない**ため。
- 結論: ステップ1（実DB読取）・ステップ5（生成Web）は、**Application/Query/DBの宣言と環境**が前提であり、
  本worktreeの射影だけでは実行できない（**NOT RUN**）。本Surfaceが閉じられるのはステップ4
  （`tei validate`が通る）までである。
### 2.25 NOWステップ2相当（行ごとの三値判定）の実演範囲（2026-12-15 実測）

製品のNOWステップ2は「製品経路で行ごとの答えを出す」ことを指すが、本worktreeで実演できるのは
**参照CLI `tei dsl` の観測路**である（射影Workspaceと`.dsl` Sourceの両方）。実測:

```powershell
tei dsl -workspace reference/tei-dsl-surface/fixtures/workspace-one-concept `
        -namespace demo -rows .../one-concept.rows.json -decide demo.pair.qty_positive -json
# {"rule":"demo.pair.qty_positive","state":"satisfied","reason":"all-rows-hold","coverage":"complete"} exit 0

tei dsl -file reference/tei-dsl-surface/fixtures/concepts.demo.dsl `
        -rows .../rows.concepts.json -decide demo.item.qty_at_most -json
# {"rule":"demo.item.qty_at_most","state":"not-satisfied","reason":"counterexample-in-rows","coverage":"complete"} exit 1
```

- 1本目は**射影Workspace**（製品`workspace.Load`経由）から`all-rows-hold`、2本目は`.dsl`から
  `counterexample-in-rows`（not-satisfiedのexit 1は判定の偽であり失敗ではない）。
- **限界**: 製品のNOWステップ2が要求する「実DBの行・Application・画面」ではない。本Surfaceが示すのは
  **三値判定の意味と規則の答え**までで、製品経路の受理・行読取はNOT RUN。
### 2.26 NOWステップ3相当（規則＋例）の実演範囲（2026-12-15 実測）

`tei dsl -file fixtures/sales.demo.dsl -script <script>` のShell`:check`で、例示表を製品例示パーサで読み
期待を照合した。実測（スクリプトは同じ2行を順に実行）:

```text
:check .../order-examples.tei.md        -> ok 3 checks
:check .../order-examples-wrong.tei.md  -> mismatch rule=sales.order_line.quantity_positive row=1 expected=not-satisfied got=satisfied reason=all-rows-hold
                                           mismatch 1 of 1 checks
```
最終exitは**1**（2行目の照合不一致をShell`:check`がfalseとして返すため。行ごとの結果は上記のとおり）。

- 期待を**実装と独立に手で決めた表**（`order-examples.tei.md`）は3件一致、**反転させた表**は
  1件目で食い違いを名指しする。これは製品の`RULE_EXAMPLE_MISMATCH`（警告・exit code不変）に近いが、
  本Shellの`:check`は**false（exit 1）**を返す点が異なる（意味の受理・Owner判断ではない）。
- **限界**: 製品経路の例示表受理（`tei validate`内の例照合）とは別。本worktreeは参照側の照合まで実演できる。
### 2.27 語彙ドリフト検知の演習（2026-12-15 実測）

drift guardの分類ロジックを`vocabularyProblems`へ切り出し、**実registryを触らずに検知が発火すること**を
確認した（`TestVocabularyDriftDetectionFires`）。

- 架空の未分類builtin `tei.example.new-builtin` → `unclassified`に載る（ガードがFAILする条件）。
- carriedなのにnot-carriedに載る`tei.example.carried` → `stale`に載る。
- 正しく分類された集合 → 問題0。

この演習が無いと「検知するはず」という主張だけが残る。実registry側は`TestProductBuiltinVocabularyIsClassified`が
全47名の分類を検査する（現在 carried47 / not-carried0。not-carried表は将来の範囲判断の置き場として空で残す）。

### 2.28 記録ガードの検知演習（2026-12-15 実測）

索引ガードとPASS数ガードも、**合成入力で実際に失敗検知できる**ことを確かめた。

- `decisionIndexProblems`を切り出し、`TestDecisionIndexProblemsFires`が
  「節だけで索引行が無い」「索引行だけで節が無い」をそれぞれ報告し、一致した入力は問題0を返すことを固定。
- `passCountsAgree`を切り出し、`TestPassCountMismatchFires`が同数を受理し、**古い数（396 vs 395）を拒否**することを固定。
  実記録側は`TestPassCountIsConsistentAcrossRecords`が同じ比較関数で4文書を突き合わせる。
この演習が無いと、ガードは「あるはず」という主張に留まる。

### 2.29 A4（実演維持）の検知演習（2026-12-15 実測）

射影Workspaceのvalidateが通ることは、**壊れた射影を拒否できる**ことを示して初めて証拠になる。
`TestProjectedWorkspaceValidationRefusesABrokenProjection`（cmd/tei）が、同じfixtureの属性型を
`demo.code`から`std.unknown`へ置き換えた射影を作り、製品`validateWorkspace`が
**exit非0**かつ`UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE`を名指すことを固定する。

- 正例（`TestProjectedOneConceptWorkspaceValidates`）と負例（本テスト）が対で、受理経路が生きていることを示す。
- 同様の演習は語彙ドリフト（§2.27）と記録ガード（§2.28）にもある。

### 2.30 境界観測とMusubi G-1（2026-12-15 実測）

**製品射影可能性の境界（観測）**: `ProjectabilityBoundaries`は、参照が受理し製品が拒否する宣言を列挙する
（意味は変えない読み取り専用の観測）。

- `fixtures/sales.partial.dsl` → `E_PRODUCT_RULE_ROW_FLAG`（`refutes on some rows`だが全行読み入力なし）。
- `fixtures/aggregates.demo.dsl` → `E_PRODUCT_NAMESPACE`（`tei.*`operator宣言がsource namespace外）。
- `fixtures/concepts.demo.dsl` → **0件**。
- Shell`:check-projectability`（`sales.partial`）→ `product boundary E_PRODUCT_RULE_ROW_FLAG: …`を出力し`ShellFalse`。
  固定: `TestProjectabilityBoundariesAreReported`・`TestCleanSourceHasNoProjectabilityBoundary`・
  `TestShellReportsProjectabilityBoundary`。

**Musubi G-1（暗黙null除外 vs 明示Policy）**: `fixtures/musubi.example.dsl`＋`rows.musubi.json`＋
`expected.musubi.json`が、同じnull行を含む1 Relationで次を対比する。

- `sum_at_most`（`absent as zero`）: 3+5+0=8 ≤ 8 → **satisfied / rows-hold / complete**。
- `mean_at_most`（写像なし）: **undecided / value-absent-at-row-3 / partial**（nullを勝手に除外しない）。
- `distinct_at_most`・`every-non-empty` も同時に成立。
  固定: `TestMusubiExampleFromFixtures`・`TestMusubiNullExclusionRequiresExplicitPolicy`。
なおMusubi側仕様はAUTHOR-REPORTED（比較材料）であり、独立検証ではない。

### 2.31 `tei dsl -check-projectability`（2026-12-15 実測）

`:check-projectability`（Shell）をCLIからも非対話で使えるようにした。射影可能性の境界を列挙し、
境界があれば`product boundary <code>: …`を出力して**exit 1**、無ければ`ok projectability`で**exit 0**。

```powershell
tei dsl -file fixtures/concepts.demo.dsl -check-projectability        # ok projectability / exit 0
tei dsl -file fixtures/sales.partial.dsl -check-projectability        # product boundary E_PRODUCT_RULE_ROW_FLAG: … / exit 1
```

- 固定: `TestDslCheckProjectabilityFromTheCLI`（2例）・`TestDslUsageListsTheProjectabilityFlag`（usageにflag名）。
- 意味は変えない**観測**であり、D5/D6の判断材料を非対話で得るための入口。判断は先取りしない。
### 2.32 D2/D3の判断前確認（2026-12-15 実測）

**D2（`.dsl`は製品Sourceになるか）**: `.dsl`だけを`semantic/`へ置いた一時Workspaceで
`tei validate -workspace <dir>`を実行すると、
`warning WORKSPACE_DECLARES_NO_MODEL_ELEMENTS: Workspace declares no model elements; only the standard semantic prelude is loaded`
と**exit 0**（ok）。つまり製品は`.dsl`を**読まず**、モデル無しとして通す（拒否ではない）。D2の判断は
「読まない入力種別を追加するか」である。

**D3（`per`の運搬）**: `tei dsl -file fixtures/concepts.demo.dsl -project`の印字には
`per demo.order.items`が**そのまま残る**。一方、製品`LoadWorkspace`で投射を再読すると
`ScopeRelation`は空のままで、`CheckExamples`は`E_RULE_SCOPE`を返す
（`TestProjectExamplesAllRowsForARowScopedRule`）。したがってD3の差は**構文受理の差ではなく
意味への運搬の差**である: 製品authoringは`per`の綴りを受けても`semantic.Validation`へscopeを
運ばない。この区別をD3の判断材料へ追記した。
### 2.33 D1/D4/D7の判断前確認（2026-12-15 実測）

**D1（catalogue掲載）**: `tei commands`の出力に`dsl`は**無い**（検索0件）。掲載の有無はこのコマンドで直接確かめられる。

**D4（Data表の列）**: 製品`ParseDataTable`は**5列**（attribute/type/required/display/description）を読み、
`<!-- tei: data Ticket in demo -->`の5列表で
`attr demo.ticket.code type=std.text required=true display="コード" description="チケット番号"`を返す。
本Referenceも同じ表からnative属性宣言へdescription/display/requiredを写す
（`fixtures/data-table-columns.tei.md`・`TestDataTableColumnsFixtureProjectsFiveColumns`）。
列外（例`value`）は製品Parserが
`unknown column "value"; a Data item table has the columns attribute, type, required, display, description`
で拒否する。Relationとvalue/max-length/immutable/roleは**どちらの表にも列が無い**。

**D7（例示表の照合）**: `tei dsl -file fixtures/sales.demo.dsl -script <script>`の`:check`が、
独立に手書きした表を`ok 3 checks`、反転表を`mismatch … expected=not-satisfied got=satisfied`で返す
（§2.26の再掲。契約例vs実装の照合は未実装）。

**D1/D4/D7の確認コマンド**: `tei commands`／`tei dsl -file fixtures/data-table-columns.tei.md -project-native`／
`tei dsl -file fixtures/sales.demo.dsl -script <:checkを含むscript>`。
### 2.34 単一Markdownホームページと製品の著者Source分割（2026-12-15 実測）

`fixtures/integration.tei.md`は**1つのMarkdown**に、`tei`フェンスの定義（namespace/type/2 Data/Relation/
operator＋implement/rule）と、例示表（mark＋表）を同居させたもの。

- **参照**: `LowerMarkdown`が全部を読む（type1・data2・operator1・implementation1・rule1・example1）。
  typed rowsで`demo.item.qty_at_most`は**satisfied / all-rows-hold**、`CheckExamples`も**ok**、
  `ProjectNativeTEI`も成功（`TestSingleMarkdownHomePageCarriesTheWholeSource`）。
- **製品**: 同じファイルを`semantic/demo/home.tei.md`に置くと`tei validate`は**exit 1**で拒否する:
  `"type" starts a semantic type, which cannot be declared in a rule authoring source;
   declare it under semantic/<namespace>, for example <namespace>/<name>.tei`
  （`TestSingleMarkdownHomePageIsARefusedProductLayout`）。
- **境界**: 製品のauthoring Sourceは**`.tei`＝意味宣言**、**`semantic/*.tei.md`＝規則専用**に分かれており、
  定義と規則を1 Markdownへ同居させる形は製品では表現できない。参照の単一ページは**参照側の拡張**であり、
  D2の判断材料（製品入口のSource種別）を補強する。
### 2.35 配置非依存と射影の実バグ修正（2026-12-15 実測）

同じSourceを**2つの配置**で表し、同じ判定になることを固定した。

- 単一ページ: `fixtures/integration.tei.md`（定義＋規則＋**行ごとの例**）を`LowerMarkdown`で読む。
- 製品配置: 同じSourceを`ProjectNativeTEI`／`ProjectMarkdown`／`ProjectExamples`で
  `definitions.tei`＋`rules.tei.md`へ射影し、製品`LoadWorkspace`で再読する。
- 両配置で`demo.item.qty_at_most`が**satisfied / all-rows-hold**で一致し、規則のid・operator idも一致
  （`TestBothPlacementsDecideTheSameRule`）。

**この突合が実バグを検出した**: 射影はper-record operatorの規則にも` per <relation>`を書いており、
製品`LoadWorkspace`が`operator accepts no scope, but "demo.order.items" was authored`で拒否した。
修正: `ProjectMarkdown`は**全行読み入力を持つoperatorにだけ`per`を書く**（per-record規則はレコード単位で
決まり、scopeを落としても答えが変わらない。行スコープの運搬ギャップはD3のまま）。
修正後、`TestProjectExamplesAllRowsForARowScopedRule`（row-scopedでは`per`を書く）と本テストが両立する。
### 2.36 例示表の配置非依存（2026-12-15 実測）

単一ページの例示表（行ごとの規則列）と、製品分割配置へ射影した`ProjectExamples`の表が、
**同じ期待・同じ照合結果**になることを固定した（`TestBothPlacementsCheckTheSameExamples`）。

- 単一ページ: `CheckExamples`が `checks>0 / mismatches=0`。
- 分割配置: 製品`LoadWorkspace`で例示表を再読し、`checks`が同一・`mismatches=0`。
これで「定義・規則・例」の3種が**両配置で同じ意味**になる（配置は表層であり意味は1つ）。

### 2.37 例示表の往復一致（2026-12-15 実測）

参照の例示表を`ProjectExamples`で製品Markdown形へ射影し、`ReadExamples`で読み戻すと、
**Data・item見出し・行セル・期待（規則・行・答え）が同一**であることを固定した
（`TestProjectedExamplesReadBackIdentically`）。これで例示表も**片方向の写しではなく往復で同じ意味**になる。

### 2.38 マクロ生成Data・型valuesも配置非依存（2026-12-15 実測）

単一ページ`fixtures/integration.tei.md`に**マクロ**（`defline Extra`）と**型values**（`demo.grade` A/B）を加え、
両配置で同じ意味になることを確認した（`TestBothPlacementsDecideTheSameRule`を拡張）。

- 参照側: Namespaceはdata3（マクロ生成`demo.extra`を含む）・type1（A/B）。
- 射影後`definitions.tei`に`data Extra`が現れる。
- 製品`LoadWorkspace`再読後も`demo.extra`と`demo.grade`(A,B)が同一。
マクロは**参照の展開**であり、射影後は実体の宣言として製品へ渡る（配置を跨いでも意味が変わらない）。

### 2.39 括弧省略構文のフェンス内等価（2026-12-15 実測）

Markdownの`tei`フェンス内でも、**インデント綴りと丸括弧綴りが同じNamespaceへlowering**されることを固定した
（`TestFencedParenSpellingMatchesIndentedSpelling`: `data OrderLine`の2属性が同一JSON）。
また角括弧で**物理行を跨ぐグループ**もフェンス内で1つのDataへ展開される
（`TestFencedMultilineBracketGroupIsOneData`）。

- 境界: 複数行グループの綴りは角括弧であり、丸括弧の綴りは1行で書く（READMEへ明記）。
これで「括弧省略Clojure系構文」が**フェンス外DSLとMarkdownフェンス**の両方で同じ意味になる。
### 2.40 単一Markdownページ上のShell（2026-12-15 実測）

単一ページ`integration.tei.md`から作ったWorkspaceへShellコマンド列を実行し、全て`ShellOK`だった
（`TestShellRunsOnTheSingleMarkdownPage`）。

```text
:show data            -> demo.item とマクロ生成の demo.extra が見える
:show rules           -> demo.item.qty_at_most
:show examples
:check-projectability -> ok projectability（製品境界なし）
:decide demo.item.qty_at_most rows.json -> satisfied
:check-examples       -> 例示表の照合
```

ShellはWorkspaceだけを入力にするため、**Sourceの配置（単一ページ／分割）を問わず**同じ対話で
観測できる。定義・規則・例・マクロ生成Dataを1ページに持つWorkspaceが、Shellの入口としてそのまま使える。## 3. 何を主張しないか（NOT RUN / UNVERIFIED）

- **NOT RUN**: Workspace ManifestのSource選択・Language Plugin選択・Source Indexへの登録・
  byte span逆写像・`adoption`/`modelcases`/Shared Acceptance。`internal/workspace.Load`は
  read-onlyビュー（LoadWorkspace）で実行したが、これは意味受理ではない。
- **NOT RUN**: 実Provider・実PostgreSQL Read・`targetgen`による生成・Stage1→Stage2・
  セルフビルド・MCP/Web/Studio。`tei dsl`はread-only観測路として実装したが、
  discovery catalogue・受理・Grant・Provider選択へは接続していない。
- **NOT RUN**: Musubi試作（Node）の全移植。本Referenceは文法・マクロ・型付き操作・Shellの
  最小片であり、`docs/SPEC.md`の全機能、全fixture、301件超の試験の移植ではない。
- **UNVERIFIED**: Readerのエスケープ全仕様（網羅的なエスケープ試験は無い）。
  なお複数行に跨る括弧グループ（`TestMultiLineBracketGroupLowersLikeIndentation`）、
  Markdown fence内Surface（`TestMarkdownDefinitionRegionIsRead`）、operator実装名と
  製品builtin/選択語彙の一致（`TestReferenceImplementationNamesMatchProductBuiltins`・
  `TestProductBuiltinVocabularyIsClassified`・`TestProductSelectionVocabularyMatchesTheReference`）
  は照合済み（上記§2）。製品側runtimeの実装選択実行はNOT RUN。
- **NOT RUN**: `required-if` / `not overlapping` のpredicate、スカラScope（意味決定待ち）。
  `absent as`の読み替えは製品と同じ4名を実装する: `zero`（number）・`empty`（text）・
  `false`（truth）・`open`（date）。`open`は**方向依存**で、下限（not-before系）は最早日
  `0001-01-01`、上限（not-after系）は最末日`9999-12-31`に開き、欠落の制約を無くす
  （`TestOpenDayBoundsConstrainNothing`・`TestAbsentFalseTruth`）。写像が無い欠落は従来どおり
  undecidedのまま（`TestMissingAbsentPolicyStaysUndecided`）。
  行スコープ評価（Tri×Coverage合成）・数値集約（sum/count/mean/min/max）・`distinct_at_most`・
  `for each`グループ化は実装・照合済み（§2・`scopes.go`/`aggregates`/`groups` fixture）。
- **NOT RUN**: 製品Workspace Loaderとの同値の一般化。本記録は
  `testdata/model-test-cases` の3 fixtureで、Operators/Validationsの候補が一致することを
  示した。他Workspace・他Language・native `.tei` の全宣言との同値ではない。
- **NOT RUN**: 行スコープ集約の**スカラScope**（複数関係にまたがる参照・集約の外側）。
  数値集約（`every_at_most`・`sum_at_most`・`count_at_most`・`mean_at_most`・
  `min_at_least`・`max_at_most`）と`distinct_at_most`、`for each`グループ化は照合済み。
  製品で検証済みの集約operatorは確認できていないため、名前・意味の製品採用を主張しない。
- **NOT RUN**: 射影の一般化。本記録はType/Data/Relation/Operator/Ruleの射影と
  `workspace.Load`の往復2件を示す。`immutable`／`role`属性、`on-delete` Relation、
  `for each`グループ規則、他Languageへの射影は未実施（拒否として記録）。
- **NOT RUN**: 実装選択の製品Provider接続・登録・現在Grant、およびmanifestの読み込み。本記録の
  選択はReference内の固定実装表への名前であり、manifest選択の**表現可能性**と
  `ResolveImplementations`語彙の照合までを示す。Workspace manifestを本Surfaceが解釈する
  経路、製品validationevalの選択からの実呼出しは未接続。
- **NOT RUN**: Scopeの一般化。本記録は1 relationのtargetに対する`per`のみ。複数関係に
  またがるjoin、別targetからの属性参照、scope指定とgroupingの同時利用は未実装（拒否または未対応）。
- **NOT RUN**: `LoadWorkspace`の一般化。本記録は製品Loaderが読み込んだNamespace・選択・
  例示表に対するread-onlyビューであり、row-scope規則の`per`scopeは製品`semantic.Validation`
  に運ばれていないため再構成できない（`E_RULE_SCOPE`）。他Language（Data item table等）は
  製品Loaderの担当のまま。`tei dsl`はread-only観測路として実装したが、discovery catalogue・
  受理・Grant・Provider選択・Artifact・Stage1→Stage2へは接続していない（Owner判断待ち）。
- **NOT RUN**: Data item tableのRelation・data-level description/display/script
  （Data表の列に無いためnative `data`宣言の担当）。複数namespaceの混在は拒否。
- **NOT RUN**: row-scope規則の`per`運搬。`ProjectExamples`は全行期待を書き戻し製品Loaderも
  受理するが、`semantic.Validation`にscopeが無いため`LoadWorkspace`の再判定は`E_RULE_SCOPE`
  （`TestProjectExamplesAllRowsForARowScopedRule`で明示）。製品側の運搬を待つ（推測しない）。
- **NOT RUN**: 複数Sourceの**選択**。本記録は呼び出し側が一緒に渡したSourceのmergeと
  宣言順非依存のみ。Workspace manifestのSource選択、読んでいないSourceの解決、
  `.dsl`の製品Language Plugin化は未実施。
- **UNVERIFIED**: Role形状検査は投影の最小形の検査であり、Grant・権限・受理の確認ではない。
  file-basedの例示表も`LowerMarkdown`／CLIのMarkdown読取でroleが付く。
- **UNVERIFIED**: 参照検査は同namespaceのrelation targetと属性型参照に限る。別namespace参照、
  rules-only部分SourceのData欠落は製品Loaderの担当。
- 本Referenceの照合は**候補生成の同値**である。製品Parserと同じJSONが出ても、
  その候補の意味受理・実行許可・Owner判断を意味しない。

## 4. 次の担当への引渡し

- 文法候補・診断・span gap: #4359 / #4361（MUS-03以降）。
- Operatorの意味契約・型: #988 / #2620。
- Markdown Reader・Source選択: #2621。
- 独立Expected・Scenario: #2514 / #1180。
- 製品CLI入口・Workspace接続: #1251、#6105、セルフビルド#2831 / #4583。
- 受入境界・catalogue・Source化・`per`運搬・Data表拡張の判断材料:
  [`plan/design/DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md`](../../design/DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md)。
- 統合面の状態一覧: [`ACCEPTANCE_CHECKLIST.md`](ACCEPTANCE_CHECKLIST.md)
  （PASS/UNVERIFIED/NOT RUN/OWNERを分離。名指す`Test...`は`TestEvidenceNamesReferencedTests`が実在検査）。

未合意のまま製品mainへ統合しない。
