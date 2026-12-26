#!/usr/bin/env bash
# From the root of the checked tree: the earlier Host writes, then this tree reads.
set -euo pipefail
export REVIEW_OLD_ROW=$RUNNER_TEMP/old-row.json
d=tools/reference-first-web-target
(cd ../old && cp ../src/$d/zz_review03*_test.go $d/ && go test -count=1 -v -run '^TestReview03ZOldWrites$' ./$d)
go test -count=1 -v -run '^TestReview03Z(NewReads|Cleanup|Log)$' ./$d
