#!/usr/bin/env bash
# Private to this test. Only touch a newly created physical fixture.
set -euo pipefail
archive_image() {
    local archive=${TEI_GUARD_ARCHIVE:?}
    local mode=--watch
    if [[ ${TEI_HISTORY_VM:-} == 1 ]]; then mode=--serve; fi
    [[ $archive =~ ^[a-f0-9]{64}$ && $(docker inspect -f '{{index .Config.Labels "tei.receipt"}}' "$archive") == "$mode" ]] || exit 1
    docker exec -u postgres "$archive" sh -ec '
        # Never move a listening socket across mounts. Check the exact file
        # set and contents in both directions while the database is quiescent.
        if [ "$2" = --serve ]; then
            inode=$(stat -c %i /retention/append.sock)
            case "$1" in
              save) mkdir /tmp/before; cp -a /retention/*-* /tmp/before/; src=/tmp/before ;;
              rewind) src=/tmp/before; dst=/tmp/latest ;;
              recover) src=/tmp/latest; dst=/tmp/old ;;
              *) exit 2 ;;
            esac
            if [ "$1" != save ]; then
                test -d "$src"
                mkdir "$dst"
                mv /retention/*-* "$dst/"
                cp -a "$src"/*-* /retention/
            fi
            for path in /retention/* "$src"/*; do
                if [ "$path" = /retention/append.sock ]; then continue; fi
                name=${path##*/}
                test -f "$src/$name" && test -f "/retention/$name" || exit 1
                cmp "$src/$name" "/retention/$name"
            done
            test -S /retention/append.sock
            test "$(stat -c %i /retention/append.sock)" = "$inode"
            exit 0
        fi
        case "$1" in
          save) test ! -e /tmp/before; cp -a /retention /tmp/before; diff -r /tmp/before /retention; exit ;;
          rewind) src=/tmp/before; dst=/tmp/latest ;;
          recover) src=/tmp/latest; dst=/tmp/old ;;
          *) exit 2 ;;
        esac
        test -d "$src"; test ! -e "$dst"
        mkdir "$dst"
        mv /retention/* "$dst/"
        cp -a "$src/." /retention/
        diff -r "$src" /retention
    ' sh "$1" "$mode"
}

if [[ ${2:-identity} == summit ]]; then
    db=${TEI_SUMMIT_FIXTURE:?}
    label=summit
elif [[ ${2:-identity} == tip ]]; then
    db=${TEI_TIP_FIXTURE:?}
    label=tip
elif [[ ${2:-identity} == watermark ]]; then
    db=${TEI_WATERMARK_FIXTURE:?}
    label=watermark
elif [[ ${2:-identity} == frontier ]]; then
    db=${TEI_FRONTIER_FIXTURE:?}
    label=frontier
elif [[ ${2:-identity} == register ]]; then
    db=${TEI_REGISTER_FIXTURE:?}
    label=register
elif [[ ${2:-identity} == ledger ]]; then
    db=${TEI_LEDGER_FIXTURE:?}
    label=ledger
elif [[ ${2:-identity} == anchor ]]; then
    db=${TEI_ANCHOR_FIXTURE_DB:?}
    label=anchor
elif [[ ${2:-identity} == notary ]]; then
    db=${TEI_NOTARY_FIXTURE:?}
    label=notary
elif [[ ${2:-identity} == guard ]]; then
    db=${TEI_SURVIVOR_FIXTURE:?}
    label=guard
elif [[ ${2:-identity} == fence ]]; then
    db=${TEI_FENCE_FIXTURE:?}
    label=fence
elif [[ ${2:-identity} == proof ]]; then
    db=${TEI_PROOF_FIXTURE:?}
    label=proof
elif [[ ${2:-identity} == witness ]]; then
    db=${TEI_WITNESS_FIXTURE:?}
    label=witness
else
    db=${TEI_IDENTITY_FIXTURE:?}
    label=isolated
fi
standby=${TEI_STANDBY:?}
[[ $db =~ ^[a-f0-9]{64}$ && $standby =~ ^[a-f0-9]{64}$ ]]
[[ $(docker inspect -f '{{index .Config.Labels "tei.physical"}}' "$db") == "$label" ]]
[[ $(docker inspect -f '{{index .Config.Labels "tei.writer-db"}}' "$standby") == identity-peer || ${TEI_OUTSIDE_VM:-} == 1 ]]
case "$1" in
    resume) docker unpause "$standby" >/dev/null; exit ;;
    save|rewind|recover) ;;
    *) exit 2 ;;
esac
if [[ $label != isolated ]]; then
    if [[ "$1" == save ]]; then
        # Keep the boot admitted during the nine logins, including its approval.
        docker exec -u postgres "$db" sh -ec '
            test "$PGDATA" = /var/lib/postgresql/data/live
            cd /var/lib/postgresql/data
            test ! -e before
            pg_basebackup -X stream -c fast -D before
            pg_verifybackup before
            if [ "$1" = proof ] && [ "$2" = 1 ]; then
                cp -a /retention receipts-before
            fi
        ' sh "$label" "${TEI_FENCE_VM:-0}"
        if [[ $label == guard && ${TEI_INDEPENDENT_VM:-} == 1 ]]; then archive_image save; fi
        exit
    fi
    node=$(openssl rand -hex 16)
else
    node=$(docker exec -u postgres "$db" psql -XAtq -d identity -c 'show cluster_name')
fi
[[ $node =~ ^[a-f0-9]{32}$ ]]
# Only after the refusal probes, drain replication on the disposable,
# rewound primary. The restored receiver can otherwise keep a WAL sender
# waiting during fast shutdown. Never modify the saved latest PGDATA.
if [[ $label == isolated && $1 == recover && ${TEI_CUSTODIAN_VM:-} == 1 ]]; then
    [[ $(docker inspect -f '{{index .Config.Labels "tei.writer-db"}}' "$standby") == standby ]]
    docker exec -u postgres "$db" sh -ec '
        test "$PGDATA" = /var/lib/postgresql/data/live
        test "$(realpath "$PGDATA")" = "$PGDATA"
        test -f /var/lib/postgresql/data/latest/global/pg_control
        cd "$PGDATA"
        test "$(psql -XAt -d postgres -c "show hba_file")" = "$PGDATA/pg_hba.conf"
        { echo "host replication all all reject"; cat pg_hba.conf; } >pg_hba.conf.drain
        mv pg_hba.conf.drain pg_hba.conf
        pg_ctl reload >/dev/null
    '
    for _ in {1..30}; do
        docker exec -u postgres "$db" psql -XAtq -v ON_ERROR_STOP=1 -d postgres \
            -c 'select pg_terminate_backend(pid) from pg_stat_replication' >/dev/null
        sleep 1
        remaining=$(docker exec -u postgres "$db" psql -XAtq -v ON_ERROR_STOP=1 -d postgres \
            -c 'select count(*) from pg_stat_replication')
        [[ $remaining == 0 ]] && break
    done
    [[ $remaining == 0 ]]
fi
# Wait for clean shutdown before any PGDATA swap, even under snapshot I/O.
stop_timeout=60
if [[ ${TEI_RECORDER_VM:-} == 1 ]]; then stop_timeout=180; fi
docker exec -u postgres "$db" sh -ec '
    test "$PGDATA" = /var/lib/postgresql/data/live
    test "$(realpath "$PGDATA")" = "$PGDATA"
    test "$(cat "$PGDATA/PG_VERSION")" = 17
    pg_ctl -D "$PGDATA" -m fast -t "$1" -w stop >/dev/null
    test ! -f "$PGDATA/postmaster.pid"
' sh "$stop_timeout"
if [[ $label == guard && ${TEI_INDEPENDENT_VM:-} == 1 ]]; then archive_image "$1"; fi
if [[ $label == proof && ${TEI_FENCE_VM:-} == 1 ]]; then
    # The proof postmaster is stopped. Preserve both complete images.
    docker exec -u postgres "$db" sh -ec '
        cd /var/lib/postgresql/data
        case "$1" in
          rewind) src=receipts-before; dst=receipts-latest ;;
          recover) src=receipts-latest; dst=receipts-old ;;
          *) exit 2 ;;
        esac
        test -d "$src" && test ! -e "$dst"
        mkdir "$dst"
        mv /retention/* "$dst/"
        cp -a "$src/." /retention/
        diff -r "$src" /retention
    ' sh "$1"
fi
if [[ $label == isolated && ${TEI_OUTSIDE_VM:-} == 1 ]]; then
    [[ $(docker inspect -f '{{index .Config.Labels "tei.writer-db"}}' "$standby") == standby ]]
    if [[ "$1" == rewind ]]; then
        python3 testdata/vm-monitor.py "$TEI_STANDBY_DIR" loadvm before
    elif [[ "$1" == recover ]]; then
        python3 testdata/vm-monitor.py "$TEI_STANDBY_DIR" loadvm latest
    fi
elif [[ $label == isolated && ${TEI_TOTAL_VM:-} == 1 ]]; then
    [[ $(docker inspect -f '{{index .Config.Labels "tei.physical"}}' "$standby") == standby ]]
    docker exec -u postgres "$standby" sh -ec '
        test "$PGDATA" = /var/lib/postgresql/data/live
        test "$(realpath "$PGDATA")" = "$PGDATA"
        test -f "$PGDATA/standby.signal"
    '
    if [[ "$1" == save ]]; then
        # Freeze all standby processes during the volume copy. Its current
        # postmaster and original approvals stay live until the real rewind.
        docker pause "$standby" >/dev/null
        trap 'docker unpause "$standby" >/dev/null' EXIT
        docker run --rm --network none --user postgres --volumes-from "$standby" postgres:17.12-alpine sh -ec '
            cd /var/lib/postgresql/data
            test ! -e before
            cp -R live before
            cmp live/global/pg_control before/global/pg_control
            test -f before/standby.signal
            rm -f before/postmaster.pid
        '
        docker unpause "$standby" >/dev/null
        trap - EXIT
    else
        docker exec -u postgres "$standby" pg_ctl -D /var/lib/postgresql/data/live -m fast -w stop >/dev/null
        docker exec -u postgres "$standby" sh -ec '
            cd /var/lib/postgresql/data
            if [ "$1" = rewind ]; then
                test ! -e latest && test -f before/standby.signal
                mv live latest
                mv before live
            else
                test ! -e rewound && test -f latest/standby.signal
                mv live rewound
                mv latest live
            fi
        ' sh "$1"
    fi
elif [[ $label == isolated && "$1" == rewind ]]; then
    if [[ ${TEI_MEMORY_VM:-} == 1 ]]; then
        # Keep the standby readable but detach its WAL receiver from the old image.
        docker exec -u postgres "$standby" sh -ec '
            cd "$PGDATA"
            test ! -e saved.auto
            cp postgresql.auto.conf saved.auto
            printf "primary_conninfo = \047\047\n" >>postgresql.auto.conf
            pg_ctl reload
        '
        for _ in {1..60}; do
            [[ $(docker exec -u postgres "$standby" psql -XAt -d identity -c "select count(*) from pg_stat_wal_receiver") == 0 ]] && break
            sleep 1
        done
        [[ $(docker exec -u postgres "$standby" psql -XAt -d identity -c "select length(current_setting('primary_conninfo'))") == 0 ]]
    else
        docker pause "$standby" >/dev/null
    fi
fi
# Allow for physical recovery after restoring the guest images.
# Never restart twice or proceed without a ready postmaster.
restart_timeout=60
if [[ ${TEI_LEDGER_VM:-} == 1 ]]; then restart_timeout=180; fi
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
    if [ "$4" = 1 ]; then
        # Start exactly once. Probe the local socket and the new boot nonce,
        # without using wall-clock ordering to decide readiness after restore.
        test ! -e "$PGDATA/postmaster.pid"
        pg_ctl -D "$PGDATA" -o "-c cluster_name=$2" -l /tmp/fixture-restart.log -W start >/dev/null
        remaining=$3
        while [ "$remaining" -gt 0 ]; do
            if probe=$(PGCONNECT_TIMEOUT=2 psql -XAtq -v ON_ERROR_STOP=1 -d postgres \
                -c "SHOW cluster_name" -c "SHOW data_directory" -c "SELECT pg_is_in_recovery()" 2>/dev/null); then
                test "$probe" = "$(printf "%s\n%s\nf" "$2" "$PGDATA")"
                exit 0
            fi
            remaining=$((remaining - 1))
            sleep 1
        done
        echo "restored primary did not become ready" >&2
        exit 1
    fi
    pg_ctl -D "$PGDATA" -o "-c cluster_name=$2" -l /tmp/fixture-restart.log -t "$3" -w start >/dev/null
' sh "$1" "$node" "$restart_timeout" "${TEI_FRONTIER_VM:-0}"
if [[ $label == isolated && ${TEI_OUTSIDE_VM:-} == 1 ]]; then
    exit 0
elif [[ $label == isolated && ${TEI_TOTAL_VM:-} == 1 ]]; then
    if [[ "$1" != save ]]; then
        # The old image must not receive WAL from a diverging primary.
        options="-c cluster_name=$(openssl rand -hex 16)"
        if [[ "$1" == rewind ]]; then options+=" -c primary_conninfo="; fi
        docker exec -u postgres "$standby" pg_ctl -D /var/lib/postgresql/data/live -o "$options" -l /tmp/peer.log -w start >/dev/null
    fi
elif [[ $label == isolated && "$1" == recover ]]; then
    if [[ ${TEI_MEMORY_VM:-} == 1 ]]; then
        docker exec -u postgres "$standby" sh -ec 'cd "$PGDATA"; mv saved.auto postgresql.auto.conf; pg_ctl reload'
    else
        docker unpause "$standby" >/dev/null
    fi
fi
