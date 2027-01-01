#!/usr/bin/env bash
# Add a disposable Keycloak to the normal two-database browser suite.
# Only the published loopback port is used. A separate fixture client manages
# users in this realm; the public browser client has no management grants.
set -euo pipefail
cd "$(dirname "$0")"
: "${TEI_PLAYWRIGHT_ROOT:?set to the Playwright installation}"
: "${TEI_BROWSER_BINARY:?set to the Chromium binary}"
export TEI_OIDC_EDITOR_SUB=00000000-0000-4000-8000-000000000101 TEI_OIDC_VIEWER_SUB=00000000-0000-4000-8000-000000000102 TEI_OIDC_CLIENT_ID=tei-writer
TEI_OIDC_EDITOR_PASSWORD=$(openssl rand -hex 24)
TEI_OIDC_VIEWER_PASSWORD=$(openssl rand -hex 24)
TEI_OIDC_FIXTURE_SECRET=$(openssl rand -hex 32)
export TEI_OIDC_FIXTURE_SECRET
TEI_OIDC_REDIRECT_URI=$(python3 - <<'PY'
# Keycloak pins the same callback across all three application starts.
# Keep it outside the kernel's ephemeral range while the edge is between runs.
import errno, secrets, socket
from pathlib import Path
lo, hi = map(int, Path("/proc/sys/net/ipv4/ip_local_port_range").read_text().split())
ports = [p for p in range(1024, 65536) if p < lo or p > hi]
for port in secrets.SystemRandom().sample(ports, min(len(ports), 16)):
    with socket.socket() as s:
        try:
            s.bind(("127.0.0.1", port))
        except OSError as error:
            if error.errno == errno.EADDRINUSE:
                continue
            raise
        print(f"http://127.0.0.1:{port}/callback")
        break
else:
    raise SystemExit("No available non-ephemeral callback port")
PY
)
export TEI_OIDC_EDITOR_PASSWORD TEI_OIDC_VIEWER_PASSWORD TEI_OIDC_REDIRECT_URI
image=$(docker build --quiet ./keycloak)
unset TEI_OIDC_ADMIN_PORT TEI_WRITER_NODE TEI_PARTITION_NODE TEI_PARTITION_PEER TEI_PARTITION_TC TEI_LIVE_MERGE TEI_AUTHORITY_PORT TEI_PERSISTENT TEI_IDENTITY_FIXTURE
unset TEI_STANDBY TEI_DIRECTORY TEI_WRITER_IDENTITY_DSN TEI_WRITER_DIRECTORY_DSN TEI_REPLAY_DSN
unset TEI_CUSTODIAN_VM TEI_CUSTODIAN_DIR TEI_CUSTODIAN_FIXTURE TEI_JOURNAL_FIXTURE TEI_SUMMIT_VM TEI_SUMMIT_ARCHIVE TEI_SCRIBE_VM TEI_SCRIBE_DIR TEI_SCRIBE_FIXTURE TEI_SUMMIT_FIXTURE TEI_TIP_VM TEI_TIP_ARCHIVE TEI_RECORDER_VM TEI_RECORDER_DIR TEI_RECORDER_FIXTURE TEI_TIP_FIXTURE TEI_WATERMARK_VM TEI_WATERMARK_ARCHIVE TEI_ATTESTOR_VM TEI_ATTESTOR_DIR TEI_ATTESTOR_FIXTURE TEI_WATERMARK_FIXTURE TEI_FRONTIER_VM TEI_FRONTIER_ARCHIVE TEI_SENTINEL_VM TEI_SENTINEL_DIR TEI_SENTINEL_FIXTURE TEI_FRONTIER_FIXTURE TEI_REGISTER_VM TEI_REGISTER_ARCHIVE TEI_KEEPER_VM TEI_KEEPER_DIR TEI_KEEPER_FIXTURE TEI_REGISTER_FIXTURE TEI_LEDGER_VM TEI_LEDGER_ARCHIVE TEI_WATCHER_VM TEI_WATCHER_DIR TEI_WATCHER_FIXTURE TEI_LEDGER_FIXTURE TEI_ANCHOR_DB_VM TEI_ANCHOR_ARCHIVE TEI_RECEIPT_VM TEI_RECEIPT_DIR TEI_RECEIPT_FIXTURE TEI_ANCHOR_FIXTURE_DB TEI_NOTARY_VM TEI_NOTARY_ARCHIVE TEI_HISTORY_VM TEI_HISTORY_DIR TEI_HISTORY_FIXTURE TEI_NOTARY_FIXTURE TEI_VOLUME_VM TEI_VOLUME_FIXTURE TEI_VOLUME_DIR TEI_ISSUER_VM TEI_ISSUER_DIR TEI_ISSUER_FIXTURE TEI_CHANNEL_VM TEI_INDEPENDENT_VM TEI_GUARD_VM TEI_GUARD_ARCHIVE TEI_SURVIVOR_VM TEI_FENCE_DIR TEI_SURVIVOR_FIXTURE TEI_OUTBOARD_VM TEI_VAULT_FIXTURE TEI_FENCE_VM TEI_FENCE_FIXTURE TEI_ANCHOR_VM TEI_OUTSIDE_VM TEI_STANDBY_DIR TEI_WRITER_PROOF_DSN TEI_PROOF_FIXTURE TEI_TOTAL_VM TEI_MEMORY_DIR TEI_MEMORY_VM TEI_JOINT_VM TEI_PHYSICAL_VM TEI_DUAL_VM TEI_SILENT_VM TEI_VM TEI_PROMOTION TEI_ROLLBACK TEI_RESTORE TEI_EPOCH TEI_WRITER_WITNESS_DSN TEI_WRITER_PEER_DSN
jdbc=jdbc:postgresql://identity-db:5432/identity
custodian_vm= custodian_dir= journal_db= scribe_vm= scribe_dir= summit_db= summit_archive= recorder_vm= recorder_dir= tip_db= tip_archive= attestor_vm= attestor_dir= watermark_db= watermark_archive= sentinel_vm= sentinel_dir= frontier_db= frontier_archive= keeper_vm= keeper_dir= register_db= register_archive= watcher_vm= watcher_dir= ledger_db= ledger_archive= receipt_vm= receipt_dir= anchor_db= anchor_archive= notary_archive= notary= history_vm= history_dir= volume_vm= volume_dir= issuer_vm= issuer_dir= archive= business= fence_dir= vault= fence= sink_dir= standby_dir= proof= memory_dir= witness= standby= directory= publish=()
network= db= cid= peer= authority=
cleanup() {
    if [[ -n "${TEI_WRITER_NODE:-}${TEI_PARTITION_NODE:-}" ]]; then docker unpause "$cid" >/dev/null 2>&1 || true; fi
    for id in "$custodian_vm" "$journal_db" "$scribe_vm" "$summit_db" "$summit_archive" "$recorder_vm" "$tip_db" "$tip_archive" "$attestor_vm" "$watermark_db" "$watermark_archive" "$sentinel_vm" "$frontier_db" "$frontier_archive" "$keeper_vm" "$register_db" "$register_archive" "$watcher_vm" "$ledger_db" "$ledger_archive" "$receipt_vm" "$anchor_db" "$anchor_archive" "$history_vm" "$notary" "$notary_archive" "$volume_vm" "$issuer_vm" "$proof" "$business" "$archive" "$fence" "$vault" "$directory" "$witness" "$standby" "$authority" "$peer" "$cid" "$db"; do
        if [[ -n "$id" ]]; then docker rm -fv "$id" >/dev/null 2>&1 || true; fi
    done
    if [[ -n "$memory_dir" && -d "$memory_dir" && "$memory_dir" == /tmp/tei-witness.???????? ]]; then
        rm -rf -- "$memory_dir"
    fi
    if [[ -n "$standby_dir" && -d "$standby_dir" && "$standby_dir" == /tmp/tei-witness.???????? ]]; then
        rm -rf -- "$standby_dir"
    fi
    if [[ $custodian_dir == /tmp/tei-witness.???????? && -d $custodian_dir ]]; then
        rm -rf -- "$custodian_dir"
    fi
    if [[ $scribe_dir == /tmp/tei-witness.???????? && -d $scribe_dir ]]; then
        rm -rf -- "$scribe_dir"
    fi
    if [[ $recorder_dir == /tmp/tei-witness.???????? && -d $recorder_dir ]]; then
        rm -rf -- "$recorder_dir"
    fi
    if [[ $attestor_dir == /tmp/tei-witness.???????? && -d $attestor_dir ]]; then
        rm -rf -- "$attestor_dir"
    fi
    if [[ $sentinel_dir == /tmp/tei-witness.???????? && -d $sentinel_dir ]]; then
        rm -rf -- "$sentinel_dir"
    fi
    if [[ $keeper_dir == /tmp/tei-witness.???????? && -d $keeper_dir ]]; then
        rm -rf -- "$keeper_dir"
    fi
    if [[ $watcher_dir == /tmp/tei-witness.???????? && -d $watcher_dir ]]; then
        rm -rf -- "$watcher_dir"
    fi
    if [[ $receipt_dir == /tmp/tei-witness.???????? && -d $receipt_dir ]]; then
        rm -rf -- "$receipt_dir"
    fi
    if [[ $history_dir == /tmp/tei-witness.???????? && -d $history_dir ]]; then
        rm -rf -- "$history_dir"
    fi
    if [[ $volume_dir == /tmp/tei-witness.???????? && -d $volume_dir ]]; then
        rm -rf -- "$volume_dir"
    fi
    if [[ $issuer_dir == /tmp/tei-witness.???????? && -d $issuer_dir ]]; then
        rm -rf -- "$issuer_dir"
    fi
    if [[ $fence_dir == /tmp/tei-witness.???????? && -d $fence_dir ]]; then
        rm -rf -- "$fence_dir"
    fi
    if [[ $sink_dir == /tmp/tei-retain.???????? ]]; then
        rm -f -- "$sink_dir/tei-retain"
        rmdir "$sink_dir"
    fi
    if [[ -n "$network" ]]; then docker network rm "$network" >/dev/null; fi
}
trap cleanup EXIT
if (( $# > 1 )); then echo "usage: $0 [--two-nodes|--in-flight|--partition|--live-merge|--persistent|--authority|--promotion|--rollback|--restore|--epoch|--vm|--silent-vm|--dual-vm|--physical-vm|--joint-vm|--memory-vm|--total-vm|--outside-vm|--anchor-vm|--fence-vm|--outboard-vm|--survivor-vm|--guard-vm|--independent-vm|--channel-vm|--seal-vm|--issuer-vm|--volume-vm|--live-vm|--archive-vm|--history-vm|--notary-vm|--receipt-vm|--anchor-db-vm|--watcher-vm|--ledger-vm|--keeper-vm|--register-vm|--sentinel-vm|--frontier-vm|--attestor-vm|--watermark-vm|--recorder-vm|--tip-vm|--scribe-vm|--summit-vm|--custodian-vm]" >&2; exit 2; fi
case "${1:-}" in
    "") cid=$(docker create --rm -p 127.0.0.1::8080 "$image" \
            start-dev --cache=local --import-realm) ;;
    --two-nodes|--in-flight|--partition|--live-merge|--persistent|--authority|--promotion|--rollback|--restore|--epoch|--vm|--silent-vm|--dual-vm|--physical-vm|--joint-vm|--memory-vm|--total-vm|--outside-vm|--anchor-vm|--fence-vm|--outboard-vm|--survivor-vm|--guard-vm|--independent-vm|--channel-vm|--seal-vm|--issuer-vm|--volume-vm|--live-vm|--archive-vm|--history-vm|--notary-vm|--receipt-vm|--anchor-db-vm|--watcher-vm|--ledger-vm|--keeper-vm|--register-vm|--sentinel-vm|--frontier-vm|--attestor-vm|--watermark-vm|--recorder-vm|--tip-vm|--scribe-vm|--summit-vm|--custodian-vm)
        if [[ "$1" == --custodian-vm ]]; then
            export TEI_CUSTODIAN_VM=1
            set -- --summit-vm
        fi
        if [[ "$1" == --summit-vm ]]; then
            export TEI_SUMMIT_VM=1
            set -- --scribe-vm
        fi
        if [[ "$1" == --scribe-vm ]]; then
            export TEI_SCRIBE_VM=1
            set -- --tip-vm
        fi
        if [[ "$1" == --tip-vm ]]; then
            export TEI_TIP_VM=1
            set -- --recorder-vm
        fi
        if [[ "$1" == --recorder-vm ]]; then
            export TEI_RECORDER_VM=1
            set -- --watermark-vm
        fi
        if [[ "$1" == --watermark-vm ]]; then
            export TEI_WATERMARK_VM=1
            set -- --attestor-vm
        fi
        if [[ "$1" == --attestor-vm ]]; then
            export TEI_ATTESTOR_VM=1
            set -- --frontier-vm
        fi
        if [[ "$1" == --frontier-vm ]]; then
            export TEI_FRONTIER_VM=1
            set -- --sentinel-vm
        fi
        if [[ "$1" == --sentinel-vm ]]; then
            export TEI_SENTINEL_VM=1
            set -- --register-vm
        fi
        if [[ "$1" == --register-vm ]]; then
            export TEI_REGISTER_VM=1
            set -- --keeper-vm
        fi
        if [[ "$1" == --keeper-vm ]]; then
            export TEI_KEEPER_VM=1
            set -- --ledger-vm
        fi
        if [[ "$1" == --ledger-vm ]]; then
            export TEI_LEDGER_VM=1
            set -- --watcher-vm
        fi
        if [[ "$1" == --watcher-vm ]]; then
            export TEI_WATCHER_VM=1
            set -- --anchor-db-vm
        fi
        if [[ "$1" == --anchor-db-vm ]]; then
            export TEI_ANCHOR_DB_VM=1
            set -- --receipt-vm
        fi
        if [[ "$1" == --receipt-vm ]]; then
            export TEI_RECEIPT_VM=1
            set -- --notary-vm
        fi
        if [[ "$1" == --notary-vm ]]; then
            export TEI_NOTARY_VM=1
            set -- --history-vm
        fi
        if [[ "$1" == --history-vm ]]; then
            export TEI_HISTORY_VM=1
            set -- --archive-vm
        fi
        if [[ "$1" == --archive-vm ]]; then
            export TEI_INDEPENDENT_VM=1
            set -- --live-vm
        fi
        if [[ "$1" == --live-vm ]]; then
            export TEI_VOLUME_VM=1
            set -- --issuer-vm
        fi
        if [[ "$1" == --volume-vm ]]; then
            export TEI_INDEPENDENT_VM=1
            set -- --issuer-vm
        fi
        if [[ "$1" == --issuer-vm ]]; then
            export TEI_ISSUER_VM=1
            set -- --channel-vm
        fi
        if [[ "$1" == --seal-vm ]]; then
            export TEI_INDEPENDENT_VM=1
            set -- --channel-vm
        fi
        if [[ "$1" == --channel-vm ]]; then
            export TEI_CHANNEL_VM=1
            set -- --guard-vm
        fi
        if [[ "$1" == --independent-vm ]]; then
            export TEI_INDEPENDENT_VM=1
            set -- --guard-vm
        fi
        if [[ "$1" == --guard-vm ]]; then
            export TEI_GUARD_VM=1
            set -- --survivor-vm
        fi
        if [[ "$1" == --survivor-vm ]]; then
            export TEI_SURVIVOR_VM=1
            set -- --outboard-vm
        fi
        if [[ "$1" == --outboard-vm ]]; then
            export TEI_OUTBOARD_VM=1
            set -- --fence-vm
        fi
        if [[ "$1" == --fence-vm ]]; then
            export TEI_FENCE_VM=1
            set -- --anchor-vm
        fi
        if [[ "$1" == --anchor-vm ]]; then
            export TEI_ANCHOR_VM=1
            set -- --outside-vm
        fi
        if [[ "$1" == --outside-vm ]]; then
            export TEI_OUTSIDE_VM=1
            set -- --memory-vm
        fi
        if [[ "$1" == --total-vm ]]; then
            export TEI_TOTAL_VM=1
            set -- --memory-vm
        fi
        if [[ "$1" == --memory-vm ]]; then
            export TEI_MEMORY_VM=1
            set -- --joint-vm
        fi
        if [[ "$1" == --joint-vm ]]; then
            export TEI_JOINT_VM=1
            set -- --physical-vm
        fi
        if [[ "$1" == --physical-vm ]]; then
            export TEI_PHYSICAL_VM=1
            set -- --dual-vm
        fi
        if [[ "$1" == --dual-vm ]]; then
            export TEI_DUAL_VM=1
            set -- --silent-vm
        fi
        if [[ "$1" == --silent-vm ]]; then
            export TEI_SILENT_VM=1
            set -- --vm
        fi
        if [[ "$1" == --vm ]]; then
            export TEI_VM=1 CGO_ENABLED=0
            set -- --epoch
        fi
        if [[ "$1" == --epoch ]]; then
            export TEI_EPOCH=1
            set -- --restore
        fi
        if [[ "$1" == --restore ]]; then
            export TEI_RESTORE=1
            set -- --rollback
        fi
        if [[ "$1" == --rollback ]]; then
            export TEI_ROLLBACK=1
            set -- --promotion
        fi
        if [[ "$1" == --promotion ]]; then
            export TEI_PROMOTION=1
            jdbc='jdbc:postgresql://identity-db:5432,identity-next:5432/identity?targetServerType=primary&hostRecheckSeconds=0&connectTimeout=2'
            set -- --authority
        fi
        if [[ "$1" == --authority ]]; then
            source testdata/writer-authority.sh
            publish=(-p 127.0.0.1::5432)
            set -- --persistent
        fi
        if [[ "$1" == --persistent ]]; then
            export TEI_PERSISTENT=1
            set -- --live-merge
        fi
        network=$(docker network create "tei-idp-$(openssl rand -hex 8)")
        # Separate from the two application databases. No published SQL port.
        POSTGRES_PASSWORD=$(openssl rand -hex 24)
        export POSTGRES_PASSWORD
        primary_args=()
        if (( ${#publish[@]} )); then primary_args=(-c "cluster_name=$(openssl rand -hex 16)"); fi
        supervisor=()
        if [[ ${TEI_PHYSICAL_VM:-} == 1 ]]; then
            # Keep the disposable container and its network identity across
            # clean PostgreSQL shutdowns and swaps of the entire data directory.
            supervisor=(-e PGDATA=/var/lib/postgresql/data/live --label tei.physical=isolated)
            primary_args=(sh -ec 'docker-entrypoint.sh postgres "$@" & wait $! || :; exec tail -f /dev/null' sh "${primary_args[@]}")
        fi
        db=$(docker run -d --rm "${supervisor[@]}" --network "$network" --label tei.writer-db=identity-fixture --network-alias identity-db \
            "${publish[@]}" -e POSTGRES_PASSWORD -e POSTGRES_DB=identity postgres:17.12-alpine "${primary_args[@]}")
        for _ in {1..60}; do
            docker exec "$db" pg_isready -h 127.0.0.1 -U postgres -d identity >/dev/null && break
            sleep 1
        done
        docker exec "$db" pg_isready -h 127.0.0.1 -U postgres -d identity >/dev/null
        if (( ${#publish[@]} )); then start_authorities; fi
        labels=()
        browser_port=''
        if [[ "$1" == --partition || "$1" == --live-merge ]]; then
            # Only the disposable sidecars get NET_ADMIN, never Keycloak.
            : "${TEI_TC_IMAGE:?supply the local immutable image ID of a tc entrypoint}"
            [[ $TEI_TC_IMAGE =~ ^sha256:[a-f0-9]{64}$ ]]
            export TEI_PARTITION_TC="$TEI_TC_IMAGE"
            # Preserve the issuer across a cold rejoin of the disconnected node.
            browser_port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
            [[ "$TEI_OIDC_REDIRECT_URI" != "http://127.0.0.1:$browser_port/callback" ]]
        fi
        if [[ "$1" == --in-flight || "$1" == --partition || "$1" == --live-merge ]]; then labels=(--label tei.writer-test=in-flight); fi
        discovery=(--cache=ispn --cache-stack=jdbc-ping)
        if [[ "$1" == --live-merge ]]; then
            export TEI_LIVE_MERGE=1
            labels+=(--network-alias writer-members)
            discovery=(--cache=ispn --cache-config-file=writer-cache.xml)
        fi
        create_node() {
            local port=
            if [[ "$1" == browser-node ]]; then port=$browser_port; fi
            KC_DB_PASSWORD="$POSTGRES_PASSWORD" docker create --rm "${labels[@]}" --network "$network" \
                --hostname "$1" -p "127.0.0.1:$port:8080" -e KC_DB_PASSWORD \
                -e KC_DB=postgres -e KC_DB_USERNAME=postgres \
                -e KC_DB_URL="$jdbc" -e QUARKUS_DATASOURCE_JDBC_FOREGROUND_VALIDATION_INTERVAL=1S \
                -e JAVA_OPTS_APPEND=-XX:ActiveProcessorCount=2 \
                "$image" start --http-enabled=true --hostname-strict=false \
                "${discovery[@]}" "${@:2}"
        }
        cid=$(create_node browser-node --import-realm)
        peer=$(create_node admin-node)
        if [[ "$1" == --live-merge ]]; then
            # Retain the pinned distribution's cache settings. Discovery must
            # still find both nodes after each became a singleton coordinator.
            dir=$(mktemp -d)
            docker cp "$cid:/opt/keycloak/conf/cache-ispn.xml" "$dir/stock.xml"
            python3 - "$dir" <<'PY'
from pathlib import Path
import sys, os
d = Path(sys.argv[1])
xml = (d/"stock.xml").read_text()
if os.getenv("TEI_PERSISTENT") == "1":
    for name in ["sessions", "clientSessions"]:
        original = f'<distributed-cache name="{name}" owners="1">'
        assert xml.count(original) == 1
        # Fault fixture: keep independent copies on the two members. Both
        # must answer from their warmed session caches while the link is down.
        xml = xml.replace(original, f'<local-cache name="{name}">', 1)
        start = xml.index(f'<local-cache name="{name}">')
        xml = xml[:start] + xml[start:].replace('</distributed-cache>', '</local-cache>', 1)
start = '<cache-container name="keycloak">'
assert xml.count(start) == 1 and xml.count('<transport ') == 1
xml = xml.replace(start, """<jgroups>
        <stack name="writer-dns" extends="tcp">
            <dns.DNS_PING dns_query="writer-members" stack.combine="REPLACE" stack.position="MPING"/>
            <MERGE3 min_interval="3000" max_interval="9000"/>
        </stack>
    </jgroups>
    """ + start).replace('<transport ', '<transport stack="writer-dns" ')
(d/"writer-cache.xml").write_text(xml)
PY

            for member in "$cid" "$peer"; do docker cp "$dir/writer-cache.xml" "$member:/opt/keycloak/conf/"; done
            rm -f "$dir/stock.xml" "$dir/writer-cache.xml"
            rmdir "$dir"
        fi
        if [[ ${TEI_PERSISTENT:-} == 1 ]]; then
            # The management fixture shares only the identity database. Neither
            # writer-facing node gets a cache invalidation from this process.
            labels=()
            discovery=(--cache=local)
            authority=$(create_node management-fixture)
        fi
        unset POSTGRES_PASSWORD ;;
    *) echo "usage: $0 [--two-nodes|--in-flight|--partition|--live-merge|--persistent|--authority|--promotion|--rollback|--restore|--epoch|--vm|--silent-vm|--dual-vm|--physical-vm|--joint-vm|--memory-vm|--total-vm|--outside-vm|--anchor-vm|--fence-vm|--outboard-vm|--survivor-vm|--guard-vm|--independent-vm|--channel-vm|--seal-vm|--issuer-vm|--volume-vm|--live-vm|--archive-vm|--history-vm|--notary-vm|--receipt-vm|--anchor-db-vm|--watcher-vm|--ledger-vm|--keeper-vm|--register-vm|--sentinel-vm|--frontier-vm|--attestor-vm|--watermark-vm|--recorder-vm|--tip-vm|--scribe-vm|--summit-vm|--custodian-vm]" >&2; exit 2 ;;
esac
# Stream a per-run realm into the disposable container. Never write credentials
# to the checkout or pass them on the Docker command line.
python3 - <<'PY' | docker cp - "$cid:/opt/keycloak/data/"
import io, json, os, sys, tarfile
with open("testdata/writer-realm.json") as f:
    realm = json.load(f)
realm["clients"][0]["redirectUris"] = [os.environ["TEI_OIDC_REDIRECT_URI"]]
if os.getenv("TEI_LIVE_MERGE") == "1":
    realm["clients"][0]["protocolMappers"] = [{
        "name": "writer-view", "protocol": "openid-connect",
        "protocolMapper": "tei-writer-cluster-view",
        "config": {"id.token.claim": "true", "userinfo.token.claim": "true"},
    }]
for user in realm["users"]:
    password = os.environ["TEI_OIDC_" + user["username"].upper() + "_PASSWORD"]
    user["credentials"] = [{"type": "password", "value": password, "temporary": False}]
realm["clients"].append({
    "clientId": "writer-fixture", "protocol": "openid-connect", "enabled": True,
    "secret": os.environ["TEI_OIDC_FIXTURE_SECRET"], "publicClient": False,
    "serviceAccountsEnabled": True, "standardFlowEnabled": False,
    "directAccessGrantsEnabled": False, "implicitFlowEnabled": False,
})
realm["users"].append({
    "username": "service-account-writer-fixture", "enabled": True,
    "serviceAccountClientId": "writer-fixture",
    "clientRoles": {"realm-management": ["manage-users"]},
})
data = json.dumps(realm).encode()
with tarfile.open(mode="w|", fileobj=sys.stdout.buffer) as stream:
    entry = tarfile.TarInfo("import/writer-realm.json")
    entry.size = len(data)
    entry.mode = 0o440
    stream.addfile(entry, io.BytesIO(data))
PY
docker start "$cid" >/dev/null
port=$(docker port "$cid" 8080/tcp | cut -d: -f2)
export TEI_OIDC_ISSUER="http://127.0.0.1:$port/realms/writer"
export TEI_OIDC_JWKS_URL="$TEI_OIDC_ISSUER/protocol/openid-connect/certs"
keys=$(python3 - <<'PY'
import json, os, time, urllib.request
issuer = os.environ["TEI_OIDC_ISSUER"]
jwks = os.environ["TEI_OIDC_JWKS_URL"]
local = urllib.request.build_opener(urllib.request.ProxyHandler({}))
def get(url):
    with local.open(url, timeout=3) as response:
        return json.load(response)
for _ in range(300):
    try:
        discovery = get(issuer + "/.well-known/openid-configuration")
        break
    except OSError:
        time.sleep(1)
else:
    raise SystemExit("Disposable Keycloak did not become ready")
if discovery["issuer"] != issuer or discovery["jwks_uri"] != jwks:
    raise SystemExit("Unexpected Keycloak issuer or JWKS URL")
key, = [k for k in get(jwks)["keys"] if k["use"] == "sig" and k["alg"] == "RS256" and k["kty"] == "RSA"]
print(key["kid"], key["n"], key["e"])
PY
)
read -r TEI_OIDC_KID TEI_OIDC_N TEI_OIDC_E <<<"$keys"
export TEI_OIDC_KID TEI_OIDC_N TEI_OIDC_E
if [[ -n "$peer" ]]; then
    # Only A imported the realm. B must join A before the first browser login.
    docker start "$peer" >/dev/null
    admin=$(docker port "$peer" 8080/tcp | cut -d: -f2)
    [[ "$admin" != "$port" ]]
    membership() {
        docker logs "$1" 2>&1 | awk '/ISPN00009[34]:/ {
            sub(/^.*channel ISPN: /, "")
            sub(/, [0-9]+ subgroups:.*/, "")
            view=$0
        } END {print view}'
    }
    joined() {
        local first second
        first=$(membership "$cid") || return 1
        second=$(membership "$peer") || return 1
        [[ $first == "$second" && $first == *"(2) ["* &&
            $first == *browser-node-* && $first == *admin-node-* ]]
    }
    for _ in {1..300}; do
        if joined &&
            curl --noproxy '*' -fs -H "Host: 127.0.0.1:$port" --max-time 3 \
                "http://127.0.0.1:$admin/realms/writer/.well-known/openid-configuration" >/dev/null; then
            break
        fi
        sleep 1
    done
    joined || { echo "missing two-member Keycloak cluster" >&2; exit 1; }
    curl --noproxy '*' -fs -H "Host: 127.0.0.1:$port" --max-time 3 \
        "http://127.0.0.1:$admin/realms/writer/.well-known/openid-configuration" |
        python3 -c 'import json,os,sys; assert json.load(sys.stdin)["issuer"] == os.environ["TEI_OIDC_ISSUER"]'
    export TEI_OIDC_ADMIN_PORT=$admin
    if [[ -n $authority ]]; then
        docker start "$authority" >/dev/null
        control=$(docker port "$authority" 8080/tcp | cut -d: -f2)
        fixture_ready() {
            curl --noproxy '*' -fs -H "Host: 127.0.0.1:$port" --max-time 3 \
                "http://127.0.0.1:$control/realms/writer/.well-known/openid-configuration" >/dev/null
        }
        for _ in {1..300}; do fixture_ready && break; sleep 1; done
        fixture_ready
        export TEI_AUTHORITY_PORT=$control TEI_IDENTITY_FIXTURE=$db
        echo "Isolated management cache ready; writer nodes still share their original view"
    fi
    if [[ "$1" == --in-flight ]]; then export TEI_WRITER_NODE=$cid; fi
    if [[ "$1" == --partition || "$1" == --live-merge ]]; then
        export TEI_PARTITION_NODE="$cid" TEI_PARTITION_PEER="$peer"
    fi
    if [[ ${TEI_LIVE_MERGE:-} == 1 ]]; then
        uptime_pair() { docker inspect -f '{{.Config.Hostname}} {{.State.StartedAt}} {{.RestartCount}}' "$cid" "$peer"; }
        started=$(uptime_pair)
        echo "$started"
    fi
    initial_view=$(membership "$cid")
    echo "Keycloak cluster verified: browser-node and admin-node joined; shared issuer"
fi
echo "Disposable Keycloak is ready for authorization code + PKCE (S256), RS256"
if [[ -n "$standby" ]]; then configure_authorities; fi
if [[ ${TEI_OUTBOARD_VM:-} == 1 ]]; then
    # Verify both UserInfo routes are serving refusals before timing real logins.
    for endpoint in "$port" "$admin"; do
        status=$(curl --noproxy '*' -sS --max-time 60 -H "Host: 127.0.0.1:$port" -o /dev/null -w '%{http_code}' \
            "http://127.0.0.1:$endpoint/realms/writer/protocol/openid-connect/userinfo")
        [[ $status == 401 ]] || { echo "unexpected anonymous UserInfo status $status"; exit 1; }
    done
    echo "Both UserInfo endpoints rejected anonymous requests"
fi
if [[ -n "$business" ]]; then
    (source ./run-writer-pair.sh)
else
    bash run-writer-pair.sh
fi
if [[ -n "$peer" ]]; then
    joined || { echo "Keycloak cluster changed during test" >&2; exit 1; }
    if [[ ${TEI_LIVE_MERGE:-} == 1 ]]; then
        [[ $(uptime_pair) == "$started" ]] || { echo "Keycloak restarted" >&2; exit 1; }
        echo "Both original Keycloak processes retained their start times and restart counts"
    fi
    if [[ ${TEI_PERSISTENT:-} == 1 ]]; then
        [[ $(membership "$cid") == "$initial_view" ]] || { echo "changed generation during early refusal" >&2; exit 1; }
        echo "Same generation before and after all revocations: $initial_view"
    fi
    echo "Both nodes still report the same two members"
fi
