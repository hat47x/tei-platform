# orgaccess/postgres: 組織Datasetの実表読み取り

`orgaccess` が読む `Dataset` を、配備が固定したPostgreSQLの表から一枚のスナップショットで
読み取る参照実装である。所属・役割・責任の**意味**は付与しない。表と列の対応だけを行う。

## 表の契約

| 表 | 列 |
| --- | --- |
| `person` | `person_id` |
| `org_unit` | `org_unit_id`, `supervisor_id`（NULL可） |
| `membership` | `person_id`, `org_unit_id`, `valid_from`, `valid_to`（NULL可） |
| `position` | `position_id`, `org_unit_id` |
| `occupancy` | `person_id`, `position_id`, `valid_from`, `valid_to`（NULL可） |
| `role_assignment` | `person_id`, `role_id`, `valid_from`, `valid_to`（NULL可） |
| `responsibility` | `person_id`, `org_unit_id`, `valid_from`, `valid_to`（NULL可） |

- `valid_to` のNULLは「終端なし」。Membershipは`[valid_from, valid_to)`の半開区間で、
  `valid_to`ちょうどは含まない。
- `SchemaSQL()` は参照用のDDLを返すだけで、適用はしない。配備の移行手順へ埋め込む。
- `New` は接続poolとスキーマ名を検証して固定し、表を作らない。
- `LoadDataset` は`REPEATABLE READ`・`READ ONLY`の一取引で各表の可視行を読む。
  同一スナップショットを使う設計だが、別接続が読み取り途中に更新する実DB対照は未検証。
- 表が無い・列が違う・接続できない場合は実行エラー。読めた行が0件であることと読み取り
  失敗は区別するが、0件だけで組織に誰もいないとは確定できない。
- 配備が、必要な全表と全行を読み取れること、参照先の整合性が保たれることを保証する
  前提の参照実装である。RLS・ビュー等による不可視行や欠落した参照先を完全性検査で
  検出する仕組みは未実装。一貫したスナップショットは全件性の証拠ではない。
- 大量の組織で対象Scopeを絞る場合も、候補の導出に必要な行・関係が揃う範囲を配備側で
  定める必要がある。完全性が未確認のDatasetを根拠に候補なし・一意・権限成立を確定
  しない。このLoaderはその判断や権限の発行を行わない（**NOT RUN**）。

## 実DB試験

```sh
TEI_ORGACCESS_PG_DSN=postgres://... go test ./internal/security/orgaccess/postgres -count=1
```

`TestLoaderReadsTheOrganizationDatasetFromRealPostgres` は、使い捨てスキーマに
`SchemaSQL()`を適用し、Person/OrgUnit/Position/Membership/Occupancy/RoleAssignmentを
実際にINSERTして`LoadDataset`→`ResolveCandidates`→`DecideApproval`まで通す。
Membershipが期限切れのPersonが候補から外れること、表を落とした後に読み取りが
実行エラーになること、未構成のLoaderが拒否されることを独立Expectedで固定する。

## この層が決めないこと

- Tenant、権限、所属の意味。`orgaccess`のOwner（#2386/#1174/#2020）が決める。
- 実Effect、承認の実行、通知、Grant。未実装。
- 複数Host間の一貫性、移行手順への組込み、大規模データの性能。**NOT RUN**。
