#!/usr/bin/env bash
# Run from a Linux checkout with Docker, Go, Playwright and Chromium.
# Each case gets its own pair of databases. No caller's DSN is used.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
: "${TEI_PLAYWRIGHT_ROOT:?set to the Playwright installation}"
: "${TEI_BROWSER_BINARY:?set to the Chromium binary}"
unset PGHOSTADDR PGSERVICE PGSERVICEFILE PGOPTIONS PGDATABASE TEI_TEST_POSTGRES_DSN
export PGHOST=127.0.0.1 PGUSER=postgres PGSSLMODE=disable
pw=$(openssl rand -hex 20)
marker=$(openssl rand -hex 20)
if [[ ${BASH_SOURCE[0]} != "$0" && -n ${business:-} ]]; then
    # Only the parent fixture provisions and removes the application cluster.
    cid=$business
    pw=$business_password
    trap - EXIT
else
    cid=$(docker run --rm -d -e POSTGRES_PASSWORD="$pw" -p 127.0.0.1::5432 postgres:17.12-alpine)
    trap 'docker rm -fv "$cid" >/dev/null' EXIT
fi
port=$(docker port "$cid" 5432/tcp | cut -d: -f2)
export PGPORT="$port" PGPASSWORD="$pw" TEI_TEST_WRITER_PAIR="$marker"
export TEI_TEST_POSTGRES_CONFIRM_ISOLATED=tei_fixture
for _ in {1..60}; do
    docker exec "$cid" pg_isready -h 127.0.0.1 -U postgres >/dev/null && break
    sleep 1
done
sql() {
    docker exec "$cid" psql -XAtq -v ON_ERROR_STOP=1 -U postgres -d "$1" -c "$2"
}
sql postgres 'show server_version'
scenarios=(forward reverse legacy)
if [[ ${TEI_PROMOTION:-} == 1 ]]; then scenarios=(legacy); fi
for scenario in "${scenarios[@]}"; do
    for side in a b; do
        db="tei_fixture_${scenario}_$side"
        sql postgres "create database $db"
        if [[ ${BASH_SOURCE[0]} != "$0" ]]; then
            sql postgres "revoke connect on database $db from public"
        fi
        sql "$db" "create table public.writer_pair(token text); insert into public.writer_pair values ('$marker')"
    done
done
log=$(mktemp)
if [[ ${BASH_SOURCE[0]} != "$0" ]]; then
    trap 'rm -f "$log"' EXIT
else
    trap 'docker rm -fv "$cid" >/dev/null; rm -f "$log"' EXIT
fi
pair_timeout=12m
if [[ ${TEI_ISSUER_VM:-} == 1 ]]; then pair_timeout=16m; fi
if [[ ${TEI_VOLUME_VM:-} == 1 ]]; then pair_timeout=23m; fi
if [[ ${TEI_LEDGER_VM:-} == 1 ]]; then pair_timeout=35m; fi
if [[ ${TEI_CUSTODIAN_VM:-} == 1 ]]; then pair_timeout=55m; fi
go test ./tools/reference-first-web-target -run '^TestGeneratedWriterPair$' -v -count=1 -timeout="$pair_timeout" | tee "$log"
# A skipped subtest leaves the test itself passing.
if grep -E '^[[:space:]]*--- (SKIP|FAIL):' "$log"; then
    exit 1
fi
[[ $(grep -c '^--- PASS: TestGeneratedWriterPair ' "$log") == 1 ]]
for scenario in "${scenarios[@]}"; do
    for side in a b; do
        db="tei_fixture_${scenario}_$side"
        history=$(sql "$db" "select prior_price,price,version from public.writer_audit order by id")
        expected=''
        if [[ "$scenario:$side" == forward:a || "$scenario:$side" == reverse:b || "$scenario:$side" == legacy:b ]]; then
            # Giving an attempt up runs only without the external login.
            expected=$'0|25|2\n25|35|3'
            [[ -n "${TEI_OIDC_ISSUER:-}" ]] || expected+=$'\n35|50|4\n50|55|5\n55|60|6\n60|65|7\n65|70|8\n70|75|9\n75|80|10\n80|90|11\n90|100|12'
        fi
        echo "$db: ${history:-no updates}"
        [[ "$history" == "$expected" ]] || exit 1
    done
done
