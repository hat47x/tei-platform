# 標準業務部品を意味で合成する

状態: `tei standard-bindings` を通す合成例。実Pluginの選択・導入・実行、実DB、Effect、意味受理は確認しない。

## 確かめること

案件固有の意味Dataを書き換えずに、標準業務部品を次の四つの手段で結ぶ。

| 手段 | この例での宣言 | 期待する応答 |
| --- | --- | --- |
| 項目群のData scope | `item-group person data org.person` | その群の属性は指定Dataのものだけ |
| 同一部品alias | loginの`subject.subjectId of principal.principalId` | 一つの属性を二つの項目が共有し、`aliasOf`が参照元を示す |
| 部品間aliasとrequires | organizationの`principal.subjectId of tei.std.login/subject.subjectId`、`requires tei.std.login v1.0.0` | 別部品のBindingから同じ属性を引き、`requires`が`resolved`になる |
| 機能の合成 | loginの`capability auth.session.start`・`validation auth.session.started_at_required`、organizationの`pattern case_workbench.assign`、approvalの`capability org.approval.decide`・`pattern case_workbench.approve`・`capability org.delegation.grant` | `composition`が`declared`で、機能は`injected` |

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

- `tei.std.login` は `resolved`、`requires` は空、`auth.login` の `composition` は capability と validation の2件で `declared`。
- `tei.std.organization` は `partial`（optional の `validTo` だけが未結合）、`requires` は `tei.std.login` が `resolved` で `binding` は `case_workbench->tei.std.login@1.0.0`。`org.assign` の `composition` は pattern の1件。
- `tei.std.approval` は `resolved`。`requires` は `tei.std.organization` と `tei.std.login` の2件で、どちらも `resolved`。
  4つの項目群はすべて `resolved`。`approval.decide` の `composition` は capability `org.approval.decide` と
  pattern `case_workbench.approve` の2件で `declared`。`approval.derive_candidates` は Effectを宣言しない
  capability `org.approval.derive_candidates` を名指す。`approval.grant_delegation` は
  capability `org.delegation.grant`（`effect create org.delegation`）と pattern `case_workbench.grant_delegation` を名指す。
- 診断は0件、終了コード0。
- `validTo` の `proposals` には `org.assignment` の `std.date` 属性が候補として並ぶ（結合ではない）。

## 自己承認の規則はどこにあるか

「承認者が申請者でない」という規則は、**この例のvalidationには書けない**。TEIのvalidation述語
`positive` は数値属性を前提とし、`unique` は関係の一意性を述べるだけで、`subject_ref` の
大小・不一致を表す述語は現状ない。したがって`org.approval_case.applicant`に
`positive` を付けても「申請者が正の数」という別の意味になり、かつ`tei validate`が
`SEMANTIC_VALIDATION_POSITIVE_REQUIRES_NUMERIC_ATTRIBUTE`で拒否する。

この規則の正本は `orgaccess.DecideApproval` であり、申請者と実行者が一致すれば
`ReasonSelfApproval` で拒否する（`ineligible`）。出荷の実行ゲートでは
`OrgAccessPreconditions` がその判定を停止条件として読む。
つまり**規則は判定機関に一つだけあり、この例は意味Dataと部品の形だけを提供する**。

`tei validate -workspace examples/standard-component-composition` は、#8875に属する
既存の2件（`org.assign` capability未定義・`auth.session.started_at_required`の
`positive`/`std.datetime`不沿）で終了コード1のままである。
`cmd/tei/cli_approval_example_validate_test.go` がその2件を名指しで固定し、
3件目を増やせば落ちる。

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
