# 標準業務部品の適用と個別化

状態: `tei standard-bindings` を通す合成例。実Pluginの選択・導入・実行、実DB、Effect、意味受理は確認しない。

## 確かめること

プラグインが提供する一つの標準業務部品を、二つの案件Applicationが別々のBindingで使う。部品の宣言（項目群・Context・標準機能）は一つのまま、案件ごとに変えるのはBindingだけである。

| Application | 結ぶ項目 | Context | 結果 |
| --- | --- | --- | --- |
| `portal` | 6項目（optional の `displayName` を含む） | `database-alias=portal`、`clock=clock.utc` | `resolved` |
| `back_office` | 5項目（`displayName` を結ばない） | `database-alias=back_office`、`clock=clock.local` | `partial` |

どちらも `auth.login` と `auth.current_subject` が `injected` になる。`back_office` の `partial` は、必須項目もContextも揃っており、optional項目だけが未結合という意味である。CLIの終了コードは、`unresolved`が無いため0になる。

## 実行

```sh
go run ./cmd/tei standard-bindings -workspace examples/standard-components
```

JSONで読むとき:

```sh
go run ./cmd/tei standard-bindings -workspace examples/standard-components -pretty=true
```

## 何が案件固有か

- 意味Dataは共通の `auth.Subject` と `auth.Session` を使う。
- Applicationは別々のDatabase aliasを持つ。
- 時計は案件ごとに `clock.utc` と `clock.local` を宣言する。
- optional項目の表示名は、portalだけが結ぶ。
- 部品の `plugin` と `pluginVersion` は `tei.auth.standard` を指すが、この例にはPlugin定義もEnvironment選択も無い。レポートでは `pluginAssociation.state=absent` になる。**部品を宣言したことと、Pluginを導入したことは別**である。

## この例で確かめないこと

- 認証、IdP、Session/Cookie/CSRF、権限。`auth.login` の `injected` はログイン成功ではない。
- 実Database、実Pluginの呼出し、Effect、Receipt、独立Observation。
- 意味の受理とPlugin Lock。部品の版はPlugin Lockと独立した宣言であり、固定は未実装である。

設計は[標準業務部品の意味的バインディング](../../plan/design/PLUGIN_SEMANTIC_BINDING_AND_STANDARD_COMPONENTS_2026-12.md)を参照してください。
