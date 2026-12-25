# 標準Recipeの構成状態：少量の宣言から、どこまで機能になるかを読む

- 状態: **実装済みの読み取り専用投影**。`tei recipes` と `internal/operations` の `DeriveStandardRecipes` が現行mainに入る版（規則v10、`replacements`・`conflicts`・`unreached`・`next`・`proposals`（coverage順・順位の範囲を明示）、**宣言だけの操作を carried に数えない**（W3-F1、#8608）、**キーで行を指せないDataは行の操作を carried に持たない**（#8563）を含む）の設計記録である。実行・権限・画面生成・Recipeの上書き規則は**この文書では決めない**。
- 関連: [#1127](https://github.com/hat47x/tei-platform/issues/1127)（Data-firstから標準CRUDまで）、[#3796](https://github.com/hat47x/tei-platform/issues/3796)（標準構成の製品受入）、[#5862](https://github.com/hat47x/tei-platform/issues/5862)（Recipe更新で案件の明示設定を失わない）、[#5931](https://github.com/hat47x/tei-platform/issues/5931)（P番号からRecipeへ到達する手段）
- 前提: [標準CRUDの導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)、[操作面の導出](OPERATION_SURFACE_DESIGN_2026-11.md)（特に §14 W3 と「追記（2026-11-07）」）、[Application Pattern v1](APPLICATION_PATTERN_V1_DESIGN.md)、[モデル駆動パターンの保証境界](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)
- 参照実装: [操作とPatternの突き合わせ](../../plan/evidence/OPERATION_PATTERN_CROSSWALK_REFERENCE_2026-11-07/README.md)（W3の対応表を試した記録）

## 1. 解く問い

TEIの標準化の目的は、**少量の宣言から実用的な機能を構築できること**である。ところが現行の読み取り専用コマンドは、問いが細かく分かれていた。

| 既存のコマンド | 答える問い | 答えない問い |
| --- | --- | --- |
| `tei operations` | どの標準操作が導出されたか | そのDataは機能としてどこまで使えるか、次に何を宣言すれば増えるか |
| `tei operation-contract` | 操作**一つ**の型付き契約 | 複数Dataの構成状態、宣言との対応 |
| `tei operation-form` | 操作**一つ**の画面材料 | 同上 |
| `tei view` / `tei inspect` | 意味・投影の全体 | 導出との突き合わせ |

設計者は、宣言を一つ足すたびに複数コマンドの出力を頭の中で突き合わせる必要があった。`tei recipes` はその突き合わせを**一つの投影**にまとめ、**「どこまで機能になっていて、次に何を宣言すれば一つ増えるか」**をData単位で返す。

## 2. 何を返すか

一つの応答は、Applicationごと・Dataごとに次の一組を返す。

| 欄 | 内容 |
| --- | --- |
| `operations` / `operationIds` | そのDataに**標準導出が担っている**操作種別とID（操作面のうち `origin` が `derived` または `overridden` の操作）。**宣言だけの操作（`origin=declared`）は数えない**。宣言は `declarations` と `gaps` に残る（§3.1.1） |
| `declarations` | そのDataを名指している宣言済みPattern（`pattern`・`kind`・`via`・`subject`） |
| `replacements` | そのDataで宣言が置換した導出操作（`kind`・`pattern`）。操作面の`origin=overridden`を写す。**置換は導出操作を消さない** |
| `conflicts` | そのDataの一つの操作を二つの宣言が争っている報告（`kind`・`detail`）。**この投影は解決しない** |
| `gaps` | 操作面が返した未解決をそのまま。語彙を増やさない |
| `state` | `usable`（`list`と`read`が揃う）・`partial`（一部のみ）・`blocked`（導出ゼロ） |
| `nextStep` | 未解決のうち操作種別の順序で最初の一つ。無ければ**付かない** |
| `basis` | どのaliasとpersistence mappingから導出したか |

`via` は宣言がDataをどう名指したかを示す。`data`（`browse`・`record`）、`relation`（`reference`・`header-detail`はRelationのtarget Data）、`capability`（`command`はCapabilityの効果の対象Data）。

さらに、**どのDataにも並べられなかった宣言**を `unreached` に列挙する（`application`・`pattern`・`kind`・`subject`・`reason`・`detail`）。`subject` は宣言が名指したData・Relation・Capabilityで、何も名指していなければ空である。

| `reason` | 意味 | `subject` |
| --- | --- | --- |
| `relation-unresolved` | 名指したRelationがこのWorkspaceに無い、またはtargetを宣言していない | Relation ID |
| `capability-without-effect` | `command`のCapabilityがDataへの効果を宣言していない（導出される書込み操作が無い） | Capability ID |
| `no-persistence` | 宣言が名指したDataに、そのApplicationのaliasから届くpersistence mappingが無い | Data ID |
| `missing-semantics` | 宣言が必須の対象（`data`・`relation`・`capability`）を名指していない、または名指したDataがWorkspaceに無い | 名指した値、無ければ空 |
| `unsupported-kind` | 本規則が読む五種類（`browse`・`record`・`reference`・`command`・`header-detail`）以外のKind | 空 |

**`unreached` は宣言の誤りを判定しない。** 効果を持たない `command` やpersistence mappingの無い `reference` は宣言の**状態**であり、本投影はその状態が機能導出に届かないことを理由付きで述べるだけである。理由は宣言の読みから決まり、`detail` にその読みを書く。並べられた宣言は `declarations` に、並べられなかった宣言は `unreached` に入り、**黙って消える宣言は無い**。

#### 実在の Workspace での語彙の現れ方（2026-12-12 実測）

上の2つの語彙は閉じた語彙である。**閉じていることと、実在の Workspace がその語を出すことは別**なので、shipped の実 Workspace と、`reference/workspace` の写しへの最小の宣言変更で測った結果を書く（生データと条件は[実測の記録](../evidence/RECIPES_VOCABULARY_COVERAGE_2026-12-12/README.md)）。

| 語彙 | shipped の実 Workspace で観測 | 実宣言から届く条件 |
| --- | --- | --- |
| `usable` | **観測する**（`reference/workspace`・手順書の作業領域のほか、`stock-ledger`・`shop-catalog`・`xtea-lowcode`・`regulation-governance`） | Persistence mapping から `list` と `read` が導出される |
| `partial` | **v7の実測では観測した**（規則v8では下記の `blocked` 側へ移る組がある） | **届く**: データベース別名を `access write`（書き込み専用）にすると `list` の導出が止まり、書き込み側（または主キーの無い mapping では `read` のみ）の組が `partial` になる |
| `blocked` | **v7では観測しなかった**（規則v8では、主キーの無い mapping と書き込み専用別名の組で観測する） | v7では、宣言だけの read を数えて `partial` と読んでいたため carried ゼロの組が見えなかった。規則v8は carried（`derived`/`overridden`）だけで数えるので、その組は `blocked` になり得る（実 CLI の記録は[規則v8 の実 CLI 記録](../evidence/RECIPES_V8_DERIVED_ONLY_2026-12-13/README.md)） |
| `relation-unresolved` | **観測しない** | **届く**: `reference` pattern が存在しない Relation を名指す |
| `capability-without-effect` | **観測する**（`reference/workspace`） | `command` の Capability が効果を宣言しない |
| `no-persistence` | **観測する**（`reference/workspace`・`regulation-governance`・`first-capability-effect`） | 宣言が名指した Data への mapping が無い |
| `missing-semantics` | **観測しない**（`unreached` の理由としては） | **届かない**: 必須の対象を名指さない宣言・Workspace に無い Data を名指す宣言は、ローダーが `WORKSPACE_LOAD_FAILED` で拒否するため、規則が見る前に止まる。**構成の `gaps` の理由としては届く**（主キーの無い mapping で `read:missing-semantics`） |
| `unsupported-kind` | **観測しない** | **届かない**: ローダーの Pattern kind の語彙が本規則の読む五種類と同じで、語彙外の Kind は `WORKSPACE_LOAD_FAILED` で拒否される |

**この表が語彙の当否を決めない。** `missing-semantics`・`unsupported-kind`・`blocked` を語彙から外すかは設計の判断である。投影は合成の World を直接受けられるため、これらは API 契約として閉じたまま保ち得る。ここに書いたのは、**読み込み可能な実 Workspace の経路でどの語が現れるか**という事実だけである。`


## 3. 何を導出し、何を導出しないか

### 3.1 操作は再導出しない

`operations` は既存の `DeriveOperationSurface` の出力をDataで束ね直したものだけである。二つ目の導出規則を作らない。したがって、操作面の規則が変われば `tei recipes` も同じだけ変わる。**束ねるときに `origin` で絞る**: 数えるのは `derived` と `overridden` だけで、`declared` は数えない（§3.1.1）。

### 3.1.1 宣言だけの操作は carried に数えない（規則v8、W3-F1、#8608）

`origin=declared` の操作は、標準導出がそのDataを担っているのではなく、**宣言が担っている**設計意図である。これを `operations` に数えると、次の二つの読みが誤りになる。

- 主キーの無い Data に `record` を宣言しただけで `list`+`read` が揃い、`usable` と表示される（実際には標準導出は `list` しか担っていない）。
- 書き込み専用の別名の下で標準導出が何も担っていない Data に、宣言だけの操作が載り、`partial` と表示される（実際には carried ゼロ）。

規則v8 は、`operations`/`operationIds` とそこから計算する `state` を **carried（`derived`|`overridden`）だけ**で作る。宣言だけの操作は `declarations` と `gaps` に残り、消えない。`replacements` と `conflicts` の写しは変えない（§3.2）。`summary` は composition から集計し直すので、集計の側に二つ目の `origin` 判定を足さない（一つの事実は一か所）。

**v7 の出力は v7 として読む。** v7 の raw は書き換えない。v7 で `usable`/`partial` だった組のうち、宣言だけの操作に依存していたものは、v8 では `partial`/`blocked` になり得る。v8 の実測は別の記録として残す（[規則v8 の実 CLI 記録](../evidence/RECIPES_V8_DERIVED_ONLY_2026-12-13/README.md)）。

**規則v10（#9412）。** 操作面の規則v7は、ApplicationのAliasとMappingの組を読取用と書込用に分ける。どちらかに複数候補があれば、その方向の標準操作は導出せず、候補を示す。構成の根拠にも両方向の候補を残す。一覧と単票が成立すれば、書込が曖昧でも閲覧は usable になる。実行先や権限の保証は含まない。

**規則v9（#8563）。** 行を識別するキーの属性が未宣言か、型がないか、保存されていないDataは、操作面の規則v6で `list` だけを導出する。構成はそれを写すので `partial` になり、`nextStep` は `unresolved-identity-key` を指す。以前は `usable` と答え、契約はその操作をすべて拒否していた。v8 の出力は v8 として読む。

**型のない属性の境界（v10でも変わらない）。** 保存される属性に型がないと、その属性がキーかどうかに関係なく、契約は出力の型を示せないため `list` も拒否する。操作面と構成は出力の型を見ないので、操作面は `list` を示したままになる。型を宣言すれば解消する。

### 3.2 宣言の置換は操作面から写すだけで、この投影は決めない

W3（宣言と導出の優先順位）は[操作面の設計](OPERATION_SURFACE_DESIGN_2026-11.md)（§7・追記2026-11-07・追記2026-12-09）で**実装済み**である（操作面の規則v3）。本投影は**二つ目の優先規則を作らない**: Dataの操作面から `origin=overridden` と `overriddenBy` を読み、`replacements` に `kind` と宣言IDを写す。二つの宣言が同じ操作を争っている場合は操作面の `conflicts` を `conflicts` に写し、**この投影はどちらも選ばない**。`authorityLimits` に `a-replacement-is-copied-from-the-operation-surface-and-does-not-remove-the-derived-operation` と `a-conflict-is-reported-and-never-resolved-by-this-projection` を必ず含め、この境界を応答自身に書く。置換された導出操作（`origin=overridden`）は carried であり、`operations` / `operationIds` から消えない（置換は「誰がその操作を担うか」の読みであって、操作の不在ではない）。

### 3.3 効果を持たない `command` はDataを名指さない

Capabilityが `effect` を宣言していない `command` は、この投影ではどのDataにも付かない。既定値で埋めない。参照Workspaceの `order_entry.submit_order` はこの形で、`declarations` に現れず、**`unreached` に `capability-without-effect` として理由付きで現れる**（参照実装の[観測](../../plan/evidence/OPERATION_PATTERN_CROSSWALK_REFERENCE_2026-11-07/README.md)と同じ読み）。

### 3.4 `unreached` は黙って消えない

規則v1では、並べられない宣言はどこにも現れなかった。`reference` が名指すDataにpersistence mappingが無い場合（参照Workspaceの `repair_intake.customer_reference` と `order_entry.customer_reference`）や、`command` のCapabilityが効果を宣言していない場合、そのApplicationの応答は**空のcomposition一覧だけ**になり、設計者は「宣言が足りない」以外の何も読めなかった。規則v2はこれを直す。

- 並べられなかった宣言は必ず `unreached` に入る。応答に現れない宣言は無い。
- `reason` は五つの閉じた語彙である（§2の表）。
- `unreached` を空にする場合も `[]` として述べる。欠落と「無い」を区別する。

### 3.5 `nextStep` は助言を発明しない

`nextStep` は `gaps` の要素の一つを選ぶだけで、新しい理由を書かない。順序は操作種別（`list` < `read` < `create` < `update` < `retire`）、次に種別名と理由で決まる。未解決が無ければ `nextStep` は**付かない**。空の助言で「次はこれ」と言わない。

`unreached` は `nextStep` と別の欄である。`nextStep` は**Dataの導出を一つ増やす**ための未解決を指し、`unreached` は**Dataに届かなかった宣言**を指す。同じ宣言が両方に現れることはない。

### 3.5.1 `next` は診断を次の一手に変える

`unreached` の各要素は `reason` で止まった理由を述べるが、それだけでは「では何を書けばよいか」は読めない。規則v3は、要素ごとに**一つだけ** `next` を付ける。

```json
"unreached": [{
  "pattern": "repair_intake.customer_reference",
  "reason": "no-persistence",
  "next": {
    "kind": "persistence",
    "subject": "customer.customer",
    "elements": ["customer.customer", "master_data"],
    "where": "master_data",
    "detail": "adds the persistence mapping for customer.customer, which turns its unreached declarations into a usable composition with list and read",
    "basis": "the declaration names customer.customer; no persistence mapping for it is reachable through the application's database aliases"
  }
}]
```

`next` は次を守る。

| 規則 | 意味 |
| --- | --- |
| **要素を発明しない** | `elements` と `where` に入るのは、Workspaceが既に宣言している要素だけである。`where` が決まらなければ**空**にし、名前を作らない（`TestStandardRecipesNextProposalNamesOnlyExistingElements`が、どのデータベースも名乗らないnamespaceで固定する） |
| **Sourceを書かない** | `next` は宣言の**種類**と対象を名指すだけで、`*.tei`を生成しない。適用は#5862の担当である |
| **一つに限る** | 複数の候補を並べて選ばせない。`next` は一つの欄で、無ければ**付かない** |
| **判断をしない** | 「この宣言だけが正しい」とは言わない。`basis` に読みの根拠を書き、`detail` に**この応答で何が変わるか**だけを書く |
| **決められないときは付けない** | 対象を名指さない宣言・本規則が読まないKindは `next` を持たない。何についての宣言かを著者が決めるまで、対象は名指せない（`TestStandardRecipesDoNotProposeForUndecidableDeclarations`） |

`reason` と `next.kind` の対応:

| `reason` | `next.kind` | 名指す要素 |
| --- | --- | --- |
| `no-persistence` | `persistence` | 宣言が名指したData、そのnamespaceを既に名乗るデータベース |
| `capability-without-effect` | `effect` | そのCapability、それが既に挙げている入力・出力のData（重複は畳む） |
| `relation-unresolved` | `relation` | そのRelation。**targetは発明しない**（`elements` は空） |
| `missing-semantics` / `unsupported-kind` | （なし） | 対象が決まらないため付けない |

### 3.5.2 `proposals` は「書くべき宣言の数」を返す

`unreached` と `next` だけでは、設計者の問いに答えられない。**「宣言をいくつ書けばよいか」**である。同じ宣言が複数のApplicationの宣言を同時に届かせることがあるため、`unreached` の件数は残作業の件数ではない。

参照Workspaceでは `unreached` が3件、`next` も3件あるが、**実際に書く宣言は2つ**である。`customer.customer` へのpersistence mappingは `order_entry` と `repair_intake` の両方の宣言を同時に届かせる。

```json
"proposals": [
  { "kind": "persistence", "subject": "customer.customer", "where": "master_data",
    "clears": ["order_entry/order_entry.customer_reference",
               "repair_intake/repair_intake.customer_reference"],
    "applications": ["order_entry", "repair_intake"] },
  { "kind": "effect", "subject": "sales.order.submit", "where": "sales",
    "clears": ["order_entry/order_entry.submit_order"], "applications": ["order_entry"] }
],
"summary": { "unreached": 3, "proposals": 2 }
```

**例の並びは、§3.5.3で述べる被覆順（v5）である。** より多くの宣言を届かせる `persistence` が先に来る。アルファベット順（`effect` が先）ではない。

`proposals` は次を守る。

| 規則 | 意味 |
| --- | --- |
| **同一宣言は一つに畳む** | 同じ `kind`・`subject`・`where` の三つ組は同じ宣言である。`clears` に全対象を、`applications` に重複を除いたApplicationを並べる |
| **場所が違えば畳まない** | `where` が違えば別の宣言である。あるデータベースのmappingは、別のデータベースを必要とする宣言を届かせない |
| **`unreached` を置き換えない** | `proposals` は `unreached` の要約ではなく、別の欄である。どちらも読める。`next` の無い宣言は `proposals` に現れない |
| **数えるのは宣言だけ** | `summary.proposals` は残作業の件数（宣言の数）であり、`unreached`（宣言の状態）とは別の数である |

### 3.5.3 `rank` は被覆順であり、業務の優先順位ではない

`proposals` が2件以上あるとき、設計者は「どれから書くか」を読みたい。しかし、**どの作業が先に要るかは Owner の判断**（#3796）であり、投影が決められるものではない。v5はこの問いに、**判断ではなく事実**で答える。

| 欄 | 内容 |
| --- | --- |
| `rank` | 被覆順での位置（1始まり）。`clears` が多い宣言が先、同数なら `applications` が多い方が先、それでも同数なら `kind`/`subject`/`where` で安定化する |
| `basis` | その順位がどの数値から来たかを述べる。**`not which work matters first`** という語を必ず含む |

被覆順を選んだ理由は、それが**宣言についての事実**だからである。Workspaceに何件の未解決があり、一つの宣言が何件を届かせるかは、読み取れる数値である。業務上の重要度は読み取れる数値ではなく、読めないものを順序として返すことは、判断の偽装になる。

参照Workspaceでは、`persistence`（2件の宣言を2つのApplicationで届かせる）が `rank` 1、`effect`（1件）が `rank` 2になる。**アルファベット順なら `effect` が先になるため、順序が変わることは、この並びが名前順でないことの観測にもなる。**

`authorityLimits` に `next-step-names-one-derivation-gap-and-does-not-choose-an-implementation` が既にあるように、`rank` も実装の選択をしない。順序は「このWorkspaceで何件届くか」の逆順であり、Ownerが業務の優先順位を付けるときの入力に過ぎない。
### 3.5.4 順位の数えられる範囲は、順位と一緒に述べる

`rank` の数は、**報告している集合の中で**の数である。`-application` で絞った報告は、フィルタが残した宣言だけを数える。同じ宣言でも、Workspace全体では2件を届かせるのが、絞った報告では1件にしかならない。

v5までは `basis` が被覆の数だけを述べていたため、絞った報告の `rank: 1` が全体の1位と誤って読まれる余地があった。v6は `basis` に範囲を書く。

| 報告 | `basis` の範囲の語 |
| --- | --- |
| Workspace全体 | `The counts cover every application in this Workspace` |
| `-application X` で絞った報告 | `The counts cover application X only, because the report was filtered to it; the same declaration may reach more entries in other applications` |

**なぜ `rank` 自体は変えないか。** 絞った報告の中での被覆順は、その報告の中では正しい。変えるべきは「順位が何を数えているか」の明示であり、順位の値ではない。Node Consumer はこの語を検査する（`cover application X only` が無い絞った報告、`cover every application` が無い全体報告を拒否する）。
### 3.6 状態は実行可否ではない

`usable` は「`list` と `read` が導出された」以上の意味を持たない。Providerの存在、権限、効果、画面生成、同時更新の保証は別の資格である。`authorityLimits` の `composition-status-is-not-execution-authority` がその境界を明示する。

## 4. 独立Expected

`internal/operations/recipe_test.go` は合成fixture（4 Data: フル導出・keyless・read-only alias・relation経由）に対して、**fixtureの宣言から手で書いた**期待と応答を照合する。`cmd/tei/cli_recipes_test.go` は実CLIを起動し、参照Workspace（`reference/workspace`、`reference/model-driven-pattern/workspace`）の宣言から手で書いた期待と、封筒・`application`フィルタ・引数失敗の振る舞いを照合する。実装出力から期待を逆算しない。

| 期待 | 何を固定するか |
| --- | --- |
| Dataごとの操作種別 | 操作面の**carried**（`origin` が `derived` または `overridden`）の部分集合であること、順序が安定すること。宣言だけの操作を数えないことは `TestADeclaredOnlyOperationIsNotCarried`（R1: keyless の `sales.note` に `record` を宣言しても `operations` は `list` だけ、`partial`）と `TestAWriteOnlyAliasWithoutAKeyIsBlocked`（R2: 書き込み専用別名＋keyless で `operations` 空、`blocked`、宣言と gap は残る）が固定する |
| `state` | carried の `list`+`read` の有無だけで決まること（`sales.note` は `partial`）。**実在の宣言から `partial` に届くこと**は `TestStandardRecipesPartialIsReachableView` が固定する（`access write` の別名で `list` の導出が止まる）。**宣言だけの操作を数えない**ので、keyless＋書き込み専用別名の組は `blocked` になる |
| `nextStep` | 報告順ではなく操作種別順で選ばれること、`gaps` の要素と同一であること |
| `declarations` | `data`/`relation`/`capability` の三経路と `subject`、効果なし `command` が付かないこと |
| `replacements` / `conflicts` | 操作面の置換・衝突を写すこと、置換された導出操作（`overridden`）は carried として残ること（`TestAnOverriddenOperationStaysCarried` = R3）、宣言だけの操作は carried に数えないこと、衝突時にどちらも適用しないこと |
| `unreached` | 五つの理由語彙、`subject` が名指した値であること、空のとき `[]` であること、並べられなかった宣言が応答から消えないこと |
| 決定性 | 同じWorldから二回導出して同一になること |
| フィルタ | 絞るだけで広げないこと、未知のApplicationで空になること |

参照Workspaceでの実CLI期待（宣言から手で書いたもの）:

| Application | 期待 |
| --- | --- |
| `order_entry` | 2 composition（`sales.order`・`sales.order_line`、いずれも`usable`）。`sales.order` は list=recent_orders・read=order_record の置換、`sales.order_line` は同じRelationを名指す2つのheader-detail宣言の衝突（list・read）。`replacements` 2・`conflicts` 2。`submit_order` が `capability-without-effect`、`customer_reference` が `no-persistence` で `unreached` に各1件 |
| `repair_intake` | composition 0件。`customer_reference` が `no-persistence` で `unreached` に1件 |

## 5. 実行方法

```sh
go run ./cmd/tei recipes -workspace reference/workspace -application order_entry
go run ./cmd/tei recipes -workspace reference/model-driven-pattern/workspace
go test ./internal/operations -run StandardRecipes -count=1
go test ./cmd/tei -run TestRecipesCommand -count=1
```

引数誤りは他の読み取り専用コマンドと同じく、stdoutに一つの `INVALID_ARGUMENT` 封筒・終了コード2で答える。

### 5.1 「宣言一つで機能が一つ増える」ことの実測

この投影の目的は**少量の宣言から実用的な機能を構築できること**であり、その主張は次の形で測れる。参照Workspaceの `repair_intake` は `customer.customer` へのpersistence mappingを持たないため、`unreached` に `no-persistence` が1件出て `compositions` は0だった。**宣言を一つだけ**（`persist master_data.customer { ... }`）足すと、次のように変わった。

| | 足す前 | 足した後 |
| --- | --- | --- |
| `compositions` | 0 | 1（`customer.customer`） |
| `state` | — | `usable` |
| `operations` | 0 | 2（`list`・`read`） |
| `unreached` | 1（`no-persistence`） | 0 |

意味・Pattern・Applicationの宣言は変えていない。元の宣言 `repair_intake.customer_reference` は `unreached` から `declarations` へ移り、宣言自体は消えていない。

**この観測が示すのは「宣言の組が変われば投影が変わる」ことだけである。** `usable` は実行可否ではなく、足した表名・列名は合成であり、実DB・実Provider・画面・Ownerの意味受理は未検証のままである。記録と再現手順は[宣言一つで機能が一つ増えることの実測](../evidence/RECIPE_ONE_DECLARATION_DELTA_2026-12-03/README.md)、機械で固定した同じ観測は `TestStandardRecipesOneDeclarationBuysOneFunction` にある。

**追記（2026-12-11）: 初回利用者の手順書が使う Workspace 自体での同じ主張。** 上の観測は補助Application（`repair_intake`）のフィルタ付き読みで、差分は最小（0→1構成・2操作）である。手順書 [`docs/first-change.md`](../../docs/first-change.md) が編集する `reference/workspace` を**フィルタなし**で読むと、規則v7は未解決3件・提案2件・衝突2件を返し、rank 1 の提案（`customer.customer` の persistence、where `master_data`）が `order_entry` と `repair_intake` の二つの宣言を同時に解消する。その一枚を足すと構成は 2→4、未解決は 3→1、提案は 2→1 になり、`customer.customer` は二つのApplicationで `usable`（各 `list`・`read`）になる。衝突2件は報告のままで、宣言は衝突を選ばない。**一つの宣言が二つのApplicationへ同時に機能を増やす**ことを、手順書のWorkspaceで実測した。記録は[手順書が使う Workspace で、一つの宣言が何を買うかの実測](../evidence/RECIPES_JOURNEY_WORKSPACE_DELTA_2026-12-11/README.md)。機械で固定した観測は `internal/operations/recipe_journey_workspace_test.go`・`cmd/tei/cli_recipes_test.go`（`journey_workspace_whole`）・`internal/studiohost/recipe_view_journey_workspace_test.go`（投影・実CLI・Studioホスト経路の3層）。宣言を足す操作（Recipeの適用）は #5862 の担当で、本投影は適用しない。

## 追記（2026-12-10）: Studio側の読み取り専用表示の鎖が揃った

本投影を CLI の外から読む Studio 側の鎖が、実ブラウザーでの表示確認まで揃った。どれも本投影の読み取りであって、実行許可・生成・業務優先の決定を加えない。

- **ホスト経路**: `internal/studiohost` の `ViewRecipes`（read-onlyの6つ目、exposure分類 `read projection`）。CLI と同じ規則の投影を、allowlist解決・一つの導出の読み取りという同じホスト境界で返す（#7800）。実CLIとの同一読みを実DB Workspace（stock-ledger・shop-catalog）でも固定した（#7955・#8005）。

  **追記（2026-12-12）: ホスト経路は2つの範囲を持つ。** CLI は `-application` で一つのApplicationに絞り、省くとWorkspace全体を読む。ホスト経路も同じ2つの範囲を2つの契約として返す — `ViewRecipes(workspaceID, applicationID)` は一つのApplication（空のIDは引数誤りとして拒否）と、`ViewRecipesWorkspace(workspaceID)` はWorkspace全体。範囲は報告が名乗る（全体の報告は application を名指さず `summary.applications` を運び、提案の `basis` が「この報告の範囲内の数」と述べる）。全体の読みは、一つの宣言が複数のApplicationの宣言を同時に解消することを示せる唯一の範囲である。
- **読み解く共通形**: `cmd/tei-studio/assets/recipes-display.mjs`。`operation-form.mjs` と同じ形（ホストメソッド名と、封筒を読み解く純関数 `planRecipes`）。`usable` を実行許可と読ませない `authorityLimits` の確認、`state` の不変条件、`rank` の被覆順、`basis` の範囲語を検査し、問題を名指すだけで埋めない（#7887）。
- **Workbench セクション**: 「標準構成の状態」セクション。Application ID で読み込み、Dataごとの `state`・導出済み操作・未解決の理由・次に書く一つの宣言・被覆順の提案（`rank` と `basis` の全文）を表示する。`usable` は実行許可ではない、`rank` は被覆順であって業務優先ではない、順位の数はこの報告の範囲内の数、をセクションの冒頭に載せる。static composition の閉包に new-pin flow で載せ（#7909）、CI の browser smoke が表示を検収する。
- **依存解消**: W3 が操作面に宣言 `command` と `human-gated` を載せたとき、Studio 画面側の語彙が追随せず browser smoke が落ちた。実応答の実測で根因を確定し、語彙を追随させ、交差検査の静的盲点（宣言操作IDは変数で組み立てられリテラル読み取りに見えない）を塞いだ（#8098）。
- **実DB受入**: 実PostgreSQL 17.12 の使い捨てDB（`tei_stock_ledger_e2e`）で、実Workspace（stock-ledger・shop-catalog）に対して実DB受入試験が PASS（SKIP なし）、同じ実Workspaceで `tei recipes` の読みと決定性を実測した（`plan/evidence/RECIPES_REALDB_ACCEPTANCE_2026-12-09/`、#7929/#7938）。

残る範囲は、実Windowでの受入（Windows Stage2、#1824）と Owner の意味受理（#3796/#5862）である。本投影の読みは、その測定の入力を一つ増やす。
## 6. 今回の確定範囲と、次に決めること

**確定したこと**は、少量の宣言から**どこまで機能になっているか**と**次に何を宣言すれば一つ増えるか**を、既存の導出と宣言から一つの読み取り専用投影として返せること、そして**機能に届かなかった宣言も理由付きで応答から読めること**、その読みが独立Expectedで固定されていることである。新しいDSL構文、Recipeの保存形式、第二の導出規則は追加していない。

**決めていないこと**（既存の担当へ返す）:

- W3の上書き規則（宣言が導出を置き換えるか）は未決のまま。本投影はそれを前提にしない。
- Recipeを**適用**する操作（追加・既定値・案件差分・更新・解除）は[#5862](https://github.com/hat47x/tei-platform/issues/5862)の担当で、本投影は適用しない。
- P番号から配布パック・Recipeへ到達する目録は[#5931](https://github.com/hat47x/tei-platform/issues/5931)の担当。本投影はWorkspace内の宣言だけを読む。
- 画面生成・実Provider・実DB・Owner意味受理は、[モデル駆動パターンの保証境界](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)のU8・U1〜U12のまま。
- 標準Recipeの**製品受入**（中小規模案件の達成率）は[#3796](https://github.com/hat47x/tei-platform/issues/3796)の担当。本投影はその測定の入力を一つ増やすが、達成率を主張しない。
