# decidedbinding

「誰かが同じ主体だと決めた」結び付けの記録を扱う一つの部品である。旧 `identitylink` と旧 `personlink` を統合した（#8532、#7160 の判断 1）。

## 二つの使い方

| 使い方 | 型 | 鍵 | 結び付け先 |
| --- | --- | --- | --- |
| 外部IdPの主体 → アプリのprincipal（と必要なら業務subject） | `Link`、`ExternalIdentity`、`Scope` | `ProviderID`・`Issuer`・`Subject` | `PrincipalID`、`SubjectID` |
| 認可subject → 組織Person | `PersonLink`、`Subject`、`SubjectKind` | `Kind`・`ID` | `PersonID` |

主体の種類（`SubjectKind`）と組織の範囲（`Provider`・`Issuer`）は一つの鍵へ潰さない。使い方ごとに型と表（`identity_link`、`person_link`）を分け、同じ文字列が別の使い方・別の範囲で現れても衝突しない。

## 共通にするもの（`binding.go`）

| 保証 | 内容 |
| --- | --- |
| 一意性 | 同じ鍵に現在有効な結び付けは高々一つ。二つは `ErrAmbiguousLink` / `ErrAmbiguousPerson` |
| 不在・失効・期限切れ | 一つの区別しない拒否。error にしない |
| 保存先の障害・別の鍵を返す保存先 | 実行エラー。拒否に丸めない |
| 期限の区間 | `NotAfter` ちょうどは失効（半開区間） |
| 決定 | 作成・取り消しは `Actor` と `Basis` を要求する |
| 自己決定の禁止 | 結び付けられる主体自身の決定を拒否する |
| 取り消し | 追記であり、過去の記録を消さない。鍵と結び付け先の組を要求する |

## この部品が決めないこと

所属（Membership）・役職・権限の導出、認可、認証、Person の存在確認。`personresolution`（Identity Link から人物を解決する）と `orgperson`（人物が組織に実在するかを確かめる）は人物の解決という別の責務であり、この部品に含めない（#7760）。

`SubjectFromIdentityLink` は写しであって同定ではない。`business-subject` の `Link` だけが認可subjectを持つ。

## 保存先

`Ledger`（`LinkLedger`）はメモリ上の履歴の参照実装である。PostgreSQLは [`postgres`](postgres/README.md) に、二つの表の宣言と保存を一か所で持つ。

設計の全体は [`plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md`](../../../plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md) を参照。
