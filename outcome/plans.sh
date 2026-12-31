go build -o /tmp/tei ./cmd/tei || exit 1
rm -rf /tmp/ws; cp -r reference/workspace /tmp/ws
d=/tmp/ws/applications/order-entry/queries
sed 's/order_entry\.recent_orders/order_entry.older_orders/' $d/recent_orders.tei > $d/older_orders.tei
p() { printf '{"query":"order_entry.recent_orders","database":"sales_core","provider":"postgresql","mode":"estimated","root":"n1","nodes":[{"id":"n1"}],"planningTimeMs":%s}' "$2" > /tmp/$1.json; }
p p1 1; p p2 2
an() { printf '{"protocolVersion":"1","status":"ok","query":"%s"}' "$2" > /tmp/$1.json; }
an same order_entry.recent_orders; an other order_entry.older_orders
run() { n=$1; shift; for c in observed-index workbench-model; do /tmp/tei $c -workspace /tmp/ws -plan /tmp/p1.json -plan /tmp/p2.json "$@" >/tmp/o 2>/tmp/e; e=$?; echo "count $n $c exit=$e planTimes=$(jq -c '[..|objects|select(has("planningTimeMs"))|.planningTimeMs]' /tmp/o 2>/dev/null) queryViews=$(jq -c '[..|objects|select(has("plans") or has("executionPlans"))|keys]|length' /tmp/o 2>/dev/null) $(head -c 200 /tmp/e | tr '\n' ' ')"; done; }
run a-analysis -analysis /tmp/same.json
run b-none
run c-other-only -analysis /tmp/other.json
run d-both -analysis /tmp/same.json -analysis /tmp/other.json
