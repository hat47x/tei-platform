set -u
W=/tmp/two; cp -r reference/workspace $W
python3 - <<'P'
import re
W='/tmp/two'
def sub(p, f):
    s=open(p).read(); n=f(s); assert n!=s, p; open(p,'w').write(n)
sub(W+'/databases/master-data/database.tei', lambda s: s.replace('external-observed','managed-here'))
def env(s):
    s=s.replace('provider oracle','provider postgres')
    s=re.sub(r'(\n(\s*)definition master_data\n)', r'\1\2migration-credential master-migration\n', s)
    line=re.search(r'\n(\s*)resource secret database-credential -> development\.sales_core\.migration_credential[^\n]*', s)
    return s[:line.end()]+'\n'+line.group(1)+'resource secret master-migration -> development.master_data.migration_credential inject environment "TEI_MASTER_MIGRATION" refresh live'+s[line.end():]
sub(W+'/environments/development/environment.tei', env)
P
for pair in sales-core:sales_core:001 master-data:master_data:002; do
  IFS=: read dir db n <<< "$pair"; d=$W/databases/$dir/migrations/20250101_$n; mkdir -p $d
  printf 'migration 20250101_%s {\n    database %s\n    recovery forward-fix\n\n    schema sql postgres {\n        CREATE TABLE public.%s_probe (id text NOT NULL);\n    }\n\n    verify sql postgres expect 0 {\n        SELECT COUNT(*) FROM public.%s_probe;\n    }\n}\n' $n $db $db $db > $d/migration.tei
done
export PGPASSWORD=tei_integration_only
q() { psql -h localhost -U tei -d $1 -Atc "$2"; }
q tei_fixture 'create database db_sales'; q tei_fixture 'create database db_master'
export TEI_DATABASE_CREDENTIAL="postgres://tei:tei_integration_only@localhost:5432/db_sales?sslmode=disable"
export TEI_MASTER_MIGRATION="postgres://tei:tei_integration_only@localhost:5432/db_master?sslmode=disable"
unset PGPASSWORD
apply() { n=$1; v=$2; i=$3; /tmp/tei migration-apply -workspace $W -version $v -instance $i -apply >/tmp/o 2>&1; e=$?; echo "count two $n exit=$e $(jq -c '{applied:.result.applied, code:.error.code, msg:((.error.message//"")[0:200])}' /tmp/o 2>/dev/null || head -c 300 /tmp/o | tr '\n' ' ')"; }
apply sales 20250101_001 sales_core.dev
apply master 20250101_002 master_data.dev
export PGPASSWORD=tei_integration_only
for db in db_sales db_master; do echo "count two $db tables=$(q $db "select string_agg(table_name, ',' order by table_name) from information_schema.tables where table_schema='public'")"; q $db "select database_id||' '||migration_id||' '||status from public.tei_migration_history" 2>&1 | sed "s/^/count two $db history /"; done
