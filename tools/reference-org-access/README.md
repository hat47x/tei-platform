# reference-org-access: 組織・業務権限・動的承認・代理の一往復

`tei/internal/security/orgaccess` を、実CLIの一つの入口から操作して確かめる参照実装である。

```
IDトークン → 署名・claim検証（oidclogin）
           → Identity Link → 業務subject
           → Person Link → 組織Person
           → 所属・職務・役割（as-of）
           → 動的承認候補の導出（読み取り専用）
           → 本人不可・職務分掌・代理Scope・ケース版を適用
```

このCLIは**承認を実行しない**。承認適格性を返すだけで、Grant・Effect・Receipt・通知・
`oapo.approval_action`への書込みは行わない。

## 実行

```sh
GOTOOLCHAIN=go1.26.12 go run ./tools/reference-org-access \
  -scenario tools/reference-org-access/testdata/scenario.json
```

終了コード:

| code | 意味 |
| --- | --- |
| 0 | シナリオを評価し、`-strict=true` の期待がすべて一致 |
| 1 | 期待不一致（`mismatches`をstderrとJSONへ残す） |
| 2 | シナリオ・参照・トークン配備の不備、IOエラー |

フラグ:

| flag | 既定 | 内容 |
| --- | --- | --- |
| `-scenario` | 必須 | シナリオJSONのパス |
| `-out` | 空 | 同じ結果JSONをファイルへ書く |
| `-request` | 空 | 指定IDの要求だけを評価する（識別子は変えない） |
| `-strict` | `true` | 各要求の`expect`と突き合わせ、不一致なら1 |

## 実測（2026-12-14、このworktree）

```text
$ go run ./tools/reference-org-access -scenario tools/reference-org-access/testdata/scenario.json
EXIT=0
mismatches []
R-01 eligible role          candidates=multiple [person-01 person-05 person-07]
R-02 eligible responsibility candidates=multiple [...]
R-03 eligible delegation    delegationId=del-01 onBehalfOf=person-01
R-04 ineligible self_approval
R-05 ineligible case_changed
R-06 ineligible not_eligible        (代理のCaseScope不一致)
R-07 ineligible not_eligible        (代理のTenantScope不一致)
R-08 ineligible not_eligible        (代理の金額上限超過)
R-09 ineligible unknown_actor
R-10 undecided candidates_unknown   (上司unitの欠落)
R-12 ineligible separation_of_duties
```

`principal-01`のIDトークンはEd25519の実署名で検証される（`kid=k1`, `alg=EdDSA`,
`exp=2030-01-01`）。`principal-02`は`principal-only`のため`no_business_subject`、
`principal-03`はPerson Linkが期限切れのため`unknown_subject`で拒否される。
`principal-04`以降はHostが検証済みの身元として`hostVerified`を使う（署名検証はしない）。

同じトークンから解決した業務subject `subject-order-editor` は、既存の
`reference/legacy-auth/users.json`・`authorization.json` と
`security.authorize` のAdapterへも渡せる（`main_test.go` の
`TestVerifiedSubjectReachesExistingLegacyAuthorization`）。`execute`/`order_entry.submit_order`
は`allowed`、`subject-order-viewer`は`denied`になる。承認の`eligible`をGrantへ昇格させていない。

## シナリオの項目

| 項目 | 内容 |
| --- | --- |
| `provider` / `issuer` / `clientId` | トークン検証の配備期待値。完全一致のみ |
| `keys[]` | Ed25519の`kid`・`alg=EdDSA`・base64urlのraw公開鍵 |
| `asOf` | トークン検証と全判断の基準時刻（再現可能） |
| `identities[]` | `token`（実署名検証）または`hostVerified:true`（Host検証済みの三つ組） |
| `identityLinks[]` | 外部Identity → principal / 業務subject。`scope`は`business-subject`か`principal-only` |
| `personLinks[]` | 業務subject → 組織Person。`notAfter`は半開区間 |
| `persons[]` | 組織に実在するPerson |
| `orgUnits[]` | `supervisor`は構造Relation（権限ではない） |
| `memberships[]` / `positions[]` / `occupancies[]` | 所属・職務。Membershipは候補の所属ゲート |
| `roleAssignments[]` | 業務役割。Grantではない |
| `responsibilities[]` | 対象unitへの責任 |
| `cases[]` | `quoteDigest`（ケース版）、`applicant`、`tenant`、`amountMinor`、`handlingUnit`、`policyVersion` |
| `policies[]` | `requiredRole`、`includeResponsibility`、`includeSupervisor`、`excludedRoles` |
| `delegations[]` | 現在有効な代理のみ。`revoked:true`の履歴行は読み込まない |
| `requests[]` | `expectedQuoteDigest`は必須。`expect`は独立Expected。`asOf`を書く場合はシナリオの`asOf`と同じ時刻だけを許す（Identityの解決はシナリオ時刻で一度だけ行う） |

`delegations[]`は読み込み時に`GrantDelegation`を通すため、自己委任・重複・連鎖・循環・
期間・上限の不変条件がCLI実行で検査される。委任行の`From`/`To`は閉区間、Membershipは
半開区間である。

## 試験

```sh
GOTOOLCHAIN=go1.26.12 go test ./tools/reference-org-access -count=1
```

固定Fixtureの一往復、`-strict`の一致/不一致（終了コード1）、未知の要求ID（終了コード2）、
`-request`の絞り込み、誤署名トークンの拒否（プロセス異常にしない）、鍵欠落の配備不備
（終了コード2）、スキーマ不一致を固定する。

## この実行が確かめること／確かめないこと

**確かめる:**

- 実Ed25519署名のIDトークンを`oidclogin`で検証し、その三つ組だけからIdentity Linkを引く。
- 検証済みIdentity → 業務subject → 組織Person → 組織実在の三段が、拒否を含めて動く。
- その業務subjectを既存の`security.authorize` Adapterへ渡し、既存fixtureのallow/denyが
  そのまま返る（新しい認可Engineではない）。
- 組織の所属・職務・役割・責任から承認候補を読み取り専用で導出する。
- 本人不可、職務分掌、代理のCase/Tenant Scope、金額上限、ケース版の不一致を拒否する。
- 候補が未確定（上司unit欠落）のとき`undecided`を返し、不適格と丸めない。
- CLIのJSONが要求・期待・候補・代理の根拠を再現可能に出力する。

**確かめない（NOT RUN / NOT ACCEPTED）:**

- 実IdP・実Session・実Cookie/CSRFを伴うE2E。トークンは固定鍵のfixtureであり、
  鍵のTrust・更新・失効は未検証。
- 実PostgreSQLの組織Data・ケースDataからの読み取り。Fixtureはメモリ上の値。
- 実ケース固有モデル（`oapo.approval_case`等）との接続。フィールド名と意味を合わせた
  参照までで、実表の読み書きはしていない。
- 承認の実行、Effect、Receipt、通知、担当者の引継ぎ。
- Ownerの意味受理。承認候補・適格性・代理規則の採否はOwnerが決める。
