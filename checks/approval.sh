#!/usr/bin/env bash
# From the root of the checked tree: the pair harness, with an approval instead of the price.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); d=tools/reference-first-web-target
cp "$here/review03v_test.go.txt" $d/zz_review03v_test.go; cp "$here/review03hwire_test.go.txt" $d/zz_review03hwire_test.go; cp "$here/review03v.mjs" $d/testdata/
python3 - $d/declared_update_normal_start_test.go <<'P'
import sys; f=sys.argv[1]; s=open(f).read()
def one(o,n):
    global s
    assert s.count(o)==1,(o,s.count(o)); s=s.replace(o,n)
one('normalStartOperationID  = "order_entry.update.sales.order_line"','normalStartOperationID  = "order_entry.line_update_http"')
one('[]string{"forward", "reverse", "legacy"}','[]string{"forward"}')
one('	root := dualWriterWorkspace(t, legacy)\n','	root := dualWriterWorkspace(t, legacy)\n	review03vWorkspace(t, root, selectedDB, otherDB)\n')
one('		cfg["writer"] = writer\n','		cfg["writer"] = writer\n		cfg["links"] = map[string]string{"editor": "subject-order-editor", "editor2": "subject-order-editor"}\n')
one('	p.selectedHost = start(selectedWriter, selectedName, "dbname="+selectedName, "", "1001", authzPath)\n','''	wire := &review03hWire{}
	wireHost, wirePort, _ := strings.Cut(wire.serve(t, os.Getenv("PGHOST")+":"+os.Getenv("PGPORT")), ":")
	p.selectedHost = start(selectedWriter, selectedName, "dbname="+selectedName+" host="+wireHost+" port="+wirePort+" connect_timeout=2", "", "1001", authzPath)
''')
one('	body := read("0", "1")\n','''	if true {
		p.target.Store(p.selectedHost)
		review03vApproval(t, p, sessionKey, csrfIssuer, wire)
		return
	}
	body := read("0", "1")
''')
open(f,'w').write(s)
P
gofmt -l $d/zz_*.go
go vet ./$d
sed '/^for scenario in forward reverse legacy; do$/{x;s/^/x/;/^xx$/{x;Q};x}' $d/run-writer-pair.sh | sed "s/^for scenario in forward reverse legacy/for scenario in forward/; s/postgres:17.12-alpine/postgres:${PGV:-17.12-alpine}/" > $d/zz-approval.sh
bash $d/zz-approval.sh
