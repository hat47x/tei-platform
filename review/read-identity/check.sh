#!/usr/bin/env bash
# Checks the PostgreSQL facts that §3.1 of WEB_READ_WRITE_API_ADAPTER_DESIGN.md relies on.
# Synthetic data and throwaway containers only.
set -uo pipefail
IMG=postgres:16
fails=0
ok()  { if [ "$2" = "$3" ]; then echo "PASS $1: $2"; else echo "FAIL $1: got [$2] want [$3]"; fails=$((fails+1)); fi; }
q()   { docker exec -i -u postgres "$1" psql -X -qAt -v ON_ERROR_STOP=0 -U "$2" -d "$3" 2>&1; }
ready() { for _ in $(seq 60); do docker exec -u postgres "$1" psql -X -qAt -h 127.0.0.1 -U postgres -c 'select 1' >/dev/null 2>&1 && return 0; sleep 1; done; echo "FAIL $1 did not start"; docker logs "$1" | tail -20; exit 1; }
ID="select system_identifier::text from pg_catalog.pg_control_system()"
DG="select encode(sha256(convert_to((select system_identifier::text from pg_catalog.pg_control_system()) || chr(10) || current_database(), 'UTF8')), 'hex')"

docker network create rw >/dev/null
for n in pga pgb; do docker run -d --name $n --network rw -e POSTGRES_HOST_AUTH_METHOD=trust $IMG >/dev/null; done
ready pga; ready pgb
for n in pga pgb; do
  q $n postgres postgres <<<"create database orders; create database other;" 
  q $n postgres orders <<<"create role reader login; create table t(id text primary key, v text, ver int); insert into t values ('1','x',1); grant select on t to reader;"
done

echo "== D2/D3: what the identity separates"
a=$(q pga reader orders <<<"$ID"); b=$(q pgb reader orders <<<"$ID"); o=$(q pga postgres other <<<"$ID")
[[ "$a" =~ ^[0-9]+$ ]]; ok "an ordinary login role can read the identifier" "$?" 0
[ "$a" != "$b" ]; ok "two servers with the same database name differ" "$?" 0
ok "another database of the same server has the same identifier" "$o" "$a"
da=$(q pga reader orders <<<"$DG"); db=$(q pgb reader orders <<<"$DG"); do_=$(q pga postgres other <<<"$DG")
ok "digest equals one computed outside the database" "$da" "$(printf '%s\n%s' "$a" orders | sha256sum | cut -d' ' -f1)"
[ "$da" != "$db" ] && [ "$da" != "$do_" ]; ok "digest separates server and database name" "$?" 0

echo "== D5: no permission, inside the reader's transaction"
q pga postgres orders <<<"revoke execute on function pg_catalog.pg_control_system() from public;"
B="begin isolation level repeatable read read only; select v from t;"
r=$(q pga reader orders <<<"$B $ID; select 'after:'||v from t; commit;")
echo "$r"; ok "without a savepoint the later read is refused" "$(grep -c '^after:x' <<<"$r")" 0
r=$(q pga reader orders <<<"$B savepoint s; $ID; rollback to savepoint s; select 'after:'||v from t; commit;")
echo "$r"; ok "the read itself is refused" "$(grep -c 'permission denied for function pg_control_system' <<<"$r")" 1
ok "with a savepoint the later read works" "$(grep -c '^after:x' <<<"$r")" 1
r=$(q pga reader orders <<<"$B select case when has_function_privilege('pg_catalog.pg_control_system()','execute') then (select system_identifier::text from pg_catalog.pg_control_system()) else 'none' end; commit;")
echo "INFO asking for the privilege first, in one statement: $r"
q pga postgres orders <<<"grant execute on function pg_catalog.pg_control_system() to public;"
r=$(q pga reader orders <<<"$B savepoint s; $ID; release savepoint s; select 'after:'||v from t; commit;")
ok "the permitted read works in the same read-only transaction" "$(tr '\n' ' ' <<<"$r")" "x $a after:x "

echo "== D4: a standby, and the documented limit of a promoted copy"
q pga postgres postgres <<<"alter system set wal_level=replica;" 
docker exec -u postgres pga bash -c 'echo "host replication all all trust" >> "$PGDATA/pg_hba.conf"'
q pga postgres postgres <<<"select pg_reload_conf();" >/dev/null
docker run -d --name pgs --network rw --user postgres --entrypoint bash $IMG -c \
  'pg_basebackup -h pga -U postgres -D /tmp/d -R -X stream -c fast && chmod 700 /tmp/d && exec postgres -D /tmp/d' >/dev/null
ready pgs
ok "a standby has the same identifier" "$(q pgs reader orders <<<"$ID")" "$a"
ok "a standby says it is in recovery" "$(q pgs reader orders <<<'select pg_is_in_recovery()')" t
q pgs postgres postgres <<<"select pg_promote(true, 30);" >/dev/null
ok "a promoted copy is no longer in recovery" "$(q pgs reader orders <<<'select pg_is_in_recovery()')" f
ok "a promoted copy cannot be told apart (documented limit)" "$(q pgs reader orders <<<"$DG")" "$da"

echo "failures: $fails"; [ $fails = 0 ]
