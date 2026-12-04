# personlink

アプリケーションの認可subject と、組織モデルの `organization.person.person_id` とを結び付ける。

## なぜ明示的な橋が必要か

外部IdPの主体（`iss`+`sub`）とアプリのprincipalは `identitylink` が結ぶ。しかし組織モデルの **Person は業務上の人物**であり、その二つは別の識別子である。

氏名・メール・従業員番号・部署コードの一致から Person を同定すると、次の取り違えが起きる。

- 同名の別人
- 退職→再入社で同じ従業員番号を再利用
- 部署コードの再利用
- 一人が複数アカウントを持つ

この層は**「同じ人物だ」と誰かが決定した記録**だけを扱う。推測しない。

## 三つの識別子を混ぜない

| 識別子 | 誰が決めるか | このパッケージでの扱い |
| --- | --- | --- |
| 外部IdPの主体（`iss`+`sub`） | IdP | 扱わない（`identitylink` の責務） |
| アプリのprincipal | Hostの対応付け | 扱わない |
| 認可subject | 既存の認可Store | **この層の鍵**（`Subject{Kind: authorization-subject, ID}`） |
| 組織のPerson | 組織モデルのOwner | **この層が返す値** |

## この層が決めないこと

- **所属（Membership）・役職・権限の導出**。Person へ結び付いたことは、その人物の所属や権限を決めない。組織モデルを読むのは別のOwnerであり、この層は Person 識別子を渡すだけである。
- **認可**。Person であることは許可ではない。
- **認証**。誰が本人かはこの層の問いではない。
- **Person の存在確認**。この層は組織Dataを解釈しない。`person_id` が実在するかは組織モデルのOwnerが確かめる。

## 不変条件

| 保証 | 内容 |
| --- | --- |
| 一意性 | 同じ Subject に現在有効な結び付けは高々一つ。二つは `ErrAmbiguousPerson` |
| 不在・失効・期限切れ | 一つの区別しない拒否（`unknown_subject`）。error にしない。区別すると組織に居るかを探れる |
| 保存先の障害 | 実行エラー。拒否に丸めない |
| 決定 | 作成・取り消しは `Actor` と `Basis` を要求する |
| 自己決定の禁止 | `Actor == Subject.ID` を拒否する |
| 期限の区間 | `NotAfter` ちょうどは失効（半開区間） |
| 照合 | Subject の完全一致。IDを正規化しない |

## `SubjectFromIdentityLink` は写しであって同定ではない

`identitylink.Link` が `business-subject` の結び付けを返したときだけ、その `SubjectID` を認可subjectとして扱える。`principal-only` には業務subjectが無いので拒否する。

**Identity Link があることは、Person が決まったことを意味しない。** `TestIdentityLinkAloneDoesNotResolveAPerson` がその分離を固定している。

## 実装済み / NOT RUN

**実装**：解決・作成・取り消しの境界と、13件の独立Expected（合成Go試験）。

**NOT RUN**：

- 永続化（PostgreSQL 1表）。`identitylink/postgres` と同じ形で足せるが未実装。
- 組織モデルの実Dataとの照合（`person_id` が実在するか）。
- 人事システム（HR）からの同期、異動・退職の反映。
- 実DB・実Host経路。

設計の全体は [`plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md`](../../../../plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md) を参照。
