#!/usr/bin/env bash
# Which ways of revoking a permission does a row lock inside the saving transaction stop?
set -euo pipefail
export PGHOST=localhost PGUSER=postgres PGPASSWORD=postgres PGDATABASE=postgres
q() { psql -XAtq -v ON_ERROR_STOP=1 "$@"; }
reset() { q -c "drop table if exists allowed, denied, item;
  create table allowed(who text primary key, enabled bool, until timestamptz, touched int default 0);
  create table denied(who text primary key); create table item(id int primary key, v int);
  insert into allowed values('u', true, now() + interval '1 hour'); insert into item values(1, 0);"; }
one="select 1 from allowed a where who='u' and enabled and until > clock_timestamp() and not exists (select 1 from denied d where d.who=a.who) for update of a"
two="select 1 from allowed where who='u' and enabled for update; select 1 where not exists (select 1 from denied where who='u')"
# save NAME ISOLATION CHECK: writes only if the last answer of CHECK is 1, then waits before COMMIT.
save() { python3 - "$@" <<'P'
import subprocess, sys
iso, check, hold = sys.argv[1:4]
sql = f"begin isolation level {iso};\n\\set ok 0\n"
for s in check.split(';'):
    sql += "\\set ok 0\n" + s.strip().replace("select 1", "select 1 as ok", 1) + " \\gset\n"
sql += f"\\if :ok\nupdate item set v=v+1 where id=1;\nselect pg_sleep({hold});\ncommit;\n\\echo saved\n\\else\nrollback;\n\\echo refused\n\\endif\n"
p = subprocess.run(["psql","-XAtq","-v","ON_ERROR_STOP=1"], input=sql, text=True, capture_output=True)
print((p.stdout.strip().split("\n")[-1] if p.returncode == 0 else "error: " + p.stderr.strip().split("\n")[0]))
P
}
# The revocation is open (uncommitted) when the save starts, and commits while the save waits or runs.
case_() { name=$1; iso=$2; check=$3; revoke=$4; reset
  (printf 'begin;\n%s;\nselect pg_sleep(3);\ncommit;\n' "$revoke" | q >/dev/null) & r=$!
  sleep 1; out=$(save "$iso" "$check" 4); wait $r
  echo "RESULT $name [$iso] -> $out; item=$(q -c 'select v from item')"; }
rc="read committed"; rr="repeatable read"
case_ "update the row that decides" "$rc" "$one" "update allowed set enabled=false where who='u'"
case_ "delete the row that decides" "$rc" "$one" "delete from allowed where who='u'"
case_ "add a denied row only" "$rc" "$one" "insert into denied values('u')"
case_ "add a denied row and touch the locked row, one query" "$rc" "$one" "insert into denied values('u'); update allowed set touched=touched+1 where who='u'"
case_ "add a denied row and touch the locked row, lock then a second query" "$rc" "$two" "insert into denied values('u'); update allowed set touched=touched+1 where who='u'"
case_ "update the row that decides" "$rr" "$one" "update allowed set enabled=false where who='u'"
reset; q -c "update allowed set until = clock_timestamp() + interval '2 seconds'"
echo "RESULT expires after the check, before COMMIT [$rc] -> $(save "$rc" "$one" 4); item=$(q -c 'select v from item'); expired at commit=$(q -c 'select until < clock_timestamp() from allowed')"
# The save is first: the revocation must wait for it.
reset; save "$rc" "$one" 3 > first.txt & s=$!; sleep 1; t0=$(date +%s)
q -c "update allowed set enabled=false where who='u'"; t1=$(date +%s); wait $s
echo "RESULT save first [$rc] -> $(cat first.txt); revocation waited $((t1-t0))s"
