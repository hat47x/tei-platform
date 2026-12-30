go build -o /tmp/tei ./cmd/tei || exit 1
s() { printf '{"database":"sales_core","source":"observed","release":"%s","provides":[{"id":"sales_core.order","version":{"major":4,"minor":0}}],"dataReadiness":"ready"}' "$2" > /tmp/$1.json; }
s a 4.0.0; s b 9.9.9
printf '{"environment":"development","databases":[{"database":"sales_core","source":"observed","release":"9.9.9","dataReadiness":"ready"}]}' > /tmp/dep.json
run() { n=$1; shift; /tmp/tei database-compatibility -workspace reference/workspace -application order_entry "$@" >/tmp/o 2>&1; e=$?; r=$(tr -d '\n ' </tmp/o | grep -o '"contract":"sales_core.order","requiredMajor":4,"state":"[a-z]*"'); [ -n "$r" ] || r=$(head -c 300 /tmp/o | tr '\n' ' '); echo "count $n exit=$e | $r"; }
run one-state -state /tmp/a.json
run two-states -state /tmp/a.json -state /tmp/b.json
run state-and-deployment -state /tmp/a.json -deployment /tmp/dep.json
run deployment-only -deployment /tmp/dep.json
