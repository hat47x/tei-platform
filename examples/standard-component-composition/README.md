# 標準業務部品を意味で合成する

状態: `tei standard-bindings` を通す合成例。実Pluginの選択・導入・実行、実DB、Effect、意味受理は確認しない。

## 確かめること

案件固有の意味Dataを書き換えずに、標準業務部品を次の四つの手段で結ぶ。

| 手段 | この例での宣言 | 期待する応答 |
| --- | --- | --- |
| 項目群のData scope | `item-group person data org.person` | その群の属性は指定Dataのものだけ |
| 同一部品alias | loginの`subject.subjectId of principal.principalId` | 一つの属性を二つの項目が共有し、`aliasOf`が参照元を示す |
| 部品間aliasとrequires | organizationの`principal.subjectId of tei.std.login/subject.subjectId`、`requires tei.std.login v1.0.0` | 別部品のBindingから同じ属性を引き、`requires`が`resolved`になる |
| 機能の合成 | loginの`capability auth.session.start`・`validation auth.session.started_at_required`、organizationの`pattern case_workbench.assign` | `composition`が`declared`で、機能は`injected` |

部品の宣言は一つのまま、案件が変えるのはBindingと、案件側の意味Data・Database alias・時計だけである。

## 実行

```sh
go run ./cmd/tei standard-bindings -workspace examples/standard-component-composition
```

期待する応答:

- `tei.std.login` は `resolved`、`requires` は空、`auth.login` の `composition` は capability と validation の2件で `declared`。
- `tei.std.organization` は `partial`（optional の `validTo` だけが未結合）、`requires` は `tei.std.login` が `resolved` で `binding` は `case_workbench->tei.std.login@1.0.0`。`org.assign` の `composition` は pattern の1件。
- 診断は0件、終了コード0。
- `validTo` の `proposals` には `org.assignment` の `std.date` 属性が候補として並ぶ（結合ではない）。

## 何が案件固有か

- 意味Data（`auth.Principal`・`auth.Session`・`org.Person`・`org.Assignment`）は案件側にある。
- 部品はDataの名前も列名も知らない。属性はBindingのcanonical IDでだけ結ぶ。
- 同じ人物IDをloginのprincipalとorganizationのprincipalで二重に持たない。aliasで同じ参照を指す。
- Database alias・時計・ClockはBindingのContextで宣言する。

## この例で確かめないこと

- 認証・IdP・Session/Cookie/CSRF・権限。`auth.login` の `injected` はログイン成功ではない。
- Capability・Pattern・Validationの呼出し、実Effect、Receipt、独立Observation。
- 実Database、実Pluginの選択・導入・起動、Plugin Lockとの版固定。
- 補完候補の採用。候補は応答の読み取りであり、採用にはSourceの明示編集が要る。

設計は[標準業務部品の意味的バインディング](../../plan/design/PLUGIN_SEMANTIC_BINDING_AND_STANDARD_COMPONENTS_2026-12.md)を参照してください。
