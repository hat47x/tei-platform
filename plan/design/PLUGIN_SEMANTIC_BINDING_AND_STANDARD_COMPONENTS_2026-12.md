# プラグイン標準業務部品の意味的バインディング（2026-12）

- **状態**：設計、独立参照実装、**製品CLIの読み取り専用入口（`tei standard-bindings`）と、`standard-components`・`standard-bindings` のDSL/loaderまで実装**。項目群のData scope、同一部品・部品間のalias（`of`）、`requires` による部品間接続（必須/optional/版）、機能のCapability・Pattern・Validation合成、Cross-kindの補完候補まで読む（§3.7〜3.12）。**製品のPlugin定義との選択・導入、実Provider・実DB・実Hostへの接続は未実施**。プラグイン選択・導入・実行権限・Effect・意味受理は主張しない。
- **実装**：[`internal/standardcomponent`](../../internal/standardcomponent/README.md)、[参照CLI](../../tools/reference-standard-component-binding/README.md)、fixture、[二つのApplicationで一つの部品を個別化する例](../../examples/standard-components/README.md)、[項目群のData scope・alias・部品間接続・機能合成をDSLで示す例](../../examples/standard-component-composition/README.md)。
- **関連**：[RQ-014（標準Patternの再利用）](../../requirements/TEI_PRODUCT_REQUIREMENTS.md#rq-014-標準的なapplication-patternを再利用できること)、[RQ-032（Plugin/DSLの意味合成）](../../requirements/TEI_PRODUCT_REQUIREMENTS.md#rq-032-plugin--dslで意味論を宣言合成できること)、[RQ-037（検証済み組合せのBOM）](../../requirements/TEI_PRODUCT_REQUIREMENTS.md#rq-037-plugincontractの検証済み組合せを構成bomとして再利用できること)、[プラグインと配布一式](../../docs/plugins.md)、[項目の入出力対応](../../plan/design/PLUGIN_DEPENDENCY_IO_MAPPING_DESIGN_2026-10.md)、[Function Data Contextと機能パターン](../../plan/design/FUNCTION_DATA_CONTEXT_PATTERN_PRESSURE_2026-11.md)、[Identity Linkと組織の結び付け](../../plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md)、[標準業務Dataの受容](../../plan/design/XTEA_STANDARD_BUSINESS_SEMANTICS_2026-11.md)。
- **Ownerの境界**：認証は[ADR-0044](../adr/0044-authentication-not-a-core-concern.md)、組織・所属は#2386、認可・Effectは#1174/#2516、実行権限は#951/#1223。本設計はそれらを置換しない。

## 1. 何を解くか

同じ「ログイン」「組織」「ワークフロー」「ジョブ」でも、案件ごとにDataの形、属性名、参照するData、使うDatabase alias、時計、主体の決め方が違う。標準部品を案件へ適用するとき、次のどれかを選ぶと、個別化と差替えのどちらかが壊れる。

1. 標準部品が案件の列名・テーブル名を直接知る。別案件へ流用できない。
2. 案件のDataが標準部品のパッケージ名・関数名を直接知る。部品を差し替えると案件の意味が変わる。
3. 名前が同じという理由で属性を自動対応させる。型・role・scopeの不一致を検出できない。
4. 部品を導入したことを、その機能が実行できること・意味が受理されたことと同一視する。

本設計は、**部品の側は「何を必要とし、何を注入するか」を業務上の項目群とContextで宣言し、Applicationの側は「どの属性でそれを満たすか」を宣言する**。両者を名前一致で結ばず、case固有のBindingでだけ結ぶ。これにより、部品の実装を差し替えても案件の意味を書き換えず、案件ごとの項目・Contextの差をBindingに集約できる。

## 2. 既存の境界との関係

| 既存の境界 | 本設計がすること | 本設計がしないこと |
| --- | --- | --- |
| Semantic Data / 属性（#1126/#2495） | 属性のcanonical IDとtype/roleを照合する | 型の受理、Dataの変更、第二の意味定義 |
| Application Pattern（#1127） | 標準機能をPatternとは別の注入宣言として読む | Patternの置換、UIの生成、CRUDの実行 |
| Function Data Context（#2506） | Contextの必要項目を宣言し、Applicationから解決する | 行の取得、Scope/Completenessの証明 |
| Plugin / Contract（#951/#1223） | 部品のplugin identityとversionを記録する | 選択・導入・起動・Authorityの付与 |
| Identity Link / 組織（#3412/#1043/#2386） | ログイン・組織部品の項目を既存Dataへ結ぶ | 認証、IdP接続、所属・役割の導出、Grant |
| Effect / 実行（#1174） | 標準機能の名前と入出力の対応を返す | 実行、Effect、Receipt、独立観測 |

**認証をCoreへ戻さない。** `login` 部品はログイン画面・セッション・主体の**宣言面**を結ぶ。credentialの検証、IdPの照合、Session/Cookie/CSRF、Tenantの決定は既存の認証境界が持つ。本設計の `injected` は「宣言上、必須項目とContextが揃った」だけであり、認証済み・ログイン成功を意味しない。

## 3. 契約

### 3.1 Component

| 欄 | 意味 |
| --- | --- |
| `id` / `version` | 部品の意味契約のidentity。Pluginの版とは別。同じIDの複数版をカタログに置けるが、Bindingはどれか一つの版を名指す |
| `plugin` / `pluginVersion` | その部品を提供するPluginのidentity。**選択済み・導入済みを意味しない** |
| `kind` | `login`、`organization`、`workflow`、`job`、`attachment`、`search`、`notification`、`report` 等。未知のkindは拒否せず `unknownKind` として応答に残す |
| `itemGroups` | 項目群。部品が受け取る・返す項目の意味的な組 |
| `context` | 注入時に必要な値の宣言 |
| `functions` | 注入する標準機能。input/outputは項目群を名前で参照する |

### 3.2 ItemGroup / Item

| 欄 | 意味 |
| --- | --- |
| `name` | 部品内で一意な項目群名。Bindingの参照キー |
| `purpose` | この組が何を表すかの短い説明。照合には使わない |
| `items[].name` | 群内で一意な項目名 |
| `items[].type` | 要求するsemantic typeのcanonical ID。省略時はroleで意味を述べる |
| `items[].role` | 標準業務の属性role。typeと併用できる |
| `items[].multiplicity` | `one` / `optional` / `list` |
| `items[].required` | 結合が必須か。optional項目の未結合は`partial`、required項目の未結合は`unresolved` |

`type` と `role` の少なくとも一方を必須にする。「型もroleも書かない項目」は、何と一致すればよいかを決められないため宣言として拒否する。型の一致は**完全一致**とし、同じ下地型を持つ別名を同一視しない。

### 3.3 Context

Contextは、部品の機能を注入する時点で部品が必要とする値である。Applicationの機能データ（Result Slice）とは別で、値の取得・権限・鮮度は本設計の外にある。

| Context名 | 解決元 | 規則 |
| --- | --- | --- |
| `application` | Application | BindingのApplicationと一致しなければ拒否。Bindingに値を書く必要はない |
| `semantic-scope` | Applicationの`SemanticUses` | 空なら未解決。値はnamespaceの集合。Bindingへの明示は不要だが、明示する場合は同じ集合でなければ拒否する（カンマ区切り、順序は問わない） |
| `database-alias` | Bindingの値＋Applicationのalias宣言 | 値が必須。Applicationが宣言していないaliasは拒否 |
| その他（`principal`、`clock`、`tenant`、`business-period`等） | Bindingの値 | opaqueな参照として扱い、値を解決・検証・秘密管理しない |

未知のContext名をBindingが宣言した場合は診断を出す。部品が宣言していないContextを、解決済みとして応答へ足さない。

### 3.4 Binding

| 欄 | 意味 |
| --- | --- |
| `application` / `component` / `version` | 対象Applicationと部品の版。同じ組の重複は拒否 |
| `items[]` | `group`・`item`・`attribute`。attributeはcanonical ID。同じgroup/itemの重複は拒否 |
| `context[]` | Context名と値。値の空文字は「値がある」ではなく未解決として扱う |

BindingはApplicationの`SemanticUses`に含まれるnamespaceの属性だけを結べる。Applicationのscope外の属性、Worldに存在しない属性は拒否する。

### 3.5 Functionと注入

`Function` は `intent`、`input`（項目群名）、`output`（項目群名）、`context`（Context名の列）を持つ。解決は次を行う。

1. input/outputの項目群が存在し、`unresolved`でないことを確認する。
2. 各項目群のうち結合済みの項目だけを、属性と型の組として返す。
3. 要求されたContextがすべて解決済みであることを確認する。
4. すべて満たす場合だけ `injection: injected` とする。1つでも欠ければ `not-injected` とし、Applicationを`unresolved`にする。

`injected` は設計上の名前と項目の対応であり、PluginのCapability呼出し・Effect・実行許可ではない。

### 3.6 DSLとloader

部品とBindingは、Workspace manifest の `standard-components` と `standard-bindings` のsource rootに `.tei` で置ける。loaderは宣言を読むだけで、解決・plugin選択・意味受理を行わない。解決は `tei standard-bindings` と参照CLIが行う。

```text
component tei.std.login v1.0.0 {
    plugin tei.auth.standard v1.0.0
    kind login
    item-group principal {
        item principalId type std.identifier multiplicity one required
        item displayName type std.text multiplicity optional
    }
    context application
    context database-alias
    function auth.login {
        intent command
        input credential
        output session
        context application
        context database-alias
    }
}
```

```text
bind standard-component tei.std.login v1.0.0 {
    application case_workbench
    item principal.principalId -> auth.principal.principal_id
    context database-alias "main"
}
```

`-workspace` だけを渡すとloaderの宣言を使い、`-components` と `-bindings` の両方を渡すとJSONの宣言を同じ解決へ渡す。片方だけの指定は拒否する。宣言が解決できない場合もレポートは出し、終了コード1で返す。

### 3.7 項目群のData scope

項目群は任意で `data <semantic Data>` を持つ。持つ場合、その群に結ぶ属性は**そのDataの属性に限る**。別Dataの属性は `STANDARD_BINDING_GROUP_DATA_MISMATCH` として拒否する。これは名前一致の防止であり、Data間の変換は既存のRelation・Mapping・Operatorに委ねる。Dataを宣言しない群は、Applicationのsemantic scope内の属性を受けける。

### 3.8 alias：同一参照を複数の項目へ

同じ値を複数の項目が要求するとき、属性を複製せず**alias**で同じ参照を指す。

```text
item subject.subjectId of principal.principalId
item principal.subjectId of tei.std.login/subject.subjectId
```

- `of <group>.<item>` は同じ部品内の結合項目を指す。
- `of <component>/<group>.<item>` は `requires` で宣言した部品の項目を指す。別部品のBindingを同じApplicationから引き、その属性を共有する。
- aliasは属性を第二のDataへ複製しない。応答の `aliasOf` が参照元を示す。`attribute` は解決後の属性1件だけである。
- `attribute` と `of` の同時指定、aliasの循環、存在しない項目、`requires` に無い部品へのalias、別部品Bindingの未解決は、それぞれ診断する。アプリケーションの順序や入力順で解決先を選ばない。
- aliasの型検査は、解決後の属性に対して行う。項目の要求型と属性の宣言型が完全一致しなければ、まず完全一致の不一致として扱う。両者の基底型が一致する場合は `STANDARD_BINDING_ITEM_TYPE_ALIAS_MISMATCH` として、別名型の差であることを名指す（自動受理はしない）。

### 3.9 部品間接続（requires）

部品は `requires <component> [v<version>] [optional]` で別の標準部品を前提にできる。解決は同じApplicationのBindingを引く。

- 必須の要求にBindingが無い、または相手Bindingが未解決なら、要求を`unresolved`とし、依存部品も`unresolved`にする（`STANDARD_BINDING_REQUIRED_COMPONENT_UNBOUND`）。
- 要求が版を名指し、解決した相手の版が違えば`STANDARD_BINDING_REQUIRED_COMPONENT_VERSION_MISMATCH`。
- `optional` の要求は `optional-absent` として応答に残し、依存部品の解決を止めない。不在を成功と読み替えさせない。
- 要求は推移的に解決しない。ApplicationのBinding集合の中でだけ読む。

### 3.10 機能の合成（Capability・Pattern・Validation）

標準機能は、既存の意味宣言を**名前で参照**でき、解決は存在と適合だけを読む。呼出し・受理・Effectは行わない。

| 参照 | 検査 |
| --- | --- |
| `capability <id>` | Worldに意味Capabilityがあるか。Effectの有無を応答に写す。無ければ`STANDARD_BINDING_CAPABILITY_UNKNOWN` |
| `pattern <id>` | ApplicationがPatternを宣言しているか。`intent`との適合（queryはbrowse/record/reference/header-detail、commandはcommand）を見る。不適合は`STANDARD_BINDING_PATTERN_INTENT_MISMATCH` |
| `validation <id>` | Worldに意味Validationがあるか。既存の`semantic.ProjectRuleDirectReads`で直接読む属性（対象属性・比較属性・GroupBy・Operator入力のうち属性）を求め、そのすべてが機能の入力・出力群で結合されているか。リテラル入力は属性として数えない。未結合は`STANDARD_BINDING_VALIDATION_ATTRIBUTE_UNBOUND`、Operator規則の参照が解決できない場合は`dependency-unresolved`として注入しない |

合成の結果は `FunctionReport.composition` に `kind`・`id`・`status`・`detail` として載る。`status: declared` は「宣言が存在し、この機能の項目と矛盾しない」であり、適合試験や実行権限ではない。合成できない参照がある機能は `injected` にしない。ValidationがRelationを名指す場合、そのRelationの実際の読み取り・被覆はqualifyしない（`detail`に「relation read not qualified」と残す）。宣言上の直接属性の一致を、関係全体の整合や実行時の読み取りの証明へ広げない。

**専用Binderを増やさない。** 新しい標準業務領域を足すときも、Capability・Pattern・Validation・Query・Operatorという既存の意味契約へ名前で接続する。領域ごとの専用解釈器を追加しない。

**Data Scriptは所有しない。** データ側の規則は既存の意味Validation（とそのOwner #1129のData Script）が持ち、本機構はそのIDを`validation`で参照して「機能が読む属性に適用されるか」だけを確かめる。Data Scriptの構文・保存・実行段階をこの機構で作り直さない。スクリプトの適用条件が機能の項目群と対応しない場合は、その参照を未解決として残す。

### 3.11 不足項目の補完候補

未結合の項目には、同じWorldの既存属性から**候補**を返す（`proposals`）。候補は項目群のData・要求型・roleを満たす属性で、既に他の項目へ結合済みの属性は「alias候補」として理由に記す。

- 候補は応答の読み取りであり、結合ではない。状態（`partial`/`unresolved`）を変えない。
- 候補を採用するにはBinding（Source）を明示的に編集する。AIやConsumerが候補を自動適用してはならない。
- 候補が無いことは「属性が存在しない」の証明ではなく、このWorldの宣言の中に適合するものを見つけられなかった、という意味である。
- 候補の上限は決定的（属性ID順・最大5件）とし、入力順に依存しない。

### 3.12 Contextのkind

Contextは `kind`（`static`・`semantic`・`request`・`selection`・`operation`・`time`・`range`・`granularity`）を持てる。kindは値が何を位置づけるかの分類であり、解決規則を変えない。`application`・`semantic-scope`・`database-alias` の解決はkindと独立である。未知のkindは宣言検証で拒否する。

### 3.13 操作面への投影

注入された標準機能は、#1127の操作面（`tei operations`）に重ねます。`operations.DeriveOperationSurfaceWithStandardComponents` が、Applicationごとに injected な標準機能を1件の操作として加えます。第二の導出器は作りません。

- **origin で由来を分ける**。`derived`（標準CRUDの導出）、`declared`（Application自身の宣言Pattern）、`standard-component`（部品から注入）の三つです。操作の識別子は標準機能 ID、target は部品 identity です。
- **自律区分は合成したPatternの種別から読む**。`query` が browse/record/reference/header-detail と合成していれば `unattended`、`command` は `human-gated`、対応しない意図も `human-gated` です。機能名やintentの文字列だけで無人を断定しません。
- **入力は結合済みの案件属性**。機能が入力群を持つ場合、その群で結合済みの属性を `inputs` に並べます。Bindingを二度導出しません。
- **Effect と capability**。機能が `capability` を名指せば `binding` へ写し、その capability が宣言する Effect を `effects` へ写します。呼出しも効果も確認しません。
- **gap で未成立を残す**。解決しないBinding、注入できない機能は `gaps` として報告します。宣言を動作する操作へ書き換えません。
- **互換性**。`DeriveOperationSurface(world, filter)` は従来と同一で、`tei operations` は既定で標準部品を含めます。標準部品を宣言しないWorkspaceの投影は従来とバイト一致です（回帰試験が固定します）。

### 3.14 入力の形（form）の投影

`standardcomponent.ResolveForms` は、注入された標準機能が利用者に求める入力を型付きの欄として投影します。`tei standard-bindings -form -workspace …` がこれを返します。

- **欄は入力群の宣言から作る。** 結合済みの属性からではありません。未結合の optional 項目も行として残り補完候補を伴うので、必須の要件が消えません。
- **属性と型は案件自身の宣言。** `attribute` は Semantic 属性、`type` はその属性が宣言する型、`control` はその型が示す操作（`std.date` → `date`）。alias はその primitive と同じ操作を得ます。レンダラは Semantic モデルを知る必要がありません。
- **CRUD の操作契約とは別の投影。** 標準機能は一つの Data を対象とする操作ではないため、`tei operation-form` はそれを拒否します。この投影がその位置を占めます。`injected` は実行許可ではなく、`required` は実行時の検査ではありません。

## 4. 解決の状態と診断

| 状態 | 条件 |
| --- | --- |
| `resolved` | 必須項目がすべて結合され、Contextがすべて解決され、全機能が注入可能 |
| `partial` | 必須項目は結合済みだが、optional項目だけが未結合 |
| `unresolved` | 部品/Application/版が不明、必須項目の未結合、型・role・scopeの不一致、Contextの未解決、未知の項目群/項目、または機能の入出力・Contextが未解決 |

同じ部品IDに複数版がある場合、Bindingの `version` が一つの版を選ぶ。版を省略できるのはカタログにそのIDの版が一つだけのときであり、複数版で省略したBindingは版不一致として拒否する。同じID・同じ版の重複宣言は、どちらの宣言も使用しない。

診断はコードとsubjectを返す。主なコード:

| コード | 意味 |
| --- | --- |
| `STANDARD_COMPONENT_INVALID` | 部品宣言が単体で不正（空の項目群、type/role欠落、未知の機能項目群など） |
| `STANDARD_COMPONENT_DUPLICATE` | 同じ部品identityが重複。どちらの宣言も使用しない |
| `STANDARD_BINDING_APPLICATION_UNKNOWN` | ApplicationがWorldに無い |
| `STANDARD_BINDING_COMPONENT_UNKNOWN` | 部品がカタログに無い |
| `STANDARD_BINDING_VERSION_MISMATCH` | 結合した版と部品の版が違う |
| `STANDARD_BINDING_DUPLICATE` | 同じApplication×部品、または同じ項目の重複 |
| `STANDARD_BINDING_GROUP_UNKNOWN` / `..._ITEM_UNKNOWN` | Bindingが部品の宣言に無い群・項目を名指す |
| `STANDARD_BINDING_ATTRIBUTE_UNKNOWN` / `..._ATTRIBUTE_OUTSIDE_APPLICATION_SCOPE` | 属性が存在しない、またはApplicationのSemanticUses外 |
| `STANDARD_BINDING_ITEM_TYPE_MISMATCH` / `..._ITEM_ROLE_MISMATCH` | 項目の要求型・roleと属性の宣言が一致しない |
| `STANDARD_BINDING_REQUIRED_ITEM_UNBOUND` | 必須項目が結合されていない |
| `STANDARD_BINDING_CONTEXT_UNKNOWN` / `..._CONTEXT_REQUIRED_UNBOUND` | 未知のContext、または必須Contextの未解決 |
| `STANDARD_BINDING_CONTEXT_DATABASE_ALIAS_UNKNOWN` / `..._CONTEXT_APPLICATION_MISMATCH` | aliasがApplicationに無い、applicationの値が一致しない |
| `STANDARD_BINDING_CONTEXT_SEMANTIC_SCOPE_MISMATCH` | 明示されたnamespace集合がApplicationの宣言と一致しない |
| `STANDARD_BINDING_FUNCTION_GROUP_UNRESOLVED` / `..._FUNCTION_CONTEXT_UNRESOLVED` | 機能の入出力群・Contextが未解決 |
| `STANDARD_BINDING_ALIAS_UNKNOWN` / `..._ALIAS_TARGET_UNRESOLVED` / `..._ALIAS_CYCLE` / `..._ALIAS_AND_ATTRIBUTE` | aliasの構文、解決先、循環、同時指定 |
| `STANDARD_BINDING_GROUP_DATA_MISMATCH` | 項目群のDataと属性の所属Dataが違う |
| `STANDARD_BINDING_ITEM_TYPE_ALIAS_MISMATCH` | 要求型と属性型が完全一致せず、基底型だけが一致する |
| `STANDARD_BINDING_REQUIRED_COMPONENT_UNBOUND` / `..._VERSION_MISMATCH` | `requires` の部品が同じApplicationで解決しない、または版が違う |
| `STANDARD_BINDING_CAPABILITY_UNKNOWN` / `..._PATTERN_UNKNOWN` / `..._PATTERN_INTENT_MISMATCH` / `..._VALIDATION_UNKNOWN` / `..._VALIDATION_ATTRIBUTE_UNBOUND` | 機能が名指す既存宣言の不在と不適合 |

診断は「宣言がどう違うか」であり、宣言の正しさ・業務上の妥当性を判定しない。

## 5. 標準業務部品の例

| kind | 代表的な項目群 | 代表的なContext | 標準機能の例 |
| --- | --- | --- | --- |
| `login` | principal（主体ID・表示名）、session（Session ID・主体・開始時刻） | `application`、`database-alias`、`clock` | ログイン面の開始、現在主体の照会 |
| `organization` | person（人物ID・名前）、assignment（人物・role・有効期間） | `application`、`semantic-scope` | 異動の登録、人物の照会 |
| `workflow` | case（Case ID・状態・担当）、transition（Case・Action・時刻） | `application`、`principal` | 遷移の要求、Caseの照会 |
| `job` | job（Job ID・種別・payload）、schedule（Job・期限）、outcome（Job・状態・終了時刻） | `application`、`database-alias`、`clock` | 投入、結果の照会 |

項目名は標準側の意味名であり、案件の列名ではない。案件はBindingで `personId` を `org.person.person_id` へ、`validFrom` を `org.assignment.valid_from` へ結ぶ。標準部品を別の案件へ移すとき、変えるのはBindingだけであり、部品の宣言と案件のSemantic Dataのどちらも書き換えない。

`credential` のような値は、本設計ではopaqueな項目として扱う。値の検証・配送・秘密管理は既存の認証境界が持つ。Bindingに秘密の実値を書く運用を本設計は推奨しない。

## 6. 個別化と差替え

- **項目の差**：案件ごとに属性名・型・roleが違う。Bindingが差分を吸収する。
- **Contextの差**：案件ごとにDatabase alias・時計・主体の決め方が違う。Contextの解決元を変える。
- **部品の版差**：同じ部品IDの新版が項目群を変えた場合、Bindingの版を更新し、未結合・型不一致を診断として出す。古いBindingを現行適合と読み替えない。
- **部品の差替え**：別Pluginが同じ部品identityを提供する場合も、BindingはApplication側に残る。Plugin選択はEnvironmentとPlugin Lockの責務であり、Bindingは選択済みと仮定しない。

## 7. 製品化への接続（未実施）

現行の参照実装はJSONの部品カタログとBindingを入力にする。製品化の順序案:

1. **DSL/loader**：`component` 宣言とApplication側の `bind standard-component` をParserへ追加し、`standard-components` と `standard-bindings` のsource rootからWorkspaceへ読む。**実装済み**。新しいCore概念ではなく、Application/Plugin宣言の外側の読み取り宣言として扱う。
2. **Plugin定義との照合**：Reportの `pluginAssociation` が、部品が名指すPluginの定義と版、Environmentの選択宣言を読み取り専用で示す。**実装済み**。同一IDの宣言版は `declaredVersions` に重複なく文字列順で示し、完全一致版があれば `declaredVersion` にその版を示す。不一致で候補が一版だけならその版を示し、複数なら単一の `declaredVersion` を示さない。`selected` はEnvironmentの互換major要求の存在を示すもので、実際の版選択・導入の判定や実行許可ではない。
3. **CLI**：`tei standard-bindings -workspace …` がWorkspaceの宣言を使い、`-components`/`-bindings` の両方を渡した場合はJSONを使う。`unresolved`のBindingが無く診断0件なら終了コード0、`unresolved`があれば1、入力不備は2（`partial`は0側）。**実装済み**。
4. **Standard Recipe / Function Patternとの接続**：#1127の標準機能導出と#2506のFunction Data Contextへ、注入された機能を同じOperation Surfaceで見せる。第二の導出器を作らない。**実装済み**（`operations.DeriveOperationSurfaceWithStandardComponents`。§3.13）。
5. **Plugin Lockとの関係**：部品の版はPlugin Lockとは別の意味契約として固定する。同じPlugin版でも部品宣言が変わればBindingの再確認が必要になる。**未決**。
6. **Target Generatorとの接続**：`tei target`（Go Target Generator）が、ビュー・`tei standard-bindings`・操作面と同じ `standardcomponent.Resolve` を**一回だけ**呼び、標準機能ごとの解決状態と、このターゲットがそれを運ぶかを `standardFunctions` として返す。Goターゲットは規則を運び注入標準機能は運ばないため、解決済みは `STANDARD_FUNCTION_NOT_CARRIED`、未解決は `STANDARD_FUNCTION_UNRESOLVED`、機能が名指す検証は `STANDARD_VALIDATION_CARRIED`／`NOT_CARRIED` で表す。`-rule` で名指した規則を未解決の標準機能も名指していれば生成前に拒否する。解決結果は入力記録の既存 `externalInputs`（`standard-components`）にfingerprint付きで載る。**実装済み**（`internal/targetgen/standard_component.go`）。**第二の解決器・新しい記録欄・新しい操作面導出器は作っていない。** 標準機能そのものを生成アプリへ下げることは未実装で、本接続は「黙って欠落させない」報告と拒否までである。

この順序は提案であり、DSLの構文・所有権・CLI名は未決である。

## 8. 受入

参照実装で確認したこと:

- 4種類（login/organization/workflow/job）の部品を同じApplicationへ結び、4つのApplicationBindingが`resolved`になる。
- 各項目群のrequired項目がcanonical IDの属性へ結ばれ、optional項目は未結合でも機能を止めない。
- Context `application` / `semantic-scope` / `database-alias` の解決と、`principal` / `clock` のopaque参照。
- required項目の欠落、型不一致、Application scope外の属性、未知の項目群/項目、未知のContext、版不一致、重複が、それぞれのコードで診断される。
- 項目群の`data` scope外の属性が`GROUP_DATA_MISMATCH`で拒否される。
- 同一部品内aliasと、`requires` で宣言した部品を跨ぐaliasが、同じ属性1件へ解決される。aliasの循環、未宣言部品へのalias、同時指定が拒否される。
- `requires` の必須部品が無い・未解決・版違いの場合に診断され、`optional` は`optional-absent`として残り解決を止めない。
- 機能が名指すCapability・Pattern・Validationの存在と適合を読み、未知または不適合なら`injected`にしない。Patternの種別と`intent`の不適合を名指す。
- 未結合項目の補完候補が同じData・型・roleから返り、状態を変えない。
- 注入済み機能が操作面に `origin: standard-component` で現れ、自律区分は合成Patternの種別から決まる。`query`＋browseは`unattended`、`command`は`human-gated`。標準部品を宣言しないWorkspaceの投影は従来と一致する。
- 同じ入力から同じJSONのReportを返す。
- `AuthorityLimits` が、選択・実行許可・意味受理を主張しないことを応答に残す。

実行した確認:

```sh
go test ./internal/standardcomponent ./internal/syntax ./internal/workspace ./tools/reference-standard-component-binding
go test ./cmd/tei -run 'TestStandardBindings'
go vet ./internal/standardcomponent ./internal/syntax ./internal/workspace
go run ./cmd/tei ael check -root . -format text
```

参照CLIはfixtureで終了コード0と4 ApplicationBinding・8 standard function・診断0件を独立Expectedで確認する。`examples/standard-components` は同じlogin部品を `portal`（`resolved`）と `back_office`（optional項目のみ未結合の`partial`）が別のDatabase alias・時計で使うことを確認する。`internal/workspace/testdata/standard-composition-workspace` は、`requires`・同一部品alias・部品間alias・`data` scope・機能のCapability/Validation合成をDSLで宣言し、`tei standard-bindings` が診断0件で `login: resolved`・`organization: partial`（optionalの`validTo`のみ未結合）を返すことを確認する。これは合成WorkspaceとJSON/DSL宣言の範囲であり、実Plugin・実DB・実Host・実認証の確認ではない。

製品段階で別に確かめること:

- 実WorkspaceのSource Indexと部品宣言の対応、DSLの再読込み・版差。
- Plugin定義・Environment・Plugin Lockとの照合。未選択Pluginの部品を`resolved`と表示しないこと。
- 実Function Contextとの接続、実ProviderのRead、実Effectの有無、独立Observation。
- 認証・組織・権限の既存境界を迂回しないこと。`login` のinjectedをログイン成功と表示しないこと。

## 9. 未決

- 部品宣言の正式なDSL構文とOwner。`component` をトップレベルにするか、Plugin定義の一部にするか。
- `type` と `role` の優先順位。両方宣言された場合の不一致をどちらが所有するか。
- Context値の解決元をApplication、Environment、Hostのどこに置くか。秘密の参照形式。
- 部品の版とPlugin Lockの関係。同じ部品identityを複数Pluginが提供する場合の選択規則。
- 標準kindの閉集合と拡張方法。未知kindを`unknownKind`として残す現在の扱いを製品で維持するか。
- 属性のscope判定を`SemanticUses`だけで足りるか。Relationを跨ぐ項目（親子の明細）を項目群でどう表すか。
- aliasの深さの上限と、循環を含む深いalias連鎖の提示方法。
- `proposals` をAI/Consumerが提示するときのUI・CLI表現と、採用操作をどのOperationへ結ぶか。
- 機能の`capability`/`pattern`/`validation` 参照を、既存のOperation Surface・Function Data Contextへ同じIDで接続する経路。

