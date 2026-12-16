# 認証認可・組織・業務権限の標準合成 — 動的承認と代理の実装境界

- **状態**：設計＋限定実装（2026-12-14）。合成Go試験、実CLIのfixture一往復、
  実PostgreSQL 17.12での`ResolvePerson`三段と組織Datasetの一スナップショット読み取り
  （使い捨てDB・スキーマ分離）のPASSを含む。実IdP・本番の案件表制約・Effectは**NOT RUN**。
  Ownerの意味受理は**NOT ACCEPTED**。
- **Owner**：#3412（認証方式Provider適合契約）、#1043（Web要求経路・複数認証方式）、
  #2386（組織・所属・職務の標準意味契約）、#1174（Authority/Effect）、
  #5875（代理・再委任）、#2020（Tenant分離）、#1656（行・列Scope）、#2516（開示）。
- **実装**：
  - `internal/security/orgaccess`（`ResolvePerson`、`ResolveCandidates`、`GrantDelegation`、
    `RevokeDelegation`、`ActiveDelegations`、`DecideApproval`）
  - `internal/security/orgaccess/postgres`（配備固定の表からDatasetを一スナップショットで読む）
  - `tools/reference-org-access`（実CLI、Ed25519署名付きfixtureトークン、JSON結果）
- **関連**：[IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12](IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md)、
  [ORGANIZATION_STAGED_MODELING_PLAN_2026-11](ORGANIZATION_STAGED_MODELING_PLAN_2026-11.md) S4/WU-09/WU-10、
  [ORGANIZATION_RELATION_GOVERNANCE_MODEL_CUTOVER_2026-11](ORGANIZATION_RELATION_GOVERNANCE_MODEL_CUTOVER_2026-11.md) §81、
  [ADR-0019](../adr/0019-authentication-capability-boundary.md)、
  [ADR-0044](../adr/0044-authentication-not-a-core-concern.md)。

## 1. 何を標準化し、何を標準化しないか

このスライスが標準化するのは、**既存境界の合成順序と、その答えの語彙**である。

```
検証済み外部Identity
  → Identity Link（既存）
  → 業務subject（既存）
  → Person Link（既存）
  → 組織Personの実在（既存）
  → 所属・職務・役割・責任（既存の組織Data）
  → 動的承認候補（このスライスで導出）
  → 承認適格性（このスライスで判断）
```

標準化しないもの:

- `std.auth.*` の標準名、標準User schema、OIDC/SAMLの網羅的model（ADR-0044のまま）。
- 第二のUser・Person・Tenant・Principal台帳。
- `security.authorize` のGrant、Effect、Receipt、現在Authority。
- 所属・職務・責任からTenantや書込み権限を導くこと。
- BPMN/DMN/CMMNのEngine、専用Workflow Host、新しいStatus Enum。

したがって「標準機能」とは、**既存Ownerの成果を同じ順序で合成し、候補・適格・Grantを
混同しない一つの判断境界**を指す。新しい認証製品や認可Engineではない。

### 1.1 要求された機能の対応

| 要求の語 | このスライスの扱い | 正本・Owner |
| --- | --- | --- |
| 認証認可 | 認証は`oidclogin`の署名→claim順序、認可は既存`security.authorize` | #3412 / #1043 / #1174 |
| ユーザー | **標準User schemaを作らない。** 外部IdPの`(Provider, Issuer, Subject)`、Hostのprincipal、Identity Link、業務subjectを区別して扱う | #3412 / ADR-0044 |
| 組織 | `Person` / `OrgUnit`。`SupervisorID`は構造Relation | #2386 |
| 所属 | `Membership`。候補の現在所属ゲートにだけ使う | #2386 |
| 職務 | `Position` / `Occupancy`（上司候補の導出）と`RoleAssignment`（承認role） | #2386 / #5875 |
| 業務権限 | 承認候補・適格性を導出し、既存`security.authorize`のGrantとは分ける | #1174 / #5875 |
| 代理 | `Delegation`（閉区間・自己/重複/連鎖/循環/上限/Scope） | #5875 |
| 動的承認 | `ResolveCandidates`（読み取り専用の導出）と`DecideApproval`（実行時適格性） | #2386 / #5875 |
| 既存IdP | `oidclogin`の実署名fixtureとIdentity Link | #3412 / #1043 |
| 案件固有モデル | 受注支援の`case_id`/`quote_digest`/`applicant`/`tenant`/`amount_minor`と同じ名前・意味の`Case` | #8018 系のケースOwner、#5875 |

「ユーザー」を作らないのは、既存IdP・既存DBの利用者をTEIの第二台帳へ写すと、無効化・
期限・所属・権限の正本が二つになるためである。TEIが必要とするのは、検証済みIdentityから
既存の業務subject・Personへ**結び付ける**ことであり、新しいUser行ではない。

## 2. 既存実装との対応

| 段 | 既存の実装 | このスライスが足すもの |
| --- | --- | --- |
| トークン検証 | `identitylink/oidclogin`（署名→claimの順序固定） | 参照CLIでの実Ed25519署名のfixture検証 |
| Identity Link | `identitylink`（三つ組・Scope・期限・重複拒否） | なし（そのまま呼ぶ） |
| Person Link | `personlink`（業務subject→Person、推測禁止） | なし（そのまま呼ぶ） |
| 組織Personの実在 | `orgperson.Check` | なし（そのまま呼ぶ） |
| 所属・職務 | `reference/org-headless-workspace` の Person/Membership/Position/Occupancy | as-ofの値入力Datasetと候補導出 |
| 役割・責任 | `reference/org-staged-axis` の RoleAssignment/Responsibility | 承認候補への限定的な読み取り |
| 業務認可 | `internal/security/legacyauthorization` の `security.authorize` | なし（Grantを発行しない） |
| 代理・承認 | `tools/reference-order-assist-provider-offline`（DG-01〜12、実PostgreSQL） | 組織Personを鍵にした代理の不変条件と適格性の合成 |
| 規程・例外の承認 | `examples/regulation-governance` / `tools/reference-regulation-governance` | 承認roleを文字で持つ現状との接続点（§8） |

## 3. データの対応

### 3.1 組織

`internal/security/orgaccess` の型は、既存の組織Workspaceの意味を変えない範囲で次のように対応する。

| orgaccess | 既存の意味 | 備考 |
| --- | --- | --- |
| `Person` | `organization.person` | 認証principalではない |
| `OrgUnit.SupervisorID` | `organization.org_unit.supervisor_id` | 構造Relation。読取り・更新権限ではない |
| `Membership` | `organization.membership` | `Period`は半開区間。候補の所属ゲート |
| `Position` / `Occupancy` | `organization.position` / `organization.occupancy` | 上司候補の導出にだけ使う |
| `RoleAssignment` | `organization.role_assignment` | Grantではない |
| `Responsibility` | `organization.responsibility` | 対象unitへの責任 |

`reference/org-headless-workspace` のMembershipは`personId`を持つが、`org-staged-axis`の
Membershipは持たない。このスライスは**PersonとMembershipの対応を値入力で受ける**だけで、
どちらのWorkspaceが正かを決めない。実装では`Dataset`の`Membership.PersonID`を使う。
どちらのSourceを正本にするかは#2386のOwner判断である。

### 3.2 ケース固有モデル

`Case`のフィールドは、既存の受注支援のケース表と同名・同義に合わせた。

| orgaccess | 既存の列 | 意味 |
| --- | --- | --- |
| `Case.ID` | `oapo.approval_case.case_id` | ケース識別子 |
| `Case.QuoteDigest` | `oapo.approval_case.quote_digest` | 承認対象の版（内容の照合値） |
| `Case.Applicant` | `oapo.approval_case.applicant` | 申請者。本人不可の判定に使う |
| `Case.Tenant` | `oapo.approval_case.tenant` | ケースのTenant |
| `Case.AmountMinor` | `oapo.credit_step.amount_minor` | 金額上限の判定に使う |
| `Case.HandlingUnit` | 案件固有の処理組織 | 候補導出の起点。既存表には列が無いため配備が与える |
| `Case.PolicyVersion` | `oapo.approval_case.policy_version` | ケースが開始時に固定した規程版 |

`HandlingUnit`は既存の`oapo.approval_case`に列が無い。配備が案件の処理組織をどこから
与えるかはOwner判断であり、このスライスは**列の追加を提案しない**。CLIのfixtureは
参照用の値を与えるだけである。

## 4. 候補導出

`ResolveCandidates` の規則:

1. `RoleAssignment.RoleID == Policy.RequiredRole` かつ as-ofで有効。
2. `IncludeResponsibility` のとき、ケースの`HandlingUnit`への有効な`Responsibility`。
3. `IncludeSupervisor` のとき、`HandlingUnit`から`SupervisorID`を辿り、各unitの
   `Position`に有効な`Occupancy`を持つPerson。
4. **現在所属ゲート**: 上のどれかで候補になるPersonは、as-ofで有効な`Membership`を
   最低一つ持つ。これは現在の所属の確認であり、Tenant・Grant・書込み権限の導出ではない。
5. Membershipの期間は`[From, To)`。`To`ちょうどは含まない。

候補の状態:

| 状態 | 意味 | `DecideApproval` |
| --- | --- | --- |
| `resolved` | ちょうど1人 | その人を候補として扱う |
| `multiple` | 2人以上 | 候補の誰でも直接適格。一人を黙って選ばない |
| `none` | 0人 | 直接適格の経路なし。代理だけを検討 |
| `unknown` | 入力の欠落・重複・未知参照。部分候補と理由を返す | `undecided` |
| `cycle` | 上司の循環 | `undecided` |

`multiple`を「曖昧」や「異常」と呼ばない。複数の承認者がいることは通常の組織である。
一方、`unknown`/`cycle`は候補集合が閉じていないので、**不適格と断定しない**。

## 5. 代理

`GrantDelegation`は作成時の不変条件を検証する。`RevokeDelegation`は取消しを追記し、行を
消さない。`ActiveDelegations`は現在有効な代理だけを返す。

- 再委任なし（深さ0）。委任者が同じ役割の代理人であるとき`ErrDelegationChain`。
- 循環は`ErrDelegationCycle`。2ノード・3ノードの循環を試験で固定する。**新しい委任の期間と重なる既存委任**を対象にし、asOf時点で未来の委任も含める（未来の委任が後で循環を閉じる経路を残さない）。
- 期間は**閉区間** `[From, To]`。既存の受注支援のDG-08と同じ。
- Scope（Case/Tenant）は記録だけ。空は制限なし。所属からTenantを推測しない。
- 取消しのActor/Basisは必須だが、取り消す現在の権限は検証しない。Hostの現在Authorityが
  決める。
- 金額上限が委任者の役割上限を超えないことは**未検査**（役割上限は別Owner）。

Membershipの半開区間と代理の閉区間は意図的に異なる。前者は「ある時点で所属しているか」
という状態、後者は「この日を含む期間に委任されたか」という取決めだからである。

## 6. 承認適格性

`DecideApproval`の順序:

1. `ExpectedQuoteDigest`と`Case.QuoteDigest`の不一致 → `ineligible/case_changed`
   （候補集合は監査用に返す）。
2. Actorが申請者 → `ineligible/self_approval`。
3. Actorが`ExcludedRoles`の有効な役割を持つ → `ineligible/separation_of_duties`。
   **2と3は、候補集合が`unknown`/`cycle`でも確定する違反として先に答える。**
4. 候補`unknown`/`cycle` → `undecided`。
5. Actorが候補 → `eligible`（`role`→`responsibility`→`supervisor`の順で最初の根拠）。
6. 現在有効な代理のうち、Actorが代理人・Role/Action一致・**委任者が現在の候補**・
   Scope一致・金額上限内のものを探す。ちょうど1件なら`eligible/delegation`、
   複数なら`undecided/delegation_ambiguous`、0件なら`ineligible/not_eligible`。

`eligible`はGrantではない。`ineligible/not_eligible`は、代理のScope不一致・上限超過・
期限切れ・委任者の非候補といった詳細を外部へ一つに丸めた答えである。詳細は候補集合と
代理の記録から監査側で再構成する。

## 7. 独立Expected

`go test ./internal/security/orgaccess` が実行する。実装から独立に書いた。

| ID | 入力 | 期待 |
| --- | --- | --- |
| AO-01〜07 | 役割なし / 1人 / 2人 / 責任 / 上司 / Membership `To`ちょうど / `From`ちょうど | `none` / `resolved` / `multiple` / 所属ゲート / 半開区間 |
| AO-08〜14 | 重複Person / 未知Person / 上司unit欠落 / 上司循環 / 逆転Period / 期限切れ所属＋有効役割 / 空の役割 | `unknown` / `cycle` / 実行エラー / `none` |
| DG-01〜19 | 自己・期間・期限切れ・重複・連鎖・2/3ノード循環・上限・取消し・閉区間・履歴 | 各sentinel error / 取消し後の非存在 |
| AP-01〜10 | 直接候補 / 責任 / 非候補 / 本人 / 職務分掌 / 版不一致 / 候補unknown / 候補cycle / 空digest / 非対応Action | `eligible` / `ineligible` / `undecided` / 実行エラー |
| AP-11〜17 | 代理 / 本人への代理 / CaseScope / TenantScope / 上限ちょうど・超過 / 複数委任者 / 非候補委任者 | `eligible` / `ineligible` / `undecided` |
| SB-01〜13 | 三段の正常 / principal-only / Linkなし / Person Linkなし / 組織不在 / 期限ちょうど / Store障害 / 重複 / 構成不備 | `resolved` / 各拒否 / 実行エラー |

**実装中に見つけた誤り（自分で修正した）**: 最初の候補試験は、責任候補を同じデータに
入れたまま「役割1人＝`resolved`」を期待していた。実装は責任候補も含めて`multiple`を
返し、試験の期待が誤りだった。期待を役割だけのポリシーへ直し、実装は変えなかった。
この種の「テスト側の期待が仕様とずれる」を、独立Expectedの表で見えるようにしている。

### 7.1 変異試験（2026-12-14）

実装を一時的に変異させ、独立Expectedが実際に落ちることを確認した。変異は確認後に
`git checkout`で戻し、最終HEADには残していない。

| 変異 | 落ちた試験 | 判定 |
| --- | --- | --- |
| 候補の現在所属ゲートを削除 | AO-06・AO-13 | **CAUGHT** |
| 代理の循環検査を削除 | DG-07（`ErrDelegationCycle`の代わりに`ErrDelegationChain`） | **CAUGHT** |
| 本人不可の検査を無効化 | AP-04・AP-12 | **CAUGHT** |

これらは「所属ゲート」「循環の拒否」「本人不可」が、実装の偶然ではなく独立した期待で
支えられていることを示す。

## 8. 他セッションとの接続点

**規程・例外の承認（セッション84、`examples/regulation-governance` / `tools/reference-regulation-governance`）**:
同実装は`governance.control.approvalRole`と`governance.approval.approverRole`を文字で比較し、
「組織図・権限ストア・実署名から解決していない」とREADMEへ明記している。このスライスは
その文字roleを**組織のRoleAssignment/Responsibilityから候補へ解決するAdapter点**になる。
ただし、規程側の`control`/`exception`とケース側の`Case`の対応、承認実行時の現在Grant、
Effectは未接続である。接続する場合は、規程側の既存`command`/`effectcommit`境界へ
`orgaccess`の判断を渡し、第二の承認Engineを作らない。

**横断プラグイン（セッション76）**: 認証認可をAspect/Policyとして透過適用する構想とは、
このスライスは**判断の材料と順序**を提供する。PluginのAspect適用順やRuntime Authorityの
強制は#951/#1174のOwnerであり、この層はそれを決めない。

**B2B/B2C境界**: `principal-only`は`no_business_subject`で拒否し、B2Cの消費者経路へ
業務subjectを配らない。B2Cの行・列Scope・開示は#1656/#2516のままである。

## 9. 実CLIの実測（2026-12-14）

```sh
GOTOOLCHAIN=go1.26.12 go run ./tools/reference-org-access \
  -scenario tools/reference-org-access/testdata/scenario.json
```

観測（終了コード0、`mismatches []`）:

| 要求 | Actor | 結果 | 根拠 |
| --- | --- | --- | --- |
| R-01 | person-01 | `eligible/role` | 有効なRoleAssignmentと現在所属 |
| R-02 | person-05 | `eligible/responsibility` | HandlingUnitへの責任 |
| R-03 | person-02 | `eligible/delegation`（del-01, onBehalfOf=person-01） | 現在の候補からの代理 |
| R-04 | person-03（申請者） | `ineligible/self_approval` | 本人不可 |
| R-05 | person-01、古いdigest | `ineligible/case_changed` | ケース版の固定 |
| R-06 | person-06 | `ineligible/not_eligible` | 代理のCaseScope不一致 |
| R-07 | person-04 | `ineligible/not_eligible` | 代理のTenantScope不一致 |
| R-08 | person-02、900000、上限300000 | `ineligible/not_eligible` | 金額上限超過 |
| R-09 | person-09（Identityなし） | `ineligible/unknown_actor` | 未解決Actor |
| R-10 | person-01、上司unit欠落 | `undecided/candidates_unknown` | 候補集合が閉じない |
| R-12 | person-03、申請者person-05 | `ineligible/separation_of_duties` | 職務分掌 |

`principal-01`のトークンはEd25519の実署名で検証した（`kid=k1`, `alg=EdDSA`,
`exp=2030-01-01T00:00:00Z`）。`principal-02`（principal-only）は`no_business_subject`、
`principal-03`（Person Link期限切れ）は`unknown_subject`で拒否された。誤署名トークンは
`denied/unknown_identity`（プロセス異常にしない）ことをCLI試験で固定した。

### 9.1 実PostgreSQLでの三段（2026-12-14）

`TestResolvePersonAgainstRealPostgres`を、PostgreSQL 17.12の使い捨てDB
`tei_orgaccess_it_20261214`（スキーマは試験ごとに生成し、終了時に`DROP SCHEMA`）で実行した。
`TEI_ORGACCESS_PG_DSN`を明示して走らせ、**PASS**（0.27s）。

| 確認 | 実装 | 結果 |
| --- | --- | --- |
| Identity Link → Person Link → 組織Personの実在 | `identitylink/postgres.Provider`・`personlink/postgres.Provider`・`orgperson/postgres.Directory`を実表へ接続し、`ResolvePerson`を呼ぶ | `resolved/person-01` |
| Identity Linkの取り消し | 実表の`revoked=true` | 次の解決で`denied/unknown_identity` |
| `NotAfter`ちょうど | 実表の`not_after = asOf` | `denied`（半開区間） |
| Personが組織に不在 | 実表の人物集合に無い`person-absent` | `denied/person_not_in_organization` |

**この実行が確かめないこと**: 複数Host間の排他、配備の移行手順への組込み、長期的な索引保守、
実IdPのトークン、組織Data（Membership/Position/Occupancy/RoleAssignment/Responsibility）
の実表読み取り、承認の実行。CIの`tei-auth-security-postgres-ci.yml`へは
`TEI_ORGACCESS_PG_DSN`と専用job stepを配線したが、**このHEADでのCI実行はNOT RUN**
（ローカルの使い捨てDBのPASSだけを証拠にする）。

### 9.2 既存の認可Capabilityへの到達（2026-12-14）

`TestVerifiedSubjectReachesExistingLegacyAuthorization`で、実Ed25519署名のトークンから
解決した業務subject `subject-order-editor` を、既存の`reference/legacy-auth`の
`legacyauth.FixtureStore`と`legacyauthorization.FixtureRule`へ渡し、
`security.authorize`の`Adapter.Invoke`を実行した。

| 入力 | 期待 | 観測 |
| --- | --- | --- |
| `subject-order-editor` / `execute` / `order_entry.submit_order` | 既存fixtureがallow | `allowed` |
| `subject-order-viewer` / `execute` / `order_entry.submit_order` | 既存fixtureはallowなし | `denied/not_authorized` |

これにより、**同じ検証済みIdentityが、新しい承認適格性の経路と既存の`security.authorize`
の両方へ到達する**ことを固定した。承認の`eligible`を`security.authorize`のGrantへ
昇格させていないこと、また`legacyauthorization`のAdapterを置き換えていないことも
同時に保つ。実DB・実Hostの認可経路は**NOT RUN**。

### 9.3 組織Datasetの実表読み取り（2026-12-14）

`internal/security/orgaccess/postgres.Loader` は、配備が固定した表から
`Dataset`を`REPEATABLE READ`・`READ ONLY`の一取引で読む。表・列は配備の契約であり、
要求本文から読まない。`SchemaSQL()`は参照用DDLで、適用は配備の移行手順が行う。

ここで読むのは各表の可視行であり、同一スナップショットと必要範囲の完全性は別の条件である。
参照実装は、配備によって候補導出に必要な全行と参照整合性が保証されることを前提とする。
RLS・ビュー等の不可視行、欠損参照、別接続による読取り途中の更新の実DB対照は未検証。
行が0件でも、必要範囲の完全性が未確認なら候補なしを確定しない。Scopeを絞る場合も必要な
行と関係を満たす根拠が要る。Loaderはこれらの完全性を検査せず、権限を発行しない。

`TestLoaderReadsTheOrganizationDatasetFromRealPostgres` を、PostgreSQL 17.12の
使い捨てDB（スキーマは試験ごとに生成し終了時に`DROP SCHEMA`）で実行した。**PASS**
（loader test 2.44s、package 5.43s）。責任経由と所属終端の追加対照も同じ実行でPASSした。

| 確認 | 実表の入力 | 結果 |
| --- | --- | --- |
| Person/OrgUnit/Position/Membership/Occupancy/RoleAssignment/Responsibilityの読み取り | 3人・2 unit・1 position・3 membership（うち1件期限切れ）・1 occupancy・2 role・1 responsibility | 期待件数と順序のDataset（責任経由を含む） |
| 期限切れ所属の除外 | 同じ有効approver roleを持つperson-01・03 | 所属終端直前は01・03、終端ちょうどとasOfでは01のみ |
| 責任経由 | 有効な所属と責任を持つperson-02 | IncludeResponsibility時に01（role）・02（responsibility） |
| 承認適格性 | 同じDatasetとケース（applicant=person-03） | `eligible/role` |
| 読み取り元の欠落 | `role_assignment`表をDROP | 実行エラー（空の組織に丸めない） |
| 未構成 | nil pool・不正schema | 読み取り前に拒否 |

**この実行が確かめないこと**: 複数Host間の一貫性、大規模組織での全件読みの性能、
配備の移行手順への組込み、Scope・参照整合性の保証、読取り途中の同時更新、
実ケース表との接続、承認の実行。CIの
`tei-auth-security-postgres-ci.yml`は`./internal/security/orgaccess/...`を走らせ、
`TestResolvePersonAgainstRealPostgres`と
`TestLoaderReadsTheOrganizationDatasetFromRealPostgres`の**各3回PASS**を要求し、
SKIP・FAILを拒否する。**このHEADでのCI実行はNOT RUN**（ローカルの使い捨てDBのPASSだけを
証拠にする）。

### 9.4 案件固有モデルとのバインディング（2026-12-14）

`tools/reference-order-assist-provider-offline/orgaccess_binding.go` は、既存の受注支援の
`approval_case` / `credit_step` / `delegation` / 承認policyの値を、`orgaccess`の
Person・組織role・Datasetへ写す参照Adapterである。

| 入力（既存案件モデル） | 写像 | 未対応時の扱い |
| --- | --- | --- |
| `oapo.approval_case.case_id` / `quote_digest` / `tenant` / `policy_version` | `orgaccess.Case`の同名列 | 欠落は実行エラー |
| `oapo.credit_step.amount_minor` | `Case.AmountMinor` | — |
| `oapo.approval_case.applicant`（principal） | 配備の`PersonByPrincipal`でPersonへ | 未対応は**拒否ではなく実行エラー** |
| policyの現在stage role | `OrgRoleByPolicyRole`で組織roleへ | 未対応は実行エラー |
| caseの処理組織 | `HandlingUnitByCase`でOrgUnitへ | 未対応は実行エラー |
| `oapo.delegation`の現在行 | `DelegationRecord`→`orgaccess.Delegation`（日付は閉区間の業務日） | principal/role未対応は実行エラー |

`TestOrgAccessBindingMapsTheExistingApprovalModel` は、実在の
`testdata/approval-policy-v1.json`（`discount-approval/v1`、stage `S1-manager` role `manager`）と
合成Datasetを使い、role承認・代理承認（`onBehalfOf`付き）・本人不可・未対応マッピングの
実行エラーを固定した。**PASS**（0.30s）。

`orgaccess_binding_db.go` の `CaseDatabase` は、既存の`oapo.approval_case` /
`oapo.credit_step` / `oapo.policy` / `oapo.delegation` を読み取り専用でSELECTし、配備固定の
mapping schema（`person_principal` / `policy_role` / `case_handling_unit`）から
`OrgAccessBinding`を組み立てる。`TestCaseDatabaseReadsTheExistingTablesAndMappings` を
使い捨てPostgreSQL 17.12で実行し、**PASS**（0.40s）。caseの`quote_digest`・`tenant`・
`amount_minor`・`policy_version`・`stage`、policy JSON、delegation行を実表から読み、
role承認と代理承認（`onBehalfOf`付き）まで通した。

**この実行が確かめないこと**: 本番`oapo`のRole・制約・履歴の完全性、
Effect/Receipt、通知、Host/HTTP実経路。試験の`oapo`は**最小参照スキーマ**である。
principalとPersonの対応は配備が決める。

**候補根拠の広げ方は配備が宣言する（2026-12-15）**: `OrgAccessBinding.Case`が既定で返すのは
`ApprovalPolicy{RequiredRole}`だけであり、`IncludeResponsibility`（対象unitへの責任）と
`IncludeSupervisor`（HandlingUnit内のPosition就任者）は既定で無効である。PR #8951が、
`policy_role`の`include_responsibility` / `include_supervisor`（既定`false`）と
`ApproverBasesByPolicyRole`でこれを**配備の明示宣言に限って**有効化できるようにした。
宣言が無ければ従来どおりrole根拠だけになる。
**この2列は必須であり、`loadPolicyRoles`は欠けていれば名前付きエラーで断る**（#8961 判断1）。
旧い2列だけの`policy_role`は、`MappingSQL()`が返す`ALTER TABLE ... ADD COLUMN IF NOT EXISTS`
（`include_responsibility`・`include_supervisor`、どちらも`boolean NOT NULL DEFAULT false`）を
1回適用すれば現在の形になり、元の行は残り、basesは未宣言（role根拠のみ）として読める。
`MappingSQL()`は冪等で2回適用しても安全である。
互換用の第二の読み方は持たない——読むスキーマが2つになると、黙って役だけで動く
「旧モード」という特別な状態ができ、事実が1か所にまとまらないため（#8961）。
`TestCaseDatabaseRefusesAnOldPolicyRoleTableByNameAndMappingSQLRepairsIt`が、
列を落とした実表で名前付きエラー・修復後の読取り・元の行の残存・2回適用の冪等性を検証する。
`TestOrgAccessBindingForwardsOptionalApproverBases`は、未宣言がrole根拠のままであること、
`Responsibility`宣言が責任候補だけを、`Supervisor`宣言が上司候補だけを追加し互いに混同しないことを、
期待値として`orgaccess`の規則（`eligible/responsibility`・`eligible/supervisor`・
`ineligible/not_eligible`）で固定する。この拡張は**候補導出の幅**だけを変え、
Grant・実行権限・commit保証を与えない。有効化の採否は#2386/#5875のOwner判断である。
職務分掌（`Stage.Exclude`）は既存`Server.Decide`が取引内で`approval_action`を読み適用する（§9.5）。

### 9.5 候補・適格性・実行権限・業務Commitを分けて接続（2026-12-15）

`Server.DecideThroughOrgAccessFromDatabase` は、既存`orgaccess/postgres.Loader`から実組織Datasetを読み、
CaseDatabaseから既存`oapo` Case/policy/delegationと配備mappingを読み、`orgaccess`を明示的な
**preflight**として加える。値入力版`Server.DecideThroughOrgAccess`は合成入力用に残す。
順序は候補導出→承認適格性→既存実行権限→既存の同一DB取引の業務操作である。
候補・適格性からGrantは発行しない。

| 状態 | `EligibilityScope` | `Commit` | 業務への作用 |
| --- | --- | --- | --- |
| 候補者でない／本人不可 | `preflight-only` | `not-attempted` | `Server.Decide`を呼ばない。approval_action/Caseに触れない |
| preflight（Dataset読取り・mapping・oapo case読取り）で停止 | 空（Eligibility未確定） | `not-attempted` | 同上。**eligibilityを発明しない** |
| 組織適格だが既存oapo runtime roleが無い | `preflight-only` | `refusal-recorded` | 既存`Server.Decide`が拒否eventを記録して返す。承認action/Caseは変えない |
| 組織適格・既存runtime role/delegationも許可 | `preflight-only` | `approval-committed` | 既存`Server.Decide`がapproval_actionを追加し、Case stage/statusを同一取引で更新 |
| 既存`Server.Decide`を呼んだ後の拒否sentinel以外のerror | `preflight-only` | `unknown` | 結果照会なしに盲目的な再試行をしない |

**状態を昇格する順序が保証するもの**: `Commit`は`Server.Decide`を呼ぶ**直前**に`unknown`へ上げ、
nil応答の後だけ`approval-committed`にする。したがって、呼出し中に落ちた試行が`not-attempted`と
誤読されることはない。`not-attempted`は「既存操作を一度も呼んでいない」ことだけを意味する。

**`refusal-recorded`の検証**: `approval.go`の`refuse(Err...)`呼出し12件はすべて、`recordEvent("decision")`と
`INSERT INTO oapo.approval_action`より**前**に返る。`refuse`closer自身が`decision-refused`eventを
commitするため、`refusal-recorded`は「この試行は承認行を書いていない」ことを意味する。
一方`sendback`は承認行のINSERTと以前の承認の無効化を行う**成功する業務操作**であり、拒否sentinelではない。
`isCommittedRefusal`が列挙しない`ErrUnmappedStage`(MigrateCaseが直接`fmt.Errorf`で返しrollbackする)や
`ErrDelegationCycle/Chain/Amplification/Revoked`(`Decide`ではなく付与・取消し経路が返す)は、
この分類に含めない。この除外は**正しい**。

`TestDecideThroughOrgAccessGatesTheExistingBusinessOperation` を使い捨てPostgreSQL 17.12で
実行し、**PASS**（実org Datasetとoapo表を読取り、managerのapproval commit、self-approvalとnoncandidateの
未到達、delegateのon_behalf_of記録、orgaccess適格でも既存runtime authorizerが拒否され承認行は増えない一方で
`decision-refused`監査eventはcommit、別プロセスの実CLI argvがCASE-5を承認して再読込確認、
既存`Server.Decide`が受理後にDB障害で落ちた場合に`unknown`・`Before`あり・`After`なし・承認行増なしを確認、
の7 subtest）。CLIはDSNを`TEI_ORGACCESS_PG_DSN`環境変数から読み、`-confirm-case`を`-case`と完全一致させる。

**判定後の組織の変化（反例として固定）**: 8番目のsubtestが、Dataset snapshotを取った後に
`membership`を期限切れへ更新し、二つの経路を対照する。

| 経路 | 組織変更の観測 | 結果 |
| --- | --- | --- |
| 値入力版（古いDataset）へ同じsnapshotを渡す | しない | `eligible`→既存`Server.Decide`が実行され**commit**（望ましい挙動ではない） |
| DB読取り版（組織表を再読取り） | する | `ineligible/not_eligible`、`approval_action`は増えない |

この対照が示すのは二点である。(1)`orgaccess`の所属ゲート自体は正しく、変更後の組織で候補が消える。
(2) 残る限界は**snapshotの鮮度**だけで、呼出側が古い値Datasetを渡すと検出しない。したがって
`EligibilityScope="preflight-only"`は結果にも含める値であり、`eligible`をcommit保証として読ませない。
組織変更と業務commitの原子的統合は**未達**（#1174/#2386のOwner判断）。

**鮮度の限界**: org Datasetとoapo case/policy/delegationの読み取り、およびorg-access preflightと
`Server.Decide`の間には単一Snapshotを保証しない。したがって返却APIは`EligibilityScope="preflight-only"`
を結果にも含め、既存`Server.Decide`はCase/quote/stage/role/delegation/SoDを取引内で再検査する。
組織Membership/RoleAssignmentの更新とbusiness commitの原子性は保証しない。これは
`#1174`/`#2386`のOwner受理と、実Hostでの原子的なAuthority integrationを要する未達事項である。

### 9.6 承認の知識を標準業務部品として流通させる（2026-12-15）

§9.1〜§9.5で扱った候補導出・承認適格性・代理・職務分掌・実行権限・Commitの区別を、
`internal/standardcomponent`（PR #8875でmain統合済み）の**既存の意味宣言へ名前で結ぶ**形で部品化する。
専用Binderも第二の承認Engineも作らない。

PR #8954が`examples/standard-component-composition`へ`tei.std.approval`を追加する。

| 部品の項目群 | 案件側のData | 意味 |
| --- | --- | --- |
| `approval_case` | `org.approval_case` | 承認対象の案件（quote_digest・applicant・tenant・amount_minor・policy_version・stage） |
| `approval_action` | `org.approval_action` | 承認の記録（stage・decision・actor・on_behalf_of・business_date・valid） |
| `delegation` | `org.delegation` | 委任（delegator・delegate・role・期間） |
| `approver` | `org.assignment` | 承認候補を導く組織役割。`tei.std.organization/assignment.*`のaliasで属性を共有する |

機能は`approval.derive_candidates`（query、Effectを宣言しないCapabilityを名指す）と
`approval.decide`（command、`capability org.approval.decide`＋`pattern case_workbench.approve`）と
`approval.grant_delegation`（command、`capability org.delegation.grant`＋`pattern case_workbench.grant_delegation`。
`org.delegation.grant`は`effect create org.delegation`を宣言する）。`requires`は`tei.std.organization`と`tei.std.login`。
`go run ./cmd/tei standard-bindings -workspace examples/standard-component-composition`は
終了コード0・診断0件で、`tei.std.approval`は`resolved`、`requires`2件と項目群4件もすべて`resolved`、
`approval.decide`の`composition`は2件、`approval.grant_delegation`も2件とも`declared`。既存の`tei.std.login`（`resolved`）と
`tei.std.organization`（`partial`、optionalの`validTo`のみ未結合）は変更しない。

**「承認者が申請者でない」という規則はvalidationに書けない**: TEIのvalidation述語は
`positive`（数値属性前提）と`unique`（関係の一意性）だけであり、`subject_ref`の不一致を表す述語が無い。
#8954が`positive`を`org.approval_case.applicant`に付けたのは誤りで、
「申請者が正の数」という別の意味になっていたうえ`tei validate`が拒否していた。
この規則の正本は`orgaccess.DecideApproval`の自己承認拒否（`ReasonSelfApproval`→`ineligible`）であり、
§9.7の`OrgAccessPreconditions`がそれを停止条件として読む。**規則は判定機関に一つだけある。**

**この部品化が意味しないこと**: `Injection: injected`は「宣言上、必須項目とContextが揃い、
名指した既存宣言と矛盾しない」ことだけを意味する。承認できること・Grantがあること・
Effectが出たこと・意味が受理されたことではない。`pluginAssociation`は`state=absent, selected=false`で、
実Pluginの選択・導入・起動をしていない。§9.5の実行経路（`orgaccess`→`Server.Decide`→commit）は
referenceツール側の成果であり、この部品はその**知識の宣言上の流通形**であってRuntime接続ではない。

### 9.7 組織適格性を出荷の実行ゲートへ接続する（2026-12-16）

§9.5・§9.6の接続は参照ツールの中にあった。§9.7はそれを**出荷の実行境界**へ移したものである。

`internal/execution/org_access_preconditions.go` が
`OrgAccessPreconditions(decisions OrgAccessDecisions) PreconditionFunc` を一つだけ追加する。
形は`PermissionPreconditions`・`RulePreconditions`・`RequirementStops`・
`breakpointPreconditions`と同じで、**第二の認可Engine・Resolver・Status Enumは作らない**。

| `orgaccess.Decision` | plan step | 報告の言葉 |
| --- | --- | --- |
| `eligible` + `role` / `responsibility` / `supervisor` / `delegation` | 止めない | — |
| `ineligible`（自己承認・職務分掌・case_changed・not_eligible・not_candidate・delegation各種） | 止まる | `refuses` |
| `undecided`（candidates_unknown / candidates_cycle / delegation_ambiguous） | 止まる | `undecided`（拒否として丸めない） |
| 判定を読んでいない（zero `Decision`） | 止まる | capability名を名指し。**沈黙をeligibleと読まない** |
| 語彙にない新reason | 止まる | `unclassified`。新reasonがplanを暗く広げない |
| decisions sourceがnil | `nil` PreconditionFunc | runner自身の`no precondition check is configured`を維持 |

検証は三層ある。(1) 語彙表を独立Expectedで固定する試験。
(2) runnerのunattended gateへ実際に届くことを`RunPlan`で固定する試験
（`eligible`→step実行・journal `Completed`／拒否→blocked・step未実行・journal `Blocked`）。
(3) **実PostgreSQL**で loader → `LoadDataset` → `DecideApproval` → adapter → `RunPlan` を一気に通す
`TestOrgAccessPreconditionsGateARunPlanDecidedFromRealPostgres`。
さらに`tei.std.approval`の宣言からcapability identityを導出し（出荷exampleのworkspaceを読み
`standardcomponent.Resolve`で取る。identityの文字列を手で書かない）、それをplanのoperationとして
本番`RunPlan`へ渡す試験が、宣言変更に追従してgatingが成立することを確かめる。

**鮮度の限界を観測として記録する**: orgaccess-gated stepが残す`runlog.Record`には
organization datasetのidentityが無い（`PlanRevision`・`SourceRevision`はあっても、
person・org_unit・membership・role_assignment・occupancy・candidate・reason・
`eligible`・`on_behalf_of` は含まれない）。runnerがdecisionをdisposition時に読むことは
「いつ答えたか」を狭めるだけで、attemptにdatasetを束縛しない。解消は#1174/#2386のOwner判断
（effect直前の再評価／dataset版のpinning／一取引内Resolver）で、ここでは発明しない。

**未接続のまま記録した決定**: `OrgAccessPreconditions` は本番の呼出し元を持たない。
organization recordsから`OrgAccessDecisions`を組み立てる呼出し元は、製品CLI入口（§11-0）が
未接続なので存在しない。試験からのみ呼ばれる状態を、
`tools/reference-declared-mechanism-wiring` の基準（`testdata/not_reached_baseline.json`）に
`internal/execution` の件数として記録した。件数が増えたPRを落とす検査の例外として公表する形であり、
「配線済み」という意味ではない。配線するなら、製品CLIまたはHostが組織recordsを読んで
decisionsを供給する経路を作る（#1174/#2386）。

**CIの実coverage修正**: `tei-auth-security-postgres-ci.yml` の`paths:`に`internal/execution/**`を
追加した。無いと、このpackageだけを変えるPRでworkflowが発火せず、実DB試験がSKIPしたまま
通ったように見える（#8286 B1と同じ形）。加えて`tei-effect-fence-postgres-ci.yml` の
`postgres-conformance` jobは`./internal/execution`を`-run`なしで全部実行しSKIPを拒否するため、
orgaccess Dataset用のDSN・DBを用意した。DPR-Gateの検査対象packageにも`internal/execution`を足し、
次にこのpackageへDSN-gated testを追加した人が手で気付く必要がないようにした。

## 10. NOT RUN / NOT ACCEPTED

- **実IdP**。トークンは固定鍵のfixture。JWKSの取得・更新、鍵のTrust・失効、SAML、
  Authorization Code + PKCE、state/nonce、Session/Cookie/CSRFは未接続。
- **実PostgreSQLの組織Data**。Identity Link／Person Link／組織Personの実在の三段と、
  Membership/Position/Occupancy/RoleAssignment/ResponsibilityのDataset読み取りは、
  使い捨てDBの実表でPASSした（§9.1・§9.3）。残るのは大規模組織のScope選択、
  複数Host間の一貫性、配備の移行手順への組込みであり、**NOT RUN**。
- **実ケース表**。`oapo.approval_case` / `credit_step` / `policy` / `delegation`の最小参照スキーマからの読取りはPASSした（§9.4）。本番`oapo`の制約・Role・履歴、`approval_action`の現在の承認、書込みは
  していない。`HandlingUnit`の供給元も未決。
- **承認の実行**。使い捨ての最小`oapo`参照スキーマ上では、実CLI process（`go run ./cmd/tei-order-assist-offline approve`）から`DecideThroughOrgAccessFromDatabase`を呼び、既存`Server.Decide`へ到達し、approval_actionとCaseの変更を確認した（§9.5）。本番の`oapo`スキーマ制約・製品`tei` CLI/Host経路・Effect/Receipt・通知/ACK・担当者引継ぎは未接続。
- **現在Grantとの接続**。`orgaccess`適格性は`security.authorize`のGrantではなくpreflight。
  既存`Server.Decide`のruntime role/delegationが二段目の実行権限として残る。組織状態と
  business commitの原子的な同一Snapshotおよび実Effect直前の現在Authority連結は、#1174/#2386
  のOwner判断が必要で未実装。**preflight適格からcommitを保証しない。**
- **代理の現在権限**。委任・取消しのActor/Basisは記録するが、その権限の真正性は
  検証しない。金額上限と委任者の役割上限の整合も未検査。
- **Tenantの意味**。Scope文字列の記録だけ。所属からのTenant導出はしない（WU-10）。
- **Ownerの意味受理**。候補・適格・代理の規則の採否は#2386/#1174/#5875のOwner判断。
- **標準業務部品の実行接続**。`tei.std.approval`（§9.6）は宣言上の結合だけを返す。機能の実行、
  実Pluginの選択・導入・起動、Effect・Receipt、部品の意味受理は未接続。`injected`を実行許可や
  承認成功と読まない。配備の実値mapping（principal→Person等）も引き続き配備が明示する。

## 11. 次の最小差分

- **§9.7の実行ゲートは実装済み（#8999）**。`internal/execution/org_access_preconditions.go` が
  `orgaccess.Decision`を`PreconditionFunc`へ写し、実PostgreSQLの`RunPlan`で止まる/通ることを検証した。
  残るは**本番の呼出し元**である: organization recordsから`OrgAccessDecisions`を組み立てる経路が無いため、
  このadapterは試験からのみ呼ばれる（`tools/reference-declared-mechanism-wiring`の基準に記録済み）。
  製品CLIまたはHostが組織recordsを読んでdecisionsを供給するのが次の配線である（#1174/#2386）。

0. **製品CLI入口**。`tools/reference-order-assist-provider-offline approve`は実org Dataset・実oapo Case/policy/delegationを読み、orgaccess preflight→既存Server runtime authorization→approval_action/Case commitまで実CLIで通る（§9.5）。これはreference toolであり、**出荷`tei`コマンドには未接続**。製品入口を足す場合は、既存`cli_contract`・help・失敗コード・`authorityLimits`に従い、第二の認可Engineを作らない。
1. **実PostgreSQLのDataset読み取り（実装済み、§9.3）**。次は大規模組織のScope（全件か対象OrgUnit/Personか）、複数Host間の一貫性、Deployment移行手順をOwner判断で扱う。
2. **Plugin meaning bindingとの接続**。PR #8875の`standardcomponent`へ承認を`tei.std.approval`として
   接続した（§9.6、PR #8954）。これで候補導出・承認・代理・職務分掌の知識は**宣言上の部品**として
   流通できる。残るのは次の二点である。(1) 配備の**実値**mapping（principal→Person / policy role→org role /
   case→HandlingUnit）を既存のbinding declarationから正準に導出できるか。#8875と#951の
   Plugin Contract/Provider Conformanceは意味宣言と実装選択であり、現段階ではruntime actor valuesや
   authorityを供給しないため、値の対応は配備明示のままにする。(2) 部品の`injected`を実行へ接続する
   Runtime経路は未接続であり、Plugin名・contract適合・宣言roleだけで実Grantは発行しない。
3. **規程ガバナンスAdapter**。`governance.control.approvalRole`と規程の対象/版を`orgaccess`候補・適格へ結び、承認実行は既存`command`/`effectcommit`境界で行う。規程表・承認記録・外部Effectを二重化しない。
4. **実IdP**。ローカルOSS IdPのJWKSを`oidcjws`の鍵集合へ供給し、鍵更新・失効の負例を実HTTP経路で確認する（#3412/#1043）。
5. **原子的な現在Authority**。org Dataset snapshotと既存oapo transactionの間のTOCTOUを解くOwner受理済み機構が必要。実Effect直前の再評価、Dataset version pinningまたは一取引内Resolverを設計する（#1174/#2386）。
6. **代理の役割上限**。委任の金額上限が委任者の役割上限を超えないことを、#5875のOwner判断と合わせて検査する。
