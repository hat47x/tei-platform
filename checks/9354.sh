. ../review/checks/lib.sh; q -c 'create database r445a'; cp $K/z9354_cli_test.go cmd/tei/z_r445_test.go
if [ "$MODE" = merged ]; then git -c user.name=review -c user.email=review@localhost merge -q --no-edit $OTHER || exit 9; fi
git log -1 --format='tree %h %s'
go test -count=1 ./internal/database/... ./internal/artifact/... > db.log 2>&1 & D=$!
R445_DSN="$P/r445a$Q" go test -count=1 -v -run 'R445' ./cmd/tei > a.log 2>&1 || rc=1
q -c 'create database tei_fixture'; export TEI_TEST_POSTGRES_DSN="$P/tei_fixture$Q" TEI_TEST_POSTGRES_CONFIRM_ISOLATED=tei_fixture
[ "$MODE" = base ] || { go test -count=1 -v -run 'Reconcile|PlanMigration|ChangeClass|SchemaDiff|Migration|Ownership|ManagedHere' ./cmd/tei > c.log 2>&1 || rc=1; echo "cmd pass $(grep -cE '^--- PASS' c.log) skip $(grep -cE '^--- SKIP' c.log) fail $(grep -cE '^--- FAIL' c.log)"; grep -E '^--- (SKIP|FAIL)' c.log; }
wait $D || rc=1; show a.log 200; grep -E '^(FAIL|---)' db.log; echo "db packages ok $(grep -c '^ok' db.log)"; exit $rc
