# DSL Surfaceの受入境界とCLI掲載の判断材料（2026-12-13）

- 位置づけ: **判断材料（提案）**。本Surface・`tei dsl`の採用、受理、catalogue掲載、
  `.dsl` Sourceの製品入力化を決めるものではない。Owner判断（#1251 / #6105 / #4359 / #988）へ渡す。
- 根拠: `reference/tei-dsl-surface/README.md` と
  `plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md`（381 PASS、clean baseでの
  `cmd/tei`環境依存FAILの切り分けを含む）。
- 現状の確認（PASSとして記録済み）:
  - `semantic.Namespace`候補へのlowering、製品Parser/製品Loaderとの同値（3 fixture）。
  - 2文法への射影（native `.tei`＋authoring Markdown）と例示表射影の製品Loader往復。
  - 製品`workspace.Load`のNamespace/実装選択/例示表を読む読み取り専用ビューと`:check-examples`。
  - `implement`と製品`BuiltinImplementations`／`ResolveImplementations`語彙の照合。
  - 製品CLI `tei dsl` のread-only観測路（受理・Grant・Provider選択へ未接続）。


### 選択肢サマリ（判断の入口）

| # | 選択肢（1行） | 影響（1行） |
| --- | --- | --- |
| D1 | A: catalogueへ載せる／B: 載せない（現状） | 載せる場合は`tei.cli.dsl/v0`のJSON契約を先に決める |
| D2 | A: `.dsl`を製品Sourceにする／B: 参照のまま（現状） | Aは言語Plugin経路の採用（設計は評価待ち・#988） |
| D3 | A: 製品`Validation`へscope関係を追加／B: 参照のまま（現状） | Aは評価・生成・画面へ波及する大きめの変更 |
| D4 | A: 表に修飾・Relation列を追加（両側同時）／B: 現状の5列 | 片側拡張はしない（両側の独立Expectedが必要） |
| D5 | A: refute/confirmを全行読み入力必須へ／B: 参照のper-record拡張を残す | Aは設計意図に沿うがper-record版の実演が消える（policy自体は残る） |
| D6 | A: 宣言idをsource namespaceへ限定／B: 標準名宣言を許す（現状） | 集約族はReference固有のままで、製品射影は実装未提供で拒否 |
| D7 | A: 不一致診断を参照へ／B: 射影層に置く／C: 契約例を宣言へ追加 | Cは新構文（製品の`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`と同じ意味） |

## 判断材料の索引（D1〜D7）

すべて**未判断**（Owner判断後に受入条件を独立Expectedへ写す）。状態欄は本worktreeの記録を示す。

| # | 論点 | 状態 | 根拠／固定している試験 |
| --- | --- | --- | --- |
| D1 | `tei dsl` をcatalogueへ載せるか | 未判断（掲載していない） | `TestDslIsAdvertisedButOutsideTheDiscoveryCatalogue`、`TestDslDecideJSONStaysBareUntilD1` |
| D2 | `.dsl` Sourceを製品Workspaceの正式入力にするか | 未判断（製品は`.dsl`を読まない） | `TestProductLoaderDoesNotReadDSLFiles`、`TestDSLHeadsAreNotProductTopLevelDeclarations` |
| D3 | row-scope規則の`per <relation>`運搬 | 未判断（製品`semantic.Validation`未運搬） | `TestProjectExamplesAllRowsForARowScopedRule`（`ScopeRelation==""`）、`E_RULE_SCOPE` |
| D4 | Data item tableの属性修飾・Relation | 未判断（属性/type/requiredのみ） | `TestDataTableSourceLowersToTheSameNamespaceAsTheProductLoader`、`TestAttributeUnknownModifierIsRefused`、`TestDataTableWithoutRequiredColumn` |
| D5 | `refutes on some rows` をper-record operatorでも許すか | **未判断（根拠確定・判断待ち）** | 全fixture横断、`TestPartialReadPolicies`、`E_PRODUCT_RULE_ROW_FLAG` |
| D6 | `tei.*` namespaceのoperator宣言をsource内で許すか | **未判断（根拠確定・判断待ち）** | 全fixture横断、`TestMusubiAggregatesAreReferenceOnlyNames` |
| D7 | 例示表の独立執筆と「期待vs実装」不一致診断 | **未判断（根拠確定・選択肢C追加）** | `CheckExamples`/`Mismatch`、全fixture横断の`UNKNOWN_SEMANTIC_VALIDATION_*`境界 |

## 現在地（2026-12-15、Round 29）

- reference testは**381 PASS**（`origin/main`追随済み）。製品builtinは47名で全分類済み。
  `go test ./reference/... -timeout 25m`はexit 0。
- 製品の全47出荷builtinの意味を参照が実装（carried47/not-carried0）。`absent as`は4名
  （zero/empty/false/open。openは方向依存）。
- 1 Sourceで型・マクロ・Relation・6族operator・Shell・射影を束ねる統合デモと、Musubi worked
  example（G-1をsum/meanの対で実証）を固定。
- 全fixtureを製品validateへ通す横断テストを追加し、**製品側の境界6類**を理由文字列で固定。
  ここからD5〜D7の判断材料を起こした。
- `cmd/tei`全件は既存suiteの負荷依存timeoutで**NOT COMPLETED**（build不能ではない）。
- #7154の存在量化子（some-above/some-below/some-outside）をreferenceへ対応済み
  （製品意味と照合する5テスト）。
- 上流#8748が`HeaderDetailCoverage.Coverage`とcomplete/partial/unestablished分類を復元し、
  `cmd/tei`のbuild failureは解消した。`go build ./cmd/tei`・`TestDsl*`・契約試験はPASS。
- `tei dsl`の観測路は、`-decide -json`（判定JSON）、`-script`（`:show`群・`:decide`・`:digest`）、
  `-workspace`（`workspace.Load`）と、投影済みWorkspace fixtureで実測済み。
- D1のBを選ぶ場合も、`:show`群・`:project`のJSON契約は未固定のままである。`-decide -json`だけが
  固定済みのJSON形である。
- D2・D3・D4の状態は下記から変わらない（製品側のSource選択・scope運搬・Data表拡張は未実施）。
- Role投影は同じではない: file loweringはdata/type/attribute/operator/rule/exampleを、`LoadWorkspace`は
  製品意味から名指せるrule/rule-subject/exampleの最小形だけを作る。`roles` digestを両者で同一と
  みなさない（Sourceとkeysが異なる。`TestLoadWorkspaceRolesAreMinimalByDesign`）。

## 継続ゴール（提案。Ownerの直接指示でgoalへ適用する。実行台帳は`DSL_SURFACE_CONTINUATION_GOAL_2026-12-14.md`）

2026-12-14の利用者指示「本作業から継続すべき計画や仕様、他セッションのテーマとの隙間にある
課題を達成するためのゴールを設定して」を受けた提案文。autocontinueラウンドではgoal編集が
拒否されるため、本文をここに記録し、利用者の直接ターンで`update_goal`を適用する。

> P0-4．コア・標準データ構造・DSL・Shell（継続＋セッション間ギャップ）
> TEIの標準データ型・データ構造・演算・意味Role・写像を発展させ、括弧省略Clojure系DSL・
> 構造マクロ・宣言的記述・型付きデータ操作・Shellを共通基盤へ統合し、少数の基本概念で
> 広範な要求を表現できることを実証する（関連：#4359、#2619、#2620）。この核心を維持した
> うえで、本作業から継続すべき計画・仕様と、他セッションのテーマとの隙間にある課題を
> 次に沿って達成する。
> 1) Owner判断材料D1〜D4（catalogue JSON契約、.dsl製品Source化、per運搬、Data表Relation）
>    を受入条件・独立Expected・未実装境界まで確定し、判断を先取りしない。
> 2) 行集合演算の語彙を製品registryと照合する（#7154のsome-above/some-below等新規実装を
>    含むBuiltinImplementations照合）。reference側の対応実装または明示的な範囲外記録を
>    テストで固定する。
> 3) coverage語彙（complete/partial）と製品のunestablished（#8748）の対応を境界テストと
>    文書で明示する。
> 4) NOW道1〜4（#2586実DB読取路、#1119初回利用者手順0〜5）との接続ギャップとして、
>    射影Workspaceが同じtei validate/tei view経路を通るための受入材料（fixture・独立
>    Expected・実行手順）を整備する。実DB実行と意味受理はOwner合意に従う。
> 5) cmd/tei全件の負荷依存timeoutを切り分け、再現可能な完走手順（timeout・隔離・必須PASS
>    名指し）を記録する。
> 6) #4169構文参照文書生成・Studio一巡（#4583）との境界を明示する（reference DSLは
>    製品parserでもStudio入力でもない）。
> 毎ラウンド、独立worktreeで検証済み進捗と証拠（PASS/NOT RUN/UNVERIFIEDの区別）を残し、
> 未実施・失敗を成功としない。

### 他セッションのテーマとの隙間（2026-12-14時点）

| 隙間 | 相手セッションのテーマ | 本作業側の現在地 | 次の一歩 |
| --- | --- | --- | --- |
| 存在量化子の語彙 | #7154 some-above/some-below/some-outside（targetgen＋実DB相互照合） | **対応済み**: referenceに同じ意味の実装と5テストを追加（現331 PASS） | 製品registry照合テストに3名を固定済み |
| coverage語彙 | #8748 unestablished（realization/mapping欠落・重複） | **対応済み**: 境界テスト`TestReferenceCoverageVocabularyBoundary`が製品定数と照合し、unestablishedを行集合coverageとして拒否することを固定 | READMEに境界を明記済み |
| 初回利用者5手順 | #1119 手順0〜5完走、#2586 実DB読取路 | **進展**: 射影one-concept Workspaceが製品`tei validate`を通過（ok/exit 0実測）。relation keyのlocal名修飾と型一致の2バグを修正。実DB経路は未接続 | 実DB受入材料はOwner合意後 |
| per運搬 | 製品`semantic.Validation`（row-scope規則） | `E_RULE_SCOPE`で明示拒否。推測しない | D3の受入条件を製品側運搬待ちとして固定 |
| 構文参照文書 | #4169 parser宣言表からの参照文書生成 | **対応済み**: `TestDSLHeadsAreNotProductTopLevelDeclarations`が表と生成文書の両方でDSL頭の不在を固定 | READMEに境界を明記済み |
| Studio一巡 | #4583 Studio自己生成 | **対応済み**: `TestProductLoaderDoesNotReadDSLFiles`が.dsl非読取を固定（Studio入力でもない） | READMEに境界を明記済み |
| cmd/tei全件 | 既存suiteの負荷依存timeout | **対応済み**: 完走手順をevidence §2.18に記録（必須PASSコア0.68s・全件は-timeout 25m・DSNゲート・環境依存失敗はclean base再現） | 全件結果はNOT COMPLETEDを成功としない |

## D1. `tei dsl` を `tei commands` のdiscovery catalogueへ載せるか

決めない場合: `tei dsl`はusage lineと`-h`だけで発見でき、機械可読の一覧からは引けない。呼び出し側は文書や推測に頼る。

現状: **載せていない**（`TestDslIsAdvertisedButOutsideTheDiscoveryCatalogue`で固定）。
usage lineには載るが、catalogueは`tei.cli.discovery/v0`のJSON契約（enveloped/plain）を
約束する台帳であり、`tei dsl`の出力はテキストである。**確認**: `tei commands`の出力に`dsl`は無い（実測）。

| 選択肢 | 影響 | 受入条件 |
| --- | --- | --- |
| A. 現状維持（推奨） | 発見可能性はusage lineと`tei dsl -h`のみ。catalogueのJSON契約を汚さない | 現行テストのPASS維持 |
| B. catalogueへ追加 | 呼び出し側が機械可読に発見できる | `-json`の応答契約（`tei.cli.dsl/v0`）、成功/失敗のenvelope、exit codeの定義、Requiredの機械可読flag名、`tei commands`の説明文更新。別PRで受入試験が必要 |

Bを選ぶ場合、`decide`のJSON形・`examples`のJSON形・`project`の出力形式を先に固定する。
テキスト出力をそのままenvelopeへ包むだけでは、catalogueの「JSON契約」を満たさない。

### D1のJSON契約案（未実装。Owner判断用）

現状の`-decide -json`は裸の判定オブジェクトを1行出すだけで、envelopeを持たない。
catalogueへ載せる場合の最小案を次に置く。**この案はまだ実装していない。**

```json
{
  "schema": "tei.cli.dsl/v0",
  "command": "decide",
  "target": "sales.order_line.quantity_positive",
  "ok": true,
  "exit": 0,
  "data": {
    "rule": "sales.order_line.quantity_positive",
    "state": "not-satisfied",
    "reason": "counterexample-at-row-3",
    "coverage": "complete"
  }
}
```

- `show`の`data`は、`rules`/`roles`/`operators`/`implementations`/`data`/`types`/`mappings`/
  `namespace`/`examples`ごとに現在のテキスト行を構造化した配列とする。行の意味はShellの表示と
  同じで、別の正本を作らない。
- `rows`／`digest`／`check-examples`は、`data`に現在の構造をそのまま入れる（`digest`は
  `sha256:<hex>`と`target`）。
- 失敗は`ok:false`、`exit`はShellの終了コード、`data`は`null`、`error`に
  `{"code": "...", "message": "..."}`を置く。既存のテキスト出力は変更しない。
- `project`／`script`は複数行・副作用なしの出力であり、envelopeの`data`へ入れる形を別に決める
  必要がある。ここでは案を出さない。

この案を採用するかはD1の判断であり、`tei commands`への掲載・JSON Schemaの正本化・
既存`-json`の破壊的変更を本Surface側で先取りしない。


**製品側の根拠（実測、2026-12-15）**: `tei commands`のcatalogueは
`cmd/tei/cli_contract.go:159-162`で`SchemaVersion: "tei.cli.discovery/v0"`・
`Scope: "selected-read-only-commands"`を返す。`docs/public-surface.md:30`は
「`tei commands` は**すべてのコマンドの一覧ではありません**」と明記し、全体のコマンド名は`tei -h`としている。
したがってD1は「観測コマンドを*選択的read-only公開*へ含めるか」の判断であり、含めない現状は
文書のscope記述と矛盾しない（`TestDslIsAdvertisedButOutsideTheDiscoveryCatalogue`が固定）。
含める場合は`-json`を持たない`tei dsl`の出力契約を`tei.cli.dsl/v0`として先に決める必要がある（D1の主論点）。
## D2. `.dsl` Sourceを製品Workspaceの正式入力にするか

決めない場合: 利用者が書いた`.dsl`を製品へ直接渡せず、射影（native＋authoring）を経由してからでしか`tei validate`できない。

現状: **Reference内の候補生成**。製品`workspace.Load`は`.dsl`を読まない。
CLIは`-file`／`-workspace`のどちらかで明示的に選ぶ。

| 選択肢 | 影響 | 受入条件 |
| --- | --- | --- |
| A. 現状維持（推奨） | 製品のSource選択・Language Plugin選択は既存境界のまま | なし（観測路のみ） |
| B. `internal/dsl`へ移管しLanguage Pluginとして選択 | `.dsl`が製品Sourceになる。第二Parserの禁止とOwner合意が必要 | 既存`authoring_language`のmanifest選択、exact pin、Parser Provider、Source Index、意味受理、独立Expected、実Workspaceでの`.dsl`読取の受入試験 |

Bは「Referenceをruntimeにする」変更であり、#6105/#1251の合意なしに行わない。

**現在の境界固定（D2-A）**: `TestProductLoaderDoesNotReadDSLFiles`が`.dsl`だけのWorkspaceを
製品Loaderが読まないことを固定し、`TestDSLHeadsAreNotProductTopLevelDeclarations`がDSL頭
（macro/map/implement）が製品parser表に無いことを固定する。Bへ進む場合の受入試験は次を
独立Expectedとして要する（未実装・NOT RUN）:
1. manifestの`authoring_language`選択で`.dsl`が選ばれ、exact pinで版が固定される。
2. Parser Provider経由で`.dsl`が読まれ、Source Indexにbyte spanで登録される。
3. 意味受理（validate）が`.dsl`由来の候補を通し、native/authoring射影と同じData/Ruleになる。
4. 実Workspaceでの`.dsl`読取がCIで毎回走る（必須PASS名指し）。
これらが揃うまで`.dsl`は観測路の候補生成に留まる。


**製品／設計側の根拠（実測、2026-12-15）**: `plan/design/DSL_OPERATOR_PLUGIN_COMPOSITION_DESIGN.md`は
冒頭で「状態: 評価待ち（2026-10-08）。採用済みArchitecture / ADRでも、実装済みReferenceでもない」と
明記し、追跡を#988、対象外を「既存`.tei` Parserの即時置換」としている。製品のWorkspace Loaderは
`.tei`と`tei.authoring/v1` Markdownのみを読み（`TestProductLoaderDoesNotReadDSLFiles`）、
`.dsl`だけのWorkspaceは`tei validate -workspace <dir>`で`WORKSPACE_DECLARES_NO_MODEL_ELEMENTS`警告・exit 0（モデル無し）。
加えて製品のauthoring Sourceは分割されている: `*.tei`＝意味宣言、`semantic/*.tei.md`＝規則専用（定義同居は`"type" ... cannot be declared in a rule authoring source`で拒否、§2.34）。
`.dsl`をSourceとして受理しない。したがってD2は**未採用の設計候補を採用するか**の判断であり、
実装追加ではなく製品入口の選択（Language Plugin経路か本Surface経路か）を決めることになる。
- 注: 設計文書内に#1251/#6105の番号は見つからなかった（検索）。本briefの参照は担当Issueの現行名。
## D3. row-scope規則の`per <relation>`運搬

決めない場合: 行集合の規則は製品へ運ばず、射影ではscopeが空のまま。生成・画面が行集合の答えを持てない。

現状: 製品`semantic.Validation`は`per` scopeを運ばない（観測）。`LoadWorkspace`は
scopeを推測せず、row-scope規則に`E_RULE_SCOPE`を返す。

- 選択肢A: 製品側の運搬（Validationへrelation scopeを追加）を待ち、本Surfaceは
  `RuleDecl.ScopeRelation`を空のまま扱う。**推測より安全**。
- 選択肢B: 属性接頭辞に一致するrelationが1つだけのときscopeを推論する。**不採用**。
  別のrelation（同一target）でも一致し、意味が変わり得るため。
- 受入条件（A）: 製品側でscopeが運搬され、`LoadWorkspace`の再構成試験が同じ
  `semantic.Validation`からscopeを読めること。未運搬の間はNOT RUNを維持。
- 現在の境界固定: `TestProjectExamplesAllRowsForARowScopedRule`が、`LoadWorkspace`後の
  row-scope規則の`ScopeRelation`が空であること（接頭辞から推測しない）と、`CheckExamples`が
  `E_RULE_SCOPE`を返すことを固定する。製品がscope運搬を実装するとこの表明が変化を検知する。

## D4. Data item tableの列とRelation

決めない場合: 表で宣言できるのは5列までで、Relationと修飾はnative `data`宣言に分かれたまま。表だけではDataを完結できない。


**製品側の根拠（実測、2026-12-15）**: `internal/semantic/model.go`の`Validation`構造体には
`Relation`（relation-unique等が指す関係）はあるが、**row-scopeの`per`に相当するscope関係フィールドは無い**。
（`Validation.Relation`は一意性・重なりの対象relationであり、行集合を読むscopeではない。）
本Referenceは`RuleDecl.ScopeRelation`として運び、製品射影では空であることを
`TestProjectExamplesAllRowsForARowScopedRule`が固定する。**精密化（2026-12-15実測）**: 製品authoringは
`per`の綴りを受理し（row-scoped operatorの`-project`印字はそのままvalidateを通る。per-record operatorでは射影が`per`を書かない）、しかし`semantic.Validation`へscopeを
運ばない（再読で`ScopeRelation`空・`E_RULE_SCOPE`）。D3の判断は構文受理ではなく**運搬の追加**である。
- **判断前の確認（実測可能）**: `tei dsl -file fixtures/concepts.demo.dsl -project`の印字に`per`が残り、
  製品再読では`ScopeRelation`が空になる（`TestProjectExamplesAllRowsForARowScopedRule`）。D3の判断は、製品`semantic.Validation`へ
scope関係を追加するか（下流の評価・生成・画面へ波及）、Reference側に留めるかの選択になる。
現状: 製品Data表・参照Data表とも**5列**（attribute/type/required/display/description）で、
value/max-length/immutable/roleとRelationはどちらも表の列を持たない（native `data`宣言の担当）。

**訂正（実測、2026-12-15）**: 製品`ParseDataTable`は5列
（attribute/type/required/display/description。`internal/syntax/data_table_authoring.go:40-42`）を受理し、
本ReferenceのData表は**その5列すべてを反映**する（`dataTableAttributeForm`がdescription/displayを
native属性宣言へ写す。`TestDataTableSourceLowersToTheSameNamespaceAsTheProductLoader`が製品Loaderと同値を固定）。
したがって「参照が対応済みの列を拒否している」という以前の記述は**誤り**であり、D4の実ギャップは
「Data表が運べない修飾（value/max-length/immutable/role）とRelation」を**製品表側にも参照側にも
列が無い**ことにある（属性レベルのvalue/max-length/immutable/roleはnative `data`宣言が担当）。

- 拡張する場合は、`data`形式側に属性のdescription/display/value/max-length/
  immutable/roleを追加し、**製品`ParseDataTable`と製品Loaderの双方**で同じDataへ
  loweringされることを独立Expectedで確認する。片側だけの拡張はしない。
- Relation tableの製品Parserは観測できていないため、追加しない。


| 選択肢 | 影響 | 受入条件 |
| --- | --- | --- |
| A. 表へ修飾・Relation列を追加（両側同時） | 表だけでDataの全修飾とRelationを宣言できる | 製品`ParseDataTable`と参照Data表の**両方**が同じDataへloweringすることを独立Expectedで確認する（片側拡張はしない） |
| B. 現状の5列を維持 | native `data`宣言との役割分担が明確 | 現行テストのPASS維持 |

判断に必要な問い: 表にRelation列を置くことが製品`ParseDataTable`の受理範囲（列の意味・重複・参照解決）として成立するか。
- **判断前の確認（実測可能）**: `tei dsl -file fixtures/data-table-columns.tei.md -project-native`が
  description/display/requiredを写す。列外（`value`）は製品Parserが`unknown column "value"`で拒否。

**現在の境界固定（D4）**: `TestDataTableSourceLowersToTheSameNamespaceAsTheProductLoader`が
表→data形式→製品Loaderの同値を固定し、`TestAttributeUnknownModifierIsRefused`が未知修飾の
拒否を、`TestDataTableWithoutRequiredColumn`が必須列欠落の拒否を固定する。拡張する場合の
受入条件（未実装・NOT RUN）: 属性修飾（description/display/value/max-length/immutable/role）を
`data`形式側へ追加し、**製品`ParseDataTable`と製品Loaderの双方**が同じDataへloweringすることを
独立Expectedで確認する（片側だけの拡張はしない）。Relation tableは製品Parserの観測が前提。

## D5. `refutes on some rows` を per-record operator でも許すか（意味判断待ち）

決めない場合: 参照のper-record版refuteが残り、製品射影は`E_PRODUCT_RULE_ROW_FLAG`で毎回拒否される。

現状: 製品はrefute/confirmを全行読み入力必須で拒否し、参照はper-recordでも許す
（`sales.partial`が`E_PRODUCT_RULE_ROW_FLAG`で可視化）。製品は「operatorが全行読みの入力を持たない場合、`refutes on some rows`を拒否」する
（`PARSE_ERROR`: "states refutes on some rows but declares no input read over all rows"）。
本Referenceは per-record operator でも refutes を許し、counterexampleで `not-satisfied` を
確定する（`TestPartialReadPolicies`ほか）。sales.partial.dsl／product.rules.dsl はこの差で
製品validateに拒否される（`cmd/tei`の全fixture横断テストが境界として固定）。

- 選択肢A: Referenceを製品規則へ合わせる（per-recordでもrefutesを拒否、`E_FLAG_SHAPE`相当の
  新診断＋fixture移行）。影響: `sales.partial.dsl`・`product.rules.dsl`・一部テストの期待変更。
- 選択肢B: Referenceは「行集合の反例で確定できる」意味を運ぶ最小片として残し、製品へは
  `refutes`付きoperatorを射影しない（射影時に境界診断を出す）。
- 判断に必要な問い: refuteの宣言が「読み取った行の集合」を指すのか「operatorの入力」を指すのか。
  どちらが正本かはOwner/設計の決定が前提。決定後に独立Expectedを写す。
- **対象集合の確認（実測可能）**: `tei dsl -file fixtures/sales.partial.dsl -check-projectability`が
  `E_PRODUCT_RULE_ROW_FLAG`を出力してexit 1になる（判断前に対象を列挙できる）。

**製品側の明示理由（実測、2026-12-15）**: `internal/syntax/rule_authoring_validation.go`は、
refute/confirmを拒否する理由をコードコメントで述べている（「refutationはwitnessされたcounterexampleが
決定的だと言う。全行読み入力が無ければ規則は1レコードだけを読み、witnessすべき行が無い」／
「a refutation is about the rows a rule reads」）。つまり製品の**規則適用モデル**は
「per-record規則＝1レコードに問う」であり、その model では行集合flagが意味を持たない。

本Referenceのper-record規則は、主語Dataの**行集合を1行ずつ評価して畳む**独自解釈
（`decideEach`。全行成立なら`all-rows-hold`、反例で`counterexample-at-row-N`）。したがってD5の差は
flag単体ではなく、**per-record規則の適用モデル**（1レコードか行集合か）の差に由来する。
この差をどう扱うかがOwner判断の本体であり、flagだけを製品規則へ合わせると規則の答えの形
（行を畳む／1レコード）も同時に決める必要がある。

**設計文書の裏づけ（2026-12-15検索）**: `plan/design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md`は
「**一部の行での反証**。行すべてを読む入力を持つOperatorが、見えた行の中の反例だけで不成立と
言えるかを宣言する」（同§の一覧）と定義しており、**製品の設計意図はrow-scoped前提**である。
同文書は`of each row`を「関係の行すべてを読む入力」と定義し、`refutes on some rows`を同じ文で
並べている。したがって参照のper-record版refuteは**設計文書に無い拡張**であり、製品規則へ合わせる
（選択肢A）方が設計意図に沿う。ただし参照の拡張を「行集合の反例で確定できる」意味として価値があると
みなすかはOwnerの判断である。

**選択肢Aを選んだ場合の見積り（実測ベース、2026-12-15）**

対象は`fixtures/*.dsl`をloweringして集計した結果、**offending operatorは`sales.within`1つのみ**で、
それを持つfixtureは`sales.partial.dsl`と`product.rules.dsl`の**2件**。実装差分:

- lowering: operator宣言の検査に「`refutes/confirms on some rows`は全行読み入力を要求」を追加
  （新診断コード1つ＋診断コード網羅ガードへのcase追加）。
- 影響test（実測6箇所）: `TestPartialReadPolicies`（部分読みのpolicy実証。fixture移行が要る）、
  `TestMarkdownDefinitionRegionIsRead`、`TestSameSourceIsReadByTheProductRuleAuthoringSurface`、
  `TestRowsCarryExplicitCoverage`、`TestProjectabilityBoundariesAreReported`、診断case
  `E_PRODUCT_RULE_ROW_FLAG`（Aを選ぶと本診断は到達不能になるため削除か再定義）。
- `cmd/tei`全fixture横断の拒否表: `sales.partial`／`product.rules`は「製品validateで拒否」から
  「参照loweringで拒否」へ移動（2エントリ）。
- **訂正（2026-12-15の自己レビュー）**: 部分読みpolicyの実証はper-recordに依存しない。
  `aggregates.demo.dsl`＋`rows.aggregates.partial.json`が、row-scopedの`every-at-most`（refutes）で
  `not-satisfied / counterexample-in-rows / coverage=partial`、witnessの無い`count-at-most`で
  `undecided / rows-partially-read`を既に固定している（`TestRowScopedRefutationSettlesOnPartialRead`）。
  したがってAで失われるのは**per-record版の実演**だけで、policyそのものは失われない。
- 見積り規模: 実装1日未満。残る論点は「per-recordでもrefuteを許す意味的必然があるか」のみ。

## D6. `tei.*` namespace のoperator宣言を source 内で許すか（意味判断待ち）

決めない場合: 標準名operatorの宣言が残り、製品射影はnamespace不一致（`E_PRODUCT_NAMESPACE`）で拒否される。

現状: 製品Parserは宣言idがsourceのnamespaceに属することを要求し、参照は`tei.*`宣言を許す（製品は"must belong to the declared
namespace"を返す）。本Referenceは `tei.number.sum_at_most` 等の標準名operatorを `sales` source内で
宣言でき、集約族の意味をReference固有名で示している（`TestMusubiAggregatesAreReferenceOnlyNames`）。
参照のloweringは**data宣言にのみnamespace規則を適用**し（`E_DATA_NAMESPACE`、`lower.go`）、
operator/type宣言には適用しない（`groups_test.go`・`scopes_test.go`・`select_test.go`の
`operator tei.number.*`宣言がloweringを通る）。
aggregates系fixtureはこの差で製品validateに拒否される。

- 選択肢A: Referenceも宣言idをsource namespaceに限定し、標準名との対応はalias `map`で表す。
  影響: 集約fixtureとMusubi worked exampleの宣言形。
- 選択肢B: Referenceは標準語彙の宣言を許す（source namespaceは宣言の置き場所に過ぎない）と
  明示し、製品射影では標準名operatorを**射影しない**（境界診断）。
- 判断に必要な問い: 標準語彙のoperator宣言がsource namespaceに属するか（製品の宣言規則の
  意図）。決定後に独立Expectedを写す。
- **対象集合の確認（実測可能）**: `tei dsl -file fixtures/aggregates.demo.dsl -check-projectability`が
  `E_PRODUCT_NAMESPACE`を出力してexit 1になる。

**製品規則の根拠（実測、2026-12-15）**: `internal/syntax/rule_authoring.go:1092-1105`の
`ruleAuthoringIdentity`は、**修飾名の宣言idは宣言namespace内に留まる**ことを要求する
（コメント: "mirrors the existing semantic parser: a fully qualified name must stay inside the
declaring namespace"）。標準語彙のoperatorは**宣言せず**、manifestの`implementations:`選択で
名前を指す（製品`BuiltinImplementations`の語彙は選択対象であり宣言対象ではない）。

したがって`operator tei.number.sum_at_most`を`sales` source内に宣言する参照の形は、
製品では表現できない（bare symbol `operator sum_at_most`なら`sales.sum_at_most`になる）。
選択肢Aを具体化すると: fixturesのoperatorを**local symbol宣言**に変え、標準名は参照内の
`implement`選択として保持する。ただし製品はその実装名を運ばないため、射影段階の拒否は
`TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE`へ移る（既知の境界。集約族は引き続きReference固有）。
判断の本体は「標準語彙を宣言に置くことを許すか」ではなく、**参照の集約族を製品にどう位置づけるか**
（Reference固有のままか、製品registryへ追加提案するか）である（後者は#988 Ownerの領域）。

## D7. 例示表の独立性と「期待 vs 実装」不一致診断（意味判断待ち）

決めない場合: 参照はoperator契約例を運ばず、選択実装との不一致を検出できない。製品の不一致診断の意味が参照に無いまま。

現状: 製品は契約例を選択実装に問い（`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`）、参照は例示表を評価器に問う
（`CheckExamples`／`Mismatch`）。製品は出荷operatorの例示表を`*.tei.md`に置き、**実装と独立に手で決める**ことを要求し、
期待と実装が食い違うと`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`で拒否する
（`docs/adding-an-operator.md` L27-31, L38-40）。本Referenceは
`ReadExamples`／`CheckExamples`／`ProjectExamples`で例示表を読み・判定・射影し、
食い違いは`Mismatch`（と`E_EXAMPLE_*`診断）で返すが、**`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`
に相当する診断名を持たない**。また「`*.tei.md`に置く」というファイル配置規則と
「実装出力を期待に写さない」という執筆規律は、コード上の検査ではなく文書規律として扱っている。

- 選択肢A: 製品と同じ意味の不一致診断をReferenceにも与え、例示表と参照実装の食い違いを
  一品名で報告する（Referenceの`Mismatch`をdiagnostic codeへ写す）。
- 選択肢B: 不一致は`Mismatch`として返し、製品診断名との対応は`cmd/tei`／D2の射影層に置く。
- 判断に必要な問い: 「期待 vs 実装」不一致の正本がどこか（製品の受理判断か、Referenceの
  独立Expectedか）。また例示表の配置規則をReferenceも検査するか。決定後に独立Expectedを写す。**確認**: `tei dsl -file fixtures/sales.demo.dsl -script <script>`の`:check`で`ok`/`mismatch`を実測（§2.26）。

**製品根拠の精密化（実測、2026-12-15）**: 製品の`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`は
`internal/semantic/validationeval/operator.go:451/519/614`（および`presence_operator.go:207`）で、
**operator契約に埋め込まれた例**（`semantic.OperatorExample`）を**選択実装**に問い、答えが食い違えば
返す。対象は「宣言内の契約例 vs 実装」であり、参照の**例示表（`*.tei.md`の行と期待）**を評価器に
問う`CheckExamples`／`Mismatch`とは**別の概念**である。

したがってD7の実ギャップは「診断名が無い」ことではなく、**参照のoperator宣言が契約例を運ばない**
ことにある。選択肢を追加する:
- 選択肢C: 参照のoperator宣言に契約例（1レコードの例と答え）を追加し、選択実装との照合を
  行う（新構文。製品の`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`と同じ意味を参照にも持たせる。
  実装は意味決定後）。
- なお参照の例示表`CheckExamples`は「作者の期待 vs 評価器」の照合であり、製品の
  `RULE_EXAMPLE_MISMATCH`（警告・終了コード不変）に近い。両者の対象（契約例／例示表）を混同しない。

## スカラScopeは意味決定が前提（実装候補ではない）

チェックリストはスカラScope（複数関係にまたがる参照・集約の外側）を「次に実装できる候補」に
置いていたが、製品設計文書（`RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md`
ほか）にスカラScopeの定義は**無い**（2026-12-14検索で確認）。定義のない意味を実装することは
未採用案の確定仕様化にあたるため、**実装候補から意味決定待ちへ分類を改める**。

- 現状の境界: 行スコープ演算は1 relationの行集合を一度に問う（`per <relation>`必須）。
  複数関係のjoin・集約値の外側参照は実装しない（`E_RULE_SCOPE`／未実装を明示）。
- 意味決定に必要な問い: (a)スカラ値はどの関係のどの読取から来るか（読取範囲の同一性、
  §14.2 B-10と同じく一つの判断が二つの読取を混ぜない）、(b)部分読みのスカラ値は
  どのPolicyで確定するか、(c)空関係のスカラ値は何か。これらは製品側の意味決定
  （Owner/設計）が前提であり、本Surfaceは決定後に独立Expectedを写す。

## 最終確認日と改訂手順

- 最終確認日: 2026-12-15（AEL check clean、reference 413 PASS、cmd横断PASS）。
- 判断後の下書き: [DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md](DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md)。
- 判断後の作業手順: [DSL_SURFACE_POST_DECISION_PROCEDURE_2026-12-15.md](DSL_SURFACE_POST_DECISION_PROCEDURE_2026-12-15.md)。
- 提示前チェック: [DSL_SURFACE_OWNER_HANDOFF_CHECKLIST_2026-12-15.md](DSL_SURFACE_OWNER_HANDOFF_CHECKLIST_2026-12-15.md)（10項目）。
- 改訂時: 再測定の5コマンドを実行し、索引・サマリ・evidenceの数値を同じ変更で更新する。
- 判断が入った節は「未判断（…）」を外し、受入条件を独立Expectedとして追加する。

## 何を主張しないか

- 意味受理・Owner判断・現在Grant・実Provider Read・`targetgen`生成・Stage1→Stage2・
  セルフビルドの合格ではない。
- `tei dsl`の存在を、`.dsl` Sourceの製品採用やcatalogue掲載の同意と解釈しない。
- clean baseでも`cmd/tei`の全件は環境依存でFAILする（今回の変更に起因しない）。
