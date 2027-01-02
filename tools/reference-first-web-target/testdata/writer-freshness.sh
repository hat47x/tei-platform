# Sourced only by run-oidc-writer.sh --freshness. Dedicated databases and
# random credentials. The provider never receives the outside credentials.
start_freshness() {
    network=$(docker network create "tei-rev-$(openssl rand -hex 8)")
    local reader sender service POSTGRES_PASSWORD id
    reader=$(openssl rand -hex 20)
    sender=$(openssl rand -hex 20)
    service=$(openssl rand -hex 20)
    POSTGRES_PASSWORD=$(openssl rand -hex 24)
    export POSTGRES_PASSWORD
    localdb=$(docker run --rm -d --network "$network" --network-alias authdb \
        -e POSTGRES_PASSWORD -p 127.0.0.1::5432 postgres:17.12-alpine)
    outside=$(docker run --rm -d -e POSTGRES_PASSWORD -p 127.0.0.1::5432 postgres:17.12-alpine)
    for id in "$localdb" "$outside"; do
        for _ in {1..90}; do
            docker exec "$id" pg_isready -h 127.0.0.1 -U postgres >/dev/null && break
            sleep 1
        done
        docker exec -i "$id" psql -Xq -v ON_ERROR_STOP=1 -U postgres <<SQL
CREATE ROLE writer_reader LOGIN PASSWORD '$reader';
CREATE ROLE writer_dispatch LOGIN PASSWORD '$sender';
SQL
    done
    local auth remote
    auth="$(docker port "$localdb" 5432/tcp)/postgres?sslmode=disable"
    remote="$(docker port "$outside" 5432/tcp)/postgres?sslmode=disable"
    export TEI_REVOCATION_DSN="postgres://postgres:$POSTGRES_PASSWORD@$auth"
    export TEI_TEST_OUTSIDE_ADMIN="postgres://postgres:$POSTGRES_PASSWORD@$remote"
    TEI_REVOCATION_MARKER=$(openssl rand -hex 24)
    export TEI_REVOCATION_MARKER
    docker exec -i "$localdb" psql -Xq -v ON_ERROR_STOP=1 -U postgres <<SQL
CREATE TABLE public.revocation_fixture(marker text);
INSERT INTO public.revocation_fixture VALUES ('$TEI_REVOCATION_MARKER');
CREATE ROLE kc LOGIN PASSWORD '$service';
GRANT CREATE ON SCHEMA public TO kc;
SQL
    docker exec -i "$outside" psql -Xq -v ON_ERROR_STOP=1 -U postgres <<SQL
CREATE TABLE public.revocation_fixture(marker text);
INSERT INTO public.revocation_fixture VALUES ('$TEI_REVOCATION_MARKER');
SQL
    go test ./internal/revocation -run '^TestRevocation' -v -count=1 | tee -a "$report"
    go test . -run '^(TestLateGeneration|TestAnOrdinarySaveIsHeldToTheSameFreshness)$' -v -count=1 | tee -a "$report"
    export TEI_REVOCATION_LOCAL="postgres://writer_reader:$reader@$auth"
    export TEI_REVOCATION_OUTSIDE="postgres://writer_reader:$reader@$remote"
    export TEI_TEST_LOCAL_DISPATCH="postgres://writer_dispatch:$sender@$auth"
    export TEI_TEST_OUTSIDE_DISPATCH="postgres://writer_dispatch:$sender@$remote"
    unset POSTGRES_PASSWORD
    export KC_DB_PASSWORD="$service"
    provider=(--network "$network" -e KC_DB=postgres -e KC_DB_URL=jdbc:postgresql://authdb:5432/postgres
        -e KC_DB_USERNAME=kc -e KC_DB_PASSWORD)
}

install_freshness() {
    local anchor
    TEI_REVOCATION_ORIGIN=$(cat /proc/sys/kernel/random/uuid)
    export TEI_REVOCATION_ORIGIN
    anchor=$(cat /proc/sys/kernel/random/uuid)
    local args=(-Xq -v ON_ERROR_STOP=1 -U postgres -v issuer="$TEI_OIDC_ISSUER"
        -v origin="$TEI_REVOCATION_ORIGIN" -v anchor="$anchor")
    docker exec -i "$outside" psql "${args[@]}" <keycloak/checkpoint.sql
    docker exec -i "$localdb" psql "${args[@]}" <keycloak/revocations.sql
}
