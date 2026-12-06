# personlink postgres

認可subjectと組織モデルの `organization.person.person_id` の結び付けを、PostgreSQLの1表 `person_link` に保存する参照実装である。

## 使う前に

- `SchemaSQL()` は配備の移行手順へ埋め込むSQLを返す。**この関数は何も適用しない。** 自動でMigrationを流さない。
- `schema` は配備が決める。要求本文から受け取らない。
- **この層は組織モデルを解釈しない。** `person_id` は文字列として保存するだけで、`organization.person` に実在するかは確かめない。実在確認は組織モデルのOwnerの責務である（[#2386](https://github.com/hat47x/tei-platform/issues/2386)）。外部キーを張ると、この層が組織の物理schemaへ依存してしまう。

## 表が強制するもの

| 制約 | 意味 |
| --- | --- |
| 部分一意索引 `person_link_current_subject`（`WHERE revoked = false`） | 取り消されていない結び付けは、同じSubjectに高々一つ |
| `CHECK person_link_subject_kind` | `subject_kind = 'authorization-subject'` だけを許す |
| `CHECK person_link_identity_shape` | subject・person・記録者・根拠が非空、かつ記録者 ≠ subject |

Goの型検査を通らない直接Writerも、この三つで拒否される。

## `identitylink/postgres` と同じ形にした理由

二つのlink層が同じ規則で動かないと、同じ入力の結果が保存先によって変わる。次を揃えた。

- 一意性の確認と挿入は一つの文（`ON CONFLICT ... DO NOTHING`＋部分一意索引）。同時実行でも二行目を作らない。
- 取り消しは Subject と Person の組を要求する。Subject だけを知る第三者が別の人物の結び付けを取り消せない。
- 行は消さず `revoked = true` にする。履歴が残る。
- `recorded_at` はDBの `now()`。解決の期限判定は呼出側の時計であり、別の問いとして扱う。

## 期限切れの扱い

**取り消されていない限り、そのSubjectの枠を占有する。** 期限が過ぎていても、明示的に取り消されるまで新しい結び付けは作れない。部分一意索引は呼出側の時計を評価できないため、保存先ごとに「期限切れは枠を空ける」規則を変えると、メモリ実装とDB実装で結果が分かれる。

## 実DB試験

`TEI_PERSONLINK_POSTGRES_DSN` が設定されている場合だけ実行する。CIの `.github/workflows/tei-person-link-postgres-ci.yml` は、この環境変数が空でないことを明示的に検証したうえで `-race -count=3` で走らせる（空のDSNで緑になることを防ぐため）。

```sh
TEI_PERSONLINK_POSTGRES_DSN='postgres://user@127.0.0.1:5432/postgres?sslmode=disable' \
  go test ./internal/security/personlink/postgres/ -count=1 -v
```

試験は `tei_plink_<hash>` という使い捨てスキーマを作り、終了時に削除する。

## この実装が保証しないこと

- **`person_id` の実在**。組織Dataを読まない（意図的）。
- 複数Host間の時計同期。
- 監査記録の保存期間・改ざん不能性・署名（[#2845](https://github.com/hat47x/tei-platform/issues/2845)）。
- 結び付けをしてよいかのAuthorityの判断。`recorded_by`/`recorded_basis` の真正性は検証しない。
- 人事システム（HR）からの同期、異動・退職の反映、同期遅延の上限。

設計の全体は [`plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md`](../../../../plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md) を参照。