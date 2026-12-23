. ../review/checks/lib.sh
export TEI_TEST_POSTGRES_DSN="$P/postgres$Q"; go test -count=1 ./internal/database/changeclass ./internal/releaseplan ./internal/database/schemadiff || rc=1; go test -count=1 -v -run 'ChangeClass|Classif|Reconcile' ./cmd/tei > a.log 2>&1 || rc=1; show a.log; echo "pass $(grep -cE '^--- PASS' a.log)"
q -q -f $K/z9348.sql
echo "== control: without the change"; sed -i '/A value may not convert/,/was not observed"$/{/assessment.DataMigration = DataMigrationUndetermined/d}' internal/database/changeclass/classify.go; go test -count=1 ./internal/database/changeclass 2>&1 | grep -E '^ *--- FAIL|^ok|^FAIL' ; exit $rc
