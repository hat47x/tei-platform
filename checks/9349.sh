. ../review/checks/lib.sh; q -c 'create database tei_three_element_e2e'; q -c 'create database tei_command_pg_e2e'
export TEI_THREE_ELEMENT_PG_DSN="$P/tei_three_element_e2e$Q" TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED=tei_three_element_e2e TEI_COMMAND_STORE_PG_DSN="$P/tei_command_pg_e2e$Q" TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=tei_command_pg_e2e
cp $K/z9349_test.go cmd/tei/z_r445_test.go
go test -count=1 -v -run 'R445|OwnStoreWrites|DatabaseBoundItApplied|CheckRows|DevCheck|ThreeElement' ./cmd/tei > b.log 2>&1 || rc=1; show b.log 60; echo "pass $(grep -cE '^--- PASS' b.log) skip $(grep -cE '^--- SKIP' b.log) fail $(grep -cE '^--- FAIL' b.log)"
echo "== control: without the PR"; sed -i 's/blankpadded.Values(cells, padded)/_ = padded/' internal/threeelementpg/rowreader.go; go test -count=1 -v -run TestR445 ./cmd/tei 2>&1 | grep -E 'differs|^--- |^ok|^FAIL' | cut -c1-900; exit $rc
