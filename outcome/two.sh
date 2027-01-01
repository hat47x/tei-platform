set -u
W=/tmp/two; cp -r reference/workspace $W
sed -i 's/external-observed/managed-here/' $W/databases/master-data/database.tei
sed -i 's/provider oracle/provider postgres/' $W/environments/development/environment.tei
for pair in sales-core:sales_core master-data:master_data; do
  d=$W/databases/${pair%:*}/migrations/20250101_001; mkdir -p $d
  printf 'migration 20250101_001 {\n    database %s\n    recovery forward-fix\n\n    schema sql postgres {\n        CREATE TABLE public.%s_probe (id text NOT NULL);\n    }\n\n    verify sql postgres expect 0 {\n        SELECT COUNT(*) FROM public.%s_probe;\n    }\n}\n' ${pair#*:} ${pair#*:} ${pair#*:} > $d/migration.tei
done
M=/tmp/two-master; cp -r $W $M
sed -i 's/development.sales_core.migration_credential/development.master_data.migration_credential/' $M/environments/development/environment.tei
export PGPASSWORD=tei_integration_only
q() { psql -h localhost -U tei -d $1 -Atc "$2"; }
q tei_fixture 'create database db_sales'; q tei_fixture 'create database db_master'
dsn() { echo "postgres://tei:tei_integration_only@localhost:5432/$1?sslmode=disable"; }
apply() { n=$1; v=$2; i=$3; db=$4; ws=$W; case $i in master_data.*) ws=$M;; esac; TEI_DATABASE_CREDENTIAL="$(dsn $db)" /tmp/tei migration-apply -workspace $ws -version $v -instance $i -apply >/tmp/o 2>&1; e=$?; echo "count two $n exit=$e $(jq -c '{applied:.result.applied, planned:.result.planned.database, code:.error.code, msg:((.error.message//"")[0:200])}' /tmp/o 2>/dev/null || head -c 200 /tmp/o | tr '\n' ' ')"; }
state() { for db in db_sales db_master; do t=$(q $db "select string_agg(table_name, ',' order by table_name) from information_schema.tables where table_schema='public'"); echo "count two $1 $db tables=$t"; q $db "select row_to_json(h) from public.tei_migration_history h" 2>/dev/null | cut -c1-260 | sed "s/^/count two $1 $db history /"; done; }
apply bare 20250101_001 sales_core.dev db_sales
state after-bare
apply sales sales_core/20250101_001 sales_core.dev db_sales
apply master master_data/20250101_001 master_data.dev db_master
state after-apply
apply sales-again sales_core/20250101_001 sales_core.dev db_sales
apply wrong-instance sales_core/20250101_001 master_data.dev db_master
state after-repeat
