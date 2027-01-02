#!/usr/bin/env bash
# Counterexample probe for #9415. Loads the candidate's own SQL files unchanged
# (3f6f8e5611). Synthetic tables stand in for the Keycloak columns the triggers
# read. One witness link each, so every result is a lower bound for the chain.
set -uo pipefail
q(){ psql -XAtq -v ON_ERROR_STOP=1 -U postgres -h 127.0.0.1 -d "$1" -c "$2" 2>&1; }
load(){ psql -Xq -v ON_ERROR_STOP=1 -U postgres -h 127.0.0.1 -d "$1" -f "$2"; }
setup(){
 for d in identity outside cut; do q postgres "drop database if exists $d with (force)" >/dev/null; q postgres "create database $d" >/dev/null; done
 for d in outside cut; do load $d writer-checkpoint.sql; done
 q identity "create table user_entity(id text primary key, enabled boolean not null);
  create table offline_user_session(user_session_id text, offline_flag text);
  create table writer_seal(issuer text, subject text, generation bigint, seal bytea not null, primary key(issuer,subject,generation));
  insert into user_entity values ('a',true),('b',true),('c',true);
  insert into offline_user_session values ('s1','0');
  create extension postgres_fdw;
  create server outside_server foreign data wrapper postgres_fdw options(host '127.0.0.1',port '5432',dbname 'outside',connect_timeout '3');
  create server checkpoint_server foreign data wrapper postgres_fdw options(host '127.0.0.1',port '5432',dbname 'cut',connect_timeout '3');
  create user mapping for current_user server outside_server options(user 'cut_append',password 'x');
  create user mapping for current_user server checkpoint_server options(user 'cut_append',password 'x')"
 load identity writer-incarnation.sql; load identity writer-publish.sql
 q identity "insert into writer_seal values ('i','',1,'\x01')"
}
state(){ echo "    identity(row,sequence)=$(q identity "select a.cut_number||','||n.last_value from writer_incarnation a, writer_cut_number n") outside=$(q outside 'select cut_number from writer_checkpoint') cut=$(q cut 'select cut_number from writer_checkpoint') enabled=$(q identity "select string_agg(id||':'||enabled::text,' ' order by id) from user_entity") gate-sequence-condition=$(q identity "select a.cut_number=n.last_value from writer_incarnation a, writer_cut_number n")"; }
off(){ echo "  disable $1 -> $(q identity "update user_entity set enabled=false where id='$1'" | head -1 | sed 's/^$/committed/')"; }
off_(){ r=$(q identity "update user_entity set enabled=false where id='$1'" | head -1); echo "  disable $1 -> ${r:-committed}"; }

q postgres "create role writer_reader login password 'x'; create role cut_append login password 'x'"
echo "server $(q postgres 'show server_version')"

echo "CASE 0 control: every store reachable"; setup; off_ a; off_ b; state
echo "CASE 1 one witness unreachable for one revocation"
setup; off_ a
q identity "alter server outside_server options(set port '1')"; off_ b; state
echo " witness reachable again, nothing else changed"
q identity "alter server outside_server options(set port '5432')"; off_ b; off_ c
r=$(q identity "delete from offline_user_session where user_session_id='s1'" | head -1); echo "  end session s1 -> ${r:-committed}"
r=$(q identity "insert into writer_seal values ('i','',2,'\x02')" | head -1); echo "  next directory clock -> ${r:-committed}"
state
echo " operator resets only the sequence"
q identity "select setval('writer_cut_number',(select cut_number from writer_incarnation))" >/dev/null; state; off_ b; state

for broken in cut outside; do
 echo "CASE 2 $broken refuses at COMMIT (fault injected by a deferred constraint trigger)"
 setup; off_ a
 q $broken "create function boom() returns trigger language plpgsql as 'begin raise exception ''injected commit failure''; end';
  create constraint trigger boom after update on writer_checkpoint deferrable initially deferred for each row execute function boom()"
 off_ b; state
 q $broken "drop trigger boom on writer_checkpoint"
 q identity "select setval('writer_cut_number',(select cut_number from writer_incarnation))" >/dev/null
 echo " fault removed and the sequence reset"; off_ b; off_ c; state
done

echo "CASE 3 control: the same tables without the publishing trigger, witness unreachable"
setup; q identity "alter server outside_server options(set port '1'); drop trigger publish_cut on writer_incarnation"; off_ b; state
