# 実PostgreSQLスイートをローカルで実行する

[`tei-postgres-unrun-suites-ci.yml`](../.github/workflows/tei-postgres-unrun-suites-ci.yml) がCIで実行する実PostgreSQLの試験を、手元でも同じ条件で再現するための手順です。単一DBの利用者向け手順は[はじめての一変更](first-change.md)にあります。

## 安全に使う前提

**この手順が対象にするのは、使い捨てのローカルPostgreSQLだけです。** 試験は表を作成・削除し、スキーマを変更します。本番DBや共有DBには接続しないでください。

- PostgreSQL（`psql`を含む）が `localhost` で動いていること
- 7つの**空のデータベース**を作成できる権限があること
- `go`・`git`・`awk` が実行するシェルから呼び出せること
- Chrome を使う節（4.4）では **Node 18以上**と Chrome か Edge
- WindowsではWSLなどのPOSIXシェルを使うこと（**WSL 22.04で実行済み**。PowerShellでの実行は未確認）

CIのworkflowは service container を使いますが、ローカルでは同じDB名を作れば同じ試験が動きます。**DB名は契約です**（workflowの「実PostgreSQLの試験を実行」ステップ冒頭のコメント）。各スイートは、接続先DB名が期待する名前と一致しない限りDDLを拒否します。

remote-supplyの買い手縦断には、別の空DB `tei_supply_buyer_e2e` を使います。この試験が作るのは`public.supply_coverage_purchase_requests`だけです。DSNは`TEI_SUPPLY_BUYER_PG_DSN`および`TEI_COMMAND_STORE_PG_DSN`、明示確認は`TEI_SUPPLY_BUYER_PG_CONFIRM_ISOLATED=tei_supply_buyer_e2e`です。詳細は[供給回答統合例](../examples/supply-coverage/README.md)を参照してください。

## 1. 7つの空のデータベースを作る

```bash
export PGHOST=localhost
export PGPORT=5432
export PGUSER='<利用者>'
export PGPASSWORD='<パスワード>'   # リポジトリへ書かない

for name in \
  tei_command_e2e \
  tei_command_pg_e2e \
  tei_standard_crud_e2e \
  tei_saveunit_e2e \
  tei_expected_state_e2e \
  tei_web_scoped_e2e \
  tei_org_axis_e2e \
  tei_regulation_governance_e2e \
  tei_destination_order_e2e \
  tei_studio_e2e \
  tei_fixture
do
  createdb "$name"
done
```

`createdb` が無い場合は `psql -d postgres -c 'CREATE DATABASE <name>'` でも作れます。**既に存在するDBを再利用しないでください。** 前回の試験の表やデータが残っていると、期待しない結果になります。

### 1.1 照合順序（collation）をCIと同じにする

CIのサービスコンテナは `postgres:16` を既定の照合順序（glibc の `en_US.utf8` 相当）で起動します。**実DBの試験には、Queryの `ORDER BY` が返す行順を期待値として固定しているものがあります。その行順はDBの照合順序が決めるので、手元のDBの既定がCIと違うと、製品が正しく動いていても試験がFAILします。**

手元のPostgreSQLの既定がWindowsの `Japanese_Japan.932` などCIと違う場合は、使い捨てDBをCIに近い照合順序で作ってください。

```bash
# libc の en_US.UTF-8 が使える環境（Linux/WSL）
createdb --template template0 --locale 'en_US.UTF-8' tei_destination_order_e2e

# ICU を使う場合（Windowsの実PostgreSQLでも作れる）
psql -d postgres -c "CREATE DATABASE tei_destination_order_e2e TEMPLATE template0 \
  LOCALE_PROVIDER icu ICU_LOCALE 'en-US' LC_COLLATE 'C' LC_CTYPE 'C'"
```

作ったDBの照合順序は次のSQLで確認できます。

```sql
SELECT datcollate, datlocale FROM pg_database WHERE datname = current_database();
```

**2026-12-14の実測（Windows実PostgreSQL 17.12）**: 既定の `Japanese_Japan.932` で `TestIndependentWarehouseDataFormThroughProductView` が、ICUの `und-u-ka-shifted` で `TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI` が、それぞれ行順の不一致でFAILしました。どちらも製品の不具合ではなく、**期待値の行順が照合順序に依存していた**ためです。この2試験は期待値を照合順序に依存しない形（DB自身に並べさせた順と照合する形）へ直しました（[#2586](https://github.com/hat47x/tei-platform/issues/2586)）。

**他の実DB試験を追加するときは**、`ORDER BY` の結果を行順で厳密に照合しないでください。行の集合と答えを独立した期待で照合し、順序を確かめたい場合はDB自身に並べさせた結果と照合するか、試験用DBの照合順序を固定してください。

## 2. 環境変数を設定する

workflow の `env:` と同じ変数を設定します。`PGUSER`・`PGPASSWORD` は前の手順で設定した値を使います。

```bash
export TEI_COMMAND_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_command_e2e?sslmode=disable"
export TEI_COMMAND_STORE_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_command_pg_e2e?sslmode=disable"
export TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=tei_command_pg_e2e
export TEI_STANDARD_CRUD_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_standard_crud_e2e?sslmode=disable"
export TEI_STANDARD_CRUD_PG_CONFIRM_ISOLATED=tei_standard_crud_e2e
export TEI_SAVEUNIT_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_saveunit_e2e?sslmode=disable"
export TEI_THREE_ELEMENT_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_three_element_e2e?sslmode=disable"
export TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED="tei_three_element_e2e"   # 使い捨てDBであることの明示（このDBにだけ書き込む）
export TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e
export TEI_EXPECTED_STATE_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_expected_state_e2e?sslmode=disable"
export TEI_EXPECTED_STATE_PG_CONFIRM_ISOLATED=tei_expected_state_e2e
export TEI_WEB_SCOPED_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_web_scoped_e2e?sslmode=disable"
export TEI_WEB_SCOPED_PG_CONFIRM_ISOLATED=tei_web_scoped_e2e
export TEI_ORG_AXIS_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_org_axis_e2e?sslmode=disable"
export TEI_ORG_AXIS_PG_CONFIRM_ISOLATED=tei_org_axis_e2e
export TEI_VIEW_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_destination_order_e2e?sslmode=disable"
export TEI_VIEW_PG_CONFIRM_ISOLATED=tei_destination_order_e2e
export TEI_WEB_READ_PG_DSN="$TEI_VIEW_PG_DSN"
export TEI_WEB_READ_PG_CONFIRM_ISOLATED=tei_destination_order_e2e
export TEI_TEST_POSTGRES_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_fixture?sslmode=disable"
export TEI_TEST_POSTGRES_CONFIRM_ISOLATED=tei_fixture
```

`TEI_WEB_READ_PG_DSN` は `TEI_VIEW_PG_DSN` と同じDBを共有します（workflow の `env:` にあるコメント）。`TEI_TEST_POSTGRES_DSN` も `tei_fixture` を共有します（workflow の `env:` にあるコメント）。**別DBを作っても分離は増えません。**

## 3. スイートとDBの対応

| スイート | DSN | 主な試験 |
| --- | --- | --- |
| コマンドのライフサイクル | `TEI_COMMAND_PG_DSN` | `internal/command/lifecyclepg` |
| 標準CRUD | `TEI_STANDARD_CRUD_PG_DSN` | `internal/driver/standard_crud_pg_roundtrip_test.go` |
| 汎用保存機構（親子を一取引で保存） | `TEI_SAVEUNIT_PG_DSN` | `internal/saveunit/postgres_pg_test.go` |
| 宣言効果の実PostgreSQL適用（Command経路・CLI入口） | `TEI_COMMAND_STORE_PG_DSN` | `internal/command/postgres_store_pg_test.go`・`internal/command/postgres_store_version_pg_test.go`・`cmd/tei/cli_postgres_store_pg_test.go` |
| 期待状態の更新 | `TEI_EXPECTED_STATE_PG_DSN` | `tools/reference-expected-state-update` |
| Webのスコープ | `TEI_WEB_SCOPED_PG_DSN` | `reference/web-api-contract` |
| 組織軸の as-of | `TEI_ORG_AXIS_PG_DSN` | `internal/operations/org_axis_*` |
| 番号ストア | `TEI_TEST_POSTGRES_DSN` | `internal/numberingpostgres`（`TEI_TEST_POSTGRES_CONFIRM_ISOLATED=tei_fixture` が必須） |
| 到達点のCLI・Operator | `TEI_VIEW_PG_DSN` | `cmd/tei/*_pg_test.go`・`*_real_db_test.go` |
| 規程ガバナンスの実DB受入 | `TEI_VIEW_PG_DSN`（DB名を `tei_regulation_governance_e2e` に切り替える） | `cmd/tei/regulation_governance_pg_test.go` |
| 運用手順書の期待と実DB挙動の照合 | `TEI_VIEW_PG_DSN`（DB名を `tei_manual_expectation_e2e` に切り替える。**不一致はSKIPでなくFatal**） | `cmd/tei/operations_manual_real_db_test.go` |
| Web Read | `TEI_WEB_READ_PG_DSN` | `tools/reference-first-web-target/read_scenario_*` |

番号ストアは試験用の表を毎回空にします。使い捨ての `tei_fixture` を URI のパスか `dbname=tei_fixture` で明示してください。`PGDATABASE` などの既定値には頼れません。同名のDBが別のサーバーにもある場合に備え、実際の接続先ホストも確認してください。

この手順では共通の `TEI_TEST_POSTGRES_DSN` を使います。番号ストアだけを単独で実行する場合は旧 `TEI_NUMBERING_POSTGRES_DSN` も使えますが、同じ確認が必要です。両方の接続文字列が異なるときは接続しません。

## 4. 試験を実行する

### 4.1 DSNが空なら止める

DSNが空の試験はSKIPで、SKIPは終了コード0で成功と同じです。**実行前に全変数が設定されていることを確かめてください。**

```bash
for key in \
  TEI_COMMAND_PG_DSN TEI_STANDARD_CRUD_PG_DSN TEI_EXPECTED_STATE_PG_DSN \
  TEI_WEB_SCOPED_PG_DSN TEI_ORG_AXIS_PG_DSN TEI_VIEW_PG_DSN \
  TEI_WEB_READ_PG_DSN TEI_TEST_POSTGRES_DSN
do
  test -n "${!key:-}" || { echo "$key is empty; the suites would skip" >&2; exit 1; }
done
if test -n "${TEI_NUMBERING_POSTGRES_DSN:-}" && test "$TEI_NUMBERING_POSTGRES_DSN" != "$TEI_TEST_POSTGRES_DSN"; then
  echo "conflicting numbering DSN; check the intended host and unset the unused DSN" >&2; exit 1
fi
test "${TEI_TEST_POSTGRES_CONFIRM_ISOLATED:-}" = tei_fixture || {
  echo "confirm the disposable tei_fixture before running the numbering suite" >&2; exit 1;
}
```

### 4.2 基本スイート

workflow の「実PostgreSQLの試験を実行」ステップと同じコマンドです。

```bash
go test -count=1 -v -timeout 25m \
  -run 'TestStorePersistsStagesAcrossReconnect|TestRowLockBlocksASecondWriter|TestTwoProcessesCannotBothDispatch|TestTwoProcessesCannotBothTakeOver' \
  ./internal/command/lifecyclepg

go test -count=1 -v -timeout 10m \
  -run 'TestStandardCRUDUpdateAgainstIsolatedPostgres' ./internal/driver

go test -count=1 -v -timeout 10m -run '^TestPG' \
  ./tools/reference-expected-state-update

go test -count=1 -v -timeout 10m -run 'TestScopedPostgres|TestScopedTenantPostgres' \
  ./reference/web-api-contract

go test -count=1 -v -timeout 10m \
  -run '^(TestOrgAxisAsOf(ActualPostgres|RevisionKeyCandidate|BitemporalRectangleCandidate|ExclusionConstraintCandidate|TwoWriterExclusionCandidate)OptIn|TestOrgC1AbstractUnitReadPathUsesStableSemanticIDs)$' \
  ./internal/operations

go test -count=1 -v -timeout 10m -run '^TestPostgres' ./internal/numberingpostgres
```

### 4.3 到達点のCLI・Operator

`cmd/tei` の試験名は増えているため、**workflow の `到達点「受注の一変更」の実PostgreSQLから製品CLIまでを検証` ステップにある `go test -run` が正本**です。手元では、その `-run` 式をコピーして実行してください。個別の試験だけを回す場合は、たとえば:

```bash
go test -count=1 -v -timeout 10m \
  -run '^TestACrossSourceAssignmentIsReadByTheEvaluator$' ./cmd/tei
```

**試験名を省略して `go test ./cmd/tei` を実行しないでください。** DSN未設定の別の試験がSKIPし、SKIPが成功と同じ終了コードになるため、「何も実行していないのに緑」になることがあります。

### 4.4 Web画面（Chromeが必要）

workflow は `TEI_VIEW_BROWSER_BINARY`でChromeを指定し、`playwright-core@1.56.1` を一時ディレクトリへインストールします。**Node は18以上が要ります**（`playwright-core` の `engines` が `>=18` で、Adapter 自身も `??` 演算子を使うため、より古い Node では構文エラーになる）。手元でも:

```bash
export TEI_VIEW_BROWSER_BINARY=google-chrome   # または Chrome / Edge の実行ファイル
"$TEI_VIEW_BROWSER_BINARY" --version
node --version   # 18以上であること
node --check tools/reference-first-web-target/guide_shipped_form_chrome.mjs

npm install --prefix /tmp/tei-guide-playwright \
  --no-audit --no-fund --ignore-scripts --no-save --no-package-lock \
  playwright-core@1.56.1
export TEI_GUIDE_PLAYWRIGHT_ROOT=/tmp/tei-guide-playwright
```

その上で、workflow の `tools/reference-first-web-target` に対する `go test -run` を実行してください。

### 4.3.1 二回目の変更（既存規則の書換え）を手元で通す

[Linux／WSLでの再実行手順](postgres-local-second-change.md)では使い捨ての `tei_destination_order_e2e` を用意し、初回の規則追加後と書換え後にアプリを生成する。親試験に加え、実Chromeで検査した `generated-before` と `generated-after` の合格を確認する。Windows版のGoでは手順全体がスキップされる。

### 4.5 生成した within を行Readerの結果で照合する（オプトイン）

### 4.6 規程ガバナンスを実DBの行から読む（オプトイン）

空の使い捨てDB `tei_regulation_governance_e2e` を作り、`TEI_VIEW_PG_DSN` と
`TEI_VIEW_PG_CONFIRM_ISOLATED` をこのDBへ切り替えます。DDLは Workspace の
`tei desired-schema` から生成し、Seedは `testdata/regulation-governance/seed.sql`
を使います。

```bash
createdb tei_regulation_governance_e2e
export TEI_VIEW_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_regulation_governance_e2e?sslmode=disable"
export TEI_VIEW_PG_CONFIRM_ISOLATED=tei_regulation_governance_e2e
go test -count=1 -v -run '^TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI$' ./cmd/tei
```

この試験は、header-detail の Contract Query のSQLが導いた6つの真偽値を用いて、
行別規則と `governance.regulation_applies`・`governance.exception_coverage` の
行・答えを独立Expectedと照合します。CIは
`tei-regulation-governance-postgres-ci.yml` が同じDB名で実行し、SKIPを拒否します。

同じDBで、例外の付与・失効を製品の `command.Invoker` と effect-commit 境界で
実行する受入（fixtureスキーマを使う）も実行できます。

```bash
go test -count=1 -v -run '^TestRegulationGovernanceEffectAgainstRealPostgres$' ./tools/reference-regulation-governance
```

この試験は、認可拒否・業務拒否（期限の順序・職務分掌・範囲不一致・失効済み）・
付与の成功（例外1行と承認1行）・同じOperationIDの再送・失効の連動・失効後の
再付与を独立Expectedと照合します。CIは同じworkflowがSKIPを拒否して実行します。

同じDBで、after-effectの監査・通知（`internal/concern`、PR #8001）を既存command境界の
外側に適用する受入も実行できます。

```bash
go test -count=1 -v -run '^TestRegulationGovernanceConcernAuditAfterEffect$' ./tools/reference-regulation-governance
```

監査recordは操作の同一性と件数だけを持ち、例外recordの値を持ちません。通知は
outboxの意図（`not-attempted`）までで、業務拒否ではobserverが`not-reached`・通知0件です。



別途、空の使い捨てDB `tei_validation_read_e2e` を用意します。この試験は読取り専用トランザクションで、実際のContract Queryから得た値・SQL NULL・未取得とRead Attemptを、独立した生成Goの実行ファイルへ渡します。

```bash
createdb tei_validation_read_e2e
export TEI_VALIDATION_READ_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_validation_read_e2e?sslmode=disable"
export TEI_VALIDATION_READ_PG_CONFIRM_ISOLATED=tei_validation_read_e2e
go test -count=1 -v -run '^TestWithinCodegenMatchesAuthoredExpectations$/^generated_executable$/^PostgreSQL_contract_query_reader$' ./internal/semantic/validationgen
```

上限列を返す `full` と、省く `narrow` の両方が `PASS` になったことを確認します。検収後、この試験用に作成したDBを `dropdb tei_validation_read_e2e` で削除できます。

### 4.7 運用手順書の期待を実DBの行と照合する（オプトイン）

空の使い捨てDB `tei_manual_expectation_e2e` を作り、`TEI_VIEW_PG_DSN` と
`TEI_VIEW_PG_CONFIRM_ISOLATED` を**このDBへ切り替えます**。§2 の基本スイートの値
（`tei_destination_order_e2e`）のままでは実行できません。

```bash
createdb tei_manual_expectation_e2e
export TEI_VIEW_PG_DSN="postgres://${PGUSER}:${PGPASSWORD}@localhost:5432/tei_manual_expectation_e2e?sslmode=disable"
export TEI_VIEW_PG_CONFIRM_ISOLATED=tei_manual_expectation_e2e
go test -count=1 -v -run '^TestManualExpectationsOnRealPostgresRowsRecordWhatWasObserved$' ./cmd/tei
```

**この試験は DB名が一致しないとき SKIP ではなく `t.Fatal` で止まります**
（`refusing to modify a database without explicit disposable database confirmation`）。
§2 の変数を設定しただけで `go test ./cmd/tei` を広く走らせると、この試験が失敗として出ます。
DB名を切り替えるか、`-run` で対象を絞ってください。CIは
`tei-operations-manual-postgres-ci.yml` が同じDB名を作り、SKIPを拒否します。

この試験は一覧（browse）の読取り経路だけを実DBで観測し、**観測できなかった step を
`not observed in this read-only browse path` と `this is not a pass` で記録します**。
実測（2026-12-14、PostgreSQL 17.12）では、`list-orders`・`browse-orders`・`check-quantity` が
実DBの行で観測され、`receive`・`cancel`・`submit-order`・`print-slip` など7 step が未観測として
記録されました。`read-order` は明細3行が `complete` でも親レコードの項目を観測していないため、
`complete line coverage is not complete observation of the manual step` と差を残します。
**合格は手順書全体の業務期待が成立したことを意味しません。**

## 5. SKIPとFAILを確認する

`go test -v` の出力を保存し、DSNを設定したのにSKIPしていないか、FAILしていないかを確認します。workflow は「SKIPとFAILの検証」ステップで同じ検査をしています。

```bash
log="$(mktemp)"
# 各 go test の出力を `tee -a "$log"` で保存する

if grep -Eq -- '^[[:space:]]*--- SKIP: .*(PostgreSQL|PG_DSN|tenant PostgreSQL)' "$log"; then
  echo "DSNを設定したのにSKIPした試験があります" >&2
  grep -E -- '^[[:space:]]*--- SKIP:' "$log" >&2
  exit 1
fi
if grep -Eq -- '^[[:space:]]*--- FAIL:' "$log"; then
  echo "FAILがあります" >&2
  grep -E -- '^[[:space:]]*--- FAIL:' "$log" >&2
  exit 1
fi
```

**SKIPは証拠ではありません。** 特に `cmd/tei` はDSNを使わない試験も多く含むため、`-run` で対象を絞り、SKIPの理由を読んでください。

## 6. 片付ける

試験が終わったら、作った7つのDBを削除します。**削除対象は `tei_*_e2e` と `tei_fixture` だけに限定してください。**

```bash
for name in \
  tei_command_e2e tei_standard_crud_e2e tei_expected_state_e2e \
  tei_web_scoped_e2e tei_org_axis_e2e tei_regulation_governance_e2e tei_destination_order_e2e tei_fixture
do
  dropdb "$name"
done
unset TEI_COMMAND_PG_DSN TEI_STANDARD_CRUD_PG_DSN TEI_STANDARD_CRUD_PG_CONFIRM_ISOLATED \
  TEI_EXPECTED_STATE_PG_DSN TEI_EXPECTED_STATE_PG_CONFIRM_ISOLATED \
  TEI_WEB_SCOPED_PG_DSN TEI_WEB_SCOPED_PG_CONFIRM_ISOLATED \
  TEI_ORG_AXIS_PG_DSN TEI_ORG_AXIS_PG_CONFIRM_ISOLATED \
  TEI_VIEW_PG_DSN TEI_VIEW_PG_CONFIRM_ISOLATED \
  TEI_WEB_READ_PG_DSN TEI_WEB_READ_PG_CONFIRM_ISOLATED TEI_TEST_POSTGRES_DSN \
  TEI_TEST_POSTGRES_CONFIRM_ISOLATED TEI_NUMBERING_POSTGRES_DSN
```

## 未確認

- **WindowsのWSL（Ubuntu 22.04）で全節を試した（2026-12-01）。** 使ったPostgreSQLはCIと同じ **16.14**（ローカルの `postgres:16-alpine` コンテナ）で、7つのデータベース名は本文のとおりに作成した。実行した範囲と結果: 「コマンドのライフサイクル」ok（2.9秒）、「標準CRUD」`TestStandardCRUDUpdateAgainstIsolatedPostgres` PASS、「番号ストア」6件 PASS、「期待状態の更新」`TestPG*` PASS、「Webのスコープ」`TestScopedPostgres*` PASS、「組織軸の as-of」`TestOrgAxisAsOf*` 5件 PASS、「到達点」`TestACrossSourceAssignmentIsReadByTheEvaluator` PASS（11.8秒）・`TestADayRuleDecidesRealPostgresRows` PASS（4.3秒）。**SKIPは0件**。**Chromeを使う節（4.4）は、WSLから Windows の Chrome を `/mnt/c` 経由で試した（2026-12-01）。** `TestShippedWebPageShowsRealPostgresRowAnswers` は **PASS**（Chrome DOM の subtest も PASS。この試験は node を使わない）。`TestFirstChangeGuideRunsEndToEnd` は **FAIL** した: Adapter は PATH の `node` を使い、WSL の node は 12 で `playwright-core` の要件（18以上）を満たさない。Windows の node 24 を interop で差しても、Windows 側が `TEI_GUIDE_PLAYWRIGHT_ROOT` を Windows のパスとして解決する一方 Adapter には `/mnt/c` のパスを渡すため import に失敗した。**WSL では node 18以上を用意する必要がある**。
- Chromeの実行ファイル名は環境によって異なります（`google-chrome`／`chromium`／Edge）。`TEI_VIEW_BROWSER_BINARY` で指定してください。
- ここに書いた試験名はworkflowの内容を参照していますが、**試験の追加・改名時はworkflow側も更新してください**。正本はあくまでCIのworkflowです。

## 空のDBで受注の初版を確かめる

`TestTheMigrationRoleFromObservationToAppliedDeclaration` は、接続先に一時的な空のDBを別途作り、終了時に削除します。接続ユーザーにはDBの作成権限が必要です。参照ワークスペースは一時ディレクトリにコピーし、開発環境の接続変数を試験用に分けます。

1. `db-introspect -snapshot-out` の観測結果を、そのまま `plan-migration -actual` に渡します。
2. `-write-version` で作った版を `-plan-source` の出力と照合します。同じ版を再度書く場合は、既存の宣言が別名のディレクトリにあっても拒否します。
3. `migration-apply -instance sales_core.dev -version 20261208_001 -apply` でその版だけを適用します。履歴に成功が1件あり、版の指紋が一致することを確認します。
4. [受注と明細の試験データ](../testdata/destination-order-change/README.md)を投入し、受注1001、1002、1003の明細件数が順に3件、2件、0件であることを実DBから読み取ります。

この試験は、既存の `20260826_001` を変更せず、空のDBに選択した版を適用できることを確認します。全版を順に適用する配布方式や、既存DBから新しい初版への切り替えは検証していません。
