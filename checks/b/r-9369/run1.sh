#!/usr/bin/env bash
# usage: git archive SHA | wsl bash run.sh LABEL [patch]
set -u
PORTH=$1
SD=$(dirname "$(readlink -f "$0")")
export GOTOOLCHAIN=local; GO=go
T=$(mktemp -d /tmp/r9369ref-XXXXXX); mkdir $T/src $T/w $T/out; tar -x -C $T/src
PG=r9369refute-$$
trap 'kill $(jobs -p) 2>/dev/null; docker rm -f $PG >/dev/null 2>&1; rm -rf $T' EXIT
cd $T/src
mkdir zz_probe; cp $SD/probe.go zz_probe/
build() { $GO build -o $T/tei ./cmd/tei && $GO build -o $T/host ./tools/reference-first-web-target && $GO build -o $T/probe ./zz_probe; }
build || exit 1
python3 -I $SD/variants.py $T/src $T/w || exit 1
$T/probe cfg $T/cfg.json
python3 -I - $T/src/reference/legacy-auth/authorization.json $T/authz.json <<'PY'
import json,sys
d=json.load(open(sys.argv[1]));d["rules"].append({"organization_code":"SALES","role_code":"ORDER_EDITOR","action":"execute","resource":"order_entry.line_update_http","effect":"allow"})
json.dump(d,open(sys.argv[2],"w"))
PY
docker run -d --name $PG -e POSTGRES_PASSWORD=tei -e POSTGRES_DB=tei_fixture -p 127.0.0.1::5432 postgres:16 >/dev/null || exit 1
PORT=$(docker port $PG 5432 | head -1 | sed 's/.*://')
DSN="postgres://postgres:tei@127.0.0.1:$PORT/tei_fixture?sslmode=disable"
for i in $(seq 60); do docker exec $PG psql -h 127.0.0.1 -U postgres -d tei_fixture -c 'select 1' >/dev/null 2>&1 && break; sleep 1; done
sql() { docker exec -i $PG psql -v ON_ERROR_STOP=1 -q -At -U postgres -d tei_fixture "$@"; }
reset() {
 sql <<'Q'
drop table if exists public.order_lines; drop table if exists public.orders;
create table public.orders (order_id bigint primary key, customer_id bigint not null, ordered_at timestamptz not null, status varchar not null, total_amount numeric not null, external_id varchar, ordered_on date, row_version bigint not null default 1, payment_instruction_no varchar);
create table public.order_lines (order_line_id bigint primary key, order_id bigint not null, line_number bigint not null, item_code varchar not null, quantity numeric not null, unit_price numeric not null, shipped_on date, row_version bigint not null default 1, expected_version varchar default 'old', memo varchar default 'old');
Q
 cat testdata/destination-order-change/seed-orders.sql testdata/destination-order-change/seed.sql | sql
}
APP=order_entry; U=order_entry.update.sales.order_line
short() { tr '\n' ' ' | cut -c1-260; }
row() { sql -c "select 'unit_price='||unit_price,'quantity='||quantity,'row_version='||row_version,'expected_version='||expected_version,'memo='||memo from public.order_lines where order_line_id=3"; }
for V in P0 Mcap V2s V2c M Q0 R1 R2 R3; do
 W=$T/w/$V; echo "=================== $V"
 for c in validate operation-contract operation-form operation-api operation-dialogue target; do
  case $c in validate) o=$($T/tei validate -workspace $W 2>&1);;
   target) o=$($T/tei target -workspace $W -out $T/out/$V-app -module example.com/probe -reader sales_core/sales_core.order_line/find_by_order/sql/postgres -operation $U -no-checkout 2>&1);;
   *) o=$($T/tei $c -workspace $W -application $APP -operation $U 2>&1);; esac
  rc=$?; echo "$o" > $T/out/$V.$c
  if [ $rc = 0 ]; then echo "$c A"; else echo "$c R $(echo "$o" | short)"; fi
 done
 if [ $V = XV ]; then python3 -I - $T/out/$V.operation-api <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))
for n,s in d["components"]["schemas"].items():
    if "expected_version" in s.get("properties",{}): print(" schema",n,"expected_version=",json.dumps(s["properties"]["expected_version"])[:400])
print(" unresolved",[u for u in d.get("unresolved",[]) if "expected" in json.dumps(u)])
PY
 fi
 reset
 TEI_WEB_READ_PG_DSN="$DSN" $T/host -workspace $W -application $APP -baseline-id B -baseline-revision e5231839a5dcc62cce1181a2731fcb7c70d16736 -target-revision probe \
   -listen 127.0.0.1:$PORTH -legacy-users reference/legacy-auth/users.json -legacy-authorization $T/authz.json -serve-read-from-db -declared-update-config $T/cfg.json > $T/out/$V.host 2>&1 &
 HP=$!
 up=0; for i in $(seq 40); do curl -s -o /dev/null http://127.0.0.1:$PORTH/healthz && { up=1; break; }; kill -0 $HP 2>/dev/null || break; sleep 0.25; done
 if [ $up = 0 ]; then echo "host R $(tail -3 $T/out/$V.host | short)"; else
  echo "host A"
  REV=$(python3 -I -c 'import json,sys;print(json.load(open(sys.argv[1]))["info"]["x-tei-source"]["modelRevision"])' $T/out/$V.operation-api)
  post() { echo "  POST {$1}"; echo "    => $($T/probe post http://127.0.0.1:$PORTH/order-lines/unit-price "{\"order_line_id\":\"3\",\"expectedVersion\":\"1\",\"workspaceRevision\":\"$REV\",$1}" 2>&1 | short)"; echo "    row: $(row)"; reset >/dev/null; }
  P='"unit_price":"25"'; EP='"unit_price":"0"'
  case $V in
   P0) post "$P,\"expected\":{$EP}";;
   M|Mcap|R3) post "$P,\"memo\":\"new\",\"expected\":{$EP,\"memo\":\"old\"}";;
   *) post '"quantity":"77","expected":{"quantity":"5"}'; post "$P,\"quantity\":\"77\",\"expected\":{$EP,\"quantity\":\"5\"}";;
  esac
 fi
 kill $HP 2>/dev/null; wait $HP 2>/dev/null
done
