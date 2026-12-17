# orgaccess: 組織・業務権限・動的承認・代理の合成境界

このパッケージは、既存の認証・Identity Link・Person Link・組織Data・ケース固有モデルを
一つの読み取り専用の判断経路へ合成する。**第二のUser・Person・Tenant・Principal台帳や
`security.authorize` のGrantを作らない。** 認証、所属の意味、Tenantの意味、行・列Scope、
開示、実Effectは既存Ownerの責務のままである。

## 判断の順序

```
検証済み外部Identity（oidclogin等）
  → identitylink.Resolve     業務subject
  → personlink.Resolve      組織Person
  → orgperson.Check         組織に実在
  → Membership / Position / Occupancy / RoleAssignment / Responsibility（as-of）
  → 動的承認候補の導出（読み取り専用）
  → 承認適格性（本人不可・職務分掌・代理のScope・ケース版）
```

`ResolvePerson` は三段を一つの結果にまとめる。`ResolveCandidates` は候補を導出するだけで
Grantを発行しない。`DecideApproval` は候補・本人不可・職務分掌・代理を順に適用する。

## 三つの資格を混同しない

| 資格 | このパッケージの答え | 意味しないこと |
| --- | --- | --- |
| 候補 | 誰が承認を依頼され得るか（`resolved`/`multiple`/`none`/`unknown`/`cycle`） | 承認可能、現在Grant、通知済み |
| 適格 | このActorをこのケースの承認者として記録できるか（`eligible`/`ineligible`/`undecided`） | `security.authorize` のGrant、Effect、Receipt |
| 現在Grant | 既存 `security.authorize` / Authority / Effect のOwner | このパッケージは発行も検証もしない |

## 候補導出の規則

- 役割: `RoleAssignment.RoleID == Policy.RequiredRole` かつ as-of で有効。
- 責任: `Policy.IncludeResponsibility` のとき、ケースの `HandlingUnit` への有効な `Responsibility`。
- 上司: `Policy.IncludeSupervisor` のとき、`HandlingUnit` から `SupervisorID` を辿り、
  各unitの `Position` に有効な `Occupancy` を持つPersonを含める。
- **現在の所属ゲート**: 候補は as-of で有効な `Membership` を最低一つ持つこと。
  これは「現在所属している」ことの確認であり、Tenant・書込み権限・Grantの導出ではない。
- Membershipの期間は半開区間 `[From, To)`。`To` ちょうどは含まない。
- 同じPersonの複数の根拠は一つに統合する。候補はPersonID昇順で返す。
- 0件は`none`、1件は`resolved`、複数は`multiple`。**複数は異常ではない**（複数人が
  承認し得る）。どの一人かを黙って選ばない。
- 入力の欠落・重複・未知参照は`unknown`（部分候補と理由を返す）。上司の循環は`cycle`。
- **`unknown`/`cycle` のとき、`DecideApproval` は`undecided`を返す。** 候補集合が
  閉じていない状態で「不適格」と断定しない。

## 代理の不変条件

| 不変条件 | 拒否 |
| --- | --- |
| 作成者・根拠・ID・委任者・代理人・役割・Actionが非空 | `ErrDelegationInput` |
| 委任者と代理人が同一人物でない | `ErrDelegationSelf` |
| 期間が逆転しない・作成時点で既に期限切れでない | `ErrDelegationPeriod` |
| 同じ委任者・代理人・役割の現在有効な委任が一つだけ | `ErrDelegationDuplicate` |
| 委任者は同じ役割の代理人でない（再委任なし、深さ0） | `ErrDelegationChain` |
| 委任者→代理人の追加が既存の委任グラフを循環させない（新しい委任の期間と**重なる**既存委任を対象。asOf時点で未来の委任も含む） | `ErrDelegationCycle` |
| 金額上限は非負（`nil`は上限なし） | `ErrDelegationInput` |
| 取り消しは現在の委任と委任者・代理人・Actionが一致する | `ErrDelegationNotFound` |

- 代理の期間は**閉区間** `[From, To]`。`From`と`To`ちょうどは有効。既存の受注支援の
  代理受入（DG-08）と同じである。Membershipの半開区間とは意図的に異なる。
- 委任のScope（`CaseScope`・`TenantScope`）は記録するだけで、ケース・Tenantの存在や
  意味をこの層で検証しない。空は「制限なし」であり、所属からTenantを推測しない。
- 付与時のActor/Basisは`Delegation.GrantActor`/`GrantBasis`に、取消時のActor/Basisは
  `RevokeActor`/`RevokeBasis`に、いずれもインメモリの履歴として保持する。これらは
  呼出し側が与えた値であり、本人性・現在権限を検証せず、このパッケージでは永続化もしない。
- 取り消しのActor/Basisは必須だが、取り消す現在の権限は検証しない。Host/呼出側の
  現在のAuthorityが決める。取り消しは行を消さず`Revoked`/`RevokedAt`を残す。
- 金額上限が委任者の役割の上限を超えないことは、この層では検査しない（役割の金額
  上限は別Owner）。**未実装**として残す。

## 承認適格性の規則

1. 要求の`ExpectedQuoteDigest`がケースの`QuoteDigest`と一致しない → `ineligible/case_changed`。
   候補集合は監査用に返す。
2. Actorが申請者本人 → `ineligible/self_approval`。
3. Actorが`ExcludedRoles`の有効な役割を持つ → `ineligible/separation_of_duties`。
   **2と3は、候補集合が未確定でも確定する違反として先に答える。**
4. 候補が`unknown` → `undecided/candidates_unknown`、`cycle` → `undecided/candidates_cycle`。
5. Actorが候補 → `eligible`（理由は`role`→`responsibility`→`supervisor`の順で最初の根拠）。
6. 候補でなければ、Actorが組織の `Person` として登録され、評価時点で有効な `Membership` を持つ場合に限り、代理を調べる。現在有効な代理のうち、Actorが代理人・役割/Action一致・**委任者が
   現在の候補**・Scope一致・金額上限内のものを探す。ちょうど1件なら`eligible/delegation`
   （`DelegationID`と`OnBehalfOf`を返す）。複数なら`undecided/delegation_ambiguous`。
   0件なら`ineligible/not_eligible`。
7. 許可への暗黙のフォールバックはない。`eligible`はGrantではない。

`not_eligible`は、代理のScope不一致・上限超過・期限切れ・委任者が非候補といった
具体的な理由を外部へ一つに丸めた答えである。単一の代理候補に対する詳細理由は
監査側で再構成できるよう、候補集合と代理の記録を呼出側が保持する。

## 主体の結び付け

`ResolvePerson` は次の拒否をすべて`PersonDenied`として返す（存在を漏らさない）:

- Identity Linkがない・失効・期限切れ → `unknown_identity`
- `principal-only` の結び付け → `no_business_subject`
- Person Linkがない・失効・期限切れ → `unknown_subject`
- Personが組織に存在しない → `person_not_in_organization`

保存先・Directoryの障害は実行エラーとして返す。拒否に丸めない。
`PrincipalID`の照合（提示されたprincipalとLinkのprincipalの一致）はHostの既存境界が
行う。この関数は比較しない。

## 試験

```sh
GOTOOLCHAIN=go1.26.12 go test ./internal/security/orgaccess -count=1
```

独立Expectedは、候補（role/responsibility/supervisor、所属ゲート、半開区間、unknown/cycle）、
代理（自己・重複・連鎖・循環・Scope・上限・取消し・履歴）、適格性（本人不可・職務分掌・
ケース版・unknown/cycle・代理のScope/上限/非候補委任者）を表で固定する。

## 未確認・未実装（NOT RUN / NOT ACCEPTED）

- 実IdP・実Session・実Cookie/CSRFを伴うE2Eは**NOT RUN**。このパッケージは検証済み
  Identityを受け取るだけで、署名検証は呼出側（`oidclogin`等）の責務である。
- 実PostgreSQLの組織Data（Person/Membership/Position/Occupancy/RoleAssignment/
  Responsibility）からの読み取りは、`internal/security/orgaccess/postgres`のLoaderで
  実装した。使い捨てPostgreSQL 17.12でDataset→候補→適格性の三段をPASSしている
  （`TestLoaderReadsTheOrganizationDatasetFromRealPostgres`、`TEI_ORGACCESS_PG_DSN`）。
  大規模組織のScope選択・複数Host間の一貫性・移行手順への組込みは**NOT RUN**。
  また、Identity Link → Person Link → 組織Personの実在の三段も、既存の
  `identitylink/postgres`・`personlink/postgres`・`orgperson/postgres`を実表へ接続した
  使い捨てPostgreSQL 17.12でPASSしている（`TestResolvePersonAgainstRealPostgres`）。
- 実ケース固有モデル（受注支援の`oapo.approval_case`等）との接続は**NOT RUN**。
  フィールド名と意味を合わせた参照CLIのfixtureまでである。
- 承認の実行（`oapo.approval_action`への書込み、Effect、Receipt、通知）は**未実装**。
- 委任の作成・取消しの現在権限の検証、承認者への通知・ACK、代理の連鎖失効、
  金額上限の役割上限との整合は**未実装**。
- Tenantの意味（誰がどのTenantに属するか）は#2020/#2386のOwner。この層は
  Scopeの文字列を記録するだけで、所属からTenantを導出しない。
- 候補の割当て・担当者の引継ぎ（異動で候補が消えた場合の未割当て/再解決）は**未実装**。
- Ownerの意味受理は**NOT ACCEPTED**。承認候補・適格性・代理の規則の採否は
  #1174/#2386/#5875/#3412 のOwnerが決める。

## Ownerとの関係

- #2386: 組織のPerson/Membership/Position/Occupancyの意味
- #1174: `security.authorize`、Authority、Effect
- #3412 / #1043: 認証方式、Identity Link、Web要求経路
- #5875: 代理・再委任・職務分掌
- #2020: Tenant分離
- #2516 / #1656: 開示、行・列Scope
