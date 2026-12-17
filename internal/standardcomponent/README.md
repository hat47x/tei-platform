# 標準業務部品の意味的バインディング

`internal/standardcomponent` は、プラグインが提供する標準業務部品（ログイン、組織、ワークフロー、ジョブ等）を、案件固有の Application の Semantic Data・属性へ結ぶ読み取り専用の契約です。

## 何を結ぶか

標準業務部品は三つを宣言します。

| 宣言 | 内容 |
| --- | --- |
| `ItemGroup` | 部品が受け取る・返す項目の意味的な組（項目群）。各 `Item` は semantic type、role、multiplicity、required を持つ |
| `Context` | 部品を注入する時点で必要な値。`application`、`semantic-scope`、`database-alias` は Application の宣言から解決し、それ以外は Binding の値をそのまま参照する |
| `Function` | 部品が注入する標準機能。input/output は項目群を名前で参照し、必要とする Context を列挙する |

Application 側の `Binding` は、どの項目群のどの項目を、どの Semantic 属性で満たすかと、Context の値を宣言します。属性は canonical ID で指定し、列名や画面項目名では一致させません。

## 解決の結果

`Resolve` は宣言だけを読み、次を返します。

- 項目群ごとの `resolved` / `partial` / `unresolved`。required 項目が結ばれなければ `unresolved`、optional だけが未結合なら `partial`。
- Application 全体の状態。要求された Context が解決できなければ `unresolved`、必須項目・機能が揃えば `resolved`。
- 注入される標準機能と、その入力・出力に結ばれた属性、Context の値と出所。
- 機能が名指す既存宣言（Capability・Pattern・Validation）の `composition`（存在と適合だけ）。
- `requires` の部品が同じ Application の Binding で解決したか（`resolved` / `optional-absent` / `unresolved`）。
- 未結合項目の補完候補（`proposals`）。候補は結合ではなく、状態を変えない。
- 診断。未知の部品・版不一致・未知の項目群/項目/属性・Application の semantic scope 外・型/role 不一致・必須項目欠落・Context 不在・alias の循環/未解決・`requires` 不在・合成参照の不適合を、コードと subject で返す。

`Injection: injected` は「宣言上、必須の項目と Context が揃い、名指した既存宣言と矛盾しない」ことだけを意味します。プラグインの選択・導入・解決・実行許可・Effect・意味受理ではありません。`AuthorityLimits` がこの境界を応答自身に残します。

## 意味を複製しない結合

- **項目群の Data scope**：`item-group principal data auth.principal { ... }` のようにDataを宣言すると、その群の属性はそのDataのものに限られます。別Dataの属性は `STANDARD_BINDING_GROUP_DATA_MISMATCH`。
- **alias**：同じ値を二つの項目が要求するときは、属性を複製せず `item subject.subjectId of principal.principalId` と書きます。`of <component>/<group>.<item>` は `requires` で宣言した部品の結合項目を指します。解決後の属性は1件で、`aliasOf` が参照元を示します。
- **型**：要求型と属性型は完全一致が原則です。基底型だけが一致する場合は `STANDARD_BINDING_ITEM_TYPE_ALIAS_MISMATCH` として別名型の差を名指し、自動受理はしません。
- **部品間接続**：`requires tei.std.login v1.0.0` で別部品を前提にできます。必須の要求が同じApplicationで解決しなければ依存部品も`unresolved`。`optional` は `optional-absent` として残り、解決を止めません。
- **機能の合成**：`function auth.login { ... capability auth.session.start validation auth.session.started_at_required }`。存在と適合を読むだけで、呼出しもEffectも行いません。
- **Context kind**：`context clock kind time`。値が何を位置づけるかの分類で、解決規則は変わりません。

専用のBinderは増やしません。新しい標準業務領域も、既存のCapability・Pattern・Validation・Query・Operatorへ名前で接続します。

## 境界

- プラグインを選択・導入・有効化・起動しない。
- 機能を実行せず、Effect も観測しない。
- Semantic の受理や Source の真正性を確認しない。
- Context の値を解決・検証・秘密管理しない。`database-alias` だけは Application が宣言した alias と照合する。
- World の検証（`validation.Validate`）を代替しない。未検証の World でも宣言上の結合を読めるが、その結果を意味の受理と読み替えない。

## 使い方

```go
report, err := standardcomponent.Resolve(world, components, bindings)
```

`world` は `ir.World`、`components` は部品宣言、`bindings` は Application の結合宣言です。同じ入力からは同じ JSON の Report を返します。

実例は [参照CLI](../../tools/reference-standard-component-binding/README.md) の fixture にあります。試験は次で実行します。

```sh
go test ./internal/standardcomponent ./tools/reference-standard-component-binding
```

## 製品CLIとDSL

Workspace manifest の `standard-components` と `standard-bindings` のsource rootに `.tei` で宣言できます。loaderは宣言を読むだけで、解決は行いません。

```text
component tei.std.login v1.0.0 {
    plugin tei.auth.standard v1.0.0
    kind login
    item-group principal {
        item principalId type std.identifier multiplicity one required
    }
    function auth.current_subject {
        intent query
        output principal
    }
}

bind standard-component tei.std.login v1.0.0 {
    application case_workbench
    item principal.principalId -> auth.principal.principal_id
}
```

`tei standard-bindings -workspace <dir>` がWorkspaceの宣言を解決します。`-components` と `-bindings` の両方をJSONで渡す経路もあります。`unresolved`のBindingが無く診断0件なら終了コード0、`unresolved`があれば1、入力不備なら2です（`partial`は必須項目とContextが揃っており0側です）。

## 操作面への投影

解決済みの注入機能は、製品の操作面 `tei operations` にも現れます。`operations.DeriveOperationSurfaceWithStandardComponents`（`tei operations` が既定で使う）が、Applicationごとに injected な標準機能を1件の操作として重ねます。

- `origin: standard-component` が、標準CRUDの導出（`derived`）とApplication自身の宣言Pattern（`declared`）とを区別します。
- 自律区分は、機能が合成するPatternの種別から読みます。`query` が browse/record/reference/header-detail と合成すれば `unattended`、`command` は `human-gated`、対応しない意図も `human-gated` です（推測しません）。
- 機能が入力群を持つ場合、その群で結合済みの案件属性を `inputs` に並べます。Bindingを再度導出しません。
- 解決しないBinding、注入できない機能は `gaps` として報告します。宣言を動作する操作へ書き換えません。
- `summary.injected` が件数を数えます。

`reference/workspace` のように標準部品を宣言しないWorkspaceでは、投影は従来と同一です（`tei operations` の回帰試験が固定します）。

## 入力の形（form）の投影

`ResolveForms` は、注入された標準機能が利用者に求める入力を、型付きの欄として投影します。`tei standard-bindings -form -workspace <dir>` がこれを返します。

- 欄は**入力群の宣言**から作ります（結合済みの属性からではありません）。未結合の optional 項目も行として残り、補完候補を伴います。必須の要件が消えません。
- `attribute` は案件自身の Semantic 属性。`type` はその属性が宣言する型で、`control` はその型が示す操作（`std.date` → `date`）。alias はその primitive と同じ操作を得ます。レンダラは Semantic モデルを知る必要がありません。
- `proposals` は未結合項目の候補です。採用は Source の明示的な編集を要し、投影は選びません。
- `context` は機能が必要とする値と、その出所（`application` / `binding`）と `kind` です。

form は CRUD の操作契約とは別の投影です。標準機能は一つの Data を対象とする操作ではないため、`tei operation-form` はそれを拒否し、この投影がその位置を占めます。`injected` は実行許可ではなく、`required` も実行時の検査ではありません。

