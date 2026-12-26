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
import socket
with socket.socket() as s:
    s.bind(("127.0.0.1", 0))
    print(f"http://127.0.0.1:{s.getsockname()[1]}/callback")
PY
)
export TEI_OIDC_EDITOR_PASSWORD TEI_OIDC_VIEWER_PASSWORD TEI_OIDC_REDIRECT_URI
# Keycloak 26.2.5
cid=$(docker create --rm -p 127.0.0.1::8080 quay.io/keycloak/keycloak@sha256:4883630ef9db14031cde3e60700c9a9a8eaf1b5c24db1589d6a2d43de38ba2a9 \
    start-dev --cache=local --import-realm)
trap 'docker rm -fv "$cid" >/dev/null 2>&1 || true' EXIT
# Stream a per-run realm into the disposable container. Never write credentials
# to the checkout or pass them on the Docker command line.
python3 - <<'PY' | docker cp - "$cid:/opt/keycloak/data/"
import io, json, os, sys, tarfile
with open("testdata/writer-realm.json") as f:
    realm = json.load(f)
realm["clients"][0]["redirectUris"] = [os.environ["TEI_OIDC_REDIRECT_URI"]]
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
for _ in range(120):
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
echo "Disposable Keycloak is ready for authorization code + PKCE (S256), RS256"
bash run-writer-pair.sh
