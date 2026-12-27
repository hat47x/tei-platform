# Sourced by the disposable OIDC fixture only.
start_authorities() {
    local subnet
    subnet=$(docker network inspect -f '{{(index .IPAM.Config 0).Subnet}}' "$network")
    docker exec -e SUBNET="$subnet" "$db" sh -ec '
        echo "host replication postgres $SUBNET scram-sha-256" >> "$PGDATA/pg_hba.conf"
        psql -U postgres -d identity -c "select pg_reload_conf()" >/dev/null'
    standby=$(PGPASSWORD="$POSTGRES_PASSWORD" docker run --rm -d --network "$network" \
        --network-alias identity-next --user postgres -e PGPASSWORD -e NODE_ID="$(openssl rand -hex 16)" -p 127.0.0.1::5432 postgres:17.12-alpine sh -ec '
        pg_basebackup -h identity-db -U postgres -D "$PGDATA" -X stream -R
        chmod 700 "$PGDATA"
        exec postgres -D "$PGDATA" -c "cluster_name=$NODE_ID"')
    directory=$(docker run --rm -d --network "$network" -p 127.0.0.1::5432 \
        -e POSTGRES_PASSWORD -e POSTGRES_DB=directory postgres:17.12-alpine)
    for node in "$directory" "$standby"; do
        for _ in {1..90}; do
            docker exec "$node" pg_isready -h 127.0.0.1 -U postgres >/dev/null && break
            sleep 1
        done
        docker exec "$node" pg_isready -h 127.0.0.1 -U postgres
    done
    reader=$(openssl rand -hex 24)
}

configure_authorities() {
    docker exec -i "$db" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d identity <<SQL
CREATE ROLE writer_reader LOGIN PASSWORD '$reader';
CREATE VIEW writer_online AS
 SELECT r.name AS realm, u.id AS subject, s.user_session_id AS sid
 FROM realm r JOIN user_entity u ON r.id=u.realm_id
 JOIN offline_user_session s ON s.realm_id=r.id AND s.user_id=u.id
 WHERE u.enabled AND s.offline_flag='0';
GRANT SELECT ON writer_online TO writer_reader;
SQL
    local origin
    origin=$(docker exec "$db" psql -XAt -U postgres -d identity -c "select current_setting('cluster_name')||':'||left(pg_walfile_name(pg_current_wal_insert_lsn()),8)")
    [[ $origin =~ ^[a-f0-9]{32}:[0-9A-F]{8}$ ]]
    docker exec -i "$directory" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d directory <<SQL
CREATE ROLE writer_reader LOGIN PASSWORD '$reader';
CREATE TABLE directory_clock (issuer text PRIMARY KEY, generation bigint NOT NULL,
 identity_origin text NOT NULL, admitted_at bigint NOT NULL CHECK (admitted_at BETWEEN 1 AND generation));
INSERT INTO directory_clock VALUES ('$TEI_OIDC_ISSUER',1,'$origin',1);
CREATE TABLE directory_account (issuer text REFERENCES directory_clock, subject text, enabled boolean NOT NULL,
 generation bigint NOT NULL, PRIMARY KEY(issuer,subject));
CREATE FUNCTION stamp_account() RETURNS trigger LANGUAGE plpgsql AS \$\$
BEGIN
 UPDATE directory_clock SET generation=generation+1 WHERE issuer=NEW.issuer RETURNING generation INTO STRICT NEW.generation;
 RETURN NEW;
END
\$\$;
CREATE TRIGGER account_change BEFORE INSERT OR UPDATE ON directory_account FOR EACH ROW EXECUTE FUNCTION stamp_account();
INSERT INTO directory_account (issuer,subject,enabled) VALUES
 ('$TEI_OIDC_ISSUER','$TEI_OIDC_EDITOR_SUB',true),('$TEI_OIDC_ISSUER','$TEI_OIDC_VIEWER_SUB',true);
GRANT SELECT ON directory_clock,directory_account TO writer_reader;
SQL
    export TEI_STANDBY="$standby" TEI_DIRECTORY="$directory"
    export TEI_WRITER_IDENTITY_DSN="postgres://writer_reader:$reader@$(docker port "$db" 5432/tcp)/identity?sslmode=disable"
    export TEI_WRITER_DIRECTORY_DSN="postgres://writer_reader:$reader@$(docker port "$directory" 5432/tcp)/directory?sslmode=disable"
    export TEI_REPLAY_DSN="postgres://writer_reader:$reader@$(docker port "$standby" 5432/tcp)/identity?sslmode=disable"
    if [[ ${TEI_PROMOTION:-} == 1 ]]; then
        export TEI_WRITER_IDENTITY_DSN="postgres://writer_reader:$reader@$(docker port "$db" 5432/tcp),$(docker port "$standby" 5432/tcp)/identity?sslmode=disable&connect_timeout=2"
    fi
    echo "Independent directory and physical identity standby ready"
}
