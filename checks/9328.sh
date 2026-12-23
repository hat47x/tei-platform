. ../review/checks/lib.sh; q -c 'create database r445a' ; cp $K/z9328_test.go cmd/tei/z_r445_test.go
go test -count=1 ./internal/database/... > db.log 2>&1 & 
R445_DSN="$P/r445a$Q" go test -count=1 -v -run 'R445|Ownership|ManagedHere|ExternalObserved|MappedColumn' ./cmd/tei > a.log 2>&1 || rc=1; wait; show a.log; grep -vE 'no test files' db.log | tail -40; exit $rc
