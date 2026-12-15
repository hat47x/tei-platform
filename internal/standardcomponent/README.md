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
- 診断。未知の部品・版不一致・未知の項目群/項目/属性・Application の semantic scope 外・型/role 不一致・必須項目欠落・Context 不在を、コードと subject で返す。

`Injection: injected` は「宣言上、必須の項目と Context が揃った」ことだけを意味します。プラグインの選択・導入・解決・実行許可・Effect・意味受理ではありません。`AuthorityLimits` がこの境界を応答自身に残します。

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

