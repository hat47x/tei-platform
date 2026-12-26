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
rc="read committed"
q -c "drop table if exists member"
joined="select 1 from allowed a join member m on m.who=a.who where a.who='u' and m.active for update"
nested="select 1 from allowed a where a.who='u' and exists (select 1 from member m where m.who=a.who and m.active) for update"
m() { q -c "drop table if exists member; create table member(who text, active bool); insert into member values('u', true)"; }
# The membership is revoked after the check and before the save commits: a lock makes it wait.
for kind in joined nested; do reset; m; save "$rc" "${!kind}" 3 > s.txt & s=$!; sleep 1.5; t0=$(date +%s)
  q -c "update member set active=false"; t1=$(date +%s); wait $s
  echo "RESULT membership read by $kind -> $(cat s.txt); revocation waited $((t1-t0))s"; done
# Replaced by delete and insert, and the right is kept.
m; case_ "delete and insert again, still allowed" "$rc" "select 1 from allowed where who='u' and enabled for update" "delete from allowed where who='u'; insert into allowed values('u', true, now() + interval '1 hour')"
# Expires while the check waits for another save that does not change the row.
for clock in "now()" "clock_timestamp()"; do reset; q -c "update allowed set until = clock_timestamp() + interval '3 seconds'"
  (printf "begin;\nselect 1 from allowed for update;\nselect pg_sleep(5);\ncommit;\n" | q >/dev/null) & r=$!; sleep 1
  echo "RESULT expires while waiting, compared with $clock in the locking query -> $(save "$rc" "select 1 from allowed where who='u' and until > $clock for update" 0); item=$(q -c 'select v from item')"; wait $r; done
reset; q -c "update allowed set until = clock_timestamp() + interval '3 seconds'"
(printf "begin;\nselect 1 from allowed for update;\nselect pg_sleep(5);\ncommit;\n" | q >/dev/null) & r=$!; sleep 1
echo "RESULT expires while waiting, compared in a second query -> $(save "$rc" "select 1 from allowed where who='u' for update; select 1 from allowed where who='u' and until > clock_timestamp()" 0); item=$(q -c 'select v from item')"; wait $r
