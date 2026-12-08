# with-database — 意味と表をつなぐ

意味の定義、データベースの宣言、永続化の対応、アプリケーションの宣言を持ちます。`desired-schema` で実際のDDLを出せます。

## 含むもの

```text
with-database/
  tei.workspace.yaml                                  sources: [semantic, databases, applications]
  semantic/customer.tei                               namespace change_me / data Customer（属性3つ）
  databases/customer-core/database.tei                database customer_core（relational / managed-here）
  databases/customer-core/persistence/customer.tei    persist customer_core.customer（表 public.customers）
  applications/customer-app/application.tei           application customer_app
```

## 使い方

```sh
go run ./cmd/tei validate -workspace templates/with-database
go run ./cmd/tei desired-schema -workspace templates/with-database -database customer_core -provider postgres -format sql
```

## 確かめられること

- `tei validate` が `ok` を返す（実測：終了コード0、警告なし）
- `desired-schema` が、永続化の宣言からDDLを出す（実測）

  ```sql
  CREATE TABLE "public"."customers" ();
  ALTER TABLE "public"."customers" ADD COLUMN "customer_id" pg_catalog.varchar NOT NULL;
  ALTER TABLE "public"."customers" ADD COLUMN "name" pg_catalog.varchar NOT NULL;
  ALTER TABLE "public"."customers" ADD COLUMN "email" pg_catalog.varchar;
  ALTER TABLE "public"."customers" ADD PRIMARY KEY ("customer_id");
  ```

- 列ごとの `required` / `optional` が `NOT NULL` の有無になる（`email` は `optional` なので `NOT NULL` が付かない）

## 確かめられないこと

- **出したDDLを実際のPostgreSQLへ適用していません。** このテンプレートは接続先を持たず、`psql` も使いません。DDLの形は生成結果の確認であり、適用・読取の成功ではありません
- 画面の生成、データの登録・照会・更新・削除
- 環境とプロバイダの束縛。`environments/` を持たないため、`plugin-resolve` は対象がありません

## 次に進む

プラグインを選び、実行計画まで通す場合は[with-plugin](../with-plugin/README.md)へ進んでください。