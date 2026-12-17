# decidedbinding postgres

決定された結び付けを、PostgreSQLの表に保存する参照実装である。外部IdPの主体とアプリケーション主体の結び付けは `identity_link`、認可subjectと組織Personの結び付けは `person_link` に置く。二つの表の宣言・追記・取り消し・読取りは `provider.go` の `table` 型の一か所にあり、使い方ごとの列と制約だけを分ける。

## 使う前に

- `SchemaSQL()` は二つの表、`LinkSchemaSQL()`・`PersonSchemaSQL()` は片方の表のSQLを返し、配備の移行手順へ埋め込む。表の定義は統合前と同じであり、既存の行はそのまま読める（旧記録の読み戻しは `TestOldRecordsReadBackAndRepeatedDeclarationLeavesThemUnchanged`）。**この関数は何も適用しない。** 自動でMigrationを流さない。
- `schema` は配備が決める。要求本文から受け取らない。
- 三つ組 `(provider_id, issuer, subject)` は正規化しない。`Issuer` の末尾 `/`、大小文字、既定ポートを同一視しない。

## 表が強制するもの

| 制約 | 意味 |
| --- | --- |
| 部分一意索引 `identity_link_current_external`（`WHERE revoked = false`） | 取り消されていない結び付けは、同じ三つ組に高々一つ |
| `CHECK identity_link_scope_shape` | `principal-only` は `business_subject` 空、`business-subject` は非空 |
| `CHECK identity_link_actor_shape` | 記録者と根拠が非空、かつ記録者 ≠ 記録対象のprincipal |

Goの型検査を通らない直接Writerも、この三つで拒否される。

## 期限切れの扱い

**取り消されていない限り、その三つ組の枠を占有する。** 期限が過ぎていても、明示的に取り消されるまで新しい結び付けは作れない。部分一意索引は呼出側の時計を評価できないため、保存先ごとに「期限切れは枠を空ける」規則を変えると、メモリ実装とDB実装で同じ入力の結果が分かれる。枠を空ける操作は取り消し（記録が残る）に限る。

`recorded_at` はDBの `now()` を使う。「いつ記録したか」は配備の時計が正であり、解決の期限判定に使う呼出側の時計とは別の問いである。

## 表が強制するもの（`person_link`）

部分一意索引 `person_link_current_subject`（`WHERE revoked = false`）、`CHECK person_link_subject_kind`、`CHECK person_link_identity_shape`。`person_id` は文字列として保存するだけで、組織モデルへの外部キーを張らない。

## 実DB試験

`TEI_DECIDED_BINDING_POSTGRES_DSN` が設定されている場合だけ実行する。設定が無いと `openProvider` が `t.Skip` する。CIの `.github/workflows/tei-decided-binding-postgres-ci.yml` は、この環境変数が空でないことを明示的に検証したうえで `-race -count=3` で走らせる（空のDSNで緑になることを防ぐため）。

```sh
TEI_DECIDED_BINDING_POSTGRES_DSN='postgres://user@127.0.0.1:5432/postgres?sslmode=disable' \
  go test ./internal/security/decidedbinding/postgres/ -count=1 -v
```

試験は `tei_decbind_<hash>` という使い捨てスキーマを作り、終了時に削除する。

## この実装が保証しないこと

- 複数Host間の時計同期。
- 監査記録の保存期間・改ざん不能性・署名（[#2845](https://github.com/hat47x/tei-platform/issues/2845) のOwner）。
- 結び付けをしてよいかのAuthorityの判断。`recorded_by` / `recorded_basis` の値の真正性は検証しない。呼出側の現在の権限が決める。
- `Issuer` の真正性。実IdPでのトークン検証は別（[#3412](https://github.com/hat47x/tei-platform/issues/3412)）。
- 行の暗号化、Tenantごとの鍵、データ所在。

設計の全体は [`plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md`](../../../../plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md) を参照。
