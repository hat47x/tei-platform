# 標準業務部品を意味で合成する

状態: `tei standard-bindings` を通す合成例。実Pluginの選択・導入・実行、実DB、Effect、意味受理は確認しない。

## 確かめること

案件固有の意味Dataを書き換えずに、標準業務部品を次の四つの手段で結ぶ。

| 手段 | この例での宣言 | 期待する応答 |
| --- | --- | --- |
| 項目群のData scope | `item-group person data org.person` | その群の属性は指定Dataのものだけ |
| 同一部品alias | loginの`subject.subjectId of principal.principalId` | 一つの属性を二つの項目が共有し、`aliasOf`が参照元を示す |
| 部品間aliasとrequires | organizationの`principal.subjectId of tei.std.login/subject.subjectId`、`requires tei.std.login v1.0.0` | 別部品のBindingから同じ属性を引き、`requires`が`resolved`になる |
| 機能の合成 | loginの`capability auth.session.start`、organizationの`pattern case_workbench.assign`、approvalの`capability org.approval.decide`・`pattern case_workbench.approve` | `composition`が`declared`で、機能は`injected` |

部品の宣言は一つのまま、案件が変えるのはBindingと、案件側の意味Data・Database alias・時計だけである。

## 承認の知識を部品として流通させる

`tei.std.approval` は、このセッションで実装した承認・代理・職務分掌の知識を、**既存の意味宣言へ名前で接続**して
部品にする。専用のBinderや第二の承認Engineは作らない。

| 部品の項目群 | 案件側のData | 意味 |
| --- | --- | --- |
| `approval_case` | `org.approval_case` | 承認対象の案件（見積照合値・申請者・Tenant・金額・規程版・現在段） |
| `approval_action` | `org.approval_action` | 承認の記録（段・決定・実行者・代理・業務日・有効性） |
| `delegation` | `org.delegation` | 委任（委任者・代理人・役割・期間） |
| `approver` | `org.assignment` | 承認候補を導く組織役割（organizationの項目をaliasで共有） |

部品の機能は二つ。`approval.derive_candidates` は候補導出（query、Effectなし）、
`approval.decide` は承認の決定（command、`effect create org.approval_action`）。
どちらも**宣言上の接続**であり、実行許可・Grant・Effect・Receiptではない。

## 実行

```sh
go run ./cmd/tei standard-bindings -workspace examples/standard-component-composition
```

期待する応答:

- `tei.std.login` は `resolved`、`requires` は空、`auth.login` の `composition` は `capability auth.session.start` の1件で `declared`。
- `tei.std.organization` は `partial`（optional の `validTo` だけが未結合）、`requires` は `tei.std.login` が `resolved` で `binding` は `case_workbench->tei.std.login@1.0.0`。`org.assign` の `composition` は pattern の1件。
- `tei.std.approval` は `resolved`。`requires` は `tei.std.organization` と `tei.std.login` の2件で、どちらも `resolved`。
  4つの項目群はすべて `resolved`。`approval.decide` の `composition` は capability `org.approval.decide` と
  pattern `case_workbench.approve` の2件で `declared`。`approval.derive_candidates` は Effectを宣言しない
  capability `org.approval.derive_candidates` を名指す。委任を付与する Capability の結合は、この修正の対象外である。
- 診断は0件、終了コード0。
- `validTo` の `proposals` には `org.assignment` の `std.date` 属性が候補として並ぶ（結合ではない）。

## 自己承認の規則はどこにあるか

数値向けの `positive` は、承認者と申請者が異なることを表さない。この例ではその検査を宣言せず、`orgaccess.DecideApproval` の自己承認拒否と、業務操作を保存する側の `Server.Decide` の検査を維持する。`OrgAccessPreconditions` が適格性を読む接続は試験で確認しており、この例の宣言は実行権限や業務操作の成功を示さない。

`go run ./cmd/tei validate -workspace examples/standard-component-composition` は終了コード0・診断0件を期待する。
`case_workbench.assign` の参照先 `org.assign` は案件側の Capability 宣言であり、実装や実行許可ではない。
時刻 `startedAt` の必須性は login 部品の項目宣言に残し、数値向けの `positive` は使わない。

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
