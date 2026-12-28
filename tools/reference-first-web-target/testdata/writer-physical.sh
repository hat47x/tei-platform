#!/usr/bin/env bash
# Private to this test. Only touch a newly created physical fixture.
set -euo pipefail
db=${TEI_IDENTITY_FIXTURE:?}
standby=${TEI_STANDBY:?}
[[ $db =~ ^[a-f0-9]{64}$ && $standby =~ ^[a-f0-9]{64}$ ]]
[[ $(docker inspect -f '{{index .Config.Labels "tei.physical"}}' "$db") == isolated ]]
[[ $(docker inspect -f '{{index .Config.Labels "tei.writer-db"}}' "$standby") == identity-peer ]]
case "$1" in
    resume) docker unpause "$standby" >/dev/null; exit ;;
    save|rewind|recover) ;;
    *) exit 2 ;;
esac
node=$(docker exec -u postgres "$db" psql -XAtq -d identity -c 'show cluster_name')
[[ $node =~ ^[a-f0-9]{32}$ ]]
docker exec -u postgres "$db" sh -ec '
    test "$PGDATA" = /var/lib/postgresql/data/live
    test "$(realpath "$PGDATA")" = "$PGDATA"
    test "$(cat "$PGDATA/PG_VERSION")" = 17
    pg_ctl -D "$PGDATA" -m fast -w stop >/dev/null
    test ! -f "$PGDATA/postmaster.pid"
'
if [[ "$1" == rewind ]]; then docker pause "$standby" >/dev/null; fi
docker exec -u postgres "$db" sh -ec '
    cd /var/lib/postgresql/data
    umask 077
    case "$1" in
        save)
            test ! -e before
            cp -R live before
            cmp live/global/pg_control before/global/pg_control
            ;;
        rewind)
            test ! -e latest && test -f before/global/pg_control
            mv live latest
            mv before live
            ;;
        recover)
            test ! -e rewound && test -f latest/global/pg_control
            mv live rewound
            mv latest live
            ;;
    esac
    pg_ctl -D "$PGDATA" -o "-c cluster_name=$2" -l /tmp/fixture-restart.log -w start >/dev/null
' sh "$1" "$node"
if [[ "$1" == recover ]]; then docker unpause "$standby" >/dev/null; fi
