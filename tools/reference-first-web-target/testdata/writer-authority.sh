# Sourced by the disposable OIDC fixture only.
start_authorities() {
    local subnet
    subnet=$(docker network inspect -f '{{(index .IPAM.Config 0).Subnet}}' "$network")
    docker exec -e SUBNET="$subnet" "$db" sh -ec '
        echo "host replication postgres $SUBNET scram-sha-256" >> "$PGDATA/pg_hba.conf"
        psql -U postgres -d identity -c "select pg_reload_conf()" >/dev/null'
    if [[ ${TEI_OUTSIDE_VM:-} == 1 ]]; then
        source testdata/writer-memory.sh
        start_memory_witness standby
    else
    local -a peer_args=()
    if [[ ${TEI_TOTAL_VM:-} == 1 ]]; then
        peer_args=(-e PGDATA=/var/lib/postgresql/data/live --label tei.physical=standby)
    fi
    standby=$(PGPASSWORD="$POSTGRES_PASSWORD" docker run --rm -d --network "$network" \
        "${peer_args[@]}" --label tei.writer-db=identity-peer --network-alias identity-next --user postgres -e PGPASSWORD -e NODE_ID="$(openssl rand -hex 16)" -p 127.0.0.1::5432 postgres:17.12-alpine sh -ec '
        pg_basebackup -h identity-db -U postgres -D "$PGDATA" -X stream -R
        chmod 700 "$PGDATA"
        if [ "$PGDATA" = /var/lib/postgresql/data/live ]; then
            postgres -D "$PGDATA" -c "cluster_name=$NODE_ID" & wait $! || :
            exec tail -f /dev/null
        fi
        exec postgres -D "$PGDATA" -c "cluster_name=$NODE_ID"')
    fi
    directory=$(docker run --rm -d --network "$network" -p 127.0.0.1::5432 \
        -e POSTGRES_PASSWORD -e POSTGRES_DB=directory postgres:17.12-alpine)
    if [[ ${TEI_MEMORY_VM:-} == 1 ]]; then
        source testdata/writer-memory.sh
        start_memory_witness
    else
    local -a witness_args=(-c "cluster_name=$(openssl rand -hex 16)") witness_supervisor=()
    if [[ ${TEI_JOINT_VM:-} == 1 ]]; then
        witness_supervisor=(-e PGDATA=/var/lib/postgresql/data/live --label tei.physical=witness)
        witness_args=(sh -ec 'docker-entrypoint.sh postgres "$@" & wait $! || :; exec tail -f /dev/null' sh "${witness_args[@]}")
    fi
    witness=$(docker run --rm -d "${witness_supervisor[@]}" --network "$network" -p 127.0.0.1::5432 --network-alias writer-marker \
        -e POSTGRES_PASSWORD -e POSTGRES_DB=witness postgres:17.12-alpine "${witness_args[@]}")
    fi
    local stable
    for node in "$directory" "$standby" "$witness"; do
        stable=0
        for _ in {1..90}; do
            if docker exec "$node" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then
                stable=$((stable+1))
                if (( stable == 2 )); then break; fi
            else
                stable=0
            fi
            sleep 1
        done
        if (( stable < 2 )); then echo 'PostgreSQL readiness did not stabilize' >&2; return 1; fi
    done
    if [[ ${TEI_MEMORY_VM:-} == 1 ]]; then
        docker exec -e PGPASSWORD="$POSTGRES_PASSWORD" "$db" psql -XAtq -h writer-marker -U postgres -d witness -c 'select 1' >/dev/null
    fi
    if [[ ${TEI_SILENT_VM:-} == 1 ]]; then
        sink_dir=$(mktemp -d /tmp/tei-retain.XXXXXXXX)
        CGO_ENABLED=0 GOOS=linux go build -o "$sink_dir/tei-retain" testdata/writer-receipt.go
        proof=$(docker run --rm -d --network "$network" --network-alias writer-proof -p 127.0.0.1::5432 \
            --label tei.physical=proof -e PGDATA=/var/lib/postgresql/data/live -v /retention \
            -v "$sink_dir/tei-retain:/usr/local/bin/tei-retain:ro" \
            -e POSTGRES_PASSWORD -e POSTGRES_DB=proof postgres:17.12-alpine sh -ec '
                chown postgres /retention
                chmod 700 /retention
                docker-entrypoint.sh postgres "$@" & wait $! || :
                exec tail -f /dev/null' sh -c "cluster_name=$(openssl rand -hex 16)")
        for _ in {1..90}; do
            docker exec "$proof" pg_isready -h 127.0.0.1 -U postgres >/dev/null && break
            sleep 1
        done
    fi
    reader=$(openssl rand -hex 24)
}

configure_authorities() {
    local mark
    mark=$(openssl rand -hex 24)
    docker exec -i "$db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d identity <<SQL
CREATE ROLE writer_reader LOGIN PASSWORD '$reader';
CREATE ROLE mark_append LOGIN PASSWORD '$mark';
CREATE TABLE writer_seal (issuer text, subject text, generation bigint, seal bytea NOT NULL,
 PRIMARY KEY(issuer,subject,generation));
GRANT INSERT ON writer_seal TO mark_append;
GRANT SELECT ON writer_seal TO writer_reader;
-- Notifications live on a connected backend, outside the backup images.
-- Carry no session IDs or account data. The receiver can only refuse.
CREATE FUNCTION writer_notice() RETURNS trigger LANGUAGE plpgsql AS \$\$
BEGIN
 IF TG_TABLE_NAME='writer_seal' THEN
   IF NEW.subject='' THEN
     PERFORM pg_notify('tei_writer_cut','clock:'||NEW.generation||':'||encode(NEW.seal,'hex'));
   END IF;
 ELSIF TG_TABLE_NAME='offline_user_session' THEN
   IF OLD.offline_flag='0' THEN
     PERFORM pg_notify('tei_writer_cut','sid:'||encode(sha256(convert_to(OLD.user_session_id,'UTF8')),'hex'));
   END IF;
 ELSE
   PERFORM pg_notify('tei_writer_cut','sub:'||encode(sha256(convert_to(NEW.id,'UTF8')),'hex'));
 END IF;
 RETURN NULL;
END
\$\$;
CREATE TRIGGER writer_clock_notice AFTER INSERT ON writer_seal FOR EACH ROW EXECUTE FUNCTION writer_notice();
CREATE TRIGGER writer_end_notice AFTER DELETE ON offline_user_session FOR EACH ROW EXECUTE FUNCTION writer_notice();
CREATE TRIGGER writer_disable_notice AFTER UPDATE OF enabled ON user_entity FOR EACH ROW
 WHEN (OLD.enabled AND NOT NEW.enabled) EXECUTE FUNCTION writer_notice();
CREATE VIEW writer_online AS
 SELECT r.name AS realm, u.id AS subject, s.user_session_id AS sid
 FROM realm r JOIN user_entity u ON r.id=u.realm_id
 JOIN offline_user_session s ON s.realm_id=r.id AND s.user_id=u.id
 WHERE u.enabled AND s.offline_flag='0';
GRANT SELECT ON writer_online TO writer_reader;
SQL
    if [[ ${TEI_SILENT_VM:-} == 1 ]]; then
        docker exec -i "$db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d identity < testdata/writer-incarnation.sql
    fi
    local stamp
    stamp=$(openssl rand -hex 24)
    docker exec -i "$witness" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d witness <<SQL
CREATE ROLE clock_append LOGIN PASSWORD '$stamp';
CREATE ROLE writer_reader LOGIN PASSWORD '$reader';
CREATE TABLE revisions (issuer text, generation bigint, revision uuid NOT NULL,
 PRIMARY KEY(issuer,generation));
GRANT INSERT ON revisions TO clock_append;
GRANT SELECT ON revisions TO writer_reader;
SQL
    if [[ ${TEI_SILENT_VM:-} == 1 ]]; then
        local proof_read proof_append
        proof_read=$(openssl rand -hex 24)
        proof_append=$(openssl rand -hex 24)
        docker exec -i "$proof" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d proof <<SQL
CREATE ROLE writer_reader LOGIN PASSWORD '$proof_read';
CREATE ROLE cut_append LOGIN PASSWORD '$proof_append';
SQL
        docker exec -i "$proof" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d proof <testdata/writer-checkpoint.sql
        docker exec -i "$proof" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d proof <testdata/writer-retention.sql
        # Separate cluster, no volume or backup shared with proof.
        local POSTGRES_PASSWORD
        POSTGRES_PASSWORD=$(openssl rand -hex 32)
        export POSTGRES_PASSWORD
        if [[ ${TEI_SURVIVOR_VM:-} == 1 ]]; then
            start_memory_witness fence
        else
            local volume
            start_receipt_archive vault volume
            export TEI_VAULT_FIXTURE="$vault"
            fence=$(docker run --rm -d --network "$network" --network-alias writer-fence \
                --label tei.physical=fence -e PGDATA=/var/lib/postgresql/data/live \
                -v "$volume:/retention:ro" -v "$sink_dir/tei-retain:/usr/local/bin/tei-retain:ro" \
                -e TEI_REMOTE_RECEIPT=1 -e POSTGRES_PASSWORD -e POSTGRES_DB=fence postgres:17.12-alpine sh -ec '
                    test -S /retention/append.sock
                    docker-entrypoint.sh postgres "$@" & wait $! || :
                    exec tail -f /dev/null' sh -c "cluster_name=$(openssl rand -hex 16)")
        fi
        for _ in {1..60}; do
            docker exec "$fence" pg_isready -h 127.0.0.1 -U postgres -d fence >/dev/null && break
            sleep 1
        done
        # Preserve revocations outside both the identity and application images.
        local archive_volume channel
        if [[ ${TEI_ISSUER_VM:-} == 1 ]]; then
            start_memory_witness issuer
        fi
        local live=1 archive_mode=watch
        if [[ ${TEI_VOLUME_VM:-} == 1 ]]; then
            start_memory_witness volume
            # Only the archive rollback case needs an additional live witness.
            if [[ ${TEI_INDEPENDENT_VM:-} != 1 ]]; then
                live=0
                archive_mode=serve
            fi
        fi
        if [[ ${TEI_HISTORY_VM:-} == 1 ]]; then
            start_memory_witness history
            # The history process now lives inside QEMU. This sink only stores files.
            live=0
            archive_mode=serve
            if [[ ${TEI_RECEIPT_VM:-} == 1 ]]; then
                start_memory_witness receipt
                if [[ ${TEI_WATCHER_VM:-} == 1 ]]; then
                    start_memory_witness watcher
                    if [[ ${TEI_KEEPER_VM:-} == 1 ]]; then
                        start_memory_witness keeper
                        if [[ ${TEI_SENTINEL_VM:-} == 1 ]]; then
                            start_memory_witness sentinel
                            if [[ ${TEI_ATTESTOR_VM:-} == 1 ]]; then
                                start_memory_witness attestor
                                if [[ ${TEI_RECORDER_VM:-} == 1 ]]; then
                                    start_memory_witness recorder
                                    if [[ ${TEI_SCRIBE_VM:-} == 1 ]]; then
                                        start_memory_witness scribe
                                        if [[ ${TEI_CUSTODIAN_VM:-} == 1 ]]; then
                                            start_memory_witness custodian
                                            journal_db=$(docker run --rm -d --network "$network" --network-alias writer-journal \
                                                -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine)
                                            export TEI_JOURNAL_FIXTURE="$journal_db"
                                            start_checkpoint_relay summit summit_db
                                        elif [[ ${TEI_SUMMIT_VM:-} == 1 ]]; then
                                            start_attested_checkpoint summit summit_db summit_archive
                                            export TEI_SUMMIT_ARCHIVE="$summit_archive"
                                        else
                                            summit_db=$(docker run --rm -d --network "$network" --network-alias writer-summit \
                                                -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine)
                                        fi
                                        export TEI_SUMMIT_FIXTURE="$summit_db"
                                        start_checkpoint_relay tip tip_db
                                    elif [[ ${TEI_TIP_VM:-} == 1 ]]; then
                                        start_attested_checkpoint tip tip_db tip_archive
                                        export TEI_TIP_ARCHIVE="$tip_archive"
                                    else
                                        tip_db=$(docker run --rm -d --network "$network" --network-alias writer-tip \
                                            -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine)
                                    fi
                                    export TEI_TIP_FIXTURE="$tip_db"
                                    start_checkpoint_relay watermark watermark_db
                                elif [[ ${TEI_WATERMARK_VM:-} == 1 ]]; then
                                    start_attested_checkpoint watermark watermark_db watermark_archive
                                    export TEI_WATERMARK_ARCHIVE="$watermark_archive"
                                else
                                    watermark_db=$(docker run --rm -d --network "$network" --network-alias writer-watermark \
                                        -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine)
                                fi
                                export TEI_WATERMARK_FIXTURE="$watermark_db"
                                start_checkpoint_relay frontier frontier_db
                            elif [[ ${TEI_FRONTIER_VM:-} == 1 ]]; then
                                start_attested_checkpoint frontier frontier_db frontier_archive
                                export TEI_FRONTIER_ARCHIVE="$frontier_archive"
                            else
                                frontier_db=$(docker run --rm -d --network "$network" --network-alias writer-frontier \
                                    -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine)
                            fi
                            export TEI_FRONTIER_FIXTURE="$frontier_db"
                            start_checkpoint_relay register register_db
                        elif [[ ${TEI_REGISTER_VM:-} == 1 ]]; then
                            start_attested_checkpoint register register_db register_archive
                            export TEI_REGISTER_ARCHIVE="$register_archive"
                        else
                            register_db=$(docker run --rm -d --network "$network" --network-alias writer-register \
                                -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine)
                        fi
                        export TEI_REGISTER_FIXTURE="$register_db"
                        start_checkpoint_relay ledger ledger_db
                    elif [[ ${TEI_LEDGER_VM:-} == 1 ]]; then
                        start_attested_checkpoint ledger ledger_db ledger_archive
                        export TEI_LEDGER_ARCHIVE="$ledger_archive"
                    else
                        ledger_db=$(docker run --rm -d --network "$network" --network-alias writer-ledger \
                            -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine)
                    fi
                    export TEI_LEDGER_FIXTURE="$ledger_db"
                    start_checkpoint_relay anchor anchor_db
                elif [[ ${TEI_ANCHOR_DB_VM:-} == 1 ]]; then
                    start_attested_checkpoint anchor anchor_db anchor_archive
                    export TEI_ANCHOR_ARCHIVE="$anchor_archive"
                else
                    anchor_db=$(docker run --rm -d --network "$network" --network-alias writer-anchor \
                        -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine)
                fi
                export TEI_ANCHOR_FIXTURE_DB="$anchor_db"
                start_checkpoint_relay notary notary
            elif [[ ${TEI_NOTARY_VM:-} == 1 ]]; then
                start_attested_checkpoint notary notary notary_archive
                export TEI_NOTARY_ARCHIVE="$notary_archive"
            else
                notary=$(docker run --rm -d --network "$network" --network-alias writer-notary \
                    -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine)
            fi
            export TEI_NOTARY_FIXTURE="$notary"
        fi
        start_receipt_archive archive archive_volume "$archive_mode"
        channel=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/channel"}}{{.Name}}{{end}}{{end}}' "$archive")
        [[ $channel =~ ^[a-f0-9]{64}$ ]]
        export TEI_GUARD_ARCHIVE="$archive"
        business_password=$(openssl rand -hex 32)
        business=$(POSTGRES_PASSWORD="$business_password" docker run --rm -d --network "$network" \
            --network-alias writer-business -p 127.0.0.1::5432 --label tei.physical=guard \
            -e PGDATA=/var/lib/postgresql/data/live -v "$archive_volume:/retention:ro" -v "$channel:/channel:ro" -e TEI_LIVE_RECEIPT="$live" \
            -v "$sink_dir/tei-retain:/usr/local/bin/tei-retain:ro" -e TEI_REMOTE_RECEIPT=1 \
            -e POSTGRES_PASSWORD -e POSTGRES_DB=guard postgres:17.12-alpine sh -ec '
                if [ "$TEI_LIVE_RECEIPT" = 1 ]; then test -S /channel/live.sock; else test -S /retention/append.sock; fi
                docker-entrypoint.sh postgres "$@" & wait $! || :
                exec tail -f /dev/null' sh -c "cluster_name=$(openssl rand -hex 16)")
        export TEI_SURVIVOR_FIXTURE="$business"
        for _ in {1..60}; do
            docker exec "$business" pg_isready -h 127.0.0.1 -U postgres -d guard >/dev/null && break
            sleep 1
        done
        local advance observe publish_guard read_guard
        publish_guard=$(openssl rand -hex 24)
        read_guard=$(openssl rand -hex 24)
        docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <<SQL
CREATE ROLE writer_reader LOGIN PASSWORD '$read_guard';
CREATE ROLE cut_append LOGIN PASSWORD '$publish_guard';
SQL
        docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <testdata/writer-checkpoint.sql
        docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <testdata/writer-retention.sql
        docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <testdata/writer-fence.sql
        docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <testdata/writer-guard.sql
        advance=$(openssl rand -hex 24)
        observe=$(openssl rand -hex 24)
        docker exec -i "$fence" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d fence <<SQL
CREATE ROLE writer_reader LOGIN PASSWORD '$observe';
CREATE ROLE cut_append LOGIN PASSWORD '$advance';
SQL
        docker exec -i "$fence" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d fence <testdata/writer-checkpoint.sql
        docker exec -i "$fence" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d fence <testdata/writer-retention.sql
        docker exec -i "$fence" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d fence <testdata/writer-fence.sql
        if [[ ${TEI_CHANNEL_VM:-} == 1 ]]; then
            local send_channel read_channel
            send_channel=$(openssl rand -hex 24)
            read_channel=$(openssl rand -hex 24)
            docker exec -i "$fence" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d fence <<SQL
CREATE ROLE channel_append LOGIN PASSWORD '$send_channel';
CREATE ROLE channel_reader LOGIN PASSWORD '$read_channel';
SQL
            docker exec -i "$fence" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d fence <testdata/writer-channel.sql
            docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <<SQL
CREATE EXTENSION postgres_fdw;
CREATE SERVER channel_write FOREIGN DATA WRAPPER postgres_fdw OPTIONS (host 'writer-fence', dbname 'fence', connect_timeout '3');
CREATE SERVER channel_read FOREIGN DATA WRAPPER postgres_fdw OPTIONS (host 'writer-fence', dbname 'fence', connect_timeout '3', keep_connections 'false');
CREATE USER MAPPING FOR CURRENT_USER SERVER channel_write OPTIONS (user 'channel_append', password '$send_channel');
CREATE USER MAPPING FOR CURRENT_USER SERVER channel_read OPTIONS (user 'channel_reader', password '$read_channel');
SQL
            docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <testdata/writer-channel-link.sql
        fi
        if [[ ${TEI_ISSUER_VM:-} == 1 ]]; then
            local issue_role observe_role schema member role
            local target target_db checkpoint_only link
            for role in issuer volume history notary receipt anchor watcher ledger keeper register sentinel frontier attestor watermark recorder tip scribe summit custodian journal; do
                link=$role
                checkpoint_only=0
                target=$business
                target_db=guard
                if [[ $role == receipt || $role == anchor ]]; then
                    [[ ${TEI_RECEIPT_VM:-} == 1 ]] || continue
                    target=$notary
                    target_db=issuer
                fi
                member=$issuer_vm
                if [[ $role == volume ]]; then
                    [[ ${TEI_VOLUME_VM:-} == 1 ]] || continue
                    member=$volume_vm
                fi
                if [[ $role == history || $role == notary ]]; then
                    [[ ${TEI_HISTORY_VM:-} == 1 ]] || continue
                    member=$history_vm
                    if [[ $role == notary ]]; then member=$notary; fi
                fi
                if [[ $role == receipt ]]; then
                    member=$receipt_vm
                    docker exec "$notary" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer -c 'CREATE EXTENSION postgres_fdw'
                fi
                if [[ $role == anchor ]]; then member=$anchor_db; fi
                # Reuse the same SQL contract for both relay pairs. Link
                # names are local to the parent, hosts remain role-specific.
                case "$role" in
                    watcher|ledger)
                        [[ ${TEI_WATCHER_VM:-} == 1 ]] || continue
                        target=$anchor_db
                        if [[ $role == watcher ]]; then member=$watcher_vm; else member=$ledger_db; fi ;;
                    keeper|register)
                        [[ ${TEI_KEEPER_VM:-} == 1 ]] || continue
                        target=$ledger_db
                        if [[ $role == keeper ]]; then member=$keeper_vm; else member=$register_db; fi ;;
                    sentinel|frontier)
                        [[ ${TEI_SENTINEL_VM:-} == 1 ]] || continue
                        target=$register_db
                        if [[ $role == sentinel ]]; then member=$sentinel_vm; else member=$frontier_db; fi ;;
                    attestor|watermark)
                        [[ ${TEI_ATTESTOR_VM:-} == 1 ]] || continue
                        target=$frontier_db
                        if [[ $role == attestor ]]; then member=$attestor_vm; else member=$watermark_db; fi ;;
                    custodian|journal)
                        [[ ${TEI_CUSTODIAN_VM:-} == 1 ]] || continue
                        target=$summit_db
                        if [[ $role == custodian ]]; then member=$custodian_vm; else member=$journal_db; fi ;;
                    scribe|summit)
                        [[ ${TEI_SCRIBE_VM:-} == 1 ]] || continue
                        target=$tip_db
                        if [[ $role == scribe ]]; then member=$scribe_vm; else member=$summit_db; fi ;;
                    recorder|tip)
                        [[ ${TEI_RECORDER_VM:-} == 1 ]] || continue
                        target=$watermark_db
                        if [[ $role == recorder ]]; then member=$recorder_vm; else member=$tip_db; fi ;;
                esac
                case "$role" in
                    watcher|keeper|sentinel|attestor|recorder|scribe|custodian)
                        target_db=issuer
                        link=receipt
                        docker exec "$target" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer -c 'CREATE EXTENSION postgres_fdw' ;;
                    ledger|register|frontier|watermark|tip|summit|journal) target_db=issuer; link=anchor ;;
                esac
                issue_role=$(openssl rand -hex 24)
                observe_role=$(openssl rand -hex 24)
                # The image first starts a socket-only postmaster to create
                # the database. Require the final listener and the named DB
                # in the same probe before issuing any provisioning DDL.
                local ready=0
                for _ in {1..120}; do
                    if docker exec "$member" psql -XAtq -U postgres -d issuer \
                        -c "SELECT current_setting('listen_addresses') <> ''" 2>/dev/null | grep -qx t; then
                        ready=1
                        break
                    fi
                    sleep 1
                done
                if [[ $ready != 1 ]]; then
                    echo "Issuer database did not become ready for $role" >&2
                    return 1
                fi
                docker exec -i "$member" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <<SQL
CREATE ROLE writer_reader LOGIN PASSWORD '$observe_role';
CREATE ROLE cut_append LOGIN PASSWORD '$issue_role';
SQL
                if [[ $role == journal ]] ||
                   [[ $role == summit && ( ${TEI_SUMMIT_VM:-} != 1 || ${TEI_CUSTODIAN_VM:-} == 1 ) ]] ||
                   [[ $role == tip && ( ${TEI_TIP_VM:-} != 1 || ${TEI_SCRIBE_VM:-} == 1 ) ]] ||
                   [[ $role == watermark && ( ${TEI_WATERMARK_VM:-} != 1 || ${TEI_RECORDER_VM:-} == 1 ) ]] ||
                   [[ $role == frontier && ( ${TEI_FRONTIER_VM:-} != 1 || ${TEI_ATTESTOR_VM:-} == 1 ) ]] ||
                   [[ $role == register && ( ${TEI_REGISTER_VM:-} != 1 || ${TEI_SENTINEL_VM:-} == 1 ) ]] ||
                   [[ $role == ledger && ( ${TEI_LEDGER_VM:-} != 1 || ${TEI_KEEPER_VM:-} == 1 ) ]] ||
                   [[ $role == anchor && ( ${TEI_ANCHOR_DB_VM:-} != 1 || ${TEI_WATCHER_VM:-} == 1 ) ]] ||
                   [[ $role == notary && ( ${TEI_NOTARY_VM:-} != 1 || ${TEI_RECEIPT_VM:-} == 1 ) ]]; then
                    checkpoint_only=1
                fi
                for schema in checkpoint retention fence guard; do
                    if [[ $schema != checkpoint && $checkpoint_only == 1 ]]; then continue; fi
                    docker exec -i "$member" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <"testdata/writer-$schema.sql"
                done
                docker exec -i "$target" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d "$target_db" <<SQL
CREATE SERVER ${link}_write FOREIGN DATA WRAPPER postgres_fdw OPTIONS (host 'writer-$role', dbname 'issuer', connect_timeout '3');
CREATE SERVER ${link}_read FOREIGN DATA WRAPPER postgres_fdw OPTIONS (host 'writer-$role', dbname 'issuer', connect_timeout '3', keep_connections 'false');
CREATE USER MAPPING FOR CURRENT_USER SERVER ${link}_write OPTIONS (user 'cut_append', password '$issue_role');
CREATE USER MAPPING FOR CURRENT_USER SERVER ${link}_read OPTIONS (user 'writer_reader', password '$observe_role');
SQL
                case "$role" in
                    issuer|volume) docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <"testdata/writer-$role-link.sql" ;;
                    notary|anchor|ledger|register|frontier|watermark|tip|summit|journal) [[ $checkpoint_only == 0 ]] || continue ;&
                    history|receipt|watcher|keeper|sentinel|attestor|recorder|scribe|custodian) docker exec -i "$member" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <testdata/writer-history.sql ;;
                esac
            done
            if [[ ${TEI_HISTORY_VM:-} == 1 ]]; then
                docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <testdata/writer-history-link.sql
                if [[ ${TEI_NOTARY_VM:-} == 1 ]]; then
                    if [[ ${TEI_RECEIPT_VM:-} == 1 ]]; then
                        if [[ ${TEI_WATCHER_VM:-} == 1 ]]; then
                            if [[ ${TEI_KEEPER_VM:-} == 1 ]]; then
                                if [[ ${TEI_SENTINEL_VM:-} == 1 ]]; then
                                    if [[ ${TEI_ATTESTOR_VM:-} == 1 ]]; then
                                        if [[ ${TEI_RECORDER_VM:-} == 1 ]]; then
                                            if [[ ${TEI_SCRIBE_VM:-} == 1 ]]; then
                                                if [[ ${TEI_CUSTODIAN_VM:-} == 1 ]]; then
                                                    docker exec -i "$summit_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <testdata/writer-receipt-link.sql
                                                fi
                                                docker exec -i "$tip_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <testdata/writer-receipt-link.sql
                                                if [[ ${TEI_SUMMIT_VM:-} == 1 ]]; then
                                                    docker exec "$tip_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer \
                                                        -c "ALTER FOREIGN TABLE public.anchor_frontier OPTIONS (SET table_name 'live_application_cut')"
                                                fi
                                            fi
                                            docker exec -i "$watermark_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <testdata/writer-receipt-link.sql
                                            if [[ ${TEI_TIP_VM:-} == 1 ]]; then
                                                docker exec "$watermark_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer \
                                                    -c "ALTER FOREIGN TABLE public.anchor_frontier OPTIONS (SET table_name 'live_application_cut')"
                                            fi
                                        fi
                                        docker exec -i "$frontier_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <testdata/writer-receipt-link.sql
                                        if [[ ${TEI_WATERMARK_VM:-} == 1 ]]; then
                                            docker exec "$frontier_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer \
                                                -c "ALTER FOREIGN TABLE public.anchor_frontier OPTIONS (SET table_name 'live_application_cut')"
                                        fi
                                    fi
                                    docker exec -i "$register_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <testdata/writer-receipt-link.sql
                                    if [[ ${TEI_FRONTIER_VM:-} == 1 ]]; then
                                        docker exec "$register_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer \
                                            -c "ALTER FOREIGN TABLE public.anchor_frontier OPTIONS (SET table_name 'live_application_cut')"
                                    fi
                                fi
                                docker exec -i "$ledger_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <testdata/writer-receipt-link.sql
                                if [[ ${TEI_REGISTER_VM:-} == 1 ]]; then
                                    docker exec "$ledger_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer \
                                        -c "ALTER FOREIGN TABLE public.anchor_frontier OPTIONS (SET table_name 'live_application_cut')"
                                fi
                            fi
                            docker exec -i "$anchor_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <testdata/writer-receipt-link.sql
                            if [[ ${TEI_LEDGER_VM:-} == 1 ]]; then
                                docker exec "$anchor_db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer \
                                    -c "ALTER FOREIGN TABLE public.anchor_frontier OPTIONS (SET table_name 'live_application_cut')"
                            fi
                        fi
                        docker exec -i "$notary" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer <testdata/writer-receipt-link.sql
                        if [[ ${TEI_ANCHOR_DB_VM:-} == 1 ]]; then
                            docker exec "$notary" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d issuer \
                                -c "ALTER FOREIGN TABLE public.anchor_frontier OPTIONS (SET table_name 'live_application_cut')"
                        fi
                    fi
                    # The reader cannot access the raw checkpoint even after PGDATA restore.
                    docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <<SQL
ALTER FOREIGN TABLE public.notary_frontier OPTIONS (SET table_name 'live_application_cut');
SQL
                fi
            elif [[ ${TEI_VOLUME_VM:-} == 1 && ${TEI_INDEPENDENT_VM:-} == 1 ]]; then
                docker exec -i "$business" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d guard <testdata/writer-archive-link.sql
            fi
        fi
        docker exec -i "$proof" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d proof <<SQL
CREATE EXTENSION postgres_fdw;
CREATE SERVER guard_write FOREIGN DATA WRAPPER postgres_fdw OPTIONS (host 'writer-business', dbname 'guard', connect_timeout '3');
CREATE SERVER guard_read FOREIGN DATA WRAPPER postgres_fdw OPTIONS (host 'writer-business', dbname 'guard', connect_timeout '3', keep_connections 'false');
CREATE USER MAPPING FOR CURRENT_USER SERVER guard_write OPTIONS (user 'cut_append', password '$publish_guard');
CREATE USER MAPPING FOR CURRENT_USER SERVER guard_read OPTIONS (user 'writer_reader', password '$read_guard');
CREATE SERVER fence_write FOREIGN DATA WRAPPER postgres_fdw OPTIONS (host 'writer-fence', dbname 'fence', connect_timeout '3');
CREATE SERVER fence_read FOREIGN DATA WRAPPER postgres_fdw OPTIONS (host 'writer-fence', dbname 'fence', connect_timeout '3', keep_connections 'false');
CREATE USER MAPPING FOR CURRENT_USER SERVER fence_write OPTIONS (user 'cut_append', password '$advance');
CREATE USER MAPPING FOR CURRENT_USER SERVER fence_read OPTIONS (user 'writer_reader', password '$observe');
SQL
        docker exec -i "$proof" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d proof <testdata/writer-verify.sql
        export TEI_FENCE_FIXTURE="$fence"
        export TEI_PROOF_FIXTURE="$proof"
        export TEI_WRITER_PROOF_DSN="postgres://writer_reader:$proof_read@$(docker port "$proof" 5432/tcp)/proof?sslmode=disable"
        local checkpoint
        checkpoint=$(openssl rand -hex 24)
        docker exec -i "$witness" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d witness <<SQL
CREATE ROLE cut_append LOGIN PASSWORD '$checkpoint';
SQL
        docker exec -i "$witness" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d witness < testdata/writer-checkpoint.sql
        local peer_boot
        peer_boot=$(docker exec "$standby" psql -XAt -U postgres -d identity -c "select current_setting('cluster_name')||':'||extract(epoch from pg_postmaster_start_time())::text where pg_is_in_recovery()")
        [[ $peer_boot =~ ^[a-f0-9]{32}:[0-9]+[.][0-9]{6}$ ]]
        docker exec "$witness" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d witness -c "update writer_boot set peer_boot='$peer_boot' where peer_boot is null"
        docker exec -i "$db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d identity <<SQL
CREATE EXTENSION postgres_fdw;
CREATE SERVER outside_server FOREIGN DATA WRAPPER postgres_fdw
 OPTIONS (host 'writer-proof', dbname 'proof', connect_timeout '3');
CREATE USER MAPPING FOR CURRENT_USER SERVER outside_server OPTIONS (user 'cut_append', password '$proof_append');
CREATE SERVER checkpoint_server FOREIGN DATA WRAPPER postgres_fdw
 OPTIONS (host 'writer-marker', dbname 'witness', connect_timeout '3');
CREATE USER MAPPING FOR CURRENT_USER SERVER checkpoint_server OPTIONS (user 'cut_append', password '$checkpoint');
SQL
        docker exec -i "$db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d identity < testdata/writer-publish.sql
    fi
    local origin
    origin=$(docker exec "$db" psql -XAt -U postgres -d identity -c "select current_setting('cluster_name')||':'||left(pg_walfile_name(pg_current_wal_insert_lsn()),8)")
    [[ $origin =~ ^[a-f0-9]{32}:[0-9A-F]{8}$ ]]
    docker exec -i "$directory" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d directory <<SQL
CREATE ROLE writer_reader LOGIN PASSWORD '$reader';
CREATE TABLE directory_clock (issuer text PRIMARY KEY, generation bigint NOT NULL,
 identity_origin text NOT NULL, admitted_at bigint NOT NULL CHECK (admitted_at BETWEEN 1 AND generation));
ALTER TABLE directory_clock ADD COLUMN retired boolean NOT NULL DEFAULT false, ADD COLUMN revision uuid NOT NULL;
CREATE EXTENSION postgres_fdw;
CREATE SERVER identity_mark FOREIGN DATA WRAPPER postgres_fdw
 OPTIONS (host 'identity-db,identity-next', dbname 'identity', connect_timeout '3', target_session_attrs 'read-write');
CREATE USER MAPPING FOR CURRENT_USER SERVER identity_mark OPTIONS (user 'mark_append', password '$mark');
CREATE FOREIGN TABLE seal_sink (issuer text, subject text, generation bigint, seal bytea)
 SERVER identity_mark OPTIONS (schema_name 'public', table_name 'writer_seal');
CREATE FUNCTION seal_state(value jsonb) RETURNS bytea LANGUAGE sql IMMUTABLE STRICT AS
 'SELECT sha256(convert_to(value::text,''UTF8''))';
CREATE SERVER marker FOREIGN DATA WRAPPER postgres_fdw OPTIONS (host 'writer-marker', dbname 'witness', connect_timeout '3');
CREATE USER MAPPING FOR CURRENT_USER SERVER marker OPTIONS (user 'clock_append', password '$stamp');
CREATE FOREIGN TABLE revision_sink (issuer text, generation bigint, revision uuid)
 SERVER marker OPTIONS (schema_name 'public', table_name 'revisions');
CREATE FUNCTION record_revision() RETURNS trigger LANGUAGE plpgsql AS \$\$
BEGIN
 IF TG_OP='UPDATE' THEN
   IF NEW.issuer<>OLD.issuer OR NEW.generation<>OLD.generation+1 THEN
     RAISE EXCEPTION 'unexpected clock transition';
   END IF;
   IF (NEW.identity_origin,NEW.retired,NEW.admitted_at) IS DISTINCT FROM
      (OLD.identity_origin,OLD.retired,OLD.admitted_at) AND NEW.admitted_at<>NEW.generation THEN
     RAISE EXCEPTION 'admission must retire old logins';
   END IF;
 END IF;
 NEW.revision=gen_random_uuid();
 INSERT INTO seal_sink VALUES(NEW.issuer,'',NEW.generation,seal_state(to_jsonb(NEW)));
 INSERT INTO revision_sink VALUES(NEW.issuer,NEW.generation,NEW.revision);
 RETURN NEW;
END
\$\$;
CREATE TRIGGER record_clock BEFORE INSERT OR UPDATE ON directory_clock FOR EACH ROW EXECUTE FUNCTION record_revision();
INSERT INTO directory_clock (issuer,generation,identity_origin,admitted_at) VALUES ('$TEI_OIDC_ISSUER',1,'$origin',1);
CREATE TABLE directory_account (issuer text REFERENCES directory_clock, subject text CHECK(subject<>''), enabled boolean NOT NULL,
 generation bigint NOT NULL, PRIMARY KEY(issuer,subject));
CREATE FUNCTION stamp_account() RETURNS trigger LANGUAGE plpgsql AS \$\$
BEGIN
 UPDATE directory_clock SET generation=generation+1 WHERE issuer=NEW.issuer RETURNING generation INTO STRICT NEW.generation;
 RETURN NEW;
END
\$\$;
CREATE TRIGGER account_change BEFORE INSERT OR UPDATE ON directory_account FOR EACH ROW EXECUTE FUNCTION stamp_account();
CREATE FUNCTION record_account() RETURNS trigger LANGUAGE plpgsql AS \$\$
DECLARE epoch bigint;
BEGIN
 IF TG_OP='DELETE' THEN
   UPDATE directory_clock SET generation=generation+1 WHERE issuer=OLD.issuer RETURNING generation INTO STRICT epoch;
   INSERT INTO seal_sink VALUES (OLD.issuer,OLD.subject,epoch,seal_state('null'::jsonb));
   RETURN OLD;
 END IF;
 IF TG_OP='UPDATE' AND (NEW.issuer,NEW.subject) IS DISTINCT FROM (OLD.issuer,OLD.subject) THEN
   RAISE EXCEPTION 'replace the account instead of changing its immutable key';
 END IF;
 INSERT INTO seal_sink VALUES (NEW.issuer,NEW.subject,NEW.generation,seal_state(to_jsonb(NEW)));
 RETURN NEW;
END
\$\$;
CREATE TRIGGER seal_account AFTER INSERT OR UPDATE OR DELETE ON directory_account FOR EACH ROW EXECUTE FUNCTION record_account();
INSERT INTO directory_account (issuer,subject,enabled) VALUES
 ('$TEI_OIDC_ISSUER','$TEI_OIDC_EDITOR_SUB',true),('$TEI_OIDC_ISSUER','$TEI_OIDC_VIEWER_SUB',true);
GRANT SELECT ON directory_clock,directory_account TO writer_reader;
SQL
    if [[ ${TEI_MEMORY_VM:-} == 1 ]]; then
        docker exec -i "$witness" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d witness <testdata/writer-controller.sql
        docker exec "$db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d identity -c "ALTER SYSTEM SET synchronous_standby_names='*'" -c "ALTER SYSTEM SET synchronous_commit='remote_apply'" -c "select pg_reload_conf()"
    fi
    export TEI_WITNESS_FIXTURE="$witness" TEI_STANDBY="$standby" TEI_DIRECTORY="$directory"
    export TEI_WRITER_IDENTITY_DSN="postgres://writer_reader:$reader@$(docker port "$db" 5432/tcp)/identity?sslmode=disable"
    export TEI_WRITER_DIRECTORY_DSN="postgres://writer_reader:$reader@$(docker port "$directory" 5432/tcp)/directory?sslmode=disable"
    export TEI_REPLAY_DSN="postgres://writer_reader:$reader@$(docker port "$standby" 5432/tcp)/identity?sslmode=disable"
    export TEI_WRITER_PEER_DSN="$TEI_REPLAY_DSN"
    export TEI_WRITER_WITNESS_DSN="postgres://writer_reader:$reader@$(docker port "$witness" 5432/tcp)/witness?sslmode=disable"
    echo "Independent revision store, directory and physical identity standby ready"
}

# Only this network-isolated process has a writable mount of its own volume.
start_receipt_archive() {
    local -n container_out=$1 volume_out=$2
    local mode=--serve socket=/retention/append.sock
    if [[ ${3:-} == watch ]]; then mode=--watch; socket=/channel/live.sock; fi
    container_out=$(docker run --rm -d --label tei.receipt="$mode" --network none -v /retention -v /channel \
        -v "$sink_dir/tei-retain:/usr/local/bin/tei-retain:ro" postgres:17.12-alpine sh -ec '
            chown postgres /retention /channel
            chmod 700 /retention /channel
            exec gosu postgres /usr/local/bin/tei-retain "$1"' sh "$mode")
    volume_out=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/retention"}}{{.Name}}{{end}}{{end}}' "$container_out")
    [[ $volume_out =~ ^[a-f0-9]{64}$ ]] || return 1
    for _ in {1..30}; do
        if docker exec "$container_out" test -S "$socket"; then return; fi
        sleep 1
    done
    return 1
}


# Keep the verified receipts and their live owner outside the PGDATA swap.
start_attested_checkpoint() {
    local role=$1 archive_name=$3
    local -n db_out=$2
    local evidence_volume evidence_channel
    start_receipt_archive "$archive_name" evidence_volume watch
    evidence_channel=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/channel"}}{{.Name}}{{end}}{{end}}' "${!archive_name}")
    [[ $evidence_channel =~ ^[a-f0-9]{64}$ ]]
    db_out=$(docker run --rm -d --network "$network" --network-alias "writer-$role" \
        --label "tei.physical=$role" -e PGDATA=/var/lib/postgresql/data/live \
        -v "$evidence_volume:/retention:ro" -v "$evidence_channel:/channel:ro" \
        -v "$sink_dir/tei-retain:/usr/local/bin/tei-retain:ro" \
        -e TEI_LIVE_RECEIPT=1 -e TEI_REMOTE_RECEIPT=1 \
        -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine sh -ec '
            test -S /channel/live.sock
            docker-entrypoint.sh postgres "$@" & wait $! || :
            exec tail -f /dev/null' sh -c "cluster_name=$(openssl rand -hex 16)")
}


# Local relay with restartable PGDATA. Its authorized read is the
# intersection of a receipt VM, the next checkpoint and its own row.
start_checkpoint_relay() {
    local -n out_db=$2
    out_db=$(docker run --rm -d --network "$network" --network-alias "writer-$1" \
        --label "tei.physical=$1" -e PGDATA=/var/lib/postgresql/data/live \
        -e POSTGRES_PASSWORD -e POSTGRES_DB=issuer postgres:17.12-alpine sh -ec '
            docker-entrypoint.sh postgres "$@" & wait $! || :
            exec tail -f /dev/null' sh -c "cluster_name=$(openssl rand -hex 16)")
}
