. ../review/checks/lib.sh; export TEI_TEST_POSTGRES_DSN="$P/postgres$Q"; D=tools/reference-ddl-entry
sed "s/^package ddlentry/$(grep -m1 '^package ' $D/realdb_test.go)/" $K/z9347_test.go > $D/z_r445_test.go
go test -count=1 -v ./$D > a.log 2>&1 || rc=1; show a.log; grep -cE '^--- PASS' a.log; grep -E '^--- SKIP' a.log; go test -count=1 ./internal/database/providers/postgres || rc=1
echo "== control: main without the PR"; f=internal/database/providers/postgres/constraint_data.go; sed -i 's/if !referencedEmpty \&\& len(columns)/if false \&\& len(columns)/' $f; go test -count=1 -v -run 'R445|AgreeWithTheForeignKey' ./$D 2>&1 | grep -E 'UNSAFE|over-report|compared|^--- |^FAIL|^ok' | cut -c1-300; exit $rc
