# 実MySQLスイートをローカルで実行する

MySQL provider の実MySQL試験を、CI と同じ条件で手元で再現するための手順。実PostgreSQL の手順は [postgres-local-suites](postgres-local-suites.md)。

## 対象

- `internal/database/providers/mysql` — MySQL 8.4.11 での物理実現・DDL 描画・introspection・収束の往復（`TestMySQLGeneratedDDLAppliesAndConverges`、`TestMySQLForeignKeyOnDeletePolicyRoundTrips`、`TestMySQLPolicyRefusalReachesTheDesiredPath`）、named parameter の束縛（`TestBindNamedParameters*`）
- `internal/driver/queryruntime/mysql` — Contract Query Runner の実MySQL実行と値の形（`TestRunnerHandsTheBoundaryTheTextTheDriverMeant`）
- `internal/driver/validationread` — D1 の第三のエンジン。直接読み（`TestD1TheSameRequirementAnswersTheSameOnMySQL`）、CTE+COUNT（`TestD1ExtensionCountViaCTEAnswersTheSameOnMySQL`）、JOIN fanout（`TestD1ExtensionJoinFanoutAnswersTheSameOnMySQL`）、金額の並び（`TestD1TheAmountOrderDiffersBetweenProviders` の mysql 半分）。同じ業務要件を実 MySQL で読み、SQLite・PostgreSQL と同じ独立 Expected（Rule 三値）と照合する

## 安全に使う前提

**この手順が対象にするのは、使い捨てのローカルMySQLだけです。** 試験は表を作成・削除します（往復試験は、確認変数で指定したデータベース内の**すべての基底表を消してから**適用します）。本番DBや共有DBには接続しないでください。

- Docker（WSL 上で動作確認済み）
- `go`

## 1. MySQL fixture を立てる

```bash
docker run -d --name tei-mysql-fixture \
  -e MYSQL_ROOT_PASSWORD=local_fixture_only \
  -e MYSQL_DATABASE=tei_mysql_e2e \
  -p 55433:3306 \
  --restart unless-stopped \
  mysql:8.4 --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci

# 起動待ち（初回は数十秒）
until docker exec tei-mysql-fixture mysqladmin ping -uroot -plocal_fixture_only --silent 2>/dev/null; do sleep 5; done
```

**DB名は契約です**: 確認変数が `tei_mysql_e2e` を要求するので、fixture もこの名前で作ります。パスワードはリポジトリへ書かず、環境変数か手元の実行で渡します。

## 2. DSN を設定して試験を走らせる

```bash
export TEI_MYSQL_DSN='root:local_fixture_only@tcp(localhost:55433)/tei_mysql_e2e?parseTime=false&loc=UTC'
export TEI_MYSQL_CONFIRM_ISOLATED=tei_mysql_e2e

# MySQL provider の実測（物理実現・DDL・introspection・収束・束縛）
go test -count=1 -v ./internal/database/providers/mysql/

# Contract Query Runner の実MySQL実行と値の形
go test -count=1 -v ./internal/driver/queryruntime/mysql/

# D1 の第三のエンジン（同じ業務要件を実MySQLで読み、独立Expectedと照合）
export TEI_VALIDATION_READ_MYSQL_DSN="$TEI_MYSQL_DSN"
export TEI_VALIDATION_READ_MYSQL_CONFIRM_ISOLATED=tei_mysql_e2e
go test -count=1 -v -timeout 25m \\
  -run '^TestD1TheSameRequirementAnswersTheSameOnMySQL$|^TestD1ExtensionCountViaCTEAnswersTheSameOnMySQL$|^TestD1ExtensionJoinFanoutAnswersTheSameOnMySQL$|^TestD1TheAmountOrderDiffersBetweenProviders$' \\
  ./internal/driver/validationread
```

CI は `.github/workflows/tei-mysql-suites-ci.yml` が同じ DSN・確認変数・試験名で走らせ、**DSN を設定しても SKIP したら失敗させる**（DSN-gated 試験の規約）。

DSN を設定しない場合、試験は SKIP します。SKIP を成功と読まないこと。

## 3. 記録

- 実測日: 2026-12-10、MySQL 8.4.11（`SELECT VERSION()` の戻り）
- 型の振る舞いの実測は `internal/database/providers/mysql/realization_policy.go` と `realization_policy_test.go` のコメント、方言の制限文書 §4f に記録した
